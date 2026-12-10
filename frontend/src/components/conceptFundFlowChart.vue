<script setup lang="ts">
import {onBeforeUnmount, onMounted, ref, watch, computed} from "vue";
import {GetConceptFundFlowListByDate, GetConceptFundFlowTopListByDate, GetAllConceptCodes, IsTradingDay, GetLatestTradingDay} from "../../wailsjs/go/main/App";
import BKConstituentsModal from "./BKConstituentsModal.vue";
import * as echarts from "echarts";

const props = defineProps({
  darkTheme: {
    type: Boolean,
    default: false
  },
  chartHeight: {
    type: Number,
    default: 600
  },
  // 紧凑模式：隐藏控制栏/播放栏/排名表格，仅显示图表
  compact: {
    type: Boolean,
    default: false
  }
})

const chartRef = ref(null)
const topList = ref<any[]>([])
const loading = ref(false)
const refreshInterval = ref<any>(null)
let chart: echarts.ECharts | null = null

// 临时添加的概念
const extraSectors = ref<any[]>([])
const addCodeInput = ref('')
const allConceptCodes = ref<any[]>([])
const addCodeOptions = computed(() => {
  const existCodes = new Set([
    ...inflowList.value.map((i: any) => i.code),
    ...outflowList.value.map((i: any) => i.code),
    ...extraSectors.value.map((i: any) => i.code)
  ])
  return allConceptCodes.value
    .filter((i: any) => !existCodes.has(i.code))
    .map((i: any) => ({label: `${i.name} (${i.code})`, value: i.code, name: i.name}))
})

// 默认当天日期，格式 YYYY-MM-DD
const today = new Date()
const todayStr = today.getFullYear() + '-' +
  String(today.getMonth() + 1).padStart(2, '0') + '-' +
  String(today.getDate()).padStart(2, '0')
const selectedDate = ref(todayStr)

// 是否查看的是今天
const isToday = computed(() => selectedDate.value === todayStr)

// 流入前20
const inflowList = computed(() => topList.value.filter((item: any) => item.netInflow > 0).slice(0, 20))
// 流出前20
const outflowList = computed(() => topList.value.filter((item: any) => item.netInflow < 0).slice(-20).reverse())

// ===== 视图模式：trend=聚焦折线趋势（默认），rank=发散条形排名 =====
const viewMode = ref<'rank' | 'trend'>('trend')
const focusCode = ref('')
let chartClickBound = false
const focusSectorName = computed(() => {
  const found = topList.value.find((i: any) => i.code === focusCode.value)
  return found?.name || ''
})

function onViewModeChange(val: 'rank' | 'trend') {
  if (viewMode.value === val) return
  viewMode.value = val
  if (val === 'rank') {
    stopPlay()
    renderRankChart()
  } else {
    renderChart(cachedAllData.value, false)
  }
}

function clearFocus() {
  focusCode.value = ''
  if (viewMode.value === 'trend') {
    renderChart(cachedAllData.value, false)
  }
}

// 点击条形/折线 → 聚焦该概念的日内趋势
async function focusSector(code: string) {
  const found = topList.value.find((i: any) => i.code === code)
  if (!found) return
  focusCode.value = code
  viewMode.value = 'trend'
  // 当前序列中没有该概念数据时补充拉取
  if (!cachedAllData.value.some((s: any) => s.code === code)) {
    try {
      const points = await GetConceptFundFlowListByDate(code, selectedDate.value)
      cachedAllData.value.push({
        code, name: found.name,
        isInflow: found.netInflow > 0,
        points: points || []
      })
    } catch (e) {
      console.error('focusSector error:', e)
    }
  }
  renderChart(cachedAllData.value, false)
}

function bindChartClick() {
  if (!chart || chartClickBound) return
  chartClickBound = true
  chart.on('click', (params: any) => {
    // 排名视图：点击条形聚焦；趋势视图：点击其他折线切换聚焦
    let code = params?.data?.code
    if (!code && params?.seriesName) {
      const found = topList.value.find((i: any) => i.name === params.seriesName)
      code = found?.code
    }
    if (code) focusSector(code)
  })
}

// ===== 排名视图：发散条形图（Top10 流入 + Top10 流出，最新快照） =====
function renderRankChart() {
  const inflowTop = topList.value.filter((i: any) => i.netInflow > 0).slice(0, 10)
  const outflowTop = topList.value.filter((i: any) => i.netInflow < 0).slice(-10)
  const ranked = [...inflowTop, ...outflowTop].sort((a: any, b: any) => b.netInflow - a.netInflow)
  if (ranked.length === 0) return
  if (!chart && chartRef.value) {
    chart = echarts.init(chartRef.value)
  }
  if (!chart) return
  bindChartClick()

  const textColor = props.darkTheme ? '#aaa' : '#666'
  const bgColor = props.darkTheme ? '#1a1a2e' : '#fff'
  const compact = props.compact

  const option: echarts.EChartsOption = {
    backgroundColor: bgColor,
    title: compact ? {show: false} : {
      text: `${selectedDate.value} 概念资金流向 - 净流入排名（点击概念查看日内趋势）`,
      left: '20px',
      textStyle: {color: props.darkTheme ? '#ccc' : '#456', fontSize: 16}
    },
    tooltip: {
      trigger: 'item',
      borderWidth: 1,
      borderColor: props.darkTheme ? '#456' : '#ddd',
      backgroundColor: props.darkTheme ? 'rgba(30,30,60,0.9)' : 'rgba(255,255,255,0.95)',
      textStyle: {color: props.darkTheme ? '#ccc' : '#333', fontSize: 12},
      formatter: (p: any) => {
        const d = Array.isArray(p) ? p[0] : p
        const v = (d.value / 100000000).toFixed(2)
        const sign = d.value > 0 ? '+' : ''
        const color = d.value > 0 ? '#ee6666' : '#00da3c'
        return `<b>${d.name}</b><br/>净流入 <b style="color:${color}">${sign}${v}</b> 亿`
      }
    },
    legend: {show: false},
    grid: {left: 8, right: 8, top: compact ? 20 : 60, bottom: '8%'},
    xAxis: {
      type: 'value',
      axisLabel: {show: false},
      axisLine: {show: false},
      axisTick: {show: false},
      splitLine: {lineStyle: {color: props.darkTheme ? '#333' : '#eee', type: 'dashed'}},
      boundaryGap: [0.12, 0.12]
    },
    yAxis: {
      type: 'category',
      data: ranked.map((item: any) => item.name),
      inverse: true,
      axisLabel: {show: false},
      axisLine: {show: false},
      axisTick: {show: false}
    },
    series: [{
      name: '净流入',
      type: 'bar',
      barMaxWidth: 16,
      data: ranked.map((item: any) => ({
        value: item.netInflow,
        code: item.code,
        itemStyle: {
          color: item.netInflow > 0 ? '#ee6666' : '#00da3c',
          borderRadius: item.netInflow > 0 ? [0, 4, 4, 0] : [4, 0, 0, 4]
        },
        label: {
          show: true,
          position: item.netInflow > 0 ? 'right' : 'left',
          formatter: (p: any) => `${p.value > 0 ? '+' : ''}${(p.value / 100000000).toFixed(2)}亿`,
          color: textColor,
          fontSize: 11
        }
      })),
      markLine: {
        symbol: 'none',
        silent: true,
        label: {show: false},
        lineStyle: {color: props.darkTheme ? '#555' : '#999', type: 'solid'},
        data: [{xAxis: 0}]
      }
    }, {
      // 透明叠加系列：名称贴在柱子侧面（流入柱左侧、流出柱右侧，紧贴零轴）
      type: 'bar',
      barMaxWidth: 16,
      barGap: '-100%',
      silent: true,
      data: ranked.map((item: any) => ({
        value: item.netInflow,
        itemStyle: {color: 'transparent'},
        label: {
          show: true,
          position: item.netInflow > 0 ? 'left' : 'right',
          formatter: (p: any) => p.name,
          color: textColor,
          fontSize: 11
        }
      }))
    }]
  }
  chart.setOption(option, true)
  chart.resize()
}

// ===== 成分股弹窗 =====
const constituents = ref({show: false, code: '', name: ''})
function showBKConstituents(item: any) {
  if (!item?.code) return
  constituents.value = {show: true, code: item.code, name: item.name}
}

// ===== 播放功能 =====
const isPlaying = ref(false)
const playTimer = ref<any>(null)
const playSpeed = ref(1) // 倍速
const playIndex = ref(0)  // 当前播放到第几个时间点
const totalPoints = ref(0) // 总时间点数
const cachedAllData = ref<any[]>([]) // 缓存全量数据
const cachedTimes = ref<string[]>([]) // 缓存全量时间轴

onMounted(async () => {
  try {
    // 默认展示最近一个交易日：当天非交易日（周末/节假日）时回退
    const todayIsTrading = await IsTradingDay(todayStr)
    if (!todayIsTrading) {
      const latest = await GetLatestTradingDay()
      if (latest) selectedDate.value = latest
    }

    // 加载所有概念代码（供临时添加使用）
    const codes = await GetAllConceptCodes()
    if (codes && Array.isArray(codes)) allConceptCodes.value = codes

    await loadAllData()
    // 定时刷新：仅交易时间每分钟刷新（A股收盘后不请求）
    refreshInterval.value = setInterval(async () => {
      if (isToday.value && isTradingTime()) {
        await loadAllData()
      }
    }, 60000)
  } catch (e) {
    console.error('onMounted error:', e)
  }
})

onBeforeUnmount(() => {
  if (refreshInterval.value) {
    clearInterval(refreshInterval.value)
  }
  stopPlay()
  if (chart) {
    chart.dispose()
  }
})

function isTradingTime(): boolean {
  const now = new Date()
  const h = now.getHours()
  const m = now.getMinutes()
  const t = h * 60 + m
  // 9:30 - 11:30 或 13:00 - 15:00
  return (t >= 570 && t <= 690) || (t >= 780 && t <= 900)
}

// 流入前20用红色系，流出前20用绿色系
function getSeriesColor(index: number, isInflow: boolean): string {
  const redShades = [
    '#ee6666', '#d14a61', '#fc8452', '#e8534e', '#c23531',
    '#f4755e', '#d4816a', '#e76f51', '#ef6c4a', '#d9534f',
    '#e74c3c', '#ff6b6b', '#ee5a24', '#f19066', '#e55039',
    '#eb4d4b', '#fc5c65', '#ff6348', '#e71d36', '#c0392b'
  ]
  const greenShades = [
    '#00da3c', '#3ba272', '#91cc75', '#2ecc71', '#27ae60',
    '#52be80', '#58d68d', '#45b39d', '#1abc9c', '#16a085',
    '#239b56', '#28b463', '#73c0de', '#48b8d0', '#87cefa',
    '#1dd1a1', '#10ac84', '#0abde3', '#01a3a4', '#00cec9'
  ]
  return isInflow ? redShades[index % redShades.length] : greenShades[index % greenShades.length]
}

// 日期禁用：不能选未来日期
function isDateDisabled(ts: number): boolean {
  return ts > Date.now()
}

async function loadAllData() {
  loading.value = true
  try {
    const date = selectedDate.value
    // 按日期获取概念排名
    const res = await GetConceptFundFlowTopListByDate(date, 1000)
    if (!res || !Array.isArray(res) || res.length === 0) {
      topList.value = []
      return
    }
    topList.value = res

    // 流入前10 + 流出前10（与排名视图一致，趋势视图作灰化背景）
    const inflowTop = res.filter((item: any) => item.netInflow > 0).slice(0, 10)
    const outflowTop = res.filter((item: any) => item.netInflow < 0).slice(-10)
    const sectors = [...inflowTop, ...outflowTop, ...extraSectors.value]

    const allData = await Promise.all(
      sectors.map(async (item: any) => {
        const points = await GetConceptFundFlowListByDate(item.code, date)
        return {
          code: item.code,
          name: item.name,
          isInflow: item.isInflow !== undefined ? item.isInflow : item.netInflow > 0,
          points: points || []
        }
      })
    )

    stopPlay()
    if (viewMode.value === 'rank') {
      renderRankChart()
    } else {
      renderChart(allData, true)
    }
  } catch (e) {
    console.error('loadAllData error:', e)
  } finally {
    loading.value = false
  }
}

function extractTime(snapTime: string): string {
  if (!snapTime || typeof snapTime !== 'string') return ''
  if (snapTime.length >= 16) return snapTime.substring(11, 16)
  return String(snapTime)
}

// 丢弃9:29之前的时间点
function isValidTime(t: string): boolean {
  if (!t || t.length < 5) return false
  const h = parseInt(t.substring(0, 2), 10)
  const m = parseInt(t.substring(3, 5), 10)
  const mins = h * 60 + m
  return mins >= 569 // 9:29
}

function renderChart(allData: { code: string; name: string; isInflow: boolean; points: any[] }[], fullRender: boolean = false) {
  if (!allData || allData.length === 0) return

  // 收集所有时间点，去重并排序，丢弃9:29之前的
  const timeSet = new Set<string>()
  for (const sector of allData) {
    for (const pt of sector.points) {
      const t = extractTime(pt.snapTime)
      if (t && isValidTime(t)) timeSet.add(t)
    }
  }
  const times = Array.from(timeSet).sort()

  // 缓存全量数据供播放使用
  if (fullRender) {
    cachedAllData.value = allData
    cachedTimes.value = times
    totalPoints.value = times.length
    playIndex.value = times.length
  }

  // 分别统计流入/流出概念的索引，用于配色
  let inflowIdx = 0
  let outflowIdx = 0

  // 聚焦模式：仅高亮指定概念，其余弱化为灰色背景
  const focus = focusCode.value
  const dimColor = props.darkTheme ? '#555' : '#ccc'

  // 构建每个概念的 series 数据，对齐到统一时间轴
  const seriesList: any[] = []
  for (let i = 0; i < allData.length; i++) {
    const sector = allData[i]
    const dataMap = new Map<string, number>()
    for (const pt of sector.points) {
      const t = extractTime(pt.snapTime)
      if (t && isValidTime(t)) dataMap.set(t, pt.netInflow || 0)
    }

    // 对齐到统一时间轴，缺失的时间点用 null
    const values = times.map(t => dataMap.has(t) ? dataMap.get(t)! : null)

    const isFocus = !focus || sector.code === focus
    let rankNo = 0
    if (sector.isInflow) rankNo = ++inflowIdx
    else rankNo = ++outflowIdx
    const color = isFocus ? getSeriesColor(rankNo - 1, sector.isInflow) : dimColor
    const rankText = sector.isInflow ? `流入${rankNo}` : `流出${rankNo}`

    seriesList.push({
      name: sector.name,
      type: 'line',
      data: values,
      smooth: true,
      showSymbol: false,
      z: isFocus ? 10 : 2,
      lineStyle: {width: isFocus ? 2 : 1.5, color, opacity: isFocus ? 1 : 0.6},
      itemStyle: {color},
      emphasis: {
        lineStyle: {width: 3},
        focus: 'series'
      },
      // 折线末尾显示名称+资金量（聚焦概念才显示，避免标签堆叠）
      endLabel: {
        show: false,
        formatter: (p: any) => {
          const v = p.value
          if (v == null) return `{rank|${rankText}} {name|${p.seriesName}}`
          const sign = v > 0 ? '+' : ''
          return `{rank|${rankText}} {name|${p.seriesName}} {value|${sign}${(v / 100000000).toFixed(2)}亿}`
        },
        fontSize: 12,
        fontWeight: 'bold',
        distance: 10,
        rich: {
          rank: {
            fontSize: 11,
            color: '#fff',
            backgroundColor: sector.isInflow ? '#d03050' : '#18a058',
            borderRadius: 3,
            padding: [1, 4]
          },
          name: {fontSize: 11, color},
          value: {fontSize: 11, color, fontWeight: 'bold'}
        }
      }
    })
  }

  if (!chart && chartRef.value) {
    chart = echarts.init(chartRef.value)
  }
  if (!chart) return
  bindChartClick()

  const textColor = props.darkTheme ? '#aaa' : '#666'
  const bgColor = props.darkTheme ? '#1a1a2e' : '#fff'
  const dateLabel = selectedDate.value
  const focusTitle = focusSectorName.value ? `聚焦「${focusSectorName.value}」日内趋势` : '多概念对比'

  const compact = props.compact
  const option: echarts.EChartsOption = {
    backgroundColor: bgColor,
    title: compact ? {show: false} : {
      text: `${dateLabel} 概念资金流向 - ${focusTitle}`,
      left: '20px',
      textStyle: {color: props.darkTheme ? '#ccc' : '#456', fontSize: 16}
    },
    tooltip: {
      trigger: 'axis',
      axisPointer: {type: 'cross'},
      borderWidth: 1,
      borderColor: props.darkTheme ? '#456' : '#ddd',
      backgroundColor: props.darkTheme ? 'rgba(30,30,60,0.9)' : 'rgba(255,255,255,0.95)',
      padding: 10,
      textStyle: {color: props.darkTheme ? '#ccc' : '#333', fontSize: 12},
      formatter: (params: any) => {
        if (!Array.isArray(params)) return ''
        const inflowItems = params.filter((p: any) => p.value != null && p.value > 0)
          .sort((a: any, b: any) => (b.value || 0) - (a.value || 0))
        const outflowItems = params.filter((p: any) => p.value != null && p.value < 0)
          .sort((a: any, b: any) => (a.value || 0) - (b.value || 0))

        const renderList = (items: any[]) => items.map((p: any) => {
          const val = (p.value / 100000000).toFixed(2)
          const sign = p.value > 0 ? '+' : ''
          return `${p.marker} ${p.seriesName} <b>${sign}${val}</b>`
        }).join('<br/>')

        let html = `<b>${params[0].axisValue}</b><br/>`
        html += '<div style="display:flex;gap:20px;">'
        html += `<div><div style="color:#ee6666;font-weight:bold;margin-bottom:4px;">流入</div>${renderList(inflowItems) || '-'}</div>`
        html += `<div><div style="color:#00da3c;font-weight:bold;margin-bottom:4px;">流出</div>${renderList(outflowItems) || '-'}</div>`
        html += '</div>'
        return html
      }
    },
    legend: {show: false},
    grid: {
      left: '8%',
      right: compact ? '18%' : '24%',
      top: compact ? 55 : 120,
      height: compact ? '60%' : '52%'
    },
    xAxis: {
      type: 'category',
      data: times,
      boundaryGap: false,
      axisLine: {onZero: false, lineStyle: {color: props.darkTheme ? '#444' : '#ccc'}},
      splitLine: {show: false},
      axisLabel: {
        color: textColor,
        rotate: 30,
        fontSize: 11,
        interval: times.length <= 30 ? 0 : Math.floor(times.length / 12)
      },
      axisTick: {lineStyle: {color: props.darkTheme ? '#444' : '#ccc'}}
    },
    yAxis: {
      name: '净流入/亿元',
      type: 'value',
      nameTextStyle: {color: textColor, fontSize: 11},
      axisLine: {show: true, lineStyle: {color: props.darkTheme ? '#444' : '#ccc'}},
      splitLine: {lineStyle: {color: props.darkTheme ? '#333' : '#eee', type: 'dashed'}},
      axisLabel: {
        color: textColor,
        fontSize: 11,
        formatter: (v: number) => (v / 100000000).toFixed(2)
      }
    },
    series: seriesList,
    dataZoom: [
      {
        type: 'inside',
        xAxisIndex: [0],
        start: 0,
        end: 100
      },
      {
        show: !compact,
        xAxisIndex: [0],
        type: 'slider',
        top: '88%',
        start: 0,
        end: 100,
        borderColor: props.darkTheme ? '#444' : '#ccc',
        fillerColor: props.darkTheme ? 'rgba(100,100,200,0.2)' : 'rgba(100,100,200,0.15)',
        handleStyle: {color: props.darkTheme ? '#666' : '#999'},
        textStyle: {color: textColor}
      }
    ]
  }

  chart.setOption(option, true)
  chart.resize()
}

// ===== 播放控制 =====
function startPlay() {
  if (cachedAllData.value.length === 0 || cachedTimes.value.length === 0) return
  playIndex.value = 0
  isPlaying.value = true
  tickPlay()
}

function tickPlay() {
  if (!isPlaying.value) return
  if (playIndex.value >= totalPoints.value) {
    isPlaying.value = false
    return
  }
  playIndex.value++
  renderPlayFrame()
  const interval = Math.max(50, 300 / playSpeed.value)
  playTimer.value = setTimeout(tickPlay, interval)
}

function renderPlayFrame() {
  const allData = cachedAllData.value
  const times = cachedTimes.value.slice(0, playIndex.value)

  if (times.length === 0) return

  let inflowIdx = 0
  let outflowIdx = 0

  const seriesList: any[] = []
  for (let i = 0; i < allData.length; i++) {
    const sector = allData[i]
    const dataMap = new Map<string, number>()
    for (const pt of sector.points) {
      const t = extractTime(pt.snapTime)
      if (t && isValidTime(t)) dataMap.set(t, pt.netInflow || 0)
    }

    const values = times.map(t => dataMap.has(t) ? dataMap.get(t)! : null)
    let rankNo = 0
    if (sector.isInflow) rankNo = ++inflowIdx
    else rankNo = ++outflowIdx
    const color = getSeriesColor(rankNo - 1, sector.isInflow)
    const rankText = sector.isInflow ? `流入${rankNo}` : `流出${rankNo}`

    seriesList.push({
      name: sector.name,
      type: 'line',
      data: values,
      smooth: true,
      showSymbol: false,
      lineStyle: {width: 2, color},
      itemStyle: {color},
      emphasis: {
        lineStyle: {width: 3},
        focus: 'series'
      },
      endLabel: {
        show: false,
        formatter: (p: any) => {
          const v = p.value
          if (v == null) return `{rank|${rankText}} {name|${p.seriesName}}`
          const sign = v > 0 ? '+' : ''
          return `{rank|${rankText}} {name|${p.seriesName}} {value|${sign}${(v / 100000000).toFixed(2)}亿}`
        },
        fontSize: 12,
        fontWeight: 'bold',
        distance: 10,
        rich: {
          rank: {
            fontSize: 11,
            color: '#fff',
            backgroundColor: sector.isInflow ? '#d03050' : '#18a058',
            borderRadius: 3,
            padding: [1, 4]
          },
          name: {fontSize: 11, color},
          value: {fontSize: 11, color, fontWeight: 'bold'}
        }
      }
    })
  }

  if (!chart) return

  const textColor = props.darkTheme ? '#aaa' : '#666'
  const bgColor = props.darkTheme ? '#1a1a2e' : '#fff'

  chart.setOption({
    backgroundColor: bgColor,
    xAxis: {data: times},
    series: seriesList
  })
}

function pausePlay() {
  isPlaying.value = false
  if (playTimer.value) {
    clearTimeout(playTimer.value)
    playTimer.value = null
  }
}

function stopPlay() {
  isPlaying.value = false
  if (playTimer.value) {
    clearTimeout(playTimer.value)
    playTimer.value = null
  }
  playIndex.value = cachedTimes.value.length
}

function togglePlay() {
  if (isPlaying.value) {
    pausePlay()
  } else {
    if (playIndex.value >= totalPoints.value) {
      playIndex.value = 0
    }
    isPlaying.value = true
    tickPlay()
  }
}

function onPlaySpeedChange(val: number) {
  playSpeed.value = val
}

function onSliderChange(val: number) {
  pausePlay()
  playIndex.value = val
  if (cachedAllData.value.length > 0) {
    renderPlayFrame()
  }
}

function addExtraSector(code: string) {
  if (!code) return
  const found = allConceptCodes.value.find((i: any) => i.code === code)
  if (!found) return
  if (extraSectors.value.some((i: any) => i.code === code)) return
  const displayCodes = new Set([
    ...inflowList.value.map((i: any) => i.code),
    ...outflowList.value.map((i: any) => i.code)
  ])
  if (displayCodes.has(code)) {
    addCodeInput.value = ''
    return
  }
  extraSectors.value.push({code: found.code, name: found.name, netInflow: 0, isInflow: true})
  addCodeInput.value = ''
  loadAllData()
}

function removeExtraSector(code: string) {
  extraSectors.value = extraSectors.value.filter((i: any) => i.code !== code)
  loadAllData()
}

function onDateChange() {
  loadAllData()
}

watch(() => props.darkTheme, () => {
  loadAllData()
})

watch(() => props.chartHeight, () => {
  if (chart) chart.resize()
})
</script>

<template>
  <div style="width: 100%">
    <!-- 紧凑模式：仅日期切换 -->
    <div v-if="props.compact" style="display: flex; align-items: center; gap: 8px; margin-bottom: 4px;">
      <n-text strong style="font-size: 13px;">概念资金流向</n-text>
      <n-date-picker
          v-model:formatted-value="selectedDate"
          type="date"
          size="small"
          value-format="yyyy-MM-dd"
          :is-date-disabled="isDateDisabled"
          style="width: 130px"
          @update:formatted-value="onDateChange"
      />
      <n-button size="tiny" :loading="loading" @click="loadAllData">
        刷新
      </n-button>
      <n-button-group size="tiny">
        <n-button size="tiny" :type="viewMode === 'rank' ? 'primary' : 'default'"
                  @click="onViewModeChange('rank')">排名</n-button>
        <n-button size="tiny" :type="viewMode === 'trend' ? 'primary' : 'default'"
                  @click="onViewModeChange('trend')">趋势</n-button>
      </n-button-group>
      <n-tag v-if="viewMode === 'trend' && focusSectorName" closable size="small" type="info"
             @close="clearFocus">聚焦: {{ focusSectorName }}</n-tag>
      <n-text v-if="isToday" :depth="3" style="font-size: 12px; margin-left: auto;">
        交易时间每分钟自动刷新
      </n-text>
      <n-text v-else :depth="3" style="font-size: 12px; margin-left: auto;">历史数据</n-text>
    </div>

    <!-- 控制栏 -->
    <div v-if="!props.compact" style="display: flex; align-items: center; gap: 12px; margin-bottom: 12px; flex-wrap: wrap;">
      <n-tag :bordered="false" type="error" size="small">红色系 = 流入前20</n-tag>
      <n-tag :bordered="false" type="success" size="small">绿色系 = 流出前20</n-tag>
      <n-button-group size="small">
        <n-button size="small" :type="viewMode === 'rank' ? 'primary' : 'default'"
                  @click="onViewModeChange('rank')">排名</n-button>
        <n-button size="small" :type="viewMode === 'trend' ? 'primary' : 'default'"
                  @click="onViewModeChange('trend')">趋势</n-button>
      </n-button-group>
      <n-tag v-if="viewMode === 'trend' && focusSectorName" closable size="small" type="info"
             @close="clearFocus">聚焦: {{ focusSectorName }}</n-tag>
      <n-tag v-if="viewMode === 'rank'" :bordered="false" size="small" type="primary">点击条形查看该概念日内趋势</n-tag>
      <n-tag v-if="viewMode === 'trend' && !focusSectorName" :bordered="false" size="small" type="primary">点击折线聚焦概念</n-tag>
      <n-tag :bordered="false" size="small" type="primary">点击概念名称可查看成分股</n-tag>
      <n-date-picker
          v-model:formatted-value="selectedDate"
          type="date"
          value-format="yyyy-MM-dd"
          :is-date-disabled="isDateDisabled"
          style="width: 150px"
          @update:formatted-value="onDateChange"
      />
      <n-button size="small" :loading="loading" @click="loadAllData">
        刷新
      </n-button>
      <n-select
          v-model:value="addCodeInput"
          :options="addCodeOptions"
          filterable
          placeholder="添加概念"
          style="width: 180px"
          @update:value="addExtraSector"
      />
      <n-tag
          v-for="item in extraSectors"
          :key="item.code"
          closable
          size="small"
          type="warning"
          @close="removeExtraSector(item.code)"
      >
        {{ item.name }}
      </n-tag>
      <n-text v-if="isToday" :depth="3" style="font-size: 12px; margin-left: auto;">
        交易时间自动每分钟刷新 (9:30-15:00)
      </n-text>
      <n-text v-else depth="3" style="font-size: 12px; margin-left: auto;">
        历史数据
      </n-text>
    </div>

    <!-- 播放控制栏（仅趋势视图） -->
    <div v-if="!props.compact && viewMode === 'trend'" style="display: flex; align-items: center; gap: 10px; margin-bottom: 8px; flex-wrap: wrap;">
      <n-button size="small" :type="isPlaying ? 'warning' : 'primary'" @click="togglePlay">
        {{ isPlaying ? '暂停' : '播放' }}
      </n-button>
      <n-button size="small" @click="startPlay" :disabled="totalPoints === 0">
        重播
      </n-button>
      <n-text :depth="3" style="font-size: 12px;">
        {{ totalPoints > 0 ? `${playIndex} / ${totalPoints}` : '无数据' }}
      </n-text>
      <n-slider
          v-model:value="playIndex"
          :max="totalPoints"
          :min="0"
          :step="1"
          style="width: 200px"
          :disabled="totalPoints === 0"
          @update:value="onSliderChange"
      />
      <n-text :depth="3" style="font-size: 12px;">倍速</n-text>
      <n-select
          :value="playSpeed"
          :options="[
            {label: '0.5x', value: 0.5},
            {label: '1x', value: 1},
            {label: '2x', value: 2},
            {label: '4x', value: 4},
            {label: '8x', value: 8}
          ]"
          style="width: 75px"
          size="small"
          @update:value="onPlaySpeedChange"
      />
    </div>

    <!-- 折线图 -->
    <div style="position: relative; width: 100%;" :style="{height: chartHeight + 'px'}">
      <div ref="chartRef" style="width: 100%; height: 100%;"></div>
      <div v-if="viewMode === 'trend'" style="position:absolute;right:8px;top:14px;bottom:58px;width:200px;overflow-y:auto;padding:4px 0;z-index:5;">
        <n-tag v-for="(item, idx) in inflowList" :key="'in-'+item.code"
               :bordered="false" type="error" size="small"
               style="display:flex;justify-content:flex-end;width:100%;margin:1px 0;box-sizing:border-box;">
          流入{{ idx + 1 }} {{ item.name }} +{{ (item.netInflow / 100000000).toFixed(2)}}亿
        </n-tag>
        <n-tag v-for="(item, idx) in outflowList" :key="'out-'+item.code"
               :bordered="false" type="success" size="small"
               style="display:flex;justify-content:flex-end;width:100%;margin:1px 0;box-sizing:border-box;">
          流出{{ idx + 1 }} {{ item.name }} {{ (item.netInflow / 100000000).toFixed(2)}}亿
        </n-tag>
      </div>
    </div>

    <!-- 概念资金排名表格 - 并排展示 -->
    <div v-if="!props.compact" style="margin-top: 20px; display: flex; gap: 20px; align-items: flex-start;">
      <!-- 流入排名 -->
      <div style="flex: 1; min-width: 0;">
        <n-h3 :style="{color: '#ee6666'}">流入 Top 20</n-h3>
        <n-table striped size="small">
          <n-thead>
            <n-tr>
              <n-th>排名</n-th>
              <n-th>概念名称</n-th>
              <n-th>净流入/亿元</n-th>
            </n-tr>
          </n-thead>
          <n-tbody>
            <n-tr v-for="(item, idx) in inflowList" :key="item.code">
              <n-td>{{ idx + 1 }}</n-td>
              <n-td>
                <n-tag :bordered="false" type="error" size="small" style="cursor: pointer"
                       title="点击查看成分股" @click="showBKConstituents(item)">{{ item.name }}</n-tag>
              </n-td>
              <n-td>
                <n-text type="error">+{{ (item.netInflow / 100000000).toFixed(2) }}</n-text>
              </n-td>
            </n-tr>
            <n-tr v-if="inflowList.length === 0">
              <n-td colspan="3" style="text-align: center; color: #999;">暂无数据</n-td>
            </n-tr>
          </n-tbody>
        </n-table>
      </div>
      <!-- 流出排名 -->
      <div style="flex: 1; min-width: 0;">
        <n-h3 :style="{color: '#00da3c'}">流出 Top 20</n-h3>
        <n-table striped size="small">
          <n-thead>
            <n-tr>
              <n-th>排名</n-th>
              <n-th>概念名称</n-th>
              <n-th>净流入/亿元</n-th>
            </n-tr>
          </n-thead>
          <n-tbody>
            <n-tr v-for="(item, idx) in outflowList" :key="item.code">
              <n-td>{{ idx + 1 }}</n-td>
              <n-td>
                <n-tag :bordered="false" type="success" size="small" style="cursor: pointer"
                       title="点击查看成分股" @click="showBKConstituents(item)">{{ item.name }}</n-tag>
              </n-td>
              <n-td>
                <n-text type="success">{{ (item.netInflow / 100000000).toFixed(2) }}</n-text>
              </n-td>
            </n-tr>
            <n-tr v-if="outflowList.length === 0">
              <n-td colspan="3" style="text-align: center; color: #999;">暂无数据</n-td>
            </n-tr>
          </n-tbody>
        </n-table>
      </div>
    </div>

    <!-- 成分股弹窗 -->
    <BKConstituentsModal v-if="!props.compact" v-model:show="constituents.show"
                         :bk-code="constituents.code"
                         :bk-name="constituents.name"
                         :dark-theme="props.darkTheme"/>
  </div>
</template>

<style scoped>
</style>
