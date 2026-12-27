export function fmtNum(v, digits = 4) {
  const n = Number(v)
  if (!Number.isFinite(n)) return '--'
  return n.toLocaleString('en-US', { maximumFractionDigits: digits })
}

/** 合约价格列显示：<1 → 6 位小数（小价格合约，与 K 线刻度口径一致），否则 4 位 */
export function fmtPx(v) {
  const n = Number(v)
  if (!Number.isFinite(n)) return fmtNum(v)
  return fmtNum(v, Math.abs(n) < 1 ? 6 : 4)
}

export function roundToStep(value, step) {
  if (!Number.isFinite(value) || value <= 0 || step <= 0) return 0
  return Math.floor(value / step) * step
}

export function trimNum(v) {
  if (!v) return ''
  return String(Number(v.toFixed(8)))
}

/** 盈亏着色：涨红跌绿，与面板方向列一致 */
export function pnlColor(v, up, down) {
  return v > 0 ? up : v < 0 ? down : 'inherit'
}
