<script setup>
import HelpTip from './SettingsHelpTip.vue'
import { CheckSponsorCode } from '../../../wailsjs/go/main/SystemService'
import { useMessage } from 'naive-ui'
import './settings-panes.css'

defineProps({
  form: { type: Object, required: true },
  isCustomBuild: { type: Boolean, default: false },
  promptPlazaApiBaseOptions: { type: Array, required: true },
  plazaToken: { type: String, default: '' },
  plazaUser: { type: Object, default: null },
  plazaUserLoading: { type: Boolean, default: false },
  generateBasicConfigQR: { type: Function, required: true },
  fetchPlazaUser: { type: Function, required: true },
  handlePlazaLogout: { type: Function, required: true },
  openPlazaAuth: { type: Function, required: true },
})

const message = useMessage()

const updateChannelOptions = [
  { label: 'Release（稳定版）', value: 'release' },
  { label: 'Pre-release（预发布版）', value: 'pre' },
  { label: 'Dev（开发版）', value: 'dev' },
]
</script>

<template>

          <div class="basic-fit">
          <n-grid class="basic-fit-top" :cols="24" :x-gap="20" :y-gap="4" style="text-align: left">
            <n-gi :span="24">
              <n-divider title-placement="left">常规</n-divider>
            </n-gi>
            <n-gi :span="24">
              <div class="basic-switches">
                <div class="basic-switch-row">
                  <span>启动时更新基础信息</span>
                  <n-switch v-model:value="form.updateBasicInfoOnStart"/>
                </div>
                <div class="basic-switch-row">
                  <span>暗黑主题</span>
                  <n-switch v-model:value="form.darkTheme"/>
                </div>
                <div class="basic-switch-row">
                  <span>指数基金</span>
                  <n-switch v-model:value="form.enableFund"/>
                </div>
                <div v-if="!isCustomBuild" class="basic-switch-row">
                  <span>合约行情</span>
                  <n-switch v-model:value="form.enableContracts"/>
                </div>
              </div>
            </n-gi>
            <n-form-item-gi :span="6" label="数据刷新间隔" path="refreshInterval">
              <n-input-number v-model:value="form.refreshInterval" placeholder="间隔" style="width: 100%">
                <template #suffix>秒</template>
              </n-input-number>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="updateChannel">
              <template #label>
                更新通道
                <HelpTip :lines="['Release（稳定版）：仅接收正式发布版本，稳定性最高', 'Pre-release（预发布版）：包含预发布版本，可提前体验新功能', 'Dev（开发版）：包含所有可用版本，获取最新开发进度']"/>
              </template>
              <n-select v-model:value="form.updateChannel" :options="updateChannelOptions"/>
            </n-form-item-gi>
            <n-form-item-gi :span="10" label="浏览器安装路径" path="browserPath">
              <n-input type="text" placeholder="浏览器安装路径" v-model:value="form.browserPath" clearable/>
            </n-form-item-gi>

            <n-gi :span="24">
              <n-divider title-placement="left">数据源</n-divider>
            </n-gi>
            <n-form-item-gi :span="12" path="qgqpBId">
              <template #label>
                东财唯一标识
                <HelpTip :lines="['打开浏览器访问东财网站', '按 F12 打开开发人员工具，切到网络面板', '随便点开一个请求，复制 cookie 中 qgqp_b_id 的值']"/>
              </template>
              <n-input type="text" placeholder="qgqp_b_id" v-model:value="form.qgqpBId" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="12" path="iwencaiApiKey">
              <template #label>
                问财 API 密钥
                <HelpTip :lines="['访问同花顺问财开放平台 https://www.iwencai.com/skillhub', '注册并登录后，在控制台获取 API Key', '配置后可使用问财智能选股、行情查询、研报搜索']"/>
              </template>
              <n-input type="password" placeholder="同花顺问财开放平台 API Key" v-model:value="form.iwencaiApiKey" clearable show-password-on="click"/>
            </n-form-item-gi>
            <n-form-item-gi :span="12" path="emApiKey">
              <template #label>
                东财 AI 密钥
                <HelpTip :lines="['访问东方财富妙想 AI 平台获取 API Key', 'https://ai.eastmoney.com/mxClaw', '配置后可使用个股业绩点评']"/>
              </template>
              <n-input type="password" placeholder="东方财富 AI SaaS API Key" v-model:value="form.emApiKey" clearable show-password-on="click"/>
            </n-form-item-gi>
            <n-form-item-gi :span="12" path="deepSeekSearchApiKey">
              <template #label>
                DeepSeek 搜索密钥
                <HelpTip :lines="['在 https://platform.deepseek.com 创建 API Key', '配置后 AI 助手可联网搜索、抓取网页正文', '按成功请求次数计费，仅 AI 需要时才会调用']"/>
              </template>
              <n-input type="password" placeholder="api.deepseek.com 的 API Key" v-model:value="form.deepSeekSearchApiKey" clearable show-password-on="click"/>
            </n-form-item-gi>
            <n-form-item-gi :span="12" path="finCalApiKey">
              <template #label>
                FinCal API Key
                <HelpTip :lines="['用于判断美股当天是否休市，可选', '该服务自 2026-06-20 起需鉴权，未填写时休市检测失效', '免费申请：https://fincalapi.com/auth.html']"/>
              </template>
              <n-input type="password" show-password-on="click" placeholder="留空则美股休市检测不可用"
                       v-model:value="form.finCalApiKey" clearable/>
            </n-form-item-gi>

            <n-gi :span="24" style="text-align: right">
              <n-button size="small" @click="generateBasicConfigQR">基础配置二维码</n-button>
            </n-gi>

          </n-grid>
          <div class="basic-fit-bottom">
            <n-divider title-placement="left">社区账号</n-divider>
            <div class="basic-account-row">
            <div class="sponsor-code-box">
                <div class="sponsor-code-label">
                  <n-tag type="warning" size="small" :bordered="false" round>VIP</n-tag>
                  <span class="sponsor-code-label-text">赞助码</span>
                  <HelpTip :lines="['联系作者获取赞助码，激活 VIP 功能', '享受更多高级功能和优先支持']"/>
                </div>
                <div class="sponsor-code-field">
                  <n-input type="textarea" class="sponsor-code-input"
                           placeholder="填写后激活 VIP 高级功能"
                           :autosize="{ minRows: 3, maxRows: 4 }"
                           v-model:value="form.sponsorCode"/>
                  <n-button type="warning" strong class="sponsor-code-btn"
                            @click="CheckSponsorCode(form.sponsorCode).then((res) => {message.warning(res.msg)})">验证
                  </n-button>
                </div>
              </div>
            <div class="plaza-account-box">
                <div class="plaza-account-label">
                  <n-tag type="info" size="small" :bordered="false" round>账号</n-tag>
                  <span class="plaza-account-label-text">登录 / 注册</span>
                  <span class="plaza-account-label-sub">同步 VIP、分享与订阅提示词、技能</span>
                </div>
                <n-flex v-if="plazaToken" align="center" :size="10" style="flex-wrap: wrap">
                  <n-text strong style="font-size: 14px">{{ plazaUser?.nickname || plazaUser?.username || '已登录' }}</n-text>
                  <n-tag v-if="plazaUser?.vipLevel > 0" type="warning" size="small" :bordered="false" round>VIP{{ plazaUser.vipLevel }}</n-tag>
                  <n-text v-if="plazaUser?.email" depth="3" style="font-size: 12px">{{ plazaUser.email }}</n-text>
                  <n-button size="small" quaternary :loading="plazaUserLoading" @click="fetchPlazaUser">刷新</n-button>
                  <n-button size="small" type="error" ghost @click="handlePlazaLogout">退出登录</n-button>
                </n-flex>
                <n-flex v-else align="center" :size="10" style="flex-wrap: wrap">
                  <n-button type="primary" @click="openPlazaAuth('login')">登录</n-button>
                  <n-button @click="openPlazaAuth('register')">注册</n-button>
                  <n-text depth="3" style="font-size: 12px">注册需邮箱验证码，忘记密码可通过绑定邮箱找回</n-text>
                </n-flex>
                <n-form-item path="promptPlazaApiBase" :show-feedback="false" style="margin-top: 12px">
                  <template #label>
                    提示词广场地址
                    <HelpTip :lines="['可选不同域名，保存后生效', '选中地址不可用时自动回退备用域名']"/>
                  </template>
                  <n-select v-model:value="form.promptPlazaApiBase" :options="promptPlazaApiBaseOptions"/>
                </n-form-item>
              </div>
            </div>
          </div>
          </div>
</template>
