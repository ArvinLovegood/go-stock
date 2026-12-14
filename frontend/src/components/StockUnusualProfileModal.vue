<script setup>
/**
 * 个股异动画像弹窗（公共组件）
 *
 * 展示单只股票近 N 日的通达信异动类型分布与逐日多空趋势，N 支持快捷切换。
 * 数据来自后端 GetTdxUnusualStockProfile，口径与「通达信主力异动统计看板」完全一致
 * （复用同一套 TdxUnusualTrend 关键词判定，个股数字可与看板加总对齐）。
 *
 * 使用方式（父组件）：
 *   <StockUnusualProfileModal ref="profileRef" :dark-theme="darkTheme" :default-days="5" />
 *   profileRef.value.open({ stockCode: '603986', stockName: '兆易创新' })
 *
 * 也可用 v-model:show 受控，但推荐用 ref.open() 一行调用。
 */
import {computed, h, nextTick, onBeforeUnmount, reactive, ref, watch} from 'vue'
import * as echarts from "../echartsSetup";
import {NEmpty, NModal, NSpin, NTag, NText, useMessage} from 'naive-ui'
import { GetTdxUnusualStockProfile } from '../../wailsjs/go/main/StockService'

const props = defineProps({
  // 深色主题：父组件传入，用于图表文字/轴线取色
  darkTheme: {type: Boolean, default: false},
  // 默认统计天数，与调用方页面的 N 日口径保持一致
  defaultDays: {type: Number, default: 5},
})
const emit = defineEmits(['update:show'])

const message = useMessage()

const modal = reactive({
  visible: false,
  loading: false,
  pendingLoad: false,
  stockCode: '',
  stockName: '',
  days: props.defaultDays,
  data: null,
})

let typeChart = null
let trendChart = null

// 快捷天数标签
const dayOptions = [5, 10, 20, 30, 60]

// ===== 主题配色（与看板共用同一套取值，保证观感一致）=====
const textColor = () => (props.darkTheme ? '#e5e7eb' : '#333')
const mutedColor = () => (props.darkTheme ? '#9aa4b2' : '#6b7280')
const axisLineColor = () => (props.darkTheme ? '#3f4756' : '#d4d7dd')

function axisCommon() {
  return {
    axisLine: {lineStyle: {color: axisLineColor()}},
    axisTick: {lineStyle: {color: axisLineColor()}},
    axisLabel: {color: mutedColor(), fontSize: 11},
    splitLine: {lineStyle: {color: axisLineColor(), type: 'dashed', opacity: 0.6}},
    nameTextStyle: {color: mutedColor(), fontSize: 11},
  }
}

// 「其他」是长尾合并项，用中性灰，避免冒充利好/利空
function colorOf(trend, name) {
  if (name === '其他') return props.darkTheme ? '#5a6373' : '#b8bcc4'
  return trend === 1 ? '#ef4444' : trend === -1 ? '#22c55e' : '#549EC8'
}

// ===== 对外方法 =====
/**
 * 打开弹窗。
 * @param {{stockCode: string, stockName?: string, days?: number}} opts
 */
function open(opts) {
  const code = String(opts?.stockCode || '').trim()
  if (!code) {
    message.warning('缺少股票代码')
    return
  }
  // 切换股票时释放上一只的图表实例，避免在旧 DOM 上残留
  disposeCharts()
  modal.data = null
  modal.stockCode = code
  modal.stockName = opts.stockName || code
  modal.days = opts.days || props.defaultDays
  // 先让弹窗可见（触发打开动画），取数与建图交给 after-enter。
  // 若在这里直接 await，弹窗动画与两次 echarts.init 会挤在同一帧，表现为点开卡顿。
  modal.pendingLoad = true
  modal.visible = true
  emit('update:show', true)
}

function close() {
  modal.visible = false
  emit('update:show', false)
}

defineExpose({open, close})

// ===== 数据加载 =====
async function onAfterEnter() {
  if (modal.pendingLoad) {
    modal.pendingLoad = false
    await load()
  } else if (modal.data) {
    // 非首次打开，补齐图表尺寸
    renderCharts()
  }
}

async function load() {
  if (!modal.stockCode) return
  modal.loading = true
  try {
    const d = await GetTdxUnusualStockProfile(modal.stockCode, modal.days)
    modal.data = d || null
    if (d?.stockName) modal.stockName = d.stockName
    await nextTick()
    renderCharts()
  } catch (e) {
    message.error('加载个股异动画像失败：' + (e?.message || e))
    modal.data = null
  } finally {
    modal.loading = false
  }
}

async function switchDays(n) {
  if (modal.days === n) return
  modal.days = n
  await load()
}

function renderCharts() {
  renderTypeChart()
  renderTrendChart()
}

function renderTypeChart() {
  const el = document.getElementById('sup-type-chart')
  if (!el) return
  // 容器未布局出宽高时 echarts.init 会拿到 0x0，画出来是空白
  if (!el.clientWidth || !el.clientHeight) return
  if (!typeChart || typeChart.getDom() !== el) {
    typeChart?.dispose()
    typeChart = echarts.init(el)
  }
  const types = modal.data?.types || []
  typeChart.setOption({
    tooltip: {trigger: 'item', formatter: '{b}: {c} 次（{d}%）'},
    legend: {
      type: 'scroll', orient: 'vertical', right: 4, top: 'middle',
      itemWidth: 10, itemHeight: 8, itemGap: 6,
      textStyle: {fontSize: 11, color: textColor()},
    },
    series: [{
      type: 'pie',
      radius: ['32%', '58%'],
      center: ['34%', '50%'],
      data: types.map(t => ({
        name: t.typeName, value: t.count,
        itemStyle: {color: colorOf(t.trend, t.typeName)},
      })),
      avoidLabelOverlap: true,
      minAngle: 2,
      minShowLabelAngle: 2,
      label: {
        fontSize: 11,
        formatter: '{b} {c}',
        backgroundColor: 'transparent',
        padding: 0,
        color: textColor(),
        hideOverlap: true,
      },
      labelLine: {length: 8, length2: 10, smooth: true, lineStyle: {color: mutedColor()}},
    }],
  }, true)
}

function renderTrendChart() {
  const el = document.getElementById('sup-trend-chart')
  if (!el) return
  if (!el.clientWidth || !el.clientHeight) return
  if (!trendChart || trendChart.getDom() !== el) {
    trendChart?.dispose()
    trendChart = echarts.init(el)
  }
  const trend = modal.data?.trend || []
  const ax = axisCommon()
  trendChart.setOption({
    tooltip: {trigger: 'axis'},
    grid: {left: 44, right: 60, top: 34, bottom: 28},
    legend: {right: 0, top: 0, textStyle: {fontSize: 11, color: textColor()}, itemWidth: 12, itemHeight: 8},
    xAxis: {
      type: 'category', data: trend.map(t => (t.date || '').slice(5)),
      axisLine: ax.axisLine, axisTick: ax.axisTick, axisLabel: ax.axisLabel,
    },
    yAxis: {
      type: 'value', minInterval: 1,
      axisLine: {show: false}, axisTick: {show: false},
      axisLabel: ax.axisLabel, splitLine: ax.splitLine,
    },
    series: [
      {name: '利好', type: 'bar', stack: 'flow', barMaxWidth: 20,
        data: trend.map(t => t.bull || 0), itemStyle: {color: '#ef4444'}},
      {name: '利空', type: 'bar', stack: 'flow', barMaxWidth: 20,
        data: trend.map(t => -(t.bear || 0)), itemStyle: {color: '#22c55e'}},
      {name: '中性', type: 'bar', stack: 'flow', barMaxWidth: 20,
        data: trend.map(t => t.neutral || 0), itemStyle: {color: '#549EC8'}},
      {name: '净多空', type: 'line', smooth: true, symbolSize: 5,
        data: trend.map(t => (t.bull || 0) - (t.bear || 0)),
        itemStyle: {color: '#F98C24'}, lineStyle: {width: 2}},
    ],
  }, true)
}

function disposeCharts() {
  if (typeChart) { typeChart.dispose(); typeChart = null }
  if (trendChart) { trendChart.dispose(); trendChart = null }
}

// 主题切换 / 窗口尺寸变化时重绘
watch(() => props.darkTheme, async () => {
  if (!modal.visible || !modal.data) return
  await nextTick()
  renderCharts()
})

function onResize() {
  if (!modal.visible) return
  typeChart?.resize()
  trendChart?.resize()
}
if (typeof window !== 'undefined') window.addEventListener('resize', onResize)
onBeforeUnmount(() => {
  if (typeof window !== 'undefined') window.removeEventListener('resize', onResize)
  disposeCharts()
})

const summary = computed(() => {
  const d = modal.data
  if (!d || !d.total) return null
  return d
})

// 类型明细表列
const typeColumns = [
  {title: '异动类型', key: 'typeName', ellipsis: {tooltip: true}},
  {title: '次数', key: 'count', width: 90, sorter: (a, b) => a.count - b.count},
  {
    title: '倾向', key: 'trend', width: 90,
    render: (row) => h('span', {
      style: {color: row.trend === 1 ? '#ef4444' : row.trend === -1 ? '#22c55e' : ''},
    }, row.trend === 1 ? '利好' : row.trend === -1 ? '利空' : '中性'),
  },
  {
    title: '占比', key: 'ratio', width: 90,
    render: (row) => {
      const total = modal.data?.total || 0
      return total ? (row.count / total * 100).toFixed(1) + '%' : '-'
    },
  },
]

const directionColor = (d) => (d === '偏多' ? '#ef4444' : d === '偏空' ? '#22c55e' : '')
</script>

<template>
  <n-modal v-model:show="modal.visible" preset="card"
           :title="`${modal.stockName || modal.stockCode} — 异动画像`"
           style="width: 980px; max-width: calc(100vw - 32px);"
           :content-style="{padding: '12px 16px 16px'}"
           @after-enter="onAfterEnter"
           @after-leave="disposeCharts">
    <!-- 快捷天数切换 -->
    <div style="display:flex;align-items:center;gap:8px;margin-bottom:12px;flex-wrap:wrap">
      <span style="font-size:13px;opacity:.72">统计区间</span>
      <n-tag v-for="d in dayOptions" :key="d"
             :type="modal.days === d ? 'primary' : 'default'"
             :bordered="false" size="small" style="cursor:pointer;user-select:none"
             @click="switchDays(d)">
        {{ d }}日
      </n-tag>
      <span style="margin-left:auto;font-size:12px;opacity:.6">
        {{ modal.data?.startDate }} ~ {{ modal.data?.endDate }}
      </span>
    </div>

    <n-spin :show="modal.loading">
      <template v-if="summary">
        <!-- 概览卡片 -->
        <div style="display:flex;gap:12px;flex-wrap:wrap;margin-bottom:12px">
          <div style="flex:1;min-width:110px;padding:10px 12px;border-radius:8px;background:var(--n-action-color,#0000000d)">
            <div style="font-size:12px;opacity:.65">异动总数</div>
            <div style="font-size:20px;font-weight:600">{{ summary.total }}</div>
          </div>
          <div style="flex:1;min-width:110px;padding:10px 12px;border-radius:8px;background:var(--n-action-color,#0000000d)">
            <div style="font-size:12px;opacity:.65">利好 / 占比</div>
            <div style="font-size:20px;font-weight:600;color:#ef4444">
              {{ summary.bull }} <span style="font-size:13px">{{ summary.bullRatio }}%</span>
            </div>
          </div>
          <div style="flex:1;min-width:110px;padding:10px 12px;border-radius:8px;background:var(--n-action-color,#0000000d)">
            <div style="font-size:12px;opacity:.65">利空 / 占比</div>
            <div style="font-size:20px;font-weight:600;color:#22c55e">
              {{ summary.bear }} <span style="font-size:13px">{{ summary.bearRatio }}%</span>
            </div>
          </div>
          <div style="flex:1;min-width:110px;padding:10px 12px;border-radius:8px;background:var(--n-action-color,#0000000d)">
            <div style="font-size:12px;opacity:.65">多空倾向</div>
            <div style="font-size:20px;font-weight:600" :style="{color: directionColor(summary.direction)}">
              {{ summary.direction }}
              <span style="font-size:13px;opacity:.75">（{{ summary.strength }}）</span>
            </div>
          </div>
          <div style="flex:1;min-width:110px;padding:10px 12px;border-radius:8px;background:var(--n-action-color,#0000000d)">
            <div style="font-size:12px;opacity:.65">活跃天数 / 连续</div>
            <div style="font-size:20px;font-weight:600">
              {{ summary.activeDays }} / {{ summary.consecutiveDays }}
            </div>
          </div>
        </div>

        <!-- 两张图 -->
        <div style="display:flex;gap:12px;flex-wrap:wrap">
          <div style="flex:1;min-width:340px">
            <div style="font-size:13px;font-weight:600;margin-bottom:6px">
              类型分布
              <span style="font-weight:400;opacity:.6">（最高频：{{ summary.topType || '—' }}）</span>
            </div>
            <div id="sup-type-chart" style="height:340px"></div>
          </div>
          <div style="flex:1;min-width:340px">
            <div style="font-size:13px;font-weight:600;margin-bottom:6px">
              逐日多空趋势
              <span style="font-weight:400;opacity:.6">（利好向上、利空向下）</span>
            </div>
            <div id="sup-trend-chart" style="height:340px"></div>
          </div>
        </div>

        <!-- 类型明细 -->
        <div style="margin-top:12px">
          <div style="font-size:13px;font-weight:600;margin-bottom:6px">异动类型明细</div>
          <n-data-table size="small" :bordered="false" :single-line="false" striped
                        :max-height="240"
                        :columns="typeColumns" :data="summary.types"/>
        </div>
      </template>
      <n-empty v-else-if="!modal.loading"
               :description="`该股近 ${modal.days} 日无通达信异动记录`" style="padding:40px 0"/>
    </n-spin>
  </n-modal>
</template>
