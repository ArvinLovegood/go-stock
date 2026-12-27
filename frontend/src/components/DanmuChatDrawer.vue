<script setup>
// 弹幕聊天室：参考 AI 助手抽屉交互（右侧边缘触发条 + 滑出抽屉 + 底部输入）。
// 挂载于 App.vue 全局；广播消息以聊天气泡呈现（含 24h 回放），发送后由服务端回显一次。
// 需登录提示词广场账号使用：WS 连接强制携带 token，未登录打开抽屉显示登录蒙版。
import { computed, nextTick, onBeforeMount, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { NButton, NIcon, NTag, useThemeVars } from 'naive-ui'
import { useMessage } from 'naive-ui'
import { ChatboxOutline, CloseOutline } from '@vicons/ionicons5'
import { GetConfig, SaveImage, DownloadImageAsBase64 } from '../../wailsjs/go/main/SystemService'
import { PromptPlazaRequest, PickImageFileAsDataUrl, FetchDogeStickers, SearchDogeStickers } from '../../wailsjs/go/main/AgentService'
import { createDanmuSocket } from '../utils/danmuSocket'
import { DANMU_SHARE_EVENT } from '../utils/danmuShare'
import { useEdgeTriggerDrag } from './useEdgeTriggerDrag'
import { BrowserOpenURL } from '../../wailsjs/runtime'
import PlazaAuthModal from './plazaAuthModal.vue'
import DanmuMessageList from './danmu/DanmuMessageList.vue'
import DanmuComposer from './danmu/DanmuComposer.vue'
import DanmuImagePreview from './danmu/DanmuImagePreview.vue'
import DanmuProfileOverlay from './danmu/DanmuProfileOverlay.vue'
import { createDanmuMarkdown } from './danmu/danmuMarkdown'
import { HOT_STICKERS } from './danmu/danmuEmojiData'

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

// 已出现的用户名/昵称集合：@提及只高亮这些真实用户（防止任意 @文本 被误渲染）
const mentionNames = computed(() => {
  const names = new Set()
  for (const m of messages.value) {
    if (m.username) names.add(m.username)
    if (m.nickname) names.add(m.nickname)
  }
  return names
})
const { renderDanmuMarkdown } = createDanmuMarkdown(() => mentionNames.value)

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

function bindListRef(el) {
  listRef.value = el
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
        <DanmuMessageList
          :messages="messages"
          :flash-idx="flashIdx"
          :theme-vars="themeVars"
          :bind-list-ref="bindListRef"
          @list-click="onListClick"
          @quote="setQuote"
        />

        <DanmuProfileOverlay
          :show-login="!isLoggedIn"
          :show-profile="profileOverlayShow"
          :theme-vars="themeVars"
          :my-username="myUsername"
          :uploading-avatar="uploadingAvatar"
          :profile-saving="profileSaving"
          v-model:nickname="profileForm.nickname"
          v-model:avatar="profileForm.avatar"
          @login="authModalShow = true"
          @pick-avatar="pickAvatarImage"
          @cancel-profile="profileOverlayShow = false"
          @save-profile="saveProfile"
        />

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
      <DanmuComposer
        v-model:text="text"
        v-model:emoji-pop-show="emojiPopShow"
        v-model:emoji-tab="emojiTab"
        v-model:sticker-search="stickerSearch"
        :quote="quote"
        :mention-candidates="mentionCandidates"
        :recent-emojis="recentEmojis"
        :stickers="stickers"
        :sticker-loading="stickerLoading"
        :sticker-done="stickerDone"
        :uploading-img="uploadingImg"
        :theme-vars="themeVars"
        :read-only="DANMU_READ_ONLY"
        @jump-quote="(q) => jumpToQuoteById(q.id, q.name, q.excerpt)"
        @clear-quote="quote = null"
        @insert-mention="insertMention"
        @insert-emoji="insertEmoji"
        @sticker-search-input="onStickerSearchInput"
        @sticker-search="doStickerSearch"
        @sticker-scroll="onStickerScroll"
        @send-sticker="sendSticker"
        @pick-image="pickChatImage"
        @keydown="onInputKeydown"
        @paste="onInputPaste"
        @blur-mention="mentionQuery = null"
        @send="send"
      />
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
  <DanmuImagePreview
    :preview-url="previewUrl"
    :preview-scale="previewScale"
    :preview-offset="previewOffset"
    :preview-dragging="previewDragging"
    :saving-preview="savingPreview"
    :copying-preview="copyingPreview"
    @close="previewUrl = ''"
    @preview-click="onPreviewClick"
    @wheel="onPreviewWheel"
    @pointerdown="onPreviewPointerDown"
    @pointermove="onPreviewPointerMove"
    @pointerup="onPreviewPointerUp"
    @zoom="zoomPreview"
    @reset="resetPreviewScale"
    @save="savePreviewImage"
    @copy="copyPreviewImage"
  />
</template>

<style scoped src="./danmu/danmu-chat-drawer.css"></style>
