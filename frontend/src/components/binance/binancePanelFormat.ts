export function fmtNum(v: any, digits = 4) {
  const n = Number(v)
  if (!Number.isFinite(n)) return '--'
  return n.toLocaleString('en-US', { maximumFractionDigits: digits })
}

/** 价格列显示：<1 → 6 位小数（小价格合约），否则 4 位 */
export function fmtPx(v: any) {
  const n = Number(v)
  if (!Number.isFinite(n)) return fmtNum(v)
  return fmtNum(v, Math.abs(n) < 1 ? 6 : 4)
}

export function roundToStep(value: number, step: number) {
  if (!Number.isFinite(value) || value <= 0 || step <= 0) return 0
  return Math.floor(value / step) * step
}

export function trimNum(v: number) {
  if (!v) return ''
  return String(Number(v.toFixed(8)))
}

/** 订单时间 → MM-DD HH:mm:ss */
export function fmtTime(ms: number) {
  const n = Number(ms)
  if (!n) return '--'
  const d = new Date(n)
  const p = (x: number) => String(x).padStart(2, '0')
  return `${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`
}

/** 盈亏着色：涨红跌绿，与面板方向列一致 */
export function pnlColor(v: number, up: string, down: string) {
  return v > 0 ? up : v < 0 ? down : 'inherit'
}
