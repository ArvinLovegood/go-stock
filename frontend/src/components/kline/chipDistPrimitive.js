/**
 * K 线图「筹码分布（分笔口径）」Primitive —— lightweight-charts v5 自定义叠加层
 *
 * 与 VPVR（volumeProfilePrimitive）同视觉骨架，但数据源不同：
 * - VPVR：从 K 线 OHLCV 按价格区间均匀摊入档位（近似）
 * - 筹码：消费 Vue 侧聚合的「逐笔价位档」精确数据（GetStockOrderFlowPriceDist），
 *   无分笔数据的日期自动用 K 线 OHLC 近似补齐（混合精度）
 * - 直方图从主图右侧向左展开；红=主动买、绿=主动卖（A股红涨绿跌）
 * - POC（筹码最密集价位）整幅橙色虚线 + 价格标签；Value Area 70% 上下沿虚线
 * - 随主图可见时间范围自动重算（拖动/缩放/加载更早K线）
 */
import { CLR_RISE, CLR_FALL } from './constants'
import { formatVolumeCn, formatPrice2 } from './format'

// ===== 可调参数 =====
const CHIP_WIDTH_RATIO = 0.18  // 直方图最大宽度占绘图区宽度比例
const CHIP_ROW_HEIGHT_PX = 12  // 每个价格档的目标像素高度
const CHIP_ROWS_MIN = 14       // 档数下限
const CHIP_ROWS_MAX = 56       // 档数上限
const CHIP_VALUE_AREA_RATIO = 0.70
const CHIP_POC_COLOR = '#f59e0b'
const CHIP_OUTSIDE_VA_ALPHA = 0.42
const CHIP_FONT_FAMILY = '-apple-system, "Segoe UI", "Microsoft YaHei", sans-serif'

function chipHexToRgba(hex, alpha) {
  let h = String(hex || '').replace('#', '')
  if (h.length === 3) h = h.split('').map(c => c + c).join('')
  const r = parseInt(h.slice(0, 2), 16) || 0
  const g = parseInt(h.slice(2, 4), 16) || 0
  const b = parseInt(h.slice(4, 6), 16) || 0
  return `rgba(${r},${g},${b},${alpha})`
}

/**
 * 把价位档数据分桶到 rowCount 个价格档并计算 POC / Value Area
 * @param {{levels:Map<number,{buy:number,sell:number}>|Array<{price:number,buy:number,sell:number}>, exactDays:number, approxDays:number}} data
 * @param {number} minLow 可见bar最低价（含边界外扩）
 * @param {number} maxHigh 可见bar最高价
 * @param {number} rowCount 档数
 */
function computeChipProfile(data, minLow, maxHigh, rowCount) {
  if (!data || !data.levels || !Number.isFinite(minLow) || !Number.isFinite(maxHigh)) return null
  let maxHighAdj = maxHigh
  if (maxHighAdj <= minLow) {
    maxHighAdj = minLow + Math.max(minLow * 1e-4, 1e-6)
  }
  const bucketH = (maxHighAdj - minLow) / rowCount
  const buy = new Float64Array(rowCount)
  const sell = new Float64Array(rowCount)
  let totalVol = 0
  const addLevel = (price, b, s) => {
    if (!Number.isFinite(price)) return
    let idx = Math.floor((price - minLow) / bucketH)
    if (idx < 0 || idx > rowCount - 1) return
    buy[idx] += b
    sell[idx] += s
    totalVol += b + s
  }
  if (Array.isArray(data.levels)) {
    for (const lv of data.levels) addLevel(lv.price, lv.buy, lv.sell)
  } else {
    for (const [price, v] of data.levels) addLevel(price, v.buy, v.sell)
  }
  if (totalVol <= 0) return null
  let maxVol = 0
  let pocIdx = -1
  for (let b = 0; b < rowCount; b++) {
    const t = buy[b] + sell[b]
    if (t > maxVol) { maxVol = t; pocIdx = b }
  }
  if (pocIdx < 0 || maxVol <= 0) return null
  // Value Area：从 POC 向两侧扩展至 ≥70% 总量
  const target = totalVol * CHIP_VALUE_AREA_RATIO
  let vaVol = buy[pocIdx] + sell[pocIdx]
  let vaLo = pocIdx
  let vaHi = pocIdx
  while (vaVol < target) {
    const upVol = vaLo > 0 ? buy[vaLo - 1] + sell[vaLo - 1] : -1
    const dnVol = vaHi < rowCount - 1 ? buy[vaHi + 1] + sell[vaHi + 1] : -1
    if (upVol < 0 && dnVol < 0) break
    if (dnVol >= upVol) { vaHi++; vaVol += dnVol } else { vaLo--; vaVol += upVol }
  }
  return {
    minLow, bucketH, buy, sell, maxVol, totalVol, pocIdx, vaLo, vaHi,
    vah: minLow + (vaHi + 1) * bucketH,
    val: minLow + vaLo * bucketH,
  }
}

class ChipDistRenderer {
  constructor() { this._rows = []; this._meta = null }
  setData({ rows, meta }) { this._rows = rows || []; this._meta = meta || null }
  draw(target) {
    if (this._rows.length === 0 || !this._meta) return
    const meta = this._meta
    target.useBitmapCoordinateSpace(scope => {
      const ctx = scope.context
      const hpr = scope.horizontalPixelRatio
      const vpr = scope.verticalPixelRatio
      const bitmapW = scope.bitmapSize.width
      const bitmapH = scope.bitmapSize.height
      const maxW = Math.max(24, Math.round(bitmapW * CHIP_WIDTH_RATIO))
      const rightX = bitmapW

      // 1. 价位档直方图：卖方绿在右端往左、买方红叠加（与 VPVR 同画法）
      for (const row of this._rows) {
        if (!(row.vol > 0)) continue
        const yTop = Math.round(row.yTop * vpr)
        const yBot = Math.round(row.yBot * vpr)
        const h = Math.max(1, yBot - yTop)
        const wTotal = Math.max(1, Math.round((row.vol / meta.maxVol) * maxW))
        const wBuy = Math.max(0, Math.round((row.buy / meta.maxVol) * maxW))
        const alpha = row.inVA ? 1 : CHIP_OUTSIDE_VA_ALPHA
        ctx.fillStyle = chipHexToRgba(CLR_FALL, 0.5 * alpha)
        ctx.fillRect(rightX - wTotal, yTop, wTotal, h)
        ctx.fillStyle = chipHexToRgba(CLR_RISE, 0.5 * alpha)
        ctx.fillRect(rightX - wBuy, yTop, wBuy, h)
      }

      // 2. Value Area 上下沿虚线
      const lineWidth = Math.max(1, Math.round(1 * Math.min(hpr, vpr)))
      ctx.lineWidth = lineWidth
      ctx.strokeStyle = chipHexToRgba(CHIP_POC_COLOR, 0.55)
      ctx.setLineDash([4 * hpr, 3 * hpr])
      for (const y of [meta.vahY, meta.valY]) {
        if (y == null) continue
        const py = Math.round(y * vpr)
        ctx.beginPath()
        ctx.moveTo(rightX - maxW, py)
        ctx.lineTo(rightX, py)
        ctx.stroke()
      }

      // 3. POC 整幅虚线 + 价格标签
      if (meta.pocY != null) {
        const py = Math.round(meta.pocY * vpr)
        ctx.strokeStyle = CHIP_POC_COLOR
        ctx.lineWidth = Math.max(1, Math.round(1.2 * Math.min(hpr, vpr)))
        ctx.setLineDash([6 * hpr, 4 * hpr])
        ctx.beginPath()
        ctx.moveTo(0, py)
        ctx.lineTo(rightX, py)
        ctx.stroke()
        ctx.setLineDash([])
        this._drawTag(ctx, hpr, vpr, bitmapW, bitmapH, `POC ${formatPrice2(meta.pocPrice)}`, CHIP_POC_COLOR, py, maxW)
      } else {
        ctx.setLineDash([])
      }

      // 4. 右上角信息标签（精确/近似天数 + 总量；分笔加载中时提示）
      // 近似天数为 0 时省略，避免恒显"近似0天"的噪音
      const info = meta.loading
        ? '筹码 近似分布 · 分笔数据加载中…'
        : `筹码 精确${meta.exactDays}天${meta.approxDays > 0 ? `·近似${meta.approxDays}天` : ''} 总量${formatVolumeCn(meta.totalVol)}`
      this._drawTag(ctx, hpr, vpr, bitmapW, bitmapH, info, chipHexToRgba('#e2e8f0', 0.9), 6, 0, true)
    })
  }
  _drawTag(ctx, hpr, vpr, bitmapW, bitmapH, text, color, py, maxW, isTop) {
    if (!text) return
    const fontLogical = 10
    const fontStr = `${fontLogical}px ${CHIP_FONT_FAMILY}`
    ctx.font = fontStr
    const m = ctx.measureText(text)
    const padX = 4, padY = 2
    const w = Math.ceil((m.width + padX * 2) * hpr)
    const h = Math.ceil((fontLogical + padY * 2) * vpr)
    let bx = Math.max(2, bitmapW - Math.round(maxW * 0.5) - w)
    if (isTop) bx = Math.max(2, bitmapW - w - 4 * hpr)
    let by = Math.round(py * vpr) - h
    if (by < 2) by = Math.round(py * vpr) + 2
    if (by + h > bitmapH - 2) by = bitmapH - h - 2
    ctx.fillStyle = 'rgba(20, 20, 23, 0.8)'
    ctx.beginPath()
    const rr = Math.min(3 * Math.min(hpr, vpr), w / 2, h / 2)
    ctx.moveTo(bx + rr, by)
    ctx.arcTo(bx + w, by, bx + w, by + h, rr)
    ctx.arcTo(bx + w, by + h, bx, by + h, rr)
    ctx.arcTo(bx, by + h, bx, by, rr)
    ctx.arcTo(bx, by, bx + w, by, rr)
    ctx.closePath()
    ctx.fill()
    ctx.fillStyle = color
    ctx.textBaseline = 'middle'
    ctx.textAlign = 'left'
    ctx.font = fontStr
    ctx.fillText(text, bx + Math.round(padX * hpr), by + Math.round(h / 2))
  }
}

class ChipDistPaneView {
  constructor(primitive) {
    this._primitive = primitive
    this._renderer = new ChipDistRenderer()
    this._pocPrice = null
  }
  update() {
    this._pocPrice = null
    const prim = this._primitive
    const chart = prim._chart
    const series = prim._series
    if (!chart || !series || !prim._getChipData || !prim._getBars) {
      this._renderer.setData({ rows: [], meta: null })
      return
    }
    const bars = prim._getBars()
    if (!bars || !bars.times || bars.times.length === 0) {
      this._renderer.setData({ rows: [], meta: null })
      return
    }
    const ts = chart.timeScale()
    const range = ts.getVisibleLogicalRange()
    if (!range || range.to <= range.from) {
      this._renderer.setData({ rows: [], meta: null })
      return
    }
    const len = bars.times.length
    const i0 = Math.max(0, Math.ceil(range.from))
    const i1 = Math.min(len - 1, Math.floor(range.to))
    if (i1 < i0) {
      this._renderer.setData({ rows: [], meta: null })
      return
    }
    let rowCount = CHIP_ROWS_MIN
    try {
      const paneH = chart.panes()[prim._paneIndex]?.getHeight?.() || 0
      if (paneH > 0) rowCount = Math.max(CHIP_ROWS_MIN, Math.min(CHIP_ROWS_MAX, Math.round(paneH / CHIP_ROW_HEIGHT_PX)))
    } catch { /* ignore */ }
    // 可见 bar 的价格边界
    let minLow = Infinity
    let maxHigh = -Infinity
    for (let i = i0; i <= i1; i++) {
      const lo = bars.lows[i]
      const hi = bars.highs[i]
      if (!Number.isFinite(lo) || !Number.isFinite(hi)) continue
      if (lo < minLow) minLow = lo
      if (hi > maxHigh) maxHigh = hi
    }
    if (!Number.isFinite(minLow) || !Number.isFinite(maxHigh)) {
      this._renderer.setData({ rows: [], meta: null })
      return
    }
    const data = prim._getChipData(i0, i1)
    const prof = computeChipProfile(data, minLow, maxHigh, rowCount)
    if (!prof) {
      this._renderer.setData({ rows: [], meta: null })
      return
    }
    const rows = []
    for (let b = 0; b < rowCount; b++) {
      const priceHigh = prof.minLow + (b + 1) * prof.bucketH
      const priceLow = prof.minLow + b * prof.bucketH
      const yTop = series.priceToCoordinate(priceHigh)
      const yBot = series.priceToCoordinate(priceLow)
      if (yTop == null || yBot == null) continue
      const buy = prof.buy[b]
      const sell = prof.sell[b]
      rows.push({
        yTop: Math.min(yTop, yBot),
        yBot: Math.max(yTop, yBot),
        vol: buy + sell,
        buy,
        inVA: b >= prof.vaLo && b <= prof.vaHi,
      })
    }
    const pocPrice = prof.minLow + (prof.pocIdx + 0.5) * prof.bucketH
    const pocY = series.priceToCoordinate(pocPrice)
    const vahY = series.priceToCoordinate(prof.vah)
    const valY = series.priceToCoordinate(prof.val)
    this._pocPrice = pocPrice
    this._renderer.setData({
      rows,
      meta: {
        maxVol: prof.maxVol,
        totalVol: prof.totalVol,
        exactDays: data.exactDays || 0,
        approxDays: data.approxDays || 0,
        loading: !!data.loading,
        pocPrice,
        pocY: pocY == null ? null : pocY,
        vahY: vahY == null ? null : vahY,
        valY: valY == null ? null : valY,
      },
    })
  }
  renderer() { return this._renderer }
  getPocPrice() { return this._pocPrice }
  zOrder() { return 'top' }
}

class ChipDistPrimitive {
  /**
   * @param {() => {times,opens,highs,lows,closes,vols,days}|null} getBars OHLCV getter
   * @param {(i0:number, i1:number) => {levels:Map|Array, exactDays:number, approxDays:number}|null} getChipData
   *        按可见bar索引区间返回价位档聚合数据（Vue 侧带缓存）
   * @param {(pocPrice: number|null) => void} [onPocChange] POC 变化回调
   */
  constructor(getBars, getChipData, onPocChange) {
    this._chart = null
    this._series = null
    this._requestUpdate = null
    this._getBars = getBars
    this._getChipData = getChipData
    this._paneIndex = 0
    this._paneView = new ChipDistPaneView(this)
    this._onPocChange = typeof onPocChange === 'function' ? onPocChange : null
    this._lastPocPrice = null
  }
  attached(param) {
    this._chart = param.chart
    this._series = param.series
    this._requestUpdate = param.requestUpdate
    this._paneIndex = 0
    try {
      const panes = param.chart.panes()
      for (let p = 0; p < panes.length; p++) {
        if (panes[p].getSeries().includes(param.series)) { this._paneIndex = p; break }
      }
    } catch { /* ignore */ }
  }
  detached() {
    this._chart = null
    this._series = null
    this._requestUpdate = null
  }
  updateAllViews() {
    this._paneView.update()
    const poc = this._paneView.getPocPrice()
    if (poc !== this._lastPocPrice) {
      this._lastPocPrice = poc
      if (this._onPocChange) {
        try { this._onPocChange(poc) } catch (e) { /* ignore */ }
      }
    }
  }
  paneViews() { return [this._paneView] }
  requestRedraw() {
    if (this._requestUpdate) {
      try { this._requestUpdate() } catch (e) { /* ignore */ }
    }
  }
}

/**
 * 创建筹码分布 primitive 并 attach 到指定 series
 * @param {import('lightweight-charts').ISeriesApi} series
 * @param {() => object|null} getBars OHLCV getter
 * @param {(i0:number, i1:number) => object|null} getChipData 价位档聚合 getter
 * @param {(pocPrice: number|null) => void} [onPocChange] POC 变化回调
 */
export function createChipDistPrimitive(series, getBars, getChipData, onPocChange) {
  const prim = new ChipDistPrimitive(getBars, getChipData, onPocChange)
  series.attachPrimitive(prim)
  return prim
}

export { ChipDistPrimitive, CHIP_POC_COLOR }
