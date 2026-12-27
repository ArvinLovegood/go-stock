<script setup>
import { computed, onMounted, ref } from 'vue'
import { GetLocalAPIStatus, SetLocalAPIEnabled, SetLocalAPIWriteEnabled, SetLocalAPIDomains, RegenerateLocalAPIToken } from '../../../wailsjs/go/main/LocalAPIService'
import { useDialog, useMessage } from 'naive-ui'
import './settings-panes.css'

const message = useMessage()
const dialog = useDialog()

// ===== 本地接口（REST + MCP） =====
// 这一块是「对外能力」的开关与凭据管理：状态与工具清单来自后端 CurrentStatus()，
// 开关走独立接口即时生效，不参与页面底部的「保存设置」。
const localApi = ref(null)
const localApiLoading = ref(false)
const localApiSaving = ref(false)
const tokenVisible = ref(false)

const localApiReadTools = computed(() => (localApi.value?.tools || []).filter(t => (t.tier || (t.mutating ? 'write' : 'read')) === 'read'))
const localApiWriteTools = computed(() => (localApi.value?.tools || []).filter(t => (t.tier || (t.mutating ? 'write' : 'read')) === 'write'))
const localApiDangerTools = computed(() => (localApi.value?.tools || []).filter(t => (t.tier || (t.mutating ? 'write' : 'read')) === 'danger'))
// 业务域：后端按 opt-out 记录「关闭了哪些」，前端直接用 enabled 判断勾选状态。
const localApiDomains = computed(() => localApi.value?.domains || [])
const localApiDisabledDomains = computed(() => localApi.value?.disabledDomains || [])
const localApiDomainClosing = ref(false)
const tokenMasked = computed(() => {
  const t = localApi.value?.token || ''
  if (!t) return ''
  if (t.length <= 12) return '••••••••'
  return `${t.slice(0, 6)}••••••••${t.slice(-4)}`
})

async function loadLocalApiStatus() {
  localApiLoading.value = true
  try {
    localApi.value = await GetLocalAPIStatus()
  } catch (e) {
    message.error(`读取本地接口状态失败：${e}`)
  } finally {
    localApiLoading.value = false
  }
}

async function applyLocalApiEnabled(enable) {
  localApiSaving.value = true
  try {
    await SetLocalAPIEnabled(enable)
    message.success(enable ? '本地接口已开启' : '本地接口已关闭')
  } catch (e) {
    message.error(`${e}`)
  } finally {
    localApiSaving.value = false
    await loadLocalApiStatus()
  }
}

function toggleLocalApi(enable) {
  if (!enable) {
    applyLocalApiEnabled(false)
    return
  }
  dialog.warning({
    title: '开启本地接口',
    content: '开启后，本机程序可用 token 访问行情、自选、AI 推荐等数据；接口只监听 127.0.0.1，不会暴露到局域网。确定开启？',
    positiveText: '开启',
    negativeText: '取消',
    onPositiveClick: () => applyLocalApiEnabled(true),
  })
}

async function applyLocalApiWrite(enable) {
  localApiSaving.value = true
  try {
    await SetLocalAPIWriteEnabled(enable)
    message.success(enable ? '写权限已开启' : '写权限已关闭')
  } catch (e) {
    message.error(`${e}`)
  } finally {
    localApiSaving.value = false
    await loadLocalApiStatus()
  }
}

function toggleLocalApiWrite(enable) {
  if (!enable) {
    applyLocalApiWrite(false)
    return
  }
  dialog.warning({
    title: '开启写权限',
    content: '开启后，持有 token 的本机程序可以新建、修改、删除提示词模板与技能、自选分组与概念、交易计划，并可向钉钉/飞书推送消息，这会直接影响后续 AI 分析结果与通知。只在需要外部程序管理数据时开启。',
    positiveText: '确定开启',
    negativeText: '取消',
    onPositiveClick: () => applyLocalApiWrite(true),
  })
}

/**
 * 域订阅是 opt-out：只把"关闭的域"发给后端，空数组表示全部启用。
 * 切换即时生效（不参与底部保存），因为它是能力边界而不是普通配置项。
 */
async function applyLocalApiDomains(disabled) {
  localApiDomainClosing.value = true
  try {
    await SetLocalAPIDomains(disabled)
    const n = disabled.length
    message.success(n === 0 ? '已启用全部业务域' : `已关闭 ${n} 个业务域`)
  } catch (e) {
    message.error(`${e}`)
  } finally {
    localApiDomainClosing.value = false
    await loadLocalApiStatus()
  }
}

function toggleLocalApiDomain(key, enable) {
  const next = new Set(localApiDisabledDomains.value)
  if (enable) next.delete(key)
  else next.add(key)
  applyLocalApiDomains([...next])
}

/** 预设：全部启用；或只保留"看数据 + 选股 + AI"这类常用域，把配置/推送/交易能力关掉。 */
function setLocalApiDomainPreset(preset) {
  if (preset === 'all') {
    applyLocalApiDomains([])
    return
  }
  const keep = new Set(['quote', 'market', 'select', 'research', 'ai'])
  const disabled = localApiDomains.value.map(d => d.key).filter(k => !keep.has(k))
  dialog.warning({
    title: '切换到精简订阅',
    content: '将关闭资讯、基金与其它品种、知识与记忆、配置与自选数据、消息推送、数字货币、系统与联网这些域。'
      + '关掉「配置与自选数据」后，外部程序将看不到提示词模板与技能接口。确定切换？',
    positiveText: '切换',
    negativeText: '取消',
    onPositiveClick: () => applyLocalApiDomains(disabled),
  })
}

async function copyLocalApiText(text, label) {
  if (!text) return
  try {
    await navigator.clipboard.writeText(text)
    message.success(`${label}已复制`)
  } catch (e) {
    message.error('复制失败，请手动选中复制')
  }
}

function regenerateLocalApiToken() {
  dialog.warning({
    title: '重置访问 token',
    content: '重置后旧 token 立即失效，已经接入的 MCP 客户端与脚本需要更新为新 token。确定重置？',
    positiveText: '重置',
    negativeText: '取消',
    onPositiveClick: async () => {
      try {
        await RegenerateLocalAPIToken()
        tokenVisible.value = false
        message.success('token 已重置')
      } catch (e) {
        message.error(`${e}`)
      } finally {
        await loadLocalApiStatus()
      }
    },
  })
}



onMounted(() => {
  loadLocalApiStatus()
})
</script>

<template>

        <!-- 开关即时生效，不参与底部「保存设置」 -->
          <n-grid :cols="24" :x-gap="20" :y-gap="8" style="text-align: left">
            <n-gi :span="24">
              <p class="settings-note">
                在 127.0.0.1 上提供 REST 与 MCP，供本机程序调用与桌面端 AI 相同的工具。服务只监听回环地址，不会暴露到局域网。
              </p>
            </n-gi>
            <n-gi v-if="localApi?.envLocked" :span="24">
              <n-alert type="warning" :bordered="false">
                {{ localApi.envLockedReason }}，设置页的开关不再生效；请调整环境变量后重启应用。
              </n-alert>
            </n-gi>
            <n-gi v-if="localApi?.lastError" :span="24">
              <n-alert type="error" :bordered="false" title="上次启动失败">
                {{ localApi.lastError }}
              </n-alert>
            </n-gi>
            <n-gi :span="24">
              <n-divider title-placement="left">服务</n-divider>
            </n-gi>
            <n-gi :span="24">
              <div class="basic-switches">
                <div class="basic-switch-row">
                  <span>
                    服务状态
                    <n-tag :type="localApi?.running ? 'success' : 'default'" size="small" :bordered="false" style="margin-left: 8px">
                      {{ localApi?.running ? '运行中' : '已停止' }}
                    </n-tag>
                    <n-text v-if="localApi?.running && localApi?.uptime" depth="3" style="font-size: 12px; margin-left: 8px">
                      {{ localApi.uptime }}
                    </n-text>
                  </span>
                  <n-button size="small" :loading="localApiLoading" @click="loadLocalApiStatus">刷新</n-button>
                </div>
                <div class="basic-switch-row">
                  <span>启用本地接口</span>
                  <n-switch :value="!!localApi?.enabled"
                            :disabled="localApiSaving || localApiLoading || !!localApi?.envLocked"
                            @update:value="toggleLocalApi"/>
                </div>
                <div class="basic-switch-row">
                  <span>
                    允许写入
                    <n-tag v-if="localApi?.writeEnabled" type="warning" size="small" :bordered="false" style="margin-left: 8px">已开启</n-tag>
                  </span>
                  <n-switch :value="!!localApi?.writeEnabled"
                            :disabled="localApiSaving || localApiLoading || !!localApi?.envLocked"
                            @update:value="toggleLocalApiWrite"/>
                </div>
              </div>
            </n-gi>

            <n-gi :span="24">
              <n-divider title-placement="left">连接信息</n-divider>
            </n-gi>
              <n-form-item-gi :span="12" label="REST 地址">
                <n-input :value="localApi?.baseUrl || ''" readonly placeholder="服务未运行">
                  <template #suffix>
                    <n-button text size="tiny" :disabled="!localApi?.baseUrl"
                              @click="copyLocalApiText(localApi?.baseUrl, 'REST 地址')">复制
                    </n-button>
                  </template>
                </n-input>
              </n-form-item-gi>
              <n-form-item-gi :span="12" label="MCP 地址">
                <n-input :value="localApi?.mcpUrl || ''" readonly placeholder="服务未运行">
                  <template #suffix>
                    <n-button text size="tiny" :disabled="!localApi?.mcpUrl"
                              @click="copyLocalApiText(localApi?.mcpUrl, 'MCP 地址')">复制
                    </n-button>
                  </template>
                </n-input>
              </n-form-item-gi>
              <n-form-item-gi :span="18" label="访问 token">
                <n-input :value="tokenVisible ? (localApi?.token || '') : tokenMasked" readonly placeholder="服务未运行">
                  <template #suffix>
                    <n-space :size="4">
                      <n-button text size="tiny" :disabled="!localApi?.token"
                                @click="tokenVisible = !tokenVisible">{{ tokenVisible ? '隐藏' : '显示' }}
                      </n-button>
                      <n-button text size="tiny" :disabled="!localApi?.token"
                                @click="copyLocalApiText(localApi?.token, 'token')">复制
                      </n-button>
                    </n-space>
                  </template>
                </n-input>
              </n-form-item-gi>
              <n-form-item-gi :span="6" label=" ">
                <n-button size="small" type="warning" secondary :disabled="!localApi?.running"
                          @click="regenerateLocalApiToken">重置 token
                </n-button>
              </n-form-item-gi>

            <n-gi :span="24">
              <n-divider title-placement="left">业务域</n-divider>
            </n-gi>
            <n-gi :span="24">
              <n-space align="center" :size="8" style="flex-wrap: wrap; margin-bottom: 8px">
                <n-text depth="3" style="font-size: 12px">
                  关掉的域不会出现在工具列表里，直接调用返回 403；改动即时生效。
                </n-text>
                <n-button text size="tiny" :disabled="localApiDomainClosing || localApiLoading || !localApi?.running"
                          @click="setLocalApiDomainPreset('all')">全部启用
                </n-button>
                <n-button text size="tiny" :disabled="localApiDomainClosing || localApiLoading || !localApi?.running"
                          @click="setLocalApiDomainPreset('lean')">精简订阅
                </n-button>
              </n-space>
              <div class="basic-domains">
                <div v-for="d in localApiDomains" :key="d.key" class="basic-domain">
                  <n-checkbox :checked="!!d.enabled"
                              :disabled="localApiDomainClosing || localApiLoading || !localApi?.running"
                              @update:checked="v => toggleLocalApiDomain(d.key, v)">
                    <n-text style="font-size: 13px">{{ d.name }}</n-text>
                    <n-text depth="3" style="font-size: 11px; margin-left: 6px">
                      {{ d.enabledToolCount }}/{{ d.toolCount }}
                    </n-text>
                  </n-checkbox>
                  <div class="settings-note">{{ d.desc }}</div>
                </div>
              </div>
              <p class="settings-note">
                数字是「当前可用 / 该域工具总数」。写权限或高危开关关闭时可用数会小于总数，那是权限在生效。关掉的域即使重新开写权限也不会出现。
              </p>
            </n-gi>

            <n-gi :span="24">
            <n-collapse>
              <n-collapse-item :title="`只读工具（${localApiReadTools.length}）`" name="read">
                <n-space :size="6">
                  <n-tag v-for="t in localApiReadTools" :key="t.name" size="small" :bordered="false"
                         :title="t.description">
                    {{ t.title }}
                  </n-tag>
                </n-space>
              </n-collapse-item>
              <n-collapse-item :title="`写入工具（${localApiWriteTools.length}）`" name="write">
                <n-space :size="6">
                  <n-tag v-for="t in localApiWriteTools" :key="t.name" size="small" :bordered="false"
                         :type="t.enabled ? 'warning' : 'default'" :title="t.description">
                    {{ t.title }}
                  </n-tag>
                </n-space>
                <n-text depth="3" style="font-size: 12px; display: block; margin-top: 8px">
                  开启写权限后，这些工具才会出现在 MCP 客户端的 tools/list 里；关闭时客户端看不到它们。
                </n-text>
              </n-collapse-item>
              <n-collapse-item :title="`高危工具（${localApiDangerTools.length}，默认不开放）`" name="danger">
                <n-space :size="6">
                  <n-tag v-for="t in localApiDangerTools" :key="t.name" size="small" :bordered="false"
                         :type="t.enabled ? 'error' : 'default'" :title="t.riskNote || t.description">
                    {{ t.title }}
                  </n-tag>
                </n-space>
                <n-text depth="3" style="font-size: 12px; display: block; margin-top: 8px">
                  涉及真实资金下单、本地文件写入与 MCP 服务配置变更，没有设置页开关：
                  需要设置环境变量 <n-text code>{{ localApi?.dangerToggle || 'GO_STOCK_LOCAL_API_DANGEROUS=1' }}</n-text> 后重启应用才会暴露。
                  {{ localApi?.dangerEnabled ? '当前已开放，请确认只有可信程序持有 token。' : '当前未开放。' }}
                </n-text>
              </n-collapse-item>
            </n-collapse>
            </n-gi>
            <n-gi :span="24">
              <p class="settings-note">
                配置文件：{{ localApi?.configPath || '-' }}<br>
                状态文件（含 token，权限 0600）：{{ localApi?.statePath || '-' }}
              </p>
            </n-gi>
          </n-grid>
</template>
