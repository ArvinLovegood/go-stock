import test from 'node:test'
import assert from 'node:assert/strict'
import { syncSponsorCode } from './syncSponsorCode.mjs'

test('已登录时将保存的赞助码和设备信息同步到服务端', async () => {
  const calls = []
  const result = await syncSponsorCode({
    sponsorCode: 'saved-code',
    apiBase: 'https://example.test/api',
    token: 'token',
    getVipStatus: async () => ({ vipLevel: 2, endTime: '2030-01-01T00:00:00Z' }),
    getMachineId: async () => 'device',
    request: async (...args) => {
      calls.push(args)
      return { code: 0, data: { vipLevel: 2 } }
    }
  })
  assert.deepEqual(result, { status: 'synced', data: { vipLevel: 2 } })
  assert.equal(calls.length, 1)
  assert.deepEqual(calls[0], [
    'POST', 'https://example.test/api', '/user/vip', null,
    JSON.stringify({ sponsorCode: 'saved-code', vipLevel: 2, vipExpireAt: '2030-01-01T00:00:00.000Z', uuid: 'device' }),
    'token'
  ])
})

test('没有赞助码或未登录时不发起请求', async () => {
  assert.deepEqual(await syncSponsorCode({ sponsorCode: ' ', token: 'token' }), { status: 'no-code' })
  assert.deepEqual(await syncSponsorCode({ sponsorCode: 'code', token: '' }), { status: 'not-logged-in' })
})

test('服务端拒绝同步时保留错误信息', async () => {
  await assert.rejects(syncSponsorCode({
    sponsorCode: 'code',
    token: 'token',
    getVipStatus: async () => ({ vipLevel: 0 }),
    getMachineId: async () => 'device',
    request: async () => ({ code: 1, message: '赞助码已被使用' })
  }), /赞助码已被使用/)
})
