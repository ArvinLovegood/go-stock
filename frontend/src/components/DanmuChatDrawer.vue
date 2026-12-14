<script setup>
// 弹幕聊天室：参考 AI 助手抽屉交互（右侧边缘触发条 + 滑出抽屉 + 底部输入）。
// 挂载于 App.vue 全局；广播消息以聊天气泡呈现（含 24h 回放），发送后由服务端回显一次。
// 需登录提示词广场账号使用：WS 连接强制携带 token，未登录打开抽屉显示登录蒙版。
import { computed, nextTick, onBeforeMount, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { NButton, NEmpty, NIcon, NInput, NPopover, NTabPane, NTabs, NTag, useThemeVars } from 'naive-ui'
import { useMessage } from 'naive-ui'
import { ArrowUndoOutline, ChatboxOutline, CloseOutline, HappyOutline, ImageOutline, Add, Remove, RefreshOutline, DownloadOutline, CopyOutline } from '@vicons/ionicons5'
import { GetConfig, SaveImage, DownloadImageAsBase64 } from '../../wailsjs/go/main/SystemService'
import { PromptPlazaRequest, PickImageFileAsDataUrl, FetchDogeStickers, SearchDogeStickers } from '../../wailsjs/go/main/AgentService'
import { createDanmuSocket } from '../utils/danmuSocket'
import { DANMU_SHARE_EVENT } from '../utils/danmuShare'
import { useEdgeTriggerDrag } from './useEdgeTriggerDrag'
import { BrowserOpenURL } from '../../wailsjs/runtime'
import PlazaAuthModal from './plazaAuthModal.vue'
import MarkdownIt from 'markdown-it'
import DOMPurify from 'dompurify'

const message = useMessage()
// 自绘抽屉不依赖 CSS 变量（--n-color-modal 在 fixed 元素上可能取不到导致透明背景），显式取主题色
const themeVars = useThemeVars()
// 聊天室只读开关：true 时彻底禁用所有发言（文本/表情/贴纸/图片/@/引用/AI 分享），仅可浏览；
// 恢复发言只需改回 false
const DANMU_READ_ONLY = true

const enableDanmu = ref(false)
const drawerVisible = ref(false)
const text = ref('')
const messages = ref([])
const status = ref('closed') // connecting | open | reconnecting | closed
const ws = ref(null)
const listRef = ref(null)
const MAX_MESSAGES = 200
// 抽屉关闭期间收到的未读消息数，打开抽屉即清零
const unread = ref(0)
// 图片上传：复用反馈截图的免费图床链路（/api/feedback/images → img.scdn.io）
const plazaApiBase = ref('')
const uploadingImg = ref(0)
const IMG_MAX_SIZE = 8 * 1024 * 1024
// 待发送图片（上传成功后的图床链接，输入框只显示缩略图，发送时随文字一并以链接形式入消息）
const pendingImages = ref([])
// 图片放大预览：抽屉内部弹出层（z-index 高于抽屉面板），点击空白处关闭
const previewUrl = ref('')

// —— 登录门：WS 强制 JWT，未登录打开抽屉显示蒙版 + 登录弹窗（复用提示词广场账号体系） ——
const PLAZA_TOKEN_KEY = 'promptPlazaToken'
const isLoggedIn = ref(false)
const myUserId = ref(0)
const myUsername = ref('')
const authModalShow = ref(false)
const authTab = ref('login')

// —— 我的展示资料（昵称/头像）：GET /user/me 拉取，面板内蒙版层编辑，头像经图床上传后 PUT /user/profile 保存 ——
const myNickname = ref('')
const myAvatar = ref('')
const profileOverlayShow = ref(false)
const profileForm = reactive({ nickname: '', avatar: '' })
const profileSaving = ref(false)
const uploadingAvatar = ref(false)

/** 拉取当前用户资料（昵称/头像），登录后与启动时调用；失败静默（展示名回落用户名） */
async function refreshProfile() {
  const token = String(localStorage.getItem(PLAZA_TOKEN_KEY) || '').trim()
  if (!token || !plazaApiBase.value) return
  try {
    const resp = await PromptPlazaRequest('GET', plazaApiBase.value, '/user/me', null, '', token)
    if (resp?.code === 0 && resp.data) {
      myNickname.value = String(resp.data.nickname || '')
      myAvatar.value = String(resp.data.avatar || '')
    }
  } catch (_) { /* 资料拉取失败不影响聊天 */ }
}

function openProfileOverlay() {
  profileForm.nickname = myNickname.value
  profileForm.avatar = myAvatar.value
  profileOverlayShow.value = true
}

/** 选择头像图片（Wails 原生文件对话框，WebView 内 input[type=file] 无法唤起）→ 上传免费图床 → 预览（保存时才写入账号） */
async function pickAvatarImage() {
  if (!plazaApiBase.value) {
    message.error('未配置提示词广场地址，无法上传头像')
    return
  }
  uploadingAvatar.value = true
  try {
    const dataUrl = await PickImageFileAsDataUrl()
    if (!dataUrl) return // 用户取消
    const url = await uploadImageFile(null, dataUrl)
    if (url) {
      profileForm.avatar = url
      message.success('头像已上传，点击保存生效')
    }
  } catch (err) {
    message.error('头像上传失败: ' + String(err?.message || err))
  } finally {
    uploadingAvatar.value = false
  }
}

async function saveProfile() {
  profileSaving.value = true
  try {
    const token = String(localStorage.getItem(PLAZA_TOKEN_KEY) || '').trim()
    const resp = await PromptPlazaRequest('PUT', plazaApiBase.value, '/user/profile', null,
      JSON.stringify({ nickname: profileForm.nickname.trim(), avatar: profileForm.avatar.trim() }), token)
    if (resp?.code !== 0) throw new Error(resp?.message || '保存失败')
    myNickname.value = String(resp.data?.nickname ?? profileForm.nickname.trim())
    myAvatar.value = String(resp.data?.avatar ?? profileForm.avatar.trim())
    profileOverlayShow.value = false
    message.success('资料已保存，新消息起生效')
  } catch (err) {
    message.error('保存失败: ' + String(err?.message || err))
  } finally {
    profileSaving.value = false
  }
}

/** 从 JWT payload 提取 userId（仅用于“自己的消息”右侧气泡判定，展示名以服务端信封为准） */
function parseTokenUserId(token) {
  try {
    const seg = String(token).split('.')[1] || ''
    const b64 = seg.replace(/-/g, '+').replace(/_/g, '/')
    const padded = b64 + '='.repeat((4 - (b64.length % 4)) % 4)
    const bin = atob(padded)
    const bytes = Uint8Array.from(bin, (ch) => ch.charCodeAt(0))
    const payload = JSON.parse(new TextDecoder().decode(bytes))
    return Number(payload?.userId) || 0
  } catch (_) {
    return 0
  }
}

function refreshLoginState() {
  const token = String(localStorage.getItem(PLAZA_TOKEN_KEY) || '').trim()
  isLoggedIn.value = !!token
  myUserId.value = parseTokenUserId(token)
  myUsername.value = String(localStorage.getItem('promptPlazaUsername') || '').trim()
}
refreshLoginState()

const statusText = { connecting: '连接中', open: '已连接', reconnecting: '重连中', closed: '未连接' }
const statusType = { connecting: 'warning', open: 'success', reconnecting: 'warning', closed: 'default' }

// WS 连接须等 GetConfig 异步返回、确认 enableDanmu 且已登录后再建立
onBeforeMount(() => {
  GetConfig().then(result => {
    enableDanmu.value = !!result.enableDanmu
    plazaApiBase.value = String(result.promptPlazaApiBase || '').trim()
    if (enableDanmu.value && isLoggedIn.value && !ws.value) connectWs()
    if (isLoggedIn.value) refreshProfile()
  })
  // 接收各业务组件（AI 解读弹窗、AI 助手等）的「分享到聊天室」事件
  window.addEventListener(DANMU_SHARE_EVENT, onDanmuShare)
})

/** 分享到聊天室：校验登录/启用/连接状态后经 WS 发送，成功则打开抽屉展示服务端回显 */
function onDanmuShare(e) {
  const mdText = String(e.detail?.text || '').trim()
  if (!mdText) return
  if (DANMU_READ_ONLY) {
    message.warning('项目公告和通知暂不开放分享')
    return
  }
  if (!enableDanmu.value) {
    message.warning('项目公告和通知未启用，请在设置页开启后再分享')
    return
  }
  if (!isLoggedIn.value) {
    drawerVisible.value = true
    authModalShow.value = true
    message.warning('请先登录提示词广场账号后再分享')
    return
  }
  if (!ws.value || !ws.value.send(mdText)) {
    message.error('公告服务未连接，分享失败，请稍后再试')
    return
  }
  drawerVisible.value = true
  message.success('已分享到弹幕聊天室')
}

/** 解析服务端信封；type=online 为在线用户列表（供 @ 候选），msg 为消息；纯文本兜底（异常场景不丢消息） */
function parseDanmuMessage(raw) {
  try {
    const obj = JSON.parse(raw)
    if (obj && obj.type === 'online' && Array.isArray(obj.users)) {
      return {
        online: true,
        users: obj.users
          .map((u) => ({ username: String(u?.username || ''), nickname: String(u?.nickname || ''), avatar: String(u?.avatar || '') }))
          .filter((u) => u.username),
      }
    }
    if (obj && obj.type === 'msg' && typeof obj.content === 'string') {
      return {
        msgId: String(obj.id || ''),
        userId: Number(obj.userId) || 0,
        username: String(obj.username || ''),
        nickname: String(obj.nickname || ''),
        avatar: String(obj.avatar || ''),
        content: obj.content,
        ts: Number(obj.ts) || Date.now(),
        mentions: Array.isArray(obj.mentions) ? obj.mentions.map(Number).filter(Boolean) : [],
      }
    }
  } catch (_) { /* 非 JSON：兼容纯文本 */ }
  return { online: false, users: [], msgId: '', userId: 0, username: '', nickname: '', avatar: '', content: raw, ts: Date.now(), mentions: [] }
}

function connectWs() {
  ws.value = createDanmuSocket(
    (event) => {
      if (!enableDanmu.value) return
      const raw = String(event.data ?? '').trim()
      if (!raw) return
      const parsed = parseDanmuMessage(raw)
      // 在线用户列表：只更新 @ 候选数据源，不进消息列表
      if (parsed.online) {
        onlineUsers.value = parsed.users
        return
      }
      const msg = parsed
      const isReplay = Date.now() < replayWindowEnd
      // 重连场景：服务端 upgrade 后会重发 24h 全量回放，与列表中已显示的旧消息重复
      // （表现为同一批弹幕出现两次）。回放是完整快照，故在窗口内收到首条消息时
      // 清空列表用回放整体替换，而非追加。
      if (isReplay && replayFlushPending) {
        messages.value = []
        replayFlushPending = false
      }
      messages.value.push({
        msgId: msg.msgId,
        isOwn: msg.userId > 0 && msg.userId === myUserId.value,
        username: msg.username,
        nickname: msg.nickname,
        avatar: msg.avatar,
        content: msg.content,
        html: renderDanmuMarkdown(msg.content),
        ts: msg.ts,
      })
      if (messages.value.length > MAX_MESSAGES) messages.value.shift()
      // 连接成功后短时间窗内到达的是服务端 24h 回放的历史消息：只进列表不计未读，
      // 避免用户已看过历史弹幕后每次重启/重连又重新提示未读；未读只统计抽屉关闭期间实时收到的新消息
      if (!drawerVisible.value && !isReplay) unread.value++
      // 被 @ 提醒：服务端识别的真实用户命中自己时弹提醒（回放不提醒，避免重连轰炸）
      if (!isReplay && msg.mentions.includes(myUserId.value) && msg.userId !== myUserId.value) {
        const sender = msg.nickname || msg.username || '匿名'
        const excerpt = String(msg.content || '').replace(/\s+/g, ' ').trim().slice(0, 60)
        message.info(`${sender} 在项目公告和通知中 @ 了你：${excerpt}`, { duration: 6000 })
      }
    },
    (error) => { console.error('WebSocket 错误:', error) },
    (s) => {
      status.value = s
      if (s === 'open') {
        replayWindowEnd = Date.now() + 5000
        // 列表已有消息说明本次 open 是重连（首次连接列表为空），等待回放替换旧列表
        replayFlushPending = messages.value.length > 0
      }
    }
  )
}

// 连接建立后的回放判定时间窗（服务端回放在 upgrade 后立即下发，5 秒窗口足够覆盖 500 条回放）
let replayWindowEnd = 0
// 重连后等待用服务端回放替换旧列表：open 时若列表已有消息则置位，回放首条到达时清空
let replayFlushPending = false

onBeforeUnmount(() => {
  window.removeEventListener(DANMU_SHARE_EVENT, onDanmuShare)
  if (ws.value) ws.value.close()
})

// 打开抽屉清零未读，并滚动到最新一条公告（消息列表已提前加载、数量不变时不会触发消息 watch）
watch(drawerVisible, (visible) => {
  if (visible) {
    unread.value = 0
    scrollListToBottom()
  }
})

// 登录态变化：登录成功建立连接；退出/清空 token 断开并清空本地消息
watch(isLoggedIn, (loggedIn) => {
  if (loggedIn) {
    if (enableDanmu.value && !ws.value) connectWs()
  } else {
    if (ws.value) {
      ws.value.close()
      ws.value = null
    }
    messages.value = []
    unread.value = 0
    status.value = 'closed'
  }
})

/** 登录/注册成功（plazaAuthModal 已自行写入 localStorage）：记录身份并连接 */
function onPlazaLoggedIn(data) {
  refreshLoginState()
  if (!myUserId.value && data?.user?.id) myUserId.value = Number(data.user.id) || 0
  if (!myUsername.value && data?.user?.username) myUsername.value = String(data.user.username)
  refreshProfile()
  message.success('登录成功')
}
watch(() => messages.value.length, async () => {
  if (!drawerVisible.value) return
  await nextTick()
  scrollListToBottom()
})

/** 滚动消息列表到底部：Markdown 异步渲染与图片加载会持续改变高度，多次补滚确保到位；
 *  补滚仅在用户仍停留在底部附近时执行，避免打扰正在向上翻看历史的操作 */
function scrollListToBottom() {
  nextTick(() => {
    const el = listRef.value
    if (!el) return
    el.scrollTop = el.scrollHeight
    const stickToBottom = () => {
      const cur = listRef.value
      if (!cur || !drawerVisible.value) return
      if (cur.scrollTop + cur.clientHeight >= cur.scrollHeight - 200) {
        cur.scrollTop = cur.scrollHeight
      }
    }
    setTimeout(stickToBottom, 300)
    setTimeout(stickToBottom, 800)
  })
}

function formatTime(ts) {
  const d = ts instanceof Date ? ts : new Date(Number(ts) || Date.now())
  const p = (n) => String(n).padStart(2, '0')
  return `${p(d.getHours())}:${p(d.getMinutes())}`
}

// —— 头像：用户名首字符 + 按用户名哈希取色的圆形头像 ——
const AVATAR_COLORS = ['#36cfc9', '#1677ff', '#722ed1', '#eb2f96', '#fa8c16', '#52c41a', '#f97316', '#13c2c2']

function avatarChar(name) {
  const s = String(name || '').trim()
  return s ? s[0].toUpperCase() : '?'
}

function avatarColor(name) {
  const s = String(name || '')
  let h = 0
  for (let i = 0; i < s.length; i++) h = (h * 31 + s.charCodeAt(i)) >>> 0
  return AVATAR_COLORS[h % AVATAR_COLORS.length]
}

function send() {
  if (DANMU_READ_ONLY) {
    message.warning('本频道仅用于发布公告和通知，暂不开放互动')
    return
  }
  if (!isLoggedIn.value) {
    authModalShow.value = true
    return
  }
  const parts = []
  // 引用回复：以 Markdown blockquote 前缀携带；有消息 ID 时附加 [msg:id] 标记供接收端精确跳转（渲染前剥离）
  if (quote.value) {
    const marker = quote.value.id ? ` [msg:${quote.value.id}]` : ''
    parts.push(`> 引用 @${quote.value.name}：${quote.value.excerpt}${marker}`)
  }
  if (text.value) parts.push(text.value)
  for (const img of pendingImages.value) parts.push(img.url)
  const payload = parts.join('\n')
  if (!payload) {
    message.warning("请输入内容")
    return
  }
  if (!ws.value || !ws.value.send(payload)) {
    message.error("公告服务未连接，请稍后再试")
    return
  }
  text.value = ''
  pendingImages.value = []
  quote.value = null
}

// —— 图片支持：粘贴/选择图片 → 上传免费图床 → 以图床链接随弹幕发送 → 消息内渲染缩略图 ——

function readAsDataUrl(file) {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(reader.result)
    reader.onerror = () => reject(new Error('读取图片失败'))
    reader.readAsDataURL(file)
  })
}

async function uploadImageFile(file, dataUrl = null) {
  const data = dataUrl || await readAsDataUrl(file)
  const token = String(localStorage.getItem('promptPlazaToken') || '')
  const resp = await PromptPlazaRequest('POST', plazaApiBase.value, '/feedback/images', null,
    JSON.stringify({ image: data, filename: file?.name || 'danmu.png' }), token)
  if (resp && resp.code === 0 && resp.data?.url) return resp.data.url
  throw new Error(resp?.message || '上传失败')
}

/** 输入框粘贴：含图片时拦截并上传，纯文本走默认粘贴行为 */
async function onInputPaste(e) {
  const files = Array.from(e.clipboardData?.items || [])
    .filter(i => i.kind === 'file' && String(i.type || '').startsWith('image/'))
    .map(i => i.getAsFile())
    .filter(Boolean)
  if (!files.length) return
  e.preventDefault()
  if (!plazaApiBase.value) {
    message.error('未配置提示词广场地址，无法上传图片')
    return
  }
  uploadingImg.value += files.length
  try {
    for (const f of files) {
      if (f.size > IMG_MAX_SIZE) {
        message.warning('图片超过 8MB，已跳过')
        continue
      }
      try {
        const url = await uploadImageFile(f)
        if (url) pendingImages.value.push({ url })
      } catch (err) {
        message.error('图片上传失败: ' + String(err?.message || err))
      }
    }
  } finally {
    uploadingImg.value = Math.max(0, uploadingImg.value - files.length)
  }
}

// 消息渲染：支持 Markdown（聊天室消息与分享的 AI 分析结果均按 Markdown 呈现）。
// 安全：html:false 禁止内联 HTML + DOMPurify 净化输出，防他人弹幕注入 XSS；
// 外链点击由 main.js 的全局委托统一用系统浏览器打开。
// 裸图片链接：标准图片扩展名 URL、scdn.io 免费图床、doubaocdn 表情包直链（无扩展名但确定是图片）
const BARE_IMG_RE = /(?<!\()(https?:\/\/[^\s"<>]+?\.(?:png|jpe?g|gif|webp)(?:\?[^\s]*)?|https?:\/\/img\.scdn\.io[^\s"<>]+|https?:\/\/aka\.doubaocdn\.com\/s\/[A-Za-z0-9]+)/gi
const mdRenderer = new MarkdownIt({ html: false, linkify: true, breaks: true })

// 已出现的用户名/昵称集合：@提及只高亮这些真实用户（防止任意 @文本 被误渲染）
const mentionNames = computed(() => {
  const names = new Set()
  for (const m of messages.value) {
    if (m.username) names.add(m.username)
    if (m.nickname) names.add(m.nickname)
  }
  return names
})

/** 对 sanitize 后的 HTML 高亮 @提及：仅替换文本节点（避开标签/属性），插入受控的 mention span。
    支持含空格的昵称：多词昵称按最长优先整串匹配 @昵称，单 token 走正则并跳过已占用区间 */
function highlightMentions(html) {
  const names = mentionNames.value
  if (!names.size || !String(html).includes('@')) return html
  const doc = new DOMParser().parseFromString(html, 'text/html')
  const walker = doc.createTreeWalker(doc.body, NodeFilter.SHOW_TEXT)
  const nodes = []
  while (walker.nextNode()) nodes.push(walker.currentNode)
  const atRe = /@([\w\u4e00-\u9fa5][\w\u4e00-\u9fa5-]{0,31})/g
  for (const node of nodes) {
    const text = node.textContent
    if (!text.includes('@')) continue
    // 收集命中已知用户的区间：先多词昵称（长名优先防前缀截断），再单 token
    const ranges = []
    const multi = [...names].filter((n) => n.includes(' ')).sort((a, b) => b.length - a.length)
    for (const name of multi) {
      const needle = '@' + name
      let idx = 0
      while ((idx = text.indexOf(needle, idx)) !== -1) {
        ranges.push([idx, idx + needle.length])
        idx += needle.length
      }
    }
    let m
    atRe.lastIndex = 0
    while ((m = atRe.exec(text))) {
      const start = m.index
      const end = start + m[0].length
      if (ranges.some(([s, e]) => start < e && end > s)) continue
      if (names.has(m[1])) ranges.push([start, end])
    }
    if (!ranges.length) continue
    ranges.sort((a, b) => a[0] - b[0])
    const frag = doc.createDocumentFragment()
    let last = 0
    for (const [start, end] of ranges) {
      if (start < last) continue
      frag.appendChild(doc.createTextNode(text.slice(last, start)))
      const span = doc.createElement('span')
      span.className = 'danmu-mention'
      span.textContent = text.slice(start, end)
      frag.appendChild(span)
      last = end
    }
    frag.appendChild(doc.createTextNode(text.slice(last)))
    node.replaceWith(frag)
  }
  return doc.body.innerHTML
}

// 引用前缀行内的机器标记：[msg:<id>]（渲染前从原文剥离，渲染后记到首个 blockquote 的 data-quote-id）
function renderDanmuMarkdown(text) {
  let raw = String(text || '')
  let quoteId = ''
  const lines = raw.split('\n')
  for (let i = 0; i < lines.length; i++) {
    if (/^\s*>\s*引用 /.test(lines[i]) && /\[msg:([^\]\s]+)\]\s*$/.test(lines[i])) {
      quoteId = lines[i].match(/\[msg:([^\]\s]+)\]/)[1]
      lines[i] = lines[i].replace(/\s*\[msg:[^\]\s]+\]\s*$/, '')
      break
    }
  }
  if (quoteId) raw = lines.join('\n')
  // 裸图片链接（未写 markdown 图片语法）转换为图片，排除已在链接/图片括号内的 URL 防止二次包裹
  const withImgs = raw.replace(BARE_IMG_RE, (m) => `![](${m})`)
  let html = highlightMentions(DOMPurify.sanitize(mdRenderer.render(withImgs)))
  if (quoteId) {
    // 引用前缀永远是消息的第一个元素 → 首个 blockquote 即引用块
    const doc = new DOMParser().parseFromString(html, 'text/html')
    const bq = doc.querySelector('blockquote')
    if (bq) {
      bq.dataset.quoteId = quoteId
      html = doc.body.innerHTML
    }
  }
  return html
}

// —— 引用回复：气泡悬停出引用按钮，发送时以 Markdown blockquote 前缀携带（服务端零改动） ——
const quote = ref(null) // { id, name, avatar, excerpt }

function setQuote(m) {
  const name = m.nickname || m.username || '匿名'
  quote.value = {
    id: m.msgId || '',
    name,
    avatar: m.avatar || '',
    excerpt: String(m.content || '').replace(/\s+/g, ' ').trim().slice(0, 80) || '…',
  }
}

// —— 引用跳转：点击引用块/引用条滚动定位到被引用的原消息并闪烁高亮 ——
// 消息无稳定 ID（回放替换后索引变化），用「昵称 + 摘要」文本匹配定位
const flashIdx = ref(null)
let flashTimer = null

function jumpToQuote(name, excerpt) {
  if (!excerpt) return
  const idx = messages.value.findIndex(
    (m) => (m.nickname || m.username || '匿名') === name &&
      String(m.content || '').replace(/\s+/g, ' ').trim().includes(excerpt))
  if (idx < 0) {
    message.info('原消息已不在最近 24 小时的消息列表中')
    return
  }
  scrollToMessage(idx)
}

/** 按消息 ID 精确跳转；无 ID（旧消息）回落昵称+摘要匹配 */
function jumpToQuoteById(id, name, excerpt) {
  const idx = id ? messages.value.findIndex((m) => m.msgId === id) : -1
  if (idx >= 0) {
    scrollToMessage(idx)
    return
  }
  jumpToQuote(name, excerpt)
}

function scrollToMessage(idx) {
  const el = listRef.value?.querySelector(`[data-idx="${idx}"]`)
  el?.scrollIntoView({ behavior: 'smooth', block: 'center' })
  flashIdx.value = idx
  if (flashTimer) clearTimeout(flashTimer)
  flashTimer = setTimeout(() => { flashIdx.value = null }, 1600)
}

/** 引用块（blockquote）点击入口：优先按 data-quote-id 精确跳转，旧消息回落「昵称+摘要」匹配；普通 Markdown 引用不响应 */
function onQuoteBlockClick(bq) {
  const id = bq.dataset?.quoteId || ''
  const text = String(bq.textContent || '').replace(/\s+/g, ' ').trim()
  if (!id && !text.startsWith('引用 @')) return
  let name = ''
  let excerpt = ''
  if (text.startsWith('引用 @')) {
    const rest = text.slice(4)
    const sep = rest.indexOf('：')
    if (sep > 1) {
      name = rest.slice(1, sep)
      excerpt = rest.slice(sep + 1).trim()
    }
  }
  jumpToQuoteById(id, name, excerpt)
}

// —— @ 提及：输入以 @xxx 结尾时在输入框上方弹出候选（在线用户 + 消息里出现过的用户），点击插入 ——
const mentionQuery = ref(null)
// 在线用户（服务端连接/断开时广播），@ 候选数据源之一
const onlineUsers = ref([])

watch(text, (val) => {
  const m = String(val || '').match(/(?:^|\s)@([^\s@]*)$/)
  mentionQuery.value = m ? m[1] : null
})

const mentionCandidates = computed(() => {
  if (mentionQuery.value === null) return []
  const q = mentionQuery.value.toLowerCase()
  const me = myUsername.value
  const seen = new Set([me])
  const list = []
  const pushUser = (username, nickname, avatar) => {
    if (!username || seen.has(username) || list.length >= 8) return
    seen.add(username)
    const name = nickname || username
    if (!q || name.toLowerCase().includes(q) || username.toLowerCase().includes(q)) {
      list.push({ name, username, avatar: avatar || '' })
    }
  }
  // 在线用户优先（正在聊天室里的人），其次最近消息里出现过的用户
  for (const u of onlineUsers.value) pushUser(u.username, u.nickname, u.avatar)
  for (let i = messages.value.length - 1; i >= 0; i--) {
    const m = messages.value[i]
    pushUser(m.username, m.nickname, m.avatar)
  }
  return list
})

/** 插入 @用户名（而非昵称）：服务端按 username 精确命中唯一用户，防止昵称重名误通知 */
function insertMention(c) {
  text.value = text.value.replace(/@[^\s@]*$/, `@${c.username} `)
  mentionQuery.value = null
}

// —— QQ 群聊风格输入工具栏：表情选择器（emoji 全集分类 / 颜文字 / Twemoji 贴纸）+ 图片发送 ——
const EMOJI_GROUPS = [
  { name: '笑脸', emojis: '😀 😃 😄 😁 😆 😅 🤣 😂 🙂 🙃 😉 😊 😇 🥰 😍 🤩 😘 😗 😚 😙 😋 😛 😜 🤪 🤨 🧐 🤓 😎 🥳 😏 😒 😞 😔 😟 😕 🙁 😣 😖 😫 😩 🥺 😢 😭 😤 😠 😡 🤬 🤯 😳 🥵 🥶 😱 😨 😰 😥 😓 🤗 🤔 🤭 🤫 🤥 😶 😐 😑 😬 🙄 😯 😦 😧 😮 😲 🥱 😴 🤤 😪 😵 🤐 🥴 🤢 🤮 🤧 😷 🤒 🤕 🤑 🤠 😈 👿 💀 👻 👽 🤖 💩'.split(' ') },
  { name: '手势人物', emojis: '💪 🤝 🙏 👍 👎 👌 🤌 🤏 ✌️ 🤞 🤟 🤘 🤙 👈 👉 👆 👇 ☝️ ✋ 🤚 🖐️ 🖖 👋 🤲 🙌 👐 ✊ 👊 🤛 🤜 💅 🤳 👶 🧒 👦 👧 👨 👩 🧓 👴 👵 🙋 🙆 🙅 🤦 🤷 💁 🙇 🕺 💃 🏃 🚶 👀 👂 👃 👅 👄'.split(' ') },
  { name: '动物自然', emojis: '🐶 🐱 🐭 🐹 🐰 🦊 🐻 🐼 🐨 🐯 🦁 🐮 🐷 🐸 🐵 🐔 🐧 🐦 🐤 🦆 🦅 🦉 🐺 🐴 🦄 🐝 🦋 🐌 🐞 🐢 🐍 🐙 🦑 🦐 🦀 🐠 🐟 🐬 🐳 🦈 🐊 🐅 🐆 🦓 🦍 🐘 🦒 🐃 🐂 🐄 🐎 🐖 🐏 🐑 🐐 🦌 🐕 🐩 🐈 🐓 🦃 🦚 🦜 🕊️ 🐇 🦔 🌵 🌲 🌳 🌴 🌱 🌿 ☘️ 🍀 🍁 🍂 🍃 🌾 💐 🌷 🌹 🌺 🌸 🌼 🌻 🌞 🌝 🌛 🌚 🌕 🌙 🌎 🌍 🌏 ⭐ 🌟 💫 ✨ ⚡ ☄️ 💥 🔥 🌈 ☀️ ⛅ ☁️ 🌧️ ⛈️ 🌨️ ❄️ ☃️ ⛄ 🌊 💧 💦'.split(' ') },
  { name: '食物饮料', emojis: '🍎 🍐 🍊 🍋 🍌 🍉 🍇 🍓 🫐 🍈 🍒 🍑 🥭 🍍 🥥 🥝 🍅 🍆 🥑 🥦 🥬 🥒 🌶️ 🌽 🥕 🧄 🧅 🥔 🍠 🥐 🍞 🥖 🥨 🧀 🥚 🍳 🥞 🧇 🥓 🥩 🍗 🍖 🌭 🍔 🍟 🍕 🥪 🌮 🌯 🥗 🍝 🍜 🍲 🍛 🍣 🍱 🥟 🍤 🍙 🍚 🍥 🍧 🍨 🍦 🥧 🧁 🍰 🎂 🍮 🍭 🍬 🍫 🍿 🍩 🍪 🌰 🥜 ☕ 🍵 🧋 🥤 🧃 🍺 🥂 🍷 🥃 🍸 🍹'.split(' ') },
  { name: '活动运动', emojis: '⚽ 🏀 🏈 ⚾ 🥎 🎾 🏐 🏉 🥏 🎱 🪀 🏓 🏸 🏒 🏏 ⛳ 🪁 🏹 🎣 🥊 🥋 🎽 🛹 ⛸️ 🥌 🎿 ⛷️ 🏂 🪂 🏋️ 🤼 🤸 ⛹️ 🤺 🤾 🏌️ 🏇 🧘 🏄 🏊 🤽 🚣 🧗 🚵 🚴 🎮 🕹️ 🎲 🧩 🎯 🎳 🎰 🎨 🎬 🎤 🎧 🎼 🎹 🥁 🎺 🎸 🎻 🎈 🎉 🎊 🎁 🎀 🧨 🎆 🎇'.split(' ') },
  { name: '旅行物品', emojis: '🚗 🚕 🚙 🚌 🏎️ 🚓 🚑 🚒 🚚 🚛 🚜 🛴 🚲 🛵 🏍️ 🚨 🚔 🚄 🚅 🚂 🚆 🚇 ✈️ 🛫 🛬 🚀 🛸 🚁 ⛵ 🚤 🛳️ 🚢 ⚓ ⛽ 🚧 🚦 🗺️ 🗽 🗼 🏰 🏯 🎡 🎢 🎠 ⛲ 🏖️ 🏝️ 🏜️ 🌋 ⛰️ 🏔️ 🗻 ⛺ 🏠 🏡 🏘️ 🏭 🏢 🏬 🏥 🏦 🏨 🏪 🏫 💒 🏛️ ⛪ 🕌 ⛩️ 🌁 🌃 🏙️ 🌄 🌅 💻 🖥️ ⌨️ 🖱️ 💾 📱 📞 🔋 🔌 📷 📸 📹 🔍 🔎 💡 🔦 🕯️ 🧯 💸 💵 💰 💳 💎 ⚖️ 🧰 🔧 🔨 🛠️ ⚙️ 🧲 💣 🧨 🔪 ⚔️ 🛡️ 🔮 📿 🧿 ⚗️ 🔭 🔬 💊 💉 🩹 🩺 🚪 🛋️ 🛏️ 🧳 👞 👟 🥿 👠 👡 👢 👑 🎩 🎓 🧢 💄 🧴 🧻 🧼 🧹 🔑 🗝️ 🚽 🚿 🛁'.split(' ') },
  { name: '符号', emojis: '❤️ 🧡 💛 💚 💙 💜 🖤 🤍 🤎 💔 ❣️ 💕 💞 💓 💗 💖 💘 💝 💟 ☮️ ✝️ ☪️ 🕉️ ☸️ ✡️ 🔯 ☯️ 🛐 ♈ ♉ ♊ ♋ ♌ ♍ ♎ ♏ ♐ ♑ ♒ ♓ ⚛️ 🉑 ☢️ ☣️ 🈶 🈚 🈸 🈺 ✴️ 🆚 💹 🈳 🔞 🚫 🚭 🚱 🚯 🚳 🚷 ⛔ ✳️ ❇️ ‼️ ⁉️ ℹ️ 🔄 🔁 🔂 🔃 ➕ ➖ ➗ ✖️ 🟰 ♾️ 💲 💱 ™️ ©️ ®️ 〰️ ➰ ➿ 🔚 🔙 🔛 🔝 🔜 ✔️ ☑️ 🔘 🔴 🟠 🟡 🟢 🔵 🟣 ⚫ ⚪ 🟤 🔺 🔻 🔸 🔹 🔶 🔷 🔲 ▪️ ▫️ ◾ ◽ 🟥 🟧 🟨 🟩 🟦 🟪 ⬛ ⬜ 🔈 🔇 🔉 🔊 📢 📣 💬 💭 🗯️ 💤 ♻️ ✅ ❌ ❎ ⚜️ 🔱 🔰 ⭕ ❗ ❓ ❔ ❕ ⚠️ 🈯 💠 Ⓜ️ 🌀'.split(' ') },
]

// 颜文字（kaomoji）：纯文本，中文社区高频
const KAOMOJI = [
  '(ง •_•)ง', '(๑•̀ㅂ•́)و✧', '(╯°□°）╯︵ ┻━┻', '(┬┬﹏┬┬)', '(T_T)', '(ToT)', '(ಥ﹏ಥ)',
  '(｡♥‿♥｡)', '(❤ω❤)', '(♥ω♥*)', '(◍•ᴗ•◍)❤', '(◕‿◕✿)', '(✿◠‿◠)', '(◡‿◡✿)',
  '(＾▽＾)', '(＾ω＾)', '(∩_∩)', '(￣▽￣)', '(￣ー￣)', '(￣.￣)', '(￣▽￣)"', '(＝。＝)',
  'o(*≥▽≤)ツ', '(*^▽^*)', '(*´∀`*)', '(≧∇≦)ﾉ', '(≧▽≦)', '(☆▽☆)', 'ヽ(´▽`)ノ',
  'ヽ(>∀<☆)ノ', '☆*:.｡.o(≧▽≦)o.｡.:*☆', '(づ￣ ³￣)づ', '(^з^)-☆', '٩(◕‿◕)۶',
  '(¬‿¬)', '(¬_¬)', '( ͡° ͜ʖ ͡°)', '(☞ﾟヮﾟ)☞', '☜(ﾟヮﾟ☜)', '(⌐■_■)',
  '(•_•) ( •_•)>⌐■-■ (⌐■_■)', 'ᕕ( ᐛ )ᕗ', "(ง'̀-'́)ง",
  '(・_・;)', '(・・;)', '(-_-;)', '(ーー;)', '(；一_一)', '( ˘•ω•˘ )',
  '(⊙_⊙)', '(°ロ°)', '(゜゜;)', 'Σ(ﾟдﾟ;)', 'Σ(°△°|||)', '(;´д`)',
  '(´・ω・`)', '(´；ω；`)', '(＞﹏＜)', '(＞_＜)', '(¬﹏¬)', '(⌒_⌒)',
  '(o°ω°o)', '( ˘▽˘)~', '(⌒o⌒)', '(⌒.⌒)', '(～o￣3￣)～', '(｡◕‿◕｡)',
  '(ﾉ◕ヮ◕)ﾉ*:･ﾟ✧', '(♛‿♛)', '(ಠ_ಠ)', '( ಠ ಠ )', '(⌒_⌒;)', '(￣ー￣)ξ',
]

// 热门表情包：dogetu 表情站直链（doubaocdn 国内 CDN，已验证无 Referer 防盗链，可热链），点击以图片消息发送
const HOT_STICKERS = [
  { title: '突然冒泡吓死你们', url: 'https://aka.doubaocdn.com/s/KG7fmQBd9d' },
  { title: '求求你录取我', url: 'https://aka.doubaocdn.com/s/t0kQQvQLcv' },
  { title: '见鬼难道这些人不用搬砖吗', url: 'https://aka.doubaocdn.com/s/kEBlvsXuYO' },
  { title: '我和她是天生一对请你放手好吗', url: 'https://aka.doubaocdn.com/s/LZSWoJZCBc' },
  { title: '嘻嘻嘻好好笑哦', url: 'https://aka.doubaocdn.com/s/VM1DFOhUCJ' },
  { title: '我要怎么编', url: 'https://aka.doubaocdn.com/s/Ror8RldE4c' },
  { title: '肥宅快乐迪', url: 'https://aka.doubaocdn.com/s/YV6gIWrpp5' },
  { title: '对方不想和你说话并向你的排位赛扔了四个小学生', url: 'https://aka.doubaocdn.com/s/vescP27r0r' },
  { title: '略略略', url: 'https://aka.doubaocdn.com/s/K450GL6fNg' },
  { title: '装傻', url: 'https://aka.doubaocdn.com/s/uGQHHdjtoC' },
  { title: '孤独。', url: 'https://aka.doubaocdn.com/s/0JUVoUlVZ2' },
  { title: '上班', url: 'https://aka.doubaocdn.com/s/xMwlnfe5tJ' },
  { title: '盯', url: 'https://aka.doubaocdn.com/s/UtBL2P6VAN' },
  { title: '我好讨厌你，再也不理你了', url: 'https://aka.doubaocdn.com/s/M61ymyjOH1' },
  { title: '把你捧在手上', url: 'https://aka.doubaocdn.com/s/MXshxN3GEW' },
  { title: '抱住', url: 'https://aka.doubaocdn.com/s/Rs8B2NlEcr' },
  { title: '让人怪不好意思的', url: 'https://aka.doubaocdn.com/s/L7tYJtL8Jv' },
  { title: '穷醒', url: 'https://aka.doubaocdn.com/s/tzpVlxJqUa' },
  { title: '别惹我', url: 'https://aka.doubaocdn.com/s/3zvSckUywZ' },
  { title: '明白？', url: 'https://aka.doubaocdn.com/s/bjPnKVxPuL' },
  { title: '哟，这不是二狗么', url: 'https://aka.doubaocdn.com/s/HdYIPJVJNB' },
  { title: '好好好我走', url: 'https://aka.doubaocdn.com/s/OVSiWLIAuw' },
  { title: '海边微风起，等风也等你', url: 'https://aka.doubaocdn.com/s/j5asCUnYng' },
  { title: '啊', url: 'https://aka.doubaocdn.com/s/UO8FhW980e' },
  { title: '哥们中华来支', url: 'https://aka.doubaocdn.com/s/DoaNF3qMh5' },
  { title: '我十几岁我好累', url: 'https://aka.doubaocdn.com/s/XC9zr2ZzN4' },
  { title: '方方面面给我安排', url: 'https://aka.doubaocdn.com/s/oLfZgeX8W7' },
  { title: '晚上不起床，早上不睡觉', url: 'https://aka.doubaocdn.com/s/0kWhOSr9sj' },
  { title: '你放屁', url: 'https://aka.doubaocdn.com/s/8MIrgBBAZU' },
]

const emojiTab = ref('emoji')
const emojiPopShow = ref(false)

// 常用表情：使用过的 emoji/颜文字自动记录（本地持久化，去重，最多 32 个）
const RECENT_EMOJI_KEY = 'danmu.recentEmojis'
const recentEmojis = ref(
  (() => {
    try {
      const v = JSON.parse(localStorage.getItem(RECENT_EMOJI_KEY) || '[]')
      return Array.isArray(v) ? v.filter((x) => typeof x === 'string' && x).slice(0, 32) : []
    } catch (_) {
      return []
    }
  })()
)
watch(recentEmojis, (v) => localStorage.setItem(RECENT_EMOJI_KEY, JSON.stringify(v)), { deep: true })
// 有常用记录时默认打开常用页签
if (recentEmojis.value.length) emojiTab.value = 'recent'

function insertEmoji(e) {
  text.value += e
  const list = recentEmojis.value.filter((x) => x !== e)
  list.unshift(e)
  recentEmojis.value = list.slice(0, 32)
}

/** 贴纸点击：以图片消息发送（直链热链，收件端走裸图片链接渲染） */
function sendSticker(s) {
  pendingImages.value.push({ url: s.url })
  emojiPopShow.value = false
}

// 贴纸分页加载：内置首批，滚动到底部经 Go 后端代理抓取 dogetu 后续页（WebView 直连会被 CORS 拦）
const stickers = ref([...HOT_STICKERS])
const stickerPage = ref(0) // 0 = 已加载内置列表，后续从第 1 页抓取
const stickerLoading = ref(false)
const stickerDone = ref(false)
const stickerSearch = ref('')
let stickerSearchTimer = null

/** 贴纸搜索：有关键词走搜索分页，清空恢复热门列表 */
function doStickerSearch() {
  clearTimeout(stickerSearchTimer)
  const kw = stickerSearch.value.trim()
  if (!kw) {
    stickers.value = [...HOT_STICKERS]
    stickerPage.value = 0
    stickerDone.value = false
    return
  }
  stickerPage.value = 0
  stickerDone.value = false
  stickers.value = []
  loadMoreStickers()
}

function onStickerSearchInput() {
  clearTimeout(stickerSearchTimer)
  stickerSearchTimer = setTimeout(doStickerSearch, 500)
}

async function loadMoreStickers() {
  if (stickerLoading.value || stickerDone.value) return
  stickerLoading.value = true
  try {
    const nextPage = stickerPage.value + 1
    const kw = stickerSearch.value.trim()
    const items = kw
      ? await SearchDogeStickers(kw, nextPage)
      : await FetchDogeStickers(nextPage)
    const fresh = (items || []).filter((s) => s?.url && !stickers.value.some((x) => x.url === s.url))
    stickers.value.push(...fresh)
    stickerPage.value = nextPage
    if (!items?.length || items.length < 20) stickerDone.value = true
  } catch (_) {
    // 抓取失败不置 Done，下次滚动到底部可重试
  } finally {
    stickerLoading.value = false
  }
}

function onStickerScroll(e) {
  const el = e.target
  if (el && el.scrollTop + el.clientHeight >= el.scrollHeight - 60) loadMoreStickers()
}

/** 工具栏发图：与头像同款 Wails 原生选图 → 图床上传 → 加入待发送列表（随下条消息发出） */
async function pickChatImage() {
  if (!plazaApiBase.value) {
    message.error('未配置提示词广场地址，无法上传图片')
    return
  }
  uploadingImg.value += 1
  try {
    const dataUrl = await PickImageFileAsDataUrl()
    if (!dataUrl) return // 用户取消
    const url = await uploadImageFile(null, dataUrl)
    if (url) pendingImages.value.push({ url })
  } catch (err) {
    message.error('图片上传失败: ' + String(err?.message || err))
  } finally {
    uploadingImg.value = Math.max(0, uploadingImg.value - 1)
  }
}

function openImage(url) {
  previewUrl.value = url
  previewScale.value = 1
  previewOffset.value = { x: 0, y: 0 }
}

// 预览缩放：按钮 + 滚轮都走这里，范围 20% ~ 500%
const previewScale = ref(1)
// 预览平移偏移（px）：放大后拖动图片，方便看被裁掉的顶部/底部内容
const previewOffset = ref({ x: 0, y: 0 })
const previewDragging = ref(false)
let previewDrag = null
let previewJustDragged = false

function zoomPreview(delta) {
  // 不设放大上限，可无限放大看细节；仅限制最小 20% 防止缩成看不见
  previewScale.value = Math.max(0.2, Math.round((previewScale.value + delta) * 10) / 10)
}

function resetPreviewScale() {
  previewScale.value = 1
  previewOffset.value = { x: 0, y: 0 }
}

function onPreviewWheel(e) {
  // 蒙层不滚动，直接消费滚轮事件用于缩放
  zoomPreview(e.deltaY < 0 ? 0.2 : -0.2)
}

function onPreviewPointerDown(e) {
  // 按钮上的按下不参与图片拖动；且此处不做指针捕获——捕获会把后续 pointerup
  // 也归到捕获元素，浏览器随之把 click 派发给蒙层根，工具栏按钮将收不到点击
  if (e.target.closest?.('.danmu-preview-toolbar, .danmu-preview-close')) return
  previewDrag = { startX: e.clientX, startY: e.clientY, baseX: previewOffset.value.x, baseY: previewOffset.value.y, moved: false }
  previewDragging.value = true
  // 捕获放在实际按下的元素上：既保证拖出边界也能持续跟踪 move，又不影响 click 正常合成
  try { e.target.setPointerCapture?.(e.pointerId) } catch (err) { /* 某些元素不支持捕获，忽略 */ }
}

function onPreviewPointerMove(e) {
  if (!previewDrag) return
  const dx = e.clientX - previewDrag.startX
  const dy = e.clientY - previewDrag.startY
  if (!previewDrag.moved && Math.hypot(dx, dy) < 3) return
  previewDrag.moved = true
  previewOffset.value = { x: previewDrag.baseX + dx, y: previewDrag.baseY + dy }
}

function onPreviewPointerUp() {
  if (previewDrag?.moved) previewJustDragged = true
  previewDrag = null
  previewDragging.value = false
}

/** 拖动结束后紧接着的 click 不关闭蒙层；仅真正的空白处单击才关闭 */
function onPreviewClick() {
  if (previewJustDragged) {
    previewJustDragged = false
    return
  }
  previewUrl.value = ''
}

// 预览工具栏：下载（选位置保存）与复制到剪贴板
const savingPreview = ref(false)
const copyingPreview = ref(false)

/** 取预览图片的 data URL：外链走 Go 下载（WebView fetch 外站图床会被 CORS 拦），data URL 直接用 */
async function fetchPreviewDataUrl() {
  if (previewUrl.value.startsWith('data:')) return previewUrl.value
  const b64 = await DownloadImageAsBase64(previewUrl.value)
  return `data:image/png;base64,${b64}`
}

/** 下载保存：调系统保存对话框选位置，复用 SaveImage */
async function savePreviewImage() {
  savingPreview.value = true
  try {
    const dataUrl = await fetchPreviewDataUrl()
    const result = await SaveImage(`聊天图片-${Date.now()}.png`, dataUrl)
    if (result && (result.includes('无法') || result.includes('异常'))) {
      message.error(result)
    } else if (result) {
      message.success('已保存至 ' + result)
    } else {
      message.info('已取消保存')
    }
  } catch (err) {
    message.error('下载图片失败: ' + String(err?.message || err))
  } finally {
    savingPreview.value = false
  }
}

/** data URL 解码为 PNG blob：统一转 PNG，保证 ClipboardItem 各图床格式（jpeg/webp）都能复制 */
function dataUrlToPngBlob(dataUrl) {
  return new Promise((resolve, reject) => {
    const img = new Image()
    img.onload = () => {
      const canvas = document.createElement('canvas')
      canvas.width = img.naturalWidth
      canvas.height = img.naturalHeight
      canvas.getContext('2d').drawImage(img, 0, 0)
      canvas.toBlob((b) => (b ? resolve(b) : reject(new Error('canvas.toBlob 失败'))), 'image/png')
    }
    img.onerror = () => reject(new Error('图片加载失败'))
    img.src = dataUrl
  })
}

/** 复制到剪贴板：navigator.clipboard.write（WebView2 支持，需在用户手势内调用） */
async function copyPreviewImage() {
  copyingPreview.value = true
  try {
    const blob = await dataUrlToPngBlob(await fetchPreviewDataUrl())
    await navigator.clipboard.write([new ClipboardItem({ 'image/png': blob })])
    message.success('已复制图片到剪贴板')
  } catch (err) {
    message.error('复制到剪贴板失败: ' + String(err?.message || err))
  } finally {
    copyingPreview.value = false
  }
}

/** v-html 内容无法直接绑定事件：在列表容器上委托处理——链接外部打开、消息内图片点击放大、引用块点击跳转原消息 */
function onListClick(e) {
  // 公告面板 @click.stop 会阻断冒泡，main.js 的全局外链委托收不到事件，
  // 必须在此拦截链接点击：http(s) 用系统浏览器打开，其余协议（javascript: 等）直接阻断不响应
  const anchor = e.target && typeof e.target.closest === 'function' ? e.target.closest('a[href]') : null
  if (anchor) {
    const href = anchor.getAttribute('href') || ''
    if (/^https?:\/\//i.test(href)) {
      e.preventDefault()
      try {
        BrowserOpenURL(href)
      } catch {
        window.open(href, '_blank', 'noopener,noreferrer')
      }
    } else {
      e.preventDefault()
    }
    return
  }
  const img = e.target && typeof e.target.closest === 'function' ? e.target.closest('img') : null
  if (img && img.src) {
    openImage(img.src)
    return
  }
  const bq = e.target && typeof e.target.closest === 'function' ? e.target.closest('blockquote') : null
  if (bq) onQuoteBlockClick(bq)
}

/** textarea 输入框：回车发送、Shift+回车换行 */
function onInputKeydown(e) {
  if (e.key === 'Enter' && !e.shiftKey) {
    e.preventDefault()
    send()
  }
}

// 触发条拖拽 + 吸附 + 位置持久化（与 AI 助手共用 useEdgeTriggerDrag）
const {
  floating: triggerFloating,
  dragging: triggerDragging,
  moved: triggerMoved,
  side: triggerSide,
  style: triggerStyle,
  onPointerDown: onTriggerPointerDown,
} = useEdgeTriggerDrag({ storageKey: 'go-stock.trigger.danmu', defaultSide: 'right', defaultTopRatio: 0.64 })

/** 拖动结束后的 click 抑制：真实拖动不触发抽屉开关 */
function onTriggerClick() {
  if (triggerMoved.value) {
    triggerMoved.value = false
    return
  }
  drawerVisible.value = true
}
</script>

<template>
  <!-- 右侧边缘触发条：与 AI 助手同款，支持拖拽悬浮 + 左右贴边吸附 + 位置持久化 -->
  <Transition name="fade">
    <div v-if="enableDanmu"
         :class="['danmu-trigger', {
           'danmu-trigger-floating': triggerFloating,
           'danmu-trigger-dragging': triggerDragging,
           'danmu-trigger-dock-left': !triggerFloating && triggerSide === 'left',
         }]"
         :style="triggerStyle"
         @pointerdown="onTriggerPointerDown"
         @click="onTriggerClick"
         title="项目公告和通知（按住可拖动）">
      <div class="danmu-trigger-inner">
        <NIcon :component="ChatboxOutline" size="20"/>
        <span class="danmu-trigger-label">公告</span>
        <span v-if="unread > 0" class="danmu-trigger-badge">{{ unread > 99 ? '99+' : unread }}</span>
      </div>
    </div>
  </Transition>

  <!-- 右滑抽屉：常驻渲染，打开时瞬时可见 -->
  <div :class="['danmu-drawer-wrap', { 'drawer-open': drawerVisible }]">
    <div class="danmu-drawer-mask" @click="drawerVisible = false"/>
    <div class="danmu-drawer-panel" @click.stop
         :style="{ background: themeVars.cardColor }">
      <div class="danmu-header" :style="{ borderBottomColor: themeVars.dividerColor }">
        <div class="danmu-header-left" :style="{ color: themeVars.textColorBase }">
          <NIcon :component="ChatboxOutline" size="18"/>
          <n-flex align="center" :size="8">
            <span class="danmu-title">项目公告和通知</span>
            <NTag size="small" :type="statusType[status]" :bordered="false">{{ statusText[status] }}</NTag>
            <NTag v-if="myUsername" size="small" round :bordered="false" type="info" class="danmu-user-tag"
                  title="点击设置昵称与头像" @click="openProfileOverlay">
              <span v-if="myAvatar" class="danmu-user-tag-avatar">
                <img :src="myAvatar" alt="" @error="e => { e.target.style.display = 'none' }"/>
              </span>
              <NIcon v-else :component="ChatboxOutline" size="12" style="vertical-align: -2px"/>
              {{ myNickname || myUsername }}
            </NTag>
          </n-flex>
        </div>
        <div class="danmu-header-right">
          <span class="danmu-subtitle" :style="{ color: themeVars.textColor3 }">只显示最近 24 小时的消息</span>
          <NButton quaternary circle size="small" title="关闭" @click="drawerVisible = false">
            <template #icon>
              <NIcon :component="CloseOutline"/>
            </template>
          </NButton>
        </div>
      </div>

      <div class="danmu-body">
        <div ref="listRef" class="danmu-list thin-scroll"
             :style="{ color: themeVars.textColorBase }"
             @click="onListClick">
          <NEmpty v-if="messages.length === 0" description="暂无公告内容" style="margin-top: 48px;"/>
          <div v-for="(m, i) in messages" :key="i"
               :data-idx="i"
               :class="['danmu-msg', { 'danmu-msg-own': m.isOwn, 'danmu-msg-flash': flashIdx === i, 'danmu-msg-announce': m.username === 'system' }]">
            <div class="danmu-avatar" :style="{ background: avatarColor(m.username) }">
              <span>{{ avatarChar(m.nickname || m.username) }}</span>
              <img v-if="m.avatar" :src="m.avatar" class="danmu-avatar-img" alt=""
                   @error="e => { e.target.style.display = 'none' }"/>
            </div>
            <div class="danmu-msg-main">
              <div class="danmu-msg-meta">
                <span v-if="m.username === 'system'" class="danmu-announce-badge">公告</span>
                <span class="danmu-msg-user" :style="{ color: themeVars.textColor3 }">{{ m.nickname || m.username || '匿名' }}</span>
                <span class="danmu-msg-time" :style="{ color: themeVars.textColor3 }">{{ formatTime(m.ts) }}</span>
              </div>
              <div :class="['danmu-bubble', 'danmu-msg-md', m.isOwn ? 'danmu-bubble-own' : 'danmu-bubble-other']"
                   v-html="m.html"></div>
              <!-- 引用按钮：悬停消息时在气泡下方浮出（系统公告不支持引用） -->
              <NButton v-if="m.username !== 'system'" quaternary size="tiny" class="danmu-quote-btn" title="引用回复" @click="setQuote(m)">
                <template #icon>
                  <NIcon :component="ArrowUndoOutline" size="12"/>
                </template>
              </NButton>
            </div>
          </div>
        </div>

        <!-- 登录蒙版：未登录时遮住消息列表与输入区，header 保持可见以便关闭抽屉 -->
        <div v-if="!isLoggedIn" class="danmu-login-overlay" :style="{ background: themeVars.cardColor }">
          <div class="danmu-login-icon">
            <NIcon :component="ChatboxOutline" size="44"/>
          </div>
          <div class="danmu-login-title" :style="{ color: themeVars.textColorBase }">登录后查看项目公告和通知</div>
          <div class="danmu-login-desc" :style="{ color: themeVars.textColor3 }">
            与社区用户实时互动，分享 AI 分析与投资灵感
          </div>
          <NButton type="info" @click="authModalShow = true">立即登录 / 注册</NButton>
        </div>

        <!-- 昵称 / 头像设置蒙版：面板内呈现，头像经图床上传，保存到账号资料（新消息起生效） -->
        <div v-if="profileOverlayShow" class="danmu-login-overlay" :style="{ background: themeVars.cardColor }">
          <div class="danmu-profile-title" :style="{ color: themeVars.textColorBase }">设置昵称与头像</div>
          <div class="danmu-avatar-preview" :style="{ background: avatarColor(myUsername) }">
            <span v-if="!profileForm.avatar">{{ avatarChar(profileForm.nickname || myUsername) }}</span>
            <img v-else :src="profileForm.avatar" alt=""/>
          </div>
          <NButton size="small" :loading="uploadingAvatar" @click="pickAvatarImage">上传新头像（8MB 内图片）</NButton>
          <NButton v-if="profileForm.avatar" quaternary size="tiny" @click="profileForm.avatar = ''">移除头像</NButton>
          <NInput v-model:value="profileForm.nickname" placeholder="昵称（留空则显示用户名）" maxlength="100"
                  clearable style="width: 240px"/>
          <n-space :size="8">
            <NButton quaternary @click="profileOverlayShow = false">取消</NButton>
            <NButton type="info" :loading="profileSaving" @click="saveProfile">保存</NButton>
          </n-space>
          <n-text depth="3" style="font-size: 12px">头像通过免费图床保存；保存后从你发送的下一条消息起生效</n-text>
        </div>

        <div v-if="pendingImages.length" class="danmu-pending">
          <div v-for="(img, i) in pendingImages" :key="img.url" class="danmu-pending-item">
            <img :src="img.url" class="danmu-pending-img" title="点击放大预览" @click="previewUrl = img.url"/>
            <NButton size="tiny" circle quaternary class="danmu-pending-remove"
                     title="移除" @click="pendingImages.splice(i, 1)">
              <template #icon>
                <NIcon :component="CloseOutline"/>
              </template>
            </NButton>
          </div>
        </div>
      <div :class="['danmu-input-wrap', { 'danmu-readonly': DANMU_READ_ONLY }]" :style="{ borderTopColor: themeVars.dividerColor }">
        <!-- 只读模式横幅：彻底禁用发言时显示，隐藏全部输入交互 -->
        <div v-if="DANMU_READ_ONLY" class="danmu-readonly-banner">
          📢 本频道仅用于发布项目公告和通知，暂不开放互动
        </div>
        <template v-else>
        <!-- 引用条：发送时以 blockquote 前缀携带；点击按消息 ID 跳转到被引用的原消息 -->
        <div v-if="quote" class="danmu-quote-bar" title="点击定位到被引用的消息"
             @click="jumpToQuoteById(quote.id, quote.name, quote.excerpt)">
          <span v-if="quote.avatar" class="danmu-quote-avatar"><img :src="quote.avatar" alt=""/></span>
          <span v-else class="danmu-quote-avatar danmu-quote-avatar-char" :style="{ background: '#1677ff' }">{{ quote.name[0] }}</span>
          <span class="danmu-quote-text">
            <b>引用 @{{ quote.name }}</b>
            <span class="danmu-quote-excerpt">{{ quote.excerpt }}</span>
          </span>
          <NButton quaternary size="tiny" title="取消引用" @click="quote = null">
            <template #icon>
              <NIcon :component="CloseOutline"/>
            </template>
          </NButton>
        </div>
        <!-- @ 候选下拉：输入以 @xxx 结尾时出现 -->
        <div v-if="mentionCandidates.length" class="danmu-mention-pop">
          <button v-for="c in mentionCandidates" :key="c.username" type="button" class="danmu-mention-item"
                  :title="`引用后将以 @${c.username} 精确提及该用户`"
                  @mousedown.prevent="insertMention(c)">
            <span v-if="c.avatar" class="danmu-mention-avatar"><img :src="c.avatar" alt=""/></span>
            <span v-else class="danmu-mention-avatar danmu-mention-avatar-char" :style="{ background: avatarColor(c.username) }">{{ avatarChar(c.name) }}</span>
            <span class="danmu-mention-name">{{ c.name }}</span>
            <span v-if="c.username !== c.name" class="danmu-mention-username">@{{ c.username }}</span>
          </button>
        </div>
        <!-- QQ 群聊风格输入工具栏：表情 / 图片 -->
        <div class="danmu-toolbar">
          <NPopover v-model:show="emojiPopShow" trigger="click" placement="top-start" :show-arrow="false"
                    :width="340" :z-index="10010">
            <template #trigger>
              <NButton quaternary size="tiny" title="表情">
                <template #icon>
                  <NIcon :component="HappyOutline"/>
                </template>
              </NButton>
            </template>
            <NTabs v-model:value="emojiTab" type="segment" size="small">
              <n-tab-pane name="recent" tab="常用">
                <div v-if="recentEmojis.length" class="danmu-emoji-panel">
                  <div class="danmu-emoji-grid">
                    <button v-for="e in recentEmojis" :key="e" type="button" class="danmu-emoji-item"
                            @mousedown.prevent="insertEmoji(e)">{{ e }}</button>
                  </div>
                </div>
                <NEmpty v-else description="使用过的表情会出现在这里" size="small" style="margin: 48px 0;"/>
              </n-tab-pane>
              <n-tab-pane name="emoji" tab="表情">
                <div class="danmu-emoji-panel">
                  <template v-for="g in EMOJI_GROUPS" :key="g.name">
                    <div class="danmu-emoji-group">{{ g.name }}</div>
                    <div class="danmu-emoji-grid">
                      <button v-for="e in g.emojis" :key="e" type="button" class="danmu-emoji-item"
                              @mousedown.prevent="insertEmoji(e)">{{ e }}</button>
                    </div>
                  </template>
                </div>
              </n-tab-pane>
              <n-tab-pane name="kaomoji" tab="颜文字">
                <div class="danmu-kaomoji-panel">
                  <button v-for="k in KAOMOJI" :key="k" type="button" class="danmu-kaomoji-item"
                          @mousedown.prevent="insertEmoji(k)">{{ k }}</button>
                </div>
              </n-tab-pane>
              <n-tab-pane name="sticker" tab="贴纸">
                <div class="danmu-sticker-panel" @scroll.passive="onStickerScroll">
                  <div class="danmu-sticker-search">
                    <NInput v-model:value="stickerSearch" size="small" clearable
                            placeholder="搜索表情包（输入自动搜索）" :maxlength="50"
                            @update:value="onStickerSearchInput" @keyup.enter="doStickerSearch"/>
                    <NButton size="small" type="info" :loading="stickerLoading" @click="doStickerSearch">搜索</NButton>
                  </div>
                  <div v-if="!stickers.length && !stickerLoading" class="danmu-sticker-more">
                    没有找到相关表情包
                  </div>
                  <div class="danmu-sticker-grid">
                    <button v-for="s in stickers" :key="s.url" type="button" class="danmu-sticker-item"
                            :title="s.title" @click="sendSticker(s)">
                      <img :src="s.url" :alt="s.title" loading="lazy"/>
                    </button>
                  </div>
                  <div v-if="stickerLoading" class="danmu-sticker-more">加载中…</div>
                  <div v-else-if="stickerDone" class="danmu-sticker-more">没有更多了</div>
                </div>
              </n-tab-pane>
            </NTabs>
          </NPopover>
          <NButton quaternary size="tiny" title="发送图片（Wails 文件对话框选择）" :loading="uploadingImg > 0"
                   @click="pickChatImage">
            <template #icon>
              <NIcon :component="ImageOutline"/>
            </template>
          </NButton>
        </div>
        <div class="danmu-input-row">
          <NInput v-model:value="text" type="textarea" :autosize="{ minRows: 3, maxRows: 6 }"
                  placeholder="发条弹幕参与互动吧~~~（@ 提及，回车发送，Shift+回车换行，可直接粘贴图片）" clearable :maxlength="1000"
                  @keydown="onInputKeydown" @paste="onInputPaste" @blur="mentionQuery = null"/>
          <NButton type="info" @click="send">发送</NButton>
        </div>
        </template>
      </div>
        <div v-if="uploadingImg > 0" class="danmu-uploading" :style="{ color: themeVars.textColor3 }">
          图片上传中（{{ uploadingImg }}）...
        </div>
      </div>
    </div>
  </div>

  <!-- 登录 / 注册弹窗：复用提示词广场账号体系（与设置页、提示词广场一致） -->
  <PlazaAuthModal v-model:show="authModalShow" v-model:tab="authTab"
                  :api-base="plazaApiBase" @logged-in="onPlazaLoggedIn"/>

  <!-- 图片放大预览：抽屉内部弹出层，点击空白处关闭，滚轮/按钮缩放，按住可拖动平移 -->
  <Transition name="fade">
    <div v-if="previewUrl" :class="['danmu-preview', { 'danmu-preview-dragging': previewDragging }]"
         @click="onPreviewClick" @wheel="onPreviewWheel"
         @pointerdown="onPreviewPointerDown" @pointermove="onPreviewPointerMove" @pointerup="onPreviewPointerUp">
      <img :src="previewUrl" class="danmu-preview-img" draggable="false"
           :style="{ transform: `translate(${previewOffset.x}px, ${previewOffset.y}px) scale(${previewScale})` }" @click.stop/>
      <div class="danmu-preview-toolbar" @click.stop>
        <NButton quaternary circle size="small" title="缩小" @click="zoomPreview(-0.2)">
          <template #icon>
            <NIcon :component="Remove"/>
          </template>
        </NButton>
        <span class="danmu-preview-scale">{{ Math.round(previewScale * 100) }}%</span>
        <NButton quaternary circle size="small" title="放大" @click="zoomPreview(0.2)">
          <template #icon>
            <NIcon :component="Add"/>
          </template>
        </NButton>
        <NButton quaternary circle size="small" title="重置缩放" @click="resetPreviewScale">
          <template #icon>
            <NIcon :component="RefreshOutline"/>
          </template>
        </NButton>
        <NButton quaternary circle size="small" title="下载保存" :loading="savingPreview" @click="savePreviewImage">
          <template #icon>
            <NIcon :component="DownloadOutline"/>
          </template>
        </NButton>
        <NButton quaternary circle size="small" title="复制到剪贴板" :loading="copyingPreview" @click="copyPreviewImage">
          <template #icon>
            <NIcon :component="CopyOutline"/>
          </template>
        </NButton>
      </div>
      <NButton quaternary circle size="small" class="danmu-preview-close" title="关闭"
               @click.stop="previewUrl = ''">
        <template #icon>
          <NIcon :component="CloseOutline"/>
        </template>
      </NButton>
    </div>
  </Transition>
</template>

<style scoped>
/* 右侧边缘触发条（与 AI 助手同款，支持拖拽/吸附/悬浮球） */
.danmu-trigger {
  position: fixed;
  top: 50%;
  right: 0;
  z-index: 9998;
  width: 32px;
  padding: 10px 0;
  border-radius: 12px 0 0 12px;
  background: linear-gradient(135deg, #36cfc9 0%, #1677ff 100%);
  color: #fff;
  cursor: pointer;
  display: flex;
  align-items: center;
  justify-content: center;
  box-shadow: -2px 0 12px rgba(22, 119, 255, 0.4);
  transition: width 0.2s ease, box-shadow 0.2s ease;
  user-select: none;
  touch-action: none;
}
.danmu-trigger:hover {
  width: 40px;
  box-shadow: -4px 0 16px rgba(22, 119, 255, 0.5);
}
/* 悬浮圆球形态：拖离左右边缘后的独立小图标 */
.danmu-trigger-floating {
  width: 48px;
  height: 48px;
  padding: 0;
  border-radius: 50%;
  box-shadow: 0 4px 14px rgba(22, 119, 255, 0.45);
}
.danmu-trigger-floating:hover {
  width: 48px;
  box-shadow: 0 6px 18px rgba(22, 119, 255, 0.55);
}
.danmu-trigger-floating .danmu-trigger-label {
  display: none;
}
.danmu-trigger-floating .danmu-trigger-badge {
  top: 2px;
  left: auto;
  right: 2px;
}
/* 贴左边缘：圆角与阴影镜像（贴右为默认样式） */
.danmu-trigger-dock-left {
  border-radius: 0 12px 12px 0;
  box-shadow: 2px 0 12px rgba(22, 119, 255, 0.4);
}
.danmu-trigger-dock-left:hover {
  box-shadow: 2px 0 16px rgba(22, 119, 255, 0.5);
}
/* 拖动中：禁过渡跟手 + 抓取光标 */
.danmu-trigger-dragging {
  transition: none;
  opacity: 0.9;
  cursor: grabbing;
}
.danmu-trigger-inner {
  position: relative;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 2px;
}
.danmu-trigger-badge {
  position: absolute;
  top: -6px;
  left: 2px;
  min-width: 16px;
  height: 16px;
  padding: 0 4px;
  border-radius: 8px;
  background: #f97316;
  color: #fff;
  font-size: 10px;
  line-height: 16px;
  text-align: center;
  font-weight: 600;
  box-shadow: 0 0 6px rgba(248, 113, 113, 0.9);
}
.danmu-trigger-label {
  font-size: 11px;
  writing-mode: vertical-lr;
  letter-spacing: 2px;
}

/* 抽屉：常驻渲染，关闭态隐藏且不响应交互，打开时瞬时可见 */
.danmu-drawer-wrap {
  position: fixed;
  inset: 0;
  z-index: 9999;
  pointer-events: none;
  visibility: hidden;
  transition: visibility 0s 0.25s;
}
.danmu-drawer-wrap.drawer-open {
  visibility: visible;
  transition: visibility 0s;
}
.danmu-drawer-wrap > * {
  pointer-events: auto;
}
.danmu-drawer-mask {
  position: absolute;
  inset: 0;
  background: rgba(0, 0, 0, 0.35);
  cursor: pointer;
  opacity: 0;
  transition: opacity 0.25s ease;
}
.danmu-drawer-wrap.drawer-open .danmu-drawer-mask {
  opacity: 1;
}
.danmu-drawer-panel {
  position: absolute;
  top: 0;
  right: 0;
  bottom: 0;
  width: 40vw;
  min-width: 360px;
  max-width: calc(100vw - 48px);
  background: #ffffff; /* 兜底色；实际由 inline style 的主题 cardColor 覆盖 */
  box-shadow: -8px 0 24px rgba(0, 0, 0, 0.15);
  overflow: hidden;
  display: flex;
  flex-direction: column;
  transform: translateX(100%);
  transition: transform 0.25s ease;
}
.danmu-drawer-wrap.drawer-open .danmu-drawer-panel {
  transform: translateX(0);
}

.danmu-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 12px 16px;
  border-bottom: 1px solid rgba(128, 128, 128, 0.25);
  flex-shrink: 0;
}
.danmu-header-left {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}
.danmu-header-right {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}
.danmu-title {
  font-size: 15px;
  font-weight: 600;
}
.danmu-subtitle {
  font-size: 12px;
  line-height: 1;
  white-space: nowrap;
}

.danmu-list {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 12px 16px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}
/* 内容区（列表 + 输入），登录蒙版覆盖其上 */
.danmu-body {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  position: relative;
}

/* —— 聊天气泡布局：他人消息靠左带头像，自己消息靠右高亮气泡 —— */
.danmu-msg {
  display: flex;
  align-items: flex-start;
  gap: 8px;
}
.danmu-msg-own {
  flex-direction: row-reverse;
}
.danmu-msg-own .danmu-msg-main {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
}
.danmu-avatar {
  flex-shrink: 0;
  position: relative;
  width: 30px;
  height: 30px;
  border-radius: 50%;
  color: #fff;
  font-size: 13px;
  font-weight: 600;
  display: flex;
  align-items: center;
  justify-content: center;
  user-select: none;
  margin-top: 18px;
  overflow: hidden;
}
.danmu-avatar-img {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  object-fit: cover;
}
.danmu-user-tag {
  cursor: pointer;
}
.danmu-user-tag-avatar {
  display: inline-block;
  width: 14px;
  height: 14px;
  border-radius: 50%;
  overflow: hidden;
  margin-right: 3px;
  vertical-align: -2px;
}
.danmu-user-tag-avatar img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  display: block;
}
.danmu-avatar-preview {
  width: 72px;
  height: 72px;
  border-radius: 50%;
  color: #fff;
  font-size: 26px;
  font-weight: 600;
  display: flex;
  align-items: center;
  justify-content: center;
  overflow: hidden;
}
.danmu-avatar-preview img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}
.danmu-profile-title {
  font-size: 15px;
  font-weight: 600;
}
.danmu-msg-main {
  min-width: 0;
  max-width: 86%;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
}
.danmu-msg-meta {
  display: flex;
  align-items: baseline;
  gap: 6px;
  font-size: 11.5px;
  line-height: 1;
  margin-bottom: 3px;
}
.danmu-msg-user {
  font-weight: 600;
}
.danmu-msg-time {
  font-variant-numeric: tabular-nums;
  opacity: 0.85;
}
.danmu-bubble {
  padding: 6px 10px;
  border-radius: 10px;
  word-break: break-word;
  font-size: 13px;
  line-height: 1.6;
  text-align: left;
}
.danmu-bubble-other {
  background: rgba(128, 128, 128, 0.12);
  border-top-left-radius: 2px;
}
.danmu-bubble-own {
  background: rgba(22, 119, 255, 0.14);
  border-top-right-radius: 2px;
}
/* Markdown 消息排版（v-html 内容需 :deep 穿透 scoped 作用域）
   对齐 AI 解读弹窗（newsList.vue .ai-news-md）的紧凑排版：小字号、标题不放大、全部自然左对齐 */
.danmu-msg-md :deep(*) {
  text-align: left;
}
.danmu-msg-md :deep(p) {
  margin: 4px 0;
  font-size: 13px;
  line-height: 1.6;
  white-space: pre-wrap;
  word-break: break-word;
}
.danmu-msg-md :deep(h1),
.danmu-msg-md :deep(h2),
.danmu-msg-md :deep(h3),
.danmu-msg-md :deep(h4),
.danmu-msg-md :deep(h5),
.danmu-msg-md :deep(h6) {
  font-size: 13.5px;
  font-weight: 600;
  line-height: 1.5;
  margin: 10px 0 6px;
  padding: 0 0 4px;
  border-bottom: none;
}
/* 消息开头的标题不加上边距，避免与时间行脱节 */
.danmu-msg-md :deep(h1:first-child),
.danmu-msg-md :deep(h2:first-child),
.danmu-msg-md :deep(h3:first-child),
.danmu-msg-md :deep(h4:first-child) {
  margin-top: 0;
}
.danmu-msg-md :deep(ul),
.danmu-msg-md :deep(ol) {
  margin: 4px 0;
  padding-left: 20px;
}
.danmu-msg-md :deep(li) {
  margin: 2px 0;
  font-size: 13px;
  line-height: 1.6;
}
.danmu-msg-md :deep(li > p) {
  margin: 0;
}
.danmu-msg-md :deep(blockquote) {
  margin: 6px 0;
  padding: 2px 10px;
  font-size: 12.5px;
  border-left: 3px solid rgba(22, 119, 255, 0.45);
  border-radius: 0 6px 6px 0;
  background: rgba(22, 119, 255, 0.06);
  cursor: pointer;
}
/* 引用跳转定位：命中消息闪烁提示 */
.danmu-msg-flash .danmu-bubble {
  animation: danmuFlash 1.6s ease;
}
@keyframes danmuFlash {
  0%, 50% { box-shadow: 0 0 0 2px #1677ff; }
  100% { box-shadow: none; }
}
.danmu-msg-md :deep(blockquote p) {
  margin: 0;
  font-size: 12.5px;
}
.danmu-msg-md :deep(code) {
  font-size: 12px;
  padding: 1px 5px;
  border-radius: 4px;
  background: rgba(128, 128, 128, 0.16);
}
.danmu-msg-md :deep(pre) {
  margin: 6px 0;
  padding: 8px 10px;
  border-radius: 6px;
  background: rgba(128, 128, 128, 0.12);
  overflow-x: auto;
  line-height: 1.5;
}
.danmu-msg-md :deep(pre code) {
  padding: 0;
  background: none;
}
.danmu-msg-md :deep(table) {
  display: block;
  max-width: 100%;
  overflow-x: auto;
  border-collapse: collapse;
  margin: 6px 0;
  font-size: 12.5px;
}
.danmu-msg-md :deep(th),
.danmu-msg-md :deep(td) {
  border: 1px solid rgba(128, 128, 128, 0.35);
  padding: 3px 8px;
  text-align: left;
}
.danmu-msg-md :deep(th) {
  background: rgba(128, 128, 128, 0.1);
  font-weight: 600;
  white-space: nowrap;
}
.danmu-msg-md :deep(tbody tr:nth-child(2n) td) {
  background: rgba(128, 128, 128, 0.05);
}
.danmu-msg-md :deep(hr) {
  border: none;
  border-top: 1px dashed rgba(128, 128, 128, 0.3);
  margin: 8px 0;
}
.danmu-msg-md :deep(a) {
  color: #1677ff;
  text-decoration: none;
}
.danmu-msg-md :deep(a:hover) {
  text-decoration: underline;
}
.danmu-msg-md :deep(strong) {
  font-weight: 600;
}
.danmu-msg-md :deep(img) {
  display: block;
  max-width: 160px;
  max-height: 120px;
  margin: 4px 0;
  border-radius: 6px;
  cursor: zoom-in;
}
/* 登录蒙版：遮住列表与输入区（header 保持可见），提供登录入口 */
.danmu-login-overlay {
  position: absolute;
  inset: 0;
  z-index: 10;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
}
.danmu-login-icon {
  width: 72px;
  height: 72px;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  background: linear-gradient(135deg, rgba(54, 207, 201, 0.18) 0%, rgba(22, 119, 255, 0.18) 100%);
  color: #1677ff;
}
.danmu-login-title {
  font-size: 16px;
  font-weight: 600;
}
.danmu-login-desc {
  font-size: 13px;
  margin-bottom: 6px;
}
.danmu-uploading {
  padding: 0 16px 8px;
  font-size: 12px;
  flex-shrink: 0;
}
.danmu-pending {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  padding: 12px 16px 0;
  flex-shrink: 0;
}
.danmu-pending-item {
  position: relative;
  width: 56px;
  height: 56px;
}
.danmu-pending-img {
  width: 56px;
  height: 56px;
  object-fit: cover;
  border-radius: 6px;
  cursor: pointer;
  border: 1px solid rgba(128, 128, 128, 0.3);
}
.danmu-pending-remove {
  position: absolute;
  top: -6px;
  right: -6px;
  background: rgba(0, 0, 0, 0.6);
}

.danmu-input-wrap {
  border-top: 1px solid rgba(128, 128, 128, 0.25);
  flex-shrink: 0;
  position: relative;
}
/* 只读模式：隐藏输入区全部交互元素，仅显示暂停发言横幅 */
.danmu-readonly > *:not(.danmu-readonly-banner) {
  display: none;
}
.danmu-readonly-banner {
  padding: 14px 16px;
  text-align: center;
  font-size: 12.5px;
  color: #faad14;
}
/* 系统公告消息：橙色官方样式，与普通用户消息区分 */
.danmu-msg-announce .danmu-avatar {
  background: linear-gradient(135deg, #ffa940, #fa541c) !important;
}
.danmu-msg-announce .danmu-bubble-other {
  background: rgba(250, 173, 20, 0.12);
  border: 1px solid rgba(250, 173, 20, 0.45);
}
.danmu-announce-badge {
  flex-shrink: 0;
  padding: 0 6px;
  border-radius: 3px;
  background: linear-gradient(135deg, #ffa940, #fa541c);
  color: #fff;
  font-size: 10px;
  line-height: 16px;
}
/* 输入工具栏（表情/图片）：QQ 群聊同款布局 */
.danmu-toolbar {
  display: flex;
  align-items: center;
  gap: 2px;
  padding: 0 12px;
}
.danmu-toolbar :deep(.n-button__icon) {
  font-size: 18px;
}
.danmu-emoji-panel {
  max-height: 260px;
  overflow-y: auto;
}
.danmu-emoji-group {
  font-size: 12px;
  opacity: 0.6;
  padding: 6px 4px 2px;
}
.danmu-emoji-grid {
  display: grid;
  grid-template-columns: repeat(9, 1fr);
  gap: 2px;
}
.danmu-emoji-item {
  font-size: 19px;
  line-height: 1.4;
  background: none;
  border: none;
  cursor: pointer;
  border-radius: 4px;
  padding: 2px;
}
.danmu-emoji-item:hover {
  background: rgba(22, 119, 255, 0.12);
}
/* 颜文字面板 */
.danmu-kaomoji-panel {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
  max-height: 260px;
  overflow-y: auto;
  padding: 4px 2px;
}
.danmu-kaomoji-item {
  background: none;
  border: 1px solid rgba(128, 128, 128, 0.3);
  border-radius: 12px;
  padding: 3px 8px;
  font-size: 12px;
  cursor: pointer;
  white-space: nowrap;
}
.danmu-kaomoji-item:hover {
  border-color: #1677ff;
  color: #1677ff;
}
/* 热门表情包面板：滚动分页加载 */
.danmu-sticker-panel {
  max-height: 320px;
  overflow-y: auto;
}
.danmu-sticker-search {
  display: flex;
  gap: 6px;
  padding: 0 2px 8px;
}
.danmu-sticker-search :deep(.n-input) {
  flex: 1;
}
.danmu-sticker-more {
  text-align: center;
  font-size: 11px;
  opacity: 0.55;
  padding: 8px 0 4px;
}
.danmu-sticker-grid {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 6px;
}
.danmu-sticker-item {
  background: none;
  border: none;
  cursor: pointer;
  border-radius: 6px;
  padding: 3px;
}
.danmu-sticker-item:hover {
  background: rgba(22, 119, 255, 0.12);
}
.danmu-sticker-item img {
  width: 100%;
  height: 72px;
  object-fit: cover;
  display: block;
  border-radius: 4px;
}
.danmu-input-row {
  display: flex;
  align-items: flex-end;
  gap: 8px;
  padding: 12px 16px;
  text-align: left;
}
/* 输入框占满剩余宽度，文本/占位符左对齐（覆盖父级可能继承的居中） */
.danmu-input-row :deep(.n-input) {
  flex: 1;
  text-align: left;
}
/* 引用条：输入框上方，显示被引用者与摘要 */
.danmu-quote-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 8px 16px 0;
  padding: 6px 10px;
  border-radius: 6px;
  background: rgba(22, 119, 255, 0.08);
  border-left: 3px solid rgba(22, 119, 255, 0.45);
  font-size: 12px;
  cursor: pointer;
}
.danmu-quote-avatar {
  flex-shrink: 0;
  width: 20px;
  height: 20px;
  border-radius: 50%;
  overflow: hidden;
  color: #fff;
  font-size: 11px;
  font-weight: 600;
  display: flex;
  align-items: center;
  justify-content: center;
}
.danmu-quote-avatar img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}
.danmu-quote-text {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 1px;
  overflow: hidden;
}
.danmu-quote-excerpt {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  opacity: 0.8;
}
/* @ 候选下拉 */
.danmu-mention-pop {
  position: absolute;
  left: 16px;
  right: 16px;
  bottom: calc(100% + 4px);
  z-index: 20;
  max-height: 220px;
  overflow-y: auto;
  border-radius: 8px;
  background: rgba(128, 128, 128, 0.96);
  box-shadow: 0 4px 16px rgba(0, 0, 0, 0.25);
  padding: 4px;
  display: flex;
  flex-direction: column;
}
.danmu-mention-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 8px;
  border: none;
  background: none;
  border-radius: 6px;
  font-size: 13px;
  text-align: left;
  cursor: pointer;
  width: 100%;
}
.danmu-mention-item:hover {
  background: rgba(22, 119, 255, 0.15);
}
.danmu-mention-name {
  font-weight: 600;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.danmu-mention-username {
  font-size: 11px;
  opacity: 0.7;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.danmu-mention-avatar {
  flex-shrink: 0;
  width: 20px;
  height: 20px;
  border-radius: 50%;
  overflow: hidden;
  color: #fff;
  font-size: 11px;
  font-weight: 600;
  display: flex;
  align-items: center;
  justify-content: center;
}
.danmu-mention-avatar img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}
/* 消息内 @提及 高亮 */
.danmu-msg-md :deep(.danmu-mention) {
  color: #1677ff;
  font-weight: 600;
  background: rgba(22, 119, 255, 0.1);
  border-radius: 3px;
  padding: 0 2px;
}
/* 引用按钮：悬停消息时浮出于气泡下方（绝对定位不占布局空间） */
.danmu-msg-main {
  position: relative;
}
.danmu-quote-btn {
  position: absolute;
  bottom: -18px;
  left: 10px;
  opacity: 0;
  transition: opacity 0.15s ease;
  z-index: 5;
}
.danmu-msg-own .danmu-quote-btn {
  left: auto;
  right: 10px;
}
.danmu-msg:hover .danmu-quote-btn {
  opacity: 1;
}

/* 滚动条隐藏（与首页三列面板一致） */
.thin-scroll {
  scrollbar-width: none;
}
.thin-scroll::-webkit-scrollbar {
  display: none;
}

.fade-enter-active, .fade-leave-active {
  transition: opacity 0.2s ease;
}
.fade-enter-from, .fade-leave-to {
  opacity: 0;
}

/* 图片放大预览层：z-index 高于抽屉面板(9999) */
.danmu-preview {
  position: fixed;
  inset: 0;
  z-index: 10001;
  background: rgba(0, 0, 0, 0.82);
  display: flex;
  align-items: center;
  justify-content: center;
  cursor: grab;
}
.danmu-preview-dragging {
  cursor: grabbing;
}
.danmu-preview-img {
  max-width: 92vw;
  max-height: 88vh;
  object-fit: contain;
  border-radius: 8px;
  box-shadow: 0 8px 32px rgba(0, 0, 0, 0.5);
  cursor: default;
  user-select: none;
  transition: transform 0.15s ease;
  will-change: transform;
}
.danmu-preview-toolbar {
  position: absolute;
  bottom: 28px;
  left: 50%;
  transform: translateX(-50%);
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 4px 10px;
  border-radius: 20px;
  background: rgba(0, 0, 0, 0.55);
  color: #fff;
}
.danmu-preview-toolbar .n-button {
  color: #fff;
}
.danmu-preview-scale {
  min-width: 44px;
  text-align: center;
  font-size: 12px;
}
.danmu-preview-close {
  position: absolute;
  top: 16px;
  right: 16px;
  color: #fff;
  background: rgba(0, 0, 0, 0.4);
}
</style>
