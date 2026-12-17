/**
 * VIP 赞助码版本判定与 V1 联网强校验策略（纯逻辑，无 Wails 绑定依赖，便于 node:test 测试）
 *
 * 规则：
 * - V1 为旧版无签名码，本地解密结果不作为放行依据，必须通过服务端联网校验：
 *   无 token / 联网失败 / 服务端无记录一律拒绝。
 * - V2 码为 Ed25519 签名码，保留离线兜底能力。
 */

/** 与后端 sponsor.NormalizeSponsorCode 对齐：剔除空白与零宽等不可见字符 */
export function normalizeSponsorCodeLocal(s) {
  return String(s ?? '')
    .replace(/[\s\u200b\u200c\u200d\u2060\ufeff]/g, '')
}

/**
 * 判定赞助码版本：'v2'（Ed25519 签名码）| 'v1'（无前缀旧版 AES 码）| ''（未配置）
 */
export function detectSponsorCodeVersion(sponsorCode) {
  const code = normalizeSponsorCodeLocal(sponsorCode)
  if (!code) return ''
  return code.startsWith('v2.') ? 'v2' : 'v1'
}

/**
 * V1 码联网确认判定：只有服务端明确返回有效 VIP 才放行。
 * server 为 null 表示无 token / 联网失败 / 超时 / 接口异常。
 * 返回 { ok: true, server } 或 { ok: false, reason, source }。
 */
export function requireV1OnlineConfirm(server) {
  if (server && !server.noServerVip) {
    return { ok: true, server }
  }
  const reason = server && server.noServerVip
    ? 'V1 赞助码已停止本地校验，必须以服务端记录为准：服务端未查到该赞助码的有效 VIP。请保持网络连接后重启应用自动同步；若仍未解决，请联系作者换发 v2. 新版赞助码'
    : 'V1 赞助码已停止本地校验，必须联网验证：请保持网络连接并登录提示词广场后重试；或联系作者换发 v2. 新版赞助码'
  return { ok: false, reason, source: 'v1-online-required' }
}
