<script setup lang="ts">
// 公告资讯：统一使用币润开放平台（bi.run）公开数据接口，支持频道与交易所筛选。
// 后端 FetchExchangeAnnouncements 双通道（直连优先 → 合约代理），国内直连受限时自动降级。
import {computed, h, onBeforeMount, ref} from 'vue'
import {NTooltip} from 'naive-ui'
import { GetExchangeAnnouncements } from '../../wailsjs/go/main/MarketService';
import {BrowserOpenURL} from "../../wailsjs/runtime";

const props = defineProps({
  darkTheme: {type: Boolean, default: false},
})

const loading = ref(false)
const errorMsg = ref('')
const rows = ref<any[]>([])
const channel = ref('')
const exchange = ref('')
const page = ref(1)
const hasMore = ref(false)

/** 币润频道目录（list_channels，2026-12 核对）：交易所公告频道可叠加交易所筛选 */
const channelOptions = [
  {label: '全部频道', value: ''},
  {label: '要闻', value: 'important'},
  {label: '一手信源', value: 'primary'},
  {label: '交易所公告', value: 'exchange'},
  {label: '上新', value: 'listing'},
  {label: '价格异动', value: 'price'},
  {label: 'OI异动', value: 'oi'},
  {label: '行情监测', value: 'monitor'},
  {label: '巨鲸链上', value: 'whale'},
  {label: '宏观', value: 'macro'},
  {label: '美股', value: 'stocks'},
  {label: 'AI行业', value: 'ai'},
]

/** 交易所目录（list_channels.exchanges）：仅「交易所公告」频道生效 */
const exchangeOptions = [
  {label: '全部交易所', value: ''},
  {label: 'Binance', value: 'binance'},
  {label: 'OKX', value: 'okx'},
  {label: 'Bybit', value: 'bybit'},
  {label: 'Bitget', value: 'bitget'},
  {label: 'Upbit', value: 'upbit'},
  {label: 'Bithumb', value: 'bithumb'},
  {label: 'KuCoin', value: 'kucoin'},
  {label: 'Kraken', value: 'kraken'},
  {label: 'HTX', value: 'htx'},
  {label: 'Gate', value: 'gate'},
  {label: 'Bitfinex', value: 'bitfinex'},
  {label: 'MEXC', value: 'mexc'},
]

// catalog 协议：频道 或 频道:交易所（后端 fetchBiRunNews 解析）
const catalog = computed(() =>
  channel.value === 'exchange' && exchange.value ? `exchange:${exchange.value}` : channel.value)

function fmtTime(ms: any): string {
  const n = Number(ms)
  if (!Number.isFinite(n) || n <= 0) return '-'
  const d = new Date(n)
  const p = (v: number) => String(v).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`
}

function openRow(row: any) {
  if (row.url) BrowserOpenURL(row.url)
}

async function fetchData(nextPage = 1) {
  try {
    loading.value = true
    errorMsg.value = ''
    const list = await GetExchangeAnnouncements('birun', catalog.value, nextPage)
    rows.value = nextPage > 1 ? [...rows.value, ...(list || [])] : (list || [])
    page.value = nextPage
    hasMore.value = (list || []).length >= 50
  } catch (e: any) {
    errorMsg.value = '获取公告失败：' + (e?.message || e)
  } finally {
    loading.value = false
  }
}

function onFilterChange() {
  if (channel.value !== 'exchange') exchange.value = ''
  fetchData(1)
}

onBeforeMount(() => fetchData(1))

const titleSpan = (row: any) =>
  h('span',
    {
      style: `cursor:${row.url ? 'pointer' : 'default'}`,
      onClick: () => openRow(row),
    },
    row.title)

const columns = computed(() => [
  {
    title: '时间',
    key: 'publishedAt',
    width: 145,
    render: (row: any) => h('span', {style: 'font-size:12px; color: var(--n-text-color-disabled, #999)'}, fmtTime(row.publishedAt)),
  },
  {
    title: '分类',
    key: 'catalog',
    width: 150,
    ellipsis: {tooltip: true},
    render: (row: any) => row.catalog || '-',
  },
  {
    title: '标题',
    key: 'title',
    ellipsis: {tooltip: true},
    render: (row: any) =>
      row.summary
        ? h(NTooltip, {trigger: 'hover', placement: 'top-start', style: 'max-width: 420px'},
            {
              trigger: () => titleSpan(row),
              default: () => h('span', {style: 'white-space: normal; word-break: break-all; font-size: 12px'}, row.summary),
            })
        : titleSpan(row),
  },
])
</script>

<template>
  <div class="exchange-news-panel" style="--wails-draggable:no-drag">
    <n-flex align="center" :size="8" style="margin-bottom: 10px">
      <n-select
        v-model:value="channel"
        size="small"
        style="width: 140px"
        :options="channelOptions"
        @update:value="onFilterChange"
      />
      <n-select
        v-model:value="exchange"
        size="small"
        style="width: 140px"
        :options="exchangeOptions"
        :disabled="channel !== 'exchange'"
        @update:value="fetchData(1)"
      />
      <n-button size="small" :loading="loading" @click="fetchData(1)">刷新</n-button>
      <n-text depth="3" style="font-size: 12px">币润快讯（bi.run）· 交易所公告/要闻/行情监测/链上异动 · 交易所筛选仅「交易所公告」频道生效 · 点击标题打开原文</n-text>
    </n-flex>

    <n-alert v-if="errorMsg && rows.length === 0" type="warning" :bordered="false" style="margin-bottom: 10px">
      <template #header>
        {{ errorMsg }}
        <n-button size="tiny" type="primary" @click="fetchData(1)" style="margin-left: 10px">重试</n-button>
      </template>
    </n-alert>

    <n-spin :show="loading" size="small" class="exchange-news-panel__body">
      <n-data-table
        :columns="columns"
        :data="rows"
        :bordered="false"
        :single-line="false"
        size="small"
        striped
        flex-height
        :row-props="(row) => (row.url ? {style: 'cursor: pointer', onClick: () => openRow(row)} : {})"
      />
    </n-spin>

    <n-flex justify="center" style="margin-top: 10px" v-if="rows.length > 0">
      <n-button size="small" :loading="loading" :disabled="!hasMore" @click="fetchData(page + 1)">
        {{ hasMore ? '加载更多' : '没有更多了' }}
      </n-button>
    </n-flex>
  </div>
</template>

<style scoped>
.exchange-news-panel {
  height: 100%;
  min-height: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}
.exchange-news-panel__body {
  flex: 1 1 0;
  min-height: 0;
}
.exchange-news-panel__body :deep(.n-spin-content) {
  height: 100%;
  min-height: 0;
}
.exchange-news-panel__body :deep(.n-data-table) {
  height: 100%;
}
</style>
