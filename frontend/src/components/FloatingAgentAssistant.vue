<template>
  <Transition name="fade">
    <div
      v-if="showButton"
      :class="['edge-trigger', {
        'edge-trigger-busy': hasBackgroundTask,
        'edge-trigger-floating': triggerFloating,
        'edge-trigger-dragging': triggerDragging,
        'edge-trigger-dock-left': !triggerFloating && triggerSide === 'left',
      }]"
      :style="triggerStyle"
      @pointerdown="onTriggerPointerDown"
      @click="onTriggerClick"
      :title="hasBackgroundTask ? 'go-stock AI Agent 助手正在后台分析...（按住可拖动）' : 'go-stock AI Agent 助手（按住可拖动）'"
    >
      <div class="edge-trigger-inner">
        <NIcon :component="SparklesOutline" size="18" />
        <span class="edge-trigger-text">AI助手</span>
        <div v-if="hasBackgroundTask" class="edge-trigger-badge" />
      </div>
    </div>
  </Transition>

  <!-- 右侧抽屉：常驻渲染（避免打开时挂载 DOM 卡顿），通过 class 切换滑入滑出 -->
  <div :class="['drawer-wrap', { 'drawer-open': panelVisible }]">
    <div class="drawer-mask" @click="closePanel" />
    <div class="drawer-panel" @click.stop>
        <NCard
          size="small"
          class="panel-card"
          :bordered="false"
          content-style="padding: 0; display: flex; flex-direction: column; min-height: 0; overflow: hidden;"
        >
          <template #header>
            <div class="panel-header">
              <span class="panel-title">go-stock AI Agent 助手</span>
              <div class="panel-actions">
                <NButton size="small" quaternary @click="createSession" title="开始新对话">
                  新对话
                </NButton>
                <AgentSessionMenu
                  v-model:show="sessionMenuVisible"
                  v-model:keyword="sessionKeyword"
                  v-model:renaming-title="renamingTitle"
                  :sessions="sessionOrder"
                  :active-session-id="activeSessionId"
                  :session-states="sessionStates"
                  :renaming-session-id="renamingSessionId"
                  @search="onSessionSearchInput"
                  @select="setActiveSession"
                  @rename-start="startRenameSession"
                  @rename-confirm="confirmRenameSession"
                  @rename-cancel="cancelRenameSession"
                  @pin="togglePinSession"
                  @delete="deleteSession"
                  @create="createSession"
                />
                <NButton
                  quaternary
                  circle
                  size="small"
                  :title="conclusionOnly ? '已开启只看结论（隐藏任务清单/步骤/工具调用/思考过程），点击关闭' : '只看结论：隐藏任务清单/步骤/工具调用/思考过程'"
                  @click="conclusionOnly = !conclusionOnly"
                >
                  <template #icon>
                    <NIcon :component="conclusionOnly ? EyeOffOutline : EyeOutline" :class="{ 'conclusion-only-active': conclusionOnly }" />
                  </template>
                </NButton>
                <NButton quaternary circle size="small" title="导出会话为 Markdown" @click="exportSessionMarkdown">
                  <template #icon>
                    <NIcon :component="DownloadOutline" />
                  </template>
                </NButton>
                <NDropdown trigger="click" :options="shareTargetOptions" :z-index="10010" @select="onShareHeaderSelect">
                  <NButton quaternary circle size="small" title="分享" :loading="shareLoading">
                    <template #icon>
                      <NIcon :component="ShareSocialOutline" />
                    </template>
                  </NButton>
                </NDropdown>
                <NButton quaternary circle size="small" title="关闭" @click="closePanel">
                  <template #icon>
                    <NIcon :component="CloseOutline" />
                  </template>
                </NButton>
              </div>
            </div>
          </template>

            <div class="chat-body">
            <Transition name="hint-fade">
              <div v-if="hintVisible" class="hint-bar">{{ hintText }}</div>
            </Transition>
            <div v-if="shareTipVisible" class="share-tip">
              <div class="share-tip-text">{{ shareTipText }}</div>
              <NButton size="tiny" quaternary class="share-tip-close" @click="shareTipVisible = false">关闭</NButton>
            </div>
            <NScrollbar ref="scrollbarRef" class="chat-scroll" @scroll="onMsgScroll">
              <div class="message-list">
                <MessageGroup
                  v-for="(group, groupIndex) in messageGroups"
                  :key="group.id"
                  :group="group"
                  :group-index="groupIndex"
                  :is-last="groupIndex === messageGroups.length - 1"
                  :is-stream-load="isStreamLoad"
                  :theme="theme"
                  :expanded="isGroupExpanded(groupIndex)"
                  :reasoning-map="reasoningExpandedMap"
                  :export-loading="exportImageKey === String(group.assistantIndex)"
                  :share-loading="shareLoading"
                  :conclusion-only="conclusionOnly"
                  :model-options="aiConfigOptions"
                  :current-model-id="aiConfigId"
                  @toggle-expand="toggleGroup"
                  @toggle-reasoning="toggleReasoning"
                  @edit="editUserMessage(group)"
                  @copy="copyAiContent(group.assistantMsg)"
                  @feedback="(r) => submitFeedback(group, r)"
                  @open-feedback="openFeedbackDialog(group)"
                  @export-image="(evt) => exportAiReplyImage(group.assistantIndex, evt)"
                  @export-md="exportGroupMarkdown(group)"
                  @share="(key) => onShareTargetSelect(key, group.assistantMsg)"
                  @regenerate="regenerateMessage(group)"
                  @regenerate-with-model="(mid) => regenerateMessage(group, mid)"
                  @open-report="openReportModal(group)"
                  @quote="quoteGroup(group)"
                  @md-html-changed="onMdHtmlChanged"
                />
              </div>
            </NScrollbar>
            <!-- 回到底部（参考 ChatGPT ↓ 按钮）：上翻阅读历史时出现，点击恢复跟随最新输出 -->
            <Transition name="hint-fade">
              <button v-if="userScrolledUp" class="scroll-bottom-btn" :class="{ dark: darkTheme }" title="回到底部（恢复跟随最新输出）" @click="scrollToBottom(true)">↓</button>
            </Transition>
            </div>

            <AgentChatFooter
              v-model:ai-config-id="aiConfigId"
              v-model:sys-prompt-id="sysPromptId"
              v-model:user-prompt-id="userPromptId"
              v-model:thinking-mode="thinkingMode"
              v-model:memory-mode="memoryMode"
              v-model:memory-count="memoryCount"
              v-model:agent-mode="agentMode"
              v-model:input-value="inputValue"
              v-model:image-url-input="imageUrlInput"
              v-model:skill-menu-index="skillMenuIndex"
              v-model:stock-menu-index="stockMenuIndex"
              :ai-config-options="aiConfigOptions"
              :sys-prompt-options="sysPromptOptions"
              :sys-prompt-disabled="sysPromptDisabled"
              :user-prompt-options="userPromptOptions"
              :memory-count-options="memoryCountOptions"
              :agent-mode-options="agentModeOptions"
              :selected-skills="selectedSkills"
              :pending-images="pendingImages"
              :turn-limit-reached="turnLimitReached"
              :max-session-turns="MAX_SESSION_TURNS"
              :dark-theme="darkTheme"
              :is-stream-load="isStreamLoad"
              :follow-up-chips="followUpChips"
              :quick-prompts="quickPrompts"
              :skill-menu-visible="skillMenuVisible"
              :slash-menu-items="slashMenuItems"
              :stock-menu-visible="stockMenuVisible"
              :stock-results="stockResults"
              :current-config-supports-vision="currentConfigSupportsVision"
              :max-image-count="MAX_IMAGE_COUNT"
              :can-send="canSend"
              @user-prompt-change="onUserPromptChange"
              @remove-skill="removeSkill"
              @remove-image="removePendingImage"
              @create-session="createSession"
              @send-follow-up="sendFollowUpChip"
              @send-quick="sendQuickPrompt"
              @select-slash="selectSlashItem"
              @select-stock="selectStockFromMenu"
              @files-selected="onImageFilesSelected"
              @add-image-url="addImageUrl"
              @input-update="onInputUpdate"
              @input-keydown="handleInputKeydown"
              @enter="onEnterKey"
              @paste="onPasteImage"
              @abort="abortStream(true)"
              @send="sendMessage"
            />
        </NCard>
      </div>
    </div>

  <AgentAssistantModals
    v-model:kline-show="klineModalShow"
    v-model:report-show="reportModalShow"
    v-model:feedback-show="feedbackDialogShow"
    v-model:feedback-reason-preset="feedbackReasonPreset"
    v-model:feedback-reason-text="feedbackReasonText"
    :kline-code="klineCode"
    :kline-name="klineName"
    :kline-chart-height="klineChartHeight"
    :dark-theme="darkTheme"
    :theme="theme"
    :report-title="reportModalTitle"
    :report-content="reportModalContent"
    :feedback-reason-options="feedbackReasonOptions"
    @kline-wrap="onKlineWrap"
    @copy-report="copyReportContent"
    @report-html-changed="scheduleGlobalLinkify"
    @feedback-submit="confirmFeedbackSubmit"
    @feedback-skip="submitFeedbackSkip"
  />
</template>

<script setup>
import { ref, computed, watch, nextTick, onMounted, onBeforeUnmount, onBeforeMount } from 'vue'
import { useRoute } from 'vue-router'
import { useEdgeTriggerDrag } from './useEdgeTriggerDrag'
import { NButton, NCard, NDropdown, NIcon, NScrollbar, useMessage } from 'naive-ui'
import {
  CloseOutline,
  SparklesOutline,
  ShareSocialOutline,
  EyeOutline,
  EyeOffOutline,
  DownloadOutline
} from '@vicons/ionicons5'
import { GetConfig } from '../../wailsjs/go/main/SystemService'
import { GetAiConfigs, GetPromptTemplates } from '../../wailsjs/go/main/AgentService'
import { EventsOff, EventsOn } from '../../wailsjs/runtime'
import { getEffectiveVip } from '../utils/vipStatus'
import MessageGroup from './agent/MessageGroup.vue'
import AgentSessionMenu from './agent/AgentSessionMenu.vue'
import AgentChatFooter from './agent/AgentChatFooter.vue'
import AgentAssistantModals from './agent/AgentAssistantModals.vue'
import { useAgentSessions } from './agent/useAgentSessions'
import { useAgentStream, AGENT_EVENT } from './agent/useAgentStream'
import { MAX_IMAGE_COUNT, useAgentImages } from './agent/useAgentImages'
import { useAgentStockLinks } from './agent/useAgentStockLinks'
import { useAgentShareExport } from './agent/useAgentShareExport'
import { useAgentComposer } from './agent/useAgentComposer'

const STORAGE_KEY_MODEL_ID = 'go-stock-agent-last-model-id'
const STORAGE_KEY_SYS_PROMPT_ID = 'go-stock-agent-last-sys-prompt-id'
const STORAGE_KEY_USER_PROMPT_ID = 'go-stock-agent-last-user-prompt-id'
const STORAGE_KEY_THINKING_MODE = 'go-stock-agent-thinking-mode'
const STORAGE_KEY_MEMORY_MODE = 'go-stock-agent-memory-mode'
const STORAGE_KEY_MEMORY_COUNT = 'go-stock-agent-memory-count'
const STORAGE_KEY_AGENT_MODE = 'go-stock-agent-mode'
const STORAGE_KEY_CONCLUSION_ONLY = 'go-stock-agent-conclusion-only'

// 从 localStorage 读取布尔值，默认 fallback
function loadBool(key, fallback) {
  const v = localStorage.getItem(key)
  if (v === null) return fallback
  return v === 'true'
}
function loadNum(key, fallback) {
  const v = localStorage.getItem(key)
  if (v === null || v === '') return fallback
  const n = Number(v)
  return Number.isNaN(n) ? fallback : n
}
// 校验缓存的 select 值是否在 options 中有效
function validateOption(value, options) {
  if (value == null) return null
  const isValid = options.some(o => o.value === value)
  return isValid ? value : null
}

const route = useRoute()
const message = useMessage()

const showButton = computed(() => route.name !== 'agent')

const panelVisible = ref(false)
const sessionMenuVisible = ref(false)
const inputValue = ref('')

// ===== 多会话状态仓库（阶段3拆分）：状态/列表/历史持久化在 useAgentSessions =====
// 流式事件处理与发送编排见 useAgentStream（在 aiConfigList 定义之后初始化，因其依赖配置 refs）
const sessionsApi = useAgentSessions({
  scrollToBottom,
  hooks: {
    // 删除会话前停止其流式格式化定时器（定时器由流处理模块持有，此处经钩子解耦）
    beforeDeleteSession: sid => stopFormatTimer(sid)
  }
})
const {
  sessionStates, sessionOrder, activeSessionId, sessionKeyword,
  sessionId, messages, isStreamLoad, reasoningExpandedMap,
  messageGroups, isGroupExpanded, toggleGroup, toggleReasoning,
  renamingSessionId, renamingTitle,
  startRenameSession, confirmRenameSession, cancelRenameSession, togglePinSession,
  refreshSessionList, onSessionSearchInput,
  setActiveSession, deleteSession, createSession, loadHistory, initDefaultExpanded
} = sessionsApi

const aiConfigOptions = ref([])
const aiConfigId = ref(null)

const sysPromptTemplates = ref([])
const sysPromptOptions = computed(() =>
  sysPromptTemplates.value.map(t => ({ label: t.name ?? '', value: t.ID ?? t.id }))
)
const sysPromptId = ref(null)

const followListRaw = ref([])
const aiConfigList = ref([]) // 原始 AI 配置列表，用于查询 supportVision

const userPromptTemplates = ref([])
const userPromptOptions = computed(() =>
  userPromptTemplates.value.map(t => ({ label: t.name ?? '', value: t.ID ?? t.id }))
)
const userPromptId = ref(null)
const thinkingMode = ref(loadBool(STORAGE_KEY_THINKING_MODE, true))
const memoryMode = ref(loadBool(STORAGE_KEY_MEMORY_MODE, false))
const memoryCount = ref(loadNum(STORAGE_KEY_MEMORY_COUNT, 1))
const memoryCountOptions = [
  { label: '1 条', value: 1 },
  { label: '2 条', value: 2 },
  { label: '3 条', value: 3 },
  { label: '4 条', value: 4 },
  { label: '5 条', value: 5 },
  { label: '10 条', value: 10 },
]
const agentMode = ref(localStorage.getItem(STORAGE_KEY_AGENT_MODE) || 'deepagents')
const agentModeOptions = [
  { label: '🤖 自动选择', value: 'auto' },
  { label: '⚡ 快速模式', value: 'react' },
  { label: '🧠 规划模式', value: 'plan_execute' },
  { label: '🔬 DeepAgents', value: 'deepagents' },
]

watch(agentMode, (val) => {
  if (val === 'react') showHint('⚡ 快速模式推荐使用DeepSeek最新版')
  else if (val === 'plan_execute') showHint('🧠 规划模式推荐使用GLM最新版')
  else if (val === 'deepagents') showHint('🔬 DeepAgents 模式内置任务规划与子Agent委派，适合复杂多步分析，推荐使用Claude/GLM最新版')
})

watch(aiConfigId, (val) => {
  // 默认使用规划模式，不因模型切换而改变 agentMode
  const label = modelLabelForConfig(val).toLowerCase()
  const labelCompact = label.replace(/[\s_-]/g, '')
  if (label.includes('deepseek-chat')) {
    thinkingMode.value = false
    showHint('deepseek-chat 不支持思考模式已关闭，当前使用规划模式')
  } else if (labelCompact.includes('glm5.1')) {
    thinkingMode.value = true
    showHint('GLM 5.1 已开启思考模式，当前使用规划模式')
  } else if (label.includes('deepseek')) {
    showHint('⚡ DeepSeek 当前使用规划模式')
  } else if (label.includes('glm')) {
    showHint('🧠 GLM 当前使用规划模式')
  }
})

function onUserPromptChange(id) {
  if (!id) return
  const t = userPromptTemplates.value.find(x => (x.ID ?? x.id) === id)
  if (t?.content) inputValue.value = t.content
}

const canSend = computed(() => !!inputValue.value.trim() || pendingImages.value.length > 0)

const {
  pendingImages,
  imageUrlInput,
  currentConfigSupportsVision,
  hasUploadingImage,
  onImageFilesSelected,
  addImageUrl,
  removePendingImage,
  onPasteImage,
} = useAgentImages({ message, aiConfigId, aiConfigOptions, aiConfigList })

const {
  skills,
  selectedSkillDirs,
  selectedSkills,
  skillMarker,
  skillMenuVisible,
  skillMenuIndex,
  sysPromptDisabled,
  loadSkills,
  slashMenuItems,
  selectSlashItem,
  stockMenuVisible,
  stockMenuIndex,
  stockResults,
  onInputUpdate,
  selectStockFromMenu,
  expandAtReferences,
  handleInputKeydown,
  onEnterKey,
  removeSkill,
} = useAgentComposer({ inputValue, showHint, followListRaw, sendMessage })

const {
  onAgentMessage,
  abortStream: abortStreamCore,
  dispatchAgentMessage, regenerateMessage, editUserMessage,
  stopFormatTimer,
  modelLabelForConfig
} = useAgentStream({
  sessions: sessionsApi,
  scrollToBottom,
  config: {
    aiConfigId, aiConfigOptions, sysPromptId, selectedSkillDirs,
    memoryMode, memoryCount, thinkingMode, agentMode,
    inputValue, pendingImages, panelVisible
  }
})

const scrollbarRef = ref(null)
// 流式期间用户是否主动上翻（距底 > 80px 视为翻阅历史）：true 时暂停自动滚底，避免输出抢占视角
const userScrolledUp = ref(false)

// 消息区滚动：实时判定用户位置；滚回底部附近自动恢复跟随
function onMsgScroll(e) {
  const el = e && e.target
  if (!el || typeof el.scrollHeight !== 'number') return
  const distToBottom = el.scrollHeight - el.scrollTop - el.clientHeight
  userScrolledUp.value = distToBottom > 80
}
const darkTheme = ref(false)
const hintVisible = ref(false)
const hintText = ref('')
let hintTimer = null

function showHint(text) {
  hintText.value = text
  hintVisible.value = true
  if (hintTimer) clearTimeout(hintTimer)
  hintTimer = setTimeout(() => { hintVisible.value = false }, 3000)
}
const vipLevel = ref(0)
/** 赞助码未生效原因，用于向用户解释为什么 VIP2 权益仍被拦截 */
const vipReason = ref('')
/** 在途的 VIP 校验请求：并发调用共享同一个 Promise，避免其中一次提前返回读到 vipLevel=0 */
let vipInflight = null
/** 上次 VIP 校验完成的时刻：打开面板时若已过期（赞助可能到期）则后台刷新，不阻塞打开 */
let vipCheckedAt = 0
const VIP_RECHECK_MS = 60 * 1000

// 有任一会话在后台运行且面板未打开时，边角触发按钮显示忙碌角标
const hasBackgroundTask = computed(() =>
  Object.values(sessionStates).some(s => s.isStreamLoad && s.sentFromFloating) && !panelVisible.value
)

const {
  klineModalShow,
  klineCode,
  klineName,
  klineChartHeight,
  onKlineWrap,
  STOCK_CODE_REGEX,
  parseStockCodeMatch,
  nameForCode,
  onMdHtmlChanged,
  scheduleGlobalLinkify,
  loadFollowListForLinks,
} = useAgentStockLinks({ message, followListRaw })

const {
  shareLoading,
  exportImageKey,
  shareTipVisible,
  shareTipText,
  copyAiContent,
  exportSessionMarkdown,
  exportGroupMarkdown,
  quoteGroup,
  submitFeedback,
  feedbackDialogShow,
  feedbackReasonPreset,
  feedbackReasonText,
  feedbackReasonOptions,
  openFeedbackDialog,
  confirmFeedbackSubmit,
  submitFeedbackSkip,
  shareTargetOptions,
  onShareTargetSelect,
  onShareHeaderSelect,
  getLastAssistantContent,
  exportAiReplyImage,
  reportModalShow,
  reportModalTitle,
  reportModalContent,
  openReportModal,
  copyReportContent,
} = useAgentShareExport({
  message,
  messages,
  sessionId,
  sessionOrder,
  activeSessionId,
  inputValue,
  showHint,
  darkTheme,
  agentMode,
})

// ---- 全局快捷键（参考 Raycast/ChatGPT）：Esc 收起面板、Ctrl+K 新建会话 ----
function onGlobalKeydown(e) {
  if (!panelVisible.value) return
  if (e.key === 'Escape') {
    // 菜单/弹层打开时优先由其自身处理 Esc，不收起面板
    if (skillMenuVisible.value || stockMenuVisible.value) return
    if (reportModalShow.value || feedbackDialogShow.value || klineModalShow.value) return
    closePanel()
  } else if ((e.ctrlKey || e.metaKey) && (e.key === 'k' || e.key === 'K')) {
    e.preventDefault()
    if (isStreamLoad.value) {
      message.warning('当前会话正在生成回答，请稍后再新建会话')
      return
    }
    createSession()
    showHint('已新建会话（Ctrl+K）')
  }
}

// 中断当前会话流：核心收尾在 useAgentStream.abortStream，这里负责 UI 提示
function abortStream(showTip = true, sid = activeSessionId.value) {
  const aborted = abortStreamCore(sid)
  if (aborted && showTip) {
    shareTipText.value = '已中断本次 AI 回答'
    shareTipVisible.value = true
  }
}

const theme = computed(() => (darkTheme.value ? 'dark' : 'light'))

function openPanel() {
  // 每次打开面板刷新 AI 配置列表：设置页的改动（如开启视觉理解）及时生效
  loadAiConfigs()
  panelVisible.value = true
  if (!activeSessionId.value) {
    createSession()
  }
  // 加载自选列表用于 AI 输出中识别股票名称
  loadFollowListForLinks()
  nextTick(() => {
    initDefaultExpanded()
    scrollToBottom(true)
  })
}

function closePanel() {
  panelVisible.value = false
}

async function ensureVipInfo() {
  // 统一走联网强校验 helper（服务端 VIP 权威判定，失败回退本地），返回结构与旧 GetEffectiveSponsorVip 一致。
  // 并发调用必须等待同一个在途请求，不能直接 return：否则调用方会在 vipLevel 仍为 0 时继续判断，误拦 VIP2 用户。
  // helper 内部已做并发去重与 5s 硬超时，此处 vipInflight 用于组件内多入口共享结果。
  if (vipInflight) return vipInflight
  vipInflight = (async () => {
    try {
      const res = await getEffectiveVip()
      const lvl = Number(res?.vipLevel ?? 0)
      const active = !!res?.active
      vipLevel.value = active && !Number.isNaN(lvl) ? lvl : 0
      vipReason.value = active ? '' : String(res?.reason ?? '')
    } catch (_) {
      vipLevel.value = 0
      vipReason.value = ''
    } finally {
      vipCheckedAt = Date.now()
    }
  })()
  try {
    await vipInflight
  } finally {
    vipInflight = null
  }
}

/**
 * 触发条拖拽：按住左键可任意拖动，拖离边缘变悬浮圆球，松手靠近左/右边缘
 * 吸附并恢复贴边竖条原型；位置持久化，重启恢复。
 */
const {
  floating: triggerFloating,
  dragging: triggerDragging,
  moved: triggerMoved,
  side: triggerSide,
  style: triggerStyle,
  onPointerDown: onTriggerPointerDown,
} = useEdgeTriggerDrag({ storageKey: 'go-stock.trigger.ai', defaultSide: 'right', defaultTopRatio: 0.5 })

/** 拖动结束后的 click 抑制：真实拖动不触发面板开关 */
function onTriggerClick() {
  if (triggerMoved.value) {
    triggerMoved.value = false
    return
  }
  togglePanel()
}

async function togglePanel() {
  if (!panelVisible.value) {
    // VIP 已在启动时预加载：正常打开直接用缓存结果，无 IPC 往返。
    // 仅在两种情况下等待：① 从未校验过（预热未赶上）；② 校验过期且在途刷新需读到最新结果。
    if (vipInflight) {
      await vipInflight
    } else if (Date.now() - vipCheckedAt > VIP_RECHECK_MS) {
      // 过期（赞助可能已到期）：同步重校验一次，避免已过期用户继续使用
      await ensureVipInfo()
    }
    if ((vipLevel.value ?? 0) < 2) {
      message.warning(vipReason.value
        ? `go-stock AI Agent 助手需要 VIP2 及以上有效赞助：${vipReason.value}`
        : 'go-stock AI Agent 助手功能仅对 VIP2 及以上赞助用户开放，请前往关于页面查看赞助方式。')
      return
    }
    openPanel()
  } else {
    closePanel()
  }
}

function scrollToBottom(force = false) {
  // 用户翻阅历史时不打扰；发送消息/切换会话/打开面板等场景 force=true 强制跟随
  // 流式跟随用瞬时滚动（auto）：平滑动画（smooth）在输出密集时会滞后于内容增长，
  // 瞬时距底距离被动画放大到超过 80px 阈值，被 onMsgScroll 误判为用户上翻而中断跟随
  if (!force && userScrolledUp.value) return
  nextTick(() => {
    scrollbarRef.value?.scrollTo({ top: 99999, behavior: force ? 'smooth' : 'auto' })
  })
}

// 单个会话最多允许的对话轮数（一轮 = 一条用户提问 + 一条 AI 回答）；
// 达到上限后拦截新提问并提醒用户新建会话。重新生成/编辑重发不增加轮次，不受此限制。
const MAX_SESSION_TURNS = 20
// 达到上限时在输入区常驻提示条 + 禁用发送，避免只拦截发送却没有任何可见提示
const turnLimitReached = computed(() => messageGroups.value.length >= MAX_SESSION_TURNS)

function sendMessage() {
  if (messageGroups.value.length >= MAX_SESSION_TURNS) {
    message.warning(`当前会话已达 ${MAX_SESSION_TURNS} 轮对话上限，请新建会话继续对话`)
    return
  }
  if (isStreamLoad.value) {
    abortStream(false)
  }
  if (hasUploadingImage.value) {
    message.warning('图片正在上传图床，请稍候再发送')
    return
  }
  let text = inputValue.value.trim()
  const images = pendingImages.value.map(i => i.url).filter(Boolean)
  if (!text && images.length === 0) {
    message.warning('请输入你的问题')
    return
  }
  // 视觉图片仅发送给开启了「视觉理解」的模型
  if (images.length > 0 && !currentConfigSupportsVision.value) {
    message.warning('当前模型未开启视觉理解，无法发送图片。请在「AI模型服务配置」中开启该选项，或删除图片后重试')
    return
  }
  // 纯图片提问时补充默认文本
  if (!text) text = '请分析这些图片'
  // 已选技能名（@技能名 标记）随消息文本一起提交；缓存恢复场景输入框可能没有标记，此处补齐
  const missingMarkers = selectedSkills.value
    .map(s => skillMarker(s.name))
    .filter(m => !text.includes(m))
  if (missingMarkers.length) {
    text = missingMarkers.join(' ') + ' ' + text
  }
  skillMenuVisible.value = false
  stockMenuVisible.value = false
  stockResults.value = []
  // @引用标记展开：@我的持仓/@我的自选股 替换为上下文数据块（引用在前、正文在后）
  text = expandAtReferences(text)
  dispatchAgentMessage(text, images)
}

// ---- 快捷指令：预设高频问题，点击后走 sendMessage 完整链路（含 VIP 校验/技能标记） ----
const quickPrompts = [
  { icon: '📊', label: '今日复盘', text: '帮我做今日A股复盘：大盘走势、领涨领跌板块、市场情绪和明日关注要点' },
  { icon: '⚡', label: '异动归因', text: '分析今天盘面异动板块的上涨原因和持续性' },
  { icon: '🔍', label: '分析个股', text: '帮我分析一只股票的投资价值，包括基本面、技术面和资金面（请告诉我股票名称或代码）' },
  { icon: '📰', label: '市场热点', text: '梳理当前市场热点事件、受益板块和相关机会' }
]

function sendQuickPrompt(p) {
  if (isStreamLoad.value) return
  inputValue.value = p.text
  sendMessage()
}

// ---- 只看结论模式（参考 Manus 行动时间线折叠）：隐藏任务清单/步骤/工具卡片/思考区，仅保留正文与报告 ----
const conclusionOnly = ref(loadBool(STORAGE_KEY_CONCLUSION_ONLY, false))
watch(conclusionOnly, (v) => localStorage.setItem(STORAGE_KEY_CONCLUSION_ONLY, String(v)))

// ---- 建议追问 chips（参考 ChatGPT/Kimi）：回复结束后按上下文生成一键追问 ----
// 客户端规则生成（不依赖模型输出解析）：从最后回复中提取股票代码生成标的类追问，
// 无标的时给通用追问（展开深度/总结要点/风险信号），流式开始时清空、结束时重建。
const followUpChips = ref([])

function extractCodesFromText(text) {
  const codes = []
  // 复制正则源避免共享 lastIndex 污染 linkify 逻辑（flags 同步保留 i 标志）
  const re = new RegExp(STOCK_CODE_REGEX.source, STOCK_CODE_REGEX.flags)
  let m
  while ((m = re.exec(text)) !== null) {
    const code = parseStockCodeMatch(m[0])
    if (!codes.includes(code)) codes.push(code)
    if (codes.length >= 2) break
  }
  return codes
}

function buildFollowUpChips() {
  followUpChips.value = []
  const last = getLastAssistantContent()
  if (!last) return
  const chips = []
  for (const code of extractCodesFromText(last)) {
    const label = nameForCode(code) || code
    if (chips.length === 0) {
      chips.push({ icon: '📈', label: `分析 ${label} K线`, text: `请分析 ${code} 的K线技术形态，判断当前趋势、关键支撑与压力位` })
    } else {
      chips.push({ icon: '💰', label: `查 ${label} 资金面`, text: `查一下 ${code} 的主力资金流向和近期龙虎榜动向` })
    }
    if (chips.length >= 2) break
  }
  chips.push({ icon: '⚠️', label: '风险与跟踪信号', text: '上面的分析有哪些主要风险点和需要持续跟踪的信号？' })
  followUpChips.value = chips.slice(0, 3)
}

function sendFollowUpChip(chip) {
  if (isStreamLoad.value) return
  inputValue.value = chip.text
  followUpChips.value = []
  sendMessage()
}

// 流结束（含重新生成/编辑重发）后按最新回复重建追问；开始新一轮流式时清空；切换会话时按该会话重建
watch(isStreamLoad, (loading, old) => {
  if (loading) {
    followUpChips.value = []
  } else if (old) {
    nextTick(() => buildFollowUpChips())
  }
})
// 切换会话时保存/恢复各自未发送的输入草稿（参考 Claude/Cursor），避免多会话草稿互相覆盖
watch(activeSessionId, (nv, ov) => {
  if (ov && sessionStates[ov]) sessionStates[ov].draft = inputValue.value
  inputValue.value = (nv && sessionStates[nv]?.draft) || ''
  followUpChips.value = []
  nextTick(() => buildFollowUpChips())
})

// 文本格式化与流式解析纯函数见 ./agent/format.js、./agent/streamParse.js（阶段1拆分）；
// 消息组渲染（含 sanitizeMd 及消息样式）已拆分至 ./agent/MessageGroup.vue（阶段2组件拆分）；
// 会话状态与历史持久化已拆分至 ./agent/useAgentSessions.js，
// 流式事件处理（onAgentMessage/工具卡片状态机/格式化定时器/发送编排）已拆分至 ./agent/useAgentStream.js（阶段3拆分）


function loadPromptTemplates() {
  GetPromptTemplates('', '').then(res => {
    const list = Array.isArray(res) ? res : []
    sysPromptTemplates.value = list.filter(t => t.type === '模型系统Prompt')
    userPromptTemplates.value = list.filter(t => t.type === '模型用户Prompt')
    // 恢复缓存的提示词选择（仅在尚未选择时恢复，避免覆盖用户当前会话的改动）
    if (sysPromptId.value == null) {
      const cachedSys = localStorage.getItem(STORAGE_KEY_SYS_PROMPT_ID)
      if (cachedSys) {
        const id = Number(cachedSys)
        sysPromptId.value = validateOption(id, sysPromptOptions.value)
      }
    }
    if (userPromptId.value == null) {
      const cachedUser = localStorage.getItem(STORAGE_KEY_USER_PROMPT_ID)
      if (cachedUser) {
        const id = Number(cachedUser)
        const valid = validateOption(id, userPromptOptions.value)
        if (valid != null) {
          userPromptId.value = valid
          // 自动填充输入框内容（与 onUserPromptChange 行为一致）
          onUserPromptChange(valid)
        }
      }
    }
  })
}

watch(panelVisible, (v) => {
  if (v) {
    loadPromptTemplates()
    loadSkills()
    nextTick(() => scrollToBottom(true))
  }
})

// 打开会话菜单时重置搜索并加载最近 10 条，保证默认只展示近期会话
watch(sessionMenuVisible, (v) => {
  if (v) {
    sessionKeyword.value = ''
    refreshSessionList('')
  }
})

onBeforeMount(() => {
  GetConfig().then(result => {
    darkTheme.value = result.darkTheme
  })
})

// 加载 AI 配置列表：挂载、每次打开面板、设置页保存（updateSettings 事件）后均会调用，
// 保证「AI模型服务配置」中开启视觉理解等变更及时反映到图片按钮与配置下拉。
function loadAiConfigs() {
  GetAiConfigs().then(res => {
    const list = Array.isArray(res) ? res : []
    aiConfigList.value = list
    aiConfigOptions.value = list.map((c, index) => {
      const id = c.ID != null ? Number(c.ID) : (c.id != null ? Number(c.id) : index)
      const name = c.name ?? c.Name ?? ''
      const modelName = c.modelName ?? c.ModelName ?? ''
      return {
        label: name + (modelName ? ' [' + modelName + ']' : '') + (c.supportVision ? ' [视觉]' : ''),
        value: id
      }
    })
    if (aiConfigOptions.value.length) {
      const lastModelId = localStorage.getItem(STORAGE_KEY_MODEL_ID)
      if (lastModelId) {
        const foundId = Number(lastModelId)
        const isValid = aiConfigOptions.value.some(opt => opt.value === foundId)
        aiConfigId.value = isValid ? foundId : aiConfigOptions.value[0].value
      } else {
        aiConfigId.value = aiConfigOptions.value[0].value
      }
    }
  })
}

onMounted(() => {
  EventsOn(AGENT_EVENT, onAgentMessage)
  // 设置页保存后广播 updateSettings：刷新配置列表（视觉理解开关等），并重新校验 VIP（赞助码可能刚变更）
  EventsOn('updateSettings', () => {
    loadAiConfigs()
    ensureVipInfo()
  })
  // 全局快捷键：Esc 收起面板 / Ctrl+K 新建会话（仅面板打开时生效，见 onGlobalKeydown）
  document.addEventListener('keydown', onGlobalKeydown)
  // 启动预加载：技能、VIP、配置、提示词，首次点击打开抽屉时无需等待。
  // VIP 走联网强校验 helper（服务端权威 + 失败回退本地），带 5s 硬超时，不阻塞启动；
  // 赞助码变更时由上面的 updateSettings 监听重新校验。
  loadSkills()
  ensureVipInfo()
  loadHistory()
  loadAiConfigs()
  loadPromptTemplates()
})

watch(aiConfigId, (newId) => {
  if (newId != null) {
    localStorage.setItem(STORAGE_KEY_MODEL_ID, String(newId))
  }
})

// 持久化其余执行参数，避免用户每次重新选择
watch(sysPromptId, (v) => {
  if (v != null) localStorage.setItem(STORAGE_KEY_SYS_PROMPT_ID, String(v))
})
watch(userPromptId, (v) => {
  if (v != null) localStorage.setItem(STORAGE_KEY_USER_PROMPT_ID, String(v))
})
watch(thinkingMode, (v) => localStorage.setItem(STORAGE_KEY_THINKING_MODE, String(v)))
watch(memoryMode, (v) => localStorage.setItem(STORAGE_KEY_MEMORY_MODE, String(v)))
watch(memoryCount, (v) => localStorage.setItem(STORAGE_KEY_MEMORY_COUNT, String(v)))
watch(agentMode, (v) => {
  if (v) localStorage.setItem(STORAGE_KEY_AGENT_MODE, v)
})

onBeforeUnmount(() => {
  EventsOff(AGENT_EVENT)
  EventsOff('updateSettings')
  document.removeEventListener('keydown', onGlobalKeydown)
})
</script>

<style scoped src="./agent/floating-agent-assistant.css"></style>
<style src="./agent/floating-agent-global.css"></style>
