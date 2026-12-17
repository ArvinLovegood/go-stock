<script setup>
import { GetConfig, SaveImage, SaveNewsAIMarkdown, ShareText } from '../../wailsjs/go/main/SystemService'
import { AbortNewsAI, GetAiConfigs, GetNewsAIHistory, InterpretNewsFollowUpStream, InterpretNewsStream } from '../../wailsjs/go/main/AgentService';
import {EventsOff, EventsOn} from '../../wailsjs/runtime'
import {RefreshCircle, RefreshCircleSharp, RefreshOutline, SparklesOutline, StopCircleOutline} from "@vicons/ionicons5";
import {computed, h, nextTick, onBeforeMount, onBeforeUnmount, onMounted,onUnmounted, ref, watch} from 'vue'
import {useMessage} from 'naive-ui'
import { AsyncMdPreview, AsyncMdEditor } from '../utils/mdEditorAsync'
import { shareToDanmuChat, isShareInFlight } from '../utils/danmuShare'

const { headerTitle,newsList } = defineProps({
  headerTitle: {
    type: String,
    default: '市场资讯'
  },
  newsList: {
    type: Array,
    default: () => []
  },
})

const emits = defineEmits(['update:message'])

const message = useMessage()

const updateMessage = () => {
  emits('update:message', headerTitle)
}

// ==================== AI 解读 ====================
const AI_CONFIG_STORAGE_KEY = 'goStockNewsAiConfigId'
const aiConfigs = ref([])
const aiConfigId = ref(null)
const aiModal = ref({
  show: false,
  loading: false,
  title: '',
  blocks: [{q: '', a: ''}], // 多轮解读块：q 为追问内容（首轮为空），a 为 AI 回答
  rawItem: null,
  recordId: 0, // 解读记录 ID（news_ai_interpretation.id），追问入库用
})
let aiStreamActive = ref(false)
const followUpInput = ref('')
// AI 思考过程（reasoning_content 增量），与正文分离展示，不参与导出/分享
const newsAiThinking = ref('')
const aiThinkingExpanded = ref(false)
const aiThinkingScrollRef = ref(null)
const darkTheme = ref(false)
const mdPreviewTheme = computed(() => darkTheme.value ? 'dark' : 'light')
const aiScrollbarRef = ref(null)

// 思考过程折叠条实时预览：最新一行（随流式增量实时刷新）
const aiThinkingPreview = computed(() => {
  const s = (newsAiThinking.value || '').trimEnd()
  if (!s) return ''
  const idx = s.lastIndexOf('\n')
  const line = (idx >= 0 ? s.slice(idx + 1) : s).trim()
  return line.length > 80 ? line.slice(0, 80) + '…' : line
})

// 流式输出自动滚动到底部（任一块内容增长时触发）
watch(() => aiModal.value.blocks.map(b => b.a.length).join(','), () => {
  nextTick(() => {
    const sb = aiScrollbarRef.value
    if (sb) {
      sb.scrollTo({top: sb.contentEl?.scrollHeight || 999999, behavior: 'auto'})
    }
  })
})

// 思考过程展开时自动滚动到底部
watch(() => newsAiThinking.value, () => {
  if (!aiModal.value.show || !aiStreamActive.value || !aiThinkingExpanded.value) return
  nextTick(() => {
    const el = aiThinkingScrollRef.value
    if (el) el.scrollTop = el.scrollHeight
  })
})

// 追问思考最新一行预览（截断 80 字符）
function newsAiThinkingPreview(s) {
  const str = (s || '').trimEnd()
  if (!str) return ''
  const idx = str.lastIndexOf('\n')
  const line = (idx >= 0 ? str.slice(idx + 1) : str).trim()
  return line.length > 80 ? line.slice(0, 80) + '…' : line
}

// 追问思考自动滚动：最后一个追问块的思考增量到达时滚到底部（仅展开且输出中）
watch(() => {
  const blocks = aiModal.value.blocks
  const last = blocks.length ? blocks[blocks.length - 1] : null
  return last?.thinking || ''
}, () => {
  if (!aiModal.value.show || !aiStreamActive.value) return
  nextTick(() => {
    const bodies = document.querySelectorAll('.ai-think__body')
    const el = bodies[bodies.length - 1]
    if (el && el.offsetParent !== null) el.scrollTop = el.scrollHeight
  })
})

// 模型选择持久化
watch(aiConfigId, (val) => {
  if (val) {
    localStorage.setItem(AI_CONFIG_STORAGE_KEY, String(val))
  }
})
onMounted(() => {
  GetAiConfigs().then(res => {
    if (res && res.length > 0) {
      // 优先使用上次选择的模型（本地持久化），无效时回退第一个配置
      const saved = parseInt(localStorage.getItem(AI_CONFIG_STORAGE_KEY) || '', 10)
      const matched = res.find(c => c.ID === saved)
      aiConfigId.value = matched ? saved : res[0].ID
      aiConfigs.value = res
    }
    configsLoaded = true
    // 配置加载完成前就点击了按钮：直接补发解读请求
    if (pendingItem) {
      const it = pendingItem
      pendingItem = null
      interpretNews(it)
    }
  }).catch(err => { console.error("GetAiConfigs error:", err) })

  GetConfig().then(result => {
    if (result.darkTheme) {
      darkTheme.value = true
    }
  }).catch(err => { console.error("GetConfig error:", err) })

  // 专属事件流（与个股 AI 分析的 newChatStream 相互独立）
  EventsOn("newsAIStream", (msg) => {
    if (!aiStreamActive.value) return
    if (msg === "DONE") {
      aiStreamActive.value = false
      aiModal.value.loading = false
      return
    }
    if (msg && (msg.content || msg.reasoning_content || msg.extraContent)) {
      aiModal.value.loading = false
      const blocks = aiModal.value.blocks
      const last = blocks.length > 0 ? blocks[blocks.length - 1] : null
      const isFollowUp = !!(last && last.q)
      // 思考过程与正文分离：主解读思考 → newsAiThinking；追问思考 → 折叠进对应追问块
      if (msg.reasoning_content) {
        if (isFollowUp) {
          last.thinking = (last.thinking || '') + msg.reasoning_content
        } else {
          newsAiThinking.value += msg.reasoning_content
        }
        return
      }
      let delta = ''
      if (msg.content) delta += msg.content
      if (msg.extraContent) delta += msg.extraContent
      if (delta && last) {
        last.a += delta
      }
    }
  })
})

onBeforeUnmount(() => {
  EventsOff("newsAIStream")
})

// 模型配置加载竞态：加载完成前点击按钮先挂起，加载后自动补发
let configsLoaded = false
let pendingItem = null

// 手动中止当前解读流
function abortNewsAI() {
  AbortNewsAI().catch(() => {})
  aiStreamActive.value = false
  aiModal.value.loading = false
  const blocks = aiModal.value.blocks
  if (blocks.length > 0 && blocks[blocks.length - 1].a) {
    blocks[blocks.length - 1].a += "\n\n> ⚠️ 已手动中止"
  }
}

// 组装首轮用户消息（与后端 newsAIUserMessage 保持一致，用于追问历史重建）
function composeNewsMessage(item) {
  let s = "请解读以下资讯：\n"
  if (headerTitle) s += "【来源】" + headerTitle + "\n"
  if (item?.dataTime) s += "【时间】" + item.dataTime + "\n"
  if (item?.title) s += "【标题】" + item.title + "\n"
  s += "【正文】" + (item?.content || '')
  return s
}

// 由 blocks 重建多轮对话历史（交替 user/assistant，不含 system）
function buildFollowUpHistory() {
  const blocks = aiModal.value.blocks
  const history = [{role: 'user', content: composeNewsMessage(aiModal.value.rawItem)}]
  blocks.forEach((b, i) => {
    if (i === 0) {
      history.push({role: 'assistant', content: b.a})
    } else {
      history.push({role: 'user', content: "请基于以上解读与对话，回答我的追问：\n" + b.q})
      history.push({role: 'assistant', content: b.a})
    }
  })
  return history
}

// 发送追问
function sendFollowUp() {
  const q = followUpInput.value.trim()
  if (!q || aiStreamActive.value) return
  if (!aiConfigId.value) {
    message.error("请先在设置中配置AI模型")
    return
  }
  followUpInput.value = ''
  aiModal.value.blocks.push({q: q, a: '', thinking: '', thinkOpen: false})
  aiStreamActive.value = true
  aiModal.value.loading = true
  InterpretNewsFollowUpStream(aiModal.value.recordId || 0, q, JSON.stringify(buildFollowUpHistory()), aiConfigId.value).catch(err => {
    aiStreamActive.value = false
    aiModal.value.loading = false
    const errMsg = err?.message || err || "未知错误"
    message.error("追问请求失败: " + errMsg)
    const blocks = aiModal.value.blocks
    if (blocks.length > 0) blocks[blocks.length - 1].a = "❌ 追问请求失败: " + errMsg
  })
}

function interpretNews(item) {
  if (!aiConfigId.value) {
    if (!configsLoaded) {
      pendingItem = item
      aiModal.value = {
        show: true,
        loading: true,
        title: item.title || item.content?.substring(0, 40) || '',
        blocks: [{q: '', a: ''}],
        rawItem: item,
        recordId: 0,
      }
      return
    }
    message.error("请先在设置中配置AI模型")
    return
  }
  const title = item.title || item.content?.substring(0, 40) || ''
  // 优先加载已入库的历史解读与追问；没有历史记录则自动发起新解读
  GetNewsAIHistory(item.title || '', headerTitle, item.dataTime || '', item.content || '').then(history => {
    if (history && history.interpretation && (history.interpretation.answer || (history.followUps && history.followUps.length > 0))) {
      aiModal.value = {
        show: true,
        loading: false,
        title: title,
        blocks: [
          {q: '', a: history.interpretation.answer || ''},
          ...(history.followUps || []).map(fu => ({q: fu.question, a: fu.answer || ''})),
        ],
        rawItem: item,
        recordId: history.interpretation.ID || 0,
      }
      return
    }
    startNewsAIStream(item, title)
  }).catch(() => {
    // 查询历史失败时降级为直接发起新解读
    startNewsAIStream(item, title)
  })
}

// 发起新的解读流
function startNewsAIStream(item, title) {
  aiStreamActive.value = true
  newsAiThinking.value = ''
  aiThinkingExpanded.value = false
  aiModal.value = {
    show: true,
    loading: true,
    title: title,
    blocks: [{q: '', a: ''}],
    rawItem: item,
    recordId: 0,
  }
  InterpretNewsStream(item.title || '', item.content || '', headerTitle, item.dataTime || '', aiConfigId.value).then(record => {
    // 解读记录 ID（流开始时已落库），用于关联追问入库
    if (record && record.ID) {
      aiModal.value.recordId = record.ID
    }
  }).catch(err => {
    aiStreamActive.value = false
    aiModal.value.loading = false
    const errMsg = err?.message || err || "未知错误"
    message.error("AI解读请求失败: " + errMsg)
    aiModal.value.blocks[0].a = "❌ AI解读请求失败: " + errMsg
  })
}

// 重新解读：忽略已入库历史，强制发起新的解读流
function reInterpret() {
  const item = aiModal.value.rawItem
  if (!item || aiStreamActive.value) return
  startNewsAIStream(item, aiModal.value.title)
}

// ==================== 导出与分享 ====================
const aiContentRef = ref(null)
// 分享到聊天室的进行中状态：长文本转图片上传耗时，按钮 loading 防重复点击
const shareDanmuLoading = ref(false)

// 构建导出/分享用的完整 Markdown 文本（解读 + 全部追问）
function buildExportMarkdown() {
  const item = aiModal.value.rawItem || {}
  let s = `# ${aiModal.value.title}\n\n`
  const meta = []
  if (headerTitle) meta.push(`来源：${headerTitle}`)
  if (item.dataTime) meta.push(`时间：${item.dataTime}`)
  if (meta.length > 0) s += `> ${meta.join(' | ')}\n\n---\n\n`
  aiModal.value.blocks.forEach((b, i) => {
    if (i === 0) {
      s += b.a + '\n\n'
    } else {
      s += `**追问：** ${b.q}\n\n${b.a}\n\n`
    }
  })
  s += '---\n\n以上内容由 go-stock AI 解读生成，仅供参考，不构成投资建议。\n\n'
  s += '[go-stock - AI赋能股票分析](https://github.com/ArvinLovegood/go-stock)\n'
  return s
}

// 导出 Markdown 文件（系统保存对话框）
function saveNewsMarkdown() {
  SaveNewsAIMarkdown(aiModal.value.title, buildExportMarkdown()).then(result => {
    if (result && result.includes('已保存至')) {
      message.success(result)
    } else {
      message.info(result || '已取消保存')
    }
  }).catch(err => {
    message.error('导出Markdown失败: ' + (err?.message ?? err))
  })
}

// 分享到弹幕聊天室：发送完整解读 Markdown（含追问），发送结果由聊天室抽屉提示
async function shareNewsToDanmu() {
  if (isShareInFlight()) {
    message.warning('分享正在处理中，请稍候')
    return
  }
  // 长文本需渲染图片并上传图床，耗时数秒，期间按钮 loading 防重复点击
  shareDanmuLoading.value = true
  try {
    await shareToDanmuChat(buildExportMarkdown())
  } finally {
    shareDanmuLoading.value = false
  }
}

// 分享目标下拉：社区网站（提示词广场）或弹幕聊天室
const shareTargetOptions = [
  { label: '分享到社区网站', key: 'community' },
  { label: '分享到项目公告和通知', key: 'danmu' },
]

function onShareTargetSelect(key) {
  if (key === 'danmu') {
    shareNewsToDanmu()
  } else {
    shareNews()
  }
}

// 导出图片：对解读内容区整体截图（含追问），展开父级滚动限制后恢复
function saveNewsImage() {
  const element = aiContentRef.value
  if (!element) {
    message.error('无法找到解读内容')
    return
  }
  const savedStyles = []
  let el = element.parentElement
  while (el && el !== document.body) {
    const style = getComputedStyle(el)
    if (style.overflow === 'hidden' || style.overflowY === 'hidden' || style.overflowY === 'auto' || style.overflowY === 'scroll') {
      savedStyles.push({el, overflow: el.style.overflow, overflowY: el.style.overflowY, height: el.style.height, maxHeight: el.style.maxHeight, scrollTop: el.scrollTop})
      el.style.overflow = 'visible'
      el.style.overflowY = 'visible'
      el.style.height = 'auto'
      el.style.maxHeight = 'none'
      // 重置滚动位置：html2canvas 克隆文档保留 scrollTop，否则顶部内容会被裁掉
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
      // 明暗主题检测：md-editor-v3 暗色主题在组件根上设置 data-theme="dark"，
      // 找不到根元素时回退为按实际文字亮度判断（theme-mode 属性并非全局设置，不可靠）：
      // 文字亮度高说明是暗色主题（浅色文字），背景应铺深色，否则浅色文字会隐形
      const mdRoot = element.querySelector('.md-editor')
      let isDark = mdRoot?.getAttribute('data-theme') === 'dark'
      if (!isDark && !mdRoot) {
        const previewEl = element.querySelector('.md-editor-preview') || element
        const rgb = (getComputedStyle(previewEl).color.match(/\d+/g) || []).map(Number)
        const luminance = rgb.length >= 3 ? 0.299 * rgb[0] + 0.587 * rgb[1] + 0.114 * rgb[2] : 0
        isDark = luminance > 140
      }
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
      restore()
      element.style.background = savedBg
      const dataUrl = canvas.toDataURL('image/png')
      const base64 = dataUrl.replace(/^data:image\/png;base64,/, '')
      const result = await SaveImage(aiModal.value.title, base64)
      if (result && !result.includes('异常') && !result.includes('无法') && !result.includes('取消')) {
        message.success('已导出为 PNG 图片：' + result)
      } else {
        message.info(result || '导出取消')
      }
    } catch (e) {
      restore()
      element.style.background = ''
      message.error('导出图片失败: ' + (e?.message ?? e))
    }
  })
}

// 分享解读内容到项目社区
function shareNews() {
  ShareText(buildExportMarkdown(), aiModal.value.title).then(result => {
    message.info(result || '分享失败')
  }).catch(err => {
    message.error('分享失败: ' + (err?.message ?? err))
  })
}
</script>

<template>
  <n-list bordered>
    <template #header>
      <n-flex justify="space-between" align="center">
        <n-text strong>{{ headerTitle }}</n-text>
        <n-button  :bordered="false" @click="updateMessage"><n-icon color="#409EFF" size="25" :component="RefreshCircleSharp"/></n-button>
      </n-flex>
    </template>
    <n-list-item v-for="(item,idx) in newsList" :key="item.ID">
      <n-space justify="center" v-if="idx!==0 && item.dataTime.substring(0,10) !== newsList[idx-1].dataTime.substring(0,10)">
        <n-divider>
          {{ item.dataTime.substring(0,10) }}
        </n-divider>
      </n-space>
      <n-space justify="start" >
        <n-collapse v-if="item.title" arrow-placement="right" >
          <n-collapse-item :name="item.title">
            <template #header>
              <n-tag size="small" :type="item.isRed?'error':'warning'" :bordered="false"> {{ item.time }}</n-tag>
              <n-text size="small" :type="item.isRed?'error':'info'" :bordered="false">{{ item.title }}</n-text>
            </template>
            <n-text justify="start" :bordered="false" :type="item.isRed?'error':'info'">
              {{ item.content }}
            </n-text>
          </n-collapse-item>
        </n-collapse>
        <n-text  v-if="!item.title" justify="start" :bordered="false" :type="item.isRed?'error':'info'">
          <n-tag size="small" :type="item.isRed?'error':'warning'" :bordered="false"> {{ item.time }}</n-tag>
          {{ item.content }}
        </n-text>
      </n-space>
      <n-space v-if="item.subjects" style="margin-top: 2px">
        <n-tag :bordered="false" type="success" size="small" v-for="sub in item.subjects">
          {{ sub }}
        </n-tag>
        <n-space v-if="item.stocks">
          <n-tag :bordered="false" type="warning" size="small" v-for="sub in item.stocks">
            {{ sub }}
          </n-tag>
        </n-space>
        <n-tag v-if="item.url" :bordered="false" type="warning" size="small">
          <a :href="item.url" target="_blank">
            <n-text type="warning">查看原文</n-text>
          </a>
        </n-tag>
        <n-tag v-if="item.sentimentResult" :bordered="false" :type="item.sentimentResult==='看涨'?'error':item.sentimentResult==='看跌'?'success':'info'" size="small">
          {{ item.sentimentResult }}
        </n-tag>
      </n-space>
      <!-- AI 解读入口：每条资讯一个小按钮 -->
      <n-space :size="6" align="center" style="margin-top: 4px">
        <n-button text type="primary" size="tiny" @click.stop="interpretNews(item)">
          <template #icon>
            <n-icon :component="SparklesOutline" size="13"/>
          </template>
          AI解读
        </n-button>
      </n-space>
    </n-list-item>

    <!-- AI 解读弹窗 -->
    <n-modal v-model:show="aiModal.show" preset="card" style="width: 760px; max-width: 92vw"
             :title="'AI解读 · ' + (aiModal.title.length > 22 ? aiModal.title.substring(0, 22) + '…' : aiModal.title)">
      <template #header-extra>
        <n-text depth="3" style="font-size: 12px">{{ headerTitle }}</n-text>
      </template>
      <!-- 思考过程：与正文分离；默认折叠显示最新一行，展开后小区域自动滚动；不参与导出/分享 -->
      <div v-if="newsAiThinking" class="ai-think" :class="{ 'ai-think--dark': darkTheme }" style="margin-bottom: 10px">
        <div class="ai-think__head" @click="aiThinkingExpanded = !aiThinkingExpanded">
          <n-flex :size="6" align="center" :wrap="false" style="flex: 1; min-width: 0">
            <n-spin v-if="aiStreamActive" :size="11" />
            <span style="white-space: nowrap">💭 思考过程{{ aiStreamActive ? '（输出中）' : '' }}</span>
            <span v-if="aiThinkingPreview" class="ai-think__preview">{{ aiThinkingPreview }}</span>
          </n-flex>
          <span class="ai-think__toggle">{{ aiThinkingExpanded ? '收起 ▲' : '展开 ▼' }}</span>
        </div>
        <div v-show="aiThinkingExpanded" ref="aiThinkingScrollRef" class="ai-think__body">{{ newsAiThinking }}</div>
      </div>
      <n-spin :show="aiModal.loading">
        <n-scrollbar ref="aiScrollbarRef" style="max-height: 60vh" v-if="aiModal.blocks.some(b => b.a)">
          <div ref="aiContentRef" style="padding: 2px 4px">
            <div v-for="(b, i) in aiModal.blocks" :key="i" style="margin-bottom: 12px">
              <n-alert v-if="b.q" type="info" :bordered="false" style="padding: 6px 10px; font-size: 12.5px">
                <b>追问：</b>{{ b.q }}
              </n-alert>
              <!-- 追问思考：折叠在对应问题块内部，默认收起、标题实时预览最新一行 -->
              <div v-if="b.q && b.thinking" class="ai-think" :class="{ 'ai-think--dark': darkTheme }" style="margin: 6px 0;">
                <div class="ai-think__head" @click="b.thinkOpen = !b.thinkOpen">
                  <n-flex :size="6" align="center" :wrap="false" style="flex: 1; min-width: 0">
                    <n-spin v-if="aiStreamActive && i === aiModal.blocks.length - 1" :size="11" />
                    <span style="white-space: nowrap">💭 追问思考{{ (aiStreamActive && i === aiModal.blocks.length - 1) ? '（输出中）' : '' }}</span>
                    <span v-if="newsAiThinkingPreview(b.thinking)" class="ai-think__preview">{{ newsAiThinkingPreview(b.thinking) }}</span>
                  </n-flex>
                  <span class="ai-think__toggle">{{ b.thinkOpen ? '收起 ▲' : '展开 ▼' }}</span>
                </div>
                <div v-show="b.thinkOpen" class="ai-think__body">{{ b.thinking }}</div>
              </div>
              <AsyncMdPreview :model-value="b.a" :theme="mdPreviewTheme" preview-theme="github"
                         :code-foldable="false" class="ai-news-md" style="background: transparent"/>
            </div>
          </div>
        </n-scrollbar>
        <n-empty v-else description="AI 正在解读，请稍候…（首次响应可能需要几秒）" style="padding: 60px 0"/>
      </n-spin>
      <!-- 追问输入：仅在已有回答且未在流式输出中时显示；按钮固定在输入框右侧并与之等高 -->
      <div v-if="!aiStreamActive && aiModal.blocks.some(b => b.a)"
           style="margin-top: 10px; display: flex; align-items: stretch; gap: 8px">
        <n-input v-model:value="followUpInput" type="textarea" size="small" round
                 placeholder="针对这条资讯追问，如：相关板块哪些个股最受益？（Enter 发送，Shift+Enter 换行）"
                 maxlength="500" :disabled="aiModal.loading" :autosize="{minRows: 2, maxRows: 6}"
                 style="flex: 1"
                 @keydown.enter.prevent="sendFollowUp"/>
        <n-button size="small" type="primary" style="height: auto" :loading="aiModal.loading" @click="sendFollowUp">追问</n-button>
      </div>
      <template #footer>
        <n-flex vertical :size="10">
          <!-- 第一行：导出/分享（左） + 重新解读/关闭（右） -->
          <n-space justify="space-between" align="center" :wrap="false">
            <n-space :size="8" align="center" :wrap="false">
              <n-button size="small" type="info" :disabled="!aiModal.blocks.some(b => b.a) || aiStreamActive" @click="saveNewsImage">
                导出图片
              </n-button>
              <n-button size="small" type="info" :disabled="!aiModal.blocks.some(b => b.a) || aiStreamActive" @click="saveNewsMarkdown">
                Markdown
              </n-button>
              <n-dropdown trigger="click" :options="shareTargetOptions" @select="onShareTargetSelect">
                <n-button size="small" type="info" :loading="shareDanmuLoading" :disabled="!aiModal.blocks.some(b => b.a) || aiStreamActive">
                  分享
                </n-button>
              </n-dropdown>
            </n-space>
            <n-space :size="8" :wrap="false">
              <n-button size="small" type="info" v-if="!aiStreamActive" @click="reInterpret">
                重新解读
              </n-button>
              <n-button size="small" v-else type="warning" @click="abortNewsAI">
                <template #icon>
                  <n-icon :component="StopCircleOutline" size="15"/>
                </template>
                停止
              </n-button>
              <n-button size="small" type="primary" @click="aiModal.show = false">关闭</n-button>
            </n-space>
          </n-space>
          <!-- 第二行：模型选择（左） + 免责声明（右） -->
          <n-space justify="space-between" align="center" :wrap="false">
            <n-space :size="8" align="center" :wrap="false">
              <n-text depth="3" style="font-size: 12px; white-space: nowrap">模型</n-text>
              <n-select v-model:value="aiConfigId" :options="aiConfigs" label-field="name" value-field="ID"
                        size="small" style="width: 260px" placeholder="选择AI模型"/>
            </n-space>
            <n-text depth="3" style="font-size: 11px; white-space: nowrap">仅供参考，不构成投资建议</n-text>
          </n-space>
        </n-flex>
      </template>
    </n-modal>
  </n-list>
</template>
<style scoped>
/* AI 思考过程折叠区（与K线AI分析同款）：默认一条实时预览，展开后小区域滚动；不参与导出/分享 */
.ai-think {
  border: 1px solid #e2e8f0;
  border-radius: 6px;
  overflow: hidden;
}
.ai-think--dark {
  border-color: #27272a;
  background: #141414;
}
.ai-think__head {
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
.ai-think--dark .ai-think__head {
  color: #94a3b8;
}
.ai-think__toggle {
  font-size: 11px;
  opacity: 0.8;
  white-space: nowrap;
  margin-left: 8px;
}
.ai-think__preview {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 11.5px;
  opacity: 0.85;
}
.ai-think__body {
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
.ai-think--dark .ai-think__body {
  color: #94a3b8;
}

/* AI 解读内容紧凑排版：小字号、收紧标题与段落间距 */
.ai-news-md :deep(.md-editor-preview-wrapper) {
  padding: 0 4px;
  text-align: left;
}
.ai-news-md :deep(.md-editor-preview) {
  font-size: 13px;
  line-height: 1.6;
  text-align: left;
}
.ai-news-md :deep(.md-editor-preview h1),
.ai-news-md :deep(.md-editor-preview h2),
.ai-news-md :deep(.md-editor-preview h3),
.ai-news-md :deep(.md-editor-preview h4) {
  font-size: 13.5px;
  font-weight: 600;
  line-height: 1.5;
  margin: 10px 0 6px;
  padding: 0 0 4px;
  border-bottom: none;
  text-align: left;
}
.ai-news-md :deep(.md-editor-preview p) {
  margin: 4px 0;
  white-space: pre-wrap;
  word-break: break-word;
}
.ai-news-md :deep(.md-editor-preview ul),
.ai-news-md :deep(.md-editor-preview ol) {
  margin: 4px 0;
  padding-left: 20px;
}
.ai-news-md :deep(.md-editor-preview li) {
  margin: 2px 0;
}
.ai-news-md :deep(.md-editor-preview hr) {
  margin: 8px 0;
}
.ai-news-md :deep(.md-editor-preview blockquote) {
  margin: 6px 0;
  padding: 2px 10px;
  font-size: 12.5px;
}
.ai-news-md :deep(.md-editor-preview table) {
  font-size: 12.5px;
}
.ai-news-md :deep(.md-editor-preview strong) {
  font-weight: 600;
}
</style>
