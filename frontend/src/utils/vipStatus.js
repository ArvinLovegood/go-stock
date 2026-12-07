/**
 * VIP 权益统一校验（联网强校验 + 本地离线兜底）
 *
 * 背景：
 * - 旧的 GetEffectiveSponsorVip() 是纯本地解密赞助码 + 本地时间比对，
 *   改系统时间或伪造本地配置即可绕过，无法作为真正的安全边界。
 * - 广场服务端已有权威校验：POST /user/vip 由服务端解密赞助码（客户端提交值仅作参考），
 *   GET /user/me 返回服务端裁定的 vipLevel / vipExpireAt。客户端不持有服务端私钥，无法伪造。
 *
 * 判定优先级（对应 product 决策「联网强校验 + 断网回退本地」）：
 *   1. 有广场 token 且 /user/me 返回有效 VIP（vipLevel>0 且未过期）→ 采用服务端结果（强校验生效）
 *   2. 服务端明确返回 vipLevel=0 → 回退本地（兼容「已登录但未同步赞助码」的用户，source=local-unsynced）
 *   3. 无 token / 网络失败 / 接口报错 / 超时 → 回退本地离线结果（source=local）
 *
 * 防改系统时间的局限：
 * - 若服务端响应含 active 字段，直接信任服务端判定（真防改时间）。
 * - 否则含 serverTime 字段时，用服务端时间比对 vipExpireAt（真防改时间）。
 * - 以上均无时，只能用本地 Date 比对 vipExpireAt —— 此时改系统时间仍可绕过，
 *   属于服务端接口能力缺口，需 go-stock-server 补充 active/serverTime 字段才能彻底解决。
 *   该情况在 reason 中以「(本地时间比对)」标注，便于识别。
 *
 * 返回结构与 GetEffectiveSponsorVip() 对齐（额外附 source 字段），各门控点判断逻辑无需改动。
 */

import {
  GetConfig,
  GetEffectiveSponsorVip,
  PromptPlazaRequest
} from '../../wailsjs/go/main/App'

/** 单次联网校验的硬超时：绑定调用若挂起，不能让门控点无限等待 */
const VIP_ONLINE_TIMEOUT_MS = 5000

/** 广场 token 的 localStorage key（与 plazaAuthModal.vue 保持一致） */
const PLAZA_TOKEN_KEY = 'promptPlazaToken'

/** 模块级在途请求：同一时刻多个门控点并发触发时共享一次联网请求 */
let inflight = null

/** 读取广场 token，缺失/异常返回空串 */
function getPlazaToken() {
  try {
    return String(localStorage.getItem(PLAZA_TOKEN_KEY) || '')
  } catch (_) {
    return ''
  }
}

/** 读取广场 API 根地址，缺失时回退默认（由后端 PromptPlazaRequest 内部兜底） */
async function getApiBase() {
  try {
    const cfg = await GetConfig()
    return String(cfg?.promptPlazaApiBase || '')
  } catch (_) {
    return ''
  }
}

/** 解析服务端到期时间：兼容 'YYYY-MM-DD HH:mm:ss' 与 ISO 字符串 */
function parseExpireAt(value) {
  if (!value) return null
  const t = Date.parse(String(value).replace(' ', 'T'))
  return Number.isNaN(t) ? null : t
}

/**
 * 判断服务端返回的 VIP 是否处于有效期。
 * 优先信任服务端 active > 服务端 serverTime > 本地时间（有局限）。
 * 返回 { active, reason }。
 */
function evaluateServerVip(data) {
  // 服务端显式给出 active（最权威，不受本地时间影响）
  if (typeof data.active === 'boolean') {
    return data.active
      ? { active: true, reason: '' }
      : { active: false, reason: '服务端判定 VIP 未生效或已到期' }
  }
  const expire = parseExpireAt(data.vipExpireAt)
  if (!expire) {
    return { active: false, reason: '服务端未返回有效的 VIP 到期时间' }
  }
  // 服务端给出服务器时间：用服务端时间比对，防改本地时间
  const serverMs = parseExpireAt(data.serverTime)
  if (serverMs) {
    return serverMs < expire
      ? { active: true, reason: '' }
      : { active: false, reason: 'VIP 已到期（服务端时间判定）' }
  }
  // 兜底：只能用本地时间比对（无法防改系统时间，明确标注）
  return Date.now() < expire
    ? { active: true, reason: '' }
    : { active: false, reason: 'VIP 已到期（本地时间比对）' }
}

/** 本地离线校验（原逻辑），附 source 标记 */
async function localVip(source) {
  const res = await GetEffectiveSponsorVip()
  return {
    vipLevel: Number(res?.vipLevel ?? 0) || 0,
    active: !!res?.active,
    reason: String(res?.reason ?? ''),
    user: String(res?.user ?? ''),
    startTime: String(res?.startTime ?? ''),
    endTime: String(res?.endTime ?? ''),
    authTime: String(res?.authTime ?? ''),
    source
  }
}

/** 纯本地兜底：任何异常都返回 VIP0，绝不让门控点抛错 */
async function safeLocalVip(source) {
  try {
    return await localVip(source)
  } catch (_) {
    return { vipLevel: 0, active: false, reason: 'VIP 校验失败', source: 'local-error' }
  }
}

/** 联网查询广场账号的 VIP 状态；无 token 返回 null */
async function queryServerVip() {
  const token = getPlazaToken()
  if (!token) return null
  const apiBase = await getApiBase()
  const resp = await PromptPlazaRequest('GET', apiBase, '/user/me', null, '', token)
  if (!resp || resp.code !== 0 || !resp.data) return null
  const data = resp.data
  const lvl = Number(data.vipLevel ?? 0)
  if (!Number.isFinite(lvl) || lvl <= 0) {
    // 服务端明确无 VIP：交由上层回退本地（兼容未同步赞助码的用户）
    return { noServerVip: true }
  }
  const { active, reason } = evaluateServerVip(data)
  return {
    noServerVip: false,
    vipLevel: active ? lvl : 0,
    active,
    reason,
    user: String(data.username || data.user || ''),
    startTime: '',
    endTime: String(data.vipExpireAt || ''),
    authTime: '',
    source: 'online'
  }
}

/**
 * 获取统一 VIP 状态。返回结构与 GetEffectiveSponsorVip() 一致，额外附 source。
 * 无 token / 联网失败 / 服务端无记录时回退本地离线校验。
 */
export async function getEffectiveVip() {
  if (inflight) return inflight
  inflight = (async () => {
    let timerHandle = null
    try {
      // 硬超时：联网失败不应拖垮门控点；超时后必须清理定时器，避免频繁门控调用累积悬挂 timer
      const timer = new Promise((_, reject) => {
        timerHandle = setTimeout(() => reject(new Error('VIP 联网校验超时')), VIP_ONLINE_TIMEOUT_MS)
      })
      const server = await Promise.race([queryServerVip(), timer])
      if (server && !server.noServerVip) {
        // /user/me 不返回赞助起止时间等展示字段，用本地解密结果补齐（仅展示用，判定仍以服务端为准）
        try {
          const local = await GetEffectiveSponsorVip()
          return {
            ...server,
            user: server.user || String(local?.user ?? ''),
            startTime: server.startTime || String(local?.startTime ?? ''),
            endTime: server.endTime || String(local?.endTime ?? ''),
            authTime: server.authTime || String(local?.authTime ?? '')
          }
        } catch (_) {
          return server
        }
      }
      // 无 token / 服务端无记录 / 异常 → 回退本地
      return await safeLocalVip(server?.noServerVip ? 'local-unsynced' : 'local')
    } catch (_) {
      return await safeLocalVip('local')
    } finally {
      if (timerHandle) clearTimeout(timerHandle)
    }
  })()
  try {
    return await inflight
  } finally {
    inflight = null
  }
}

/**
 * 便捷判断：是否达到指定 VIP 等级且处于有效期。
 * 供只需布尔结果的门控点使用（如信号监控）。
 */
export async function hasVipLevel(minLevel = 2) {
  const status = await getEffectiveVip()
  return !!status.active && (Number(status.vipLevel) || 0) >= minLevel
}
