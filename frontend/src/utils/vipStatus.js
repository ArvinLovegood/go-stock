/**
 * VIP 权益统一校验（联网强校验 + 本地离线兜底）
 *
 * 背景：
 * - 旧的 GetEffectiveSponsorVip() 是纯本地解密赞助码 + 本地时间比对，
 *   改系统时间或伪造本地配置即可绕过，无法作为真正的安全边界。
 * - 广场服务端已有权威校验：POST /user/vip 由服务端解密赞助码（客户端提交值仅作参考），
 *   GET /user/me 返回服务端裁定的 vipLevel / vipExpireAt。客户端不持有服务端私钥，无法伪造。
 *
 * 判定优先级（2026-12-07 修订：本地赞助码为第一道硬门槛）：
 *   0. 先做本地校验；本地无有效赞助码（未填/解密失败/过期）→ 直接判非 VIP，
 *      不再用服务端账号状态放行。原因：服务端账号 VIP 与本地赞助码是两套独立来源，
 *      账号可能因历史同步/试用等带有 VIP，但用户当前并未持有/填写赞助码，
 *      仅凭账号状态放行会出现「没填赞助码却能用 VIP」。
 *   1. 本地赞助码有效 + 有广场 token + /user/me 返回有效 VIP → 采用服务端结果（强校验，防篡改）
 *   2. 本地赞助码有效 + 服务端明确 vipLevel=0 → 回退本地（source=local-unsynced）
 *   3. 本地赞助码有效 + 无 token / 网络失败 / 接口报错 / 超时 → 回退本地离线结果（source=local）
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

import { GetConfig, GetEffectiveSponsorVip, GetSponsorInfo, GetMachineId } from '../../wailsjs/go/main/SystemService'
import { PromptPlazaRequest } from '../../wailsjs/go/main/AgentService'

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
  // 服务端显式给出权威判定（最权威，不受本地时间影响）。
  // 注意：服务端 /user/me 实际返回的是 isVip（不是 active），两处都要认，
  // 否则会退化成「只用本地时间比对 vipExpireAt」，改系统时间仍可绕过。
  const serverActive = typeof data.isVip === 'boolean'
    ? data.isVip
    : (typeof data.active === 'boolean' ? data.active : null)
  if (serverActive !== null) {
    return serverActive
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
      // 第一道硬门槛：本地赞助码必须有效。本地无有效赞助码时直接判非 VIP，
      // 绝不用服务端账号 VIP 放行（账号 VIP 与本地赞助码是两套独立来源）。
      const local = await safeLocalVip('local')
      if (!local.active || (Number(local.vipLevel) || 0) <= 0) {
        // 附上本地原因，便于「关于页」解释为何没生效（如"未配置赞助码"）
        return { ...local, reason: local.reason || '本地未配置有效赞助码' }
      }

      // 本地赞助码有效后才做联网强校验（防篡改本地时间/状态）。
      // 硬超时：联网失败不应拖垮门控点；超时后必须清理定时器，避免频繁门控调用累积悬挂 timer
      const timer = new Promise((_, reject) => {
        timerHandle = setTimeout(() => reject(new Error('VIP 联网校验超时')), VIP_ONLINE_TIMEOUT_MS)
      })
      const server = await Promise.race([queryServerVip(), timer])
      if (server && !server.noServerVip) {
        // /user/me 不返回赞助起止时间等展示字段，用本地解密结果补齐（仅展示用，判定仍以服务端为准）
        return {
          ...server,
          user: server.user || local.user,
          startTime: server.startTime || local.startTime,
          endTime: server.endTime || local.endTime,
          authTime: server.authTime || local.authTime
        }
      }
      // 无 token / 服务端无记录 / 异常 → 回退本地（本地赞助码已验证有效）
      return { ...local, source: server?.noServerVip ? 'local-unsynced' : 'local' }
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

/** 模块级标记：每次应用启动只同步一次，避免重复提交 */
let sponsorSyncStarted = false

/**
 * 启动时异步同步一次赞助码到广场服务端（POST /user/vip），
 * 让服务端尽早完成赞助码与账号/设备的绑定校验，无需用户手动进入广场页面。
 * 静默执行：未登录广场或未配置赞助码时直接跳过，失败仅记录日志，不打扰用户。
 */
export function syncSponsorOnStartup() {
  if (sponsorSyncStarted) return
  sponsorSyncStarted = true
  ;(async () => {
    try {
      const token = getPlazaToken()
      if (!token) return
      const cfg = await GetConfig()
      const sponsorCode = String(cfg?.sponsorCode || '').trim()
      if (!sponsorCode) return
      const sponsorInfo = await GetSponsorInfo()
      const vipLevel = sponsorInfo?.vipLevel ? Number(sponsorInfo.vipLevel) : 0
      let uuid = ''
      try {
        uuid = await GetMachineId()
      } catch (_) {
        // 机器 ID 获取失败不阻塞同步，服务端会按无 uuid 处理
      }
      const body = { vipLevel, uuid, sponsorCode }
      if (sponsorInfo?.vipEndTime) {
        const d = new Date(String(sponsorInfo.vipEndTime).replace(' ', 'T'))
        body.vipExpireAt = Number.isNaN(d.getTime()) ? '' : d.toISOString()
      } else {
        body.vipExpireAt = ''
      }
      const apiBase = await getApiBase()
      await PromptPlazaRequest('POST', apiBase, '/user/vip', null, JSON.stringify(body), token)
    } catch (e) {
      console.warn('启动同步赞助码失败', e)
    }
  })()
}
