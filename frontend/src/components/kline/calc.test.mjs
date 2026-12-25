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
const barsMod = await server.ssrLoadModule('/src/components/kline/bars.ts')
const chipMod = await server.ssrLoadModule('/src/components/kline/chip.ts')
const timeMod = await server.ssrLoadModule('/src/components/kline/time.ts')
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

test('神奇九转：连涨 9 根为卖出计数，连跌 9 根为买入计数，9 之后不重复标 9', () => {
  const up = calc.tdSequentialValues(Array.from({ length: 24 }, (_, i) => 10 + i))
  assert.deepEqual(up.sell.slice(4, 13), [1, 2, 3, 4, 5, 6, 7, 8, 9])
  assert.ok(up.sell.slice(13).every(v => v === 0), `连续上涨不应重复标 9: ${up.sell}`)
  assert.ok(up.buy.every(v => v === 0))

  const down = calc.tdSequentialValues(Array.from({ length: 24 }, (_, i) => 100 - i))
  assert.deepEqual(down.buy.slice(4, 13), [1, 2, 3, 4, 5, 6, 7, 8, 9])
  assert.ok(down.buy.slice(13).every(v => v === 0), `连续下跌不应重复标 9: ${down.buy}`)
  assert.ok(down.sell.every(v => v === 0))

  // 中途打断后重新从 1 开始
  const mix = calc.tdSequentialValues([10, 10, 10, 10, 11, 12, 13, 10, 9, 8, 7])
  assert.deepEqual(mix.sell.slice(4, 9), [1, 2, 3, 0, 0])
  assert.deepEqual(mix.buy.slice(8, 11), [1, 2, 3])
})

test('一目均衡：先行带 A/B 右移 26 根，迟行左移 26 根', () => {
  const b = bars(Array.from({ length: 120 }, (_, i) => 10 + Math.sin(i / 5) * 2))
  const ich = calc.ichimokuValues(b.highs, b.lows, b.closes)
  assert.equal(ich.spanA.findIndex(v => v != null), 25 + 26)
  assert.equal(ich.senkouB.findIndex(v => v != null), 51 + 26)
  for (let i = 52; i < 120; i++) near(ich.spanA[i], (ich.tenkan[i - 26] + ich.kijun[i - 26]) / 2)
  for (let i = 0; i < 120 - 26; i++) assert.equal(ich.chikou[i], b.closes[i + 26])
  assert.ok(ich.chikou.slice(120 - 26).every(v => v === null))
})

test('威斯波浪：相邻波段不重叠，锚点成交量不被重复计入也不覆盖上一段峰值', () => {
  const zz = { zigzag: [10, null, 8, null, null], directions: [1, 0, -1, 0, 0] }
  const { wave, colors } = calc.weisWaveValues([1, 2, 3, 4, 5], zz)
  assert.deepEqual(wave, [1, 2, 5, 4, 9])
  assert.deepEqual(colors, [1, -1, -1, 1, 1])
})

test('ZigZag：快速来回反转时不丢极值、锚点严格高低交替', () => {
  // 0 高 100 → 1 跌 6% 转空 → 3 反弹 5.9% 转多 → 4 又跌 5.6% 转空 → 5 创新低
  const highs = [100, 98, 95, 99, 98.5, 95]
  const lows = [99, 94, 93.5, 94.5, 93.5, 92]
  const closes = [99.5, 94.5, 94.8, 98, 93.8, 92.5]
  const { zigzag, directions } = calc.zigzagValues(highs, lows, closes, 5)
  assert.deepEqual(zigzag.filter(v => v != null), [100, 93.5, 99, 92])
  assert.deepEqual(directions.filter(v => v !== 0), [1, -1, 1, -1])
  // 前复权负价格：整体平移不应改变波段结构，输出还原到原始价位
  const neg = calc.zigzagValues(highs.map(v => v - 200), lows.map(v => v - 200), closes.map(v => v - 200), 5)
  assert.deepEqual(neg.directions.filter(v => v !== 0), [1, -1, 1, -1])
  assert.deepEqual(neg.zigzag.filter(v => v != null).map(v => Math.round(v * 10) / 10), [-100, -106.5, -101, -108])
})

test('振幅缺省时按昨收计算，首根才退回开盘价', () => {
  const ex = barsMod.extractOHLCV([
    { day: '2026-01-02', open: 10, high: 11, low: 9, close: 10.5, volume: 100 },
    { day: '2026-01-03', open: 20, high: 22, low: 18, close: 21, volume: 100 },
    { day: '2026-01-04', open: 21, high: 22, low: 20, close: 21, volume: 100, amplitude: '5.5' },
  ])
  const { amplitudes, rows } = ex
  near(amplitudes[0], 20)
  near(amplitudes[1], 4 / 10.5 * 100)
  near(amplitudes[2], 5.5)
  // rows 与 times 等长、同序，供获利盘等需要原始字段的指标按索引对齐
  assert.equal(rows.length, ex.times.length)
  assert.deepEqual(rows.map(r => r.day), ['2026-01-02', '2026-01-03', '2026-01-04'])
  // 空串字段必须按缺失丢弃，不能经 Number('') 变成 0 价 K 线
  const ex2 = barsMod.extractOHLCV([
    { day: '2026-01-02', open: '', high: '', low: '', close: '', volume: '' },
    { day: '2026-01-03', open: '10', high: '11', low: '9', close: '10.5', volume: '100' },
  ])
  assert.equal(ex2.times.length, 1)
  assert.equal(ex2.closes[0], 10.5)
  assert.equal(ex2.vols[0], 100)
})

test('枢轴点：日内周期取上一交易日聚合高低收，日线及以上取前一根', () => {
  const highs = [11, 12, 13, 20]
  const lows = [9, 8, 10, 18]
  const closes = [10, 10.5, 11, 19]
  // 日内：首日（两根）无昨收不输出；次日两根统一沿用首日聚合 H=12 / L=8 / C=10.5
  const intraday = calc.pivotPointsValues(highs, lows, closes, ['2026-01-02', '2026-01-02', '2026-01-03', '2026-01-03'])
  assert.equal(intraday.pp[0], null)
  assert.equal(intraday.pp[1], null)
  near(intraday.pp[2], (12 + 8 + 10.5) / 3)
  near(intraday.pp[3], (12 + 8 + 10.5) / 3)
  near(intraday.s1[3], 2 * ((12 + 8 + 10.5) / 3) - 12)
  near(intraday.r2[3], (12 + 8 + 10.5) / 3 + (12 - 8))
  // 日线：每根一个交易日 → 次日用前一根 H/L/C（与旧行为一致）
  const daily = calc.pivotPointsValues(highs, lows, closes, ['2026-01-02', '2026-01-03', '2026-01-04', '2026-01-05'])
  near(daily.pp[1], (11 + 9 + 10) / 3)
  near(daily.pp[2], (12 + 8 + 10.5) / 3)
  near(calc.pivotPointsValues(highs, lows, closes).pp[1], (11 + 9 + 10) / 3)
})

test('时间解析：斜杠日期、紧凑 8 位日期与横线日期同口径', () => {
  assert.equal(timeMod.extractYmdDatePart('2026/12/25 09:30'), '2026-12-25')
  assert.equal(timeMod.extractYmdDatePart('20261225'), '2026-12-25')
  assert.equal(timeMod.toChartTime('20261225'), timeMod.toChartTime('2026-12-25'))
  assert.equal(timeMod.toChartTime('2026/12/25'), timeMod.toChartTime('2026-12-25'))
  assert.ok(timeMod.sortKey('2026/12/25') > 0)
})

test('筹码成本中枢兼容成交量单位为手或股', () => {
  const base = { open: 10, high: 10.1, low: 9.9, close: 10 }
  near(chipMod.chipBarCostCenter({ ...base, volume: 100000, amount: 1000000 }), 10) // 股
  near(chipMod.chipBarCostCenter({ ...base, volume: 1000, amount: 1000000 }), 10) // 手（×100 后落在区间内）
  near(chipMod.chipBarCostCenter({ ...base, volume: 100000, amount: 1005000 }), 10.05) // 区间内直接用 VWAP
  near(chipMod.chipBarCostCenter({ high: 10.1, low: 9.9, close: 10 }), 10) // 无成交额退典型价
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
