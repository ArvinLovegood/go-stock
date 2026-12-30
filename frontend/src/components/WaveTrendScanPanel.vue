<script setup>
/**
 * 全市场 WaveTrend(10,21,4) 极值扫描面板。
 * 只列出最新已收盘 K 线 WT1 落在 ±53 / ±60 极值区的股票，可再收窄为极值区内刚交叉。
 */
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import {
  NButton, NEmpty, NFlex, NModal, NProgress, NSelect, NTag, NText, NTooltip, useMessage,
} from 'naive-ui'
import { boardByCodeRef, codeDigits, conceptOptionsRef, ensureBoardData, industryOptionsRef } from './useStockBoard'
import { EventsOff, EventsOn } from '../../wailsjs/runtime'
import { ExportTableToXLSX, GetConfig } from '../../wailsjs/go/main/SystemService'
import { GetStocksRealtimeQuotes } from '../../wailsjs/go/main/StockService'
import { GetWaveTrendScanStatus, StartWaveTrendScan, StopWaveTrendScan } from '../../wailsjs/go/main/MonitorService'
import StockLightweightKlineChart from './StockLightweightKlineChart.vue'
import { KLINE_MODAL_CONTENT_STYLE, KLINE_MODAL_STYLE, useKlineModalFit } from './kline/useKlineModalFit'

const message = useMessage()

const markets = ref([])
const marketOptions = [
  { label: '沪市', value: 'SH' },
  { label: '深市', value: 'SZ' },
  { label: '北交所', value: 'BJ' },
]
const boards = ref([])
const boardOptions = [
  { label: '主板', value: 'main' },
  { label: '创业板', value: 'gem' },
  { label: '科创板', value: 'star' },
  { label: '北交所', value: 'bj' },
]
const klt = ref('101')
const kltOptions = [
  { label: '日K', value: '101' },
  { label: '60分', value: '60' },
  { label: '30分', value: '30' },
  { label: '15分', value: '15' },
  { label: '5分', value: '5' },
  { label: '1分', value: '1' },
  { label: '周K', value: '102' },
]
const kltLabel = { '1': '1分', '5': '5分', '15': '15分', '30': '30分', '60': '60分', '101': '日K', '102': '周K' }
const side = ref('oversold')
const sideOptions = [
  { label: '超卖+超买', value: 'both' },
  { label: '只看超卖', value: 'oversold' },
  { label: '只看超买', value: 'overbought' },
]
const level = ref(53)
const levelOptions = [
  { label: '±53 极值区', value: 53 },
  { label: '±60 极端区', value: 60 },
]
const mode = ref('zone')
const modeOptions = [
  { label: '处于极值区', value: 'zone' },
  { label: '仅极值区交叉', value: 'cross' },
]
const turnFilter = ref('')
const turnOptions = [
  { label: '形态不限', value: '' },
  { label: '走平或拐头', value: 'reboundTurn' },
  { label: 'WT1走平', value: 'flat' },
  { label: '向上拐头', value: 'turnUp' },
  { label: '二次向上拐头', value: 'secondTurnUp' },
]
const resultMode = ref('rebound')
const resultModeOptions = [
  { label: '反弹优先', value: 'rebound' },
  { label: '全部命中', value: 'all' },
]
const confirmFilter = ref('')
const confirmOptions = [
  { label: '共振不限', value: '' },
  { label: '至少 2 项共振', value: '2' },
  { label: '至少 3 项共振', value: '3' },
]
const industryFilter = ref([])
const conceptFilter = ref([])

const progress = ref({ running: false, total: 0, scanned: 0, hits: 0, current: '', error: '' })
const rows = ref([])
const quoteMap = ref({})
let quoteTimer = 0
let quoteRefreshTimer = 0
let quoteSeq = 0

const scanPercent = computed(() => {
  const p = progress.value
  if (!p.total) return 0
  return Math.min(100, Math.round((p.scanned / p.total) * 100))
})
const scanSummary = computed(() => {
  const p = progress.value
  if (p.running) {
    const cur = p.current ? ` · 当前 ${p.current}` : ''
    return `扫描中 ${p.scanned}/${p.total} · 命中 ${p.hits}${cur}`
  }
  if (p.finishedAt && p.error) return p.error
  if (p.finishedAt) return `已完成：扫描 ${p.scanned} 只，命中 ${p.hits} 条`
  return '尚未扫描'
})

const visibleRows = computed(() => {
  const turn = turnFilter.value
  const industrySel = industryFilter.value
  const conceptSel = conceptFilter.value
  const reboundOnly = resultMode.value === 'rebound'
  const list = rows.value.filter((r) => {
    if (turn === 'reboundTurn') {
      if (!['flat', 'turnUp', 'secondTurnUp'].includes(r.turn)) return false
    } else if (turn && r.turn !== turn) {
      return false
    }
    const board = boardOf(r)
    if (industrySel.length && (!board || !industrySel.includes(board.industry))) return false
    if (conceptSel.length && (!board || !(board.concepts || []).some((c) => conceptSel.includes(c)))) return false
    if (reboundOnly && !isReboundCandidate(r)) return false
    const need = Number(confirmFilter.value) || 0
    if (need && (Number(r.confirmCount) || 0) < need) return false
    return true
  })
  return list.sort((a, b) => {
    if (reboundOnly) {
      return (Number(b.reboundScore) || 0) - (Number(a.reboundScore) || 0)
        || (Number(b.drawdown) || 0) - (Number(a.drawdown) || 0)
    }
    const ac = a.cross && a.cross !== 'none' ? 1 : 0
    const bc = b.cross && b.cross !== 'none' ? 1 : 0
    return (bc - ac) || (Math.abs(b.wt1) - Math.abs(a.wt1))
  })
})

function isRiskName(name) {
  return String(name || '').toUpperCase().includes('ST')
}
function limitPct(r) {
  const code = String(r.code || '')
  if (isRiskName(r.name)) return 4.8
  if (r.market === 'BJ' || code.startsWith('8') || code.startsWith('4') || code.startsWith('92')) return 29.5
  if (code.startsWith('300') || code.startsWith('301') || code.startsWith('688')) return 19.5
  return 9.5
}
function isReboundCandidate(r) {
  if (r.zone !== 'oversold') return false
  if (!['flat', 'turnUp', 'secondTurnUp'].includes(r.turn)) return false
  if (isRiskName(r.name)) return false
  if ((Number(showPrice(r)) || 0) < 3) return false
  if (r.newLow) return false
  const pct = Number(showPct(r)) || 0
  const lim = limitPct(r)
  if (pct <= -lim || pct >= lim) return false
  return (Number(r.reboundScore) || 0) > 0
}

function confirmText(r) {
  const tags = r.confirms || []
  if (!tags.length) return '—'
  return `${tags.length}项 · ${tags.slice(0, 2).join('、')}${tags.length > 2 ? ' 等' : ''}`
}
function boardOf(r) {
  return boardByCodeRef.value.get(codeDigits(r.code)) || null
}
function boardText(r) {
  const b = boardOf(r)
  if (!b) return '—'
  const cs = b.concepts || []
  const concept = cs.length ? cs.slice(0, 3).join('、') + (cs.length > 3 ? ' 等' : '') : '—'
  return `${b.industry || '—'} · ${concept}`
}
function boardTitle(r) {
  const b = boardOf(r)
  if (!b) return '暂无板块数据'
  const cs = b.concepts || []
  return `${b.industry || '—'}${cs.length ? '\n概念：' + cs.join('、') : ''}`
}

async function startScan() {
  rows.value = []
  quoteMap.value = {}
  quoteSeq++
  progress.value.error = ''
  try {
    await StartWaveTrendScan({
      markets: markets.value,
      boards: boards.value,
      klt: klt.value,
      side: side.value,
      level: level.value,
      crossOnly: mode.value === 'cross',
    })
    progress.value = { ...progress.value, running: true, scanned: 0, hits: 0, finishedAt: 0 }
  } catch (e) {
    message.error(`启动扫描失败: ${e}`)
  }
}

function stopScan() {
  StopWaveTrendScan()
  message.info('正在停止扫描…')
}

function onProgress(p) {
  if (p && typeof p === 'object') progress.value = p
}
function onHit(h) {
  if (!h || !h.code) return
  rows.value.push(h)
  scheduleQuoteRefresh()
}

function toQuoteCode(r) {
  const raw = String(r?.stockCode || r?.code || '').trim().toLowerCase()
  if (/^(sh|sz|bj)\d{6}$/.test(raw)) return raw
  const digits = codeDigits(raw)
  if (!/^\d{6}$/.test(digits)) return ''
  const market = String(r?.market || '').toUpperCase()
  if (market === 'SH') return `sh${digits}`
  if (market === 'BJ') return `bj${digits}`
  if (market === 'SZ') return `sz${digits}`
  if (/^92/.test(digits) || /^[48]/.test(digits)) return `bj${digits}`
  if (/^[569]/.test(digits)) return `sh${digits}`
  return `sz${digits}`
}

function liveQuote(r) {
  return quoteMap.value[codeDigits(r?.code || r?.stockCode)] || null
}

function showPrice(r) {
  const q = liveQuote(r)
  const live = Number(q?.price)
  if (live > 0) return live
  return Number(r?.close) || 0
}

function showPct(r) {
  const q = liveQuote(r)
  if (q && Number.isFinite(Number(q.changePercent))) return Number(q.changePercent)
  return Number(r?.pct) || 0
}

function scheduleQuoteRefresh() {
  if (quoteRefreshTimer) return
  quoteRefreshTimer = setTimeout(() => {
    quoteRefreshTimer = 0
    refreshQuotes()
  }, 800)
}

async function refreshQuotes() {
  const codes = [...new Set(rows.value.map(toQuoteCode).filter(Boolean))]
  if (!codes.length) {
    quoteMap.value = {}
    return
  }
  const seq = ++quoteSeq
  const next = { ...quoteMap.value }
  try {
    for (let i = 0; i < codes.length; i += 80) {
      const quotes = await GetStocksRealtimeQuotes(codes.slice(i, i + 80))
      if (seq !== quoteSeq) return
      for (const q of quotes || []) {
        const key = codeDigits(q.code)
        if (key && Number(q.price) > 0) next[key] = q
      }
    }
    if (seq === quoteSeq) quoteMap.value = next
  } catch (_) {
    // 行情失败时继续显示已收盘价，不打断扫描结果
  }
}

onMounted(() => {
  EventsOn('waveTrendScanProgress', onProgress)
  EventsOn('waveTrendScanHit', onHit)
  GetWaveTrendScanStatus().then(onProgress).catch(() => {})
  GetConfig().then((res) => { darkTheme.value = !!res.darkTheme }).catch(() => {})
  ensureBoardData()
  quoteTimer = setInterval(() => {
    if (rows.value.length) refreshQuotes()
  }, 15000)
})
onBeforeUnmount(() => {
  EventsOff('waveTrendScanProgress')
  EventsOff('waveTrendScanHit')
  if (quoteTimer) clearInterval(quoteTimer)
  if (quoteRefreshTimer) clearTimeout(quoteRefreshTimer)
  quoteSeq++
})

const klineShow = ref(false)
const klineCode = ref('')
const klineName = ref('')
const darkTheme = ref(false)
const klineWrapRef = ref(null)
const {
  chartHeight: klineChartHeight,
  attach: attachKlineFit,
  detach: detachKlineFit,
} = useKlineModalFit(klineWrapRef)

watch(klineShow, (v) => {
  if (v) {
    attachKlineFit()
    return
  }
  detachKlineFit()
})

function toChartCode(code) {
  const c = String(code || '').trim()
  if (!c) return ''
  const lower = c.toLowerCase()
  if (lower.startsWith('sh')) return `${lower.slice(2)}.SH`
  if (lower.startsWith('sz')) return `${lower.slice(2)}.SZ`
  if (lower.startsWith('bj')) return `${lower.slice(2)}.BJ`
  if (/^\d+$/.test(c)) {
    const d = c[0]
    if (d === '6') return `${c}.SH`
    if (d === '4' || d === '8' || d === '9') return `${c}.BJ`
    return `${c}.SZ`
  }
  return ''
}

function openKline(r) {
  const em = toChartCode(r.code)
  if (!em) {
    message.warning('该代码暂不支持K线图')
    return
  }
  klineCode.value = em
  klineName.value = r.name || ''
  klineShow.value = true
}

const marketTagType = { SH: 'info', SZ: 'success', BJ: 'warning' }
const marketLabel = { SH: '沪', SZ: '深', BJ: '京' }
const zoneLabel = { oversold: '超卖', overbought: '超买' }
const crossLabel = { golden: '超卖金叉', death: '超买死叉', none: '未交叉' }
const turnLabel = { flat: 'WT1走平', turnUp: '向上拐头', secondTurnUp: '二次向上拐头', none: '—' }

function pctText(v) {
  const n = Number(v) || 0
  return `${n >= 0 ? '+' : ''}${n.toFixed(2)}%`
}
function pctColor(v) {
  const n = Number(v) || 0
  if (n > 0) return '#d03050'
  if (n < 0) return '#18a058'
  return undefined
}
function fmtNum(v, digits = 2) {
  const n = Number(v)
  return Number.isFinite(n) ? n.toFixed(digits) : '—'
}
function zoneUnitOf(k) {
  if (k === '102') return '周'
  if (k === '101' || !k) return '天'
  return '根'
}

async function exportExcel() {
  const list = visibleRows.value
  if (!list.length) {
    message.warning('暂无可导出的命中标的')
    return
  }
  const d = new Date()
  const p2 = (x) => String(x).padStart(2, '0')
  const fname = `WaveTrend极值扫描_${d.getFullYear()}${p2(d.getMonth() + 1)}${p2(d.getDate())}-${p2(d.getHours())}${p2(d.getMinutes())}${p2(d.getSeconds())}.xlsx`
  const cols = [
    { title: '股票名称', key: 'name' }, { title: '代码', key: 'code' }, { title: '市场', key: 'market' }, { title: '周期', key: 'kltLabel' },
    { title: '最新价', key: 'close' }, { title: '最新涨跌%', key: 'pct' },
    { title: 'WT1', key: 'wt1' }, { title: 'WT2', key: 'wt2' },
    { title: '区间', key: 'zone' }, { title: '阈值', key: 'level' }, { title: '交叉', key: 'cross' },
    { title: '停留根数', key: 'zoneBars' }, { title: '进入时间', key: 'zoneStart' },
    { title: 'WT1斜率', key: 'slope' }, { title: '形态', key: 'turn' },
    { title: '回撤%', key: 'drawdown' }, { title: '量比', key: 'volRatio' }, { title: '反弹分', key: 'reboundScore' },
    { title: '共振', key: 'confirms' },
    { title: '所属板块', key: 'industry' }, { title: '概念', key: 'concepts' },
  ]
  const mk = { SH: '沪', SZ: '深', BJ: '京' }
  const out = list.map((r) => {
    const b = boardOf(r)
    return {
      name: r.name || '', code: r.code || '', market: mk[r.market] || r.market || '',
      kltLabel: kltLabel[r.klt] || '日K',
      close: Number(showPrice(r)) || 0, pct: Number(showPct(r)) || 0,
      wt1: Number(r.wt1) || 0, wt2: Number(r.wt2) || 0,
      zone: zoneLabel[r.zone] || r.zone || '', level: Number(r.level) || 53,
      cross: crossLabel[r.cross] || '未交叉',
      zoneBars: Number(r.zoneBars) || 0, zoneStart: r.zoneStart || '',
      slope: Number(r.slope) || 0, turn: turnLabel[r.turn] || '—',
      drawdown: Number(r.drawdown) || 0, volRatio: Number(r.volRatio) || 0, reboundScore: Number(r.reboundScore) || 0,
      confirms: (r.confirms || []).join('、'),
      industry: b?.industry || '', concepts: (b?.concepts || []).join('、'),
    }
  })
  try {
    const saved = await ExportTableToXLSX(fname, { sheetName: 'WaveTrend极值扫描', columns: cols, rows: out })
    if (saved) message.success(`已导出 ${out.length} 条：${saved}`)
    else message.info('已取消导出')
  } catch (err) {
    message.error(`导出失败: ${err}`)
  }
}
</script>

<template>
  <div class="scan-panel">
    <div class="section">
      <NFlex justify="space-between" align="center">
        <NText strong>动量震荡 | WaveTrend(10,21,4) 极值扫描</NText>
        <NFlex :size="8" align="center">
          <NButton v-if="!progress.running" size="small" type="primary" @click="startScan">开始扫描</NButton>
          <NButton v-else size="small" type="warning" @click="stopScan">停止</NButton>
        </NFlex>
      </NFlex>
      <NFlex :size="8" align="center" style="margin-top: 8px;">
        <div class="field" style="flex: 1.1;">
          <NText depth="3" style="font-size: 12px;">市场范围（不选=全部）</NText>
          <NSelect v-model:value="markets" multiple clearable :options="marketOptions" :z-index="10002" style="width: 100%;" />
        </div>
        <div class="field" style="flex: 1.1;">
          <NText depth="3" style="font-size: 12px;">板块细分（不选=全部）</NText>
          <NSelect v-model:value="boards" multiple clearable :options="boardOptions" :z-index="10002" style="width: 100%;" />
        </div>
        <div class="field" style="flex: 0.7;">
          <NText depth="3" style="font-size: 12px;">K线周期</NText>
          <NSelect v-model:value="klt" :options="kltOptions" :z-index="10002" style="width: 100%;" />
        </div>
        <div class="field" style="flex: 0.9;">
          <NText depth="3" style="font-size: 12px;">方向</NText>
          <NSelect v-model:value="side" :options="sideOptions" :z-index="10002" style="width: 100%;" />
        </div>
        <div class="field" style="flex: 0.9;">
          <NText depth="3" style="font-size: 12px;">极值阈值</NText>
          <NSelect v-model:value="level" :options="levelOptions" :z-index="10002" style="width: 100%;" />
        </div>
        <div class="field" style="flex: 1;">
          <NText depth="3" style="font-size: 12px;">扫描口径</NText>
          <NSelect v-model:value="mode" :options="modeOptions" :z-index="10002" style="width: 100%;" />
        </div>
      </NFlex>
      <NFlex :size="8" align="center" style="margin-top: 8px;">
        <div class="field" style="flex: 0.8;">
          <NText depth="3" style="font-size: 12px;">结果口径</NText>
          <NSelect v-model:value="resultMode" :options="resultModeOptions" :z-index="10002" style="width: 100%;" />
        </div>
        <div class="field" style="flex: 1;">
          <NText depth="3" style="font-size: 12px;">WT1形态（扫描后过滤）</NText>
          <NSelect v-model:value="turnFilter" :options="turnOptions" :z-index="10002" style="width: 100%;" />
        </div>
        <div class="field" style="flex: 0.9;">
          <NText depth="3" style="font-size: 12px;">指标共振</NText>
          <NSelect v-model:value="confirmFilter" :options="confirmOptions" :z-index="10002" style="width: 100%;" />
        </div>
        <div class="field" style="flex: 1.2;">
          <NText depth="3" style="font-size: 12px;">所属板块（不选=全部）</NText>
          <NSelect
            v-model:value="industryFilter"
            multiple
            clearable
            filterable
            :options="industryOptionsRef"
            :max-tag-count="1"
            :consistent-menu-width="false"
            :z-index="10002"
            style="width: 100%;"
          />
        </div>
        <div class="field" style="flex: 1.2;">
          <NText depth="3" style="font-size: 12px;">概念（不选=全部）</NText>
          <NSelect
            v-model:value="conceptFilter"
            multiple
            clearable
            filterable
            :options="conceptOptionsRef"
            :max-tag-count="1"
            :consistent-menu-width="false"
            :z-index="10002"
            style="width: 100%;"
          />
        </div>
      </NFlex>
      <NText depth="3" style="font-size: 12px; display: block; margin-top: 6px;">
        只保留最新已收盘 K 线的 WT1 落在极值区的股票：WT1 ≤ -阈值 为超卖，WT1 ≥ 阈值 为超买。最新价和涨跌幅取实时行情，指标仍按已收盘 K 线计算。
        ±53 是常用极值，±60 更极端。超卖区 WT1 上穿 WT2 记为金叉，超买区 WT1 下穿 WT2 记为死叉。
        「仅极值区交叉」只列出刚发生这类交叉的标的。
        WT1走平：此前明显单边，最新斜率绝对值不超过 1.6，且跌速或涨速已经收敛。
        向上拐头：WT1 斜率由非正转为正。二次向上拐头：近 20 根内第二次向上拐头，且两次之间出现过回落。
        形态、板块和概念在扫描结果上过滤。
        「反弹优先」只保留超卖，且 WT1 已走平或向上拐头；同时排除 ST、股价低于 3 元、仍在近 10 根最低收盘、以及扫描当日涨停或跌停。
        反弹分综合形态、金叉、回撤空间、价格位置和量比，再叠加恐慌底、扫低收回、结构转多、支撑附近、看涨FVG、QQE转强、SSL收回、吊灯翻多。
        共振用来排序和过滤，不直接当买卖指令。强趋势里指标会钝化。
        默认只扫超卖；要同时看超买，把方向改回「超卖+超买」。
      </NText>
    </div>

    <div class="section" v-if="progress.running || progress.finishedAt">
      <NFlex :size="8" align="center">
        <NProgress type="line" :percentage="scanPercent" :height="8" :show-indicator="false" style="flex: 1;" />
        <NText depth="3" style="font-size: 12px; flex: none;">{{ scanPercent }}%</NText>
      </NFlex>
      <NText depth="3" style="font-size: 12px; display: block; margin-top: 4px;">{{ scanSummary }}</NText>
    </div>

    <div class="section">
      <NFlex justify="space-between" align="center">
        <NText strong>命中标的</NText>
        <NFlex :size="8" align="center">
          <NButton size="tiny" type="primary" ghost :disabled="!visibleRows.length" @click="exportExcel">导出Excel</NButton>
          <NText depth="3" style="font-size: 12px;">{{ visibleRows.length }} 条</NText>
        </NFlex>
      </NFlex>
      <NEmpty v-if="!visibleRows.length" description="尚无命中标的，设置条件后点击「开始扫描」" style="margin-top: 20px;" />
      <div v-else class="result-table">
        <div class="rt-row rt-head">
          <div class="rt-c stock">股票</div>
          <div class="rt-c num">最新价</div>
          <div class="rt-c wt">WT1 / WT2</div>
          <div class="rt-c zone">区间</div>
          <div class="rt-c cross">交叉</div>
          <div class="rt-c turn">形态</div>
          <div class="rt-c confirm">共振</div>
          <div class="rt-c board">板块/概念</div>
          <div class="rt-c score">反弹</div>
          <div class="rt-c bars">停留</div>
          <div class="rt-c op">操作</div>
        </div>
        <div v-for="r in visibleRows" :key="`${r.code}-${r.klt}`" class="rt-row">
          <div class="rt-c stock">
            <NText type="info" style="cursor: pointer;" @click="openKline(r)">{{ r.name }}</NText>
            <span class="rt-sub">{{ r.code }}</span>
            <NTag size="tiny" :bordered="false" :type="marketTagType[r.market]">{{ marketLabel[r.market] || r.market }}</NTag>
          </div>
          <div class="rt-c num">
            <div>{{ fmtNum(showPrice(r)) }}</div>
            <span class="rt-sub" :style="{ color: pctColor(showPct(r)) }">{{ pctText(showPct(r)) }}</span>
          </div>
          <div class="rt-c wt">
            <div>{{ fmtNum(r.wt1, 1) }} / {{ fmtNum(r.wt2, 1) }}</div>
            <span class="rt-sub">斜率 {{ fmtNum(r.slope, 2) }} · ±{{ fmtNum(r.level, 0) }}</span>
          </div>
          <div class="rt-c zone">
            <NTag size="small" :bordered="false" :type="r.zone === 'oversold' ? 'error' : 'success'">
              {{ zoneLabel[r.zone] || r.zone }}{{ r.extreme ? '·极端' : '' }}
            </NTag>
          </div>
          <div class="rt-c cross">
            <NTag size="small" :bordered="false" :type="r.cross === 'golden' ? 'error' : r.cross === 'death' ? 'success' : 'default'">
              {{ crossLabel[r.cross] || '未交叉' }}
            </NTag>
          </div>
          <div class="rt-c turn">
            <NTag size="small" :bordered="false" :type="r.turn && r.turn !== 'none' ? 'warning' : 'default'">
              {{ turnLabel[r.turn] || '—' }}
            </NTag>
          </div>
          <div class="rt-c confirm">
            <NTooltip v-if="(r.confirms || []).length" trigger="hover" :z-index="10002" style="max-width: 280px;">
              <template #trigger>
                <span class="board-ellipsis">{{ confirmText(r) }}</span>
              </template>
              {{ (r.confirms || []).join('、') }}
            </NTooltip>
            <span v-else class="rt-sub">—</span>
          </div>
          <div class="rt-c board">
            <NTooltip v-if="boardOf(r)" trigger="hover" :z-index="10002" style="max-width: 340px;">
              <template #trigger>
                <span class="board-ellipsis">{{ boardText(r) }}</span>
              </template>
              {{ boardTitle(r) }}
            </NTooltip>
            <span v-else class="rt-sub">—</span>
          </div>
          <div class="rt-c score">
            <div>{{ r.reboundScore || 0 }}</div>
            <span class="rt-sub">回撤 {{ fmtNum(r.drawdown, 1) }}% · 量比 {{ fmtNum(r.volRatio, 2) }}</span>
          </div>
          <div class="rt-c bars">
            <div>{{ r.zoneBars }} {{ zoneUnitOf(r.klt) }}</div>
            <span class="rt-sub">{{ r.zoneStart }} 起</span>
          </div>
          <div class="rt-c op">
            <NButton size="tiny" quaternary type="info" @click="openKline(r)">K线</NButton>
          </div>
        </div>
      </div>
    </div>

    <NModal
      v-model:show="klineShow"
      :title="`${klineName || klineCode} — K线`"
      preset="card"
      :z-index="10010"
      :style="KLINE_MODAL_STYLE"
      :content-style="KLINE_MODAL_CONTENT_STYLE"
    >
      <div ref="klineWrapRef">
        <StockLightweightKlineChart
          v-if="klineShow"
          :key="'wt-scan-kline-' + klineCode"
          :code="klineCode"
          :stock-name="klineName"
          :dark-theme="darkTheme"
          :chart-height="klineChartHeight"
        />
      </div>
    </NModal>
  </div>
</template>

<style scoped>
.scan-panel {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.section {
  padding: 10px 12px;
  border-radius: 8px;
}
.field {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 96px;
}
.result-table {
  margin-top: 8px;
  border-radius: 6px;
  overflow: hidden;
  border: 1px solid rgba(128, 128, 128, 0.18);
}
.rt-row {
  display: flex;
  align-items: center;
  padding: 6px 8px;
  border-bottom: 1px solid rgba(128, 128, 128, 0.12);
  font-size: 12px;
  gap: 4px;
}
.rt-row:last-child {
  border-bottom: none;
}
.rt-head {
  font-weight: 600;
  background: rgba(128, 128, 128, 0.06);
}
.rt-c {
  min-width: 0;
}
.rt-c.stock { flex: 1.2; }
.rt-c.num { flex: 0.7; }
.rt-c.wt { flex: 1; }
.rt-c.zone { flex: 0.7; }
.rt-c.cross { flex: 0.8; }
.rt-c.turn { flex: 0.9; }
.rt-c.confirm { flex: 1.1; }
.rt-c.board { flex: 1.1; }
.rt-c.score { flex: 0.6; }
.rt-c.bars { flex: 0.7; }
.rt-c.op { flex: 0.45; text-align: right; }
.board-ellipsis {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.rt-sub {
  display: block;
  color: rgba(128, 128, 128, 0.9);
  font-size: 11px;
}
</style>
