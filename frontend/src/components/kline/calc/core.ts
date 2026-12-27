// 基础计算原语（SMA/EMA/WMA/BOLL/OBV/MACD/RSI/ATR/VWAP/线性回归，由 TA-Lib 计算）（从 calc.ts 拆分，公共 API 由上层 calc.ts 统一 re-export）
import { atr, bbands, ema, linearreg, linearregSlope, macd, obv, rsi, sma, typprice, vwma, wma } from 'ta-lib/js'
import { onPrice, taOutputs, taValid, taValues } from './talib'

export function smaValues(closes, period) {
  return onPrice(taValid(sma, closes, { timePeriod: period }), closes)
}


export function emaFinite(values, period) {
  return taValid(ema, values, { timePeriod: period })
}


export const emaLeadingNull = emaFinite


export function weightedMaValues(values, period) {
  return taValid(wma, values, { timePeriod: period })
}


export function bollingerBands(closes, period, mult) {
  const [upper, mid, lower] = taOutputs(['outUpperBand', 'outMiddleBand', 'outLowerBand'], bbands, closes,
    { timePeriod: period, nbDevUp: mult, nbDevDn: mult })
  return { upper: onPrice(upper, closes), mid: onPrice(mid, closes), lower: onPrice(lower, closes) }
}


export function obvValues(closes, vols) {
  return taValues(obv, closes, { volume: vols })
}


export function macdBundle(closes) {
  const [dif, dea, hist] = taOutputs(['outMacd', 'outMacdSignal', 'outMacdHist'], macd, closes,
    { fastPeriod: 12, slowPeriod: 26, signalPeriod: 9 })
  // 国内习惯：柱 = 2 × (DIF - DEA)
  return { dif, dea, hist: hist.map(v => (v == null ? null : 2 * v)) }
}


export function rsiBundle(closes, period = 14) {
  return taValues(rsi, closes, { timePeriod: period })
}


export function atrValues(highs, lows, closes, period = 14) {
  return taValues(atr, { high: highs, low: lows, close: closes }, { timePeriod: period })
}


export function typicalPrice(highs, lows, closes) {
  return taValues(typprice, { high: highs, low: lows, close: closes })
}


export function vwapValues(highs, lows, closes, vols, period = 20) {
  const tp = typicalPrice(highs, lows, closes)
  return onPrice(taValues(vwma, tp, { volume: vols }, { timePeriod: period }), closes)
}


// 最小二乘线性回归斜率：估算序列在 [i-period+1, i] 窗口内的局部趋势（单位：数值/根）。
// 相比「一阶差分再 EMA 平滑」更低噪声、更低滞后，作为 TEMA 速度/加速度的底层估计量。
export function linregSlope(values, period) {
  return taValid(linearregSlope, values, { timePeriod: Math.max(2, period) })
}

/** 线性回归在窗口末端的拟合值，对应 TradingView linreg(src, period, 0) */
export function linregValues(values, period) {
  return taValid(linearreg, values, { timePeriod: Math.max(2, period) })
}
