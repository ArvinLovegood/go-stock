// Weis 波浪 / 背驰 / SATS（从 calc.ts 拆分，公共 API 由上层 calc.ts 统一 re-export）
import { smaValues, atrValues } from './core'

/**
 * Weis Wave 威斯波浪（按 ZigZag 波段累积量能）
 * 每个 ZigZag 波段内成交量累加成一根柱：
 * - 上涨波段柱为红（多头推力），下跌波段柱为绿（空头推力）
 * - 柱高 = 波段总成交量（放量推动 vs 缩量调整一目了然）
 * - 波段内逐根累积（非一次到位），柱随波段推进实时生长
 * 配合价格波段：价升量增=健康推动，价升量缩=背离警告。
 * @param {number[]} vols 成交量
 * @param {{zigzag:number[],directions:number[]}} zz zigzagValues 输出
 * @returns {{wave:number[], colors:number[]}} wave=每根K的当前波段累积量（null=无波段），colors=+1/-1 方向
 */
export function weisWaveValues(vols, zz) {
  const len = vols.length
  const wave = new Array(len).fill(null)
  const colors = new Array(len).fill(0)
  if (len === 0 || !zz || !zz.zigzag) return { wave, colors }
  // 找出所有 zigzag 锚点（按索引升序）
  const anchors = []
  for (let i = 0; i < len; i++) {
    if (zz.zigzag[i] != null) anchors.push(i)
  }
  if (anchors.length === 0) return { wave, colors }
  // 波段 = 从上一个锚点的下一根到当前锚点（含）；首段从数据起点到第一个锚点
  // 相邻波段不重叠，否则锚点 K 的量会被重复计入，且下一段会把上一段末柱的累计值覆盖掉
  const segments = []
  let prev = -1
  for (const a of anchors) {
    segments.push({ from: prev + 1, to: a, dir: zz.directions[a] || 0 })
    prev = a
  }
  if (prev < len - 1) {
    // 尾部未完成波段（延续最后一个方向）
    segments.push({ from: prev + 1, to: len - 1, dir: segments.length > 0 ? segments[segments.length - 1].dir * -1 : 0 })
  }
  for (const seg of segments) {
    let acc = 0
    for (let i = seg.from; i <= seg.to; i++) {
      const v = Number.isFinite(vols[i]) ? vols[i] : 0
      acc += v
      wave[i] = acc
      colors[i] = seg.dir
    }
  }
  return { wave, colors }
}

/**
 * 自动背离检测（价格 pivot vs 指标值）
 * 经典 TradingView Divergence Indicator 的通用化实现：
 * - 用左滞后/右滞后 pivot 检测价格摆动高低点（pivotLen 默认 5：两侧各 5 根确认）
 * - 顶背离：价格高点抬高、指标值降低 → 红色标记（Regular Bearish）
 * - 底背离：价格低点降低、指标值抬高 → 绿色标记（Regular Bullish）
 * - 检测窗口：同一方向相邻两个 pivot 之间（间隔不超过 maxRange 根，默认 60，防止跨周期误配）
 * - 返回连线的两个端点（价格坐标 + 指标坐标），由 primitive 在主图画价格连线，副图画指标连线
 * @param {number[]} prices 价格序列（通常 closes）
 * @param {number[]} indicator 指标序列（RSI/MACD DIF 等，与 prices 等长）
 * @param {{pivotLen?:number, maxRange?:number}} opts
 * @returns {{bearish:{i1:number,i2:number,p1:number,p2:number,v1:number,v2:number}[], bullish:同结构[]}}
 */
export function divergenceValues(prices, indicator, { pivotLen = 5, maxRange = 60 } = {}) {
  const len = prices.length
  const bearish = []
  const bullish = []
  if (len < pivotLen * 2 + 2) return { bearish, bullish }

  // pivot 检测：i 为 pivot 需左右各 pivotLen 根都更低（高点）或更高（低点）
  const pivotsHigh = []
  const pivotsLow = []
  for (let i = pivotLen; i < len - pivotLen; i++) {
    if (indicator[i] == null) continue
    let isHigh = true
    let isLow = true
    for (let j = 1; j <= pivotLen; j++) {
      if (prices[i] <= prices[i - j] || prices[i] <= prices[i + j]) isHigh = false
      if (prices[i] >= prices[i - j] || prices[i] >= prices[i + j]) isLow = false
      if (!isHigh && !isLow) break
    }
    if (isHigh) pivotsHigh.push(i)
    if (isLow) pivotsLow.push(i)
  }

  // 顶背离：相邻两个价格高点 pivot，价格抬高 + 指标降低
  for (let a = 0; a < pivotsHigh.length; a++) {
    for (let b = a + 1; b < pivotsHigh.length; b++) {
      const i1 = pivotsHigh[a]
      const i2 = pivotsHigh[b]
      if (i2 - i1 > maxRange) break
      if (indicator[i1] == null || indicator[i2] == null) continue
      if (prices[i2] > prices[i1] && indicator[i2] < indicator[i1]) {
        bearish.push({ i1, i2, p1: prices[i1], p2: prices[i2], v1: indicator[i1], v2: indicator[i2] })
        break // 每个 pivot 只配最近的下一个满足者，避免连环连线
      }
    }
  }
  // 底背离：相邻两个价格低点 pivot，价格降低 + 指标抬高
  for (let a = 0; a < pivotsLow.length; a++) {
    for (let b = a + 1; b < pivotsLow.length; b++) {
      const i1 = pivotsLow[a]
      const i2 = pivotsLow[b]
      if (i2 - i1 > maxRange) break
      if (indicator[i1] == null || indicator[i2] == null) continue
      if (prices[i2] < prices[i1] && indicator[i2] > indicator[i1]) {
        bullish.push({ i1, i2, p1: prices[i1], p2: prices[i2], v1: indicator[i1], v2: indicator[i2] })
        break
      }
    }
  }
  return { bearish, bullish }
}


export function satsValues(highs, lows, closes, vols, {
  atrLen = 14,
  baseMult = 2.0,
  erLen = 20,
  adaptStrength = 0.5,
  atrBaselineLen = 100,
  useAdaptive = true,
  useTqi = true,
  qualityStrength = 0.4,
  qualityCurve = 1.5,
  smoothMult = true,
  useAsymBands = true,
  asymStrength = 0.5,
  useEffAtr = true,
  useCharFlip = true,
  charFlipMinAge = 5,
  charFlipHigh = 0.55,
  charFlipLow = 0.25,
  tqiWeightEr = 0.35,
  tqiWeightVol = 0.20,
  tqiWeightStruct = 0.25,
  tqiWeightMom = 0.20,
  tqiStructLen = 20,
  tqiMomLen = 10,
  volLen = 20,
  multSmoothAlpha = 0.15,
} = {}) {
  const len = closes.length
  const rawAtr = atrValues(highs, lows, closes, atrLen)
  const atrBase = smaValues(rawAtr, atrBaselineLen)
  const outStLine = new Array(len).fill(null)
  const outUpper = new Array(len).fill(null)
  const outLower = new Array(len).fill(null)
  const outDirection = new Array(len).fill(0)
  const outTqi = new Array(len).fill(0)
  let prevLowerBand = null
  let prevUpperBand = null
  let prevDir = 0
  let prevActiveMultSm = null
  let prevPassiveMultSm = null
  let trendStartBar = 0
  const tqiWeightSum = tqiWeightEr + tqiWeightVol + tqiWeightStruct + tqiWeightMom
  const tqiWeightDenom = tqiWeightSum > 0 ? tqiWeightSum : 1
  for (let i = 0; i < len; i++) {
    if (rawAtr[i] == null || atrBase[i] == null) continue
    const atrVal = rawAtr[i]
    const volRatio = atrBase[i] !== 0 ? atrVal / atrBase[i] : 1
    let erValue = 0
    if (i >= erLen) {
      const change = Math.abs(closes[i] - closes[i - erLen])
      let volatility = 0
      for (let j = 0; j < erLen; j++) {
        volatility += Math.abs(closes[i - j] - closes[i - j - 1])
      }
      erValue = volatility !== 0 ? change / volatility : 0
    }
    const effAtr = useEffAtr ? atrVal * (0.5 + 0.5 * erValue) : atrVal
    const tqiEr = Math.max(0, Math.min(1, erValue))
    let tqiVol = 0.5
    if (vols[i] > 0 && i >= volLen) {
      let vMean = 0
      for (let j = 0; j < volLen; j++) vMean += vols[i - j]
      vMean /= volLen
      let vStdSq = 0
      for (let j = 0; j < volLen; j++) {
        const d = vols[i - j] - vMean
        vStdSq += d * d
      }
      const vStd = Math.sqrt(vStdSq / volLen)
      const volZ = vStd !== 0 ? (vols[i] - vMean) / vStd : 0
      const t = Math.max(0, Math.min(1, (volZ - (-1)) / (2 - (-1))))
      tqiVol = t
    } else {
      const t = Math.max(0, Math.min(1, (volRatio - 0.6) / (1.8 - 0.6)))
      tqiVol = t
    }
    let tqiStruct = 0
    if (i >= tqiStructLen) {
      let structHi = -Infinity
      let structLo = Infinity
      for (let j = 0; j < tqiStructLen; j++) {
        structHi = Math.max(structHi, highs[i - j])
        structLo = Math.min(structLo, lows[i - j])
      }
      const structRange = structHi - structLo
      const pricePos = structRange !== 0 ? (closes[i] - structLo) / structRange : 0.5
      tqiStruct = Math.max(0, Math.min(1, Math.abs(pricePos - 0.5) * 2))
    }
    let tqiMom = 0
    if (i >= tqiMomLen) {
      const windowChange = closes[i] - closes[i - tqiMomLen]
      let alignedBars = 0
      for (let j = 0; j < tqiMomLen; j++) {
        const barChange = closes[i - j] - closes[i - j - 1]
        if ((windowChange > 0 && barChange > 0) || (windowChange < 0 && barChange < 0)) {
          alignedBars++
        }
      }
      tqiMom = alignedBars / tqiMomLen
    }
    const tqiRaw = useTqi
      ? (tqiEr * tqiWeightEr + tqiVol * tqiWeightVol + tqiStruct * tqiWeightStruct + tqiMom * tqiWeightMom) / tqiWeightDenom
      : 0.5
    const tqi = Math.max(0, Math.min(1, tqiRaw))
    outTqi[i] = tqi
    const legacyAdaptFactor = useAdaptive ? (1 + adaptStrength * (0.5 - erValue)) : 1
    const qualityDeviation = useTqi ? Math.pow(1 - tqi, qualityCurve) : 0.5
    const tqiMult = 1 - qualityStrength + qualityStrength * (0.6 + 0.8 * qualityDeviation)
    const symMult = baseMult * legacyAdaptFactor * tqiMult
    let activeMultRaw = symMult
    let passiveMultRaw = symMult
    if (useTqi && useAsymBands) {
      const asymTighten = 1 - asymStrength * tqi * 0.3
      const asymWiden = 1 + asymStrength * tqi * 0.4
      activeMultRaw = symMult * asymTighten
      passiveMultRaw = symMult * asymWiden
    }
    const activeMultSm = prevActiveMultSm == null
      ? activeMultRaw
      : (smoothMult ? prevActiveMultSm * (1 - multSmoothAlpha) + activeMultRaw * multSmoothAlpha : activeMultRaw)
    const passiveMultSm = prevPassiveMultSm == null
      ? passiveMultRaw
      : (smoothMult ? prevPassiveMultSm * (1 - multSmoothAlpha) + passiveMultRaw * multSmoothAlpha : passiveMultRaw)
    prevActiveMultSm = activeMultSm
    prevPassiveMultSm = passiveMultSm
    const activeMult = activeMultSm
    const passiveMult = passiveMultSm
    const curPrevDir = prevDir === 0 ? 1 : prevDir
    const lowerMult = curPrevDir === 1 ? activeMult : passiveMult
    const upperMult = curPrevDir === 1 ? passiveMult : activeMult
    const hl2 = (highs[i] + lows[i]) / 2
    const lowerBandRaw = hl2 - lowerMult * effAtr
    const upperBandRaw = hl2 + upperMult * effAtr
    let lowerBand = prevLowerBand == null
      ? lowerBandRaw
      : (closes[i - 1] > prevLowerBand ? Math.max(lowerBandRaw, prevLowerBand) : lowerBandRaw)
    let upperBand = prevUpperBand == null
      ? upperBandRaw
      : (closes[i - 1] < prevUpperBand ? Math.min(upperBandRaw, prevUpperBand) : upperBandRaw)
    const priceFlipUp = prevDir === -1 && prevUpperBand != null && closes[i] > prevUpperBand
    const priceFlipDown = prevDir === 1 && prevLowerBand != null && closes[i] < prevLowerBand
    const trendAge = i - trendStartBar
    const prevTqi = i > 0 ? outTqi[i - 1] : 0.5
    const charFlipCondBase = useCharFlip && useTqi && prevTqi > charFlipHigh && tqi < charFlipLow && trendAge >= charFlipMinAge
    const charFlipDown = charFlipCondBase && curPrevDir === 1 && i > 0 && closes[i] < closes[i - 1]
    const charFlipUp = charFlipCondBase && curPrevDir === -1 && i > 0 && closes[i] > closes[i - 1]
    const finalFlipUp = priceFlipUp || charFlipUp
    const finalFlipDown = priceFlipDown || charFlipDown
    let dir = prevDir === 0 ? 1 : (finalFlipUp ? 1 : (finalFlipDown ? -1 : curPrevDir))
    if (dir !== curPrevDir) trendStartBar = i
    prevLowerBand = lowerBand
    prevUpperBand = upperBand
    prevDir = dir
    outStLine[i] = dir === 1 ? lowerBand : upperBand
    outUpper[i] = upperBand
    outLower[i] = lowerBand
    outDirection[i] = dir
  }
  return { stLine: outStLine, upper: outUpper, lower: outLower, direction: outDirection, tqi: outTqi }
}
