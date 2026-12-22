<script setup lang="ts">
import {onBeforeMount, onBeforeUnmount, ref} from 'vue'
import {GetUSStockRanking} from '../../wailsjs/go/main/MarketService';
import KLineChart from "./KLineChart.vue";
import {usePolling} from "../utils/usePolling";

const {kind} = defineProps(
    {
      // gainer 涨幅榜 / loser 跌幅榜 / active 活跃榜
      kind: {
        type: String,
        default: 'gainer'
      }
    }
)
// Yahoo 为轮询式快照源，30s 刷新足够；窗口隐藏自动暂停、组件卸载自动清理
const task = usePolling(fetchList, 30000)
const list = ref([])
const loading = ref(false)
const errorMsg = ref('')

async function fetchList() {
  try {
    loading.value = true
    errorMsg.value = ''
    const res = await GetUSStockRanking(kind, 50)
    list.value = res || []
    if (list.value.length === 0) {
      errorMsg.value = '暂无数据，可能为API请求失败或休市'
    }
  } catch (e) {
    console.error('fetchUSStockRanking error:', e)
    errorMsg.value = '请求失败: ' + (e?.message || e || '未知错误')
  } finally {
    loading.value = false
  }
}

onBeforeMount(() => {
  fetchList()
  task.start()
})

onBeforeUnmount(() => {
  task.stop()
})

function formatVolume(value: number): string {
  if (!value) return '—'
  if (value >= 1e8) return (value / 1e8).toFixed(2) + '亿股'
  if (value >= 1e4) return (value / 1e4).toFixed(2) + '万股'
  return value + '股'
}

function formatMarketCap(value: number): string {
  if (!value) return '—'
  if (value >= 1e12) return (value / 1e12).toFixed(2) + '万亿美元'
  if (value >= 1e8) return (value / 1e8).toFixed(2) + '亿美元'
  return value + '美元'
}

function changeType(item): string {
  if (item.changePercent > 0) return 'error'
  if (item.changePercent < 0) return 'success'
  return 'default'
}
</script>

<template>
  <n-spin :show="loading" size="small">
    <n-alert v-if="errorMsg && list.length === 0" type="warning" style="margin-bottom: 10px" :bordered="false">
      <template #header>
        {{ errorMsg }}
        <n-button size="tiny" type="primary" @click="fetchList" style="margin-left: 10px">重试</n-button>
      </template>
    </n-alert>
    <n-table striped size="small">
      <n-thead>
        <n-tr>
          <n-th>排名</n-th>
          <n-th>股票名称</n-th>
          <n-th>涨跌幅</n-th>
          <n-th>涨跌额</n-th>
          <n-th>当前价格</n-th>
          <n-th>成交量</n-th>
          <n-th>市值</n-th>
        </n-tr>
      </n-thead>
      <n-tbody>
        <n-tr v-for="item in list" :key="item.code">
          <n-td><n-text type="info">{{ item.rank }}</n-text></n-td>
          <n-td><n-text type="info">
            <n-popover trigger="hover" placement="right">
              <template #trigger>
                <span style="display:inline-flex; align-items:center; gap:4px;">
                  <n-tag type="info" :bordered="false">{{item.name}} {{item.symbol}}</n-tag>
                </span>
              </template>
              <k-line-chart style="width: 800px" :code="item.code" :chart-height="500" :stockName="item.name" :k-days="20" :dark-theme="true"></k-line-chart>
            </n-popover>
          </n-text></n-td>
          <n-td><n-text :type="changeType(item)">{{ item.changePercent > 0 ? '+' : '' }}{{ Number(item.changePercent).toFixed(2) }}%</n-text></n-td>
          <n-td><n-text :type="changeType(item)">{{ item.changePrice > 0 ? '+' : '' }}{{ Number(item.changePrice).toFixed(2) }}</n-text></n-td>
          <n-td><n-text type="info">${{ item.price }}</n-text></n-td>
          <n-td><n-text type="info">{{ formatVolume(item.volume) }}</n-text></n-td>
          <n-td><n-text type="info">{{ formatMarketCap(item.marketCap) }}</n-text></n-td>
        </n-tr>
      </n-tbody>
    </n-table>
  </n-spin>
</template>

<style scoped>

</style>
