<script setup lang="ts">
import {onBeforeMount, onBeforeUnmount, ref} from 'vue'
import { HotStock, IsTradingTime } from '../../wailsjs/go/main/MarketService';
import KLineChart from "./KLineChart.vue";
import {ArrowDown, ArrowUp} from "@vicons/ionicons5";
import {usePolling} from "../utils/usePolling";

const {marketType}=defineProps(
    {
      marketType: {
        type: String,
        default: '10'
      }
    }
)
// 轮询统一走 usePolling：窗口隐藏自动暂停、组件卸载自动清理
const task = usePolling(fetchHotStock, 5000)
const checkTask = usePolling(() => {
  IsTradingTime().then(trading => {
    if (trading && !refreshing.value) {
      startRefresh()
    } else if (!trading && refreshing.value) {
      startCheckLoop()
    }
  }).catch(() => {})
}, 60000)
const refreshing = ref(false)
const list = ref([])
const loading = ref(false)
const errorMsg = ref('')

async function fetchHotStock() {
  try {
    loading.value = true
    errorMsg.value = ''
    const res = await HotStock(marketType)
    list.value = res || []
    if (list.value.length === 0) {
      errorMsg.value = '暂无数据，可能为API请求失败或休市'
    }
  } catch (e) {
    console.error('fetchHotStock error:', e)
    errorMsg.value = '请求失败: ' + (e?.message || e || '未知错误')
  } finally {
    loading.value = false
  }
}

function startRefresh() {
  task.start()
  checkTask.start()
  refreshing.value = true
}

function startCheckLoop() {
  task.stop()
  checkTask.start()
  refreshing.value = false
}

onBeforeMount(async () => {
  const trading = await IsTradingTime().catch(() => true)
  if (trading) {
    startRefresh()
  } else {
    fetchHotStock()
    startCheckLoop()
  }
})

onBeforeUnmount(()=>{
  task.stop()
  checkTask.stop()
})

function getMarketCode(item) {
  if (item.exchange	 === 'SZ') {
    return item.code.toLowerCase()
  }
  if (item.exchange	 === 'SH') {
    return item.code.toLowerCase()
  }
  if (item.exchange	 === 'HK') {
    return (item.exchange + item.code).toLowerCase()
  }
  return ("gb_"+item.code).toLowerCase()
}
</script>

<template>
  <n-spin :show="loading" size="small">
    <n-alert v-if="errorMsg && list.length === 0" type="warning" style="margin-bottom: 10px" :bordered="false">
      <template #header>
        {{ errorMsg }}
        <n-button size="tiny" type="primary" @click="fetchHotStock" style="margin-left: 10px">重试</n-button>
      </template>
    </n-alert>
    <n-table striped size="small">
      <n-thead>
        <n-tr>
          <n-th>股票名称</n-th>
          <n-th>涨跌幅</n-th>
          <n-th>当前价格</n-th>
          <n-th>热度</n-th>
          <n-th>热度变化</n-th>
          <n-th>排名变化</n-th>
        </n-tr>
      </n-thead>
      <n-tbody>
        <n-tr v-for="item in list" :key="item.code">
          <n-td><n-text type="info">
            <n-popover trigger="hover" placement="right">
              <template #trigger>
                <span style="display:inline-flex; align-items:center; gap:4px;">
                  <n-tag type="info" :bordered="false">  {{item.name}} {{item.code}}</n-tag>
                  <n-tag v-if="item.popularity_tag" size="tiny" type="error" :bordered="false">{{item.popularity_tag}}</n-tag>
                  <n-tag size="tiny" :type="item.source === 'em' ? 'warning' : (item.source === 'ths' ? 'success' : 'default')" :bordered="false">
                    {{ item.source === 'em' ? '东财人气' : (item.source === 'ths' ? '同花顺' : '雪球热度') }}
                  </n-tag>
                </span>
              </template>
              <k-line-chart style="width: 800px" :code="getMarketCode(item)" :chart-height="500" :stockName="item.name" :k-days="20" :dark-theme="true"></k-line-chart>
            </n-popover>
          </n-text></n-td>
          <n-td><n-text :type="item.percent>0?'error':'success'">{{item.percent}}%</n-text></n-td>
          <n-td><n-text type="info">{{item.current}}</n-text></n-td>
          <n-td><n-text type="info">{{ item.source === 'em' ? '第' + item.value + '名' : item.value }}</n-text></n-td>
          <n-td>
            <n-text v-if="item.source === 'em'" type="info">—</n-text>
            <n-text v-else :type="item.increment>0?'error':(item.increment<0?'success':'default')">
              {{item.increment}}
              <n-icon v-if="item.increment>0" :component="ArrowUp"/>
              <n-icon v-else-if="item.increment<0" :component="ArrowDown"/>
            </n-text>
          </n-td>
          <n-td>
            <n-text  :type="item.rank_change>0?'error':'success'">
              {{item.rank_change}}
              <n-icon v-if="item.rank_change>0" :component="ArrowUp"/>
              <n-text v-else-if="item.rank_change==0" ></n-text>
              <n-icon v-else :component="ArrowDown"/>
            </n-text>
          </n-td>
        </n-tr>
      </n-tbody>
    </n-table>
  </n-spin>
</template>

<style scoped>

</style>