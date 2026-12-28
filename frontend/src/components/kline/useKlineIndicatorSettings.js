import { computed, reactive, ref, watch } from 'vue'
import { BUY_SELL_SCORE_OPTIONS, INTERVALS } from './constants'

/**
 * K 线指标开关与本地持久化。
 * 开关 ref 仍由调用方解构后传给 primitive / 指标同步，避免主图再堆一长串声明。
 */
export function useKlineIndicatorSettings({ activeKlt }) {
  const showMA = ref(false)
  const showBOLL = ref(false)
  const showOBV = ref(false)
  const showMACD = ref(false)
  const showKDJ = ref(false)
  const showRSI = ref(false)
  const showATR = ref(false)
  const showVWAP = ref(false)
  const showMFI = ref(false)
  const showKAMA = ref(false)
  const showKeltner = ref(false)
  const showSupertrend = ref(false)
  const showEMA = ref(false)
  const showIchimoku = ref(false)
  const showCCI = ref(false)
  const showTTMSqueeze = ref(false)
  const showSAR = ref(false)
  const showDonchian = ref(false)
  const showADX = ref(false)
  const showWilliamsR = ref(false)
  const showStochRSI = ref(false)
  const showCMF = ref(false)
  const showAroon = ref(false)
  const showCMO = ref(false)
  const showForceIndex = ref(false)
  const showPivot = ref(false)
  const showDEMA = ref(false)
  const showZigZag = ref(false)
  const showSATS = ref(false)
  const showAvgAmp = ref(false)
  const showAlligator = ref(false)
  const showAO = ref(false)
  const showHullMA = ref(false)
  const showAD = ref(false)
  const showTRIX = ref(false)
  const showTRIXSlope = ref(false)
  const showROC = ref(false)
  const showFractal = ref(false)
  const showCHOP = ref(false)
  const showElderRay = ref(false)
  const showChaikinOsc = ref(false)
  const showVWAPBands = ref(false)
  const showMassIndex = ref(false)
  const showUlcerIndex = ref(false)
  const showCoppock = ref(false)
  const showTEMA = ref(false)
  const showTEMASlope = ref(false)
  const showSMI = ref(false)
  const showSignalRatio = ref(false)
  const showSMC = ref(false)
  // SMC 参数：内部/摆动结构长度、EQ 容差、信号门槛、显示项与提示音（可调并持久化）
  const smcParams = reactive({
    internalLen: 5,
    swingLen: 50,
    eqAtrMult: 0.15,
    minScore: 60,
    showInternal: true,
    showSignals: true,
    htf: true,
    alertSound: true,
  })
  const showFVG = ref(false)
  const showBias = ref(false)
  const showCandlePatterns = ref(false)
  const showFalseBreak = ref(false)
  const showRsiSwing = ref(false)
  const showExhaustion = ref(false)
  const showDoubleReversal = ref(false)
  const showRS = ref(false)
  const showChipProfit = ref(false)
  const showMtfScore = ref(false)
  const showChip = ref(false)
  const showVolumeProfile = ref(false)
  const showTDSequential = ref(false)
  const showBBI = ref(false)
  const showLimitLines = ref(false)
  const showDivergence = ref(false)
  const divergenceSource = ref('rsi')
  const showWeisWave = ref(false)
  const showBuySell = ref(false)
  const buySellAlertSound = ref(true)
  const buySellMinScore = ref(6)
  const buySellScoreLabel = computed(
    () => BUY_SELL_SCORE_OPTIONS.find(o => o.value === buySellMinScore.value)?.label || '标准',
  )
  const showTemaTurn = ref(false)
  const temaTurnAlertSound = ref(true)
  const showHullTurn = ref(false)
  const hullTurnAlertSound = ref(true)
  const showSessionVwap = ref(false)
  const showAnchoredVwap = ref(false)
  const showVolMa = ref(false)
  const showTurnover = ref(false)
  const showOpenRange = ref(false)
  const showAutoFib = ref(false)
  const showBollStats = ref(false)
  const showNatr = ref(false)
  const showGaps = ref(false)
  const showFisher = ref(false)
  const showWaveTrend = ref(false)
  const showChandelier = ref(false)
  const showSSL = ref(false)
  const showVixFix = ref(false)
  const showQQE = ref(false)
  const showSrChannel = ref(false)
  const showLiquidity = ref(false)
  const showFunding = ref(false)
  const showOpenInterest = ref(false)

  const PERSIST_KEY = 'kline-indicator-settings'
  const PERSISTED_INDICATOR_REFS = [
    showMA, showBOLL, showOBV, showMACD, showKDJ, showRSI, showATR, showVWAP,
    showMFI, showKAMA, showKeltner, showSupertrend, showEMA, showIchimoku,
    showCCI, showTTMSqueeze, showSAR, showDonchian, showADX, showWilliamsR,
    showStochRSI, showCMF, showAroon, showCMO, showForceIndex, showPivot,
    showDEMA, showZigZag, showSATS, showAvgAmp, showAlligator, showAO,
    showHullMA, showAD, showTRIX, showTRIXSlope, showROC, showFractal,
    showCHOP, showElderRay, showChaikinOsc, showVWAPBands, showMassIndex,
    showUlcerIndex, showCoppock, showTEMA, showTEMASlope, showSMI, showSignalRatio, showSMC,
    showFVG, showBias, showCandlePatterns, showRS, showChipProfit, showMtfScore,
    showChip, showVolumeProfile, showTDSequential, showBBI, showLimitLines,
    showDivergence, showWeisWave, showBuySell, showTemaTurn, buySellAlertSound, temaTurnAlertSound,
    showHullTurn, hullTurnAlertSound,
    showFalseBreak, showRsiSwing, showExhaustion, showDoubleReversal,
    showSessionVwap, showAnchoredVwap, showVolMa, showTurnover, showOpenRange, showAutoFib,
    showBollStats, showNatr, showGaps, showFisher, showWaveTrend, showChandelier,
    showSSL, showVixFix, showQQE, showSrChannel, showLiquidity, showFunding, showOpenInterest,
  ]
  const PERSISTED_INDICATOR_KEYS = [
    'showMA', 'showBOLL', 'showOBV', 'showMACD', 'showKDJ', 'showRSI', 'showATR', 'showVWAP',
    'showMFI', 'showKAMA', 'showKeltner', 'showSupertrend', 'showEMA', 'showIchimoku',
    'showCCI', 'showTTMSqueeze', 'showSAR', 'showDonchian', 'showADX', 'showWilliamsR',
    'showStochRSI', 'showCMF', 'showAroon', 'showCMO', 'showForceIndex', 'showPivot',
    'showDEMA', 'showZigZag', 'showSATS', 'showAvgAmp', 'showAlligator', 'showAO',
    'showHullMA', 'showAD', 'showTRIX', 'showTRIXSlope', 'showROC', 'showFractal',
    'showCHOP', 'showElderRay', 'showChaikinOsc', 'showVWAPBands', 'showMassIndex',
    'showUlcerIndex', 'showCoppock', 'showTEMA', 'showTEMASlope', 'showSMI', 'showSignalRatio', 'showSMC',
    'showFVG', 'showBias', 'showCandlePatterns', 'showRS', 'showChipProfit', 'showMtfScore',
    'showChip', 'showVolumeProfile', 'showTDSequential', 'showBBI', 'showLimitLines',
    'showDivergence', 'showWeisWave', 'showBuySell', 'showTemaTurn', 'buySellAlertSound', 'temaTurnAlertSound',
    'showHullTurn', 'hullTurnAlertSound',
    'showFalseBreak', 'showRsiSwing', 'showExhaustion', 'showDoubleReversal',
    'showSessionVwap', 'showAnchoredVwap', 'showVolMa', 'showTurnover', 'showOpenRange', 'showAutoFib',
    'showBollStats', 'showNatr', 'showGaps', 'showFisher', 'showWaveTrend', 'showChandelier',
    'showSSL', 'showVixFix', 'showQQE', 'showSrChannel', 'showLiquidity', 'showFunding', 'showOpenInterest',
  ]
  const PERSISTED_KLT_SET = new Set(INTERVALS.map(it => it.klt))

  function loadIndicatorSettings() {
    try {
      const raw = localStorage.getItem(PERSIST_KEY)
      if (!raw) return
      const data = JSON.parse(raw) || {}
      PERSISTED_INDICATOR_KEYS.forEach((key, i) => {
        if (typeof data[key] === 'boolean') PERSISTED_INDICATOR_REFS[i].value = data[key]
      })
      if (typeof data.activeKlt === 'string' && PERSISTED_KLT_SET.has(data.activeKlt)) {
        activeKlt.value = data.activeKlt
      }
      if (typeof data.divergenceSource === 'string' && ['rsi', 'macd', 'kdj'].includes(data.divergenceSource)) {
        divergenceSource.value = data.divergenceSource
      }
      if (BUY_SELL_SCORE_OPTIONS.some(o => o.value === data.buySellMinScore)) {
        buySellMinScore.value = data.buySellMinScore
      } else if (data.buySellEqw !== true && [2, 3, 4].includes(data.buySellMinScore)) {
        const migrated = data.buySellMinScore + 1
        if (BUY_SELL_SCORE_OPTIONS.some(o => o.value === migrated)) buySellMinScore.value = migrated
      }
      if (data.smcParams && typeof data.smcParams === 'object') {
        const sp = data.smcParams
        const clampInt = (v, min, max, dft) => {
          const n = Number(v)
          return Number.isFinite(n) ? Math.max(min, Math.min(max, Math.round(n))) : dft
        }
        smcParams.internalLen = clampInt(sp.internalLen, 2, 30, 5)
        smcParams.swingLen = clampInt(sp.swingLen, 5, 120, 50)
        const eqMult = Number(sp.eqAtrMult)
        smcParams.eqAtrMult = Number.isFinite(eqMult) ? Math.max(0.03, Math.min(0.6, eqMult)) : 0.15
        smcParams.minScore = clampInt(sp.minScore, 40, 90, 60)
        if (typeof sp.showInternal === 'boolean') smcParams.showInternal = sp.showInternal
        if (typeof sp.showSignals === 'boolean') smcParams.showSignals = sp.showSignals
        if (typeof sp.htf === 'boolean') smcParams.htf = sp.htf
        if (typeof sp.alertSound === 'boolean') smcParams.alertSound = sp.alertSound
      }
    } catch {}
  }

  let persistTimer = null
  function persistIndicatorSettings() {
    if (persistTimer) clearTimeout(persistTimer)
    persistTimer = setTimeout(() => {
      persistTimer = null
      try {
        const data = { activeKlt: activeKlt.value, divergenceSource: divergenceSource.value, buySellMinScore: buySellMinScore.value, buySellEqw: true, smcParams: { ...smcParams } }
        PERSISTED_INDICATOR_KEYS.forEach((key, i) => {
          data[key] = PERSISTED_INDICATOR_REFS[i].value
        })
        localStorage.setItem(PERSIST_KEY, JSON.stringify(data))
      } catch {}
    }, 200)
  }

  loadIndicatorSettings()
  watch(
    [...PERSISTED_INDICATOR_REFS, activeKlt, divergenceSource, buySellMinScore, smcParams],
    () => persistIndicatorSettings(),
    { deep: true },
  )

  return {
    showMA, showBOLL, showOBV, showMACD, showKDJ, showRSI, showATR, showVWAP,
    showMFI, showKAMA, showKeltner, showSupertrend, showEMA, showIchimoku,
    showCCI, showTTMSqueeze, showSAR, showDonchian, showADX, showWilliamsR,
    showStochRSI, showCMF, showAroon, showCMO, showForceIndex, showPivot,
    showDEMA, showZigZag, showSATS, showAvgAmp, showAlligator, showAO,
    showHullMA, showAD, showTRIX, showTRIXSlope, showROC, showFractal,
    showCHOP, showElderRay, showChaikinOsc, showVWAPBands, showMassIndex,
    showUlcerIndex, showCoppock, showTEMA, showTEMASlope, showSMI, showSignalRatio, showSMC, smcParams,
    showFVG, showBias, showCandlePatterns, showFalseBreak, showRsiSwing, showExhaustion, showDoubleReversal,
    showRS, showChipProfit, showMtfScore, showChip, showVolumeProfile,
    showTDSequential, showBBI, showLimitLines, showDivergence, divergenceSource,
    showWeisWave, showBuySell, buySellAlertSound, buySellMinScore, buySellScoreLabel,
    showTemaTurn, temaTurnAlertSound,
    showHullTurn, hullTurnAlertSound,
    showSessionVwap, showAnchoredVwap, showVolMa, showTurnover, showOpenRange, showAutoFib,
    showBollStats, showNatr, showGaps, showFisher, showWaveTrend, showChandelier,
    showSSL, showVixFix, showQQE, showSrChannel, showLiquidity, showFunding, showOpenInterest,
  }
}
