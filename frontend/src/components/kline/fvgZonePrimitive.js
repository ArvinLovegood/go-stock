/**
 * FVG（Fair Value Gap / 失衡缺口）主图叠加 Primitive —— lightweight-charts v5 自定义叠加层
 *
 * 三根 K 线定义：
 * - 看涨 FVG：第 3 根 low > 第 1 根 high，区间 [第 1 根 high, 第 3 根 low]
 * - 看跌 FVG：第 3 根 high < 第 1 根 low，区间 [第 3 根 high, 第 1 根 low]
 * 后续 K 线回补区间（看涨 low <= 区间下沿 / 看跌 high >= 区间上沿）视为已回补；
 * 本叠加层画出全部历史缺口：未回补缺口高亮显示并向右延伸至最新 K 线，带方向标签；
 * 已回补的历史缺口截止到回补 K 线并淡化显示；颜色跟随当前涨跌配色。
 */

const LABEL_FONT_FAMILY = '-apple-system, "Segoe UI", "Microsoft YaHei", sans-serif'

/** 简易 hex 颜色转 "r,g,b"（支持 #rgb / #rrggbb；失败回退灰色） */
function hexToRgb(hex) {
  const s = String(hex || '').trim()
  if (/^#[0-9a-fA-F]{3}$/.test(s)) {
    const r = parseInt(s[1] + s[1], 16)
    const g = parseInt(s[2] + s[2], 16)
    const b = parseInt(s[3] + s[3], 16)
    return `${r},${g},${b}`
  }
  if (/^#[0-9a-fA-F]{6}$/.test(s)) {
    const r = parseInt(s.slice(1, 3), 16)
    const g = parseInt(s.slice(3, 5), 16)
    const b = parseInt(s.slice(5, 7), 16)
    return `${r},${g},${b}`
  }
  return '148,163,184'
}

/**
 * 计算所有 FVG 缺口及其是否被后续 K 线回补。
 * @param {{time:number, high:number, low:number}[]} bars 按时间升序的 K 线
 * @returns {{idx:number, startTime:number, top:number, bot:number, bull:boolean, mitigated:boolean, endIdx:number|null, endTime:number|null}[]}
 */
export function computeFVGZones(bars) {
  const zones = []
  if (!bars || bars.length < 3) return zones
  for (let i = 2; i < bars.length; i++) {
    const b0 = bars[i - 2]
    const b2 = bars[i]
    if (!b0 || !b2) continue
    const bullTop = Number(b2.low)
    const bullBot = Number(b0.high)
    if (Number.isFinite(bullTop) && Number.isFinite(bullBot) && bullTop > bullBot) {
      zones.push({ idx: i - 2, startTime: b0.time, top: bullTop, bot: bullBot, bull: true, mitigated: false, endIdx: null, endTime: null })
    }
    const bearBot = Number(b2.high)
    const bearTop = Number(b0.low)
    if (Number.isFinite(bearBot) && Number.isFinite(bearTop) && bearBot < bearTop) {
      zones.push({ idx: i - 2, startTime: b0.time, top: bearTop, bot: bearBot, bull: false, mitigated: false, endIdx: null, endTime: null })
    }
  }
  for (const z of zones) {
    // 缺口在第 idx+2 根成立，从下一根开始检测回补
    for (let k = z.idx + 3; k < bars.length; k++) {
      const b = bars[k]
      if (!b) continue
      if (z.bull ? Number(b.low) <= z.bot : Number(b.high) >= z.top) {
        z.mitigated = true
        z.endIdx = k
        z.endTime = b.time
        break
      }
    }
  }
  return zones
}

/**
 * 取尚未回补的最新 FVG 区域（看涨/看跌各最多 maxPerSide 个，按起点时间升序）。
 * @param {{time:number, high:number, low:number}[]} bars
 * @param {number} [maxPerSide=1]
 */
export function computeLatestFVGZones(bars, maxPerSide = 1) {
  const active = computeFVGZones(bars).filter((z) => !z.mitigated)
  const pick = (bull) => active.filter((z) => z.bull === bull).slice(-Math.max(1, maxPerSide))
  return [...pick(true), ...pick(false)].sort((a, b) => a.idx - b.idx)
}

class FvgZoneRenderer {
  constructor() {
    this._state = null
  }

  setData(state) {
    this._state = state
  }

  draw(target) {
    const state = this._state
    if (!state || !state.zones || state.zones.length === 0) return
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
        if (y2 <= 0 || y1 >= height || y2 - y1 < 0.5) continue

        const rgb = hexToRgb(z.color)
        const boxW = x2 - x1
        const boxH = y2 - y1
        const historical = !!z.mitigated

        // 半透明区域填充（历史已回补缺口淡化显示）
        ctx.fillStyle = `rgba(${rgb},${historical ? 0.055 : 0.12})`
        ctx.fillRect(x1, y1, boxW, boxH)

        // 上下沿 + 中轴（50% 平衡位）虚线
        ctx.lineWidth = 1 * hpr
        ctx.strokeStyle = `rgba(${rgb},${historical ? 0.32 : 0.78})`
        ctx.setLineDash([4 * hpr, 3 * hpr])
        ctx.strokeRect(x1, y1, boxW, boxH)
        ctx.strokeStyle = `rgba(${rgb},${historical ? 0.16 : 0.35})`
        ctx.setLineDash([2 * hpr, 3 * hpr])
        ctx.beginPath()
        ctx.moveTo(x1, (y1 + y2) / 2)
        ctx.lineTo(x2, (y1 + y2) / 2)
        ctx.stroke()
        ctx.setLineDash([])

        // 方向标签（左上角胶囊；区域过窄时放到区域上方）
        const label = z.label
        if (!label) continue
        const fontSize = 10 * vpr
        ctx.font = `${fontSize}px ${LABEL_FONT_FAMILY}`
        const tw = ctx.measureText(label).width
        const padX = 3 * hpr
        const bh = fontSize + 3 * vpr
        const bw = tw + padX * 2
        let bx = x1 + 2 * hpr
        if (bx + bw > x2) bx = Math.max(0, x2 - bw)
        let by = y1 + 2 * vpr
        if (by + bh > y2) by = Math.max(0, y1 - bh - 1 * vpr)
        ctx.fillStyle = `rgba(${rgb},0.85)`
        ctx.fillRect(bx, by, bw, bh)
        ctx.fillStyle = '#ffffff'
        ctx.textBaseline = 'middle'
        ctx.textAlign = 'left'
        ctx.fillText(label, bx + padX, by + bh / 2)
      }
    })
  }
}

class FvgZonePaneView {
  constructor(primitive) {
    this._primitive = primitive
    this._renderer = new FvgZoneRenderer()
  }

  update() {
    const prim = this._primitive
    const series = prim._series
    const chart = prim._chart
    // 支持两种取数方式：组件主动 setData(state) 或传入 getData() 由叠加层按需计算
    const state = prim._getData ? prim._getData() : prim._state
    if (!series || !chart || !state || !state.zones || !state.zones.length) {
      this._renderer.setData(null)
      return
    }
    const ts = chart.timeScale()
    if (!ts) {
      this._renderer.setData(null)
      return
    }
    let barSpacing = 6
    try {
      barSpacing = ts.options().barSpacing || barSpacing
    } catch (e) { /* ignore */ }
    const lastX = ts.timeToCoordinate(state.lastTime)
    // 未回补区域向右延伸至最新 K 线右侧 6 根柱宽，表示仍有效
    const x2Base = lastX != null ? lastX + barSpacing * 6 : null

    const marks = []
    for (const z of state.zones) {
      const x1 = ts.timeToCoordinate(z.startTime)
      const yTop = series.priceToCoordinate(z.top)
      const yBot = series.priceToCoordinate(z.bot)
      if (x1 == null || yTop == null || yBot == null) continue
      let x2
      if (z.mitigated) {
        // 历史已回补缺口：截止到回补 K 线右侧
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
        label: z.mitigated ? '' : z.bull ? 'FVG↑' : 'FVG↓',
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

class FvgZonePrimitive {
  constructor(getData = null) {
    this._chart = null
    this._series = null
    this._requestUpdate = null
    this._state = null
    this._getData = getData
    this._paneView = new FvgZonePaneView(this)
  }

  /**
   * @param {{zones: {startTime:number, top:number, bot:number, bull:boolean, color:string}[], lastTime:number}} state
   */
  setData(state) {
    this._state = state || null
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

export function createFvgZonePrimitive(series, getData = null) {
  const prim = new FvgZonePrimitive(getData)
  series.attachPrimitive(prim)
  return prim
}

export { FvgZonePrimitive }
