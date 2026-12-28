import { computed, ref, watch } from 'vue'
import { MismatchDirection } from 'lightweight-charts'
import { createMeasurePrimitive } from './measurePrimitive'
import { createWavePrimitive } from './wavePrimitive'
import { computeVolumeProfile } from './volumeProfilePrimitive'
import { createDrawingHost, DRAWING_TOOLS } from './drawingManagerHost'
import { parseNumStr } from './format'
import { toChartTime } from './time'

const MEASURE_PROFILE_ROWS = 24

/**
 * 统一管理 K 线主图的三套交互绘图体系（互斥激活）：
 * 1. 测量框（含框内 VPVR 统计）
 * 2. 波浪理论（5 浪 / 3 浪预测 + 端点/中间点拖拽）
 * 3. 通用 13 种绘图工具（lightweight-charts-drawing）
 */
export function useKlineDrawing(deps) {
  const {
    getChart,
    getCandleSeries,
    getContainerEl,
    getMergedRawRows,
    getVolumeProfileBars,
    getPaneElement,
    getLastCrosshairPoint,
    isLongPositionDragActive,
    message,
  } = deps

  // ===== 测量框状态 =====
  const showMeasure = ref(false)
  const measureP1 = ref(null)
  const measureShapes = ref([])
  let measurePrimitive = null
  let measureKeydownHandler = null

  // ===== 波浪状态 =====
  const showWave = ref(false)
  const waveP0 = ref(null)
  const waveShapes = ref([])
  const waveMode = ref('impulse5')
  let wavePrimitive = null
  let waveKeydownHandler = null
  let waveDragActive = false
  let waveDragTarget = null
  let waveDragListenersOn = false
  let waveDragSuppressClick = false
  let wavePanePointerDownHandler = null

  // ===== 通用绘图插件状态 =====
  const drawingActiveTool = ref(null)
  const drawingTotalCount = ref(0)
  let drawingHost = null
  let drawingKeydownHandler = null

  // ===== 测量框 =====
  function ensureMeasurePrimitive() {
    const series = getCandleSeries()
    if (measurePrimitive || !series) return
    measurePrimitive = createMeasurePrimitive(series)
    if (measureShapes.value.length > 0) {
      measurePrimitive.setShapes(measureShapes.value)
    }
  }

  function clearMeasure() {
    measureP1.value = null
    if (measurePrimitive) measurePrimitive.clearCurrent()
  }

  function clearAllMeasure() {
    measureP1.value = null
    measureShapes.value = []
    if (measurePrimitive) measurePrimitive.clearAll()
  }

  function undoLastMeasureShape() {
    if (measureShapes.value.length === 0) return
    measureShapes.value.pop()
    if (measurePrimitive) measurePrimitive.removeLastShape()
  }

  function computeMeasureStats(p1, p2) {
    if (!p1 || !p2) return null
    const price1 = Number(p1.price)
    const price2 = Number(p2.price)
    if (!Number.isFinite(price1) || !Number.isFinite(price2) || price1 === 0) return null
    const diff = price2 - price1
    const pct = (diff / price1) * 100
    const lo = Math.min(p1.time, p2.time)
    const hi = Math.max(p1.time, p2.time)
    let barCount = 0
    let volSum = 0
    for (const r of getMergedRawRows()) {
      const ct = toChartTime(r.day)
      if (ct == null) continue
      if (ct >= lo && ct <= hi) {
        barCount++
        const v = parseNumStr(r.volume)
        if (Number.isFinite(v)) volSum += v
      }
    }
    let profile = null
    if (barCount > 0) {
      const bars = getVolumeProfileBars()
      if (bars && bars.times && bars.times.length > 0) {
        let i0 = 0
        let i1 = bars.times.length - 1
        let a = 0
        let b = bars.times.length - 1
        while (a <= b) {
          const mid = (a + b) >> 1
          if (bars.times[mid] < lo) a = mid + 1
          else { i0 = mid; b = mid - 1 }
        }
        a = i0
        b = bars.times.length - 1
        while (a <= b) {
          const mid = (a + b) >> 1
          if (bars.times[mid] > hi) b = mid - 1
          else { i1 = mid; a = mid + 1 }
        }
        if (i1 >= i0) {
          const prof = computeVolumeProfile(bars, i0, i1, MEASURE_PROFILE_ROWS, {
            lo: Math.min(price1, price2),
            hi: Math.max(price1, price2),
          })
          if (prof) {
            profile = {
              minLow: prof.minLow,
              bucketH: prof.bucketH,
              rowCount: MEASURE_PROFILE_ROWS,
              total: Array.from(prof.total),
              buy: Array.from(prof.buy),
              maxVol: prof.maxVol,
              pocPrice: prof.minLow + (prof.pocIdx + 0.5) * prof.bucketH,
              vah: prof.vah,
              val: prof.val,
              vaLo: prof.vaLo,
              vaHi: prof.vaHi,
            }
          }
        }
      }
    }
    return { diff, pct, barCount, volSum, profile }
  }

  function handleMeasureClick(param) {
    const series = getCandleSeries()
    if (!param.point || (param.paneIndex != null && param.paneIndex !== 0) || param.time === undefined) return
    const bar = param.seriesData?.get(series)
    const price = bar?.close == null ? NaN : Number(bar.close)
    if (!Number.isFinite(price)) return
    ensureMeasurePrimitive()
    if (!measurePrimitive) return

    if (!measureP1.value) {
      measureP1.value = { time: param.time, price }
      measurePrimitive.setP1({ time: param.time, price })
      measurePrimitive.setStats(null)
    } else {
      const finalP2 = { time: param.time, price }
      const stats = computeMeasureStats(measureP1.value, finalP2)
      const shape = { p1: measureP1.value, p2: finalP2, stats }
      measureShapes.value.push(shape)
      measurePrimitive.addShape(shape)
      measureP1.value = null
      measurePrimitive.clearCurrent()
    }
  }

  function updateMeasurePreview(param) {
    if (!showMeasure.value || !measureP1.value || !measurePrimitive) return
    const series = getCandleSeries()
    if (!param || !param.point || param.time === undefined) {
      measurePrimitive.setP2(null)
      return
    }
    const bar = param.seriesData?.get(series)
    const price = bar?.close == null ? NaN : Number(bar.close)
    if (!Number.isFinite(price)) return
    const previewP2 = { time: param.time, price }
    measurePrimitive.setP2(previewP2)
    measurePrimitive.setStats(computeMeasureStats(measureP1.value, previewP2))
  }

  function attachMeasureKeydown() {
    if (measureKeydownHandler) return
    measureKeydownHandler = (e) => {
      if (!showMeasure.value) return
      if (e.key === 'Escape') {
        if (measureP1.value) clearMeasure()
        else if (measureShapes.value.length > 0) undoLastMeasureShape()
        else toggleMeasure()
      } else if ((e.ctrlKey || e.metaKey) && (e.key === 'z' || e.key === 'Z')) {
        e.preventDefault()
        undoLastMeasureShape()
      }
    }
    window.addEventListener('keydown', measureKeydownHandler, true)
  }

  function detachMeasureKeydown() {
    if (!measureKeydownHandler) return
    window.removeEventListener('keydown', measureKeydownHandler, true)
    measureKeydownHandler = null
  }

  function toggleMeasure() {
    if (!showMeasure.value && drawingActiveTool.value) clearDrawingTool()
    if (!showMeasure.value && showWave.value) {
      showWave.value = false
      clearAllWave()
      detachWaveKeydown()
    }
    showMeasure.value = !showMeasure.value
    if (!showMeasure.value) {
      clearAllMeasure()
      detachMeasureKeydown()
    } else {
      ensureMeasurePrimitive()
      attachMeasureKeydown()
    }
  }

  // ===== 波浪理论 =====
  function ensureWavePrimitive() {
    const series = getCandleSeries()
    if (wavePrimitive || !series) return
    wavePrimitive = createWavePrimitive(series)
    wavePrimitive.setMode(waveMode.value)
    if (waveShapes.value.length > 0) {
      wavePrimitive.setShapes(waveShapes.value)
    }
  }

  function clearWave() {
    waveP0.value = null
    if (wavePrimitive) wavePrimitive.clearCurrent()
  }

  function clearAllWave() {
    if (waveDragActive) cancelWaveDrag()
    waveP0.value = null
    waveShapes.value = []
    if (wavePrimitive) wavePrimitive.clearAll()
  }

  function undoLastWaveShape() {
    if (waveShapes.value.length === 0) return
    waveShapes.value.pop()
    if (wavePrimitive) wavePrimitive.removeLastShape()
  }

  function handleWaveClick(param) {
    const series = getCandleSeries()
    if (!param.point || (param.paneIndex != null && param.paneIndex !== 0) || param.time === undefined) return
    const bar = param.seriesData?.get(series)
    const price = bar?.close == null ? NaN : Number(bar.close)
    if (!Number.isFinite(price)) return
    ensureWavePrimitive()
    if (!wavePrimitive) return

    if (!waveP0.value) {
      waveP0.value = { time: param.time, price }
      wavePrimitive.setP0({ time: param.time, price })
    } else {
      const finalP5 = { time: param.time, price }
      const shape = { p0: waveP0.value, p5: finalP5, mode: waveMode.value }
      waveShapes.value.push(shape)
      wavePrimitive.addShape(shape)
      waveP0.value = null
      wavePrimitive.clearCurrent()
    }
  }

  function updateWavePreview(param) {
    if (!showWave.value || !waveP0.value || !wavePrimitive) return
    const series = getCandleSeries()
    if (!param || !param.point || param.time === undefined) {
      wavePrimitive.setP5(null)
      return
    }
    const bar = param.seriesData?.get(series)
    const price = bar?.close == null ? NaN : Number(bar.close)
    if (!Number.isFinite(price)) return
    wavePrimitive.setP5({ time: param.time, price })
  }

  function attachWaveKeydown() {
    if (waveKeydownHandler) return
    waveKeydownHandler = (e) => {
      if (!showWave.value) return
      if (waveDragActive) {
        cancelWaveDrag()
        e.preventDefault()
        return
      }
      if (e.key === 'Escape') {
        if (waveP0.value) clearWave()
        else if (waveShapes.value.length > 0) undoLastWaveShape()
        else toggleWave()
      } else if ((e.ctrlKey || e.metaKey) && (e.key === 'z' || e.key === 'Z')) {
        e.preventDefault()
        undoLastWaveShape()
      }
    }
    window.addEventListener('keydown', waveKeydownHandler, true)
  }

  function detachWaveKeydown() {
    if (!waveKeydownHandler) return
    window.removeEventListener('keydown', waveKeydownHandler, true)
    waveKeydownHandler = null
  }

  function toggleWave() {
    if (!showWave.value && drawingActiveTool.value) clearDrawingTool()
    if (!showWave.value && showMeasure.value) {
      showMeasure.value = false
      clearAllMeasure()
      detachMeasureKeydown()
    }
    showWave.value = !showWave.value
    if (!showWave.value) {
      clearAllWave()
      detachWaveKeydown()
    } else {
      ensureWavePrimitive()
      attachWaveKeydown()
    }
  }

  function setWaveMode(v) {
    waveMode.value = v
    if (wavePrimitive) wavePrimitive.setMode(v)
  }

  // ===== 波浪点拖拽 =====
  function updateWaveShapePoint(shapeIndex, pointIdx, pt) {
    const shape = waveShapes.value[shapeIndex]
    if (!shape) return
    const mode = shape.mode || 'impulse5'
    const anchorIdx = mode === 'predict3' ? 3 : 5
    if (pointIdx === 0) {
      shape.p0 = pt
      shape.overrides = undefined
    } else if (pointIdx === anchorIdx) {
      shape.p5 = pt
      shape.overrides = undefined
    } else {
      shape.overrides ||= {}
      shape.overrides[pointIdx] = pt
    }
    if (wavePrimitive) wavePrimitive.updatePoint(shapeIndex, pointIdx, pt)
  }

  function onWaveDragWindowMove(e) {
    const chart = getChart()
    const series = getCandleSeries()
    if (!waveDragActive || !waveDragTarget || !chart || !series) return
    const paneEl = getPaneElement()
    if (!paneEl) return
    const r = paneEl.getBoundingClientRect()
    const localX = e.clientX - r.left
    const logical = chart.timeScale().coordinateToLogical(localX)
    if (logical == null) return
    const idx = Math.max(0, Math.round(logical))
    const bar = series.dataByIndex(idx, MismatchDirection.NearestLeft)
    if (!bar) return
    const price = Number(bar.close)
    if (!Number.isFinite(price)) return
    updateWaveShapePoint(waveDragTarget.shapeIndex, waveDragTarget.pointIdx, { time: bar.time, price })
  }

  function onWaveDragWindowUp() {
    waveDragActive = false
    waveDragTarget = null
    detachWaveDragWindowListeners()
    setTimeout(() => { waveDragSuppressClick = false }, 0)
    const paneEl = getPaneElement()
    if (paneEl) paneEl.style.cursor = ''
  }

  function attachWaveDragWindowListeners() {
    if (waveDragListenersOn) return
    waveDragListenersOn = true
    window.addEventListener('pointermove', onWaveDragWindowMove, true)
    window.addEventListener('pointerup', onWaveDragWindowUp, true)
    window.addEventListener('pointercancel', onWaveDragWindowUp, true)
  }

  function detachWaveDragWindowListeners() {
    if (!waveDragListenersOn) return
    waveDragListenersOn = false
    window.removeEventListener('pointermove', onWaveDragWindowMove, true)
    window.removeEventListener('pointerup', onWaveDragWindowUp, true)
    window.removeEventListener('pointercancel', onWaveDragWindowUp, true)
  }

  function cancelWaveDrag() {
    if (!waveDragActive) return
    waveDragActive = false
    waveDragTarget = null
    detachWaveDragWindowListeners()
    waveDragSuppressClick = false
    const paneEl = getPaneElement()
    if (paneEl) paneEl.style.cursor = ''
  }

  function onWavePanePointerDown(e) {
    if (drawingActiveTool.value || !showWave.value || !wavePrimitive) return
    if (e.pointerType === 'mouse' && e.button !== 0) return
    if (waveP0.value) return
    let mx
    let my
    const cachedPt = getLastCrosshairPoint?.()
    if (cachedPt) {
      mx = cachedPt.x
      my = cachedPt.y
    } else {
      const paneEl = getPaneElement()
      if (!paneEl) return
      const r = paneEl.getBoundingClientRect()
      mx = e.clientX - r.left
      my = e.clientY - r.top
    }
    const hit = wavePrimitive.hitTest(mx, my)
    if (!hit) return
    waveDragActive = true
    waveDragTarget = hit
    waveDragSuppressClick = true
    attachWaveDragWindowListeners()
    const paneEl = getPaneElement()
    if (paneEl) paneEl.style.cursor = 'grabbing'
    e.preventDefault()
  }

  function attachWavePanePointerDown() {
    const paneEl = getPaneElement()
    if (!paneEl || wavePanePointerDownHandler) return
    wavePanePointerDownHandler = onWavePanePointerDown
    paneEl.addEventListener('pointerdown', wavePanePointerDownHandler)
  }

  function detachWavePanePointerDown() {
    if (!wavePanePointerDownHandler) return
    const paneEl = getPaneElement()
    if (paneEl) paneEl.removeEventListener('pointerdown', wavePanePointerDownHandler)
    wavePanePointerDownHandler = null
  }

  function refreshWavePointCursor(param) {
    if (waveDragActive || isLongPositionDragActive?.()) return
    const paneEl = getPaneElement()
    if (!paneEl) return
    if (!showWave.value || !wavePrimitive || !param || param.point === undefined) return
    if (param.paneIndex != null && param.paneIndex !== 0) return
    const hit = wavePrimitive.hitTest(param.point.x, param.point.y)
    if (hit) paneEl.style.cursor = 'grab'
  }

  // ===== 通用 13 种绘图工具 =====
  function ensureDrawingHost() {
    const chart = getChart()
    const series = getCandleSeries()
    const container = getContainerEl()
    if (drawingHost || !chart || !series || !container) return
    drawingHost = createDrawingHost(
      { chart, series, container },
      {
        onProgress: ({ collected, required }) => {
          if (collected < required) {
            message.info(`已选 ${collected}/${required} 个锚点，还需点击 ${required - collected} 个`)
          }
        },
        onCreated: (info) => {
          // 多仓/空仓图示 3 个锚点依次为：开仓、止损、止盈 → 同步到 K 线手动价位线
          if (info?.type === 'long-position' || info?.type === 'short-position') {
            deps.onPositionDrawing?.(info)
          }
        },
      },
    )
    drawingHost.on('drawing:added', () => { drawingTotalCount.value = drawingHost.getDrawingsCount() })
    drawingHost.on('drawing:removed', () => { drawingTotalCount.value = drawingHost.getDrawingsCount() })
    drawingHost.on('drawing:cleared', () => { drawingTotalCount.value = 0 })
  }

  function setActiveDrawingTool(toolKey) {
    if (showMeasure.value) { showMeasure.value = false; clearAllMeasure(); detachMeasureKeydown() }
    if (showWave.value) { showWave.value = false; clearAllWave(); detachWaveKeydown() }
    if (drawingActiveTool.value === toolKey) {
      clearDrawingTool()
      return
    }
    ensureDrawingHost()
    if (!drawingHost) return
    drawingHost.setActiveTool(toolKey)
    drawingActiveTool.value = toolKey
    attachDrawingKeydown()
    const paneEl = getPaneElement()
    if (paneEl) paneEl.style.cursor = 'crosshair'
  }

  function clearDrawingTool() {
    if (drawingHost) drawingHost.cancelActive()
    drawingActiveTool.value = null
    detachDrawingKeydown()
    const paneEl = getPaneElement()
    if (paneEl) paneEl.style.cursor = ''
  }

  function undoLastDrawing() {
    if (drawingHost) drawingHost.undoLast()
  }

  function clearAllDrawings() {
    if (drawingHost) drawingHost.clearAll()
    drawingTotalCount.value = 0
  }

  function attachDrawingKeydown() {
    if (drawingKeydownHandler) return
    drawingKeydownHandler = (e) => {
      if (!drawingActiveTool.value) return
      if (e.key === 'Escape') {
        e.preventDefault()
        if (drawingHost && drawingHost.getDrawingsCount() > 0) {
          clearAllDrawings()
        } else {
          clearDrawingTool()
        }
      } else if ((e.ctrlKey || e.metaKey) && (e.key === 'z' || e.key === 'Z')) {
        e.preventDefault()
        undoLastDrawing()
      }
    }
    window.addEventListener('keydown', drawingKeydownHandler, true)
  }

  function detachDrawingKeydown() {
    if (!drawingKeydownHandler) return
    window.removeEventListener('keydown', drawingKeydownHandler, true)
    drawingKeydownHandler = null
  }

  const drawingToolOptions = computed(() => {
    const groups = []
    const groupMap = new Map()
    for (const t of DRAWING_TOOLS) {
      let g = groupMap.get(t.group)
      if (!g) {
        g = { label: t.group, key: `group-${t.group}`, children: [] }
        groupMap.set(t.group, g)
        groups.push(g)
      }
      g.children.push({ label: `${t.label}（${t.anchors}点）`, key: t.key })
    }
    return groups
  })

  const drawingActiveToolLabel = computed(() => {
    if (!drawingActiveTool.value) return '绘图'
    const t = DRAWING_TOOLS.find(d => d.key === drawingActiveTool.value)
    return t ? t.label : '绘图'
  })

  function onDrawingToolSelect(key) {
    if (key && key.startsWith('group-')) return
    setActiveDrawingTool(key)
  }

  // ===== 图表生命周期统一挂接/销毁 =====
  function handleChartCrosshairMove(param) {
    updateMeasurePreview(param)
    updateWavePreview(param)
  }

  function handleChartClick(param) {
    if (waveDragSuppressClick) {
      waveDragSuppressClick = false
      return true
    }
    if (showMeasure.value) {
      handleMeasureClick(param)
      return true
    }
    if (showWave.value) {
      handleWaveClick(param)
      return true
    }
    return false
  }

  watch(waveMode, (v) => {
    clearAllWave()
    if (wavePrimitive) wavePrimitive.setMode(v)
  })

  function cleanupOnChartDestroy() {
    const series = getCandleSeries()
    cancelWaveDrag()
    detachWavePanePointerDown()
    detachMeasureKeydown()
    detachWaveKeydown()
    detachDrawingKeydown()
    waveDragSuppressClick = false
    if (measurePrimitive && series) {
      try { series.detachPrimitive(measurePrimitive) } catch { /* ignore */ }
    }
    measurePrimitive = null
    if (wavePrimitive && series) {
      try { series.detachPrimitive(wavePrimitive) } catch { /* ignore */ }
    }
    wavePrimitive = null
    if (drawingHost) {
      try { drawingHost.destroy?.() } catch { /* ignore */ }
      drawingHost = null
    }
  }

  return {
    showMeasure,
    measureP1,
    measureShapes,
    ensureMeasurePrimitive,
    toggleMeasure,
    clearMeasure,
    clearAllMeasure,
    undoLastMeasureShape,
    showWave,
    waveP0,
    waveShapes,
    waveMode,
    setWaveMode,
    ensureWavePrimitive,
    toggleWave,
    clearWave,
    clearAllWave,
    undoLastWaveShape,
    attachWavePanePointerDown,
    refreshWavePointCursor,
    drawingActiveTool,
    drawingTotalCount,
    drawingToolOptions,
    drawingActiveToolLabel,
    onDrawingToolSelect,
    clearDrawingTool,
    undoLastDrawing,
    clearAllDrawings,
    handleChartCrosshairMove,
    handleChartClick,
    isWaveDragActive: () => waveDragActive,
    cleanupOnChartDestroy,
  }
}