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
const closedMod = await server.ssrLoadModule('/src/components/kline/closedBars.js')
const extraMod = await server.ssrLoadModule('/src/components/kline/extraSignalFamilies.js')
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
    sessionVwap: calc.sessionVwapValues(h, l, c, v, c.map((_, i) => (i < 20 ? '2026-01-02' : '2026-01-03')), c.map((close, i) => ({ close, amount: 0 }))),
    anchoredVwap: calc.anchoredVwapValues(h, l, c, v, []),
    openRange: calc.openingRangeValues(h, l, c.map((_, i) => (i < 40 ? '2026-01-02' : '2026-01-03')), '1'),
    bollStats: calc.bollingerStatsValues(c), natr: calc.natrValues(h, l, c), fisher: calc.fisherValues(h, l),
    waveTrend: calc.waveTrendValues(h, l, c), chandelier: calc.chandelierExitValues(h, l, c),
    ssl: calc.sslChannelValues(h, l, c), vixFix: calc.williamsVixFixValues(l, c), qqe: calc.qqeValues(c),
    turnover: calc.turnoverValues(c.map(() => ({ turnoverRate: '1.2' }))),
  }
  return Object.entries(out).flatMap(([name, r]) =>
    Array.isArray(r) ? [[name, r]] : Object.entries(r)
      .filter(([k]) => k !== 'spanALead' && k !== 'senkouBLead')
      .map(([k, a]) => [`${name}.${k}`, a]))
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
  assert.equal(ich.spanALead.length, 26)
  assert.equal(ich.senkouBLead.length, 26)
  near(ich.spanA[119], (ich.tenkan[93] + ich.kijun[93]) / 2)
  for (let k = 0; k < 26; k++) {
    const src = 120 - 26 + k
    near(ich.spanALead[k], (ich.tenkan[src] + ich.kijun[src]) / 2)
    let hh = -Infinity, ll = Infinity
    for (let j = src - 51; j <= src; j++) {
      if (b.highs[j] > hh) hh = b.highs[j]
      if (b.lows[j] < ll) ll = b.lows[j]
    }
    near(ich.senkouBLead[k], (hh + ll) / 2)
  }
})

test('一目未来时间：按最近间隔外推，间隔取中位数', () => {
  const times = [100, 160, 220, 280, 400]
  assert.deepEqual(timeMod.futureChartTimes(times, 3), [460, 520, 580])
  assert.deepEqual(timeMod.futureChartTimes([100], 3), [])
})

test('TTM Squeeze：肯特纳用真实波幅均线，动量是线性回归末端值', () => {
  const closes = Array.from({ length: 80 }, (_, i) => 10 + Math.sin(i / 4) * 1.2 + i * 0.01)
  const highs = closes.map((c, i) => c + 0.15 + (i % 5) * 0.02)
  const lows = closes.map((c, i) => c - 0.12 - (i % 3) * 0.02)
  const { squeeze, momentum } = calc.ttmSqueezeValues(highs, lows, closes)
  const period = 20
  const sma = (arr, i) => {
    let s = 0
    for (let j = i - period + 1; j <= i; j++) s += arr[j]
    return s / period
  }
  const tr = highs.map((h, i) => i === 0 ? h - lows[i] : Math.max(h - lows[i], Math.abs(h - closes[i - 1]), Math.abs(lows[i] - closes[i - 1])))
  const boll = calc.bollingerBands(closes, 20, 2)
  for (let i = period - 1; i < closes.length; i++) {
    const mid = sma(closes, i)
    const range = sma(tr, i)
    const on = boll.lower[i] > mid - 1.5 * range && boll.upper[i] < mid + 1.5 * range
    assert.equal(squeeze[i], on, `squeeze ${i}`)
  }
  const delta = closes.map((c, i) => {
    if (i < period - 1) return null
    let hh = -Infinity, ll = Infinity
    for (let j = i - period + 1; j <= i; j++) {
      if (highs[j] > hh) hh = highs[j]
      if (lows[j] < ll) ll = lows[j]
    }
    return c - ((hh + ll) / 2 + sma(closes, i)) / 2
  })
  // 窗口末端拟合值 = 截距 + 斜率 × (period - 1)，斜率与截距由最小二乘得到
  for (let i = period * 2 - 2; i < closes.length; i++) {
    let sx = 0, sy = 0, sxx = 0, sxy = 0
    for (let k = 0; k < period; k++) {
      const y = delta[i - period + 1 + k]
      sx += k; sy += y; sxx += k * k; sxy += k * y
    }
    const slope = (period * sxy - sx * sy) / (period * sxx - sx * sx)
    const intercept = (sy - slope * sx) / period
    near(momentum[i], intercept + slope * (period - 1), 1e-8)
  }
  assert.ok(momentum.slice(0, period * 2 - 2).every(v => v == null))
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

test('分时 VWAP 按交易日重置，锚定 VWAP 从最近转折点起算', () => {
  const highs = [10, 12, 11, 13, 20, 18]
  const lows = [9, 10, 10, 11, 16, 15]
  const closes = [10, 11, 10.5, 12, 18, 16]
  const vols = [100, 100, 100, 100, 100, 300]
  const days = ['2026-01-02', '2026-01-02', '2026-01-02', '2026-01-03', '2026-01-03', '2026-01-03']
  const rows = closes.map((close, i) => ({ close, amount: close * vols[i] }))
  const session = calc.sessionVwapValues(highs, lows, closes, vols, days, rows)
  near(session[0], 10)
  near(session[1], (10 * 100 + 11 * 100) / 200)
  near(session[3], 12)
  near(session[5], (12 * 100 + 18 * 100 + 16 * 300) / 500)

  const anchored = calc.anchoredVwapValues(highs, lows, closes, vols, rows)
  const { zigzag } = calc.zigzagValues(highs, lows, closes, 5)
  let anchor = 0
  zigzag.forEach((v, i) => { if (v != null) anchor = i })
  assert.equal(anchored[anchor - 1] ?? null, anchor === 0 ? anchored[0] : null)
  let pv = 0
  let vv = 0
  for (let i = anchor; i < closes.length; i++) {
    pv += closes[i] * vols[i]
    vv += vols[i]
    near(anchored[i], pv / vv)
  }
})

test('开盘区间在前 30 根 1 分钟线内扩展，之后保持到收盘', () => {
  const highs = Array.from({ length: 40 }, (_, i) => 10 + i * 0.1)
  const lows = highs.map(h => h - 0.2)
  const days = Array(40).fill('2026-01-02')
  const { high, low } = calc.openingRangeValues(highs, lows, days, '1')
  near(high[0], highs[0])
  near(high[10], highs[10])
  near(high[29], highs[29])
  near(high[39], highs[29])
  near(low[39], lows[0])
  assert.equal(calc.openingRangeValues(highs, lows, days, '101').high[0], null)
})

test('缺口识别向上跳空，价格回到缺口下沿视为回补', () => {
  const highs = [10, 10.2, 12, 11.5, 10.6]
  const lows = [9.5, 9.8, 11, 10.4, 9.9]
  const gaps = calc.gapEvents(highs, lows)
  assert.equal(gaps.length, 1)
  assert.equal(gaps[0].index, 2)
  assert.equal(gaps[0].dir, 1)
  assert.equal(gaps[0].filled, true)
  const openGap = calc.gapEvents([10, 12], [9.5, 11])
  assert.equal(openGap[0].filled, false)
})

test('布林 %B 在中轨为 0.5，带宽为正；NATR 与 Fisher 预热后给出有限值', () => {
  const closes = Array.from({ length: 40 }, (_, i) => 10 + Math.sin(i / 3))
  const highs = closes.map(c => c + 0.3)
  const lows = closes.map(c => c - 0.3)
  const { pctB, bandwidth } = calc.bollingerStatsValues(closes)
  const { upper, mid, lower } = calc.bollingerBands(closes, 20, 2)
  const i = 39
  near(pctB[i], (closes[i] - lower[i]) / (upper[i] - lower[i]))
  near(bandwidth[i], (upper[i] - lower[i]) / Math.abs(mid[i]) * 100)
  const natr = calc.natrValues(highs, lows, closes)
  const { fisher, trigger } = calc.fisherValues(highs, lows)
  assert.equal(natr.length, closes.length)
  assert.ok(Number.isFinite(natr[i]))
  assert.ok(Number.isFinite(fisher[i]))
  assert.ok(Number.isFinite(trigger[i]))
  assert.equal(natr[0], null)
  assert.equal(fisher[0], null)
})

test('WaveTrend 预热后 WT2 为 WT1 的 4 期均线；Chandelier 上升趋势止损在收盘下方', () => {
  const closes = Array.from({ length: 80 }, (_, i) => 10 + i * 0.15 + Math.sin(i / 4) * 0.2)
  const highs = closes.map(c => c + 0.25)
  const lows = closes.map(c => c - 0.25)
  const { wt1, wt2 } = calc.waveTrendValues(highs, lows, closes)
  const i = 79
  assert.equal(wt1.length, closes.length)
  assert.ok(Number.isFinite(wt1[i]))
  assert.ok(Number.isFinite(wt2[i]))
  near(wt2[i], (wt1[i] + wt1[i - 1] + wt1[i - 2] + wt1[i - 3]) / 4)
  assert.equal(wt1[0], null)
  assert.equal(wt2[0], null)

  const { chandelier, direction, longStop } = calc.chandelierExitValues(highs, lows, closes, 22, 3)
  assert.equal(chandelier.length, closes.length)
  assert.equal(direction[i], 1)
  assert.ok(chandelier[i] < closes[i])
  near(chandelier[i], longStop[i])
  assert.equal(chandelier[0], null)
  assert.equal(direction[0], 0)
})

test('SSL 上升趋势翻多；Vix Fix 急跌给出恐慌柱；QQE 预热后有跟踪线', () => {
  const closes = Array.from({ length: 90 }, (_, i) => 10 + i * 0.12)
  const highs = closes.map(c => c + 0.2)
  const lows = closes.map(c => c - 0.2)
  const { hlv, sslUp, sslDown } = calc.sslChannelValues(highs, lows, closes, 10)
  assert.equal(hlv[89], 1)
  assert.ok(sslUp[89] > sslDown[89])

  const crashCloses = Array.from({ length: 80 }, (_, i) => (i < 70 ? 20 : 20 - (i - 69) * 1.2))
  const crashLows = crashCloses.map(c => c - 0.3)
  const { wvf, alert } = calc.williamsVixFixValues(crashLows, crashCloses)
  assert.ok(Number.isFinite(wvf[79]))
  assert.ok(alert[79] === true || alert.slice(70).some(Boolean))

  const { qqe, trail } = calc.qqeValues(closes)
  assert.ok(Number.isFinite(qqe[89]))
  assert.ok(Number.isFinite(trail[89]))
})

test('支撑阻力通道能收出区间；流动性摆动在刺穿后标记已扫', () => {
  const highs = []
  const lows = []
  const opens = []
  const closes = []
  for (let i = 0; i < 80; i++) {
    const wave = 10 + Math.sin(i / 3) * 1.2
    opens.push(wave)
    closes.push(wave + 0.05)
    highs.push(wave + 0.3)
    lows.push(wave - 0.3)
  }
  const { channels } = calc.srChannelValues(highs, lows)
  assert.ok(channels.length >= 1)
  assert.ok(channels[0].top >= channels[0].bot)

  highs[40] = 14
  lows[40] = 13.4
  opens[40] = 13.6
  closes[40] = 13.7
  highs[50] = 14.4
  const { zones } = calc.liquiditySwingValues(opens, highs, lows, closes, 5)
  const swingHigh = zones.find(z => z.idx === 40 && !z.bull)
  assert.ok(swingHigh)
  assert.equal(swingHigh.swept, true)
  assert.equal(swingHigh.sweepIdx, 50)
})

test('SMC 收盘突破记为 BOS/CHoCH，并在突破前生成订单块', () => {
  const closes = []
  const opens = []
  const highs = []
  const lows = []
  const push = (o, h, l, c) => {
    opens.push(o); highs.push(h); lows.push(l); closes.push(c)
  }
  // 先做出可确认的摆动高/低，再收盘升破前高，随后收盘跌破前低
  const path = [
    [10, 10.2, 9.8, 10.1],
    [10.1, 10.4, 10.0, 10.3],
    [10.3, 10.8, 10.2, 10.7],
    [10.7, 11.4, 10.6, 11.2],
    [11.2, 12.0, 11.1, 11.8], // swing high candidate
    [11.8, 11.9, 11.2, 11.3],
    [11.3, 11.4, 10.8, 10.9],
    [10.9, 11.0, 10.4, 10.5],
    [10.5, 10.6, 9.9, 10.1], // swing low candidate
    [10.1, 10.5, 10.05, 10.4],
    [10.4, 10.9, 10.3, 10.8],
    [10.8, 11.3, 10.7, 11.2],
    [11.2, 11.7, 11.1, 11.6],
    [11.6, 12.4, 11.5, 12.3], // close breaks prior swing high
    [12.3, 12.6, 12.0, 12.4],
    [12.4, 12.5, 11.8, 11.9],
    [11.9, 12.0, 11.3, 11.4],
    [11.4, 11.5, 10.4, 10.5], // swing low after the rally
    [10.5, 10.8, 10.45, 10.7],
    [10.7, 10.9, 10.5, 10.6],
    [10.6, 10.7, 9.5, 9.6], // close breaks the later swing low
    [9.6, 9.8, 9.3, 9.4],
    [9.4, 9.6, 9.1, 9.2],
  ]
  for (const row of path) push(...row)
  const smc = calc.smcValues(highs, lows, closes, opens, 2, 2)
  const breaks = [...smc.bosLines, ...smc.chochLines, ...smc.swingBosLines, ...smc.swingChochLines]
  assert.ok(breaks.some(b => b.bull && b.toIdx === 13), '应收盘升破记为多头结构突破')
  assert.ok(breaks.some(b => !b.bull && b.toIdx === 20), '应收盘跌破记为空头结构突破')
  assert.ok(breaks.some(b => !b.bull && b.type === 'choch'), '多头之后的反向跌破应为 CHoCH')
  assert.ok(smc.orderBlocks.length >= 1)
  assert.ok(smc.orderBlocks.every(o => o.top >= o.bot))
  assert.ok(smc.swingHighPoints.length >= 1)
  assert.ok(smc.swingLowPoints.length >= 1)
  assert.equal(smc.swingTrend, -1)
  const lastBull = [...smc.swingBosLines, ...smc.swingChochLines, ...smc.bosLines, ...smc.chochLines]
    .filter(b => b.bull)
    .at(-1)
  if (lastBull) {
    const ob = smc.orderBlocks.find(o => o.breakIdx === lastBull.toIdx && o.bull)
    assert.ok(ob)
    assert.ok(ob.idx < lastBull.toIdx)
  }
})

test('资金费率按不超过当前 K 线时间的最近一点对齐', () => {
  const aligned = calc.alignStepSeries([100, 150, 200, 260], [
    { timeSec: 120, value: 0.01 },
    { timeSec: 240, value: -0.02 },
  ])
  assert.deepEqual(aligned, [null, 0.01, 0.01, -0.02])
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

test('未收盘 K 线会被丢掉，收盘后保留', () => {
  const cryptoOpen = Date.parse('2026-12-26T13:00:00+08:00')
  assert.equal(closedMod.isBarForming('2026-12-26 13:00', '1', 'ok:BTC-USDT-SWAP', cryptoOpen + 30_000), true)
  assert.equal(closedMod.isBarForming('2026-12-26 13:00', '1', 'ok:BTC-USDT-SWAP', cryptoOpen + 60_000), false)

  const ashareEnd = Date.parse('2026-12-26T13:01:00+08:00')
  assert.equal(closedMod.isBarForming('2026-12-26 13:01', '1', '600519.SH', ashareEnd - 1_000), true)
  assert.equal(closedMod.isBarForming('2026-12-26 13:01', '1', '600519.SH', ashareEnd), false)

  const beforeClose = Date.parse('2026-12-25T14:59:00+08:00')
  const afterClose = Date.parse('2026-12-25T15:00:00+08:00')
  assert.equal(closedMod.isBarForming('2026-12-25', '101', '600519.SH', beforeClose), true)
  assert.equal(closedMod.isBarForming('2026-12-25', '101', '600519.SH', afterClose), false)

  const rows = [{ day: '2026-12-26 13:00' }, { day: '2026-12-26 13:01' }]
  const kept = closedMod.dropFormingRows(rows, '1', 'ok:BTC-USDT-SWAP', Date.parse('2026-12-26T13:01:30+08:00'))
  assert.equal(kept.length, 1)
  assert.equal(kept[0].day, '2026-12-26 13:00')
})

test('开盘区间突破与 Fisher 穿越只看已收盘序列', () => {
  const highs = []
  const lows = []
  const closes = []
  const days = []
  for (let i = 0; i < 40; i++) {
    const base = 10 + (i < 30 ? 0 : (i - 30) * 0.4)
    highs.push(base + 0.2)
    lows.push(base - 0.2)
    closes.push(base)
    days.push('2026-12-26')
  }
  // 前 30 根构成 1 分钟开盘区间，之后收盘抬升并在最后一根突破上沿
  closes[38] = 10.1
  closes[39] = 10.8
  highs[39] = 10.9
  const orb = extraMod.detectOpenRangeBreak(highs, lows, closes, days, '1')
  assert.equal(orb?.kind, 'buy')

  const fisherHit = extraMod.detectFisherCross(highs, lows)
  assert.ok(fisherHit == null || fisherHit.kind === 'buy' || fisherHit.kind === 'sell')

  // 突破发生在前一根时，最新一根没有再次上穿，仍应补报
  closes[37] = 10.1
  closes[38] = 10.8
  highs[38] = 10.9
  closes[39] = 10.9
  highs[39] = 11.0
  const lagged = extraMod.detectOpenRangeBreak(highs, lows, closes, days, '1')
  assert.equal(lagged?.kind, 'buy')
  assert.equal(lagged?.i, 38)
})

test('周线和加密日线按各自收盘时刻判断', () => {
  const mondayMorning = Date.parse('2026-12-28T10:00:00+08:00')
  assert.equal(closedMod.isBarForming('2026-12-25', '102', '600519.SH', mondayMorning), false)
  assert.equal(closedMod.isBarForming('2026-12-25', '102', '600519.SH', Date.parse('2026-12-25T14:59:00+08:00')), true)
  assert.equal(closedMod.isBarForming('2026-12-25', '102', '600519.SH', Date.parse('2026-12-25T15:00:00+08:00')), false)

  const okxAfterMidnight = Date.parse('2026-12-27T00:30:00+08:00')
  assert.equal(closedMod.isBarForming('2026-12-26', '101', 'ok:BTC-USDT-SWAP', okxAfterMidnight), false)
  assert.equal(closedMod.isBarForming('2026-12-26', '101', 'bn:BTCUSDT', okxAfterMidnight), true)
  assert.equal(closedMod.isBarForming('2026-12-26', '101', 'bn:BTCUSDT', Date.parse('2026-12-27T08:00:00+08:00')), false)

  assert.equal(closedMod.isBarForming('2026-12-21', '102', 'bn:BTCUSDT', Date.parse('2026-12-26T12:00:00+08:00')), true)
  assert.equal(closedMod.isBarForming('2026-12-21', '102', 'bn:BTCUSDT', Date.parse('2026-12-28T08:00:00+08:00')), false)
})

test('资金费率只在进入极值时提醒，持仓量不变不算背离', () => {
  const entered = extraMod.detectFundingExtreme([
    { timeSec: 1, value: 0.01 },
    { timeSec: 2, value: 0.08 },
  ])
  assert.equal(entered?.kind, 'sell')
  const stayed = extraMod.detectFundingExtreme([
    { timeSec: 2, value: 0.08 },
    { timeSec: 3, value: 0.09 },
  ])
  assert.equal(stayed, null)
  const flatOi = extraMod.detectOiDivergence([10, 11, 12], [100, 100, 100])
  assert.equal(flatOi, null)
  const diverge = extraMod.detectOiDivergence([10, 11, 12], [100, 110, 90])
  assert.equal(diverge?.kind, 'sell')
})

test('WaveTrend 极值交叉可作为买卖点路由，默认 15 路不含该路由', () => {
  assert.equal(calc.waveTrendExtremeSide([-60, -56], [-58, -57], 1), 'buy')
  assert.equal(calc.waveTrendExtremeSide([58, 56], [55, 57], 1), 'sell')
  assert.equal(calc.waveTrendExtremeSide([-40, -30], [-42, -35], 1), null)
  assert.equal(calc.waveTrendExtremeSide([-56, -58], [-57, -56], 1), null)
  assert.ok(calc.isWaveTrendOnlyReasons(['WT超卖金叉']))
  assert.ok(calc.isWaveTrendOnlyReasons(['WT超买死叉']))
  assert.ok(!calc.isWaveTrendOnlyReasons(['WT超卖金叉', 'RSI上穿30']))
  assert.ok(!calc.isWaveTrendOnlyReasons([]))

  const closes = []
  for (let i = 0; i < 80; i++) {
    if (i < 40) closes.push(100)
    else if (i < 55) closes.push(100 - (i - 40) * 8)
    else closes.push(20 + (i - 55) * 3)
  }
  const highs = closes.map((c, i) => c + (i < 55 ? 0.4 : 1.8))
  const lows = closes.map((c, i) => c - (i < 55 ? 1.8 : 0.4))
  const vols = closes.map((_, i) => 1000 + (i % 5) * 200)
  const all = calc.buySellPointsValues(highs, lows, closes, vols, { minScore: 1, minGroups: 1, intraday: true })
  const reasonsAll = [...all.buys, ...all.sells].flatMap((p) => p.reasons || [])
  assert.ok(reasonsAll.every((r) => r !== 'WT超卖金叉' && r !== 'WT超买死叉'), reasonsAll.join(','))

  const wt = calc.buySellPointsValues(highs, lows, closes, vols, {
    minScore: 1, minGroups: 1, intraday: true, routes: ['waveTrend'], mode: 'any',
  })
  const reasons = [...wt.buys, ...wt.sells].flatMap((p) => p.reasons || [])
  assert.ok(reasons.length > 0, '急跌后反弹应出现 WaveTrend 极值交叉')
  assert.ok(reasons.every((r) => r === 'WT超卖金叉' || r === 'WT超买死叉'), reasons.join(','))
  assert.ok(wt.buys.some((p) => (p.reasons || []).includes('WT超卖金叉')))
})

test('买卖点指定路由后不再计入未选路由', () => {
  const closes = []
  for (let i = 0; i < 80; i++) closes.push(100 + Math.sin(i / 4) * 8 + (i % 9 === 0 ? -6 : 0))
  const highs = closes.map((c) => c + 1.2)
  const lows = closes.map((c) => c - 1.2)
  const vols = closes.map((_, i) => 1000 + (i % 5) * 400)
  const all = calc.buySellPointsValues(highs, lows, closes, vols, { minScore: 1, minGroups: 1, intraday: true })
  const rsiOnly = calc.buySellPointsValues(highs, lows, closes, vols, {
    minScore: 1, minGroups: 1, intraday: true, routes: ['rsiCross'], mode: 'any',
  })
  const reasons = [...rsiOnly.buys, ...rsiOnly.sells].flatMap((p) => p.reasons || [])
  assert.ok(reasons.every((r) => r === 'RSI上穿30' || r === 'RSI下穿70'), reasons.join(','))
  assert.ok(all.buys.length + all.sells.length >= rsiOnly.buys.length + rsiOnly.sells.length)
})

test('SMC v2：订单块质量、扫流动性回收与信号引擎输出', () => {
  // 等高/等低流动性：两个等低点后影线扫掉并收盘收回 → 扫 EQL 回收事件
  {
    const lows = [105, 104, 103, 102, 101, 100.0, 101.5, 102, 102.5, 101.8, 100.6, 100.02, 101.2, 101.0, 99.8, 101.5, 102.0, 102.5]
    const closes = lows.map((v, i) => (i === 14 ? 102.4 : v + 1.4))
    const highs = lows.map((v, i) => Math.max(v, closes[i]) + (i === 14 ? 1.2 : 0.6))
    const opens = closes.map((c) => c)
    const smc = calc.smcValues(highs, lows, closes, opens, 2, 2)
    assert.ok(smc.equalLows.some((e) => e.reclaimed && e.sweepIdx === 14), JSON.stringify(smc.equalLows))
    assert.ok(smc.events.some((ev) => ev.type === 'sweep_reclaim' && ev.kind === 'EQL' && ev.idx === 14))
  }
  // 趋势+回调波段数据：OB 质量 0~100、量比有效，信号引擎输出有效多空价位
  {
    const closes = []
    for (let i = 0; i < 160; i++) closes.push(100 + Math.sin(i / 5) * 10 + i * 0.12)
    const opens = closes.slice()
    const highs = closes.map((c) => c + 0.25)
    const lows = closes.map((c) => c - 0.25)
    const vols = closes.map((_, i) => 1000 + (i % 7) * 300 + (i % 23 === 0 ? 2500 : 0))
    const smc = calc.smcValues(highs, lows, closes, opens, 3, 8, { volumes: vols })
    assert.ok(smc.orderBlocks.length >= 1)
    assert.ok(smc.orderBlocks.every((ob) => ob.quality >= 0 && ob.quality <= 100 && typeof ob.fvgOverlap === 'boolean'))
    assert.ok(smc.orderBlocks.some((ob) => ob.volRatio > 0))
    assert.ok(Array.isArray(smc.events) && Array.isArray(smc.breakers))
    const sig = calc.smcSignalValues(highs, lows, closes, opens, vols, {
      internalLen: 3, swingLen: 8, minScore: 30, closedIdx: 158,
    })
    assert.ok(sig.buys.length + sig.sells.length >= 1)
    for (const pt of sig.buys) {
      assert.ok(pt.score >= 30 && pt.score <= 100)
      assert.ok(pt.reasons.length >= 1)
      assert.ok(pt.tp1 > pt.entry && pt.entry > pt.stop, `buy ${pt.entry}/${pt.stop}/${pt.tp1}`)
    }
    for (const pt of sig.sells) {
      assert.ok(pt.tp1 < pt.entry && pt.entry < pt.stop, `sell ${pt.entry}/${pt.stop}/${pt.tp1}`)
    }
    assert.ok(sig.latest && sig.latest.bullScore >= 0 && sig.latest.bearScore >= 0)
  }
})
