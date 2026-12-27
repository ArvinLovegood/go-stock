<script setup>
import { GetAiConfigs } from '../../../wailsjs/go/main/AgentService'
import { SaveImage, SaveNewsAIMarkdown, ShareText } from '../../../wailsjs/go/main/SystemService'
import { shareToDanmuChat, isShareInFlight } from '../../utils/danmuShare'
import { klineAiStore, startKlineAiTask, abortKlineAiTask, ensureKlineAiStreamListener, getActiveKlineAiTask, createFollowUpBlock, persistKlineAiPrefs } from './aiAnalysisStore'
import { AsyncMdPreview } from '../../utils/mdEditorAsync'
import { NAlert, NButton, NDropdown, NDrawer, NDrawerContent, NFlex, NInput, NSelect, NSpin, NText, useMessage } from 'naive-ui'
import { computed, nextTick, ref, watch } from 'vue'

const props = defineProps({
  darkTheme: { type: Boolean, default: false },
  currentCode: { type: String, default: '' },
  currentName: { type: String, default: '' },
  mismatchName: { type: String, default: '' },
  emptyLabel: { type: String, default: '' },
  buildPrompt: { type: Function, required: true },
})

const message = useMessage()

// ===== AI 分析：把当前标的的行情/K线/板块快照交给 AI，判断位置与操作建议 =====
// 状态存放在模块级 klineAiStore（见 ./kline/aiAnalysisStore.js）：
// 多任务并行——每个分析任务独立存放在 store.tasks，关闭抽屉/切换页面/切换标的不影响后台任务；
// 面板通过 store.activeTaskId 在任务间切换查看。这里用 computed 桥接成本组件模板使用的名字。
const aiState = klineAiStore
const aiPanelShow = computed({
  get: () => aiState.show,
  set: v => { aiState.show = v },
})
/** 面板正在查看的任务 */
const aiActiveTask = computed(() => getActiveKlineAiTask())
/** 面板查看的任务与当前标的是否不同 */
const aiTaskMismatch = computed(() => {
  const t = aiActiveTask.value
  return !!(t && t.code && t.code !== props.currentCode)
})
/** 面板是否有可展示的任务 */
const aiPanelActive = computed(() => !!aiActiveTask.value)
/** 面板绑定当前任务的状态/输出 */
const aiLoading = computed(() => !!aiActiveTask.value?.loading)
const aiResult = computed(() => aiActiveTask.value?.result || '')
const aiStatus = computed(() => aiActiveTask.value?.status || '')
/** 任务切换下拉选项 */
const aiTaskOptions = computed(() => aiState.tasks.map(t => ({
  label: `${t.name || t.code}${t.loading ? '（分析中）' : t.status === '已中止' ? '（已中止）' : ''}`,
  value: t.id,
})))
const aiActiveTaskId = computed({
  get: () => aiState.activeTaskId,
  set: v => { aiState.activeTaskId = v },
})
const aiConfigs = computed(() => aiState.configs)
const aiConfigId = computed({
  get: () => aiState.configId,
  set: v => { aiState.configId = v },
})
const aiConfigOptions = computed(() => aiConfigs.value.map(c => ({ label: c.name, value: c.ID })))
const aiMode = computed({
  get: () => aiState.mode,
  set: v => { aiState.mode = v },
})
// 记住用户上次选择的模型/模式：变更即持久化，下次打开面板自动恢复
// 注意：必须在 aiConfigId/aiMode 声明之后——watch 的 sources 数组注册时立即求值，声明在前会触发 TDZ ReferenceError
watch([aiConfigId, aiMode], () => persistKlineAiPrefs())
const aiModeOptions = [
  // 图标与 AI 助手模式选择保持同款风格（⚡快速 🔬DeepAgents）
  { label: '⚡ 快速总结（不查数据）', value: 'summary' },
  { label: '🔧 带工具（可查实时数据）', value: 'tools' },
  { label: '💡 带工具+深度思考', value: 'deep' },
  { label: '🔬 DeepAgent（深度智能体）', value: 'deepagent' },
]
/** 抽屉宽度与 AI 助手抽屉一致：78vw，最大 1100px */
const aiDrawerWidth = computed(() => Math.round(Math.min(window.innerWidth * 0.78, 1100)))

/** 打开分析面板：不自动发起分析，先加载模型配置供选择 */
function openAiPanel() {
  aiPanelShow.value = true
  ensureKlineAiStreamListener()
  forceAiDrawerOnTop()
  if (!aiConfigs.value.length) {
    GetAiConfigs().then(list => {
      aiState.configs = list || []
      // 恢复上次选择的模型（localStorage）；已选模型不在列表中（配置被删）时回退到第一个
      const ids = aiState.configs.map(c => c.ID)
      if (!aiConfigId.value || !ids.includes(aiConfigId.value)) {
        aiConfigId.value = aiState.configs[0]?.ID || 0
      }
    }).catch(() => {})
  }
}

/**
 * 兜底强制置顶：本组件可能嵌在 AI 助手的 K线弹窗（NModal z-index=10010）内，
 * 实测此时抽屉容器仍可能被压在弹窗之下（naive-ui 容器分层在嵌套 teleport 场景不可靠）。
 * 打开抽屉后直接在 DOM 上找到本抽屉容器强制 z-index=10060（以模式选择器的标记类定位），
 * 多次重试覆盖 LazyTeleport 挂载与过渡动画的时序；无论容器落在 body 还是弹窗内都有效。
 */
/** 全量层级快照：body 下所有浮层容器的 z-index，用于定位盖住抽屉/菜单的元素 */
function logBodyLayers(tag) {
  const snapshot = Array.from(document.body.children)
    .map(el => {
      const cls = String(el.className || '').split(' ')[0] || el.tagName
      return `${cls}:${el.style.zIndex || getComputedStyle(el).zIndex}`
    })
    .join(' | ')
  console.warn(`[kline-ai] body layers (${tag}):`, snapshot)
}

function forceAiDrawerOnTop() {
  const apply = () => {
    document.querySelectorAll('.n-drawer-container').forEach(el => {
      if (!el.querySelector('.lw-ai-mode-select')) return
      const current = el.style.zIndex || getComputedStyle(el).zIndex
      if (current !== '10060') {
        console.warn('[kline-ai] force drawer container z-index:', current, '-> 10060, parent=', el.parentElement?.className || el.parentElement?.tagName)
        el.style.zIndex = '10060'
      }
      logBodyLayers('drawer open')
    })
  }
  nextTick(apply)
  setTimeout(apply, 100)
  setTimeout(apply, 400)
}

// 抽屉显隐日志：区分"抽屉被关闭"与"抽屉被遮挡"两种现象
watch(aiPanelShow, v => console.warn('[kline-ai] drawer show =', v))
// 下拉菜单开合日志：抓菜单打开瞬间的 body 层级快照，确认菜单是否被 teleport 出抽屉
function onAiMenuToggle(show) {
  if (!show) return
  console.warn('[kline-ai] select menu opened')
  nextTick(() => {
    logBodyLayers('menu open')
    // 精确诊断：抽屉容器/抽屉本体的几何与视觉状态（定位是否被 transform 移出屏幕、是否被隐藏）
    const dumpEl = el => {
      if (!el) return null
      const cs = getComputedStyle(el)
      const r = el.getBoundingClientRect()
      return { rect: [Math.round(r.x), Math.round(r.y), Math.round(r.width), Math.round(r.height)], display: cs.display, vis: cs.visibility, op: cs.opacity, transform: cs.transform, z: el.style.zIndex || cs.zIndex }
    }
    document.querySelectorAll('.n-drawer-container').forEach(el => {
      if (!el.querySelector('.lw-ai-mode-select')) return
      console.warn('[kline-ai] drawer container state:', dumpEl(el), 'drawer body:', dumpEl(el.querySelector('.n-drawer')))
    })
    // 命中检测：抽屉内容区中心点最上层是什么元素（直接回答"谁盖住了抽屉"）
    const drawers = Array.from(document.querySelectorAll('.n-drawer')).filter(el => el.querySelector('.lw-ai-mode-select'))
    if (drawers.length) {
      const r = drawers[0].getBoundingClientRect()
      const px = Math.round(r.x + r.width / 2), py = Math.round(r.y + Math.min(120, r.height / 2))
      console.warn('[kline-ai] hit-test at', [px, py], ':', document.elementsFromPoint(px, py).slice(0, 8).map(e => String(e.className && e.className.toString ? e.className.toString() : e.tagName).split(' ')[0]))
    }
    document.querySelectorAll('.n-base-select-menu').forEach(menu => {
      const follower = menu.closest('.v-binder-follower-container')
      const inDrawer = !!menu.closest('.n-drawer-container')
      console.warn('[kline-ai] select menu:', { inDrawer, followerParent: follower?.parentElement?.className || 'none', followerZ: follower?.style.zIndex || '?' })
    })
    console.warn('[kline-ai] menu count:', document.querySelectorAll('.n-base-select-menu').length)
  })
}

/** 开始分析：对当前标的发起新任务（多任务并行，不影响已有任务） */
async function startAiAnalysis() {
  const code = props.currentCode
  if (!code) return
  // 模型配置：优先用已选中的，未选则取列表第一个
  if (!aiConfigId.value && aiConfigs.value.length) {
    aiConfigId.value = aiConfigs.value[0].ID
  }
  if (!aiConfigId.value) {
    message.error('请先选择AI模型配置（可在设置中添加）')
    return
  }
  const cfgId = aiConfigId.value
  aiPanelShow.value = true
  ensureKlineAiStreamListener()
  const name = props.currentName || ''
  const prompt = props.buildPrompt()
  startKlineAiTask({ code, name, prompt, historyJson: '', cfgId })
}

/** 中止面板当前查看的分析任务（可取消底层请求） */
function abortAiAnalysis() {
  abortKlineAiTask()
}

// ==================== 导出与分享（参考资讯AI解读） ====================
const aiContentRef = ref(null)
/** 分享到聊天室的进行中状态：长文本转图片上传耗时，按钮 loading 防重复点击 */
const shareDanmuLoading = ref(false)

/** 构建导出/分享用的完整 Markdown 文本（主分析 + 全部追问），针对面板当前任务 */
function buildExportMarkdown() {
  const task = aiActiveTask.value
  const name = task?.name || props.currentName || ''
  const code = task?.code || props.currentCode
  let s = `# AI分析 · ${name}（${code}）\n\n`
  s += (task?.result || '') + '\n\n'
  ;(task?.followUps || []).forEach(b => {
    s += `**追问：** ${b.q}\n\n${b.a}\n\n`
  })
  s += '---\n\n以上内容由 go-stock AI 分析生成，仅供参考，不构成投资建议。\n\n'
  s += '[go-stock - AI赋能股票分析](https://github.com/ArvinLovegood/go-stock)\n'
  return s
}

/** 面板当前任务的导出文件名后缀 */
function aiExportNameSuffix() {
  const task = aiActiveTask.value
  return `AI分析-${task?.name || task?.code || props.currentName || props.currentCode}`
}

/** 导出 Markdown 文件（系统保存对话框） */
function saveAiMarkdown() {
  SaveNewsAIMarkdown(aiExportNameSuffix(), buildExportMarkdown()).then(result => {
    if (result && result.includes('已保存至')) {
      message.success(result)
    } else {
      message.info(result || '已取消保存')
    }
  }).catch(err => {
    message.error('导出Markdown失败: ' + (err?.message ?? err))
  })
}

/** 导出图片：对分析内容区整体截图（含追问），展开父级滚动限制后恢复 */
function saveAiImage() {
  const element = aiContentRef.value
  if (!element) {
    message.error('无法找到分析内容')
    return
  }
  const savedStyles = []
  let el = element
  while (el && el !== document.body) {
    const style = getComputedStyle(el)
    if (style.overflow === 'hidden' || style.overflowY === 'hidden' || style.overflowY === 'auto' || style.overflowY === 'scroll') {
      savedStyles.push({el, overflow: el.style.overflow, overflowY: el.style.overflowY, height: el.style.height, maxHeight: el.style.maxHeight, scrollTop: el.scrollTop})
      el.style.overflow = 'visible'
      el.style.overflowY = 'visible'
      el.style.height = 'auto'
      el.style.maxHeight = 'none'
      el.scrollTop = 0
    }
    el = el.parentElement
  }
  const restore = () => {
    savedStyles.forEach(({el, overflow, overflowY, height, maxHeight, scrollTop}) => {
      el.style.overflow = overflow
      el.style.overflowY = overflowY
      el.style.height = height
      el.style.maxHeight = maxHeight
      el.scrollTop = scrollTop
    })
  }
  nextTick(async () => {
    try {
      // 明暗主题检测：文字亮度高说明是暗色主题（浅色文字），背景应铺深色，否则浅色文字会隐形
      const previewEl = element.querySelector('.md-editor-preview') || element
      const rgb = (getComputedStyle(previewEl).color.match(/\d+/g) || []).map(Number)
      const luminance = rgb.length >= 3 ? 0.299 * rgb[0] + 0.587 * rgb[1] + 0.114 * rgb[2] : 0
      const isDark = props.darkTheme || luminance > 140
      const bg = isDark ? '#1e1e1e' : '#ffffff'
      const savedBg = element.style.background
      element.style.background = bg
      const {default: html2canvas} = await import('html2canvas')
      const canvas = await html2canvas(element, {
        useCORS: true,
        scale: 2,
        allowTaint: true,
        logging: false,
        backgroundColor: bg
      })
      element.style.background = savedBg
      restore()
      const base64 = canvas.toDataURL('image/png')
      const result = await SaveImage(aiExportNameSuffix(), base64)
      if (result) {
        message.success(result)
      }
    } catch (err) {
      restore()
      message.error('导出图片失败: ' + (err?.message ?? err))
    }
  })
}

/** 分享到弹幕聊天室：发送完整分析 Markdown（含追问） */
async function shareAiToDanmu() {
  if (isShareInFlight()) {
    message.warning('分享正在处理中，请稍候')
    return
  }
  shareDanmuLoading.value = true
  try {
    await shareToDanmuChat(buildExportMarkdown())
  } finally {
    shareDanmuLoading.value = false
  }
}

/** 分享到社区网站 */
function shareAiToCommunity() {
  ShareText(buildExportMarkdown(), aiExportNameSuffix()).then(result => {
    message.info(result || '分享失败')
  }).catch(err => {
    message.error('分享失败: ' + (err?.message ?? err))
  })
}

const aiShareTargetOptions = [
  { label: '分享到社区网站', key: 'community' },
  { label: '分享到项目公告和通知', key: 'danmu' },
]

function onAiShareTargetSelect(key) {
  if (key === 'danmu') {
    shareAiToDanmu()
  } else {
    shareAiToCommunity()
  }
}

// ==================== 追问（多轮上下文） ====================
/** 追问输入内容 */
const followUpInput = ref('')

// ===== 自动滚动：流式输出时内容区跟随最新内容 =====
const aiScrollRef = ref(null)
watch(
  () => {
    const t = aiActiveTask.value
    return [t?.result || '', (t?.followUps || []).map(b => b.a).join('\n'), aiActiveTaskId.value]
  },
  () => {
    // 仅在面板打开且流式输出中自动滚动，用户翻阅历史时不打扰
    if (!aiPanelShow.value || !aiLoading.value) return
    nextTick(() => {
      const el = aiScrollRef.value
      if (el) el.scrollTop = el.scrollHeight
    })
  },
)

// ===== 思考过程：默认折叠，展开后小区域自动滚动 =====
const aiThinkingExpanded = ref(false)
const aiThinkRef = ref(null)
// 切换任务时恢复折叠
watch(aiActiveTaskId, () => { aiThinkingExpanded.value = false })
/** 折叠条实时预览：思考内容最新一行（随流式增量实时刷新） */
const aiLatestThinkingLine = computed(() => {
  const s = (aiActiveTask.value?.thinking || '').trimEnd()
  if (!s) return ''
  const idx = s.lastIndexOf('\n')
  const line = (idx >= 0 ? s.slice(idx + 1) : s).trim()
  return line.length > 80 ? line.slice(0, 80) + '…' : line
})
watch(
  () => aiActiveTask.value?.thinking || '',
  () => {
    if (!aiPanelShow.value || !aiLoading.value || !aiThinkingExpanded.value) return
    nextTick(() => {
      const el = aiThinkRef.value
      if (el) el.scrollTop = el.scrollHeight
    })
  },
)

/** 构建追问用的多轮上下文（首轮快照提示词 + 主分析 + 历次追问） */
function buildFollowUpHistory(task) {
  const history = [{role: 'user', content: task.lastPrompt}]
  history.push({role: 'assistant', content: task.result})
  task.followUps.forEach(b => {
    history.push({role: 'user', content: "请基于以上分析与对话，回答我的追问：\n" + b.q})
    history.push({role: 'assistant', content: b.a})
  })
  return history
}

/** 追问思考块：最新一行预览（截断 80 字符） */
function fuThinkingPreview(s) {
  const str = (s || '').trimEnd()
  if (!str) return ''
  const idx = str.lastIndexOf('\n')
  const line = (idx >= 0 ? str.slice(idx + 1) : str).trim()
  return line.length > 80 ? line.slice(0, 80) + '…' : line
}

/** 追问思考是否输出中：该块是最后一轮且任务仍在追问流式输出 */
function fuThinkingActive(task, i) {
  return !!task && task.loading && task.followUpStreaming && i === task.followUps.length - 1
}

// 追问思考自动滚动：思考增量到达时，把最后一个展开的追问思考块滚到底部
watch(() => {
  const t = aiActiveTask.value
  const last = t?.followUps?.[t.followUps.length - 1]
  return last?.thinking || ''
}, () => {
  if (!aiPanelShow.value || !aiLoading.value) return
  nextTick(() => {
    const root = aiContentRef.value
    if (!root) return
    const bodies = root.querySelectorAll('.lw-ai-think__body--inner')
    const el = bodies[bodies.length - 1]
    // 仅对可见（已展开）的块滚动
    if (el && el.offsetParent !== null) el.scrollTop = el.scrollHeight
  })
})

/** 发送追问（Enter 触发）：针对面板当前查看的任务继续追问 */
function sendFollowUp() {  const task = aiActiveTask.value
  const q = followUpInput.value.trim()
  if (!task || !q || aiLoading.value) return
  if (!aiConfigId.value) {
    message.error('请先选择AI模型配置')
    return
  }
  followUpInput.value = ''
  ensureKlineAiStreamListener()
  task.followUps.push(createFollowUpBlock(q))
  task.followUpStreaming = true
  // 追问始终针对该任务自己的标的，多轮历史由该任务自身的对话构成
  startKlineAiTask({
    code: task.code,
    name: task.name,
    prompt: q,
    historyJson: JSON.stringify(buildFollowUpHistory(task)),
    cfgId: aiConfigId.value,
    task,
  })
}

/** 重新分析：重做面板当前查看的任务（替换旧任务条目） */
function restartActiveAiTask() {
  const task = aiActiveTask.value
  if (!task || task.loading) return
  if (!aiConfigId.value) {
    message.error('请先选择AI模型配置')
    return
  }
  startKlineAiTask({
    code: task.code,
    name: task.name,
    prompt: task.lastPrompt,
    historyJson: '',
    cfgId: aiConfigId.value,
    replaceTaskId: task.id,
  })
}

defineExpose({ open: openAiPanel })
</script>

<template>
  <!-- AI 分析抽屉：宽度与 AI 助手抽屉一致（78vw，最大 1100px）；多任务并行；先选模型/模式再手动发起 -->
  <!-- 显式 to="body"：组件嵌在 AI 助手弹窗内时必须保证抽屉容器 teleport 到 body（body 直接子元素才是 position:fixed + 独立层叠），否则会被困在弹窗容器内 -->
  <NDrawer v-model:show="aiPanelShow" :width="aiDrawerWidth" placement="right" :z-index="10030" to="body">
    <!-- body-content-style 关闭抽屉 body 的整体滚动，改为内部弹性布局：
         正式输出/思考区内部滚动，追问输入与导出/分享按钮始终固定在抽屉底部可见 -->
    <NDrawerContent
      :title="aiActiveTask ? `AI分析 · ${aiActiveTask.name || aiActiveTask.code}` : 'AI分析'"
      closable
      body-content-style="height: 100%; padding-bottom: 12px; overflow: hidden;"
    >
      <template #header-extra>
        <NFlex v-if="aiPanelActive" :size="6">
          <NButton v-if="aiLoading" size="tiny" type="error" secondary @click="abortAiAnalysis">停止</NButton>
          <NButton v-else size="tiny" secondary @click="restartActiveAiTask">重新分析</NButton>
        </NFlex>
      </template>
      <NFlex vertical :size="10" style="height: 100%; overflow: hidden">
        <!-- 控制行：任务切换（多任务） + 模型选择 + 分析模式 + 开始/停止分析 -->
        <NFlex :size="8" align="center" :wrap="false">
          <template v-if="aiState.tasks.length">
            <NText depth="3" style="font-size: 12px; white-space: nowrap">任务</NText>
            <!-- :to="false" 菜单原地渲染：抽屉嵌在 AI 助手 K线弹窗（独立层叠上下文）内时，
                 teleport 菜单会被传进弹窗 body 而压在抽屉下一层，原地渲染跟随抽屉自身层级 -->
            <NSelect
              v-model:value="aiActiveTaskId"
              :options="aiTaskOptions"
              :to="false"
              size="small"
              style="width: 150px"
              placeholder="选择任务"
              @update:show="onAiMenuToggle"
            />
          </template>
          <NText depth="3" style="font-size: 12px; white-space: nowrap">模型</NText>
          <NSelect
            v-model:value="aiConfigId"
            :options="aiConfigOptions"
            :to="false"
            size="small"
            style="flex: 1; min-width: 0"
            placeholder="选择AI模型"
            @update:show="onAiMenuToggle"
          />
          <NText depth="3" style="font-size: 12px; white-space: nowrap">模式</NText>
          <NSelect
            v-model:value="aiMode"
            :options="aiModeOptions"
            :to="false"
            class="lw-ai-mode-select"
            size="small"
            style="flex: 1; min-width: 0"
            @update:show="onAiMenuToggle"
          />
          <NButton size="small" type="primary" :disabled="!aiConfigId || aiLoading" @click="startAiAnalysis">
            开始分析
          </NButton>
          <!-- 中断当前任务：输出中常显 -->
          <NButton v-if="aiLoading" size="small" type="error" secondary @click="abortAiAnalysis">
            ■ 停止分析
          </NButton>
        </NFlex>
        <NFlex v-if="aiPanelActive" vertical :size="4">
          <NFlex :size="6" align="center">
            <!-- 思考状态图标：流式输出中转圈提示 -->
            <NSpin v-if="aiLoading" :size="12" />
            <NText :type="aiStatus === '分析完成' ? 'success' : aiStatus === '已中止' ? 'warning' : 'info'" style="font-size: 12px">
              {{ aiStatus }}
            </NText>
          </NFlex>
          <!-- 任务与当前标的不一致：醒目警示条，避免误把其他标的的分析当成当前标的 -->
          <NAlert v-if="aiTaskMismatch" type="warning" :show-icon="true" style="font-size: 12px; padding: 6px 10px; border-radius: 6px">
            当前查看的是「{{ aiActiveTask.name || aiActiveTask.code }}」的任务，与当前标的{{ mismatchName }}不同；可直接对当前标的一点「开始分析」并行新任务。
          </NAlert>
        </NFlex>
        <!-- 思考过程：与正式输出分离；默认折叠成一条，展开后小区域自动滚动（不参与导出/分享） -->
        <div
          v-if="aiPanelActive && aiActiveTask?.thinking"
          class="lw-ai-think"
          :class="{ 'lw-ai-think--dark': darkTheme }"
        >
          <div class="lw-ai-think__head" @click="aiThinkingExpanded = !aiThinkingExpanded">
            <NFlex :size="6" align="center" :wrap="false" style="flex: 1; min-width: 0">
              <NSpin v-if="aiLoading" :size="11" />
              <span style="white-space: nowrap">💭 思考过程{{ aiLoading ? '（输出中）' : '' }}</span>
              <!-- 折叠时实时预览思考内容的最新一行 -->
              <span v-if="aiLatestThinkingLine" class="lw-ai-think__preview">{{ aiLatestThinkingLine }}</span>
            </NFlex>
            <span class="lw-ai-think__toggle">{{ aiThinkingExpanded ? '收起 ▲' : '展开 ▼' }}</span>
          </div>
          <div v-show="aiThinkingExpanded" ref="aiThinkRef" class="lw-ai-think__body">{{ aiActiveTask.thinking }}</div>
        </div>
        <!-- 内容区：主分析 + 追问问答块（跟随面板选中的任务） -->
        <div v-if="aiPanelActive" ref="aiScrollRef" class="lw-ai-result" :class="{ 'lw-ai-result--dark': darkTheme }" style="flex: 1; min-height: 0">
          <div ref="aiContentRef">
            <AsyncMdPreview v-if="aiResult" :modelValue="aiResult" :theme="darkTheme ? 'dark' : 'light'" />
            <NText v-else-if="!aiLoading" depth="3">暂无分析结果，点击「开始分析」发起AI分析</NText>
            <div v-for="(b, i) in (aiActiveTask?.followUps || [])" :key="i" style="margin-top: 12px">
              <NAlert v-if="b.q" type="info" :bordered="false" style="padding: 6px 10px; font-size: 12.5px">
                <b>追问：</b>{{ b.q }}
              </NAlert>
              <!-- 追问思考：折叠在对应问题块内部，默认收起、标题实时预览最新一行 -->
              <div v-if="b.thinking" class="lw-ai-think lw-ai-think--inner" :class="{ 'lw-ai-think--dark': darkTheme }">
                <div class="lw-ai-think__head" @click="b.thinkOpen = !b.thinkOpen">
                  <NFlex :size="6" align="center" :wrap="false" style="flex: 1; min-width: 0">
                    <NSpin v-if="fuThinkingActive(aiActiveTask, i)" :size="11" />
                    <span style="white-space: nowrap">💭 追问思考{{ fuThinkingActive(aiActiveTask, i) ? '（输出中）' : '' }}</span>
                    <span v-if="fuThinkingPreview(b.thinking)" class="lw-ai-think__preview">{{ fuThinkingPreview(b.thinking) }}</span>
                  </NFlex>
                  <span class="lw-ai-think__toggle">{{ b.thinkOpen ? '收起 ▲' : '展开 ▼' }}</span>
                </div>
                <div v-show="b.thinkOpen" class="lw-ai-think__body lw-ai-think__body--inner">{{ b.thinking }}</div>
              </div>
              <AsyncMdPreview v-if="b.a" :modelValue="b.a" :theme="darkTheme ? 'dark' : 'light'" style="background: transparent" />
            </div>
          </div>
        </div>
        <div v-else class="lw-ai-result" :class="{ 'lw-ai-result--dark': darkTheme }" style="flex: 1; min-height: 0">
          <NText depth="3">暂无分析任务，点击「开始分析」对当前标（{{ emptyLabel }}）发起AI分析。</NText>
        </div>
        <!-- 追问输入：仅在展示分析内容、已有回答且未在流式输出中时显示 -->
        <div v-if="aiPanelActive && aiResult && !aiLoading" style="display: flex; align-items: stretch; gap: 8px">
          <NInput
            v-model:value="followUpInput"
            type="textarea"
            size="small"
            round
            placeholder="针对本次分析追问，如：跌破哪个价位必须止损？（Enter 发送，Shift+Enter 换行）"
            maxlength="500"
            :autosize="{ minRows: 2, maxRows: 6 }"
            style="flex: 1"
            @keydown.enter.prevent="sendFollowUp"
          />
          <NButton size="small" type="primary" style="height: auto" @click="sendFollowUp">追问</NButton>
        </div>
        <!-- 底部：导出/分享（左） + 免责声明（右）；仅展示分析内容时可用 -->
        <NFlex v-if="aiPanelActive" justify="space-between" align="center" :wrap="false">
          <NFlex :size="6" align="center" :wrap="false">
            <NButton size="tiny" type="info" :disabled="!aiResult || aiLoading" @click="saveAiImage">导出图片</NButton>
            <NButton size="tiny" type="info" :disabled="!aiResult || aiLoading" @click="saveAiMarkdown">Markdown</NButton>
            <NDropdown trigger="click" :options="aiShareTargetOptions" :to="false" @select="onAiShareTargetSelect">
              <NButton size="tiny" type="info" :loading="shareDanmuLoading" :disabled="!aiResult || aiLoading">分享</NButton>
            </NDropdown>
          </NFlex>
          <NText depth="3" style="font-size: 11px; white-space: nowrap">仅供参考，不构成投资建议</NText>
        </NFlex>
      </NFlex>
    </NDrawerContent>
  </NDrawer>
</template>

<style scoped>
/* AI 分析结果抽屉 */
.lw-ai-result {
  min-height: 200px;
  overflow-y: auto;
  /* 结果左对齐（参考资讯AI解读排版） */
  text-align: left;
}
.lw-ai-result--dark {
  background: #141414;
}
.lw-ai-result :deep(.md-editor-preview-wrapper) {
  padding: 0 4px;
  text-align: left;
}
.lw-ai-result :deep(.md-editor-preview) {
  font-size: 13px;
  line-height: 1.6;
  text-align: left;
}
/* 思考过程折叠区：默认一条，展开后小区域滚动；不参与导出/分享 */
.lw-ai-think {
  border: 1px solid #e2e8f0;
  border-radius: 6px;
  overflow: hidden;
  flex: 0 0 auto;
}
.lw-ai-think--dark {
  border-color: #27272a;
  background: #141414;
}
.lw-ai-think__head {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 5px 10px;
  font-size: 12px;
  cursor: pointer;
  user-select: none;
  background: rgba(148, 163, 184, 0.08);
  color: #64748b;
}
.lw-ai-think--dark .lw-ai-think__head {
  color: #94a3b8;
}
.lw-ai-think__toggle {
  font-size: 11px;
  opacity: 0.8;
  white-space: nowrap;
  margin-left: 8px;
}
.lw-ai-think__preview {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 11.5px;
  opacity: 0.85;
}
.lw-ai-think__body {
  max-height: 150px;
  overflow-y: auto;
  padding: 6px 10px;
  font-size: 12px;
  line-height: 1.5;
  color: #64748b;
  white-space: pre-wrap;
  word-break: break-word;
  text-align: left;
}
.lw-ai-think--dark .lw-ai-think__body {
  color: #94a3b8;
}
/* 追问块内部的思考折叠条：更紧凑 */
.lw-ai-think--inner {
  margin: 6px 0;
}
.lw-ai-think--inner .lw-ai-think__body {
  max-height: 120px;
}
</style>
