/**
 * 主图水平区域叠加：支撑阻力通道、流动性摆动共用。
 * 未失效区域向右延伸，已扫掉/历史区域淡化并截止到失效 K 线。
 */

const LABEL_FONT_FAMILY = '-apple-system, "Segoe UI", "Microsoft YaHei", sans-serif'

function hexToRgb(hex) {
  const s = String(hex || '').trim()
  if (/^#[0-9a-fA-F]{6}$/.test(s)) {
    return `${parseInt(s.slice(1, 3), 16)},${parseInt(s.slice(3, 5), 16)},${parseInt(s.slice(5, 7), 16)}`
  }
  return '148,163,184'
}

class ZoneBandRenderer {
  constructor() {
    this._state = null
  }

  setData(state) {
    this._state = state
  }

  draw(target) {
    const state = this._state
    if (!state?.zones?.length) return
    target.useBitmapCoordinateSpace((scope) => {
      const ctx = scope.context
      const hpr = scope.horizontalPixelRatio
      const vpr = scope.verticalPixelRatio
      const width = scope.bitmapSize.width
      const height = scope.bitmapSize.height
      for (const z of state.zones) {
        const x1 = Math.max(0, Math.min(width, z.x1 * hpr))
        const x2 = Math.max(0, Math.min(width, z.x2 * hpr))
        if (x2 <= x1) continue
        const yA = z.yTop * vpr
        const yB = z.yBot * vpr
        const y1 = Math.max(0, Math.min(yA, yB))
        const y2 = Math.min(height, Math.max(yA, yB))
        if (y2 <= 0 || y1 >= height) continue
        const rgb = hexToRgb(z.color)
        const faded = !!z.mitigated
        ctx.fillStyle = `rgba(${rgb},${faded ? 0.05 : 0.12})`
        ctx.fillRect(x1, y1, Math.max(x2 - x1, 1), Math.max(y2 - y1, 1))
        ctx.lineWidth = 1 * hpr
        ctx.strokeStyle = `rgba(${rgb},${faded ? 0.28 : 0.75})`
        ctx.setLineDash([4 * hpr, 3 * hpr])
        ctx.strokeRect(x1, y1, Math.max(x2 - x1, 1), Math.max(y2 - y1, 1))
        ctx.setLineDash([])
        if (!z.label) continue
        const fontSize = 10 * vpr
        ctx.font = `${fontSize}px ${LABEL_FONT_FAMILY}`
        ctx.fillStyle = `rgba(${rgb},0.9)`
        if (z.labelRight) {
          const gap = 4 * hpr
          const textWidth = ctx.measureText(z.label).width
          if (x2 + gap + textWidth <= width) {
            ctx.textBaseline = 'middle'
            ctx.textAlign = 'left'
            ctx.fillText(z.label, x2 + gap, (y1 + y2) / 2)
          } else {
            ctx.textBaseline = 'bottom'
            ctx.textAlign = 'right'
            ctx.fillText(z.label, x2 - 3 * hpr, Math.max(fontSize, y1 - 1 * vpr))
          }
        } else {
          ctx.textBaseline = 'bottom'
          ctx.textAlign = 'left'
          ctx.fillText(z.label, x1 + 3 * hpr, Math.max(fontSize, y1 - 1 * vpr))
        }
      }
    })
  }
}

class ZoneBandPaneView {
  constructor(primitive) {
    this._primitive = primitive
    this._renderer = new ZoneBandRenderer()
  }

  update() {
    const prim = this._primitive
    const series = prim._series
    const chart = prim._chart
    const state = prim._getData ? prim._getData() : prim._state
    if (!series || !chart || !state?.zones?.length) {
      this._renderer.setData(null)
      return
    }
    const ts = chart.timeScale()
    if (!ts) {
      this._renderer.setData(null)
      return
    }
    let barSpacing = 6
    try { barSpacing = ts.options().barSpacing || barSpacing } catch { /* ignore */ }
    const lastX = ts.timeToCoordinate(state.lastTime)
    const x2Base = lastX != null ? lastX + barSpacing * 6 : null
    const marks = []
    for (const z of state.zones) {
      const x1 = ts.timeToCoordinate(z.startTime)
      const yTop = series.priceToCoordinate(z.top)
      const yBot = series.priceToCoordinate(z.bot)
      if (x1 == null || yTop == null || yBot == null) continue
      let x2
      if (z.mitigated) {
        const endX = z.endTime != null ? ts.timeToCoordinate(z.endTime) : null
        x2 = endX != null ? endX + barSpacing * 0.5 : x1 + barSpacing * 2
      } else {
        x2 = x2Base != null ? x2Base : x1 + barSpacing * 6
      }
      marks.push({
        x1,
        x2: Math.max(x2, x1 + barSpacing),
        yTop,
        yBot,
        color: z.color,
        mitigated: !!z.mitigated,
        label: z.label || '',
        labelRight: !!z.labelRight,
      })
    }
    this._renderer.setData({ zones: marks })
  }

  renderer() {
    return this._renderer
  }

  zOrder() {
    return 'bottom'
  }
}

class ZoneBandPrimitive {
  constructor(getData = null) {
    this._chart = null
    this._series = null
    this._requestUpdate = null
    this._state = null
    this._getData = getData
    this._paneView = new ZoneBandPaneView(this)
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
    if (!this._requestUpdate) return
    try { this._requestUpdate() } catch { /* ignore */ }
  }
}

export function createZoneBandPrimitive(series, getData = null) {
  const prim = new ZoneBandPrimitive(getData)
  series.attachPrimitive(prim)
  return prim
}
