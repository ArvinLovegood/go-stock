export async function syncSponsorCode({ sponsorCode, apiBase, token, getVipStatus, getMachineId, request }) {
  if (!sponsorCode?.trim()) return { status: 'no-code' }
  if (!token) return { status: 'not-logged-in' }

  const [vip, uuid] = await Promise.all([getVipStatus(), getMachineId()])
  const vipLevel = Number(vip?.vipLevel) || 0
  const expiry = vipLevel > 0 && vip?.endTime
    ? new Date(vip.endTime.replace(' ', 'T'))
    : null
  const body = {
    sponsorCode,
    vipLevel,
    vipExpireAt: expiry && !Number.isNaN(expiry.getTime()) ? expiry.toISOString() : '',
    uuid
  }
  const response = await request('POST', apiBase, '/user/vip', null, JSON.stringify(body), token)
  if (!response || response.code !== 0) {
    throw new Error(response?.message || '请求失败')
  }
  return { status: 'synced', data: response.data }
}
