/**
 * 数据源原始 K 线行 → 指标计算用的数值序列。
 *
 * 抽成公共模块的原因：图表组件与后台信号监控引擎必须用**完全相同**的取数口径，
 * 否则同一只票、同一根 K 线在图上与面板上的买卖点会对不上（验收硬指标）。
 */
import { parseNumStr } from './format'
import { sortKey, toChartTime, extractYmdDatePart } from './time'

/** 原始行形如 { day, open, high, low, close, volume, amplitude }（东财口径） */
export function extractOHLCV(rows) {
  const sorted = [...(rows || [])].sort((a, b) => sortKey(a.day) - sortKey(b.day))
  const times = []
  const opens = []
  const closes = []
  const highs = []
  const lows = []
  const vols = []
  const amplitudes = []
  const days = []
  // 与 times 等长、同一顺序的已采纳原始行：需要 amount/turnoverRate 等额外字段的指标（获利盘等）按索引对齐使用
  const acceptedRows = []
  let prevClose = NaN
  for (const r of sorted) {
    const t = toChartTime(r.day)
    if (t === null) continue
    // 用 parseNumStr 而非 Number()：空串 / 空白 / null 必须视为缺失，否则会被当成 0 价 K 线混进指标
    const o = parseNumStr(r.open)
    const h = parseNumStr(r.high)
    const l = parseNumStr(r.low)
    const c = parseNumStr(r.close)
    const v = parseNumStr(r.volume)
    if (![o, h, l, c].every(Number.isFinite)) continue
    times.push(t)
    opens.push(o)
    closes.push(c)
    highs.push(h)
    lows.push(l)
    vols.push(Number.isFinite(v) ? v : 0)
    days.push(extractYmdDatePart(r.day))
    // 振幅 = (最高 - 最低) / 昨收 × 100；缺省时优先用上一根收盘，首根没有昨收才退回开盘价
    const rawAmp = parseNumStr(r.amplitude)
    const base = prevClose > 0 ? prevClose : o
    amplitudes.push(Number.isFinite(rawAmp) ? rawAmp : (base > 0 ? (h - l) / base * 100 : NaN))
    prevClose = c
    acceptedRows.push(r)
  }
  return { times, opens, closes, highs, lows, vols, amplitudes, days, rows: acceptedRows }
}