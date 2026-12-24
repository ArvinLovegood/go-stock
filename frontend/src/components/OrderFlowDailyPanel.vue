<template>
  <n-layout content-style="padding: 12px 10px;">
    <n-space vertical :size="10">
      <!-- 顶部工具栏 -->
      <n-card :bordered="false" size="small">
        <n-space align="center" :size="10" wrap>
          <span style="font-weight: 600; font-size: 15px;">📊 订单流盘后机会挖掘</span>
          <n-select
              v-model:value="selectedDate"
              :options="dateOptions"
              placeholder="选择交易日"
              style="width: 160px"
              size="small"
              :loading="datesLoading"
              @update:value="onUserDateChange"
          />
          <n-select
              v-model:value="selectedBoards"
              :options="boardOptions"
              multiple
              clearable
              placeholder="板块过滤（默认全部）"
              style="width: 240px"
              size="small"
              :max-tag-count="2"
          />
          <n-button size="small" type="primary" :loading="jobRunning" @click="runJob">
            {{ jobRunning ? '执行中…' : '执行所选日期' }}
          </n-button>
          <n-tooltip trigger="hover">
            <template #trigger>
              <n-text depth="3" style="font-size: 12px;">ⓘ 使用说明</n-text>
            </template>
            交易日盘中 9:30–11:30 / 13:00–15:00 后台每分钟触发全市场滚动续采（一轮约 6~8 分钟，扫完自动接下一轮，数据实时落库）；15:40 盘后任务按完整口径补全当日并写完成标记。也可选择历史日期（近 30 天内交易日）补采；板块过滤同时作用于采集范围与报告口径（建议固定口径以保证跨日连续性分析有效）。
          </n-tooltip>
        </n-space>
      </n-card>

      <!-- 执行进度（轮询 GetOrderFlowDailyJobStatus，定时任务触发的执行也能看到） -->
      <n-card v-if="jobVisible" :bordered="false" size="small">
        <n-space vertical :size="6">
          <n-space align="center" :size="10">
            <n-tag :type="jobFailed ? 'error' : 'info'" size="small" :bordered="false">{{ phaseLabel }}</n-tag>
            <n-text strong>{{ jobStatus.tradeDate }}</n-text>
            <n-text depth="3" style="font-size: 12px;">已运行 {{ Math.floor(jobStatus.elapsedSec / 60) }} 分 {{ String(jobStatus.elapsedSec % 60).padStart(2, '0') }} 秒</n-text>
          </n-space>
          <n-progress
              type="line"
              :percentage="jobPercent"
              :status="jobFailed ? 'error' : (jobPercent >= 100 ? 'success' : 'default')"
              :show-indicator="true"
              :height="12"
          />
          <n-text depth="2" style="font-size: 12px;">
            {{ jobDetailText }}
          </n-text>
        </n-space>
      </n-card>

      <!-- 报告 / 历史数据 -->
      <n-tabs type="segment" v-model:value="activeTab">
        <n-tab-pane name="report" tab="机会挖掘报告">
          <n-card :bordered="false" size="small">
            <n-space align="center" :size="10" style="margin-bottom: 8px;">
              <n-text depth="3" style="font-size: 12px;">报告基于库内数据实时计算（切日期/改板块口径自动重算；落库进行中随进度刷新）</n-text>
              <n-button size="tiny" :loading="reportLoading" @click="recomputeReport">🔄 重新计算</n-button>
            </n-space>
            <n-spin :show="reportLoading">
              <n-alert v-if="reportError" type="error" :bordered="false">{{ reportError }}</n-alert>
              <div v-else-if="reportData" class="of-report-body">
                <div class="of-report-head">
                  <div class="of-report-title">{{ reportData.title }}</div>
                  <n-alert v-if="reportData.warning" type="warning" :bordered="false" size="small" style="margin: 6px 0;">
                    {{ reportData.warning }}
                  </n-alert>
                  <div v-if="reportData.notes.length" class="of-report-notes">
                    <div v-for="(note, i) in reportData.notes" :key="i">{{ note }}</div>
                  </div>
                </div>
                <n-grid :x-gap="12" :y-gap="12" cols="1 s:1 m:2 l:2 xl:2" responsive="screen" item-responsive>
                  <n-gi
                      v-for="(sec, idx) in reportData.sections"
                      :key="idx"
                      :span="sec.table ? '1 s:1 m:1 l:1 xl:1' : '1 s:1 m:2 l:2 xl:2'"
                  >
                    <n-card size="small" class="of-sec-card">
                      <template #header>
                        <span class="of-sec-title">{{ sec.title }}</span>
                      </template>
                      <ul v-if="sec.lines.length" class="of-sec-lines">
                        <li v-for="(line, li) in sec.lines" :key="li">{{ line }}</li>
                      </ul>
                      <n-data-table
                          v-if="sec.table"
                          :columns="sec.table.columns"
                          :data="sec.table.rows"
                          :row-key="(r) => r.__key"
                          :max-height="330"
                          :scroll-x="520"
                          :bordered="false"
                          size="small"
                          striped
                      />
                    </n-card>
                  </n-gi>
                </n-grid>
                <div v-if="reportData.footer" class="of-report-footer">{{ reportData.footer }}</div>
              </div>
              <n-empty v-else-if="!reportLoading" :description="reportEmptyText"/>
            </n-spin>
          </n-card>
        </n-tab-pane>

        <n-tab-pane name="data" tab="历史数据">
          <n-card :bordered="false" size="small">
            <n-space align="center" :size="10" style="margin-bottom: 8px;">
              <n-select
                  v-model:value="dataBoards"
                  :options="boardOptions"
                  multiple
                  clearable
                  size="small"
                  placeholder="板块筛选（默认全部）"
                  style="width: 240px"
              />
              <n-text depth="3" style="font-size: 12px;">显示 {{ filteredDataRows.length }} / {{ dailyRows.length }} 只</n-text>
            </n-space>
            <n-spin :show="dataLoading">
              <n-data-table
                  :columns="dataColumns"
                  :data="pagedRows"
                  :pagination="tablePagination"
                  :row-key="(r) => r.stockCode"
                  size="small"
                  striped
              />
              <n-text v-if="!dataLoading && dailyRows.length === 0" depth="3" style="display:block; text-align:center; padding: 16px 0;">
                {{ jobVisible && jobStatus.tradeDate === selectedDate
                    ? `⏳ ${phaseLabel}进行中（${jobPercent}%），落库完成后自动加载该日数据`
                    : '该日期暂无落库数据（DuckDB 不可用或任务未执行）' }}
              </n-text>
            </n-spin>
          </n-card>
        </n-tab-pane>

        <n-tab-pane name="minute" tab="分钟聚合明细">
          <n-card :bordered="false" size="small">
            <n-space align="center" :size="10" wrap style="margin-bottom: 10px;">
              <n-auto-complete
                  v-model:value="minuteQuery"
                  :options="minuteCandidates"
                  placeholder="输入代码/名称搜索（如 600519、茅台）"
                  style="width: 260px" size="small" clearable
                  :on-select="onMinuteCandidateSelect"
                  @keyup.enter="fetchMinuteDetail"
                  :disabled="minuteLoading"
              />
              <n-date-picker
                  v-model:formatted-value="minuteDate"
                  type="date" size="small" style="width: 150px"
                  placeholder="选择交易日"
                  value-format="yyyy-MM-dd"
                  :is-date-disabled="isWeekendDisabled"
                  :clearable="false"
                  :disabled="minuteLoading"
              />
              <n-button size="small" type="primary" :loading="minuteLoading" @click="fetchMinuteDetail">查询</n-button>
              <n-text depth="3" style="font-size: 12px;">历史日期自动落缓存（SQLite 1 天 + DuckDB 永久）；当日走实时逐笔（≤5 分钟缓存）</n-text>
            </n-space>
            <n-space v-if="recentStocks.length" :size="6" style="margin-bottom: 10px;" align="center">
              <n-text depth="3" style="font-size: 12px;">最近查看：</n-text>
              <n-tag
                  v-for="s in recentStocks"
                  :key="s.code"
                  size="small"
                  :bordered="false"
                  type="info"
                  :color="{ color: 'rgba(64,152,252,0.12)', textColor: '#4098fc' }"
                  style="cursor: pointer;"
                  @click="onRecentStockClick(s)"
              >
                {{ s.code }} {{ s.name }}
              </n-tag>
            </n-space>

            <n-spin :show="minuteLoading">
              <template v-if="minuteResult">
                <n-descriptions :column="4" size="small" bordered style="margin-bottom: 10px;">
                  <n-descriptions-item label="标的">
                    <n-text strong>{{ minuteResult.code }} {{ minuteName }}</n-text>
                    <n-tag size="tiny" :bordered="false" style="margin-left: 6px;">{{ boardOfCode(minuteResult.code) }}</n-tag>
                  </n-descriptions-item>
                  <n-descriptions-item label="交易日">{{ minuteResult.tradeDate }}</n-descriptions-item>
                  <n-descriptions-item label="主动买量(手)">{{ minuteResult.buyTotal }}</n-descriptions-item>
                  <n-descriptions-item label="主动卖量(手)">{{ minuteResult.sellTotal }}</n-descriptions-item>
                  <n-descriptions-item label="分钟Delta">
                    <n-text :type="minuteDelta >= 0 ? 'error' : 'success'" strong>{{ minuteDelta }}</n-text>
                  </n-descriptions-item>
                  <n-descriptions-item label="大单净买(万)">{{ fmtWan(minuteBigNet) }}</n-descriptions-item>
                  <n-descriptions-item label="大单买/卖笔数">{{ minuteResult.bigBuyTotal }}/{{ minuteResult.bigSellTotal }}</n-descriptions-item>
                  <n-descriptions-item label="分钟数">{{ minuteResult.minutes?.length ?? 0 }}</n-descriptions-item>
                </n-descriptions>
                <div ref="minuteChartEl" style="width: 100%; height: 320px;"></div>
                <n-data-table
                    :columns="minuteColumns"
                    :data="minuteRows"
                    :pagination="{pageSize: 30}"
                    :row-key="(r) => r.time"
                    size="small"
                    striped
                    style="margin-top: 10px;"
                />
              </template>
              <n-empty v-else-if="!minuteLoading" description="输入股票代码与交易日查询分钟聚合明细"/>
            </n-spin>
          </n-card>
        </n-tab-pane>
      </n-tabs>
    </n-space>
  </n-layout>
</template>

<script setup>
import {computed, h, nextTick, onActivated, onBeforeUnmount, onMounted, ref, watch} from 'vue'
import {NButton, NText, useMessage} from 'naive-ui'
import * as echarts from '../echartsSetup'
import {
  GenerateOrderFlowReport,
  GetOrderFlowDailyData,
  ListOrderFlowDailyDatesWithStatus,
  RunOrderFlowDailyJobForDate
} from '../../wailsjs/go/main/SystemService'
import {GetStockList, GetStockOrderFlow} from '../../wailsjs/go/main/StockService'
import {GetOrderFlowDailyJobStatus} from '../../wailsjs/go/main/SystemService'
import {IsTradingDay} from '../../wailsjs/go/main/MarketService'

const message = useMessage()

const activeTab = ref('report')
const datesLoading = ref(false)
// 已落库日期（含完成标记：complete=true 已完整落库 / false 部分数据）
const dateInfoList = ref([])
const selectedDate = ref('')
// 用户是否手动切换过日期：手动切到历史日期后，盘中新一轮采集不再自动跳回最新日期
const manuallyPickedDate = ref(false)
const reportLoading = ref(false)
const reportData = ref(null)
const reportError = ref('')
const dataLoading = ref(false)
const dailyRows = ref([])
const jobRunning = ref(false)

// 近 30 天工作日（含今天）：库里暂无落库数据时也能选择日期触发采集/查看报告
function recentWeekdayDates(days = 30) {
  const out = []
  const d = new Date()
  for (let i = 0; i < days; i++) {
    const wd = d.getDay()
    if (wd !== 0 && wd !== 6) {
      out.push(`${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`)
    }
    d.setDate(d.getDate() - 1)
  }
  return out
}
const recentDates = recentWeekdayDates(30)

const dateOptions = computed(() => {
  const stored = new Map(dateInfoList.value.map((it) => [it.date, it.complete]))
  const all = new Set([...stored.keys(), ...recentDates])
  return [...all].sort().reverse().map((d) => {
    if (!stored.has(d)) return {label: d, value: d}
    // 只有拿到完成标记的日期才标「已落库」；部分数据（盘中快照/中断残留）明确标注
    return {label: stored.get(d) ? `${d}（已落库）` : `${d}（部分数据）`, value: d}
  })
})

const boardOptions = [
  {label: '主板', value: '主板'},
  {label: '创业板', value: '创业板'},
  {label: '科创板', value: '科创板'},
  {label: '北交所', value: '北交所'},
]
const selectedBoards = ref([])
const dataBoards = ref([])
const page = ref(1)
const pageSize = ref(50)

// boardOfCode 由 6 位代码归类板块（与后端 stockBoardOfCode 口径一致）
function boardOfCode(code) {
  if (!code) return ''
  if (code.startsWith('68')) return '科创板'
  if (code.startsWith('30')) return '创业板'
  if (/^(43|83|87|88|92)/.test(code)) return '北交所'
  return '主板'
}

// 板块口径变化 → 报告与历史数据联动实时重算（实时计算的核心联动）
watch(selectedBoards, () => {
  if (selectedDate.value) onDateChange(selectedDate.value)
})
watch(dataBoards, () => { page.value = 1 })

// —— 历史数据表 ——
const fmtWan = (v) => (v == null ? '-' : (v / 1e4).toFixed(0))
const fmtPct = (v) => (v == null ? '-' : (v * 100).toFixed(1) + '%')

const dataColumns = [
  {title: '代码', key: 'stockCode', width: 90, sorter: (a, b) => a.stockCode.localeCompare(b.stockCode)},
  {title: '名称', key: 'stockName', width: 110},
  {
    title: '大单净买(万)',
    key: 'bigNetAmount',
    width: 110,
    defaultSortOrder: 'descend',
    sorter: (a, b) => a.bigNetAmount - b.bigNetAmount,
    // A 股配色惯例：红=净买（涨），绿=净卖（跌）
    render: (r) => h(NText, {type: r.bigNetAmount >= 0 ? 'error' : 'success', strong: true},
        {default: () => fmtWan(r.bigNetAmount)})
  },
  {title: '吸筹强度', key: 'bigNetRatio', width: 90, sorter: (a, b) => a.bigNetRatio - b.bigNetRatio, render: (r) => fmtPct(r.bigNetRatio)},
  {title: '总成交额(万)', key: 'totalAmount', width: 110, sorter: (a, b) => a.totalAmount - b.totalAmount, render: (r) => fmtWan(r.totalAmount)},
  {title: '净主动量(手)', key: 'deltaVol', width: 100, sorter: (a, b) => a.deltaVol - b.deltaVol, render: (r) => (r.deltaVol == null ? '-' : r.deltaVol)},
  {title: '大单买/卖笔数', key: 'bigCounts', width: 110, render: (r) => `${r.bigBuyCount ?? '-'}/${r.bigSellCount ?? '-'}`},
]

const filteredDataRows = computed(() => {
  if (!dataBoards.value || dataBoards.value.length === 0) return dailyRows.value
  return dailyRows.value.filter((r) => dataBoards.value.includes(boardOfCode(r.stockCode)))
})
const pagedRows = computed(() => {
  const start = (page.value - 1) * pageSize.value
  return filteredDataRows.value.slice(start, start + pageSize.value)
})
const tablePagination = computed(() => ({
  page: page.value,
  pageSize: pageSize.value,
  itemCount: filteredDataRows.value.length,
  showSizePicker: true,
  pageSizes: [50, 100, 200],
  onChange: (p) => (page.value = p),
  onUpdatePageSize: (s) => {
    pageSize.value = s
    page.value = 1
  },
}))

// —— 行为 ——
function latestKnownDate() {
  const all = new Set([...dateInfoList.value.map((it) => it.date), ...recentDates])
  return [...all].sort().reverse()[0] || ''
}

// 当天是否已开盘（交易日且已过 9:30 开盘）：开盘后默认展示当天最新数据（含午休/盘后），
// 开盘前（含次日开盘前）仍展示上一个交易日的数据
async function isTradingDayOpened() {
  const now = new Date()
  // A 股 9:30 开盘
  if (now.getHours() * 60 + now.getMinutes() < 9 * 60 + 30) return false
  const today = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}-${String(now.getDate()).padStart(2, '0')}`
  return IsTradingDay(today).catch(() => false)
}

async function refreshDates() {
  datesLoading.value = true
  try {
    dateInfoList.value = (await ListOrderFlowDailyDatesWithStatus()) || []
    if (!selectedDate.value) {
      if (await isTradingDayOpened()) {
        // 交易日已开盘：默认跟随当天最新数据；开盘前则走下方上一个交易日逻辑
        selectedDate.value = latestKnownDate()
      } else {
        // 非交易时段优先选最近已完整落库日期，其次最近有部分数据的日期；库里暂无数据时默认最近一个工作日
        const complete = dateInfoList.value.find((it) => it.complete)
        selectedDate.value = (complete || dateInfoList.value[0])?.date || recentDates[0] || ''
      }
      if (selectedDate.value) await onDateChange(selectedDate.value)
    }
  } finally {
    datesLoading.value = false
  }
}

function onUserDateChange(date) {
  manuallyPickedDate.value = true
  onDateChange(date)
}

let dateLoadSeq = 0

async function onDateChange(date) {
  if (!date) return
  const seq = ++dateLoadSeq
  page.value = 1
  minuteDate.value = date || null // 分钟明细页签默认跟随所选交易日
  reportLoading.value = true
  dataLoading.value = true
  reportData.value = null
  reportError.value = ''
  dailyRows.value = []
  try {
    const [report, rows] = await Promise.all([
      GenerateOrderFlowReport(date, selectedBoards.value || []),
      GetOrderFlowDailyData(date),
    ])
    // 快速连续切换日期时丢弃过期响应，防止旧日期结果覆盖新日期
    if (seq !== dateLoadSeq) return
    renderReport(report)
    dailyRows.value = rows || []
  } finally {
    if (seq === dateLoadSeq) {
      reportLoading.value = false
      dataLoading.value = false
    }
  }
}

// 后端返回结构化报告（无需 Markdown 解析）：整理为页面视图模型
function renderReport(report) {
  reportError.value = ''
  if (!report) {
    reportData.value = null
    return
  }
  if (report.error) {
    reportData.value = null
    reportError.value = report.error
    return
  }
  reportData.value = {
    title: report.title || '',
    warning: report.complete === false
      ? '该日期数据尚未完整落库：以下结果基于库内已有数据实时计算（落库进行中或曾中断），完整口径请等落库完成后刷新。'
      : '',
    notes: report.notes || [],
    sections: (report.sections || []).map((sec) => ({
      key: sec.key,
      title: sec.title,
      lines: sec.lines || [],
      table: sec.table ? toReportTable(sec.table) : null,
    })),
    footer: report.footer || '',
  }
}

// 后端表格（列定义 + 字符串行）转 naive-ui n-data-table 的 columns/rows 结构
function toReportTable(table) {
  const rawColumns = table.columns || []
  const columns = rawColumns.map((col, idx) => ({
    title: col.title,
    key: `c${idx}`,
    width: idx === 0 ? 84 : undefined,
    align: col.align || 'right',
    render: (row) => {
      const val = row[`c${idx}`] ?? ''
      if (col.signed) {
        const num = parseFloat(val)
        if (!Number.isNaN(num) && num !== 0) {
          return h(NText, {type: num > 0 ? 'error' : 'success', strong: true}, {default: () => val})
        }
      }
      if (idx === 0) return h('span', {class: 'of-code-cell'}, val)
      return val
    },
  }))
  const rows = (table.rows || []).map((cells, rIdx) => {
    const row = {__key: rIdx}
    cells.forEach((cell, cIdx) => { row[`c${cIdx}`] = cell })
    return row
  })
  return {columns, rows}
}

// 手动重算当前日期报告（板块口径变化已由 watch 自动触发，此处兜底）
async function recomputeReport() {
  if (!selectedDate.value) return
  reportLoading.value = true
  reportError.value = ''
  try {
    const report = await GenerateOrderFlowReport(selectedDate.value, selectedBoards.value || [])
    renderReport(report)
  } catch (e) {
    reportError.value = '报告计算失败：' + (e?.message || String(e))
    message.error(reportError.value)
  } finally {
    reportLoading.value = false
  }
}

// —— 任务执行进度（轮询后端状态机）——
const jobStatus = ref({running: false, phase: 'idle', message: '', tradeDate: '', total: 0, collected: 0, skipped: 0, saved: 0, elapsedSec: 0})
let pollTimer = null
let partialRefreshing = false
let lastPartialRefreshAt = 0
// 启动宽限期：点击执行后一段时间内不把 running=false 误判为「任务完成」——
// 后端绑定立即返回，但任务把状态置为 Running 前有短暂窗口（交易日校验等前置检查）
let jobGraceUntil = 0

// 盘中滚动采集单轮完成后的待命态：终态消息为"盘中滚动…"，等待下一分钟节拍自动开新一轮
const intradayWaiting = computed(() => !jobRunning.value && jobStatus.value.phase === 'done'
    && String(jobStatus.value.message || '').includes('盘中滚动'))
const jobVisible = computed(() => jobRunning.value || intradayWaiting.value
    || ['collecting', 'saving', 'report'].includes(jobStatus.value.phase))
const jobFailed = computed(() => jobStatus.value.phase === 'failed')

const phaseLabel = computed(() => {
  if (intradayWaiting.value) return '滚动待命'
  return {
    collecting: '采集逐笔', saving: '落库 DuckDB', report: '生成报告',
    done: '已完成', failed: '执行失败', idle: '准备中',
  }[jobStatus.value.phase] || '执行中'
})

const jobPercent = computed(() => {
  const s = jobStatus.value
  switch (s.phase) {
    case 'collecting': return s.total ? Math.round((s.collected / s.total) * 100) : 0
    // 断点续采时 saved 含已复用行数，可能大于本次待采集 total，需截断到 100%
    case 'saving': return s.total ? Math.min(100, Math.round((s.saved / s.total) * 100)) : 100
    case 'report': return 98
    default: return 100
  }
})

const jobDetailText = computed(() => {
  const s = jobStatus.value
  if (s.phase === 'collecting') {
    const savedPart = s.saved > 0 ? `已实时落库 ${s.saved} 只 · ` : ''
    return `已完成 ${s.collected}/${s.total}（失败跳过 ${s.skipped}）· ${savedPart}${s.message}`
  }
  if (s.phase === 'saving') return `已写入 ${s.saved} 行 · ${s.message}`
  return s.message
})

// 报告空状态文案：任务进行中给出实时落库/刷新提示，避免误以为计算未生效
const reportEmptyText = computed(() => {
  const s = jobStatus.value
  if (jobVisible.value && s.tradeDate === selectedDate.value) {
    return s.phase === 'collecting'
      ? `⏳ 采集中（${jobPercent.value}%），已采集标的分批实时落库，报告将随进度自动刷新`
      : `⏳ ${phaseLabel.value}进行中（${jobPercent.value}%），完成后自动加载报告`
  }
  return '该日期暂无数据，无法计算报告'
})

function startPoll() {
  if (pollTimer) return
  pollTimer = setInterval(pollJobStatus, 1500)
}

function stopPoll() {
  if (pollTimer) {
    clearInterval(pollTimer)
    pollTimer = null
  }
}

async function pollJobStatus() {
  try {
    const st = await GetOrderFlowDailyJobStatus()
    // 启动宽限期内忽略旧终态快照（任务尚未把 Running 置位）：不覆盖状态、不收尾，
    // 避免进度卡闪现上一轮的"已完成 100%"
    if (!st?.running && jobRunning.value && Date.now() < jobGraceUntil && st?.phase !== 'failed') return
    // 盘中滚动轮间待命（phase=done 但消息为"盘中滚动…"）：保持轮询等待下一分钟节拍
    if (intradayWaiting.value) startPoll()
    jobStatus.value = st || jobStatus.value
    if (st?.running) {
      jobRunning.value = true
      // 盘中/盘后任务开始采集新交易日时，默认切到最新日期跟随实时报告；
      // 用户手动选过历史日期则不打扰
      if (!manuallyPickedDate.value && st.tradeDate && selectedDate.value && st.tradeDate > selectedDate.value) {
        selectedDate.value = st.tradeDate
        onDateChange(st.tradeDate)
      }
      // 自愈：任务运行中就恢复轮询——切换页面回来/重新进入面板都能接上进度条
      startPoll()
      // 采集/落库阶段实时读库：采集期间增量分批写入的数据边写边可见，报告随进度重算
      // （节流 3 秒一次，避免高频轮询重复全量查询）
      if ((st.phase === 'collecting' || st.phase === 'saving') &&
          selectedDate.value === st.tradeDate && !reportLoading.value && !dataLoading.value &&
          !partialRefreshing && Date.now() - lastPartialRefreshAt >= 3000) {
        lastPartialRefreshAt = Date.now()
        partialRefreshing = true
        Promise.all([
          GetOrderFlowDailyData(st.tradeDate),
          GenerateOrderFlowReport(st.tradeDate, selectedBoards.value || []),
        ]).then(([rows, report]) => {
          // 等待期间用户可能切换了日期/板块：结果只落回发起时的日期
          if (selectedDate.value !== st.tradeDate) return
          dailyRows.value = rows || []
          if (report) renderReport(report)
        }).catch(() => { /* 轮询周期内重试 */ })
          .finally(() => { partialRefreshing = false })
      }
    } else if (jobRunning.value) {
      // 盘中滚动单轮完成：不收尾，保持轮询等待下一轮接入（收盘后 15:40 任务终态会正常收尾）
      if (st?.phase === 'done' && String(st.message || '').includes('盘中滚动')) return
      // 从运行态切换到终态：本轮执行结束
      jobRunning.value = false
      jobGraceUntil = 0
      stopPoll()
      if (st?.phase === 'failed') {
        message.error(st.message || '执行失败')
      } else if (!String(st.message || '').includes('盘中滚动')) {
        // 盘中滚动采集每轮都弹成功提示会打扰，仅手动/盘后任务提示
        message.success(st.message || '执行完成')
      }
      await refreshDates()
      if (selectedDate.value) await onDateChange(selectedDate.value)
    }
  } catch (e) {
    // 轮询失败静默重试（下次 interval 再取）
  }
}

async function runJob() {
  if (jobRunning.value) return
  // 兜底日期用本地时区（toISOString 是 UTC，凌晨 0-8 点会取到昨天）
  const d = selectedDate.value ? null : new Date()
  const target = selectedDate.value ||
      `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
  jobRunning.value = true
  jobGraceUntil = Date.now() + 15000
  // 本地预置"启动中"状态：进度卡立即出现，避免宽限期内显示旧终态
  jobStatus.value = {running: true, phase: 'collecting', message: '任务启动中：校验交易日与落库状态…',
    tradeDate: target, total: 0, collected: 0, skipped: 0, saved: 0, elapsedSec: 0}
  startPoll()
  message.info(`已启动 ${target} 订单流任务，进度见下方进度条（全市场约 10~40 分钟，请勿关闭程序）…`)
  try {
    // 后端异步启动：立即返回。空串=已启动；非空=未启动原因（如已有任务在执行）
    const summary = await RunOrderFlowDailyJobForDate(target, selectedBoards.value || [])
    if (summary) {
      message.warning(summary)
      jobRunning.value = false
      jobGraceUntil = 0
      stopPoll()
    }
  } catch (e) {
    message.error('执行失败: ' + e)
    jobRunning.value = false
    stopPoll()
  } finally {
    // 终态由 pollJobStatus 检测 running=false 后统一收尾；此处兜底刷新
    await pollJobStatus()
  }
}

// 盘中滚动采集探测：后台每分钟可能启动新一轮定时采集，页面停留时定期探测任务状态以自动接入进度与实时刷新
let idleProbeTimer = null

onMounted(() => {
  refreshDates()
  loadMinuteStockList()
  // 挂载即轮询一次：若任务运行中（含定时任务触发的），pollJobStatus 内部会自动恢复轮询与进度条
  pollJobStatus()
  idleProbeTimer = setInterval(() => {
    // 不限日期：盘中滚动任务采的是当日，但用户可能停留在历史日期页，也要能接上进度
    if (!pollTimer) pollJobStatus()
  }, 15000)
})

// keep-alive 场景兜底：页面被缓存时切回也会重新拉取任务状态；
// 交易日已开盘时切回页面若仍停在旧日期且用户未手动选过，默认跟随当天最新日期
onActivated(() => {
  if (!manuallyPickedDate.value && selectedDate.value) {
    const latest = latestKnownDate()
    if (latest && latest > selectedDate.value) {
      isTradingDayOpened().then((opened) => {
        if (opened && !manuallyPickedDate.value && latest > selectedDate.value) {
          selectedDate.value = latest
          onDateChange(latest)
        }
      }).catch(() => {})
    }
  }
  pollJobStatus()
})

onBeforeUnmount(() => {
  stopPoll()
  if (idleProbeTimer) {
    clearInterval(idleProbeTimer)
    idleProbeTimer = null
  }
})

// —— 分钟聚合明细（个股 × 交易日）——
const stockList = ref([]) // A股正股候选 {code, name}
const minuteQuery = ref('')
const minuteName = ref('')
// n-date-picker 的 formatted-value 初始值必须是 null（空字符串会导致组件渲染异常消失）
const minuteDate = ref(null)
const minuteLoading = ref(false)
const minuteResult = ref(null)
const minuteChartEl = ref(null)
let minuteChart = null

// A股正股候选清单（复用 StockService.GetStockList，一次加载客户端过滤）
function loadMinuteStockList() {
  GetStockList('').then((result) => {
    stockList.value = (result || [])
        .filter((s) => /^(600|601|603|605|688|689)\d{3}\.(SH|SS)$|^(000|001|002|003|300|301|302)\d{3}\.SZ$/.test(String(s.ts_code || '')))
        .map((s) => ({code: String(s.ts_code).slice(0, 6), name: String(s.name || '')}))
  }).catch(() => { /* 加载失败时退化为纯代码输入 */ })
}

const minuteCandidates = computed(() => {
  const q = minuteQuery.value.trim().toLowerCase()
  if (!q) return []
  return stockList.value
      .filter((s) => s.code.includes(q) || s.name.toLowerCase().includes(q))
      .slice(0, 20)
      .map((s) => {
        // value 与 label 一致：n-auto-complete 选中后会把 value 回填输入框，
        // 用完整「代码 名称（板块）」作 value，输入框即可显示名称（查询时从文本解析代码前缀）
        const label = `${s.code} ${s.name}（${boardOfCode(s.code)}）`
        return {label, value: label}
      })
})

// 从用户输入/回填文本解析 6 位股票代码（支持 "000021 深科技…"、"000021"、纯代码）
function parseStockCode(text) {
  const m = String(text || '').match(/(\d{6})/)
  return m ? m[1] : ''
}

function onMinuteCandidateSelect(value) {
  const code = parseStockCode(value)
  const hit = stockList.value.find((s) => s.code === code)
  minuteName.value = hit ? hit.name : ''
  fetchMinuteDetail()
}

function isWeekendDisabled(ts) {
  const wd = new Date(ts).getDay()
  return wd === 0 || wd === 6
}

const minuteDelta = computed(() => minuteResult.value?.buyTotal - minuteResult.value?.sellTotal)
const minuteBigNet = computed(() => minuteResult.value?.bigBuyAmount - minuteResult.value?.bigSellAmount)
// 明细表格倒序展示（最新分钟在最上面）；图表仍按时间升序绘制
const minuteRows = computed(() => [...(minuteResult.value?.minutes || [])].reverse())

// —— 最近查看的股票（localStorage 持久化，点击 tag 快速查询）——
const RECENT_STOCKS_KEY = 'orderflowRecentStocks'
const RECENT_STOCKS_MAX = 12
const recentStocks = ref((() => {
  try { return JSON.parse(localStorage.getItem(RECENT_STOCKS_KEY) || '[]') } catch { return [] }
})())

function pushRecentStock(code, name) {
  if (!code) return
  const list = recentStocks.value.filter((s) => s.code !== code)
  list.unshift({code, name: name || ''})
  recentStocks.value = list.slice(0, RECENT_STOCKS_MAX)
  try { localStorage.setItem(RECENT_STOCKS_KEY, JSON.stringify(recentStocks.value)) } catch { /* 存储满不影响功能 */ }
}

function onRecentStockClick(s) {
  minuteQuery.value = s.code
  minuteName.value = s.name || ''
  fetchMinuteDetail()
}

const minuteColumns = [
  {title: '时间', key: 'time', width: 80},
  {title: '主动买量', key: 'buyVol', width: 90, render: (r) => h(NText, {type: 'error', depth: r.buyVol ? undefined : 3}, {default: () => r.buyVol ?? 0})},
  {title: '主动卖量', key: 'sellVol', width: 90, render: (r) => h(NText, {type: 'success', depth: r.sellVol ? undefined : 3}, {default: () => r.sellVol ?? 0})},
  {
    title: '分钟Delta', key: 'delta', width: 95,
    // 红涨绿跌：正 Delta 红、负 Delta 绿
    render: (r) => h(NText, {type: (r.delta ?? 0) >= 0 ? 'error' : 'success'}, {default: () => r.delta ?? 0})
  },
  {
    title: '累计Delta', key: 'cumDelta', width: 95,
    render: (r) => h(NText, {type: (r.cumDelta ?? 0) >= 0 ? 'error' : 'success'}, {default: () => r.cumDelta ?? 0})
  },
  {title: '成交额(万)', key: 'amount', width: 95, render: (r) => ((r.amount ?? 0) / 1e4).toFixed(1)},
  {title: '笔数', key: 'tickCount', width: 70, render: (r) => r.tickCount ?? 0},
  {title: '大单买/卖笔', key: 'bigCounts', width: 100, render: (r) => `${r.bigBuyCount ?? 0}/${r.bigSellCount ?? 0}`},
  {title: '大单买额(万)', key: 'bigBuyAmount', width: 100, render: (r) => h(NText, {type: 'error'}, {default: () => ((r.bigBuyAmount ?? 0) / 1e4).toFixed(1)})},
  {title: '大单卖额(万)', key: 'bigSellAmount', width: 100, render: (r) => h(NText, {type: 'success'}, {default: () => ((r.bigSellAmount ?? 0) / 1e4).toFixed(1)})},
]

async function fetchMinuteDetail() {
  const code = parseStockCode(minuteQuery.value)
  const date = (minuteDate.value || '').trim()
  if (!code) {
    // 输入的是名称/片段且没有命中候选：回车自动选第一个候选
    const first = minuteCandidates.value && minuteCandidates.value[0]
    if (first) {
      minuteQuery.value = first.value
      return onMinuteCandidateSelect(first.value)
    }
    message.warning('请输入股票代码或名称（从候选中选择）')
    return
  }
  if (!/^\d{4}-\d{2}-\d{2}$/.test(date)) {
    message.warning('请选择交易日')
    return
  }
  minuteLoading.value = true
  try {
    // 名称解析：优先候选选择结果，否则按精确代码回查
    if (!minuteName.value) {
      const hit = stockList.value.find((s) => s.code === code)
      minuteName.value = hit ? hit.name : ''
    }
    const res = await GetStockOrderFlow(code, date)
    if (!res || !res.minutes || res.minutes.length === 0) {
      minuteResult.value = null
      message.warning('未获取到该标的该日的分钟聚合数据（可能停牌/非交易日/超出通达信历史窗口）')
      return
    }
    minuteResult.value = res
    pushRecentStock(code, minuteName.value)
    await nextTick()
    renderMinuteChart(res.minutes)
  } catch (e) {
    minuteResult.value = null
    message.error('查询失败: ' + e)
  } finally {
    minuteLoading.value = false
  }
}

function renderMinuteChart(minutes) {
  if (!minuteChartEl.value) return
  if (minuteChart) {
    minuteChart.dispose()
    minuteChart = null
  }
  minuteChart = echarts.init(minuteChartEl.value)
  const xs = minutes.map((m) => m.time)
  const cumDelta = minutes.map((m) => m.cumDelta ?? 0)
  const amounts = minutes.map((m) => +((m.amount ?? 0) / 1e4).toFixed(1))
  minuteChart.setOption({
    tooltip: {trigger: 'axis'},
    legend: {data: ['累计Delta', '分钟成交额(万)'], bottom: 0},
    grid: [{left: 60, right: 70, top: 20, height: '58%'}],
    xAxis: {type: 'category', data: xs, axisLabel: {interval: 29}},
    yAxis: [
      {type: 'value', name: 'Delta(手)'},
      {type: 'value', name: '成交额(万)', splitLine: {show: false}},
    ],
    series: [
      {
        name: '累计Delta', type: 'line', data: cumDelta, showSymbol: false,
        // 红涨绿跌：Delta 曲线用 A 股惯例红色
        lineStyle: {width: 1.6, color: '#d03050'}, areaStyle: {opacity: 0.08, color: '#d03050'},
        itemStyle: {color: '#d03050'},
      },
      {
        name: '分钟成交额(万)', type: 'bar', yAxisIndex: 1, data: amounts,
        itemStyle: {color: 'rgba(208,110,60,0.55)'},
      },
    ],
  })
}

onBeforeUnmount(() => {
  if (minuteChart) {
    minuteChart.dispose()
    minuteChart = null
  }
})
</script>

<style scoped>
.of-report-body {
  max-height: calc(100vh - 260px);
  overflow-y: auto;
  overflow-x: hidden;
  font-size: 14px;
  line-height: 1.7;
  padding-right: 4px;
  /* 全局 #app 为居中排版，报告正文需显式恢复左对齐 */
  text-align: left;
}
.of-report-head { margin-bottom: 10px; }
.of-report-title { font-size: 18px; font-weight: 600; margin: 2px 0 8px; }
.of-report-notes { font-size: 12px; opacity: 0.86; }
.of-report-notes > div + div { margin-top: 2px; }
.of-report-footer { margin-top: 12px; font-size: 12px; opacity: 0.82; }

/* 分节内的纯文本要点（大单情绪 / 数据不足说明） */
.of-sec-lines { margin: 0; padding-left: 18px; font-size: 13px; }
.of-sec-lines li { margin: 3px 0; }

/* 分节卡片：n-grid 两列并排，等高对齐 */
.of-sec-card { height: 100%; }
.of-sec-card :deep(.n-card-header) { padding: 10px 14px; }
.of-sec-card :deep(.n-card__content) { padding: 10px 14px; }
.of-sec-title { font-size: 13px; font-weight: 600; }
.of-sec-card :deep(.n-data-table) { font-size: 12px; font-variant-numeric: tabular-nums; }
.of-code-cell {
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  letter-spacing: 0.01em;
}
</style>
