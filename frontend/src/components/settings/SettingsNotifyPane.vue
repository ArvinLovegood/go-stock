<script setup>
import { onBeforeUnmount, onMounted } from 'vue'
import { TestDingDingNotice, TestFeishuNotice, StartFeishuBot, StopFeishuBot, GetFeishuBotStatus } from '../../../wailsjs/go/main/NotifyService'
import { useMessage } from 'naive-ui'
import HelpTip from './SettingsHelpTip.vue'
import './settings-panes.css'

const props = defineProps({
  form: { type: Object, required: true },
  promptTemplates: { type: Array, default: () => [] },
  saveConfig: { type: Function, required: true },
  generateNotifyConfigQR: { type: Function, required: true },
})

const message = useMessage()
const form = props.form

function sendTestNotice() {
  // 测试通知使用页面上当前填写的机器人地址，不依赖已保存的数据库配置
  const robot = (form.dingPush.dingRobot || '').trim()
  if (!robot) {
    message.warning('请先填写钉钉机器人地址')
    return
  }
  const now = new Date()
  // 必须用 JSON.stringify 生成合法 JSON：手工拼串中的换行会破坏 JSON，钉钉返回 40035
  const msg = JSON.stringify({
    msgtype: "markdown",
    markdown: {
      title: "go-stock " + now,
      text: "### go-stock test\n" + now
    },
    at: {
      isAtAll: true
    }
  })

  TestDingDingNotice(msg, robot).then(res => {
    if (res && res.includes('失败')) {
      message.error(res)
    } else {
      message.info(res)
    }
  })
}

function sendFeishuTestNotice() {
  // 测试通知使用页面上当前填写的机器人地址与签名密钥，不依赖已保存的数据库配置
  const robot = (form.feishuPush.feishuRobot || '').trim()
  if (!robot) {
    message.warning('请先填写飞书机器人地址')
    return
  }
  const secret = (form.feishuPush.feishuSecret || '').trim()
  let markdown = "### go-stock 飞书测试\n" + new Date()
  // 与后端 buildFeishuAtMarks 一致：all(@所有人) / users(@指定成员) / none(不@)
  const atMode = form.feishuPush.atMode || 'all'
  let atMarks = ''
  if (atMode === 'all') {
    atMarks = '<at id=all></at>\n'
  } else if (atMode === 'users') {
    const ids = (form.feishuPush.atUsers || '')
      .split(/[,，;；\s]+/)
      .map(id => id.replace(/[<>]/g, '').trim())
      .filter(Boolean)
    atMarks = ids.map(id => `<at id=${id}></at>`).join('') + (ids.length ? '\n' : '')
  }
  markdown = atMarks + markdown
  // 飞书卡片 JSON 2.0 协议：schema="2.0" + body.elements + markdown 元素
  // 文档：https://open.feishu.cn/document/feishu-cards/card-json-v2-components/content-components/rich-text
  let msg = JSON.stringify({
    msg_type: "interactive",
    card: {
      schema: "2.0",
      header: {
        title: {
          tag: "plain_text",
          content: "go-stock 飞书测试 " + new Date()
        }
      },
      body: {
        elements: [
          {
            tag: "markdown",
            content: markdown
          }
        ]
      }
    }
  })

  TestFeishuNotice(msg, robot, secret).then(res => {
    if (res && res.includes('失败')) {
      message.error(res)
    } else {
      message.info(res)
    }
  })
}

// 飞书应用机器人运行状态轮询。启动在后台协程里完成，页面不能只靠按钮返回值写死状态。
let feishuBotStatusTimer = null

async function refreshFeishuBotStatus(silent = false) {
  try {
    const res = String(await GetFeishuBotStatus() || '').trim().toLowerCase()
    form.feishuBot.status = res === 'running' ? 'running' : 'stopped'
    if (!silent) {
      message.info(res === 'running' ? '当前状态：运行中' : '当前状态：已停止')
    }
  } catch (e) {
    form.feishuBot.status = 'stopped'
    if (!silent) {
      message.error('查询状态失败：' + e)
    }
  }
}

// 飞书应用机器人控制函数（与 feishuPush 自定义机器人推送独立）
async function startFeishuBot() {
  // 先保存配置，确保最新 appID/appSecret/aiConfigId 已写入
  await props.saveConfig()
  try {
    const res = await StartFeishuBot()
    if (res && res.includes('失败')) {
      message.error(res)
    } else {
      message.success(res)
    }
  } catch (e) {
    message.error('启动失败：' + e)
  }
  // 长连接在后台协程里置为 running，稍后再查一次，避免刚返回时仍是 stopped
  await refreshFeishuBotStatus(true)
  setTimeout(() => refreshFeishuBotStatus(true), 500)
}

async function stopFeishuBot() {
  try {
    const res = await StopFeishuBot()
    message.success(res)
  } catch (e) {
    message.error('停止失败：' + e)
  }
  await refreshFeishuBotStatus(true)
}



function aiConfigOptions() {
  if (!props.form.openAI || !props.form.openAI.aiConfigs) {
    return []
  }
  return props.form.openAI.aiConfigs.map(c => ({
    label: `${c.name || '未命名'} [${c.modelName || '未指定'}]`,
    value: Number(c.ID) || 0
  }))
}

function promptTemplateOptions() {
  const opts = [{ label: '默认（不使用系统提示词）', value: 0 }]
  if (!props.promptTemplates || props.promptTemplates.length === 0) {
    return opts
  }
  props.promptTemplates.forEach(t => {
    const id = Number(t.ID ?? t.id) || 0
    if (id === 0) return
    const name = t.name ?? '未命名'
    const type = t.type ? ` [${t.type}]` : ''
    opts.push({ label: `${name}${type}`, value: id })
  })
  return opts
}

function agentModeOptions() {
  return [
    { label: '快速模式（React，多轮工具调用）', value: 'react' },
    { label: '规划模式（先规划再执行）', value: 'plan_execute' },
    { label: '深度模式（任务规划+子Agent委派）', value: 'deepagents' },
    { label: '直接模式（跳过Agent框架，直连OpenAI+工具调用）', value: 'direct' },
    { label: '自动（根据问题复杂度判断）', value: 'auto' }
  ]
}

onMounted(() => {
  refreshFeishuBotStatus(true)
  feishuBotStatusTimer = setInterval(() => refreshFeishuBotStatus(true), 2000)
})
onBeforeUnmount(() => {
  if (feishuBotStatusTimer) {
    clearInterval(feishuBotStatusTimer)
    feishuBotStatusTimer = null
  }
})

defineExpose({ refreshFeishuBotStatus })
</script>

<template>

          <n-grid :cols="24" :x-gap="20" :y-gap="4" style="text-align: left">
            <n-gi :span="24">
              <n-divider title-placement="left">提醒开关</n-divider>
            </n-gi>
            <n-gi :span="24">
              <div class="basic-switches">
                <div class="basic-switch-row">
                  <span>钉钉推送</span>
                  <n-switch v-model:value="form.dingPush.enable"/>
                </div>
                <div class="basic-switch-row">
                  <span>飞书推送</span>
                  <n-switch v-model:value="form.feishuPush.enable"/>
                </div>
                <div class="basic-switch-row">
                  <span>本地推送</span>
                  <n-switch v-model:value="form.localPush.enable"/>
                </div>
                <div class="basic-switch-row">
                  <span>项目公告和通知</span>
                  <n-switch v-model:value="form.enableDanmu"/>
                </div>
                <div class="basic-switch-row">
                  <span>滚动快讯</span>
                  <n-switch v-model:value="form.enableNews"/>
                </div>
                <div class="basic-switch-row">
                  <span>市场资讯提醒</span>
                  <n-switch v-model:value="form.enablePushNews"/>
                </div>
                <div class="basic-switch-row">
                  <span>
                    通达信异动
                    <HelpTip :lines="['沪深 A 股盘中异动每 30 秒合并为软件内提醒', '每次展示前 8 条及总数', '首次读取只建立基线，不推送历史异动']"/>
                  </span>
                  <n-switch v-model:value="form.tdxUnusualNotify"/>
                </div>
                <div v-if="form.enablePushNews" class="basic-switch-row">
                  <span>只提醒红字或关注个股</span>
                  <n-switch v-model:value="form.enableOnlyPushRedNews"/>
                </div>
              </div>
            </n-gi>

            <template v-if="form.dingPush.enable">
              <n-gi :span="24">
                <n-divider title-placement="left">钉钉推送</n-divider>
              </n-gi>
              <n-form-item-gi :span="24" label="机器人接口地址" path="dingPush.dingRobot">
                <n-input-group>
                  <n-input placeholder="请输入钉钉机器人接口地址" v-model:value="form.dingPush.dingRobot"/>
                  <n-button type="primary" @click="sendTestNotice">发送测试</n-button>
                </n-input-group>
              </n-form-item-gi>
            </template>

            <template v-if="form.feishuPush.enable">
              <n-gi :span="24">
                <n-divider title-placement="left">飞书推送</n-divider>
              </n-gi>
              <n-form-item-gi :span="12" label="机器人 Webhook" path="feishuPush.feishuRobot">
                <n-input placeholder="https://open.feishu.cn/open-apis/bot/v2/hook/..."
                         v-model:value="form.feishuPush.feishuRobot"/>
              </n-form-item-gi>
              <n-form-item-gi :span="12" label="签名校验 Secret" path="feishuPush.feishuSecret">
                <n-input-group>
                  <n-input type="password" show-password-on="click"
                           placeholder="可选，留空则不签名"
                           v-model:value="form.feishuPush.feishuSecret"/>
                  <n-button type="primary" @click="sendFeishuTestNotice">发送测试</n-button>
                </n-input-group>
              </n-form-item-gi>
              <n-form-item-gi :span="12" path="feishuPush.atMode">
                <template #label>
                  推送 @ 对象
                  <HelpTip :lines="['all：@所有人（默认）', 'users：@指定成员，需填 open_id', 'none：不 @ 任何人', '群里未开放 @所有人或成员无效时，会自动去掉 @ 标记后重试']"/>
                </template>
                <n-select v-model:value="form.feishuPush.atMode"
                          :options="[
                            {label: '@所有人（默认）', value: 'all'},
                            {label: '@指定成员', value: 'users'},
                            {label: '不 @ 任何人', value: 'none'}
                          ]"/>
              </n-form-item-gi>
              <n-form-item-gi :span="12" v-if="form.feishuPush.atMode === 'users'"
                              label="被 @ 成员 open_id" path="feishuPush.atUsers">
                <n-input placeholder="ou_xxx，多个用逗号、空格或换行分隔"
                         v-model:value="form.feishuPush.atUsers"/>
              </n-form-item-gi>
            </template>

            <n-gi :span="24">
              <n-divider title-placement="left">飞书应用机器人</n-divider>
            </n-gi>
            <n-gi :span="24">
              <div class="basic-switches">
                <div class="basic-switch-row">
                  <span>
                    启用应用机器人
                    <HelpTip :lines="['通过长连接接收飞书用户消息，由 AI Agent 自动回复', '与上方自定义机器人推送完全独立']"/>
                  </span>
                  <n-switch v-model:value="form.feishuBot.enable"/>
                </div>
              </div>
            </n-gi>

            <template v-if="form.feishuBot.enable">
              <n-form-item-gi :span="12" label="App ID" path="feishuBot.appId">
                <n-input placeholder="飞书应用 App ID（cli_xxx）" v-model:value="form.feishuBot.appId"/>
              </n-form-item-gi>
              <n-form-item-gi :span="12" label="App Secret" path="feishuBot.appSecret">
                <n-input type="password" show-password-on="click"
                         placeholder="飞书应用 App Secret" v-model:value="form.feishuBot.appSecret"/>
              </n-form-item-gi>
              <n-form-item-gi :span="12" label="AI 配置" path="feishuBot.aiConfigId">
                <n-select v-model:value="form.feishuBot.aiConfigId"
                          :options="aiConfigOptions()"
                          filterable
                          placeholder="选择 AI 模型服务配置"/>
              </n-form-item-gi>
              <n-form-item-gi :span="12" label="系统提示词" path="feishuBot.sysPromptId">
                <n-select v-model:value="form.feishuBot.sysPromptId"
                          :options="promptTemplateOptions()"
                          filterable
                          placeholder="选择系统提示词模板（可选）"/>
              </n-form-item-gi>
              <n-form-item-gi :span="12" label="Agent 模式" path="feishuBot.agentMode">
                <n-select v-model:value="form.feishuBot.agentMode" :options="agentModeOptions()"/>
              </n-form-item-gi>
              <n-form-item-gi :span="12" path="feishuBot.replyMode">
                <template #label>
                  回答形式
                  <HelpTip :lines="['自动按内容长短和表格选择', '图片失败会自动降级为卡片']"/>
                </template>
                <n-select v-model:value="form.feishuBot.replyMode"
                          :options="[
                            {label: '智能自动（推荐）', value: 'auto'},
                            {label: '始终图片', value: 'image'},
                            {label: 'Markdown 卡片', value: 'card'}
                          ]"/>
              </n-form-item-gi>
              <n-form-item-gi :span="12" path="feishuBot.asrConfigId">
                <template #label>
                  语音识别模型
                  <HelpTip :lines="['不选则复用上方 AI 模型配置', '语音消息需 OpenAI 兼容转录模型（如 whisper-1）']"/>
                </template>
                <n-select v-model:value="form.feishuBot.asrConfigId"
                          :options="aiConfigOptions()"
                          clearable
                          placeholder="不选则复用 AI 模型配置"/>
              </n-form-item-gi>
              <n-gi :span="24">
                <div class="basic-switches">
                  <div class="basic-switch-row">
                    <span>响应 @所有人<HelpTip :lines="['默认关闭，仅显式 @机器人 才回复']"/></span>
                    <n-switch v-model:value="form.feishuBot.allowMentionAll"/>
                  </div>
                  <div class="basic-switch-row">
                    <span>启用工具调用<HelpTip :lines="['关闭后走单轮对话，不调用工具']"/></span>
                    <n-switch v-model:value="form.feishuBot.enableTools"/>
                  </div>
                  <div class="basic-switch-row">
                    <span>深度思考<HelpTip :lines="['推理模型启用后输出思考过程']"/></span>
                    <n-switch v-model:value="form.feishuBot.thinking"/>
                  </div>
                  <div class="basic-switch-row">
                    <span>多轮记忆<HelpTip :lines="['开启后携带最近一轮对话上下文']"/></span>
                    <n-switch v-model:value="form.feishuBot.memoryEnable"/>
                  </div>
                </div>
              </n-gi>
              <n-gi :span="24">
                <n-space align="center" style="margin: 8px 0 4px">
                  <n-button type="primary" @click="startFeishuBot">启动机器人</n-button>
                  <n-button type="warning" @click="stopFeishuBot">停止机器人</n-button>
                  <n-button @click="refreshFeishuBotStatus">查询状态</n-button>
                  <n-tag :type="form.feishuBot.status === 'running' ? 'success' : 'default'">
                    {{ form.feishuBot.status === 'running' ? '运行中' : '已停止' }}
                  </n-tag>
                </n-space>
              </n-gi>
              <n-gi :span="24">
                <n-collapse>
                  <n-collapse-item title="配置步骤" name="feishu-bot-help">
                    <div class="settings-note">
                      1. 在飞书开放平台创建企业自建应用，获取 App ID 和 App Secret<br>
                      2. 启用「机器人」能力，添加事件订阅 im.message.receive_v1<br>
                      3. 事件订阅页选择「使用长连接接收事件」（无需公网 IP）<br>
                      4. 应用需发布并通过审核；权限需添加「获取用户发给机器人的单聊消息」「获取群组中所有消息」或「获取用户在群组中@机器人的消息」，收发图片/语音还需「获取消息中的资源文件」<br>
                      5. 单聊直接回复；群聊需 @机器人才会回复；多轮对话记忆按 sessionID 自动隔离<br>
                      6. 图片需在 AI 模型服务配置中开启「支持视觉理解」；语音需选择 OpenAI 兼容转录模型（接口：/v1/audio/transcriptions）<br>
                      文档：https://open.feishu.cn/document/server-side-sdk/golang-sdk-guide/handle-events
                    </div>
                  </n-collapse-item>
                </n-collapse>
              </n-gi>
            </template>

            <n-gi :span="24" style="text-align: right">
              <n-button size="small" @click="generateNotifyConfigQR">消息通知二维码</n-button>
            </n-gi>
          </n-grid>
</template>
