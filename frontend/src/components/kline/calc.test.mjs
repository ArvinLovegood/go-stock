import test, { after } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync, writeFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'

// calc 目录是 TS 且省略了扩展名，借 vite 加载，无需新增依赖
const server = await createServer({
  root: fileURLToPath(new URL('../../..', import.meta.url)),
  configFile: false,
  appType: 'custom',
  logLevel: 'error',
  optimizeDeps: { noDiscovery: true },
  server: { middlewareMode: true, ws: false, watch: null },
})
const calc = await server.ssrLoadModule('/src/components/kline/calc.ts')
after(() => server.close())

const near = (a, b, eps = 1e-9) => assert.ok(Math.abs(a - b) <= eps * Math.max(1, Math.abs(b)), `${a} != ${b}`)

function bars(closes, half = 0.1) {
  return {
    highs: closes.map(c => c + half),
    lows: closes.map(c => c - half),
    closes,
    vols: closes.map((_, i) => 1000 + (i % 7) * 100),
  }
}

// 每个指标按图表的调用方式执行，返回 [名称, 序列] 列表
function allSeries({ highs: h, lows: l, closes: c, vols: v }) {
  const out = {
    sma: calc.smaValues(c, 5), ema: calc.emaFinite(c, 12), wma: calc.weightedMaValues(c, 9),
    boll: calc.bollingerBands(c, 20, 2), obv: calc.obvValues(c, v), macd: calc.macdBundle(c),
    rsi: calc.rsiBundle(c), atr: calc.atrValues(h, l, c), vwap: calc.vwapValues(h, l, c, v),
    slope: calc.linregSlope(c, 3), kdj: calc.kdjBundle(h, l, c), mfi: calc.mfiValues(h, l, c, v),
    kama: calc.kamaValues(c), keltner: calc.keltnerChannelValues(h, l, c),
    supertrend: calc.supertrendValues(h, l, c), ichimoku: calc.ichimokuValues(h, l, c),
    cci: calc.cciValues(h, l, c), ttm: calc.ttmSqueezeValues(h, l, c), sar: calc.sarValues(h, l, c),
    donchian: calc.donchianChannelValues(h, l), adx: calc.adxValues(h, l, c),
    willr: calc.williamsRValues(h, l, c), stochRsi: calc.stochRsiValues(c),
    cmf: calc.cmfValues(h, l, c, v), aroon: calc.aroonValues(h, l), cmo: calc.cmoValues(c),
    efi: calc.forceIndexValues(c, v), dema: calc.demaValues(c), bbi: calc.bbiValues(c),
    alligator: calc.alligatorValues(h, l, c), ao: calc.aoValues(h, l), hma: calc.hullMaValues(c),
    ad: calc.adValues(h, l, c, v), trix: calc.trixValues(c), trixSlope: calc.trixSlopeValues(c),
    roc: calc.rocValues(c), chop: calc.chopValues(h, l, c), eri: calc.elderRayValues(h, l, c),
    adosc: calc.chaikinOscValues(h, l, c, v), vwapBands: calc.vwapBandsValues(h, l, c, v),
    mass: calc.massIndexValues(h, l), ulcer: calc.ulcerIndexValues(c), coppock: calc.coppockValues(c),
    tema: calc.temaValues(c), temaSlope: calc.temaSlopeBundle(c), temaVel: calc.temaVelocityBundle(h, l, c),
    smi: calc.smiValues(h, l, c), bias: calc.biasValues(c, 6),
  }
  return Object.entries(out).flatMap(([name, r]) =>
    Array.isArray(r) ? [[name, r]] : Object.entries(r).map(([k, a]) => [`${name}.${k}`, a]))
}

test('输出与输入等长，数据不足时为 null 而不抛错', () => {
  for (const n of [0, 1, 2, 5, 14, 15, 30, 60]) {
    for (const [name, a] of allSeries(bars(Array.from({ length: n }, (_, i) => 10 + Math.sin(i))))) {
      assert.equal(a.length, n, name)
      assert.ok(a.every(v => v === null || typeof v === 'boolean' || Number.isFinite(v)), `${name} n=${n}`)
    }
  }
  assert.deepEqual(calc.smaValues([1, 2, 3], 0), [null, null, null])
})

test('EMA 跳过空值', () => {
  assert.deepEqual(calc.emaFinite([null, 1, 2, 3, null, 4, 5, 6], 3), [null, null, null, 2, null, 3, 4, 5])
})

test('横盘后跌一分钱不产生超买回落的卖点', () => {
  const closes = [...Array(299).fill(10), 9.99]
  const highs = Array(300).fill(10)
  const vols = Array(300).fill(1000)
  for (const intraday of [false, true]) {
    const { sells } = calc.buySellPointsValues(highs, closes, closes, vols, { intraday, minScore: 1, minGroups: 1 })
    const reasons = sells.flatMap(s => s.reasons)
    assert.ok(!reasons.includes('RSI下穿70') && !reasons.includes('MFI下穿80'), reasons.join())
  }
})

test('窗口内没有波动或成交时无读数', () => {
  const b = bars([...Array.from({ length: 40 }, (_, i) => 10 + (i % 5) * 0.1), ...Array(40).fill(10)])
  const c = b.closes, none = Array(80).fill(0)
  const flat = c.map((_, i) => i >= 40)
  const h = b.highs.map((v, i) => (flat[i] ? 10 : v)), l = b.lows.map((v, i) => (flat[i] ? 10 : v))
  for (const [name, a] of [
    ['mfi', calc.mfiValues(h, l, c, b.vols)], ['cci', calc.cciValues(h, l, c)], ['willr', calc.williamsRValues(h, l, c)],
    ['smi', calc.smiValues(h, l, c).smi], ['chop', calc.chopValues(h, l, c)],
    ['stochRsi', calc.stochRsiValues(c).k],
    ['cmf 一字板', calc.cmfValues(h, l, c, b.vols)], ['cmf 无量', calc.cmfValues(b.highs, b.lows, c, none)], ['mfi 无量', calc.mfiValues(b.highs, b.lows, c, none)],
    ['vwap 无量', calc.vwapValues(b.highs, b.lows, c, none)],
    ['mass', calc.massIndexValues(h, l)],
  ]) assert.equal(a[79], null, name)
})

test('价格不动时均价等于价格，不出现假穿越', () => {
  const closes = [...Array.from({ length: 40 }, (_, i) => 10 + (i % 9) * 0.37), ...Array(60).fill(10.07)]
  const vols = closes.map((_, i) => 100 + (i * 7919) % 5003)
  assert.ok(calc.smaValues(closes, 20).slice(60).every(v => v === 10.07))
  assert.ok(calc.bbiValues(closes).slice(64).every(v => v === 10.07))
  assert.ok(calc.vwapValues(closes, closes, closes, vols).slice(60).every(v => v === 10.07))
  assert.ok(calc.hullMaValues(closes).slice(60).every(v => v === 10.07))
  assert.ok(calc.coppockValues(closes).slice(64).every(v => v === 0))
  for (const line of Object.values(calc.bollingerBands(closes, 20, 2))) assert.ok(line.slice(60).every(v => v === 10.07))
})

test('涨停打开后 KDJ 从高位回落，不报低位金叉', () => {
  const closes = [...Array.from({ length: 41 }, (_, i) => 10 + i * 0.025), ...Array(30).fill(11), 10.97, 10.91, 10.93, 10.93, 10.89]
  const highs = closes.map((c, i) => (i < 71 ? c : c + 0.02)), lows = closes.map((c, i) => (i > 40 && i < 71 ? c : c - 0.02))
  const { K, D } = calc.kdjBundle(highs, lows, closes)
  assert.ok(K[70] === K[48] && K[70] >= D[70] && K[71] < D[71], '封板期间沿用前值，打开当根即为死叉')
  assert.ok(K[71] > 65 && D[71] > 80, `K ${K[71]} D ${D[71]}`)
})

test('价格为负（前复权）时 SAR 方向不变', () => {
  const { highs, lows, closes } = bars(Array.from({ length: 120 }, (_, i) => 60 + 5 * Math.sin(i / 6)))
  const down = a => a.map(v => v - 100)
  const pos = calc.sarValues(highs, lows, closes), neg = calc.sarValues(down(highs), down(lows), down(closes))
  assert.deepEqual(neg.direction, pos.direction)
  neg.sar.forEach((v, i) => v == null || near(v, pos.sar[i] - 100))
})

test('分时均价线按日重新累计，未成交时为 null', () => {
  const closes = Array.from({ length: 40 }, (_, i) => (i % 20 < 10 ? 10 - (i % 20) * 0.01 : 10.5))
  const dayKeys = closes.map((_, i) => (i < 20 ? '2026-01-05' : '2026-01-06'))
  const run = vols => calc.buySellPointsValues(closes, closes, closes, vols,
    { intraday: true, dayKeys, routes: ['vwapCross'], mode: 'any' }).buys.map(p => p.i)
  assert.deepEqual(run(Array(40).fill(100)), [10, 30])
  assert.deepEqual(run(Array(40).fill(0)), [])
})

test('DEMA 从价格附近起步', () => {
  const closes = Array.from({ length: 120 }, (_, i) => 10 + Math.sin(i / 3))
  const dema = calc.demaValues(closes)
  assert.ok(dema.slice(40).every(v => v > 8.5 && v < 11.5))
})

test('持续下跌时 CHOP 仍有读数', () => {
  const b = bars(Array.from({ length: 60 }, (_, i) => 20 - i * 0.2))
  assert.ok(calc.chopValues(b.highs, b.lows, b.closes).slice(14).every(v => v != null && v < 38.2))
})

test('极小的加密货币价格不被当成 0', () => {
  const b = bars(Array.from({ length: 80 }, (_, i) => 0.00000412 + (i % 6) * 0.00000001), 0.00000002)
  for (const [name, a] of allSeries(b)) assert.ok(a[79] != null || name === 'ichimoku.chikou', name)
  const { upper, mid, lower } = calc.bollingerBands(b.closes, 20, 2)
  assert.ok(upper[79] > mid[79] && mid[79] > lower[79])
})

// 与 Go 侧 signal_algo_parity_test.go 共用一份样本。有意改动算法时：UPDATE_PARITY=1 重跑本文件重写期望值，再跑 Go 测试
test('买卖点与指标末值与 Go 侧一致', () => {
  const file = new URL('../../../../backend/data/signal/testdata/indicator_parity.json', import.meta.url)
  const cases = JSON.parse(readFileSync(file, 'utf8'))
  for (const c of cases) {
    const { highs: h, lows: l, closes, vols: v } = c
    const signals = calc.buySellPointsValues(h, l, closes, v, c.options)
    const macd = calc.macdBundle(closes), kdj = calc.kdjBundle(h, l, closes), adx = calc.adxValues(h, l, closes)
    const don = calc.donchianChannelValues(h, l), smi = calc.smiValues(h, l, closes)
    const last = Object.fromEntries(Object.entries({
      sma: calc.smaValues(closes, 20), dif: macd.dif, dea: macd.dea, k: kdj.K, d: kdj.D, rsi: calc.rsiBundle(closes),
      atr: calc.atrValues(h, l, closes), vwap: calc.vwapValues(h, l, closes, v), mfi: calc.mfiValues(h, l, closes, v),
      cmf: calc.cmfValues(h, l, closes, v), cci: calc.cciValues(h, l, closes), donUpper: don.upper, donLower: don.lower,
      adx: adx.adx, diP: adx.diP, diM: adx.diM, // 方向只有 ±1，取全程之和才能看出翻转早晚
      supertrend: [calc.supertrendValues(h, l, closes).direction.reduce((a, b) => a + b)],
      bbi: calc.bbiValues(closes), smi: smi.smi, smiSignal: smi.signal, trixSlope: calc.trixSlopeValues(closes),
      chop: calc.chopValues(h, l, closes), tema: calc.temaValues(closes), temaVel: calc.temaVelocityBundle(h, l, closes).vel,
      bias: calc.biasValues(closes, 6), roc: calc.rocValues(closes, 10), mass: calc.massIndexValues(h, l),
    }).map(([name, a]) => [name, a.at(-1)]))
    if (process.env.UPDATE_PARITY) {
      Object.assign(c, signals, { last })
      continue
    }
    assert.deepEqual(signals, { buys: c.buys, sells: c.sells }, c.name)
    assert.deepEqual(Object.keys(last), Object.keys(c.last))
    for (const [name, want] of Object.entries(c.last)) {
      if (want === null) assert.equal(last[name], null, `${c.name} ${name}`)
      else near(last[name], want)
    }
  }
  if (process.env.UPDATE_PARITY) writeFileSync(file, `[\n${cases.map(c => JSON.stringify(c)).join(',\n')}\n]\n`)
})
