/**
 * 未收盘 K 线判定。
 *
 * 提醒、落库和自动交易只认已经收盘的 K 线；图上箭头仍可画在形成中的最后一根上。
 * 加密分钟线时间戳是开盘时刻；A 股/港美股分钟线按数据源惯例视为收盘时刻。
 * 周线按周一到周日切周：A 股周线日期是当周最后一个交易日，币安周线日期是周一。
 */
import { DAILY_LIKE_KLT } from './constants'
import {
  barSecondsForMinuteKlt,
  correctAshareLunchBarMs,
  extractYmdDatePart,
  sortKey,
  toChartTime,
} from './time'

function isCryptoCode(code) {
  return /^(ok|bn|bt):/i.test(String(code || '').trim())
}

function isOkxCode(code) {
  return /^ok:/i.test(String(code || '').trim())
}

function isAshareCode(code) {
  const raw = String(code || '').trim()
  if (!raw || isCryptoCode(raw)) return false
  const upper = raw.toUpperCase()
  if (/\.(HK|US|CSI)$/.test(upper) || /^(HK|GB_)/.test(upper) || /^100\.[A-Z]/.test(upper)) return false
  const digits = upper.replace(/^(SH|SZ|BJ)/, '').replace(/\.(SH|SZ|BJ)$/, '')
  return /^\d{6}$/.test(digits)
}

/** 标的所属市场：crypto / hk / us / cn */
export function marketOfCode(code) {
  const raw = String(code || '').trim()
  const upper = raw.toUpperCase()
  if (isCryptoCode(raw)) return 'crypto'
  if (upper.endsWith('.HK') || upper.startsWith('HK')) return 'hk'
  if (upper.endsWith('.US') || upper.startsWith('GB_') || upper.startsWith('US') || upper.startsWith('105.') || upper.startsWith('106.') || upper.startsWith('107.')) return 'us'
  return 'cn'
}

function zonedParts(ms, timeZone) {
  const fmt = new Intl.DateTimeFormat('en-CA', {
    timeZone,
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
    weekday: 'short',
  })
  const parts = Object.fromEntries(fmt.formatToParts(new Date(ms)).map((p) => [p.type, p.value]))
  return {
    ymd: `${parts.year}-${parts.month}-${parts.day}`,
    hour: Number(parts.hour),
    minute: Number(parts.minute),
    weekday: parts.weekday,
  }
}

function sessionClosed(market, nowMs) {
  if (market === 'crypto') return false
  if (market === 'us') {
    const p = zonedParts(nowMs, 'America/New_York')
    return p.hour > 16 || (p.hour === 16 && p.minute >= 0)
  }
  const p = zonedParts(nowMs, 'Asia/Shanghai')
  if (market === 'hk') return p.hour > 16 || (p.hour === 16 && p.minute >= 10)
  return p.hour > 15 || (p.hour === 15 && p.minute >= 0)
}

/** 币安/Bitget 日线按 UTC 00:00 切换；OKX 日线按北京时间 00:00 切换。 */
function cryptoDayZone(code) {
  return isOkxCode(code) ? 'Asia/Shanghai' : 'UTC'
}

function cryptoToday(nowMs, code) {
  if (isOkxCode(code)) return zonedParts(nowMs, 'Asia/Shanghai').ymd
  const utc = new Date(nowMs)
  return `${utc.getUTCFullYear()}-${String(utc.getUTCMonth() + 1).padStart(2, '0')}-${String(utc.getUTCDate()).padStart(2, '0')}`
}

/** 周一为一周起点。用 UTC 正午取星期，避免日期字符串被时区拨到前一天。 */
function mondayOfYmd(ymd) {
  const d = new Date(`${ymd}T12:00:00Z`)
  if (Number.isNaN(d.getTime())) return ''
  const wd = d.getUTCDay()
  const delta = wd === 0 ? -6 : 1 - wd
  d.setUTCDate(d.getUTCDate() + delta)
  return d.toISOString().slice(0, 10)
}

function stockMonthClosed(now, market, nowMs) {
  const year = Number(now.ymd.slice(0, 4))
  const month = Number(now.ymd.slice(5, 7))
  const lastDate = new Date(Date.UTC(year, month, 0)).getUTCDate()
  const cursor = new Date(Date.UTC(year, month - 1, lastDate, 12))
  while (cursor.getUTCDay() === 0 || cursor.getUTCDay() === 6) cursor.setUTCDate(cursor.getUTCDate() - 1)
  const lastTrade = cursor.toISOString().slice(0, 10)
  if (now.ymd < lastTrade) return false
  if (now.ymd > lastTrade) return true
  return sessionClosed(market, nowMs)
}

/**
 * 最后一根是否仍在形成中。
 * @param {string} day K 线时间字段
 * @param {string} klt 周期
 * @param {string} code 标的代码
 * @param {number} [nowMs]
 */
export function isBarForming(day, klt, code, nowMs = Date.now()) {
  const k = String(klt || '')
  const t = toChartTime(day)
  if (t == null) return false
  let ms = t * 1000
  if (!DAILY_LIKE_KLT.has(k) && isAshareCode(code)) ms = correctAshareLunchBarMs(ms)

  if (!DAILY_LIKE_KLT.has(k)) {
    if (isCryptoCode(code)) {
      return nowMs < ms + barSecondsForMinuteKlt(k) * 1000
    }
    // 股票分钟线标签按收盘时刻：未到标签时间即未收盘
    return nowMs < ms
  }

  const ymd = extractYmdDatePart(day)
  if (!ymd) return false
  const market = marketOfCode(code)

  if (k === '101') {
    if (market === 'crypto') return ymd >= cryptoToday(nowMs, code)
    const tz = market === 'us' ? 'America/New_York' : 'Asia/Shanghai'
    const today = zonedParts(nowMs, tz).ymd
    if (ymd < today) return false
    if (ymd > today) return true
    return !sessionClosed(market, nowMs)
  }

  // 周/月：周期所属自然区间尚未走完，或走完当日尚未收盘，都视为形成中
  const tz = market === 'us' ? 'America/New_York' : market === 'crypto' ? cryptoDayZone(code) : 'Asia/Shanghai'
  const now = zonedParts(nowMs, tz)
  if (k === '102') {
    const barMonday = mondayOfYmd(ymd)
    const nowMonday = mondayOfYmd(now.ymd)
    if (!barMonday || !nowMonday) return false
    if (barMonday < nowMonday) return false
    if (barMonday > nowMonday) return true
    if (market === 'crypto') return true
    return !(now.weekday === 'Sat' || now.weekday === 'Sun' || (now.weekday === 'Fri' && sessionClosed(market, nowMs)))
  }
  if (k === '103') {
    const barMonth = ymd.slice(0, 7)
    const nowMonth = now.ymd.slice(0, 7)
    if (barMonth < nowMonth) return false
    if (barMonth > nowMonth) return true
    return market === 'crypto' ? true : !stockMonthClosed(now, market, nowMs)
  }
  return ymd.slice(0, 4) >= now.ymd.slice(0, 4)
}

/** 去掉尚未收盘的最后一根；返回新数组，不改原数组 */
export function dropFormingRows(rows, klt, code, nowMs = Date.now()) {
  const list = Array.isArray(rows) ? rows.slice() : []
  if (!list.length) return list
  list.sort((a, b) => sortKey(a?.day) - sortKey(b?.day))
  const last = list[list.length - 1]
  if (last && isBarForming(last.day, klt, code, nowMs)) list.pop()
  return list
}

/** 图表提醒用：信号是否落在已收盘 K 线上 */
export function isSignalBarClosed(times, index, rows, klt, code, nowMs = Date.now()) {
  if (!Array.isArray(times) || index == null || index < 0 || index >= times.length) return false
  if (index < times.length - 1) return true
  const day = rows?.[index]?.day
  if (day) return !isBarForming(day, klt, code, nowMs)
  // 没有原始 day 时，用时间戳按同一套规则判断
  const t = times[index]
  if (typeof t !== 'number') return false
  const daily = DAILY_LIKE_KLT.has(String(klt || ''))
  const stamp = daily
    ? new Date(t * 1000 + 8 * 3600 * 1000).toISOString().slice(0, 10)
    : new Date(t * 1000 + 8 * 3600 * 1000).toISOString().slice(0, 16).replace('T', ' ')
  return !isBarForming(stamp, klt, code, nowMs)
}
