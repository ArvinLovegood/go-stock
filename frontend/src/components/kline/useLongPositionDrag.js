import { computed, nextTick, ref, watch } from 'vue'
import { LineStyle } from 'lightweight-charts'
import { parseNumStr, priceDecimalsFor } from './format'
import { CLR_RISE, CLR_FALL } from './constants'

const LONG_PRICE_LINE_HIT_PX = 12
const LONG_FOCUS_BLUR_CLEAR_MS = 600

/**
 * 管理多单开仓 / 成本 / 止损 / 止盈价位线：
 * - 价格线渲染与盈亏比统计
 * - 主图纵轴直接拖动改价（pointerdown/move/up）
 * - 输入框聚焦点选与顺序点选（开仓 → 止损 → 止盈）
 */
export function useLongPositionDrag(deps) {
  const {
    getChart,
    getCandleSeries,
    getContainerEl,
    getLatestRawRow,
    isWaveDragActive,
  } = deps

  const showLongPosition = ref(false)
  const longEntryStr = ref('')
  const longStopStr = ref('')
  const longTakeProfitStr = ref('')
  const longCostStr = ref('')
  const longClickPickEnabled = ref(false)
  const longClickNextField = ref('entry')
  const longFocusedPriceField = ref(null)

  let longPositionPriceLines = []
  let longLineByKind = { entry: null, stop: null, takeProfit: null, cost: null }
  let longPositionDragActive = false
  let longDragKind = null
  let longSuppressChartClick = false
  let longPaneDragEl = null
  let longDragWindowListenersOn = false
  let longLastPointerClientY = null
  let longFocusBlurTimer = null

  function getPaneElement() {
    const chart = getChart()
    if (!chart) return getContainerEl()
    return chart.panes()[0]?.getHTMLElement() ?? getContainerEl()
  }

  function localYFromClient(clientY) {
    const el = getPaneElement()
    if (!el) return null
    const r = el.getBoundingClientRect()
    const y = clientY - r.top
    return Number.isFinite(y) ? y : null
  }

  function clearLongPositionPriceLines() {
    longLineByKind = { entry: null, stop: null, takeProfit: null, cost: null }
    const series = getCandleSeries()
    if (!series) {
      longPositionPriceLines = []
      return
    }
    for (const pl of longPositionPriceLines) {
      try {
        series.removePriceLine(pl)
      } catch {
        /* ignore */
      }
    }
    longPositionPriceLines = []
  }

  function syncLongPositionPriceLines() {
    clearLongPositionPriceLines()
    const series = getCandleSeries()
    if (!showLongPosition.value || !series) return

    const entry = parseNumStr(longEntryStr.value)
    const stop = parseNumStr(longStopStr.value)
    const tp = parseNumStr(longTakeProfitStr.value)
    const cost = parseNumStr(longCostStr.value)
    if (!Number.isFinite(entry) && !Number.isFinite(cost)) return

    const pushLine = (price, kind, partial) => {
      const pl = series.createPriceLine({
        price,
        lineWidth: 2,
        axisLabelVisible: true,
        ...partial,
      })
      longPositionPriceLines.push(pl)
      longLineByKind[kind] = pl
    }

    if (Number.isFinite(entry)) {
      pushLine(entry, 'entry', { color: '#3b82f6', lineStyle: LineStyle.Solid, title: '开仓' })
    }
    if (Number.isFinite(cost)) {
      pushLine(cost, 'cost', { color: '#f59e0b', lineStyle: LineStyle.Dashed, title: '成本' })
    }
    if (Number.isFinite(stop)) {
      pushLine(stop, 'stop', { color: CLR_FALL, lineStyle: LineStyle.Dashed, title: '止损' })
    }
    if (Number.isFinite(tp)) {
      pushLine(tp, 'takeProfit', { color: CLR_RISE, lineStyle: LineStyle.Dashed, title: '止盈' })
    }
  }

  function hitTestLongPriceLineKind(localY) {
    const series = getCandleSeries()
    if (!series || !showLongPosition.value || localY == null) return null
    let best = null
    let bestDist = LONG_PRICE_LINE_HIT_PX + 1
    for (const kind of ['entry', 'stop', 'takeProfit']) {
      const line = longLineByKind[kind]
      if (!line) continue
      const p = Number(line.options().price)
      if (!Number.isFinite(p)) continue
      const ly = series.priceToCoordinate(p)
      if (ly == null) continue
      const cy = Number(ly)
      if (!Number.isFinite(cy)) continue
      const d = Math.abs(cy - localY)
      if (d <= LONG_PRICE_LINE_HIT_PX && d < bestDist) {
        bestDist = d
        best = kind
      }
    }
    return best
  }

  function refreshLongPriceLineCursorFromCrosshair(param) {
    if (isWaveDragActive?.()) return
    const paneEl = getPaneElement()
    if (!paneEl) return
    if (longPositionDragActive) {
      paneEl.style.cursor = 'grabbing'
      return
    }
    if (
      !showLongPosition.value
      || !longLineByKind.entry
      || param.point === undefined
      || (param.paneIndex != null && param.paneIndex !== 0)
    ) {
      paneEl.style.cursor = ''
      return
    }
    const kind = hitTestLongPriceLineKind(param.point.y)
    paneEl.style.cursor = kind ? 'grab' : ''
  }

  function clearLongPriceLinePaneCursor() {
    if (longPositionDragActive || isWaveDragActive?.()) return
    const paneEl = getPaneElement()
    if (paneEl) paneEl.style.cursor = ''
  }

  function detachLongDragWindowListeners() {
    if (!longDragWindowListenersOn) return
    longDragWindowListenersOn = false
    window.removeEventListener('pointermove', onLongDragWindowMove, true)
    window.removeEventListener('pointerup', onLongDragWindowUp, true)
    window.removeEventListener('pointercancel', onLongDragWindowUp, true)
  }

  function onLongDragWindowMove(e) {
    const series = getCandleSeries()
    if (!longPositionDragActive || !longDragKind || !series) return
    longLastPointerClientY = e.clientY
    const y = localYFromClient(e.clientY)
    if (y == null) return
    const raw = series.coordinateToPrice(y)
    const price = raw == null ? NaN : Number(raw)
    if (!Number.isFinite(price)) return
    const s = price.toFixed(priceDecimalsFor(price))
    const line = longLineByKind[longDragKind]
    if (line) {
      try {
        line.applyOptions({ price })
      } catch {
        /* ignore */
      }
    }
    if (longDragKind === 'entry') longEntryStr.value = s
    else if (longDragKind === 'stop') longStopStr.value = s
    else longTakeProfitStr.value = s
  }

  function onLongDragWindowUp() {
    if (!longDragWindowListenersOn) return
    const was = longPositionDragActive
    detachLongDragWindowListeners()
    longPositionDragActive = false
    longDragKind = null
    if (was) syncLongPositionPriceLines()
    const paneEl = getPaneElement()
    if (paneEl) {
      if (longLastPointerClientY != null && showLongPosition.value && longLineByKind.entry) {
        const ly = localYFromClient(longLastPointerClientY)
        const kind = ly != null ? hitTestLongPriceLineKind(ly) : null
        paneEl.style.cursor = kind ? 'grab' : ''
      } else {
        paneEl.style.cursor = ''
      }
    }
    longLastPointerClientY = null
    setTimeout(() => {
      longSuppressChartClick = false
    }, 0)
  }

  function onLongPriceLinePointerDownCapture(e) {
    const series = getCandleSeries()
    if (!showLongPosition.value || !series) return
    if (e.pointerType === 'mouse' && e.button !== 0) return
    const y = localYFromClient(e.clientY)
    if (y == null) return
    const kind = hitTestLongPriceLineKind(y)
    if (!kind) return
    longLastPointerClientY = e.clientY
    longSuppressChartClick = true
    longPositionDragActive = true
    longDragKind = kind
    const paneElGrab = getPaneElement()
    if (paneElGrab) paneElGrab.style.cursor = 'grabbing'
    try {
      e.preventDefault()
    } catch {
      /* ignore */
    }
    e.stopPropagation()
    detachLongDragWindowListeners()
    longDragWindowListenersOn = true
    window.addEventListener('pointermove', onLongDragWindowMove, true)
    window.addEventListener('pointerup', onLongDragWindowUp, true)
    window.addEventListener('pointercancel', onLongDragWindowUp, true)
  }

  function attachLongPriceLineDragListeners() {
    detachLongPriceLinePaneListener()
    longPaneDragEl = getPaneElement()
    if (longPaneDragEl) {
      longPaneDragEl.addEventListener('pointerdown', onLongPriceLinePointerDownCapture, true)
    }
  }

  function detachLongPriceLinePaneListener() {
    if (!longPaneDragEl) return
    longPaneDragEl.removeEventListener('pointerdown', onLongPriceLinePointerDownCapture, true)
    longPaneDragEl = null
  }

  // ===== 统计与提示 =====
  const longPositionStats = computed(() => {
    const entry = parseNumStr(longEntryStr.value)
    const stop = parseNumStr(longStopStr.value)
    const tp = parseNumStr(longTakeProfitStr.value)
    if (!Number.isFinite(entry)) return null
    const risk = Number.isFinite(stop) ? entry - stop : NaN
    const reward = Number.isFinite(tp) ? tp - entry : NaN
    const rr = Number.isFinite(risk) && risk > 0 && Number.isFinite(reward) ? reward / risk : NaN
    return {
      riskPts: risk,
      rewardPts: reward,
      riskRr: rr,
      riskPct: Number.isFinite(risk) && entry !== 0 ? (risk / entry) * 100 : NaN,
      rewardPct: Number.isFinite(reward) && entry !== 0 ? (reward / entry) * 100 : NaN,
    }
  })

  const longPositionHint = computed(() => {
    if (!showLongPosition.value) return ''
    const entry = parseNumStr(longEntryStr.value)
    if (!Number.isFinite(entry)) {
      return '输入开仓价后显示线；止损低于开仓、止盈高于开仓为典型多单'
    }
    const s = longPositionStats.value
    if (!s) return ''
    const parts = []
    const d = priceDecimalsFor(entry)
    if (Number.isFinite(s.riskPts)) parts.push(`风险幅度 ${s.riskPts.toFixed(d)}`)
    if (Number.isFinite(s.rewardPts)) parts.push(`目标幅度 ${s.rewardPts.toFixed(d)}`)
    if (Number.isFinite(s.riskRr) && s.riskRr > 0) parts.push(`盈亏比 1 : ${s.riskRr.toFixed(2)}`)
    parts.push('单击线条可拖动改价')
    return parts.join(' · ')
  })

  // ===== 快捷设价与点击取价 =====
  function cancelLongFocusBlurTimer() {
    if (longFocusBlurTimer != null) {
      clearTimeout(longFocusBlurTimer)
      longFocusBlurTimer = null
    }
  }

  function onLongPriceInputFocus(kind) {
    cancelLongFocusBlurTimer()
    longFocusedPriceField.value = kind
  }

  function onLongPriceInputBlur() {
    cancelLongFocusBlurTimer()
    longFocusBlurTimer = setTimeout(() => {
      longFocusBlurTimer = null
      longFocusedPriceField.value = null
    }, LONG_FOCUS_BLUR_CLEAR_MS)
  }

  function clearLongFocusedPriceField() {
    cancelLongFocusBlurTimer()
    longFocusedPriceField.value = null
  }

  function applyLongPriceFromChartByField(kind, price) {
    if (!Number.isFinite(price)) return
    const s = price.toFixed(priceDecimalsFor(price))
    showLongPosition.value = true
    if (kind === 'entry') longEntryStr.value = s
    else if (kind === 'stop') longStopStr.value = s
    else if (kind === 'takeProfit') longTakeProfitStr.value = s
    clearLongFocusedPriceField()
    syncLongPositionPriceLines()
  }

  function toggleLongClickPick() {
    longClickPickEnabled.value = !longClickPickEnabled.value
    if (longClickPickEnabled.value) {
      showLongPosition.value = true
      longClickNextField.value = 'entry'
    }
    syncLongPositionPriceLines()
  }

  function resetLongClickSequence() {
    longClickNextField.value = 'entry'
  }

  function applyLongClickPrice(price) {
    if (!Number.isFinite(price)) return
    const s = price.toFixed(priceDecimalsFor(price))
    const step = longClickNextField.value
    if (step === 'entry') {
      longEntryStr.value = s
      longClickNextField.value = 'stop'
    } else if (step === 'stop') {
      longStopStr.value = s
      longClickNextField.value = 'takeProfit'
    } else {
      longTakeProfitStr.value = s
      longClickNextField.value = 'entry'
    }
    syncLongPositionPriceLines()
  }

  function fillLongEntryFromLatestClose() {
    const r = getLatestRawRow?.()
    if (!r) return
    const c = parseNumStr(r.close)
    if (!Number.isFinite(c)) return
    longEntryStr.value = c.toFixed(priceDecimalsFor(c))
    showLongPosition.value = true
    syncLongPositionPriceLines()
  }

  const longClickNextLabel = computed(() => {
    const m = { entry: '开仓价', stop: '止损价', takeProfit: '止盈价' }
    return m[longClickNextField.value] || '开仓价'
  })

  const longFocusChartHint = computed(() => {
    const k = longFocusedPriceField.value
    if (!k) return ''
    const m = { entry: '开仓', stop: '止损', takeProfit: '止盈' }
    return `已选「${m[k] || ''}」：请在 K 线主图（非成交量）点击纵轴位置写入价格`
  })

  function toggleLongPosition() {
    showLongPosition.value = !showLongPosition.value
    if (!showLongPosition.value) {
      longClickPickEnabled.value = false
      clearLongFocusedPriceField()
      clearLongPriceLinePaneCursor()
    }
    syncLongPositionPriceLines()
  }

  /** 在主图 clickHandler 中调用，处理取价逻辑 */
  function handleLongChartClick(param) {
    const series = getCandleSeries()
    if (longSuppressChartClick || !series || !param.point) return false
    if (param.paneIndex != null && param.paneIndex !== 0) return false
    if (param.hoveredSeries && param.hoveredSeries !== series) return false
    const raw = series.coordinateToPrice(param.point.y)
    const price = raw == null ? NaN : Number(raw)
    if (!Number.isFinite(price)) return false

    const focusKind = longFocusedPriceField.value
    if (focusKind === 'entry' || focusKind === 'stop' || focusKind === 'takeProfit') {
      applyLongPriceFromChartByField(focusKind, price)
      return true
    }
    if (!longClickPickEnabled.value || !showLongPosition.value) return false
    applyLongClickPrice(price)
    return true
  }

  function cleanupLongPositionOnDestroy() {
    cancelLongFocusBlurTimer()
    detachLongDragWindowListeners()
    detachLongPriceLinePaneListener()
    longPositionDragActive = false
    longDragKind = null
    longSuppressChartClick = false
    clearLongPositionPriceLines()
  }

  watch([showLongPosition, longEntryStr, longStopStr, longTakeProfitStr, longCostStr], () => {
    if (longPositionDragActive) return
    syncLongPositionPriceLines()
  })

  watch(showLongPosition, (newVal) => {
    if (newVal && getCandleSeries()) {
      nextTick(() => syncLongPositionPriceLines())
    }
  })

  return {
    showLongPosition,
    longEntryStr,
    longStopStr,
    longTakeProfitStr,
    longCostStr,
    longClickPickEnabled,
    longClickNextField,
    longFocusedPriceField,
    longPositionStats,
    longPositionHint,
    longClickNextLabel,
    longFocusChartHint,
    isLongPositionDragActive: () => longPositionDragActive,
    syncLongPositionPriceLines,
    clearLongPositionPriceLines,
    refreshLongPriceLineCursorFromCrosshair,
    clearLongPriceLinePaneCursor,
    attachLongPriceLineDragListeners,
    toggleLongPosition,
    toggleLongClickPick,
    resetLongClickSequence,
    fillLongEntryFromLatestClose,
    onLongPriceInputFocus,
    onLongPriceInputBlur,
    handleLongChartClick,
    cleanupLongPositionOnDestroy,
  }
}