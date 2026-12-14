<script setup>
// 弹幕聊天室：参考 AI 助手抽屉交互（右侧边缘触发条 + 滑出抽屉 + 底部输入）。
// 挂载于 App.vue 全局；广播消息以聊天气泡呈现（含 24h 回放），发送后由服务端回显一次。
// 需登录提示词广场账号使用：WS 连接强制携带 token，未登录打开抽屉显示登录蒙版。
import { nextTick, onBeforeMount, onBeforeUnmount, ref, watch } from 'vue'
import { NButton, NEmpty, NIcon, NInput, NTag, useThemeVars } from 'naive-ui'
import { useMessage } from 'naive-ui'
import { ChatboxOutline, CloseOutline } from '@vicons/ionicons5'
import { GetConfig } from '../../wailsjs/go/main/SystemService'
import { PromptPlazaRequest } from '../../wailsjs/go/main/AgentService'
import { createDanmuSocket } from '../utils/danmuSocket'
import { DANMU_SHARE_EVENT } from '../utils/danmuShare'
import { useEdgeTriggerDrag } from './useEdgeTriggerDrag'
import PlazaAuthModal from './plazaAuthModal.vue'
import MarkdownIt from 'markdown-it'
import DOMPurify from 'dompurify'

const message = useMessage()
// 自绘抽屉不依赖 CSS 变量（--n-color-modal 在 fixed 元素上可能取不到导致透明背景），显式取主题色
const themeVars = useThemeVars()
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
  })
  // 接收各业务组件（AI 解读弹窗、AI 助手等）的「分享到聊天室」事件
  window.addEventListener(DANMU_SHARE_EVENT, onDanmuShare)
})

/** 分享到聊天室：校验登录/启用/连接状态后经 WS 发送，成功则打开抽屉展示服务端回显 */
function onDanmuShare(e) {
  const mdText = String(e.detail?.text || '').trim()
  if (!mdText) return
  if (!enableDanmu.value) {
    message.warning('弹幕聊天室未启用，请在设置页开启后再分享')
    return
  }
  if (!isLoggedIn.value) {
    drawerVisible.value = true
    authModalShow.value = true
    message.warning('请先登录提示词广场账号后再分享')
    return
  }
  if (!ws.value || !ws.value.send(mdText)) {
    message.error('弹幕服务未连接，分享失败，请稍后再试')
    return
  }
  drawerVisible.value = true
  message.success('已分享到弹幕聊天室')
}

/** 解析服务端消息信封 {"type":"msg","userId","username","content","ts"}；纯文本兜底（异常场景不丢消息） */
function parseDanmuMessage(raw) {
  try {
    const obj = JSON.parse(raw)
    if (obj && obj.type === 'msg' && typeof obj.content === 'string') {
      return {
        userId: Number(obj.userId) || 0,
        username: String(obj.username || ''),
        content: obj.content,
        ts: Number(obj.ts) || Date.now(),
      }
    }
  } catch (_) { /* 非 JSON：兼容纯文本 */ }
  return { userId: 0, username: '', content: raw, ts: Date.now() }
}

function connectWs() {
  ws.value = createDanmuSocket(
    (event) => {
      if (!enableDanmu.value) return
      const raw = String(event.data ?? '').trim()
      if (!raw) return
      const msg = parseDanmuMessage(raw)
      const isReplay = Date.now() < replayWindowEnd
      // 重连场景：服务端 upgrade 后会重发 24h 全量回放，与列表中已显示的旧消息重复
      // （表现为同一批弹幕出现两次）。回放是完整快照，故在窗口内收到首条消息时
      // 清空列表用回放整体替换，而非追加。
      if (isReplay && replayFlushPending) {
        messages.value = []
        replayFlushPending = false
      }
      messages.value.push({
        isOwn: msg.userId > 0 && msg.userId === myUserId.value,
        username: msg.username,
        html: renderDanmuMarkdown(msg.content),
        ts: msg.ts,
      })
      if (messages.value.length > MAX_MESSAGES) messages.value.shift()
      // 连接成功后短时间窗内到达的是服务端 24h 回放的历史消息：只进列表不计未读，
      // 避免用户已看过历史弹幕后每次重启/重连又重新提示未读；未读只统计抽屉关闭期间实时收到的新消息
      if (!drawerVisible.value && !isReplay) unread.value++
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

// 打开抽屉清零未读；未登录则弹出登录弹窗（蒙版已在抽屉内容区呈现）
watch(drawerVisible, (visible) => {
  if (!visible) return
  unread.value = 0
  if (!isLoggedIn.value) {
    authModalShow.value = true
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
  message.success('登录成功，欢迎加入弹幕聊天室')
}
watch(() => messages.value.length, async () => {
  if (!drawerVisible.value) return
  await nextTick()
  const el = listRef.value
  if (el) el.scrollTop = el.scrollHeight
})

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
  if (!isLoggedIn.value) {
    authModalShow.value = true
    return
  }
  const parts = []
  if (text.value) parts.push(text.value)
  for (const img of pendingImages.value) parts.push(img.url)
  const payload = parts.join('\n')
  if (!payload) {
    message.warning("请输入弹幕内容")
    return
  }
  if (!ws.value || !ws.value.send(payload)) {
    message.error("弹幕服务未连接，请稍后再试")
    return
  }
  text.value = ''
  pendingImages.value = []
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

async function uploadImageFile(file) {
  const dataUrl = await readAsDataUrl(file)
  const token = String(localStorage.getItem('promptPlazaToken') || '')
  const resp = await PromptPlazaRequest('POST', plazaApiBase.value, '/feedback/images', null,
    JSON.stringify({ image: dataUrl, filename: file.name || 'danmu.png' }), token)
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
const BARE_IMG_RE = /(?<!\()(https?:\/\/[^\s"<>]+?\.(?:png|jpe?g|gif|webp)(?:\?[^\s]*)?|https?:\/\/img\.scdn\.io[^\s"<>]+)/gi
const mdRenderer = new MarkdownIt({ html: false, linkify: true, breaks: true })

function renderDanmuMarkdown(text) {
  // 裸图片链接（未写 markdown 图片语法）转换为图片，排除已在链接/图片括号内的 URL 防止二次包裹
  const withImgs = String(text || '').replace(BARE_IMG_RE, (m) => `![](${m})`)
  return DOMPurify.sanitize(mdRenderer.render(withImgs))
}

function openImage(url) {
  previewUrl.value = url
}

/** v-html 内容无法直接绑定事件：在列表容器上委托处理消息内图片点击 → 放大预览 */
function onListClick(e) {
  const img = e.target && typeof e.target.closest === 'function' ? e.target.closest('img') : null
  if (img && img.src) openImage(img.src)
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
         title="弹幕聊天室（按住可拖动）">
      <div class="danmu-trigger-inner">
        <NIcon :component="ChatboxOutline" size="20"/>
        <span class="danmu-trigger-label">弹幕</span>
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
          <div class="danmu-title-wrap">
            <n-flex align="center" :size="8">
              <span class="danmu-title">弹幕聊天室</span>
              <NTag size="small" :type="statusType[status]" :bordered="false">{{ statusText[status] }}</NTag>
              <NTag v-if="myUsername" size="small" round :bordered="false" type="info">
                <NIcon :component="ChatboxOutline" size="12" style="margin-right: 3px; vertical-align: -2px"/>
                {{ myUsername }}
              </NTag>
            </n-flex>
            <span class="danmu-subtitle" :style="{ color: themeVars.textColor3 }">只显示最近 24 小时的消息</span>
          </div>
        </div>
        <NButton quaternary circle size="small" title="关闭" @click="drawerVisible = false">
          <template #icon>
            <NIcon :component="CloseOutline"/>
          </template>
        </NButton>
      </div>

      <div class="danmu-body">
        <div ref="listRef" class="danmu-list thin-scroll"
             :style="{ color: themeVars.textColorBase }"
             @click="onListClick">
          <NEmpty v-if="messages.length === 0" description="还没有弹幕，来发第一条吧~" style="margin-top: 48px;"/>
          <div v-for="(m, i) in messages" :key="i" :class="['danmu-msg', { 'danmu-msg-own': m.isOwn }]">
            <div v-if="!m.isOwn" class="danmu-avatar" :style="{ background: avatarColor(m.username) }">
              {{ avatarChar(m.username) }}
            </div>
            <div class="danmu-msg-main">
              <div class="danmu-msg-meta">
                <span class="danmu-msg-user" :style="{ color: themeVars.textColor3 }">{{ m.username || '匿名' }}</span>
                <span class="danmu-msg-time" :style="{ color: themeVars.textColor3 }">{{ formatTime(m.ts) }}</span>
              </div>
              <div :class="['danmu-bubble', 'danmu-msg-md', m.isOwn ? 'danmu-bubble-own' : 'danmu-bubble-other']"
                   v-html="m.html"></div>
            </div>
          </div>
        </div>

        <!-- 登录蒙版：未登录时遮住消息列表与输入区，header 保持可见以便关闭抽屉 -->
        <div v-if="!isLoggedIn" class="danmu-login-overlay" :style="{ background: themeVars.cardColor }">
          <div class="danmu-login-icon">
            <NIcon :component="ChatboxOutline" size="44"/>
          </div>
          <div class="danmu-login-title" :style="{ color: themeVars.textColorBase }">登录后加入弹幕聊天室</div>
          <div class="danmu-login-desc" :style="{ color: themeVars.textColor3 }">
            与社区用户实时互动，分享 AI 分析与投资灵感
          </div>
          <NButton type="info" @click="authModalShow = true">立即登录 / 注册</NButton>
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
        <div class="danmu-input-row" :style="{ borderTopColor: themeVars.dividerColor }">
          <NInput v-model:value="text" type="textarea" :autosize="{ minRows: 1, maxRows: 4 }"
                  placeholder="发条弹幕参与互动吧~~~（可直接粘贴图片，回车发送）" clearable :maxlength="120"
                  @keydown="onInputKeydown" @paste="onInputPaste"/>
          <NButton type="info" @click="send">发送</NButton>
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

  <!-- 图片放大预览：抽屉内部弹出层，点击任意处关闭 -->
  <Transition name="fade">
    <div v-if="previewUrl" class="danmu-preview" @click="previewUrl = ''" title="点击关闭">
      <img :src="previewUrl" class="danmu-preview-img" @click.stop/>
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
}
.danmu-title-wrap {
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.danmu-title {
  font-size: 15px;
  font-weight: 600;
}
.danmu-subtitle {
  font-size: 12px;
  line-height: 1;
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

.danmu-input-row {
  display: flex;
  gap: 8px;
  padding: 12px 16px;
  border-top: 1px solid rgba(128, 128, 128, 0.25);
  flex-shrink: 0;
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
  cursor: zoom-out;
}
.danmu-preview-img {
  max-width: 92vw;
  max-height: 88vh;
  object-fit: contain;
  border-radius: 8px;
  box-shadow: 0 8px 32px rgba(0, 0, 0, 0.5);
  cursor: default;
  user-select: none;
}
.danmu-preview-close {
  position: absolute;
  top: 16px;
  right: 16px;
  color: #fff;
  background: rgba(0, 0, 0, 0.4);
}
</style>
