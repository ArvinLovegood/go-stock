import { computed, reactive, ref } from 'vue'
import { GetStockOrderFlow, GetStockOrderFlowPriceDist } from '../../../wailsjs/go/main/StockService'
import { playTemaConfirmAlertTone } from './alertSound'
import { extractYmdDatePart, formatYmdCompactShanghai, toChartTime } from './time'

/**
 * 订单流窗格 + 分笔筹码分布：拉取、按周期聚合、热力图、悬停统计。
 * 开关 ref 仍由主图持有，便于指标设置持久化与 primitive 同步。
 */
export function useKlineOrderFlow({
  getCode,
  getMergedRawRows,
  mergedRawRowsVersion,
  activeKlt,
  showOrderFlow,
  showChipDist,
  showVolumeProfile,
  getDefaultLatestRawRow,
  message,
  syncIndicators,
  getVolumeProfileBars,
  requestChipDistRedraw,
  requestVolumeProfileRedraw,
  syncChipDistPrimitive,
}) {
  const orderFlowLoading = ref(false)
  const orderFlowError = ref('')
  const orderFlowResult = ref(null)
  let orderFlowReqSeq = 0
  let orderFlowLastSig = ''
  let orderFlowLastFetchAt = 0
  /** 按日缓存（历史日期逐笔不可变）：轮询/重开时只拉缺失日期，当日数据始终实时拉取 */
  const orderFlowDayCache = new Map()
  let orderFlowCacheCode = ''
  /** 主图当前可见逻辑区间（跟随拖动/缩放更新），用于头部统计按可见范围计算 */
  const orderFlowVisibleRange = ref(null)
  /** 十字光标悬停 K 柱对应的订单流桶（离开/空白时为 null，回退显示可见范围统计） */
  const orderFlowHoverBucket = ref(null)
  /** 订单流衍生指标开关（买压线/脉冲/吸收/失衡/背离，持久化到 localStorage） */
  const ORDER_FLOW_DERIVED_KEY = 'orderflow-derived-toggles'
  const orderFlowDerived = reactive({ bp: true, burst: true, absorption: true, imbalance: true, divergence: true })
  try {
    const savedDerived = JSON.parse(localStorage.getItem(ORDER_FLOW_DERIVED_KEY) || '{}')
    for (const k of Object.keys(orderFlowDerived)) if (typeof savedDerived[k] === 'boolean') orderFlowDerived[k] = savedDerived[k]
  } catch {}
  function setOrderFlowDerived(key, v) {
    orderFlowDerived[key] = v
    try { localStorage.setItem(ORDER_FLOW_DERIVED_KEY, JSON.stringify({ ...orderFlowDerived })) } catch {}
    // 重建订单流窗格以应用开关
    syncIndicators()
  }
  /** 订单流新信号提示音（开关持久化） */
  const ORDER_FLOW_ALERT_KEY = 'orderflow-alert-sound'
  const orderFlowAlertSound = ref(false)
  try { orderFlowAlertSound.value = localStorage.getItem(ORDER_FLOW_ALERT_KEY) === '1' } catch {}
  function toggleOrderFlowAlertSound(v) {
    orderFlowAlertSound.value = v
    try { localStorage.setItem(ORDER_FLOW_ALERT_KEY, v ? '1' : '0') } catch {}
  }
  /** 已提醒过的信号去重（code|日期|时段|信号组合） */
  const orderFlowAlerted = new Set()
  /** 订单流新信号（最新柱脉冲/吸收/背离）提示音+轻提示；仅在开启「音开」时生效 */
  function checkOrderFlowAlert(code, buckets) {
    if (!orderFlowAlertSound.value || !buckets.length) return
    const last = buckets[buckets.length - 1]
    if (!last || last.time == null) return
    const signals = []
    if (last.burst === 1) signals.push('大买脉冲')
    else if (last.burst === -1) signals.push('大卖脉冲')
    if (last.absorption === 1) signals.push(`看涨吸收${last.absorptionStrength != null ? last.absorptionStrength + '%' : ''}`)
    else if (last.absorption === -1) signals.push(`看跌吸收${last.absorptionStrength != null ? last.absorptionStrength + '%' : ''}`)
    if (last.divergence === 1) signals.push('底背离')
    else if (last.divergence === -1) signals.push('顶背离')
    if (!signals.length) return
    const dedupKey = `${code}|${last.datePart}|${last.timePart || ''}|${signals.join(',')}`
    if (orderFlowAlerted.has(dedupKey)) return
    orderFlowAlerted.add(dedupKey)
    const bullish = last.burst === 1 || last.absorption === 1 || last.divergence === 1
    try { playTemaConfirmAlertTone(bullish ? 'buy' : 'sell') } catch {}
    message.warning(`[订单流] ${last.datePart} ${last.timePart || ''} ${signals.join(' / ')}`)
  }
  /** 当日分钟订单流（实时拉取不进缓存，供热力图合并展示） */
  const orderFlowTodayMinutes = ref(null)
  // ===== 时段热力图（近N交易日 × 30分钟时段 的净 Delta 矩阵） =====
  const showOrderFlowHeatmap = ref(false)
  const orderFlowHeatmapData = ref(null)
  // 时段桶起始时间；表头显示为区间（如 10:00-10:30）；首列=开盘集合竞价（09:25 一次性撮合），末列=收盘集合竞价
  const OF_HEAT_SLOTS = ['09:30', '10:00', '10:30', '11:00', '11:30', '13:00', '13:30', '14:00', '14:30', '15:00']
  const OF_HEAT_SLOT_LABELS = ['09:25开盘', '09:30-10:00', '10:00-10:30', '10:30-11:00', '11:00-11:30', '11:30-12:00', '13:00-13:30', '13:30-14:00', '14:00-14:30', '14:30-15:00', '15:00收盘']
  // 桶索引：0=09:25开盘竞价，1~10 与 OF_HEAT_SLOTS 一一对应
  const OF_HEAT_AUCTION_OPEN_IDX = 0
  function orderFlowHeatSlotIdx(timeStr) {
    const m = String(timeStr || '').match(/^(\d{1,2}):(\d{2})/)
    if (!m) return -1
    // 注意：正则捕获组是字符串，必须显式转数字——`m[1]*60 + m[2]` 会因 + 触发字符串拼接（540+"31"="54031"）
    const mins = Number(m[1]) * 60 + Number(m[2])
    if (mins >= 565 && mins < 570) return OF_HEAT_AUCTION_OPEN_IDX   // 09:25 开盘集合竞价（一次性撮合大单）
    if (mins < 570) return -1                       // 其余盘前（09:15~09:24 委托不含成交、更早）
    if (mins < 690) return 1 + Math.min(3, Math.floor((mins - 570) / 30))  // 09:30~11:25 → 桶1~4
    if (mins < 720) return 5                        // 11:30
    if (mins < 780) return -1                       // 午休
    if (mins < 900) return Math.min(9, 6 + Math.floor((mins - 780) / 30)) // 13:00~14:59 → 桶6~9
    return 10                                       // 15:00 收盘集合竞价
  }
  function openOrderFlowHeatmap() {
    const dates = []
    for (const key of orderFlowDayCache.keys()) {
      const d = key.slice(key.indexOf('|') + 1)
      if (d && !dates.includes(d)) dates.push(d)
    }
    dates.sort()
    const today = formatYmdCompactShanghai(Date.now())
    const todayRows = orderFlowTodayMinutes.value && orderFlowTodayMinutes.value.length ? orderFlowTodayMinutes.value : null
    if (todayRows && !dates.includes(today)) dates.push(today)
    const rows = []
    let maxAbs = 0
    let maxAuction = 0
    for (const d of dates) {
      const cells = new Array(OF_HEAT_SLOT_LABELS.length).fill(0)
      const slotAmounts = new Array(OF_HEAT_SLOT_LABELS.length).fill(0)
      const slotVols = new Array(OF_HEAT_SLOT_LABELS.length).fill(0)
      let dayAmount = 0
      let dayVol = 0
      const src = d === today ? todayRows : orderFlowDayCache.get(`${orderFlowCacheCode}|${d}`)
      for (const m of src || []) {
        const idx = orderFlowHeatSlotIdx(m.time)
        if (idx >= 0) {
          cells[idx] += m.delta || 0
          slotAmounts[idx] += m.amount || 0
          slotVols[idx] += (m.buyVol || 0) + (m.sellVol || 0)
          dayAmount += m.amount || 0
          dayVol += (m.buyVol || 0) + (m.sellVol || 0)
        }
      }
      // 时段均价（VWAP，供悬停估算成交额）；日均价同理
      const avgPrices = slotVols.map((v, i) => (v > 0 ? slotAmounts[i] / v : 0))
      const dayAvgPrice = dayVol > 0 ? dayAmount / dayVol : 0
      // 当日净量 = 全时段净 Delta 合计
      let total = 0
      for (const v of cells) total += v
      for (const v of cells) if (Math.abs(v) > maxAbs) maxAbs = Math.abs(v)
      if (Math.abs(total) > maxAbs) maxAbs = Math.abs(total)
      // 竞价两列（开盘/收盘）成交额标尺：撮合成交无主动方向，净 Delta 恒为 0，改显示成交额
      for (const idx of [OF_HEAT_AUCTION_OPEN_IDX, OF_HEAT_SLOT_LABELS.length - 1]) {
        if (slotAmounts[idx] > maxAuction) maxAuction = slotAmounts[idx]
      }
      rows.push({ date: d, cells, total, avgPrices, dayAvgPrice, slotAmounts })
    }
    // 倒序：最新交易日排最上面，便于优先看近期主力行为
    rows.reverse()
    if (!rows.length || !maxAbs) {
      message.info('暂无订单流历史数据（请先在盘中展开订单流加载）')
      return
    }
    orderFlowHeatmapData.value = { slots: OF_HEAT_SLOT_LABELS, rows, maxAbs, maxAuction }
    showOrderFlowHeatmap.value = true
  }


  // ===== 筹码分布（分笔口径）：按日价位档缓存 + 随主图可见范围聚合 =====
  // 数据源：GetStockOrderFlowPriceDist（逐笔按成交价聚合，历史落库缓存）；无分笔数据的日期用K线OHLC近似补齐
  const chipDistDayCache = new Map() // `${code}|${date}` → undefined=未拉取 / null=无数据（负缓存） / [{price,buyVol,sellVol}]
  let chipDistCacheCode = ''
  let chipDistLastSig = ''
  let chipDistLastFetchAt = 0
  let chipDistReqSeq = 0
  let chipDistInFlight = false // 防重入：进行中不再触发，避免 seq 竞态反复作废在飞批次
  const chipDistVersion = ref(0) // 每批数据到达后递增，触发聚合缓存失效
  const chipDistAggCache = { key: '', data: null }
  /** 十字光标悬停的K柱索引（null=未悬停，筹码统计到可见范围末尾）；悬停时统计到该柱为止 */
  const chipHoverIndex = ref(null)
  /** VPVR 悬停K柱索引（悬停时成交量分布统计截止到该柱） */
  const vpvrHoverIndex = ref(null)

  /** chart time → bar 索引（二分查找，未命中返回 null） */
  function chipDistIndexForTime(t) {
    const bars = getVolumeProfileBars()
    if (!bars || !bars.times || !bars.times.length || t == null) return null
    const times = bars.times
    let lo = 0
    let hi = times.length - 1
    while (lo <= hi) {
      const mid = (lo + hi) >> 1
      if (times[mid] === t) return mid
      if (times[mid] < t) lo = mid + 1
      else hi = mid - 1
    }
    return null
  }

  /** 悬停K柱变化 → 更新筹码统计截止索引并重绘 */
  function updateChipDistHover(t) {
    if (!showChipDist.value) return
    const idx = t == null ? null : chipDistIndexForTime(t)
    if ((chipHoverIndex.value ?? null) === (idx ?? null)) return
    chipHoverIndex.value = idx
    chipDistAggCache.key = '' // 截止索引变了，聚合缓存失效
    requestChipDistRedraw()
  }

  /** 悬停K柱变化 → 更新 VPVR 统计截止索引并重绘（与筹码分布一致：悬停时统计到该柱为止） */
  function updateVpvrHover(t) {
    if (!showVolumeProfile.value) return
    const idx = t == null ? null : chipDistIndexForTime(t)
    if ((vpvrHoverIndex.value ?? null) === (idx ?? null)) return
    vpvrHoverIndex.value = idx
    requestVolumeProfileRedraw()
  }

  /** 主图可见bar区间 [i0,i1] → 价位档聚合（分笔精确 + K线近似混合）；供 chipDistPrimitive 每帧调用 */
  function getChipData(i0, i1) {
    if (!showChipDist.value || !orderFlowAvailable.value) return null
    const bars = getVolumeProfileBars()
    if (!bars || !bars.times || !bars.days) return null
    const code = String(getCode() || '').trim()
    if (!code) return null
    const len = bars.times.length
    if (i1 > len - 1) i1 = len - 1
    if (i1 < i0 || i0 < 0) return null
    // 悬停K柱时筹码统计到该柱为止（经典筹码分布行为）；未悬停用可见范围末尾
    const hoverIdx = chipHoverIndex.value
    const effI1 = hoverIdx != null && hoverIdx >= i0 && hoverIdx <= i1 ? hoverIdx : i1
    const cacheKey = `${mergedRawRowsVersion.value}|${code}|${i0}|${effI1}|${chipDistVersion.value}`
    if (chipDistAggCache.key === cacheKey) return chipDistAggCache.data

    const levels = new Map()
    const exactDates = new Set()
    const approxDates = new Set()
    const pendingFetch = []
    // 分笔数据按交易日去重：分钟K多根bar同属一日，同日价位档只累加一次
    for (let i = i0; i <= effI1; i++) {
      const d = bars.days[i] || ''
      if (!d) continue
      if (exactDates.has(d)) continue
      const lv = chipDistDayCache.get(`${code}|${d}`)
      if (lv === undefined) {
        // 尚未拉取：先近似展示，同时登记待拉取
        pendingFetch.push(d)
      }
      if (lv && lv.length) {
        exactDates.add(d)
        for (const e of lv) {
          const cur = levels.get(e.price)
          if (cur) { cur.buy += e.buyVol; cur.sell += e.sellVol }
          else levels.set(e.price, { buy: e.buyVol, sell: e.sellVol })
        }
        continue
      }
      // 无分笔数据（未拉取或负缓存）→ 该日所有bar用OHLC近似
      const lo = bars.lows[i]
      const hi = bars.highs[i]
      const v = bars.vols[i]
      if (!Number.isFinite(lo) || !Number.isFinite(hi) || !(v > 0)) continue
      approxDates.add(d)
      const isBuy = bars.closes[i] >= bars.opens[i]
      // 档数随bar振幅自适应（上限16档，避免周/月K产生过多档位）
      let steps = Math.round((hi - lo) / 0.01)
      if (!Number.isFinite(steps) || steps < 1) steps = 1
      if (steps > 16) steps = 16
      const stepV = v / steps
      const stepP = (hi - lo) / steps
      for (let s = 0; s < steps; s++) {
        const price = Math.round((lo + stepP * (s + 0.5)) * 100) / 100
        const cur = levels.get(price)
        if (cur) {
          if (isBuy) cur.buy += stepV; else cur.sell += stepV
        } else {
          levels.set(price, isBuy ? { buy: stepV, sell: 0 } : { buy: 0, sell: stepV })
        }
      }
    }
    // 缺失日期异步补拉（fire-and-forget，批次到达后 version++ 触发重算）
    if (pendingFetch.length) loadChipDist()
    const data = { levels, exactDays: exactDates.size, approxDays: approxDates.size, loading: pendingFetch.length > 0 }
    chipDistAggCache.key = cacheKey
    chipDistAggCache.data = data
    return data
  }

  /** 批量拉取主图日期范围内缺失的价位档分布（分批8个并发，历史走后端缓存） */
  async function loadChipDist() {
    if (!showChipDist.value || !orderFlowAvailable.value) return
    const code = String(getCode() || '').trim()
    if (!code) return
    if (code !== chipDistCacheCode) {
      chipDistDayCache.clear()
      chipDistCacheCode = code
      chipDistAggCache.key = ''
    }
    const dateList = orderFlowBuildDateList()
    if (!dateList.length) return
    const sig = `${code}|${dateList.join(',')}`
    if (sig === chipDistLastSig && Date.now() - chipDistLastFetchAt < 60000) return
    if (chipDistInFlight) return
    chipDistInFlight = true
    const seq = ++chipDistReqSeq
    const today = formatYmdCompactShanghai(Date.now())
    // 缺失日期倒序（最新交易日优先）：近端价位分布先缓存先渲染（每批到达 version++ 触发重算）
    const missing = dateList.filter(d => d >= today || chipDistDayCache.get(`${code}|${d}`) === undefined).reverse()
    if (!missing.length) {
      chipDistLastSig = sig
      chipDistLastFetchAt = Date.now()
      chipDistInFlight = false
      return
    }
    const BATCH = 8
    try {
      for (let i = 0; i < missing.length; i += BATCH) {
        const chunk = missing.slice(i, i + BATCH)
        const replies = await Promise.all(chunk.map(d => GetStockOrderFlowPriceDist(code, d).catch(() => null)))
        if (seq !== chipDistReqSeq || !showChipDist.value) return
        for (let j = 0; j < chunk.length; j++) {
          const res = replies[j]
          const arr = res && Array.isArray(res.levels) && res.levels.length
            ? res.levels.map(e => ({ price: e.price, buyVol: e.buyVol, sellVol: e.sellVol }))
            : null
          chipDistDayCache.set(`${code}|${chunk[j]}`, arr)
        }
        chipDistVersion.value++
        chipDistLastSig = sig
        chipDistLastFetchAt = Date.now()
      }
    } finally {
      chipDistInFlight = false
    }
  }

  function toggleChipDist() {
    showChipDist.value = !showChipDist.value
    try { localStorage.setItem('kline-chipdist-show', showChipDist.value ? '1' : '0') } catch {}
    if (showChipDist.value) {
      chipDistLastSig = ''
      chipDistLastFetchAt = 0
      loadChipDist()
    } else {
      chipDistAggCache.key = ''
      chipDistAggCache.data = null
    }
    syncChipDistPrimitive()
  }

  /** 仅 A 股显示入口：gb_/hk_/us_ 前缀、.HK/.US 后缀、加密货币前缀一律隐藏 */
  const orderFlowAvailable = computed(() => {
    const c = String(getCode() || '').trim().toUpperCase()
    if (!c) return false
    if (c.startsWith('GB_') || c.startsWith('HK') || c.startsWith('US') || c.startsWith('BN:') || c.startsWith('BT:') || c.startsWith('OK:')) return false
    const bare = c.replace(/\.(SH|SS|SZ|BJ)$/, '')
    return /^\d{6}$/.test(bare)
  })

  /** 摘要行：主动买/卖占比（按量）+ 大单净额，按主图当前可见范围的桶聚合（拖动/缩放实时跟随）；
   *  尚无可见区间信息时回退为整个窗口的合计 */
  const orderFlowSummary = computed(() => {
    const buckets = orderFlowResult.value?.buckets || []
    if (!buckets.length) return null
    const lr = orderFlowVisibleRange.value
    let from = 0
    let to = buckets.length - 1
    if (lr) {
      // 桶与主图 bar 一一对应，直接按逻辑索引截取可见区间
      from = Math.min(Math.max(0, Math.floor(lr.from)), buckets.length - 1)
      to = Math.min(Math.max(0, Math.ceil(lr.to)), buckets.length - 1)
      if (from > to) [from, to] = [to, from]
    }
    let buy = 0, sell = 0, bigBuy = 0, bigSell = 0, bigBuyAmt = 0, bigSellAmt = 0
    for (let i = from; i <= to; i++) {
      const b = buckets[i]
      buy += b.buyVol || 0
      sell += b.sellVol || 0
      bigBuy += b.bigBuyCount || 0
      bigSell += b.bigSellCount || 0
      bigBuyAmt += b.bigBuyAmount || 0
      bigSellAmt += b.bigSellAmount || 0
    }
    const total = buy + sell
    const buyPct = total > 0 ? (buy / total) * 100 : 0
    const bigCount = bigBuy + bigSell
    // 可见范围平均多空评分
    let scoreSum = 0
    let scoreN = 0
    for (let i = from; i <= to; i++) {
      const v = buckets[i].score
      if (v != null) { scoreSum += v; scoreN++ }
    }
    return {
      buyPct,
      sellPct: 100 - buyPct,
      netBig: bigBuyAmt - bigSellAmt,
      bigBuy,
      bigSell,
      // 大单平均单笔规模（主力指纹）：金额/笔数
      avgBigTrade: bigCount > 0 ? (bigBuyAmt + bigSellAmt) / bigCount : null,
      avgScore: scoreN > 0 ? scoreSum / scoreN : null,
    }
  })

  function toggleOrderFlow() {
    showOrderFlow.value = !showOrderFlow.value
    try { localStorage.setItem('kline-orderflow-show', showOrderFlow.value ? '1' : '0') } catch {}
    if (showOrderFlow.value) {
      // 强制重新拉取（收起时已清空结果；历史日期走缓存，代价很小）
      orderFlowLastSig = ''
      orderFlowLastFetchAt = 0
      loadOrderFlow()
    } else {
      orderFlowResult.value = null
      orderFlowError.value = ''
      orderFlowVisibleRange.value = null
      orderFlowHoverBucket.value = null
      // 重建副图窗格：订单流 series 随 teardown 移除，对应窗格消失
      syncIndicators()
    }
  }

  /** 十字光标悬停 K 柱 → 对应订单流桶（按 datePart+timePart 匹配，与周期聚合口径一致） */
  function orderFlowBucketForRawRow(row) {
    if (!row) return null
    const day = String(row.day || '').replace(/\//g, '-')
    const datePart = extractYmdDatePart(day)
    if (!/^\d{4}-\d{2}-\d{2}$/.test(datePart)) return null
    const timePart = day.length > 10 ? day.slice(11, 16) : ''
    const buckets = orderFlowResult.value?.buckets || []
    for (const b of buckets) {
      if (b.time == null || b.datePart !== datePart) continue
      if (timePart && b.timePart && b.timePart !== timePart) continue
      return b
    }
    return null
  }

  /** 当前K线周期下的可用交易日列表（mergedRawRows 逐根日期去重，升序）；周期/标的切换后随新数据重建 */
  function orderFlowBuildDateList() {
    const list = []
    for (const r of getMergedRawRows()) {
      const ymd = extractYmdDatePart(String(r.day || '').replace(/\//g, '-'))
      if (/^\d{4}-\d{2}-\d{2}$/.test(ymd) && list[list.length - 1] !== ymd) list.push(ymd)
    }
    return list
  }

  /** 当前K线周期每根bar覆盖的分钟数；0=日K及以上（按日期/区间聚合） */
  function orderFlowPeriodMinutes() {
    const klt = String(activeKlt.value)
    if (klt === '1') return 1
    if (klt === '5') return 5
    if (klt === '15') return 15
    if (klt === '30') return 30
    if (klt === '60') return 60
    return 0
  }

  /** 日期所属周的周一（周K聚合桶键）；按 UTC 解析日历日期，避免 +08:00 零点解析后 UTC 星期前移一天（周一被算成上周一） */
  function orderFlowWeekKey(ymd) {
    const [y, m, d] = ymd.split('-').map(Number)
    const dt = new Date(Date.UTC(y, m - 1, d))
    const wd = dt.getUTCDay() || 7 // 周一=1 … 周日=7
    dt.setUTCDate(dt.getUTCDate() - (wd - 1))
    return dt.toISOString().slice(0, 10)
  }

  /** 分钟订单流按日期归属的周期聚合桶键：日K按交易日，周/月/季/年按所属区间 */
  function orderFlowBucketKeyOfDate(ymd) {
    const klt = String(activeKlt.value)
    if (klt === '102') return orderFlowWeekKey(ymd)
    if (klt === '103') return ymd.slice(0, 7)
    if (klt === '104') return `${ymd.slice(0, 4)}-Q${Math.floor((Number(ymd.slice(5, 7)) - 1) / 3) + 1}`
    if (klt === '106') return ymd.slice(0, 4)
    return ymd
  }

  /** "HH:MM" 差值（分钟，a-b，同日） */
  function orderFlowMinuteDiff(a, b) {
    const [ah, am] = String(a).split(':').map(Number)
    const [bh, bm] = String(b).split(':').map(Number)
    return (ah || 0) * 60 + (am || 0) - ((bh || 0) * 60 + (bm || 0))
  }

  /**
   * 把分钟级订单流聚合到当前K线周期的 bar 桶（x 轴与主图对齐）：
   * 分钟K → 每根bar（端点时间标注，分钟m 落入同日最早 end>=m 的bar，集合竞价归首bar）；
   * 日K → 每交易日一桶；周/月/季/年 → 按所属区间合并；桶时间取对应bar的图时间。
   */
  function orderFlowAggregateByPeriod(minuteRows) {
    const periodMin = orderFlowPeriodMinutes()
    const buckets = []
    const bucketByKey = new Map()
    for (const r of getMergedRawRows()) {
      const day = String(r.day || '').replace(/\//g, '-')
      const datePart = extractYmdDatePart(day)
      if (!/^\d{4}-\d{2}-\d{2}$/.test(datePart)) continue
      const timePart = day.length > 10 ? day.slice(11, 16) : ''
      const key = periodMin > 0 ? (timePart ? datePart + ' ' + timePart : '') : orderFlowBucketKeyOfDate(datePart)
      if (!key || bucketByKey.has(key)) continue
      const b = {
        // 桶时间必须与主图K线 bar 时间完全一致（同一 toChartTime 转换）：
        // 日K等纯日期 bar 落在北京 12:00（见 eastMoneyKlineFieldToUnixSeconds 的 T12:00 约定），
        // 若用 00:00 会与 bar 相隔 12h，时间轴每根K线多出一个时间点，逻辑索引整体偏移，
        // 导致 VPVR/筹码等按「逻辑索引==bars下标」取可见区间的 primitive 全部取空（直方图消失）
        key, time: toChartTime(r.day),
        datePart, timePart,
        close: Number(r.close) || 0,
        buyVol: 0, sellVol: 0, bigBuyCount: 0, bigSellCount: 0, bigBuyAmount: 0, bigSellAmount: 0, amount: 0,
      }
      bucketByKey.set(key, b)
      buckets.push(b)
    }
    if (!buckets.length) return []
    const minuteBucketsByDate = new Map()
    if (periodMin > 0) {
      for (const b of buckets) {
        if (!minuteBucketsByDate.has(b.datePart)) minuteBucketsByDate.set(b.datePart, [])
        minuteBucketsByDate.get(b.datePart).push(b)
      }
      for (const arr of minuteBucketsByDate.values()) arr.sort((x, y) => orderFlowMinuteDiff(x.timePart, y.timePart))
    }
    for (const row of minuteRows) {
      let b = null
      if (periodMin > 0) {
        const cands = minuteBucketsByDate.get(row.date)
        if (cands) for (const c of cands) { if (orderFlowMinuteDiff(c.timePart, row.time) >= 0) { b = c; break } }
      } else {
        b = bucketByKey.get(orderFlowBucketKeyOfDate(row.date))
      }
      if (!b) continue
      // 后端分钟行已是聚合结果：buyVol/sellVol 分开给出（大单口径后端已按单笔≥50万筛过），直接累加
      b.amount += row.amount || 0
      b.buyVol += row.buyVol || 0
      b.sellVol += row.sellVol || 0
      b.bigBuyCount += row.bigBuyCount || 0
      b.bigSellCount += row.bigSellCount || 0
      b.bigBuyAmount += row.bigBuyAmount || 0
      b.bigSellAmount += row.bigSellAmount || 0
    }
    buckets.sort((x, y) => (x.time || 0) - (y.time || 0))
    let cum = 0
    for (const b of buckets) {
      b.delta = b.buyVol - b.sellVol
      cum += b.delta
      b.cumDelta = cum
    }
    // ---- 衍生指标：买压 / 大单脉冲 / 吸收探测 ----
    const BP_WINDOW = 10            // 买压滚动窗口（桶数）
    const BURST_WINDOW = 30         // 大单脉冲对照窗口
    const BURST_MIN_COUNT = 5       // 脉冲绝对笔数下限（避免清淡标的误报）
    const BURST_MIN_SAMPLES = 10    // 对照窗口最少样本数
    const ABS_WINDOW = 5            // 吸收探测滚动窗口
    const DIV_N = 20                // Delta 背离回看窗口
    let bpBuy = 0
    let bpSell = 0
    for (let i = 0; i < buckets.length; i++) {
      const b = buckets[i]
      // 1) 买压：滚动窗口内主动买占比（0~100），null=窗口内无成交
      bpBuy += b.buyVol
      bpSell += b.sellVol
      if (i >= BP_WINDOW) {
        const old = buckets[i - BP_WINDOW]
        bpBuy -= old.buyVol
        bpSell -= old.sellVol
      }
      const bpTotal = bpBuy + bpSell
      b.buyPressure = bpTotal > 0 ? (bpBuy / bpTotal) * 100 : null
      // 2) 大单脉冲：bigBuy/BigSell 笔数超过前窗口均值+2σ 且满足绝对笔数下限
      b.burst = 0
      const from = Math.max(0, i - BURST_WINDOW)
      if (i - from >= BURST_MIN_SAMPLES) {
        let meanBuy = 0
        let meanSell = 0
        for (let j = from; j < i; j++) { meanBuy += buckets[j].bigBuyCount; meanSell += buckets[j].bigSellCount }
        meanBuy /= (i - from)
        meanSell /= (i - from)
        let varBuy = 0
        let varSell = 0
        for (let j = from; j < i; j++) {
          varBuy += (buckets[j].bigBuyCount - meanBuy) ** 2
          varSell += (buckets[j].bigSellCount - meanSell) ** 2
        }
        const sdBuy = Math.sqrt(varBuy / (i - from))
        const sdSell = Math.sqrt(varSell / (i - from))
        if (b.bigBuyCount >= BURST_MIN_COUNT && b.bigBuyCount > meanBuy + 2 * sdBuy && b.bigBuyCount > meanSell) b.burst = 1
        else if (b.bigSellCount >= BURST_MIN_COUNT && b.bigSellCount > meanSell + 2 * sdSell && b.bigSellCount > meanBuy) b.burst = -1
      }
      // 3) 吸收探测：滚动窗口净 Delta 与价格变化背离（±0.1% 视为“没涨/没跌”）；强度=窗口净量占比
      b.absorption = 0
      b.absorptionStrength = null
      if (i >= ABS_WINDOW) {
        let sumDelta = 0
        let sumVol = 0
        for (let j = i - ABS_WINDOW + 1; j <= i; j++) {
          sumDelta += buckets[j].delta
          sumVol += buckets[j].buyVol + buckets[j].sellVol
        }
        const prevClose = buckets[i - ABS_WINDOW].close
        if (prevClose > 0 && b.close > 0) {
          const chgPct = ((b.close - prevClose) / prevClose) * 100
          if (sumDelta > 0 && chgPct <= 0.1) b.absorption = -1       // 主动买持续但价格不涨：买盘被上方抛压吸收（看跌）
          else if (sumDelta < 0 && chgPct >= -0.1) b.absorption = 1  // 主动卖持续但价格不跌：卖压被下方承接吸收（看涨）
          if (b.absorption !== 0) b.absorptionStrength = sumVol > 0 ? Math.round((Math.abs(sumDelta) / sumVol) * 100) : null
        }
      }
      // 4) 买卖失衡（对角 3:1，TradingView Imbalance 画法）：本桶主动买 vs 上桶主动卖
      b.imbalance = 0
      if (i > 0) {
        const prev = buckets[i - 1]
        if (b.buyVol > 0 && b.buyVol >= 3 * Math.max(prev.sellVol, 1)) b.imbalance = 1
        else if (b.sellVol > 0 && b.sellVol >= 3 * Math.max(prev.buyVol, 1)) b.imbalance = -1
      }
      // 5) Delta 背离：价格创 N 桶新高/新低而窗口内净 Delta 反向
      b.divergence = 0
      if (i >= DIV_N) {
        let minClose = Infinity
        let maxClose = -Infinity
        for (let j = i - DIV_N; j < i; j++) {
          const c = buckets[j].close
          if (c > 0) {
            if (c < minClose) minClose = c
            if (c > maxClose) maxClose = c
          }
        }
        const netDeltaN = b.cumDelta - buckets[i - DIV_N].cumDelta
        if (maxClose > 0 && b.close > maxClose && netDeltaN < 0) b.divergence = -1  // 价创新高但净卖：顶背离
        else if (minClose > 0 && b.close < minClose && netDeltaN > 0) b.divergence = 1  // 价创新低但净买：底背离
      }
      // 6) 大单平均单笔规模（主力指纹）：金额/笔数，变大≈机构进场、变小≈散户化
      const bigTotalCount = b.bigBuyCount + b.bigSellCount
      b.avgBigTrade = bigTotalCount > 0 ? (b.bigBuyAmount + b.bigSellAmount) / bigTotalCount : null
      // 7) 订单流多空评分：五路信号合成（买压/脉冲/吸收/失衡/背离各±10，50中性，0~100）
      let sc = 50
      if (b.buyPressure != null) sc += b.buyPressure >= 60 ? 10 : (b.buyPressure <= 40 ? -10 : 0)
      if (b.burst === 1) sc += 10
      else if (b.burst === -1) sc -= 10
      if (b.absorption === 1) sc += 10
      else if (b.absorption === -1) sc -= 10
      if (b.imbalance === 1) sc += 10
      else if (b.imbalance === -1) sc -= 10
      if (b.divergence === 1) sc += 10
      else if (b.divergence === -1) sc -= 10
      b.score = Math.max(0, Math.min(100, sc))
    }
    return buckets
  }

  /** 按需加载：展开时才请求；K线数据/周期变化后自动按新周期聚合 */
  async function loadOrderFlow() {
    if (!showOrderFlow.value || !orderFlowAvailable.value) return
    const code = String(getCode() || '').trim()
    if (!code) return
    if (code !== orderFlowCacheCode) {
      orderFlowDayCache.clear()
      orderFlowCacheCode = code
    }
    // 聚合窗口：与主图K线日期范围完全同步（当前周期全部bar日期）——
    // 通达信历史逐笔保留范围有限，更早的日期后端返回空会被自动跳过并负缓存，不重复请求
    const dateList = orderFlowBuildDateList()
    const windowDates = dateList.slice()
    const lastRow = getDefaultLatestRawRow()
    const fallbackDate = lastRow ? extractYmdDatePart(String(lastRow.day || '').replace(/\//g, '-')) : ''
    if (!windowDates.length && fallbackDate) windowDates.push(fallbackDate)
    const sig = `${code}|${activeKlt.value}|${windowDates.join(',')}`
    // 轮询会频繁 bump mergedRawRowsVersion：窗口未变时 60s 内不重复拉取（盘中当日数据超过60s仍会刷新）
    if (sig === orderFlowLastSig && Date.now() - orderFlowLastFetchAt < 60000) return
    const seq = ++orderFlowReqSeq
    orderFlowLoading.value = true
    orderFlowError.value = ''
    try {
      // 历史日期逐笔不可变走前端内存缓存+后端数据库缓存，只拉缺失日期；当日数据始终实时拉取保证盘中刷新。
      // 首次覆盖全量日期时可能上百个请求，分批并发（每批8个）避免请求风暴打爆通达信连接。
      // 缺失日期倒序（最新交易日优先）：近端数据先缓存先渲染，用户最关心的近期行为最先可见
      const today = formatYmdCompactShanghai(Date.now())
      const missing = windowDates.filter(d => d >= today || !orderFlowDayCache.has(`${code}|${d}`)).reverse()
      const fetched = new Map()
      const BATCH = 8
      let todayMinutes = null
      // 渐进渲染：从内存缓存+已到达批次收集分钟行聚合，最新数据先到先画
      const renderPartial = () => {
        const minuteRows = []
        for (const d of windowDates) {
          const minutes = d < today ? orderFlowDayCache.get(`${code}|${d}`) : fetched.get(d)
          if (!minutes || !minutes.length) continue
          for (const m of minutes) minuteRows.push({ date: d, ...m })
        }
        if (!minuteRows.length) return false
        minuteRows.sort((x, y) => `${x.date} ${x.time}`.localeCompare(`${y.date} ${y.time}`))
        const buckets = orderFlowAggregateByPeriod(minuteRows)
        orderFlowResult.value = { code, buckets }
        checkOrderFlowAlert(code, buckets)
        syncIndicators()
        return true
      }
      for (let i = 0; i < missing.length; i += BATCH) {
        const chunk = missing.slice(i, i + BATCH)
        const replies = await Promise.all(chunk.map(d => GetStockOrderFlow(code, d).catch(() => null)))
        if (seq !== orderFlowReqSeq || !showOrderFlow.value) return
        for (let j = 0; j < chunk.length; j++) {
          const d = chunk[j]
          const minutes = replies[j] && Array.isArray(replies[j].minutes) ? replies[j].minutes : null
          fetched.set(d, minutes)
          if (minutes && minutes.length && d < today) orderFlowDayCache.set(`${code}|${d}`, minutes)
          else if (minutes && minutes.length) todayMinutes = minutes
        }
        orderFlowTodayMinutes.value = todayMinutes
        renderPartial()
      }
      if (seq !== orderFlowReqSeq || !showOrderFlow.value) return
      orderFlowLastSig = sig
      orderFlowLastFetchAt = Date.now()
      if (!renderPartial()) {
        orderFlowResult.value = null
        orderFlowError.value = '暂无订单流数据（非交易日、超出逐笔历史保留范围或该代码无逐笔成交）'
        return
      }
    } catch (e) {
      if (seq !== orderFlowReqSeq) return
      orderFlowResult.value = null
      orderFlowError.value = String(e?.message || e)
    } finally {
      if (seq === orderFlowReqSeq) orderFlowLoading.value = false
    }
  }



  return {
    orderFlowLoading,
    orderFlowError,
    orderFlowResult,
    orderFlowVisibleRange,
    orderFlowHoverBucket,
    orderFlowDerived,
    setOrderFlowDerived,
    orderFlowAlertSound,
    toggleOrderFlowAlertSound,
    showOrderFlowHeatmap,
    orderFlowHeatmapData,
    openOrderFlowHeatmap,
    chipHoverIndex,
    vpvrHoverIndex,
    updateChipDistHover,
    updateVpvrHover,
    getChipData,
    loadChipDist,
    toggleChipDist,
    orderFlowAvailable,
    orderFlowSummary,
    toggleOrderFlow,
    orderFlowBucketForRawRow,
    loadOrderFlow,
  }
}
