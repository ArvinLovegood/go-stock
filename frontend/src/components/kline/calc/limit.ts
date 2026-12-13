// 涨跌停价位与涨停证据（从 calc.ts 拆分，公共 API 由上层 calc.ts 统一 re-export）
import { zigzagValues } from './indicators'

/**
 * 涨跌停价位线（A股规则）
 * 以「昨日收盘」为锚：主板 ±10%、创业板/科创板 ±20%、北交所 ±30%、ST ±5%（板块判断在组件层按代码识别）。
 * 锚定规则（兼容日K与分钟K）：按东八区日历日分组，找最后一根K所在交易日之前的最近一个交易日的收盘——
 * 日K即前一根日K收盘，分钟K即前一交易日最后一根收盘（分钟周期不能用前一分钟当锚）。
 * 仅适用于分时与日K周期（涨跌停是日级概念，周/月K下由组件层跳过）。
 * 注意：跌停 = 昨收 × (1 - pct)，不是连乘——跌停后次日仍以新昨收为锚，符合 A 股实际规则。
 * @param {number[]} closes 收盘价序列（与 times 等长）
 * @param {number[]} times unix 秒时间序列（extractOHLCV 的 times，东八区基准）
 * @returns {{ limitUp:number|null, limitDown:number|null, prevClose:number|null }} prevClose=锚定昨收（null=数据不足）
 */
export function limitPriceLines(closes, times, pct = 0.1) {
  const len = closes.length
  if (len === 0 || !times || times.length !== len) return { limitUp: null, limitDown: null, prevClose: null }
  // +8h 再 floor：按东八区日历日分组（数据时间戳均为 +08:00 基准，避免 UTC 日界偏移）
  const dayKey = t => Math.floor((t + 8 * 3600) / 86400)
  const lastDay = dayKey(times[len - 1])
  let anchor = null
  for (let i = len - 1; i >= 0; i--) {
    if (dayKey(times[i]) !== lastDay) {
      anchor = closes[i]
      break
    }
  }
  if (anchor == null || !Number.isFinite(anchor) || anchor <= 0) {
    return { limitUp: null, limitDown: null, prevClose: null }
  }
  return {
    limitUp: roundPrice(anchor * (1 + pct)),
    limitDown: roundPrice(anchor * (1 - pct)),
    prevClose: anchor,
  }
}

/** A股价格 2 位小数四舍五入（交易所真实涨停价即按此规则撮合显示） */
function roundPrice(v) {
  return Math.round(v * 100) / 100
}

/**
 * 涨跌停档位证据（从已加载 K 线数据推断 ±5% ST 档，与名称信号互补）
 *
 * ST 的 ±5% 是交易所硬约束：任一交易日内，价格（含 open/high/low）都不能显著偏离昨收 ±5%。
 * 按东八区交易日分组，对每个交易日计算相对前一交易日收盘的极值：
 *   ext = max((当日最高 − 昨收)/昨收, (昨收 − 当日最低)/昨收)
 * 逐日证据（昨收 ≥ 2 元才采信，规避低价股取整膨胀；开盘偏离昨收 >12% 或 ext >12% 的
 * 交易日视为除权/坏数据直接跳过——涨跌停帽约束含开盘价，主板交易日不可能偏离昨收 12% 以上）：
 * - cap5Hit: 最高/最低恰好触及按昨收四舍五入到分的 5% 帽价 → ST 铁证（ST 股的涨停/跌停价就是这个数）
 * - notStDay: ext ∈ (5.6%, 12%] 或恰好触及 10% 帽价 → 该日绝非 5% 档
 * - recentRegime: 从最近一个交易日往回扫 10 个交易日，第一个「档位指示日」给出当前档位判决
 *   （'st' / 'notSt' / null=近10日无指示）。关键：只认最近——ST 股戴帽前的旧 10% 波动日
 *   留在 K 线窗口里，若拿全历史极值当反证会把名称明明是 ST 的股判回 10%（本函数曾踩此坑）。
 * - days/maxExt/stCaps: 全窗统计（除权日已剔除），供名称缺失时兜底推断。
 * 分时/日K 数据同样适用（分时按日分组后与日K 等价，最后交易日含当日盘中也会入账）；
 * 周月K 因涨跌停为日级概念由组件层跳过。
 * @param {number[]} opens 开盘价序列（与 times 等长，用于剔除除权日；缺省时跳过该项检查）
 */
export function limitBandEvidence(times, highs, lows, closes, opens) {
  const len = closes.length
  const out = { days: 0, maxExt: 0, stCaps: 0, recentRegime: null }
  if (!times || times.length !== len || len === 0) return out
  const hasOpen = !!opens && opens.length === len
  const dayKey = t => Math.floor((t + 8 * 3600) / 86400)
  const cents = v => Math.round(Number(v) * 100)
  const dayRecs = []
  let curDay = dayKey(times[0])
  let curOpen = hasOpen ? opens[0] : null
  let curHigh = highs[0]
  let curLow = lows[0]
  let curClose = closes[0]
  let prevDayClose = null
  const finalizeDay = () => {
    if (prevDayClose == null || prevDayClose < 2) return
    // 开盘大幅偏离昨收=除权/坏数据日，其 ext 是假信号
    if (curOpen != null && Number.isFinite(curOpen) && Math.abs(curOpen - prevDayClose) / prevDayClose > 0.12) return
    const ext = Math.max((curHigh - prevDayClose) / prevDayClose, (prevDayClose - curLow) / prevDayClose)
    if (!Number.isFinite(ext) || ext <= 0) return
    const cap5Up = Math.round(prevDayClose * 1.05 * 100)
    const cap5Down = Math.round(prevDayClose * 0.95 * 100)
    const cap10Up = Math.round(prevDayClose * 1.1 * 100)
    const cap10Down = Math.round(prevDayClose * 0.9 * 100)
    const cap5Hit = cents(curHigh) === cap5Up || cents(curLow) === cap5Down
    dayRecs.push({
      cap5Hit,
      notStDay: !cap5Hit && ((ext > 0.056 && ext <= 0.12) || cents(curHigh) === cap10Up || cents(curLow) === cap10Down),
    })
    out.days++
    if (ext > out.maxExt) out.maxExt = ext
    if (cap5Hit) out.stCaps++
  }
  for (let i = 1; i < len; i++) {
    const dk = dayKey(times[i])
    if (dk === curDay) {
      curHigh = Math.max(curHigh, highs[i])
      curLow = Math.min(curLow, lows[i])
      curClose = closes[i]
      continue
    }
    finalizeDay()
    prevDayClose = curClose
    curDay = dk
    curOpen = hasOpen ? opens[i] : null
    curHigh = highs[i]
    curLow = lows[i]
    curClose = closes[i]
  }
  finalizeDay() // 收尾最后一个交易日（分时场景=今日盘中；此前循环只在日切换时结算，最后一天从未入账）
  // 从最近一日往回扫 10 个交易日，第一个「档位指示日」给出当前档位判决
  for (let i = dayRecs.length - 1, seen = 0; i >= 0 && seen < 10; i--, seen++) {
    if (dayRecs[i].notStDay) { out.recentRegime = 'notSt'; break }
    if (dayRecs[i].cap5Hit) { out.recentRegime = 'st'; break }
  }
  return out
}
