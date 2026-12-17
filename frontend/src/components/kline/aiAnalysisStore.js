import { reactive } from 'vue'
import { AskAIAnalysisStream, AbortKlineAI } from '../../../wailsjs/go/main/AgentService'
import { EventsOn } from '../../../wailsjs/runtime'

/**
 * K线AI分析全局会话 store（模块级单例，多任务并行）。
 *
 * 为什么放模块级：K线弹窗关闭时组件会被销毁，组件内 ref 无法存活；
 * 分析流由后端独立 goroutine 驱动（klineAIStream 事件，增量携带 taskId），
 * 只要前端有人监听就能持续收增量。状态放这里后：
 * - 分析中关闭抽屉/切换页面/切换股票，AI 继续在后台跑，重新打开面板自动恢复；
 * - 允许多个标的同时分析，任务列表互不影响，面板可在任务间切换查看。
 */
export const klineAiStore = reactive({
  /** 抽屉显示 */
  show: false,
  /** 任务列表（并行多任务，新任务插最前） */
  tasks: [],
  /** 当前面板正在查看的任务 ID */
  activeTaskId: 0,
  /** AI 模型配置列表与当前选中 ID（跨会话保留选择） */
  configs: [],
  configId: 0,
  /** 分析模式：summary=快速总结 / tools=带工具 / deep=带工具+深度思考 / deepagent=DeepAgent 深度智能体 */
  mode: 'tools',
})

// ===== 记住上次选择的模型与模式（localStorage 持久化） =====
const LS_KLINE_AI_CONFIG_KEY = 'klineAi.configId'
const LS_KLINE_AI_MODE_KEY = 'klineAi.mode'
try {
  const savedConfigId = Number(localStorage.getItem(LS_KLINE_AI_CONFIG_KEY)) || 0
  if (savedConfigId) klineAiStore.configId = savedConfigId
  const savedMode = localStorage.getItem(LS_KLINE_AI_MODE_KEY)
  if (savedMode && ['summary', 'tools', 'deep', 'deepagent'].includes(savedMode)) klineAiStore.mode = savedMode
} catch {}

/** 持久化当前模型/模式选择 */
export function persistKlineAiPrefs() {
  try {
    localStorage.setItem(LS_KLINE_AI_CONFIG_KEY, String(klineAiStore.configId || ''))
    localStorage.setItem(LS_KLINE_AI_MODE_KEY, klineAiStore.mode)
  } catch {}
}

/** 单任务上限（超出时清理最早完成的任务），防止列表无限增长 */
const MAX_TASKS = 20
let nextTaskId = 1

// 后端流 taskId → 前端任务映射：后端 seq 独立计数（每次流 +1），
// 与前端任务 id 是两套体系，追问复用前端任务时二者必然错位，
// 事件路由必须以 AskAIAnalysisStream 返回的真实后端 taskId 为准
const taskByBackendId = new Map()
// 后端 taskId 已发出增量但 promise 尚未 resolve（绑定未完成）时的兜底缓冲
const pendingByBackendId = new Map()

/** 获取当前面板查看的任务 */
export function getActiveKlineAiTask() {
  return klineAiStore.tasks.find(t => t.id === klineAiStore.activeTaskId) || null
}

/** 追问问答块：思考（reasoning）折叠在对应问题块内部，不与主分析思考混排 */
export function createFollowUpBlock(q) {
  return reactive({ q, a: '', thinking: '', thinkOpen: false })
}

/** 创建任务对象 */
function createTask({ code, name, prompt, historyJson }) {
  const task = reactive({
    id: nextTaskId++,
    code,
    name,
    status: '正在连接AI服务...',
    /** 正式输出 Markdown（content/extraContent 增量累计） */
    result: '',
    /** 思考过程（reasoning_content 增量累计，与正式输出分离展示） */
    thinking: '',
    followUps: [],
    followUpStreaming: false,
    /** 后端流任务 ID（AskAIAnalysisStream 返回值），事件路由与中止均使用它 */
    backendTaskId: 0,
    loading: true,
    /** 首轮提示词 / 上一次追问的上下文基线：追问时构建多轮历史 */
    lastPrompt: prompt,
    historyJson,
    createdAt: Date.now(),
  })
  // 超出上限时清理最早完成的任务
  if (klineAiStore.tasks.length >= MAX_TASKS) {
    const idx = klineAiStore.tasks.findIndex(t => !t.loading)
    if (idx >= 0) klineAiStore.tasks.splice(idx, 1)
  }
  klineAiStore.tasks.unshift(task)
  klineAiStore.activeTaskId = task.id
  return task
}

/**
 * 发起分析/追问（并行多任务）。replaceTaskId 非空时先移除被重做的任务（重新分析语义）。
 * 追问复用同一任务：增量继续写入该任务的 result/followUps。
 */
export function startKlineAiTask({ code, name, prompt, historyJson = '', cfgId, task = null, replaceTaskId = 0 }) {
  if (!code || !cfgId) return null
  if (replaceTaskId) {
    const idx = klineAiStore.tasks.findIndex(t => t.id === replaceTaskId)
    if (idx >= 0) klineAiStore.tasks.splice(idx, 1)
  }
  if (task) {
    // 同任务追问：状态复位，增量继续写入本任务
    task.loading = true
    task.status = '正在连接AI服务...'
    klineAiStore.activeTaskId = task.id
  } else {
    task = createTask({ code, name, prompt, historyJson })
  }
  const taskId = task.id
  // mode 决定后端执行引擎：summary/tools/deep 直调 LLM，plan/deepagent 走 Agent 引擎
  AskAIAnalysisStream(name || '', code, prompt, historyJson, cfgId, klineAiStore.mode)
    .then(backendId => {
      // 绑定后端真实流 taskId：事件路由与 AbortKlineAI 都以此为准
      const id = Number(backendId) || 0
      if (!id) return
      task.backendTaskId = id
      taskByBackendId.set(id, task)
      // 补放绑定前已到达的增量（极端情况下事件早于 promise 解析）
      const pending = pendingByBackendId.get(id)
      if (pending) {
        pendingByBackendId.delete(id)
        pending.forEach(handleKlineAiChunk)
      }
    })
    .catch(err => {
      if (task.id !== taskId) return
      task.loading = false
      task.followUpStreaming = false
      task.status = ''
      const errMsg = err?.message || err || '未知错误'
      if (task.followUps.length > 0 && task.followUps[task.followUps.length - 1] && !task.followUps[task.followUps.length - 1].a) {
        task.followUps[task.followUps.length - 1].a = `❌ 追问请求失败: ${errMsg}`
      } else if (!task.result) {
        task.result = `❌ AI分析请求失败: ${errMsg}`
      }
    })
  return task
}

/** 中止指定任务（可取消底层 HTTP 请求）；不传 taskId 时中止当前查看的任务 */
export function abortKlineAiTask(taskId) {
  const id = taskId || klineAiStore.activeTaskId
  const task = klineAiStore.tasks.find(t => t.id === id)
  if (!task) return
  if (task.backendTaskId) AbortKlineAI(Number(task.backendTaskId)).catch(() => {})
  task.loading = false
  task.followUpStreaming = false
  task.status = '已中止'
}

/**
 * 流式事件监听只在模块加载时注册一次（组件实例销毁不影响后台任务的接收与累计）。
 * 增量消息携带 taskId，按任务路由；结束消息 {taskId, done:true}。
 */
let listenerReady = false
export function ensureKlineAiStreamListener() {
  if (listenerReady) return
  listenerReady = true
  EventsOn('klineAIStream', (msg) => {
    if (!msg || typeof msg !== 'object') return
    // 按后端真实流 taskId 路由；promise 未 resolve（映射缺失）时先缓冲，绑定后补放
    let task = taskByBackendId.get(msg.taskId)
    if (!task) {
      if (msg.done) return
      const buf = pendingByBackendId.get(msg.taskId) || []
      buf.push(msg)
      pendingByBackendId.set(msg.taskId, buf)
      return
    }
    handleKlineAiChunk(msg)
  })
}

/** 单条增量处理：思考/正文按主分析或追问块分流累计 */
function handleKlineAiChunk(msg) {
  const task = taskByBackendId.get(msg.taskId)
  if (!task) return
  if (msg.done) {
    task.loading = false
    task.followUpStreaming = false
    task.status = task.result || (task.followUps.length && task.followUps[task.followUps.length - 1].a) ? '分析完成' : ''
    return
  }
  // 思考过程与正式输出分流：主分析的 reasoning → task.thinking；追问的 reasoning → 对应追问块的 thinking
  const chunkReasoning = msg.reasoning_content || ''
  const chunkOut = msg.content || msg.extraContent || ''
  if (task.followUpStreaming && task.followUps.length > 0) {
    const last = task.followUps[task.followUps.length - 1]
    if (chunkReasoning) last.thinking += chunkReasoning
    if (chunkOut) last.a += chunkOut
  } else {
    if (chunkReasoning) task.thinking += chunkReasoning
    if (chunkOut) task.result += chunkOut
  }
  if (chunkReasoning || chunkOut) {
    task.status = 'AI正在分析中...'
  }
}
