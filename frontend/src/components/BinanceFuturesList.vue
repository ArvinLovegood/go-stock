<script setup lang="ts">
// 币安 USDT-M 永续合约榜单：24h 行情 + 资金费率/标记价/基差，支持搜索、排序与详情查看。
// 数据来自 fapi.binance.com；国内直连受限时由后端自动降级用户代理，仍不可达则提示配置代理。
import {computed, h, onBeforeUnmount, onBeforeMount, ref, watch} from 'vue'
import {usePolling} from '../utils/usePolling'
import { GetBinanceFuturesPremium, GetBinanceFuturesSymbols, GetBinanceFuturesTicker } from '../../wailsjs/go/main/MarketService';
import BinanceDerivativesPanel from "./BinanceDerivativesPanel.vue";
import StockLightweightKlineChart from "./StockLightweightKlineChart.vue";
import {KLINE_MODAL_CONTENT_STYLE, KLINE_MODAL_STYLE_AUTO, useKlineModalFit} from "./kline/useKlineModalFit";

const props = defineProps({
  darkTheme: {type: Boolean, default: false},
  // 品种过滤：all=全部，crypto=加密永续，tradfi=美股/TradFi 永续（TRADIFI_PERPETUAL）
  market: {type: String, default: 'all'},
  // 页签激活状态：只有激活的列表才启动轮询（多页签同时轮询会挤占后端 4 并发通道导致全部转圈）
  active: {type: Boolean, default: false},
})

const REFRESH_MS = 5000
const loading = ref(false)
const errorMsg = ref('')
/** 合并后的榜单数据：ticker 为主，叠加 premium 的资金费率/标记价/基差与 symbol 的展示名 */
const rows = ref<any[]>([])
const keyword = ref('')
const sortBy = ref<'percent' | 'amount' | 'funding'>('amount')

const detailShow = ref(false)
const detailSymbol = ref('')
const detailName = ref('')
const detailTab = ref('derivatives')

// K 线弹窗尺寸对齐全站约定：宽度吃满视口 92%，图表高度按弹窗卡片实测高度反推铺满
const klineWrapRef = ref(null)
const {
  chartHeight: klineChartHeight,
  attach: attachKlineFit,
  detach: detachKlineFit,
} = useKlineModalFit(klineWrapRef)
watch([detailShow, detailTab], ([show, tab]) => {
  if (show && tab === 'kline') attachKlineFit()
  else detachKlineFit()
})

/** symbol(大写) → {展示名, 是否 TradFi 永续} */
let symbolMeta: Record<string, { name: string; isTradFi: boolean }> = {}

function num(v: any): number {
  const n = Number(v)
  return Number.isFinite(n) ? n : 0
}

/** 涨跌配色：红涨绿跌（与 A 股习惯一致） */
function pctColor(n: number): string {
  if (n > 0) return '#ef4444'
  if (n < 0) return '#22c55e'
  return ''
}

/** 成交额（USDT）按中文单位缩写 */
function fmtAmount(v: any): string {
  const n = num(v)
  if (n >= 1e8) return (n / 1e8).toFixed(2) + '亿'
  if (n >= 1e4) return (n / 1e4).toFixed(2) + '万'
  return n.toFixed(0)
}

/** 价格：过大/过小时保留合适精度 */
function fmtPrice(v: any): string {
  const n = num(v)
  if (n >= 1000) return n.toFixed(1)
  if (n >= 1) return n.toFixed(3)
  // 小价格合约（<1）精确到 6 位小数；极小值退回 4 位有效数字避免显示成全零
  return n !== 0 && Math.abs(n) < 0.0001 ? n.toPrecision(4) : n.toFixed(6)
}

/** 资金费率（小数）→ 百分比字符串，保留 4 位 */
function fmtRate(v: any): string {
  return (num(v) * 100).toFixed(4) + '%'
}

const filtered = computed(() => {
  const kw = keyword.value.trim().toUpperCase()
  let list = rows.value
  if (props.market === 'crypto') {
    list = list.filter((r) => !r.isTradFi)
  } else if (props.market === 'tradfi') {
    list = list.filter((r) => r.isTradFi)
  }
  if (kw) {
    list = list.filter((r) =>
      String(r.symbol || '').toUpperCase().includes(kw) ||
      String(r.name || '').toUpperCase().includes(kw),
    )
  }
  const sorted = [...list]
  if (sortBy.value === 'percent') {
    sorted.sort((a, b) => num(b.priceChangePercent) - num(a.priceChangePercent))
  } else if (sortBy.value === 'funding') {
    sorted.sort((a, b) => Math.abs(num(b.lastFundingRate)) - Math.abs(num(a.lastFundingRate)))
  } else {
    sorted.sort((a, b) => num(b.quoteVolume) - num(a.quoteVolume))
  }
  return sorted
})

async function fetchData() {
  try {
    loading.value = true
    errorMsg.value = ''
    const [tickers, premiums] = await Promise.all([
      GetBinanceFuturesTicker(''),
      GetBinanceFuturesPremium(),
    ])
    if (symbolMeta && Object.keys(symbolMeta).length === 0) {
      const symbols = await GetBinanceFuturesSymbols()
      for (const s of symbols || []) {
        symbolMeta[String(s.symbol || '').toUpperCase()] = {
          name: s.displayName || s.symbol,
          isTradFi: !!s.isTradFi,
        }
      }
    }
    const premiumMap: Record<string, any> = {}
    for (const p of premiums || []) {
      premiumMap[String(p.symbol || '').toUpperCase()] = p
    }
    const merged: any[] = []
    for (const t of tickers || []) {
      const sym = String(t.symbol || '').toUpperCase()
      const p = premiumMap[sym] || {}
      const mark = num(p.markPrice)
      const index = num(p.indexPrice)
      const basis = index > 0 ? ((mark - index) / index) * 100 : 0
      const meta = symbolMeta[sym]
      merged.push({
        symbol: sym,
        name: meta?.name || sym,
        isTradFi: !!meta?.isTradFi,
        lastPrice: t.lastPrice,
        priceChange: t.priceChange,
        priceChangePercent: t.priceChangePercent,
        highPrice: t.highPrice,
        lowPrice: t.lowPrice,
        quoteVolume: t.quoteVolume,
        markPrice: p.markPrice,
        indexPrice: p.indexPrice,
        basis,
        lastFundingRate: p.lastFundingRate,
      })
    }
    rows.value = merged
    if (merged.length === 0) {
      errorMsg.value = '合约数据不可达：请在「设置 → 合约代理」中配置代理后重试'
    }
  } catch (e: any) {
    console.error('fetchBinanceFutures error:', e)
    errorMsg.value = '请求失败: ' + (e?.message || e || '未知错误')
  } finally {
    loading.value = false
  }
}

// usePolling：窗口隐藏（最小化/托盘）时自动暂停轮询，恢复可见后自动续跑
const {start: startPolling, stop: stopPolling} = usePolling(fetchData, REFRESH_MS)

function startRefresh() {
  stopRefresh()
  fetchData()
  // 加密合约 7x24 交易，无需交易时段判断
  startPolling()
}

function stopRefresh() {
  stopPolling()
}

// 仅激活页签才轮询：切走即停，切回立即刷新并重启轮询
watch(() => props.active, (v) => {
  if (v) startRefresh()
  else stopRefresh()
})

function openDetail(row: any) {
  detailSymbol.value = row.symbol
  detailName.value = row.name || row.symbol
  detailTab.value = 'derivatives'
  detailShow.value = true
}

onBeforeMount(() => {
  if (props.active) startRefresh()
})

onBeforeUnmount(() => {
  stopRefresh()
})

const columns = computed(() => [
  {
    title: '合约',
    key: 'name',
    width: 180,
    render: (row: any) => `${row.name} ${row.symbol}`,
  },
  {
    title: '最新价',
    key: 'lastPrice',
    render: (row: any) => fmtPrice(row.lastPrice),
  },
  {
    title: '24h涨跌幅',
    key: 'priceChangePercent',
    render: (row: any) => {
      const n = num(row.priceChangePercent)
      const icon = n > 0 ? '↑' : n < 0 ? '↓' : ''
      const color = pctColor(n)
      return h('span', {style: color ? {color, fontWeight: '600'} : undefined}, `${n.toFixed(2)}% ${icon}`)
    },
  },
  {
    title: '24h成交额',
    key: 'quoteVolume',
    render: (row: any) => fmtAmount(row.quoteVolume),
  },
  {
    title: '资金费率',
    key: 'lastFundingRate',
    render: (row: any) => fmtRate(row.lastFundingRate),
  },
  {
    title: '标记价',
    key: 'markPrice',
    render: (row: any) => fmtPrice(row.markPrice),
  },
  {
    title: '基差',
    key: 'basis',
    render: (row: any) => num(row.basis).toFixed(3) + '%',
  },
  {
    title: '操作',
    key: 'action',
    width: 90,
    render: (row: any) => '详情',
  },
])
</script>

<template>
  <div class="bn-futures-list" style="--wails-draggable:no-drag">
    <n-flex align="center" :size="8" style="margin-bottom: 10px">
      <n-input
        v-model:value="keyword"
        placeholder="搜索合约（如 BTC / ETHUSDT）"
        clearable
        size="small"
        style="max-width: 240px"
      />
      <n-select
        v-model:value="sortBy"
        size="small"
        style="width: 150px"
        :options="[
          {label: '按成交额', value: 'amount'},
          {label: '按涨跌幅', value: 'percent'},
          {label: '按资金费率', value: 'funding'},
        ]"
      />
      <n-button size="small" @click="fetchData">刷新</n-button>
      <n-text depth="3" style="font-size: 12px">共 {{ filtered.length }} 个合约 · 每 {{ REFRESH_MS / 1000 }} 秒自动刷新</n-text>
    </n-flex>

    <n-alert v-if="errorMsg && rows.length === 0" type="warning" :bordered="false" style="margin-bottom: 10px">
      <template #header>
        {{ errorMsg }}
        <n-button size="tiny" type="primary" @click="fetchData" style="margin-left: 10px">重试</n-button>
      </template>
    </n-alert>

    <n-spin :show="loading" size="small" class="bn-futures-list__body">
      <n-data-table
        :columns="columns"
        :data="filtered"
        :bordered="false"
        :single-line="false"
        size="small"
        striped
        flex-height
        :row-props="(row) => ({ style: 'cursor: pointer', onClick: () => openDetail(row) })"
        :row-class-name="(row) => (num(row.priceChangePercent) > 0 ? 'bn-row-up' : num(row.priceChangePercent) < 0 ? 'bn-row-down' : '')"
      />
    </n-spin>

    <n-modal
      v-model:show="detailShow"
      preset="card"
      :title="detailName + ' ' + detailSymbol + ' 永续合约详情'"
      :style="KLINE_MODAL_STYLE_AUTO"
      :content-style="KLINE_MODAL_CONTENT_STYLE"
    >
      <n-tabs v-model:value="detailTab" type="line" animated>
        <n-tab-pane name="derivatives" tab="衍生指标">
          <BinanceDerivativesPanel
            v-if="detailShow"
            :symbol="detailSymbol"
            :name="detailName"
            :dark-theme="props.darkTheme"
          />
        </n-tab-pane>
        <n-tab-pane name="kline" tab="K 线">
          <div ref="klineWrapRef">
            <StockLightweightKlineChart
              v-if="detailShow"
              :code="'bn:' + detailSymbol"
              :stock-name="detailName"
              :dark-theme="props.darkTheme"
              :chart-height="klineChartHeight"
              :realtime-interval-ms="5000"
            />
          </div>
        </n-tab-pane>
      </n-tabs>
    </n-modal>
  </div>
</template>

<style scoped>
.bn-futures-list {
  height: 100%;
  min-height: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}
.bn-futures-list__body {
  flex: 1 1 0;
  min-height: 0;
}
.bn-futures-list__body :deep(.n-spin-content) {
  height: 100%;
  min-height: 0;
}
.bn-futures-list__body :deep(.n-data-table) {
  height: 100%;
}
:deep(.bn-row-up td) {
  background-color: rgba(239, 68, 68, 0.06);
}
:deep(.bn-row-down td) {
  background-color: rgba(34, 197, 94, 0.06);
}
</style>