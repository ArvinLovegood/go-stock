// TEMA / HULL 转折点买卖系统（从 calc.ts 拆分，公共 API 由上层 calc.ts 统一 re-export）
import { smaValues } from './core'
import { temaVelocityBundle, hullMaValues } from './maFamily'

/**
 * 「TEMA 转折」独立买卖点系统（与 15 路共振体系 buySellPointsValues 完全独立、互不影响）。
 *
 * 观测序列改为 TEMA(21) 的「速度」vel 与「加速度」acc（见 temaVelocityBundle）：
 * 以 TEMA 为基准、用最小二乘回归斜率估计一阶速度（并 ATR 标准化为无量纲），再差分得到加速度。
 * 相比旧的「一阶差分 + EMA(5) 平滑 + 固定百分比变化率」，回归斜率更低噪声、更低滞后，
 * ATR 标准化则让过零轴 / 爆发阈值跨价格与周期尺度一致，无需再靠价格量级的地板 hack。
 *
 * 输出三类标记（方向语义与渲染沿用原状）：
 * - 预警（kind='pred'）：加速度穿越零轴而速度尚未换向 —— 买向：vel<0 且 acc 上穿 0（速度触底企稳）；
 *   卖向：vel>0 且 acc 下穿 0（镜像）。仅作提前关注提示。
 * - 确认（kind='conf'）：速度穿越零轴（vel 由 ≤0 转 >0 为买确认、由 ≥0 转 <0 为卖确认）。
 * - 急速（kind='impulse'）：确认点当根（及之前）已出现爆发式换向——速度换向前后的加速度显著超过
 *   近期 |acc| 基线（IMPULSE_K 倍），表示「趋势换向带爆发力」。买向爆发偏强、卖向爆发偏警示，
 *   方向不对称结论与渲染（买「T强」/ 卖「T急」）沿用旧版。
 *
 * 门控与密度控制沿用旧经验结论：
 * - minGap 默认 20：同向事件聚簇，每簇保留首个预警与首个「通过门控」的确认。
 * - MA20 顺势门控（仅日K类周期、仅确认点，含 impulse）：买确认须收在 MA20 上、卖确认须收在 MA20 下。
 * - 不做跨方向交替约束。
 * 无未来函数：全部条件只使用截至当根 i 的数据（vel/acc 的 i-1、i 及 MA20[i]、截至 i-1 的滚动 |acc| 均值）。
 *
 * @param {number[]} highs 最高价序列
 * @param {number[]} lows 最低价序列
 * @param {number[]} closes 收盘价序列
 * @param {{period?:number,slopePeriod?:number,minGap?:number,intraday?:boolean}} [opts]
 * @returns {{buys:Array,sells:Array}} 每项 { i, price, kind }，kind: 'pred'（预警）| 'conf'（确认·温和）| 'impulse'（急速穿越·警示）
 */
export function temaTurnPointsValues(highs, lows, closes, {
  period = 21,
  slopePeriod = 3,
  minGap = 20,
  intraday = false,
} = {}) {
  const len = closes.length
  const empty = { buys: [], sells: [] }
  if (len < 30) return empty

  const { vel, acc } = temaVelocityBundle(highs, lows, closes, { period, slopePeriod })

  // MA20 顺势门控（仅日K类周期、仅确认点）
  const ma20 = intraday ? null : smaValues(closes, 20)
  const trendOk = (i, buy) => !ma20 || ma20[i] == null
    || (buy ? closes[i] > ma20[i] : closes[i] < ma20[i])

  // 爆发式换向判别（确认点分级用）：换向瞬间的加速度（已 ATR 标准化）显著超过
  // 近期 |acc| 基线（近 100 根、至少 50 根起算），即「趋势换向带爆发力」；尺度无关。
  const IMPULSE_K = 2.5
  const rollAbsAcc = new Array(len).fill(null)
  {
    let sum = 0
    let cnt = 0
    const dq = []
    for (let i = 0; i < len; i++) {
      const v = acc[i]
      if (v != null) { dq.push(Math.abs(v)); sum += Math.abs(v); cnt++ }
      if (dq.length > 100) { sum -= dq.shift(); cnt-- }
      if (cnt >= 50) rollAbsAcc[i] = sum / cnt
    }
  }
  const impulseChg = (i, buy) => {
    const a = acc[i]
    const rm = rollAbsAcc[i - 1]
    if (a == null || rm == null || rm <= 0) return false
    return buy ? a > IMPULSE_K * rm : a < -IMPULSE_K * rm
  }

  // 逐根采集事件：预警=加速度越零轴（速度触底/见顶，尚未换向）；确认=速度过零轴
  const candBuys = []
  const candSells = []
  for (let i = 3; i < len; i++) {
    const v0 = vel[i]
    const v1 = vel[i - 1]
    const a0 = acc[i]
    const a1 = acc[i - 1]
    if (v0 != null && a0 != null && a1 != null && v0 < 0 && a0 > 0 && a1 <= 0) candBuys.push({ i, kind: 'pred' })
    if (v0 != null && a0 != null && a1 != null && v0 > 0 && a0 < 0 && a1 >= 0) candSells.push({ i, kind: 'pred' })
    if (v0 != null && v1 != null && v0 > 0 && v1 <= 0) candBuys.push({ i, kind: 'conf' })
    if (v0 != null && v1 != null && v0 < 0 && v1 >= 0) candSells.push({ i, kind: 'conf' })
  }

  // 聚类：同向事件在 minGap 根内归为一簇，每簇保留首个预警与首个「通过门控」的确认；
  // 确认点分级（impulse）只由「确认点当根及之前」的事件决定（含当根 acc）——确认点之后
  // 的簇内事件不得改变其分级，否则构成未来函数
  const pick = (cands, buy) => {
    const out = []
    let cur = null
    for (const c of cands) {
      if (!cur || c.i - cur.end > minGap) {
        if (cur) out.push(cur)
        cur = { start: c.i, end: c.i, pred: null, conf: null, strong: false, confStrong: false }
      } else {
        cur.end = c.i
      }
      if (c.kind === 'pred' && cur.pred == null) cur.pred = c.i
      if (impulseChg(c.i, buy)) cur.strong = true
      if (c.kind === 'conf' && cur.conf == null && trendOk(c.i, buy)) {
        cur.conf = c.i
        cur.confStrong = cur.strong
      }
    }
    if (cur) out.push(cur)
    return out
  }

  const buys = []
  const sells = []
  for (const cl of pick(candBuys, true)) {
    const pts = []
    if (cl.pred != null) pts.push({ i: cl.pred, price: lows[cl.pred], kind: 'pred' })
    if (cl.conf != null) {
      pts.push({ i: cl.conf, price: lows[cl.conf], kind: cl.confStrong ? 'impulse' : 'conf' })
    }
    pts.sort((a, b) => a.i - b.i)
    buys.push(...pts)
  }
  for (const cl of pick(candSells, false)) {
    const pts = []
    if (cl.pred != null) pts.push({ i: cl.pred, price: highs[cl.pred], kind: 'pred' })
    if (cl.conf != null) {
      pts.push({ i: cl.conf, price: highs[cl.conf], kind: cl.confStrong ? 'impulse' : 'conf' })
    }
    pts.sort((a, b) => a.i - b.i)
    sells.push(...pts)
  }

  return { buys, sells }
}

/**
 * Hull MA（HMA）转向信号：HMA 斜率换向即买卖转折点（上翘=买 / 掉头=卖）。
 * 与 TEMA 转折同属单指标「转折族」：只用于监控提醒与落库，不参与 15 路共振、
 * 也不触发自动交易（自动交易仅消费 buysell 共振信号，Go 侧按 family 过滤）。
 * HMA = WMA(2×WMA(n/2) − WMA(n), √n)，比 EMA/SMA 滞后更低且更平滑，斜率换向即
 * 方向确认，无需像 TEMA 那样做速度/加速度分级，所有点均为「确认」级。
 * 日K类周期叠 MA20 顺势门控（与 TEMA 一致）；minGap 内同向只保留首个过门控的确认。
 */
export function hullTurnPointsValues(highs, lows, closes, {
  period = 9,
  minGap = 20,
  intraday = false,
} = {}) {
  const len = closes.length
  const empty = { buys: [], sells: [] }
  if (len < 30) return empty

  const hma = hullMaValues(closes, period)

  // MA20 顺势门控（仅日K类周期）：与 TEMA 转折一致，逆势确认点不产出
  const ma20 = intraday ? null : smaValues(closes, 20)
  const trendOk = (i, buy) => !ma20 || ma20[i] == null
    || (buy ? closes[i] > ma20[i] : closes[i] < ma20[i])

  // 逐根采集确认点：HMA 斜率换向；warmup 段 HMA 为 null 自然跳过
  const candBuys = []
  const candSells = []
  for (let i = 2; i < len; i++) {
    const v0 = hma[i]
    const v1 = hma[i - 1]
    const v2 = hma[i - 2]
    if (v0 == null || v1 == null || v2 == null) continue
    if (v0 > v1 && v1 <= v2) candBuys.push(i)
    if (v0 < v1 && v1 >= v2) candSells.push(i)
  }

  // 聚类去重（与 TEMA 同规则）：同向确认点与前一根间隔 ≤ minGap 视为同簇（链式延长），
  // 每簇只保留首个通过门控的确认点——震荡段反复换向不会刷屏
  const dedup = (cands, buy) => {
    const out = []
    let prev = -1
    let taken = false
    for (const i of cands) {
      if (prev < 0 || i - prev > minGap) taken = false
      if (!taken && trendOk(i, buy)) {
        out.push(i)
        taken = true
      }
      prev = i
    }
    return out
  }

  const buys = dedup(candBuys, true).map((i) => ({ i, price: lows[i], kind: 'conf' }))
  const sells = dedup(candSells, false).map((i) => ({ i, price: highs[i], kind: 'conf' }))
  return { buys, sells }
}
