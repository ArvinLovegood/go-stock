/**
 * K 线图「Hull 转折」确认点 Primitive。
 * 只画 HMA 斜率换向的确认点（H确），与 TEMA 转折、买卖点箭头错位，互不遮挡。
 */
import { CLR_RISE, CLR_FALL } from './constants'

const FONT_FAMILY = '-apple-system, "Segoe UI", "Microsoft YaHei", sans-serif'
const FONT_SIZE = 10
const HALF_W = 6
const HEIGHT = 10
const GAP = 28

function hexToRgba(hex, alpha) {
  let h = String(hex || '').replace('#', '')
  if (h.length === 3) h = h.split('').map((c) => c + c).join('')
  const r = parseInt(h.slice(0, 2), 16) || 0
  const g = parseInt(h.slice(2, 4), 16) || 0
  const b = parseInt(h.slice(4, 6), 16) || 0
  return `rgba(${r},${g},${b},${alpha})`
}

class HullTurnRenderer {
  constructor() {
    this._marks = []
  }

  setData(marks) {
    this._marks = marks || []
  }

  draw(target) {
    if (this._marks.length === 0) return
    target.useBitmapCoordinateSpace((scope) => {
      const ctx = scope.context
      const hpr = scope.horizontalPixelRatio
      const vpr = scope.verticalPixelRatio
      for (const m of this._marks) {
        const color = m.buy ? CLR_RISE : CLR_FALL
        const x = m.x * hpr
        const y = m.y * vpr
        const halfW = HALF_W * hpr
        const hgt = HEIGHT * vpr
        const gap = GAP * vpr
        const apex = m.buy ? y + gap : y - gap
        const base = m.buy ? apex + hgt : apex - hgt
        ctx.beginPath()
        ctx.moveTo(x, apex)
        ctx.lineTo(x - halfW, base)
        ctx.lineTo(x + halfW, base)
        ctx.closePath()
        ctx.fillStyle = hexToRgba(color, 0.9)
        ctx.fill()
        const fontLogical = FONT_SIZE * vpr
        ctx.font = `${fontLogical}px ${FONT_FAMILY}`
        const text = 'H确'
        const w = ctx.measureText(text).width
        const padY = 1 * vpr
        const ty = m.buy ? base + padY : base - padY - fontLogical
        ctx.fillStyle = hexToRgba(color, 0.95)
        ctx.textBaseline = 'top'
        ctx.textAlign = 'left'
        ctx.fillText(text, x - w / 2, ty)
      }
    })
  }
}

class HullTurnPaneView {
  constructor(primitive) {
    this._primitive = primitive
    this._renderer = new HullTurnRenderer()
  }

  update() {
    const prim = this._primitive
    const series = prim._series
    if (!series) {
      this._renderer.setData([])
      return
    }
    const data = prim._getData ? prim._getData() : null
    const bars = prim._getBars ? prim._getBars() : null
    if (!data || !bars || !bars.times) {
      this._renderer.setData([])
      return
    }
    const ts = prim._chart?.timeScale()
    if (!ts) {
      this._renderer.setData([])
      return
    }
    const marks = []
    const collect = (list, buy) => {
      for (const p of list || []) {
        const t = bars.times[p.i]
        if (t == null) continue
        const x = ts.timeToCoordinate(t)
        const y = series.priceToCoordinate(p.price)
        if (x == null || y == null) continue
        marks.push({ x, y, buy })
      }
    }
    collect(data.buys, true)
    collect(data.sells, false)
    this._renderer.setData(marks)
  }

  renderer() {
    return this._renderer
  }
}

class HullTurnPrimitive {
  constructor(getBars, getData) {
    this._chart = null
    this._series = null
    this._requestUpdate = null
    this._getBars = getBars
    this._getData = getData
    this._paneView = new HullTurnPaneView(this)
  }

  attached(param) {
    this._chart = param.chart
    this._series = param.series
    this._requestUpdate = param.requestUpdate
  }

  detached() {
    this._chart = null
    this._series = null
    this._requestUpdate = null
  }

  updateAllViews() {
    this._paneView.update()
  }

  paneViews() {
    return [this._paneView]
  }

  requestRedraw() {
    if (this._requestUpdate) {
      try { this._requestUpdate() } catch (e) { /* ignore */ }
    }
  }
}

export function createHullTurnPrimitive(series, getBars, getData) {
  const prim = new HullTurnPrimitive(getBars, getData)
  series.attachPrimitive(prim)
  return prim
}
