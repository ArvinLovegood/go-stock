/**
 * SMC 主图叠加：结构突破线、订单块、等高/等低流动性、溢价折价区间。
 * 看涨用红色，看跌用绿色；内部结构细虚线，摆动结构粗实线。
 */

const LABEL_FONT_FAMILY = '-apple-system, "Segoe UI", "Microsoft YaHei", sans-serif'
const BULL = '#ef5350'
const BEAR = '#26a69a'
const EQ_COLOR = '#f59e0b'

function hexToRgb(hex) {
  const s = String(hex || '').trim()
  if (/^#[0-9a-fA-F]{6}$/.test(s)) {
    return `${parseInt(s.slice(1, 3), 16)},${parseInt(s.slice(3, 5), 16)},${parseInt(s.slice(5, 7), 16)}`
  }
  return '148,163,184'
}

function coordOrNull(ts, time) {
  if (time == null) return null
  try {
    return ts.timeToCoordinate(time)
  } catch {
    return null
  }
}

class SmcZoneRenderer {
  constructor() {
    this._state = null
  }

  setData(state) {
    this._state = state
  }

  draw(target) {
    const state = this._state
    if (!state) return
    target.useBitmapCoordinateSpace((scope) => {
      const ctx = scope.context
      const hpr = scope.horizontalPixelRatio
      const vpr = scope.verticalPixelRatio
      const width = scope.bitmapSize.width
      const height = scope.bitmapSize.height

      for (const z of state.zones || []) {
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
        ctx.fillStyle = `rgba(${rgb},${z.fill ?? (faded ? 0.05 : 0.13)})`
        ctx.fillRect(x1, y1, Math.max(x2 - x1, 1), Math.max(y2 - y1, 1))
        if (z.border !== false) {
          ctx.lineWidth = 1 * hpr
          ctx.strokeStyle = `rgba(${rgb},${faded ? 0.28 : 0.72})`
          ctx.setLineDash(z.dashed ? [4 * hpr, 3 * hpr] : [])
          ctx.strokeRect(x1, y1, Math.max(x2 - x1, 1), Math.max(y2 - y1, 1))
          ctx.setLineDash([])
        }
        if (!z.label) continue
        const fontSize = 10 * vpr
        ctx.font = `${fontSize}px ${LABEL_FONT_FAMILY}`
        ctx.fillStyle = `rgba(${rgb},0.92)`
        ctx.textBaseline = 'bottom'
        ctx.textAlign = 'left'
        ctx.fillText(z.label, x1 + 3 * hpr, Math.max(fontSize, y1 - 1 * vpr))
      }
    })
  }
}

class SmcLineRenderer {
  constructor() {
    this._state = null
  }

  setData(state) {
    this._state = state
  }

  draw(target) {
    const state = this._state
    if (!state) return
    target.useBitmapCoordinateSpace((scope) => {
      const ctx = scope.context
      const hpr = scope.horizontalPixelRatio
      const vpr = scope.verticalPixelRatio
      const width = scope.bitmapSize.width
      const height = scope.bitmapSize.height

      for (const line of state.lines || []) {
        const x1 = Math.max(0, Math.min(width, line.x1 * hpr))
        const x2 = Math.max(0, Math.min(width, line.x2 * hpr))
        const y = line.y * vpr
        if (x2 <= x1 || y < 0 || y > height) continue
        ctx.strokeStyle = line.color
        ctx.lineWidth = (line.width || 1) * hpr
        ctx.setLineDash(line.dashed ? [5 * hpr, 4 * hpr] : [])
        ctx.beginPath()
        ctx.moveTo(x1, y)
        ctx.lineTo(x2, y)
        ctx.stroke()
        ctx.setLineDash([])
        if (!line.label) continue
        const fontSize = 10 * vpr
        ctx.font = `600 ${fontSize}px ${LABEL_FONT_FAMILY}`
        ctx.fillStyle = line.color
        ctx.textAlign = 'center'
        ctx.textBaseline = line.above ? 'bottom' : 'top'
        const tx = (x1 + x2) / 2
        const ty = line.above ? y - 2 * vpr : y + 2 * vpr
        ctx.fillText(line.label, tx, ty)
      }

      for (const p of state.pivots || []) {
        const x = p.x * hpr
        const y = p.y * vpr
        if (x < 0 || x > width || y < 0 || y > height) continue
        const fontSize = 10 * vpr
        ctx.font = `600 ${fontSize}px ${LABEL_FONT_FAMILY}`
        ctx.fillStyle = p.color
        ctx.textAlign = 'center'
        ctx.textBaseline = p.above ? 'bottom' : 'top'
        ctx.fillText(p.label, x, p.above ? y - 4 * vpr : y + 4 * vpr)
      }
    })
  }
}

class SmcPaneView {
  constructor(primitive, kind) {
    this._primitive = primitive
    this._kind = kind
    this._renderer = kind === 'zones' ? new SmcZoneRenderer() : new SmcLineRenderer()
  }

  update() {
    const prim = this._primitive
    const series = prim._series
    const chart = prim._chart
    const state = prim._getData ? prim._getData() : prim._state
    if (!series || !chart || !state) {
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
    const lastX = coordOrNull(ts, state.lastTime)
    const xRight = lastX != null ? lastX + barSpacing * 6 : null

    if (this._kind === 'zones') {
      const zones = []
      if (state.range) {
        const x1 = coordOrNull(ts, state.range.startTime) ?? 0
        const x2 = xRight ?? x1 + barSpacing * 8
        const yHigh = series.priceToCoordinate(state.range.high)
        const yEq = series.priceToCoordinate(state.range.eq)
        const yLow = series.priceToCoordinate(state.range.low)
        if (yHigh != null && yEq != null && yLow != null) {
          zones.push({ x1, x2, yTop: yHigh, yBot: yEq, color: BULL, fill: 0.05, border: false, label: '溢价' })
          zones.push({ x1, x2, yTop: yEq, yBot: yLow, color: BEAR, fill: 0.05, border: false, label: '折价' })
        }
      }
      for (const br of state.breakers || []) {
        const x1 = coordOrNull(ts, br.startTime)
        const yTop = series.priceToCoordinate(br.top)
        const yBot = series.priceToCoordinate(br.bot)
        if (x1 == null || yTop == null || yBot == null) continue
        const endX = coordOrNull(ts, br.endTime)
        const x2 = endX != null ? endX + barSpacing * 0.5 : (xRight != null ? xRight : x1 + barSpacing * 6)
        zones.push({
          x1,
          x2: Math.max(x2, x1 + barSpacing),
          yTop,
          yBot,
          color: br.bull ? BULL : BEAR,
          fill: 0.04,
          mitigated: true,
          dashed: true,
          label: br.bull ? 'BRK↑' : 'BRK↓',
        })
      }
      for (const ob of state.orderBlocks || []) {
        const x1 = coordOrNull(ts, ob.startTime)
        const yTop = series.priceToCoordinate(ob.top)
        const yBot = series.priceToCoordinate(ob.bot)
        if (x1 == null || yTop == null || yBot == null) continue
        let x2
        if (ob.mitigated) {
          const endX = coordOrNull(ts, ob.endTime)
          x2 = endX != null ? endX + barSpacing * 0.5 : x1 + barSpacing * 2
        } else {
          x2 = xRight != null ? xRight : x1 + barSpacing * 6
        }
        const quality = ob.quality != null ? Math.round(ob.quality) : null
        const highQuality = quality != null && quality >= 70
        const baseLabel = ob.scope === 'swing' ? (ob.bull ? 'OB↑' : 'OB↓') : (ob.bull ? 'iOB↑' : 'iOB↓')
        zones.push({
          x1,
          x2: Math.max(x2, x1 + barSpacing),
          yTop,
          yBot,
          color: ob.bull ? BULL : BEAR,
          // 质量越高填充越明显；已失效淡化
          fill: ob.mitigated ? 0.05 : 0.07 + ((quality ?? 60) / 100) * 0.13,
          mitigated: !!ob.mitigated,
          dashed: ob.scope !== 'swing',
          label: ob.mitigated ? '' : (highQuality && quality != null ? `${baseLabel}·${quality}` : baseLabel),
        })
      }
      this._renderer.setData({ zones })
      return
    }

    const lines = []
    // 高周期 SMC 关键位（高/低/EQ 水平线）
    for (const hl of state.htfLines || []) {
      const y = series.priceToCoordinate(hl.price)
      if (y == null || xRight == null) continue
      lines.push({
        x1: 0,
        x2: xRight,
        y,
        color: hl.color || '#a78bfa',
        width: 1,
        dashed: true,
        above: true,
        label: hl.label || '',
      })
    }
    for (const s of state.structures || []) {
      const x1 = coordOrNull(ts, s.startTime) ?? 0
      const x2 = coordOrNull(ts, s.endTime)
      const y = series.priceToCoordinate(s.price)
      if (x2 == null || y == null) continue
      lines.push({
        x1,
        x2: Math.max(x2, x1 + barSpacing),
        y,
        color: s.bull ? BULL : BEAR,
        width: s.swing ? 2 : 1,
        dashed: !s.swing || s.choch,
        above: s.bull,
        label: s.label,
      })
    }
    for (const eq of state.equals || []) {
      const x1 = coordOrNull(ts, eq.startTime) ?? 0
      const x2 = eq.swept ? (coordOrNull(ts, eq.endTime) ?? xRight) : xRight
      const y = series.priceToCoordinate(eq.price)
      if (x2 == null || y == null) continue
      const side = eq.bull ? 'EQL' : 'EQH'
      const label = eq.swept ? (eq.reclaimed ? `${side}扫✓` : '') : side
      lines.push({
        x1,
        x2,
        y,
        color: eq.reclaimed ? '#fb923c' : EQ_COLOR,
        width: eq.reclaimed ? 1.5 : 1,
        dashed: true,
        above: !eq.bull,
        label,
      })
    }
    if (state.range) {
      const x1 = coordOrNull(ts, state.range.startTime) ?? 0
      const y = series.priceToCoordinate(state.range.eq)
      if (y != null && xRight != null) {
        lines.push({
          x1,
          x2: xRight,
          y,
          color: '#94a3b8',
          width: 1,
          dashed: true,
          above: true,
          label: 'EQ',
        })
      }
    }
    const pivots = []
    for (const p of state.pivots || []) {
      const x = coordOrNull(ts, p.time)
      const y = series.priceToCoordinate(p.price)
      if (x == null || y == null) continue
      pivots.push({
        x,
        y,
        label: p.label,
        color: p.color || (p.high ? BULL : BEAR),
        above: !!p.high,
      })
    }
    this._renderer.setData({ lines, pivots })
  }

  renderer() {
    return this._renderer
  }

  zOrder() {
    return this._kind === 'zones' ? 'bottom' : 'top'
  }
}

class SmcPrimitive {
  constructor(getData = null) {
    this._chart = null
    this._series = null
    this._requestUpdate = null
    this._state = null
    this._getData = getData
    this._zoneView = new SmcPaneView(this, 'zones')
    this._lineView = new SmcPaneView(this, 'lines')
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
    this._zoneView.update()
    this._lineView.update()
  }

  paneViews() {
    return [this._zoneView, this._lineView]
  }

  requestRedraw() {
    if (!this._requestUpdate) return
    try { this._requestUpdate() } catch { /* ignore */ }
  }
}

export function createSmcPrimitive(series, getData = null) {
  const prim = new SmcPrimitive(getData)
  series.attachPrimitive(prim)
  return prim
}
