/**
 * 圣诞主题特效 —— 日期判定与用户偏好。
 *
 * 默认节日窗口：每年 12 月 24 日 00:00 — 12 月 26 日 23:59（本地时间），
 * 覆盖平安夜、圣诞节当天与节后一天。如需调整，只需修改下方 START / END。
 */

export const CHRISTMAS_START = { month: 12, day: 24 }
export const CHRISTMAS_END = { month: 12, day: 26 }

/**
 * ⚠️ 临时预览开关（仅用于本地验收效果，验收完务必改回 false）：
 *   true  = 无视日期强制开启特效，且每次启动都重播圣诞老人开场动画。
 *   false = 恢复正式逻辑：只在 12/24-12/26 自动开启。
 */
const TEMP_PREVIEW_ON = false

const FORCE_HASH = '#christmas-preview'
const FORCE_STORAGE_KEY = 'christmas-force'
const dismissKey = (year) => `christmas-dismissed-${year}`

/** 指定日期是否落在节日窗口内 */
export function isChristmasSeason(date = new Date(), start = CHRISTMAS_START, end = CHRISTMAS_END) {
  const year = date.getFullYear()
  const from = new Date(year, start.month - 1, start.day, 0, 0, 0, 0).getTime()
  const to = new Date(year, end.month - 1, end.day, 23, 59, 59, 999).getTime()
  const t = date.getTime()
  return t >= from && t <= to
}

/**
 * 强制预览开关（方便非节日期间验收效果）：
 *   1) 地址栏 hash 带 #christmas-preview
 *   2) localStorage 里 christmas-force = '1'
 * 正常用户不会触发，不影响自动逻辑。
 */
export function isChristmasForced() {
  try {
    if (typeof window === 'undefined') return false
    if (String(window.location.hash || '').toLowerCase().includes(FORCE_HASH)) return true
    return window.localStorage.getItem(FORCE_STORAGE_KEY) === '1'
  } catch (_) {
    return false
  }
}

/** 当前是否应开启特效：处于节日窗口，或被强制预览 */
export function isChristmasActive(date = new Date()) {
  if (TEMP_PREVIEW_ON) return true
  return isChristmasSeason(date) || isChristmasForced()
}

export function isChristmasDismissed(year = new Date().getFullYear()) {
  try {
    return window.localStorage.getItem(dismissKey(year)) === '1'
  } catch (_) {
    return false
  }
}

/**
 * 重置「已关闭」记录：节日期间每次启动都调用，
 * 使关闭仅在本次运行内生效，重启应用后特效恢复显示。
 */
export function resetChristmasDismiss(year = new Date().getFullYear()) {
  try {
    window.localStorage.removeItem(dismissKey(year))
  } catch (_) {
    // localStorage 不可用时静默忽略
  }
}

/** 用户手动关闭：仅对当年生效，来年圣诞自动恢复 */
export function dismissChristmasForYear(year = new Date().getFullYear()) {
  try {
    window.localStorage.setItem(dismissKey(year), '1')
  } catch (_) {
    // localStorage 不可用时静默忽略，不影响主流程
  }
}

const introKey = (year) => `christmas-intro-played-${year}`

/** 当年首次进入圣诞特效时是否播放开场动画（每年一次；临时预览时每次都播） */
export function shouldPlayChristmasIntro(year = new Date().getFullYear()) {
  if (TEMP_PREVIEW_ON) return true
  try {
    return window.localStorage.getItem(introKey(year)) !== '1'
  } catch (_) {
    return false
  }
}

/** 标记开场动画已播放，避免同一年重复播放 */
export function markChristmasIntroPlayed(year = new Date().getFullYear()) {
  try {
    window.localStorage.setItem(introKey(year), '1')
  } catch (_) {
    // localStorage 不可用时静默忽略，不影响主流程
  }
}
