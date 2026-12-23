// 调用 TA-Lib 的公共部分（ta-lib/js 为纯 JS 版，不加载 WebAssembly）。
// 约定：输出与输入等长，没有值的位置为 null；数据不足或周期超出 TA-Lib 范围时全部为 null，不抛错。
import { donchian } from 'ta-lib/js'

/** 按 names 的顺序返回 TA-Lib 的多路输出 */
export function taOutputs(names, fn, input, ...rest) {
  const len = input.length ?? Object.values(input)[0].length
  let res = { begIdx: 0 }
  try {
    res = fn(input, ...rest)
  } catch (e) {
    if (e?.code !== 'TA_BAD_PARAM') throw e
  }
  return names.map(name => {
    const out = new Array(len).fill(null)
    res[name]?.forEach((v, k) => { if (Number.isFinite(v)) out[res.begIdx + k] = v })
    return out
  })
}

/** 只有一路输出的 TA-Lib 函数 */
export function taValues(fn, input, ...rest) {
  return taOutputs(['values'], fn, input, ...rest)[0]
}

/** 输入含空值时用：只在有效值上计算，再放回原位（空值会让 TA-Lib 其后的输出全部失效） */
export function taValid(fn, series, options) {
  const out = new Array(series.length).fill(null)
  const idx = []
  series.forEach((v, i) => { if (Number.isFinite(v)) idx.push(i) })
  taValues(fn, idx.map(i => series[i]), options).forEach((v, k) => { out[idx[k]] = v })
  return out
}

/** 两个价格是否相等（忽略浮点末位误差） */
export const samePrice = (a, b) => Math.abs(a - b) <= 1e-12 * Math.abs(b)

/** 滑动求和的均价与价格只差浮点末位时取价格本身，否则横盘时会出现假穿越 */
export function onPrice(avgs, prices) {
  return avgs.map((v, i) => (v != null && samePrice(v, prices[i]) ? prices[i] : v))
}

/** 最近 n 根没有任何波动（最高 = 最低）时无读数：TA-Lib 在这里返回固定值，会被当成穿越阈值 */
export function dropFlat(out, highs, lows, n) {
  const [upper, lower] = taOutputs(['outUpperBand', 'outLowerBand'], donchian, { high: highs, low: lows }, { timePeriod: n })
  return out.map((v, i) => (upper[i] != null && samePrice(upper[i], lower[i]) ? null : v))
}
