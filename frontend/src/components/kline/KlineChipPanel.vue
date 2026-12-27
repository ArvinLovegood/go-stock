<script setup>
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { priceDecimalsFor } from './format'

const props = defineProps({
  darkTheme: { type: Boolean, default: false },
  items: { type: Array, default: () => [] },
  meta: { type: Object, required: true },
  hasRows: { type: Boolean, default: false },
})

const canvasRef = ref(null)
let resizeObserver = null

function drawChipCanvas() {
  const canvas = canvasRef.value
  if (!canvas) return
  const ctx = canvas.getContext('2d')
  const dpr = window.devicePixelRatio || 1
  const rect = canvas.getBoundingClientRect()
  const w = rect.width
  const h = rect.height
  canvas.width = w * dpr
  canvas.height = h * dpr
  ctx.scale(dpr, dpr)
  ctx.clearRect(0, 0, w, h)
  const isDark = props.darkTheme
  ctx.fillStyle = isDark ? '#141414' : '#ffffff'
  ctx.fillRect(0, 0, w, h)
  const items = props.items
  if (!items.length) return
  const maxRatio = Math.max(...items.map((it) => it.ratio || 0), 1e-9)
  const barMaxW = w - 4
  const barH = Math.max(1, h / items.length)
  const cur = props.meta.current || 0
  for (let i = 0; i < items.length; i++) {
    const it = items[i]
    const y = i * barH
    const bw = Math.max(0, (it.ratio / maxRatio) * barMaxW)
    const isProfit = it.price <= cur
    if (isProfit) {
      ctx.fillStyle = isDark ? 'rgba(239, 83, 80, 0.7)' : 'rgba(239, 83, 80, 0.6)'
    } else {
      ctx.fillStyle = isDark ? 'rgba(38, 166, 154, 0.7)' : 'rgba(38, 166, 154, 0.6)'
    }
    ctx.fillRect(w - bw, y, bw, barH - 0.5)
  }
  if (cur > 0) {
    const minP = props.meta.minPrice || 0
    const maxP = props.meta.maxPrice || 0
    if (maxP > minP && cur >= minP && cur <= maxP) {
      const curY = ((cur - minP) / (maxP - minP)) * h
      ctx.strokeStyle = isDark ? '#fbbf24' : '#d97706'
      ctx.lineWidth = 1
      ctx.setLineDash([4, 3])
      ctx.beginPath()
      ctx.moveTo(0, curY)
      ctx.lineTo(w, curY)
      ctx.stroke()
      ctx.setLineDash([])
    }
  }
}

function scheduleDraw() {
  nextTick(() => drawChipCanvas())
}

watch(
  () => [props.items, props.meta, props.darkTheme],
  () => scheduleDraw(),
  { deep: true },
)

onMounted(() => {
  scheduleDraw()
  if (typeof ResizeObserver !== 'undefined' && canvasRef.value) {
    resizeObserver = new ResizeObserver(() => drawChipCanvas())
    resizeObserver.observe(canvasRef.value)
  }
})

onBeforeUnmount(() => {
  resizeObserver?.disconnect()
  resizeObserver = null
})

defineExpose({ canvasRef, drawChipCanvas })
</script>

<template>
  <div
    class="lw-chip"
    :class="{ 'lw-chip--dark': darkTheme }"
  >
    <div class="lw-chip__head">
      <span class="lw-chip__title">筹码分布</span>
      <span v-if="meta.hoverDate" class="lw-chip__meta">
        {{ meta.hoverDate }}
      </span>
      <span v-if="items.length" class="lw-chip__meta">
        均成本 {{ meta.avgCost.toFixed(priceDecimalsFor(meta.avgCost)) }} · 获利
        {{ (meta.profitRatio * 100).toFixed(1) }}%
      </span>
    </div>
    <div v-if="!items.length" class="lw-chip__empty">
      {{ hasRows ? '移动鼠标到K线查看' : '暂无K线数据' }}
    </div>
    <canvas
      v-show="items.length"
      ref="canvasRef"
      class="lw-chip__canvas"
    />
  </div>
</template>

<style scoped>
.lw-chip {
  width: 160px;
  flex: 0 0 160px;
  min-height: 0;
  height: 100%;
  border-radius: 4px;
  border: 1px solid #e2e8f0;
  background: #ffffff;
  box-sizing: border-box;
  padding: 8px;
  overflow: hidden;
  display: flex;
  flex-direction: column;
}
.lw-chip--dark {
  border-color: #27272a;
  background: #141414;
}
.lw-chip__head {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  margin-bottom: 6px;
  flex-wrap: wrap;
}
.lw-chip__title {
  font-weight: 700;
  font-size: 12px;
  color: #0f172a;
  white-space: nowrap;
}
.lw-chip--dark .lw-chip__title {
  color: #f1f5f9;
}
.lw-chip__meta {
  font-size: 11px;
  color: #64748b;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.lw-chip--dark .lw-chip__meta {
  color: #94a3b8;
}
.lw-chip__empty {
  font-size: 11px;
  color: #64748b;
}
.lw-chip--dark .lw-chip__empty {
  color: #94a3b8;
}
.lw-chip__canvas {
  flex: 1 1 auto;
  width: 100%;
  min-height: 0;
  display: block;
}
</style>
