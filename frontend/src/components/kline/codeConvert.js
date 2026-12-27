/** 东方财富格式代码转应用内部代码（如 000001.SZ → sh000001），与 stock.vue 一致 */
export function fromEastMoneyCode(emCode) {
  if (!emCode) return ''
  const c = String(emCode).trim().toUpperCase()
  if (c.endsWith('.SH')) return 'sh' + c.slice(0, -3)
  if (c.endsWith('.SZ')) return 'sz' + c.slice(0, -3)
  if (c.endsWith('.BJ')) return 'bj' + c.slice(0, -3)
  if (c.endsWith('.HK')) return 'hk' + c.slice(0, -3).toLowerCase()
  if (c.endsWith('.US')) return 'us' + c.slice(0, -3).toLowerCase()
  return c.toLowerCase()
}

/** 应用内部代码转东方财富格式（如 sh000001 → 000001.SH、gb_aapl → AAPL.US），用于 props.code 为空时从自选列表取票 */
export function toEastMoneyCode(internalCode) {
  if (!internalCode) return ''
  const c = String(internalCode).trim()
  if (c.startsWith('sh')) return c.slice(2) + '.SH'
  if (c.startsWith('sz')) return c.slice(2) + '.SZ'
  if (c.startsWith('bj')) return c.slice(2) + '.BJ'
  if (c.startsWith('hk')) return c.slice(2) + '.HK'
  if (c.startsWith('gb_')) return c.slice(3).toUpperCase() + '.US'
  if (c.startsWith('us')) return c.slice(2).toUpperCase() + '.US'
  if (c.startsWith('bn:')) return c.toUpperCase() // 币安合约代码原样
  return c
}
