<script setup>
/**
 * 全局圣诞主题特效：
 * - 节日窗口内自动开启，跨过窗口自动消失（无需重启应用）
 * - Canvas 飘雪（不拦截鼠标事件）+ 顶部彩灯串 + 右上角可关闭的小徽标
 * - 趣味互动：鼠标星尘尾迹、点击彩色迸溅、偶尔飘落的糖果棒/礼物/铃铛彩蛋、
 *   圣诞老人定期从屏幕上方飞过
 * - 用户关闭后本次运行内不再出现，下次启动恢复
 */
import { nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import {
  dismissChristmasForYear,
  isChristmasActive,
  isChristmasDismissed,
  markChristmasIntroPlayed,
  resetChristmasDismiss,
  shouldPlayChristmasIntro,
} from '../utils/christmas'

const visible = ref(false)
const dismissed = ref(false)
const introVisible = ref(false)
const introMode = ref('intro')  // intro=一次性开场动画 flyby=定期空中飞过
const canvasRef = ref(null)
const lightsRef = ref(null)
const lightsReady = ref(false)
const lightBox = ref({ w: 0, h: 0, iw: 0, ih: 0, r: 8 })
const lightBulbs = ref([])

const BODY_CLASS = 'go-stock-xmas'

let checkTimer = null
let lightsTimer = null
let flybyTimer = null
let flybyFirstTimer = null
let rafId = 0
let lastFrame = 0
let ctx = null
let width = 0
let height = 0
let flakes = []
let glowSprites = []       // 各色柔光雪点贴图（预渲染）
let crystalSprites = []    // 各色六角冰晶贴图（预渲染）
let specialSprites = []    // 彩蛋贴图：糖果棒 / 礼物盒 / 金铃铛（预渲染）
let spritesReady = false
let sparks = []            // 鼠标星尘尾迹 + 点击迸溅粒子
let specials = []          // 空中偶尔飘落的节日彩蛋
let nextSpecialAt = 0      // 下一个彩蛋生成时间戳
let lastMouse = null       // 上一次鼠标位置（星尘尾迹按移动距离节流）
// 圣诞炫彩色板：冰白 / 金 / 红 / 绿 / 冰蓝 / 粉 / 橙 / 紫 / 青绿（core 为近白粉彩色，mid 为饱和主色）
const SNOW_PALETTE = [
  { core: '255,255,255', mid: '210,230,255' },
  { core: '255,232,165', mid: '255,170,40' },
  { core: '255,180,185', mid: '255,80,95' },
  { core: '185,255,210', mid: '60,220,130' },
  { core: '200,232,255', mid: '80,160,255' },
  { core: '255,210,242', mid: '245,120,220' },
  { core: '255,205,160', mid: '255,130,30' },
  { core: '225,200,255', mid: '170,90,255' },
  { core: '180,255,245', mid: '30,210,200' },
]

// 彩灯带：沿菜单卡片边缘绕一圈（圆角矩形等距布灯）
const BULB_COLORS = ['#ff4d4f', '#ffd666', '#52c41a', '#69c0ff', '#ff85c0']

/** 在圆角矩形周长上，距离起点 d 处的坐标 */
function pointOnRoundRect(d, w, h, r) {
  const sw = Math.max(0, w - 2 * r)
  const sh = Math.max(0, h - 2 * r)
  const arc = (Math.PI * r) / 2
  const segs = [
    { len: sw, at: t => ({ x: r + sw * t, y: 0 }) },
    { len: arc, at: t => { const a = -Math.PI / 2 + t * Math.PI / 2; return { x: w - r + r * Math.cos(a), y: r + r * Math.sin(a) } } },
    { len: sh, at: t => ({ x: w, y: r + sh * t }) },
    { len: arc, at: t => { const a = t * Math.PI / 2; return { x: w - r + r * Math.cos(a), y: h - r + r * Math.sin(a) } } },
    { len: sw, at: t => ({ x: w - r - sw * t, y: h }) },
    { len: arc, at: t => { const a = Math.PI / 2 + t * Math.PI / 2; return { x: r + r * Math.cos(a), y: h - r + r * Math.sin(a) } } },
    { len: sh, at: t => ({ x: 0, y: h - r - sh * t }) },
    { len: arc, at: t => { const a = Math.PI + t * Math.PI / 2; return { x: r + r * Math.cos(a), y: r + r * Math.sin(a) } } },
  ]
  const total = segs.reduce((s, seg) => s + seg.len, 0) || 1
  let rest = ((d % total) + total) % total
  for (const seg of segs) {
    if (rest <= seg.len) return seg.at(rest / seg.len || 0)
    rest -= seg.len
  }
  return { x: r, y: 0 }
}

/** 测量菜单卡片并重新布置灯带（响应式布局变化后能自动跟随） */
function layoutLights() {
  const host = document.querySelector('.app-navigation .n-card') || document.querySelector('.app-navigation')
  if (!host) { lightsReady.value = false; return }
  const rect = host.getBoundingClientRect()
  const pad = 3                                   // 灯带略微外扩，像是绕在卡片边缘
  const w = Math.max(20, Math.round(rect.width + pad * 2))
  const h = Math.max(16, Math.round(rect.height + pad * 2))
  const r = Math.min(9, h / 3)
  const perimeter = 2 * (w + h) - 8 * r + 2 * Math.PI * r
  const n = Math.max(12, Math.min(70, Math.round(perimeter / 30)))
  lightBox.value = { w, h, iw: Math.max(0, w - 2), ih: Math.max(0, h - 2), r }
  lightBulbs.value = Array.from({ length: n }, (_, i) => {
    const p = pointOnRoundRect(((i + 0.5) / n) * perimeter, w, h, r)
    const color = BULB_COLORS[i % BULB_COLORS.length]
    return { x: p.x, y: p.y, color, delay: `${(i % 7) * 0.15}s` }
  })
  lightsReady.value = true
  nextTick(() => {
    if (!lightsRef.value) return
    lightsRef.value.style.left = `${rect.left - pad}px`
    lightsRef.value.style.top = `${rect.top - pad}px`
    lightsRef.value.style.width = `${w}px`
    lightsRef.value.style.height = `${h}px`
  })
}

/** 创建 size×size 的离屏 canvas（贴图预渲染通用助手） */
function mk(size) {
  const c = document.createElement('canvas')
  c.width = c.height = size
  return c
}

/** 预渲染雪花贴图：离屏 canvas 只画一次，之后每帧 drawImage，既细腻又省性能 */
function buildSprites() {
  if (spritesReady) return
  // 柔光圆点（远景 / 中景）：径向渐变让边缘自然虚化，按色板染成高饱和彩色光点
  const makeGlow = (core, mid) => {
    const c = mk(64)
    const g = c.getContext('2d')
    const grd = g.createRadialGradient(32, 32, 0, 32, 32, 32)
    grd.addColorStop(0, `rgba(${core},1)`)
    grd.addColorStop(0.28, `rgba(${mid},0.95)`)
    grd.addColorStop(0.62, `rgba(${mid},0.42)`)
    grd.addColorStop(1, `rgba(${mid},0)`)
    g.fillStyle = grd
    g.fillRect(0, 0, 64, 64)
    return c
  }
  // 六角冰晶（近景）：枝干带色 + 该色柔光晕，彩色冰晶更炫
  const makeCrystal = (core, mid) => {
    const c = mk(96)
    const g = c.getContext('2d')
    g.translate(48, 48)
    g.strokeStyle = `rgba(${core},0.96)`
    g.lineCap = 'round'
    g.lineJoin = 'round'
    g.shadowColor = `rgba(${mid},0.98)`
    g.shadowBlur = 9
    for (let i = 0; i < 6; i++) {
      g.save()
      g.rotate((i * Math.PI) / 3)
      g.lineWidth = 2.6
      g.beginPath(); g.moveTo(0, 0); g.lineTo(0, -32); g.stroke()
      g.lineWidth = 1.8
      for (const [y, len] of [[-12, 8], [-22, 6]]) {
        g.beginPath(); g.moveTo(0, y); g.lineTo(-len, y - len * 0.75); g.stroke()
        g.beginPath(); g.moveTo(0, y); g.lineTo(len, y - len * 0.75); g.stroke()
      }
      g.restore()
    }
    g.shadowBlur = 0
    g.beginPath(); g.arc(0, 0, 3.4, 0, Math.PI * 2)
    g.fillStyle = `rgba(${mid},1)`; g.fill()
    return c
  }
  glowSprites = SNOW_PALETTE.map((p) => makeGlow(p.core, p.mid))
  crystalSprites = SNOW_PALETTE.map((p) => makeCrystal(p.core, p.mid))
  specialSprites = [makeCandy(), makeGift(), makeBell()]
  spritesReady = true
}

// ===== 彩蛋贴图：糖果棒 / 礼物盒 / 金铃铛 =====
const makeCandy = () => {
  const c = mk(64)
  const g = c.getContext('2d')
  g.translate(32, 30)
  g.lineCap = 'round'
  const cane = () => {
    g.beginPath()
    g.moveTo(0, 24)
    g.lineTo(0, -6)
    g.arc(-6, -6, 6, 0, Math.PI, true)
  }
  g.strokeStyle = '#fff'
  g.lineWidth = 9
  cane(); g.stroke()
  // 红色斜纹沿同一糖体路径虚线绘制
  g.strokeStyle = '#e63946'
  g.lineWidth = 9
  g.setLineDash([5, 9])
  cane(); g.stroke()
  g.setLineDash([])
  return c
}
const makeGift = () => {
  const c = mk(64)
  const g = c.getContext('2d')
  g.translate(32, 34)
  g.fillStyle = '#2e8b57'
  g.fillRect(-18, -12, 36, 26)
  // 金色十字丝带
  g.fillStyle = '#ffd666'
  g.fillRect(-4, -12, 8, 26)
  g.fillRect(-18, -2, 36, 7)
  // 深绿盒盖
  g.fillStyle = '#256d47'
  g.fillRect(-21, -18, 42, 7)
  // 蝴蝶结
  g.fillStyle = '#ffd666'
  g.beginPath(); g.arc(-7, -21, 5, 0, Math.PI * 2); g.fill()
  g.beginPath(); g.arc(7, -21, 5, 0, Math.PI * 2); g.fill()
  return c
}
const makeBell = () => {
  const c = mk(64)
  const g = c.getContext('2d')
  g.translate(32, 30)
  // 钟身
  g.fillStyle = '#ffc53d'
  g.beginPath()
  g.moveTo(-15, 12)
  g.quadraticCurveTo(-13, -16, 0, -16)
  g.quadraticCurveTo(13, -16, 15, 12)
  g.closePath()
  g.fill()
  // 底沿与钟锤
  g.fillStyle = '#d48806'
  g.fillRect(-17, 12, 34, 4)
  g.beginPath(); g.arc(0, 20, 3.6, 0, Math.PI * 2); g.fill()
  // 顶部红丝带
  g.fillStyle = '#e63946'
  g.fillRect(-9, -24, 18, 6)
  return c
}

function makeFlake(initial = false) {
  const depth = Math.random()             // 0 远 → 1 近（景深）
  const crystal = depth > 0.82            // 只有近景才画成六角冰晶
  return {
    depth,
    crystal,
    // 冰白少量点缀，其余八色随机，保证炫彩但不刺眼
    tone: Math.random() < 0.12 ? 0 : 1 + Math.floor(Math.random() * (SNOW_PALETTE.length - 1)),
    x: Math.random() * width,
    y: initial ? Math.random() * height : -(6 + depth * 10),
    r: crystal ? 2.6 + depth * 2.2 : 0.8 + depth * 2.2,
    vy: 10 + depth * 46,                  // 近的落得快（视差）
    sway: 4 + depth * 20,                 // 近的摆幅大
    phase: Math.random() * Math.PI * 2,
    phaseSpeed: 0.5 + Math.random() * 1.0,
    alpha: 0.28 + depth * 0.66,           // 近的更亮，远的朦胧
    angle: Math.random() * Math.PI * 2,
    spin: (Math.random() - 0.5) * 1.2,    // 冰晶缓慢自转
    twinkle: 0.7 + Math.random() * 0.3,   // 闪烁下限（越接近 1 越不闪）
    twinkleSpeed: 1 + Math.random() * 2,
    twinklePhase: Math.random() * Math.PI * 2,
  }
}

function resizeCanvas() {
  const canvas = canvasRef.value
  if (!canvas) return
  const rect = canvas.getBoundingClientRect()
  width = Math.max(1, rect.width)
  height = Math.max(1, rect.height)
  const dpr = Math.min(window.devicePixelRatio || 1, 2)
  canvas.width = Math.round(width * dpr)
  canvas.height = Math.round(height * dpr)
  ctx = canvas.getContext('2d')
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0)
  buildSprites()
  const count = Math.min(45, Math.max(14, Math.round((width * height) / 40000)))
  flakes = Array.from({ length: count }, () => makeFlake(true))
}

/** 生成星尘粒子：x,y 处若干个四散的小光点 */
function spawnSparks(x, y, count, spread = 1) {
  for (let i = 0; i < count; i++) {
    const a = Math.random() * Math.PI * 2
    const sp = (20 + Math.random() * 90) * spread
    sparks.push({
      x, y,
      vx: Math.cos(a) * sp,
      vy: Math.sin(a) * sp - 22,
      life: 0.6 + Math.random() * 0.5,
      ttl: 1.1,
      size: 6 + Math.random() * 9,
      tone: Math.floor(Math.random() * SNOW_PALETTE.length),
    })
  }
  if (sparks.length > 160) sparks.splice(0, sparks.length - 160)
}

/** 生成节日彩蛋（糖果棒/礼物/铃铛），缓慢旋转下落 */
function spawnSpecial() {
  specials.push({
    kind: Math.floor(Math.random() * specialSprites.length),
    x: 40 + Math.random() * Math.max(40, width - 80),
    y: -46,
    vy: 20 + Math.random() * 16,
    sway: 6 + Math.random() * 10,
    phase: Math.random() * Math.PI * 2,
    phaseSpeed: 0.6 + Math.random() * 0.7,
    angle: Math.random() * Math.PI * 2,
    spin: (Math.random() - 0.5) * 0.9,
    size: 24 + Math.random() * 10,
  })
}

function tick(now) {
  if (!ctx) return
  const dt = lastFrame ? Math.min((now - lastFrame) / 1000, 0.05) : 0.016
  lastFrame = now
  ctx.clearRect(0, 0, width, height)
  const wind = 7 * Math.sin(now * 0.00018)  // 缓慢变化的风，让整片雪斜着飘
  for (const f of flakes) {
    f.phase += f.phaseSpeed * dt
    f.angle += f.spin * dt
    f.twinklePhase += f.twinkleSpeed * dt
    f.y += f.vy * dt
    f.x += (Math.sin(f.phase) * f.sway + wind) * dt
    const pad = f.r * 4
    if (f.y - pad > height) Object.assign(f, makeFlake(false))
    if (f.x < -pad) f.x = width + pad
    else if (f.x > width + pad) f.x = -pad

    // 呼吸式闪烁：在 twinkle~1 之间起伏，而不是生硬闪动
    const tw = f.twinkle + (1 - f.twinkle) * (0.5 + 0.5 * Math.sin(f.twinklePhase))
    ctx.globalAlpha = Math.min(1, f.alpha * tw)
    if (f.crystal) {
      const s = f.r * 3.6
      ctx.save()
      ctx.translate(f.x, f.y)
      ctx.rotate(f.angle)
      ctx.drawImage(crystalSprites[f.tone], -s, -s, s * 2, s * 2)
      ctx.restore()
    } else {
      const s = f.r * 3.4
      ctx.drawImage(glowSprites[f.tone], f.x - s, f.y - s, s * 2, s * 2)
    }
  }

  // 偶尔飘落的节日彩蛋：糖果棒 / 礼物盒 / 金铃铛（同屏至多 3 个）
  if (now > nextSpecialAt && specials.length < 3) {
    spawnSpecial()
    nextSpecialAt = now + 9000 + Math.random() * 7000
  }
  for (let i = specials.length - 1; i >= 0; i--) {
    const s = specials[i]
    s.phase += s.phaseSpeed * dt
    s.angle += s.spin * dt
    s.y += s.vy * dt
    s.x += Math.sin(s.phase) * s.sway * dt
    if (s.y > height + 60) {
      specials.splice(i, 1)
      continue
    }
    ctx.globalAlpha = 0.95
    ctx.save()
    ctx.translate(s.x, s.y)
    ctx.rotate(s.angle)
    const half = s.size / 2
    ctx.drawImage(specialSprites[s.kind], -half, -half, s.size, s.size)
    ctx.restore()
  }

  // 鼠标星尘尾迹 / 点击迸溅粒子
  for (let i = sparks.length - 1; i >= 0; i--) {
    const p = sparks[i]
    p.life -= dt
    if (p.life <= 0) {
      sparks.splice(i, 1)
      continue
    }
    p.vy += 70 * dt
    p.x += p.vx * dt
    p.y += p.vy * dt
    const k = p.life / p.ttl
    const s = p.size * (0.5 + k * 0.5)
    ctx.globalAlpha = Math.min(1, k * 1.2)
    ctx.drawImage(glowSprites[p.tone], p.x - s, p.y - s, s * 2, s * 2)
  }

  ctx.globalAlpha = 1
  rafId = requestAnimationFrame(tick)
}

function stopSnow() {
  if (rafId) cancelAnimationFrame(rafId)
  rafId = 0
  lastFrame = 0
}

/** 鼠标移动：按移动距离节流，沿途撒星尘 */
function onMouseMove(e) {
  if (!visible.value) return
  const x = e.clientX
  const y = e.clientY
  if (lastMouse) {
    const dx = x - lastMouse.x
    const dy = y - lastMouse.y
    if (dx * dx + dy * dy < 120) return
    spawnSparks(x, y, 2, 0.6)
  } else {
    spawnSparks(x, y, 3, 0.6)
  }
  lastMouse = { x, y }
}

/** 点击：一圈彩色星尘迸溅 */
function onMouseClick(e) {
  if (!visible.value) return
  spawnSparks(e.clientX, e.clientY, 14)
}

async function show() {
  const firstShow = !visible.value
  visible.value = true
  document.body.classList.add(BODY_CLASS)
  await nextTick()
  resizeCanvas()
  layoutLights()
  window.addEventListener('resize', resizeCanvas)
  window.addEventListener('resize', layoutLights)
  window.addEventListener('mousemove', onMouseMove)
  window.addEventListener('click', onMouseClick)
  // 菜单区响应式变化（折叠/宽度调整）后灯带自动跟随
  if (lightsTimer) clearInterval(lightsTimer)
  lightsTimer = setInterval(layoutLights, 1000)
  if (!rafId) rafId = requestAnimationFrame(tick)
  // 首次开启时播放一次圣诞老人马车开场动画（每年一次）
  if (firstShow && shouldPlayChristmasIntro()) {
    introMode.value = 'intro'
    introVisible.value = true
    markChristmasIntroPlayed()
  }
  // 圣诞老人定期从屏幕上方飞过（首次约 35 秒、之后每 75 秒，页面可见时），持续保持节日气氛
  if (!flybyTimer) {
    const flyby = () => {
      if (!visible.value || document.hidden || introVisible.value) return
      introMode.value = 'flyby'
      introVisible.value = true
    }
    const t = setTimeout(flyby, 35000)
    flybyTimer = setInterval(flyby, 75000)
    // 首个 timeout 与 interval 并行跑，清理时一起释放（挂在 timer 句柄上）
    flybyFirstTimer = t
  }
}

function onIntroEnd() {
  // 动画走完即卸载，避免残留 DOM
  introVisible.value = false
}

function hide() {
  stopSnow()
  introVisible.value = false
  if (lightsTimer) clearInterval(lightsTimer)
  lightsTimer = null
  if (flybyTimer) clearInterval(flybyTimer)
  flybyTimer = null
  if (flybyFirstTimer) clearTimeout(flybyFirstTimer)
  flybyFirstTimer = null
  lightsReady.value = false
  sparks = []
  specials = []
  lastMouse = null
  window.removeEventListener('resize', resizeCanvas)
  window.removeEventListener('resize', layoutLights)
  window.removeEventListener('mousemove', onMouseMove)
  window.removeEventListener('click', onMouseClick)
  document.body.classList.remove(BODY_CLASS)
  visible.value = false
}

function sync() {
  const want = isChristmasActive() && !dismissed.value
  if (want && !visible.value) show()
  else if (!want && visible.value) hide()
}

function close() {
  dismissed.value = true
  dismissChristmasForYear()
  hide()
}

onMounted(() => {
  // 节日期间每次启动重置「已关闭」记录：关闭只在本次运行内生效，重启后特效恢复
  resetChristmasDismiss()
  dismissed.value = isChristmasDismissed()
  sync()
  // 每分钟复查一次：应用连续运行跨过 12/26 24:00 时也无需重启即可自动消失
  checkTimer = setInterval(sync, 60 * 1000)
})

onBeforeUnmount(() => {
  if (checkTimer) clearInterval(checkTimer)
  if (lightsTimer) clearInterval(lightsTimer)
  if (flybyTimer) clearInterval(flybyTimer)
  if (flybyFirstTimer) clearTimeout(flybyFirstTimer)
  stopSnow()
  window.removeEventListener('resize', resizeCanvas)
  window.removeEventListener('resize', layoutLights)
  window.removeEventListener('mousemove', onMouseMove)
  window.removeEventListener('click', onMouseClick)
  document.body.classList.remove(BODY_CLASS)
})
</script>

<template>
  <div v-if="visible" class="xmas-root">
    <canvas ref="canvasRef" class="xmas-snow"></canvas>
    <div class="xmas-glow"></div>
    <!-- 彩灯带：动态贴合菜单卡片边缘绕一圈 -->
    <div v-if="lightsReady" ref="lightsRef" class="xmas-lights" aria-hidden="true">
      <svg :viewBox="`0 0 ${lightBox.w} ${lightBox.h}`" preserveAspectRatio="none">
        <rect
          :x="1" :y="1" :width="lightBox.iw" :height="lightBox.ih" :rx="lightBox.r"
          fill="none" stroke="#2f6b3f" stroke-width="2" opacity="0.9"
        />
        <circle
          v-for="(b, i) in lightBulbs"
          :key="i"
          :cx="b.x"
          :cy="b.y"
          r="3.4"
          :fill="b.color"
          class="xmas-bulb"
          :style="{ animationDelay: b.delay, filter: `drop-shadow(0 0 4px ${b.color})` }"
        />
      </svg>
    </div>
    <div class="xmas-badge">
      <span class="xmas-badge-emoji">🎄</span>
      <span class="xmas-badge-text">圣诞快乐</span>
      <button
        class="xmas-badge-close"
        type="button"
        title="关闭圣诞特效（下次启动恢复）"
        @click="close"
      >×</button>
    </div>

    <!-- 开场/定期飞过：圣诞老人骑驯鹿雪橇横穿屏幕 -->
    <div v-if="introVisible" class="xmas-intro-scene" aria-hidden="true">
      <!-- 移动的车队：圣诞老人骑驯鹿雪橇在空中飞行 -->
      <div class="xmas-intro" :class="{ 'xmas-intro--flyby': introMode === 'flyby' }" @animationend="onIntroEnd">
      <svg class="xmas-sleigh" viewBox="0 0 320 120" xmlns="http://www.w3.org/2000/svg">
        <!-- 缰绳（从圣诞老人手中延伸到驯鹿） -->
        <path d="M122 72 L190 70" stroke="#8b5a2b" stroke-width="1.6" fill="none" />
        <!-- 驯鹿（鲁道夫）在右前方拉车 -->
        <g class="deer-body">
          <!-- 身体 -->
          <path d="M180 74 Q178 54 200 52 L244 52 Q262 52 258 72 L254 86 Q218 92 190 86 Z" fill="#7a4a24" />
          <path d="M180 66 Q170 62 174 76 Z" fill="#a06a3c" />
          <!-- 脖子与头 -->
          <path d="M248 60 Q262 40 276 44 L284 52 Q272 62 266 70 Z" fill="#8b5629" />
          <path d="M272 42 Q290 36 296 48 Q298 58 286 60 L274 56 Z" fill="#7a4a24" />
          <!-- 鹿角 -->
          <path d="M282 42 L280 26 M280 26 L272 20 M280 26 L286 18 M290 44 L294 28 M294 28 L302 22 M294 28 L292 18"
                stroke="#6b4423" stroke-width="2.4" fill="none" stroke-linecap="round" />
          <!-- 耳朵、眼睛、红鼻子 -->
          <path d="M274 40 L268 34 L276 36 Z" fill="#5c3619" />
          <circle cx="285" cy="46" r="1.3" fill="#1c1208" />
          <circle cx="297" cy="50" r="4.2" fill="#e63946" />
          <!-- 项圈铃铛 -->
          <path d="M256 58 Q264 68 270 64" stroke="#b81d29" stroke-width="2.4" fill="none" />
          <circle cx="264" cy="68" r="3" fill="#ffd666" />
          <!-- 奔跑的腿：前后腿分组，交替摆动 -->
          <g class="deer-legs-back">
            <path d="M195 86 L188 106 M212 88 L216 108"
                  stroke="#7a4a24" stroke-width="3.4" stroke-linecap="round" />
          </g>
          <g class="deer-legs-front">
            <path d="M232 88 L228 106 M250 86 L258 104"
                  stroke="#7a4a24" stroke-width="3.4" stroke-linecap="round" />
          </g>
        </g>
        <!-- 雪橇：卷曲翘头滑板 + 古典高靠背 + 金饰铃铛 -->
        <!-- 滑板（前端向右卷曲翘起） -->
        <path d="M14 108 L130 108 C146 108 153 99 147 88 C142 79 132 83 136 92 C138 97 144 95 143 90"
              fill="none" stroke="#5c0f18" stroke-width="5" stroke-linecap="round" />
        <path d="M16 105 L126 105 C140 105 146 97 141 89"
              fill="none" stroke="#a01824" stroke-width="2.4" stroke-linecap="round" />
        <!-- 支撑立柱 -->
        <path d="M40 103 L47 80 M116 103 L118 80" stroke="#7a1520" stroke-width="5" stroke-linecap="round" />
        <path d="M40 103 L47 80 M116 103 L118 80" stroke="#ffd666" stroke-width="1.2" stroke-linecap="round" opacity=".7" />
        <!-- 车厢主体 -->
        <path d="M34 82 Q34 70 46 70 L118 70 Q130 70 126 84 L120 98 L40 98 Z" fill="#b81d29" />
        <!-- 车厢金边 + 侧条纹 -->
        <path d="M34 82 Q34 70 46 70 L118 70 Q130 70 126 84" fill="none" stroke="#ffd666" stroke-width="2" />
        <path d="M42 96 L118 96" stroke="#ffd666" stroke-width="1.6" />
        <path d="M48 80 Q80 84 118 80" fill="none" stroke="#f0a8a8" stroke-width="1.6" opacity=".65" />
        <!-- 古典高靠背（卷曲顶） -->
        <path d="M34 82 Q29 52 42 46 Q54 42 56 52 L50 58 Q46 52 42 60 L42 82 Z" fill="#9e1824" />
        <path d="M42 46 Q54 42 56 52 Q58 58 52 58" fill="none" stroke="#ffd666" stroke-width="2" stroke-linecap="round" />
        <!-- 铃铛 -->
        <path d="M40 52 Q42 58 40 60" stroke="#ffd666" stroke-width="1" fill="none" />
        <circle cx="40" cy="62" r="2.6" fill="#ffd666" />
        <!-- 圣诞老人侧视：面朝右（行进方向），侧脸/侧胡/侧帽，一手握缰绳 -->
        <g class="santa-body">
          <!-- 红衣身体（侧身坐姿） -->
          <path d="M48 72 Q46 52 60 50 L86 50 Q100 52 98 72 Z" fill="#c62832" />
          <!-- 白色毛领 -->
          <path d="M56 52 Q72 60 92 52 L90 47 Q72 54 58 47 Z" fill="#f7f7f7" />
          <!-- 黑腰带 + 金扣 -->
          <path d="M50 68 Q74 74 98 68 L98 74 Q74 80 50 74 Z" fill="#2b2b2b" />
          <rect x="70" y="68" width="8" height="8" rx="1" fill="#ffd666" />
          <rect x="72" y="70" width="4" height="4" rx="0.5" fill="#2b2b2b" />
          <!-- 手臂前伸握缰绳 -->
          <path d="M88 58 Q104 62 120 71" stroke="#c62832" stroke-width="7" fill="none" stroke-linecap="round" />
          <circle cx="122" cy="72" r="3.6" fill="#f6d6b6" />
          <!-- 侧脸：脸朝右，只露一只眼 -->
          <circle cx="74" cy="34" r="11" fill="#f6d6b6" />
          <!-- 侧视白胡子（沿脸右下垂到下巴） -->
          <path d="M82 38 Q93 40 91 50 Q88 58 76 55 Q68 52 70 43 Q73 48 82 46 Z" fill="#f7f7f7" />
          <!-- 鼻子（朝右突出）+ 八字胡 -->
          <circle cx="84" cy="36" r="3.2" fill="#e8977a" />
          <path d="M84 41 Q90 39 92 43 Q88 46 83 44 Z" fill="#fff" />
          <!-- 一只眼睛 + 白眉 + 红脸颊 -->
          <circle cx="79" cy="31" r="1.4" fill="#1c1208" />
          <path d="M75 27 Q79 25 83 27" stroke="#f7f7f7" stroke-width="1.6" fill="none" stroke-linecap="round" />
          <circle cx="80" cy="39" r="2.4" fill="#e0706a" opacity=".5" />
          <!-- 侧戴红帽：帽尖向后（左）垂 + 白绒球 + 白帽边 -->
          <path d="M64 26 Q64 8 78 9 Q90 10 90 26 Z" fill="#c62832" />
          <path d="M70 12 Q52 8 50 20 Q60 24 70 20 Z" fill="#c62832" />
          <circle cx="50" cy="20" r="4" fill="#fff" />
          <path d="M62 26 Q78 32 92 26 L92 21 Q78 27 62 21 Z" fill="#fff" />
        </g>
        <!-- 礼物 -->
        <rect x="106" y="62" width="14" height="13" rx="1.5" fill="#2e8b57" />
        <path d="M113 62 L113 75 M106 68 L120 68" stroke="#ffd666" stroke-width="2" />
        <!-- 雪花点缀 -->
        <circle cx="250" cy="22" r="2.2" fill="#fff" opacity=".85" />
        <circle cx="290" cy="30" r="1.8" fill="#fff" opacity=".7" />
        <circle cx="160" cy="38" r="2.4" fill="#fff" opacity=".8" />
      </svg>
      </div>
    </div>
  </div>
</template>

<style scoped>
.xmas-root {
  position: fixed;
  inset: 0;
  z-index: 100;
  pointer-events: none;
  overflow: hidden;
}
.xmas-snow {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  pointer-events: none;
}
.xmas-glow {
  position: absolute;
  inset: 0 0 auto 0;
  height: 140px;
  background: radial-gradient(ellipse at 50% 0%, rgba(200, 35, 45, 0.18), rgba(35, 120, 70, 0.10) 45%, transparent 72%);
  pointer-events: none;
}
/* 彩灯带：由 JS 动态定位到菜单卡片四周（fixed，跟随窗口与响应式布局） */
.xmas-lights {
  position: fixed;
  pointer-events: none;
  z-index: 1;
}
.xmas-lights svg {
  width: 100%;
  height: 100%;
  display: block;
  overflow: visible;
}
.xmas-bulb {
  animation: xmas-blink 1.1s ease-in-out infinite;
}
@keyframes xmas-blink {
  0%, 100% { opacity: 0.2; }
  50%      { opacity: 1; }
}
.xmas-badge {
  position: absolute;
  top: 12px;
  left: 0;
  right: 0;
  margin: 0 auto;
  width: fit-content;
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 4px 8px 4px 10px;
  border-radius: 999px;
  background: rgba(196, 38, 48, 0.86);
  color: #fff;
  font-size: 12px;
  line-height: 1;
  box-shadow: 0 2px 10px rgba(0, 0, 0, 0.25);
  pointer-events: auto;
  user-select: none;
}
.xmas-badge-emoji {
  font-size: 14px;
  display: inline-block;
  transform-origin: bottom center;
  animation: xmas-tree-sway 2.4s ease-in-out infinite;
}
@keyframes xmas-tree-sway {
  0%, 100% { transform: rotate(-7deg); }
  50%      { transform: rotate(7deg); }
}
.xmas-badge:hover {
  animation: xmas-badge-swing 0.6s ease-in-out;
}
@keyframes xmas-badge-swing {
  0%, 100% { transform: rotate(0); }
  25%      { transform: rotate(-3deg) scale(1.03); }
  75%      { transform: rotate(3deg) scale(1.03); }
}
.xmas-badge-close {
  border: none;
  background: transparent;
  color: #fff;
  font-size: 16px;
  line-height: 1;
  cursor: pointer;
  padding: 0 2px;
  opacity: 0.85;
}
.xmas-badge-close:hover {
  opacity: 1;
}

/* 首次打开：圣诞老人骑驯鹿雪橇，雪地上从左驶入、横穿屏幕、从右驶出 */
.xmas-intro-scene {
  position: absolute;
  inset: 0;
  pointer-events: none;
}
.xmas-intro {
  position: absolute;
  bottom: 32%;
  left: 0;
  width: 300px;
  pointer-events: none;
  animation: xmas-drive 9s ease-in-out forwards;
}
.xmas-sleigh {
  width: 100%;
  height: auto;
  overflow: visible;
  animation: xmas-bob 0.5s ease-in-out infinite alternate;
}
.deer-body {
  transform-origin: 220px 78px;
  animation: xmas-gallop 0.36s ease-in-out infinite alternate;
}
/* 驯鹿前后腿交替摆动，模拟奔跑 */
.deer-legs-back {
  transform-origin: 204px 87px;
  animation: xmas-leg-back 0.36s ease-in-out infinite alternate;
}
.deer-legs-front {
  transform-origin: 241px 87px;
  animation: xmas-leg-front 0.36s ease-in-out infinite alternate;
}
.santa-body {
  transform-origin: 106px 34px;
  animation: xmas-bob 0.5s ease-in-out infinite alternate-reverse;
}
/* 空中飞行：左右推进 + 上下起伏 + 机身随坡度俯仰，路径不固定 */
@keyframes xmas-drive {
  0%   { left: -320px; transform: translateY(10px)  rotate(4deg); }
  15%  {                 transform: translateY(-34px) rotate(-6deg); }
  32%  {                 transform: translateY(26px)  rotate(7deg); }
  50%  {                 transform: translateY(-46px) rotate(-8deg); }
  68%  {                 transform: translateY(18px)  rotate(6deg); }
  84%  {                 transform: translateY(-30px) rotate(-5deg); }
  100% { left: 100%;     transform: translateY(-12px) rotate(2deg); }
}
@keyframes xmas-bob {
  from { transform: translateY(0); }
  to   { transform: translateY(-3px); }
}
/* 定期飞过：贴着屏幕上方、体型更小，轻快掠过不抢焦点 */
.xmas-intro--flyby {
  bottom: auto;
  top: 9%;
  width: 200px;
  animation: xmas-flyby 7.5s linear forwards;
}
@keyframes xmas-flyby {
  0%   { left: -220px; transform: translateY(6px)  rotate(3deg); opacity: 0; }
  8%   { opacity: 0.95; }
  30%  { transform: translateY(-22px) rotate(-4deg); }
  60%  { transform: translateY(14px)  rotate(4deg); }
  92%  { opacity: 0.95; }
  100% { left: 100%; transform: translateY(-8px) rotate(2deg); opacity: 0; }
}
@keyframes xmas-gallop {
  from { transform: rotate(-1.5deg); }
  to   { transform: rotate(1.5deg); }
}
@keyframes xmas-leg-back {
  from { transform: rotate(-16deg); }
  to   { transform: rotate(14deg); }
}
@keyframes xmas-leg-front {
  from { transform: rotate(14deg); }
  to   { transform: rotate(-16deg); }
}
</style>
