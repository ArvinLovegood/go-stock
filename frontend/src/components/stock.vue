<script setup>
import {computed, h, nextTick, onBeforeMount, onBeforeUnmount, onMounted, reactive, ref, watch} from 'vue'
import { GetConfig, GetEffectiveSponsorVip, GetVersionInfo, OpenURL } from '../../wailsjs/go/main/SystemService'
import { GetConceptList, GetFollowList, GetFollowStockInfos, GetGroupList, GetStockConceptsByStockCode, GetStockList, SetAlarmChangePercent, SetCostPriceAndVolume, SetStockSort, SetTradingPrice, UnFollow } from '../../wailsjs/go/main/StockService'
import { GetAiConfigs, GetPromptTemplates, SaveAIResponseResult } from '../../wailsjs/go/main/AgentService'
import { SetStockAICron } from '../../wailsjs/go/main/StrategyService'
import { SendDingDingMessageByType } from '../../wailsjs/go/main/NotifyService'
import { RestartAsAdmin } from '../../wailsjs/go/main/SystemService'
import {
  NAvatar,
  NButton,
  useDialog,
  useMessage,
  useNotification
} from 'naive-ui'
import {
  Environment,
  EventsEmit,
  EventsOff,
  EventsOn,
  WindowFullscreen,
  WindowReload,
  WindowUnfullscreen
} from '../../wailsjs/runtime'
import {Add, CreateOutline} from '@vicons/ionicons5'
import {keys, padStart} from "lodash-es";
import {useRoute, useRouter} from 'vue-router'
import StockSparkLine from "./stockSparkLine.vue";
import {renderMarkdown} from '../markdown';
import { useKlineModalFit } from "./kline/useKlineModalFit";
import StockFollowCard from './stock/StockFollowCard.vue'
import StockPageModals from './stock/StockPageModals.vue'
import { createAllTableColumns } from './stock/stockAllTableColumns'
import { resolveStockName } from "./kline/stockName";
import { getEffectiveVip } from '../utils/vipStatus'
// 从 stock.vue 拆分出的子模块（composables / 纯函数工具）
import { useTdxTransaction } from './stock/useTdxTransaction'
import { useFeishiChart } from './stock/useFeishiChart'
import { useDailyKlineChart } from './stock/useDailyKlineChart'
import { useHolderData } from './stock/useHolderData'
import { useAiResultExport } from './stock/useAiResultExport'
import { toEastMoneyCode, fromEastMoneyCode } from './stock/eastmoneyCode'
import { useDraggableTabs } from './stock/useDraggableTabs'
import { useGroupManager } from './stock/useGroupManager'
import { useAiAnalysis } from './stock/useAiAnalysis'

const route = useRoute()
const router = useRouter()

// 个股异动画像弹窗：点击自选列表里的股票名即可查看近 N 日异动分布与多空趋势
const unusualProfileRef = ref(null)
function openUnusualProfile(row) {
  const code = String(row?.["股票代码"] || row?.stockCode || "").trim()
  if (!code) return
  const name = row?.["股票名称"] || row?.stockName || code
  unusualProfileRef.value?.open({stockCode: code, stockName: name})
}

const dialog = useDialog();
const toolbars = [0];

const upColor = '#ec0000';
const upBorderColor = '';
const downColor = '#00da3c';
const downBorderColor = '';
const kLineChartRef = ref(null);
const kLineChartRef2 = ref(null);


const enableEditor = ref(false)
const mdPreviewRef = ref(null)
const mdEditorRef = ref(null)
const aiResultScrollRef = ref(null)
const tipsRef = ref(null)
const message = useMessage()
const notify = useNotification()
const stocks = ref([])
const stockCodeSet = ref(new Set())
const results = ref({})
const resultKeyByCode = new Map()
const stockList = ref([])
const followList = ref([])
const groupList = ref([])
// 股票代码 -> 所属分组名数组（用于「全部」标签页表格的分组列渲染）
const codeToGroupNames = ref(new Map())
// 股票代码 -> 所属分组 ID 数组（用于「全部」标签页表格的分组条件筛选，按 ID 匹配避免重名）
const codeToGroupIds = ref(new Map())
const conceptList = ref([])
// 股票代码 -> 所属概念名数组（用于「全部」标签页表格的概念列渲染）
const codeToConceptNames = ref(new Map())
// 股票代码 -> 所属概念 ID 数组（用于「全部」标签页表格的概念条件筛选与下拉勾选判断）
const codeToConceptIds = ref(new Map())
// 概念筛选：0 表示不按概念筛选
const tableConceptFilter = ref(0)
// 「设置概念」时新建概念后待加入的股票（null 表示非设置概念流程打开的概念弹窗）
const pendingAddStockConcept = ref(null)
const options = ref([])
const modalShow = ref(false)
const modalShow2 = ref(false)
const modalShow3 = ref(false)
const modalShow4 = ref(false)
const modalShow5 = ref(false)
const modalShow6 = ref(false)
const modalShow7 = ref(false)
const lwKlineCode = ref('')
const lwKlineName = ref('')
// 多周期 K 线弹窗：尺寸与图表高度自适应，与全站其他 K 线弹窗统一
const klineWrapRef = ref(null)
const { chartHeight: lwKlineChartHeight, attach: attachKlineFit, detach: detachKlineFit } = useKlineModalFit(klineWrapRef)
const currentStockTradingPrice = ref({
  stockCode: '',
  costPrice: 0,
  entryPrice: 0,
  takeProfitPrice: 0,
  stopLossPrice: 0,
})
/** 用于功能权限：仅在赞助有效期内为解密等级，否则为 0（与 EffectiveSponsorVipLevel 一致） */
const vipLevel = ref(0)
const klineAutoCloseTimer = ref(null)
const addBTN = ref(true)
const enableTools = ref(true)
const thinkingMode = ref(true)
const formModel = ref({
  name: "",
  code: "",
  costPrice: 0.000,
  volume: 0,
  alarm: 0,
  alarmPrice: 0,
  sort: 999,
  cron: "",
  entryPrice: 0,
  takeProfitPrice: 0,
  stopLossPrice: 0,
})

const promptTemplates = ref([])
const aiConfigs = ref([])
const sysPromptOptions = ref([])
const userPromptOptions = ref([])
const data = reactive({
  modelName: "",
  chatId: "",
  question: "",
  sysPromptId: null,
  aiConfigId: null,
  name: "",
  code: "",
  fenshiURL: "",
  kURL: "",
  resultText: "Please enter your name below 👇",
  fullscreen: false,
  airesult: "",
  // AI 思考过程（reasoning_content 增量），与正式输出 airesult 分离展示，不参与导出/入库
  aithinking: "",
  // 流式会话标志：从发起新ChatStream到收到DONE之间为true。
  // newChatStream 事件守卫用它判断"是否本页发起的分析"，不能用 loading——
  // loading 在收到首个增量时就会被置false（关闭加载动画），守卫会把后续所有增量连同DONE一起丢弃
  aiStreaming: false,
  openAiEnable: false,
  loading: true,
  analysisStatus: "",
  darkTheme: false,
  changePercent: 0
})
// ===== AI 思考过程（参考K线AI分析布局）：默认折叠，展开后小区域自动滚动，实时预览最新一行 =====
// 注意：必须在 data 声明之后——watch 注册时会立即求值 getter，放在 data 之前会触发 TDZ ReferenceError
const aiThinkingExpanded = ref(false)
const aiThinkingScrollRef = ref(null)
const aiThinkingPreview = computed(() => {
  const s = (data.aithinking || '').trimEnd()
  if (!s) return ''
  const idx = s.lastIndexOf('\n')
  const line = (idx >= 0 ? s.slice(idx + 1) : s).trim()
  return line.length > 80 ? line.slice(0, 80) + '…' : line
})
watch(() => data.aithinking, () => {
  // 用 aiStreaming 判断会话中；loading 在首个增量时就已置false，用它会让滚动失效
  if (!modalShow4.value || !aiThinkingExpanded.value || !data.aiStreaming) return
  nextTick(() => {
    const el = aiThinkingScrollRef.value
    if (el) el.scrollTop = el.scrollHeight
  })
})
// —— 以下子模块从 stock.vue 拆分至 components/stock/ 目录（composables）——
// gotdx 分时明细/成交明细弹窗
const {
  tdxMinuteBundle, tdxMinuteBundleList, tdxTransactionList, tdxTransactionLoading,
  tdxTransactionChartRef, tdxRealTimeInfo, tdxAutoRefresh, tdxAmountFilter,
  tdxSelectedDateRange, tdxDateDisabled, tdxIsMultiDay, tdxActiveQuickDays,
  tdxAmountFilterOptions, filteredTdxTransactionList, tdxAmountStats, formatWan, amountTagType,
  tdxNetInflowChartRef, tdxTransactionPagination, tdxTransactionColumns,
  selectRecentDays, showTransactionDetail, onTdxDateRangeChange,
  handleTdxTransactionModalClose, refreshTdxTransaction, toggleAutoRefresh,
} = useTdxTransaction({ data, modalShow7, message })
const bindKLineChartRef2 = (el) => { kLineChartRef2.value = el }
const bindKLineChartRef = (el) => { kLineChartRef.value = el }
const bindMdEditorRef = (el) => { mdEditorRef.value = el }
const bindAiResultScrollRef = (el) => { aiResultScrollRef.value = el }
const bindMdPreviewRef = (el) => { mdPreviewRef.value = el }
const bindTipsRef = (el) => { tipsRef.value = el }
const bindAiThinkingScrollRef = (el) => { aiThinkingScrollRef.value = el }
const bindKlineWrapRef = (el) => { klineWrapRef.value = el }
const bindTdxTransactionChartRef = (el) => { tdxTransactionChartRef.value = el }
const bindTdxNetInflowChartRef = (el) => { tdxNetInflowChartRef.value = el }
const bindUnusualProfileRef = (el) => { unusualProfileRef.value = el }

// 分时图（echarts）
const {
  clearFeishi, showFenshi, handleFeishi,
} = useFeishiChart({ data, kLineChartRef2, modalShow2, message })

// 日K线图（echarts）
const { handleKLine } = useDailyKlineChart({ data, kLineChartRef })

// 股东户数/筹码集中度（月度缓存）
const {
  holderInfoMap, loadHolderData, holderNumText, holderDateText, holderRatioType, isAShareCardCode,
} = useHolderData(stocks)

const aiAnalysisTimeout = ref(null)

// 全市场股票列表模块级缓存（list + 搜索 options）：跨路由切换复用，仅首次进入拉取
let stockListCache = null


const currentGroupId = ref(0)

watch(stocks, (codes) => {
  stockCodeSet.value = new Set(codes)
}, { deep: true })

const theme = computed(() => {
  return data.darkTheme ? 'dark' : 'light'
})

const danmakuColor = computed(() => {
  return data.darkTheme ? 'color:#fff' : 'color:#000'
})

// 顶部页签固定吸顶时的背景色（与页面 body 背景一致，避免滚动时内容透出）
const tabNavBgColor = computed(() => {
  return data.darkTheme ? 'rgb(16, 16, 20)' : '#ffffff'
})

const icon = ref('https://raw.githubusercontent.com/ArvinLovegood/go-stock/master/build/appicon.png');
// AI 分析结果导出（图片/Markdown/Word/复制/分享）
const {
  saveAsImage, copyToClipboard, scrollToAiResultBottom,
  saveAsMarkdown, saveAsWord, share,
} = useAiResultExport({ data, mdPreviewRef, mdEditorRef, tipsRef, aiResultScrollRef, message, notify, icon })


const sortedResults = computed(() => {
  const sortedKeys = keys(results.value).sort();
  const sortedObject = {};
  sortedKeys.forEach(key => {
    sortedObject[key] = results.value[key];
  });
  return sortedObject
});

// 按分组 ID 预分桶的行情结果：每个分组页签只渲染自己分组的卡片。
// 旧实现 groupResults 按 currentGroupId 过滤却被所有已挂载页签的 v-for 复用，
// 导致切换页签时其他页签的卡片跟着整个重渲染，行情推送也被放大到每个页签。
const groupedResults = computed(() => {
  const map = new Map()
  for (const g of groupList.value) {
    if (g && g.ID) map.set(g.ID, {})
  }
  for (const key in sortedResults.value) {
    const item = sortedResults.value[key]
    const gids = codeToGroupIds.value.get(item['股票代码'])
    if (!gids) continue
    for (const gid of gids) {
      const bucket = map.get(gid)
      if (bucket) bucket[key] = item
    }
  }
  return map
})

// 当前分组内还没有行情数据的股票（用于页签切换时的占位骨架卡片）
const pendingGroupStocks = computed(() => {
  if (currentGroupId.value === 0) return []
  const quoted = new Set()
  for (const value of Object.values(results.value)) {
    if (value?.['股票代码']) quoted.add(value['股票代码'])
  }
  const nameByCode = new Map()
  for (const item of followList.value || []) {
    const code = normalizeFollowStockCode(item.StockCode)
    if (code && !nameByCode.has(code)) nameByCode.set(code, item.Name)
  }
  const items = []
  for (const code of stocks.value) {
    if (!quoted.has(code)) items.push({ StockCode: code, Name: nameByCode.get(code) || code })
  }
  return items
})

// ——「全部」标签页：表格分页 + 搜索 ——
const tableSearchKeyword = ref('')
// 「全部」标签页分组筛选：0 表示不按分组筛选，>0 为选中分组 ID
const tableGroupFilter = ref(0)

// 将 sortedResults 对象转为数组，并按关键字（名称/代码）+ 分组/概念条件过滤
const allTableData = computed(() => {
  const arr = []
  for (const key in sortedResults.value) {
    arr.push(sortedResults.value[key])
  }
  // 分组条件过滤：选中分组 ID > 0 时，只保留属于该分组的股票
  const gid = tableGroupFilter.value
  let filtered = gid > 0
    ? arr.filter(item => (codeToGroupIds.value.get(item['股票代码']) || []).includes(gid))
    : arr
  // 概念条件过滤：选中概念 ID > 0 时，只保留属于该概念的股票
  const cid = tableConceptFilter.value
  if (cid > 0) {
    filtered = filtered.filter(item => (codeToConceptIds.value.get(item['股票代码']) || []).includes(cid))
  }
  // 关键字过滤（名称/代码）
  const kw = tableSearchKeyword.value.trim().toLowerCase()
  if (!kw) return filtered
  return filtered.filter(item => {
    const name = String(item['股票名称'] || '').toLowerCase()
    const code = String(item['股票代码'] || '').toLowerCase()
    return name.includes(kw) || code.includes(kw)
  })
})

// 分组筛选下拉选项：首项为「全部分组」，其余来自 groupList
const groupFilterOptions = computed(() => {
  const opts = [{ label: '全部分组', value: 0 }]
  for (const g of groupList.value) {
    if (g && g.ID) opts.push({ label: g.name, value: g.ID })
  }
  return opts
})

// 概念筛选下拉选项：首项为「全部概念」，其余来自 conceptList
const conceptFilterOptions = computed(() => {
  const opts = [{ label: '全部概念', value: 0 }]
  for (const c of conceptList.value) {
    if (c && c.ID) opts.push({ label: c.name, value: c.ID })
  }
  return opts
})

// 客户端分页配置
const allTablePagination = reactive({
  page: 1,
  pageSize: 50,
  showSizePicker: true,
  pageSizes: [10, 20, 50, 100],
  prefix({ itemCount }) {
    return `共 ${itemCount} 只`
  },
  onChange: (page) => { allTablePagination.page = page },
  onUpdatePageSize: (pageSize) => {
    allTablePagination.pageSize = pageSize
    allTablePagination.page = 1
  }
})

// 搜索关键字变化时回到第一页
watch(tableSearchKeyword, () => { allTablePagination.page = 1 })

// 分组筛选变化时回到第一页
watch(tableGroupFilter, () => { allTablePagination.page = 1 })

// 概念筛选变化时回到第一页
watch(tableConceptFilter, () => { allTablePagination.page = 1 })

// 「全部」标签页表格列定义（render 用 h()；行高频刷新由 allTableData computed 驱动，与原卡片一致）

const showPopover = ref(false)
// —— 以下子模块从 stock.vue 拆分至 components/stock/ 目录（composables）——
const { initDraggableTabs, cleanupDraggableTabs } = useDraggableTabs({ groupList, message })

const {
  addTabModel, addTabPane, addConceptModel, addConceptPane, renameTabPane, renameModel,
  followGroupOptions, setGroupOptions, setConceptOptions,
  fetchGroupList, refreshCodeToGroups, refreshCodeToConcepts,
  handleFollowSelect, saveTabPane, saveConceptPane,
  openRenameGroup, saveRenameGroup, handleSetGroupSelect, renderSetGroupLabel,
  handleSetConceptSelect, renderSetConceptLabel,
  addTab, updateTab, delTab, delStockGroup,
} = useGroupManager({
  groupList, conceptList, codeToGroupNames, codeToGroupIds, codeToConceptNames, codeToConceptIds,
  currentGroupId, stocks, followList, tableGroupFilter, showPopover, pendingAddStockConcept,
  data, message, dialog, route,
  monitor, loadFollowStocks,
})

const { aiReCheckStock, aiCheckStock } = useAiAnalysis({
  data, aiAnalysisTimeout, enableTools, thinkingMode, modalShow4, message,
})

const allTableColumns = createAllTableColumns({
  openUnusualProfile,
  codeToGroupNames,
  codeToConceptNames,
  updateTab,
  holderInfoMap,
  holderNumText,
  holderRatioType,
  holderDateText,
  data,
  showLightweightKline,
  showFenshi,
  showTransactionDetail,
  aiCheckStock,
  setGroupOptions,
  renderSetGroupLabel,
  handleSetGroupSelect,
  setConceptOptions,
  renderSetConceptLabel,
  handleSetConceptSelect,
  getRowMoreOptions,
  handleMoreSelect,
})

onBeforeMount(() => {
  GetGroupList().then(result => {
    groupList.value = result
    const sorts = result.map(item => item.sort);
    const uniqueSorts = new Set(sorts);
    if (sorts.length !== uniqueSorts.size) {
      fetchGroupList();
    } else {
      if (route.query.groupId) {
        message.success("切换分组:" + route.query.groupName)
        currentGroupId.value = Number(route.query.groupId)
      }
    }
  }).catch(err => { console.error("GetGroupList error:", err) })
  // 加载全量分组归属，用于「全部」标签页表格的分组列
  refreshCodeToGroups()
  // 加载概念列表 + 全量概念归属，用于「全部」标签页表格的概念列与下拉勾选
  GetConceptList().then(result => {
    conceptList.value = result
  }).catch(err => { console.error("GetConceptList error:", err) })
  refreshCodeToConcepts()
  // 全市场股票列表走模块级缓存：代码全集基本不变，路由每次进入不重复拉取
  if (stockListCache) {
    stockList.value = stockListCache.list
    options.value = stockListCache.options
  } else {
    GetStockList("").then(result => {
      stockList.value = result
      options.value = result.map(item => {
        return {
          label: item.name + " - " + item.ts_code,
          value: item.ts_code
        }
      })
      stockListCache = {list: result, options: options.value}
    }).catch(err => { console.error("GetStockList error:", err) })
  }
  GetConfig().then(result => {
    if (result.openAiEnable) {
      data.openAiEnable = true
    }
    if (result.darkTheme) {
      data.darkTheme = true
    }
  }).catch(err => { console.error("GetConfig error:", err) })
  GetPromptTemplates("", "").then(res => {
    promptTemplates.value = res

    sysPromptOptions.value = promptTemplates.value.filter(item => item.type === '模型系统Prompt')
    userPromptOptions.value = promptTemplates.value.filter(item => item.type === '模型用户Prompt')

  }).catch(err => { console.error("GetPromptTemplates error:", err) })

  GetAiConfigs().then(res => {
    aiConfigs.value = res
    if (res && res.length > 0) {
      data.aiConfigId = res[0].ID
    }
  }).catch(err => { console.error("GetAiConfigs error:", err) })

  EventsOn("loadingDone", (data) => {
    message.loading("刷新股票基础数据...")
    GetStockList("").then(result => {
      stockList.value = result
      options.value = result.map(item => {
        return {
          label: item.name + " - " + item.ts_code,
          value: item.ts_code
        }
      })
    })
  })

  EventsOn("refresh", (data) => {
    message.success(data)
  })

  EventsOn("showSearch", (data) => {
    addBTN.value = data === 1;
  })

  EventsOn("stock_price", (data) => {
    queueStockUpdate(data)
  })

  EventsOn("refreshFollowList", (data) => {

    WindowReload()
  })

  EventsOn("newChatStream", async (msg) => {
    // 仅处理本页面发起的AI分析（流式会话中）；页面浏览历史结果等状态下收到的事件一律忽略
    if (!data.aiStreaming) return
    if (msg === "DONE") {
      // 流式会话结束
      data.aiStreaming = false
      // 清除超时定时器
      if (aiAnalysisTimeout.value) {
        clearTimeout(aiAnalysisTimeout.value)
        aiAnalysisTimeout.value = null
      }
      SaveAIResponseResult(data.code, data.name, data.airesult, data.chatId, data.question, data.aiConfigId)
      data.loading = false
      data.analysisStatus = "分析完成"
      message.destroyAll()
      notify.success({
        title: 'AI分析完成',
        content: `[${data.name}] 分析已完成`,
        duration: 3000,
      })
      setTimeout(() => {
        data.analysisStatus = ""
      }, 3000)
    } else {
      if (msg.chatId) {
        data.chatId = msg.chatId
      }
      if (msg.question) {
        data.question = msg.question
      }
      if (msg.content || msg.reasoning_content || msg.extraContent) {
        if (!data.airesult) {
          data.analysisStatus = "AI正在分析中..."
        }
        data.loading = false
      }
      if (msg.content) {
        data.airesult = data.airesult + msg.content
      }
      if (msg.reasoning_content) {
        // 思考过程与正式输出分离：只进思考区，不进结果与导出/入库内容
        data.aithinking = data.aithinking + msg.reasoning_content
      }
      if (msg.extraContent) {
        data.airesult = data.airesult + msg.extraContent
      }
      scrollToAiResultBottom()
    }
  })

  EventsOn("changeTab", async (msg) => {
    currentGroupId.value = Number(msg.ID)
    nextTick(() => {
      updateTab(currentGroupId.value);
    });
  })

  // AI 工具修改分组/概念后推送此事件，触发前端刷新缓存
  EventsOn("stockDataChanged", () => {
    refreshCodeToConcepts()
    refreshCodeToGroups()
  })

  EventsOn("updateVersion", async (msg) => {
    const githubTimeStr = msg.published_at;
    const utcDate = new Date(githubTimeStr);
    const date = new Date(utcDate.getTime());
    const year = date.getFullYear();
    const month = String(date.getMonth() + 1).padStart(2, '0');
    const day = String(date.getDate()).padStart(2, '0');
    const hours = String(date.getHours()).padStart(2, '0');
    const minutes = String(date.getMinutes()).padStart(2, '0');
    const seconds = String(date.getSeconds()).padStart(2, '0');
    const formattedDate = `${year}-${month}-${day} ${hours}:${minutes}:${seconds}`;
    notify.info({
      avatar: () =>
          h(NAvatar, {
            size: 'small',
            round: false,
            src: icon.value
          }),
      title: '发现新版本: ' + msg.tag_name,
      content: () => {
        // 优先展示 Release 说明（body），并渲染其 Markdown 格式
        return renderMarkdown(msg.body || msg.commit?.message, {'font-size': '14px'})
      },
      duration: 5000,
      meta: "发布时间:" + formattedDate,
      action: () => {
        return h(NButton, {
          type: 'primary',
          size: 'small',
          onClick: () => {
            Environment().then(env => {
              switch (env.platform) {
                case 'windows':
                  window.open(msg.html_url)
                  break
                default :
                  OpenURL(msg.html_url)
              }
            })
          }
        }, {default: () => '查看'})
      }
    })
  })

  EventsOn("updateNeedAdmin", (msg) => {
    notify.warning({
      avatar: () =>
          h(NAvatar, {
            size: 'small',
            round: false,
            src: icon.value
          }),
      title: '更新需要管理员权限',
    content: () => {
      const children = [h('div', { style: { 'margin-bottom': '8px' } }, {
        default: () => '新版本 ' + (msg.version || '') + ' 下载完成，但自动替换文件需要管理员权限。请以管理员身份重启程序后再次检查更新。'
      })]
      if (msg?.message) children.push(renderMarkdown(msg.message, { 'font-size': '13px' }))
      return h('div', { style: { 'text-align': 'left', 'font-size': '14px' } }, { default: () => children })
    },
      duration: 15000,
      action: () => {
        return h(NButton, {
          type: 'warning',
          size: 'small',
          onClick: () => {
            RestartAsAdmin()
          }
        }, { default: () => '以管理员身份重启' })
      }
    })
  })

  EventsOn("warnMsg", async (msg) => {
    notify.error({
      avatar: () =>
          h(NAvatar, {
            size: 'small',
            round: false,
            src: icon.value
          }),
      title: '警告',
      duration: 5000,
      content: () => {
        return h('div', {
          style: {
            'text-align': 'left',
            'font-size': '14px',
          }
        }, {default: () => msg})
      },
    })
  })
})
// 监听分组列表变化，重新初始化拖拽
const unwatch = watch(groupList, () => {
  nextTick(() => {
    initDraggableTabs();
  });
});

// 在组件卸载时清理监听器
onBeforeUnmount(() => {
  unwatch();
});
onMounted(() => {
  nextTick(() => {
    initDraggableTabs();
  });

  loadFollowStocks(currentGroupId.value, true)

  GetVersionInfo().then((res) => {
    icon.value = res.icon
    refreshEffectiveVip()
  })
})
onBeforeUnmount(() => {
  // //console.log(`the component is now unmounted.`)
  //clearInterval(ticker.value)
  message.destroyAll()
  notify.destroyAll()
  // 分时图轮询由 usePolling 在组件卸载时自动清理
  // 清理 AI 分析超时定时器
  if (aiAnalysisTimeout.value) {
    clearTimeout(aiAnalysisTimeout.value)
    aiAnalysisTimeout.value = null
  }
  // 清理多周期 K 线自动关闭定时器
  if (klineAutoCloseTimer.value) {
    clearTimeout(klineAutoCloseTimer.value)
    klineAutoCloseTimer.value = null
  }

  EventsOff("refresh")
  EventsOff("showSearch")
  EventsOff("stock_price")
  EventsOff("refreshFollowList")
  EventsOff("newChatStream")
  EventsOff("changeTab")
  EventsOff("updateVersion")
  EventsOff("updateNeedAdmin")
  EventsOff("warnMsg")
  EventsOff("loadingDone")

  cleanupDraggableTabs()
  if (stockUpdateFrame) cancelAnimationFrame(stockUpdateFrame)
  stockUpdateQueue.clear()

})

//判断是否是A股交易时间
function isTradingTime() {
  const now = new Date();
  const day = now.getDay(); // 获取星期几，0表示周日，1-6表示周一至周六
  if (day >= 1 && day <= 5) { // 周一至周五
    const hours = now.getHours();
    const minutes = now.getMinutes();
    const totalMinutes = hours * 60 + minutes;
    const startMorning = 9 * 60 + 15; // 上午9点15分换算成分钟数
    const endMorning = 11 * 60 + 30; // 上午11点30分换算成分钟数
    const startAfternoon = 13 * 60; // 下午13点换算成分钟数
    const endAfternoon = 15 * 60; // 下午15点换算成分钟数
    if ((totalMinutes >= startMorning && totalMinutes < endMorning) ||
        (totalMinutes >= startAfternoon && totalMinutes < endAfternoon)) {
      return true;
    }
  }
  return false;
}

function removeMonitor(code, name, key) {
  //console.log("removeMonitor",name,code,key)
  stocks.value.splice(stocks.value.indexOf(code), 1)
  //console.log("removeMonitor-key",key)
  //console.log("removeMonitor-v",results.value[key])

  delete results.value[key]
  //console.log("removeMonitor-v",results.value[key])

  UnFollow(code).then(result => {
    message.success(result)
    monitor()
  })
}


// 在线搜索防抖（用于场内 ETF 等本地缓存未覆盖的标的）
let stockSearchTimer = null
let stockSearchSeq = 0

function getStockList(value) {


  // //console.log("getStockList",value)
  let result;
  result = stockList.value.filter(item => item.name.includes(value) || item.ts_code.includes(value))
  options.value = result.map(item => {
    return {
      label: item.name + " - " + item.ts_code,
      value: item.ts_code
    }
  })
  if (value && value.indexOf("-") <= 0) {
    data.code = value
  }

  //console.log("getStockList-options",data.code)

  if (data.code) {
    let findId = data.code
    if (findId.startsWith("us")) {
      findId = "gb_" + findId.replace("us", "").toLowerCase()
    }
    blinkBorder(findId)
  }

  // 非空关键字时，防抖调用后端在线搜索（含场内 ETF：本地 FundBasic 缺失时会在线拉取），
  // 合并本地 stockList 未覆盖的结果，使 513310 等场内基金可被搜到并关注
  if (stockSearchTimer) clearTimeout(stockSearchTimer)
  if (!value) return
  const seq = ++stockSearchSeq
  stockSearchTimer = setTimeout(() => {
    GetStockList(value).then(res => {
      if (seq !== stockSearchSeq || !res || !res.length) return
      const existing = new Set(options.value.map(o => o.value))
      const extra = []
      for (const item of res) {
        if (item.ts_code && !existing.has(item.ts_code)) {
          extra.push({ label: (item.name || '') + " - " + item.ts_code, value: item.ts_code })
          existing.add(item.ts_code)
        }
        if (extra.length >= 20) break
      }
      if (extra.length) options.value = options.value.concat(extra)
    }).catch(() => {})
  }, 300)

}

function blinkBorder(findId) {
  // 获取要滚动到的元素
  let element = document.getElementById(findId);
  //console.log("blinkBorder",findId,element)
  if (element) {
    // 滚动到该元素
    element.scrollIntoView({behavior: 'smooth'});
    const pelement = document.getElementById(findId + '_gi');
    if (pelement) {
      // 添加闪烁效果
      pelement.classList.add('blink-border');
      // 3秒后移除闪烁效果
      setTimeout(() => {
        pelement.classList.remove('blink-border');
      }, 1000 * 5);
    } else {
      console.error(`Element with ID ${findId}_gi not found`);
    }
  }
}

function normalizeFollowStockCode(code) {
  const value = String(code || '').toLowerCase()
  return value.startsWith('us') ? `gb_${value.slice(2)}` : value
}

function setFollowStocks(items) {
  const codes = []
  const seen = new Set()
  for (const item of items || []) {
    const code = normalizeFollowStockCode(item.StockCode)
    if (!code || seen.has(code)) continue
    seen.add(code)
    codes.push(code)
  }
  stocks.value = codes
}

function prepareStockResult(result, previous = null) {
  ////console.log("stock_price",result['日期'],result['时间'],result['股票代码'],result['股票名称'],result['当前价格'],result['盘前盘后'])
  if (!result || !result['股票代码']) return null
  if (result["当前价格"] <= 0) {
    result["当前价格"] = result["卖一报价"]
  }

  if (result.changePercent > 0) {
    result.type = "error"
    result.color = "#E88080"
  } else if (result.changePercent < 0) {
    result.type = "success"
    result.color = "#63E2B7"
  } else {
    result.type = "default"
    result.color = "#FFFFFF"
  }

  if (result.profitAmount > 0) {
    result.profitType = "error"
  } else if (result.profitAmount < 0) {
    result.profitType = "success"
  }
  if (result["当前价格"]) {
    // if (result.alarmChangePercent > 0 && Math.abs(result.changePercent) >= result.alarmChangePercent) {
    //   SendMessage(result, 1)
    // }

    // if (result.alarmPrice > 0 && result["当前价格"] >= result.alarmPrice) {
    //   SendMessage(result, 2)
    // }

    // if (result.costPrice > 0 && result["当前价格"] >= result.costPrice) {
    //   SendMessage(result, 3)
    // }

    checkPriceLineAlerts(result)
  }

  const _stockCode = result["股票代码"]
  result.key = GetSortKey(result.sort, _stockCode)
  result.lastChangePercent = previous ? previous.changePercent : 0
  result.lastProfitAmountToday = previous ? previous.profitAmountToday : 0
  return result
}

function updateData(result) {
  const code = result?.['股票代码']
  if (!code) return
  const previousKey = resultKeyByCode.get(code)
  const previous = previousKey ? results.value[previousKey] : null
  const prepared = prepareStockResult(result, previous)
  if (!prepared) return
  if (previousKey && previousKey !== prepared.key) delete results.value[previousKey]
  resultKeyByCode.set(code, prepared.key)
  results.value[prepared.key] = prepared
  if (!stockCodeSet.value.has(code)) {
    delete results.value[prepared.key]
    resultKeyByCode.delete(code)
  }
}

function updateDataBatch(items) {
  const currentCodes = new Set(stockCodeSet.value)
  const previousByCode = new Map()
  const nextResults = {}

  for (const [key, value] of Object.entries(results.value)) {
    const code = value?.['股票代码']
    if (code) previousByCode.set(code, value)
    if (code && !currentCodes.has(code)) nextResults[key] = value
  }

  for (const item of items || []) {
    const prepared = prepareStockResult(item, previousByCode.get(item?.['股票代码']))
    if (!prepared || !currentCodes.has(prepared['股票代码'])) continue
    nextResults[prepared.key] = prepared
  }

  results.value = nextResults
  resultKeyByCode.clear()
  for (const value of Object.values(nextResults)) {
    resultKeyByCode.set(value['股票代码'], value.key)
  }
}

const stockUpdateQueue = new Map()
let stockUpdateFrame = 0

// 表格操作列「更多」菜单：常用按钮（多周期/日K/分时/成交明细/分组/概念）外置，低频操作收纳
function getRowMoreOptions(row, withGroup = false) {
  const isA = row['买一报价'] > 0
  const opts = []
  if (isA) opts.push({ label: '资金', key: 'money' })
  opts.push({ label: '详情', key: 'detail' })
  opts.push({ label: '日K', key: 'dayk' })
  if (isA) {
    opts.push({ label: '公告', key: 'notice' })
    opts.push({ label: '研报', key: 'report' })
  }
  opts.push({ label: '成本', key: 'cost' })
  opts.push({ type: 'divider', key: 'd1' })
  opts.push({ label: '取消关注', key: 'unfollow', props: { style: { color: '#E88080' } } })
  if (withGroup) opts.push({ label: '移出分组', key: 'removeGroup', props: { style: { color: '#E88080' } } })
  return opts
}

function handleMoreSelect(key, result, groupId) {
  const code = result['股票代码']
  const name = result['股票名称']
  switch (key) {
    case 'money':
      showMoney(code, name)
      break
    case 'detail':
      search(code, name)
      break
    case 'dayk':
      showK(code, name)
      break
    case 'cost':
      setStock(code, name)
      break
    case 'notice':
      searchNotice(code)
      break
    case 'report':
      searchStockReport(code)
      break
    case 'unfollow':
      removeMonitor(code, name, result.key)
      break
    case 'removeGroup':
      delStockGroup(code, name, groupId)
      break
  }
}


function queueStockUpdate(item) {
  const code = item?.['股票代码']
  if (!code || !stockCodeSet.value.has(code)) return
  stockUpdateQueue.set(code, item)
  if (stockUpdateFrame) return
  stockUpdateFrame = requestAnimationFrame(() => {
    stockUpdateFrame = 0
    const updates = [...stockUpdateQueue.values()]
    stockUpdateQueue.clear()
    for (const update of updates) updateData(update)
  })
}

let followLoadSeq = 0
// 页签切换防抖缓存：记录最近加载的分组与时间（5 秒 TTL），见 loadFollowStocks
const lastLoadedGroupId = ref(null)
let lastLoadedAt = 0
// 「全部」页签全量行情快照（模块级，跨路由切换复用）：进入页面时先渲染快照再等实时数据
let allStockInfosCache = null
let allStockInfosCacheAt = 0
async function loadFollowStocks(groupId, showLoading = false) {
  // 同一分组短时间重复切换（如页签来回点）直接复用上次结果：
  // 分组成员不变时重拉 GetFollowList/GetFollowStockInfos 纯属浪费，行情差额由 stock_price 事件持续补齐
  if (groupId === lastLoadedGroupId.value && followList.value.length && Date.now() - lastLoadedAt < 5000) {
    if (showLoading) message.destroyAll()
    return
  }
  const seq = ++followLoadSeq
  if (showLoading) message.loading('Loading...')
  try {
    // 先渲染分组股票列表（本地查询，页签秒切），行情批量拉取较慢，随后异步填充
    const list = await GetFollowList(groupId)
    if (seq !== followLoadSeq || groupId !== currentGroupId.value) return
    followList.value = Array.isArray(list) ? list : []
    setFollowStocks(followList.value)
    // 「全部」页签：先用上次批量行情快照立即填充表格（秒开），随后的实时批量拉取会覆盖为最新数据
    // （仅在快照足够新鲜时使用，避免展示过期价格）
    if (groupId === 0 && allStockInfosCache && Date.now() - allStockInfosCacheAt < 60000) {
      updateDataBatch(allStockInfosCache)
    }
    // 分组成员已就绪即可记录缓存命中；行情随后异步填充
    lastLoadedGroupId.value = groupId
    lastLoadedAt = Date.now()
    loadHolderData()
    if (showLoading) message.destroyAll()
    if (!stocks.value.length) showPopover.value = true
    const infos = await GetFollowStockInfos(groupId)
    if (seq !== followLoadSeq || groupId !== currentGroupId.value) return
    updateDataBatch(Array.isArray(infos) ? infos : [])
    // 「全部」页签的全量行情批量的模块级快照：下次进入页面时秒开表格
    if (groupId === 0) {
      allStockInfosCache = Array.isArray(infos) ? infos : []
      allStockInfosCacheAt = Date.now()
    }
  } catch (error) {
    console.error('加载自选行情失败:', error)
    message.error('加载自选行情失败: ' + (error?.message || String(error)))
  } finally {
    if (seq === followLoadSeq && showLoading) message.destroyAll()
  }
}

async function monitor() {
  if (stocks.value && stocks.value.length === 0) {
    showPopover.value = true
  }
  const groupId = currentGroupId.value
  try {
    const infos = await GetFollowStockInfos(groupId)
    if (groupId !== currentGroupId.value) return
    updateDataBatch(Array.isArray(infos) ? infos : [])
  } catch (error) {
    console.error('刷新自选行情失败:', error)
  }
}


function GetSortKey(sort, code) {
  return padStart(sort, 8, '0') + "_" + code
}

function onSelect(item) {
  ////console.log("onSelect",item)

  if (item.indexOf("-") > 0) {
    item = item.split("-")[1].toLowerCase()
  }
  if (item.indexOf(".") > 0) {
    data.code = item.split(".")[1].toLowerCase() + item.split(".")[0]
  }

}

function openCenteredWindow(url, width, height) {
  const left = (window.screen.width - width) / 2;
  const top = (window.screen.height - height) / 2;
  Environment().then(env => {
    switch (env.platform) {
      case 'windows':
        window.open(
            url,
            'centeredWindow',
            `width=${width},height=${height},left=${left},top=${top},location=no,menubar=no,toolbar=no,display=standalone`
        )
        break
      default :
        OpenURL(url)
        break
    }
  })


  //
  // return window.open(
  //     url,
  //     'centeredWindow',
  //     `width=${width},height=${height},left=${left},top=${top}`
  // );
}

function search(code, name) {
  setTimeout(() => {
    //window.open("https://xueqiu.com/S/"+code)
    //window.open("https://www.cls.cn/stock?code="+code)
    //window.open("https://quote.eastmoney.com/"+code+".html")
    //window.open("https://finance.sina.com.cn/realstock/company/"+code+"/nc.shtml")
    //window.open("https://www.iwencai.com/unifiedwap/result?w=" + name)
    //window.open("https://www.iwencai.com/chat/?question="+code)

    openCenteredWindow("https://www.iwencai.com/unifiedwap/result?w=" + name, 1000, 800)

  }, 500)
}

function handleLongEntryPriceUpdate(newPrice) {
  console.log('[DEBUG handleLongEntryPriceUpdate] called, newPrice:', newPrice, 'type:', typeof newPrice)
  currentStockTradingPrice.value.entryPrice = newPrice
  console.log('[DEBUG handleLongEntryPriceUpdate] after assignment, entryPrice:', currentStockTradingPrice.value.entryPrice)
  saveTradingPriceToBackend()
}

function handleLongStopLossPriceUpdate(newPrice) {
  console.log('[DEBUG handleLongStopLossPriceUpdate] called, newPrice:', newPrice, 'type:', typeof newPrice)
  currentStockTradingPrice.value.stopLossPrice = newPrice
  saveTradingPriceToBackend()
}

function handleLongTakeProfitPriceUpdate(newPrice) {
  console.log('[DEBUG handleLongTakeProfitPriceUpdate] called, newPrice:', newPrice, 'type:', typeof newPrice)
  currentStockTradingPrice.value.takeProfitPrice = newPrice
  saveTradingPriceToBackend()
}

function handleCostPriceUpdate(newPrice) {
  console.log('[DEBUG handleCostPriceUpdate] called, newPrice:', newPrice, 'type:', typeof newPrice)
  currentStockTradingPrice.value.costPrice = newPrice
  saveTradingPriceToBackend()
}

function saveTradingPriceToBackend() {
  console.log('[DEBUG saveTradingPriceToBackend] called, stockCode:', currentStockTradingPrice.value.stockCode)
  if (!currentStockTradingPrice.value.stockCode) {
    console.log('[DEBUG saveTradingPriceToBackend] early return - no stockCode')
    return
  }
  const emCode = currentStockTradingPrice.value.stockCode
  const code = fromEastMoneyCode(emCode)
  if (!code) {
    console.warn('[saveTradingPriceToBackend] 无法转换股票代码:', emCode)
    return
  }
  const entryPrice = Number(currentStockTradingPrice.value.entryPrice) || 0
  const takeProfitPrice = Number(currentStockTradingPrice.value.takeProfitPrice) || 0
  const stopLossPrice = Number(currentStockTradingPrice.value.stopLossPrice) || 0
  const costPrice = Number(currentStockTradingPrice.value.costPrice) || 0
  console.log('[DEBUG saveTradingPriceToBackend] calling SetTradingPrice with:', code, entryPrice, takeProfitPrice, stopLossPrice, costPrice)
  SetTradingPrice(
    code,
    entryPrice,
    takeProfitPrice,
    stopLossPrice,
    costPrice
  ).then(result => {
    console.log('[DEBUG saveTradingPriceToBackend] SetTradingPrice result:', result)
    if (result === '设置成功') {
      const emCode = currentStockTradingPrice.value.stockCode
      const internalCode = code
      const followItem = followList.value.find(item => item.StockCode === internalCode || item.StockCode === emCode)
      if (followItem) {
        followItem.EntryPrice = entryPrice
        followItem.TakeProfitPrice = takeProfitPrice
        followItem.StopLossPrice = stopLossPrice
        console.log('[DEBUG saveTradingPriceToBackend] updated followList item')
      }
    }
  }).catch(err => {
    console.error('[DEBUG saveTradingPriceToBackend] SetTradingPrice error:', err)
  })
}

function setStock(code, name) {
  let res = followList.value.filter(item => item.StockCode === code)
  ////console.log("res:",res)
  formModel.value.name = name
  formModel.value.code = code
  formModel.value.volume = res[0].Volume ? res[0].Volume : 0
  formModel.value.costPrice = res[0].CostPrice
  formModel.value.alarm = res[0].AlarmChangePercent
  formModel.value.alarmPrice = res[0].AlarmPrice
  formModel.value.sort = res[0].Sort
  formModel.value.cron = res[0].Cron
  formModel.value.entryPrice = res[0].EntryPrice || 0
  formModel.value.takeProfitPrice = res[0].TakeProfitPrice || 0
  formModel.value.stopLossPrice = res[0].StopLossPrice || 0
  modalShow.value = true
}

function showMoney(code, name) {
  data.code = code
  data.name = name
  modalShow5.value = true
}

async function refreshEffectiveVip() {
  try {
    const r = await getEffectiveVip()
    const active = !!r?.active
    const lvl = Number(r?.vipLevel ?? 0)
    vipLevel.value = active && !Number.isNaN(lvl) ? lvl : 0
  } catch (_) {
    vipLevel.value = 0
  }
}

async function showLightweightKline(code, name) {
  const em = toEastMoneyCode(code)
  if (!em) {
    message.warning('当前代码暂不支持K线图')
    return
  }
  lwKlineCode.value = em
  lwKlineName.value = name || (await resolveStockName(em))

  // 刷新自选列表，确保获取最新的交易价格数据
  try {
    const list = await GetFollowList(currentGroupId.value)
    followList.value = list || []
  } catch (e) {
    console.error('[showLightweightKline] 刷新自选列表失败:', e)
  }

  // 从自选列表中获取交易价格
  // lwKlineCode 格式为 000001.SZ，followList 中的 StockCode 格式为 sh000001
  // 需要进行格式转换来匹配
  let followListCode = code
  if (code.startsWith('sh') || code.startsWith('sz') || code.startsWith('bj') || code.startsWith('hk')) {
    // 如果是 sh000001 格式，转换为东方财富格式
    const market = code.slice(0, 2).toUpperCase()
    const stockNum = code.slice(2)
    followListCode = stockNum + '.' + market
  }

  const stockInfo = followList.value.find(item => item.StockCode === code || item.StockCode === followListCode)
  if (stockInfo) {
    currentStockTradingPrice.value.stockCode = lwKlineCode.value  // 使用东方财富格式
    currentStockTradingPrice.value.costPrice = stockInfo.CostPrice || 0
    currentStockTradingPrice.value.entryPrice = stockInfo.EntryPrice || 0
    currentStockTradingPrice.value.takeProfitPrice = stockInfo.TakeProfitPrice || 0
    currentStockTradingPrice.value.stopLossPrice = stockInfo.StopLossPrice || 0
  } else {
    currentStockTradingPrice.value.stockCode = lwKlineCode.value
    currentStockTradingPrice.value.costPrice = 0
    currentStockTradingPrice.value.entryPrice = 0
    currentStockTradingPrice.value.takeProfitPrice = 0
    currentStockTradingPrice.value.stopLossPrice = 0
  }

  await refreshEffectiveVip()
  // 检查 VIP 权限：有效期内 VIP2 及以上（与 AI 助手 Web 端校验一致）
  if (vipLevel.value < 2) {
    message.warning('多周期 K 线仅限 VIP2 及以上用户使用，您当前权限不足，将在 10 秒后自动关闭')
    lwKlineCode.value = em
    lwKlineName.value = name || ''
    modalShow6.value = true
    // 10 秒后自动关闭
    klineAutoCloseTimer.value = setTimeout(() => {
      modalShow6.value = false
      message.info('权限不足，多周期 K 线已自动关闭')
    }, 10000)
    return
  }
  modalShow6.value = true
}

function showK(code, name) {
  data.code = code
  data.name = name
  data.kURL = 'http://image.sinajs.cn/newchart/daily/n/' + data.code + '.gif' + "?t=" + Date.now()
  if (code.startsWith('hk')) {
    data.kURL = 'http://image.sinajs.cn/newchart/hk_stock/daily/' + data.code.replace("hk", "") + '.gif' + "?t=" + Date.now()
  }
  if (code.startsWith('gb_')) {
    data.kURL = 'http://image.sinajs.cn/newchart/usstock/daily/' + data.code.replace("gb_", "") + '.gif' + "?t=" + Date.now()
  }
  modalShow3.value = true
  //https://image.sinajs.cn/newchart/usstock/daily/dji.gif
  //https://image.sinajs.cn/newchart/hk_stock/daily/06030.gif?1740729404273
}


async function updateCostPriceAndVolumeNew(code, price, volume, alarm, formModel) {
  const safeCostPrice = Number(price) || 0
  const safeVolume = Number(volume) || 0
  const safeAlarm = Number(alarm) || 0
  const safeAlarmPrice = Number(formModel.alarmPrice) || 0
  const safeEntryPrice = Number(formModel.entryPrice) || 0
  const safeTakeProfitPrice = Number(formModel.takeProfitPrice) || 0
  const safeStopLossPrice = Number(formModel.stopLossPrice) || 0

  const tasks = []
  if (formModel.sort) {
    tasks.push(SetStockSort(formModel.sort, code))
  }
  if (formModel.cron !== undefined) {
    tasks.push(SetStockAICron(formModel.cron || '', code))
  }

  tasks.push(SetAlarmChangePercent(safeAlarm, safeAlarmPrice, code))
  // 无条件保存交易价格（允许将开仓价、止盈价、止损价、成本价清空为 0）
  tasks.push(SetTradingPrice(code, safeEntryPrice, safeTakeProfitPrice, safeStopLossPrice, safeCostPrice))

  await Promise.allSettled(tasks)

  // 若当前 K 线图正在展示该股票，同步更新其价位线状态
  if (currentStockTradingPrice.value.stockCode) {
    const curInternal = fromEastMoneyCode(currentStockTradingPrice.value.stockCode)
    if (curInternal === code || currentStockTradingPrice.value.stockCode === code) {
      currentStockTradingPrice.value.entryPrice = safeEntryPrice
      currentStockTradingPrice.value.takeProfitPrice = safeTakeProfitPrice
      currentStockTradingPrice.value.stopLossPrice = safeStopLossPrice
      currentStockTradingPrice.value.costPrice = safeCostPrice
    }
  }

  SetCostPriceAndVolume(code, safeCostPrice, safeVolume).then(result => {
    modalShow.value = false
    message.success(result)
    GetFollowList(currentGroupId.value).then(result => {
      followList.value = result
      stocks.value = []
      for (const followedStock of result) {
        if (!stocks.value.includes(followedStock.StockCode)) {
          stocks.value.push(followedStock.StockCode)
        }
      }
      monitor()
      message.destroyAll()
    })
  })
}

function fullscreen() {
  if (data.fullscreen) {
    WindowUnfullscreen()
  } else {
    WindowFullscreen()
  }
  data.fullscreen = !data.fullscreen
}


//type 报警类型: 1 涨跌报警;2 股价报警 3 成本价报警
function SendMessage(result, type) {
  let typeName = getTypeName(type)
  let img = 'http://image.sinajs.cn/newchart/min/n/' + result["股票代码"] + '.gif' + "?t=" + Date.now()
  let markdown = "### go-stock [" + typeName + "]\n\n" +
      "### " + result["股票名称"] + "(" + result["股票代码"] + ")\n" +
      "- 当前价格: " + result["当前价格"] + "  " + result.changePercent + "%\n" +
      "- 最高价: " + result["今日最高价"] + "  " + result.highRate + "\n" +
      "- 最低价: " + result["今日最低价"] + "  " + result.lowRate + "\n" +
      "- 昨收价: " + result["昨日收盘价"] + "\n" +
      "- 今开价: " + result["今日开盘价"] + "\n" +
      "- 成本价: " + result.costPrice + "  " + result.profit + "%  " + result.profitAmount + " ¥\n" +
      "- 成本数量: " + result.costVolume + "股\n" +
      "- 日期: " + result["日期"] + "  " + result["时间"] + "\n\n" +
      "![image](" + img + ")\n"
  let title = result["股票名称"] + "(" + result["股票代码"] + ") " + result["当前价格"] + " " + result.changePercent

  // 必须用 JSON.stringify 生成合法 JSON：手工拼串中的换行会破坏 JSON，钉钉返回 40035
  let msg = JSON.stringify({
    msgtype: "markdown",
    markdown: {
      title: "[" + typeName + "]" + title,
      text: markdown
    },
    at: {
      isAtAll: true
    }
  })
  // SendDingDingMessage(msg,result["股票代码"])
  SendDingDingMessageByType(msg, result["股票代码"], type)
}

const priceLineAlertCache = new Map()

function checkPriceLineAlerts(result) {
  const code = result["股票代码"]
  const price = result["当前价格"]
  if (!price || price <= 0) return

  const followedStock = followList.value.find(s => {
    const sCode = s.StockCode || ''
    return sCode === code || sCode === 'sh' + code || sCode === 'sz' + code ||
           sCode === code.replace('sh', '').replace('sz', '') ||
           (sCode.length > 2 && code.length > 2 && sCode.includes(code.slice(2)))
  })

  if (!followedStock) return

  const alerts = []
  let triggeredType = 0
  if (followedStock.EntryPrice > 0) {
    const diff = ((price - followedStock.EntryPrice) / followedStock.EntryPrice * 100).toFixed(2)
    alerts.push(`开仓价: ${followedStock.EntryPrice} (${diff >= 0 ? '+' : ''}${diff}%)`)
  }
  if (followedStock.TakeProfitPrice > 0) {
    if (price >= followedStock.TakeProfitPrice) {
      alerts.push(`止盈价: ${followedStock.TakeProfitPrice} ⚠️ 已触及`)
      triggeredType = 4
    } else {
      const diff = ((followedStock.TakeProfitPrice - price) / followedStock.TakeProfitPrice * 100).toFixed(2)
      alerts.push(`止盈价: ${followedStock.TakeProfitPrice} (距离 ${diff}%)`)
    }
  }
  if (followedStock.StopLossPrice > 0) {
    if (price <= followedStock.StopLossPrice) {
      alerts.push(`止损价: ${followedStock.StopLossPrice} ⚠️ 已触及`)
      triggeredType = 5
    } else {
      const diff = ((price - followedStock.StopLossPrice) / followedStock.StopLossPrice * 100).toFixed(2)
      alerts.push(`止损价: ${followedStock.StopLossPrice} (+${diff}%)`)
    }
  }

  if (alerts.length === 0) return

  const cacheKey = `${code}_${price}`
  if (priceLineAlertCache.get(cacheKey)) return

  const notifyKey = `${code}_notify`
  const lastNotify = priceLineAlertCache.get(notifyKey) || 0
  const now = Date.now()
  if (now - lastNotify < 60000) return

  priceLineAlertCache.set(cacheKey, true)
  priceLineAlertCache.set(notifyKey, now)

  const stockName = followedStock.Name || followedStock.StockName || result["股票名称"] || code
  const stockCodeDisplay = code.length > 6 ? code : code.toUpperCase()

  // notify.info({
  //   avatar: () => h(NAvatar, { size: 'small', round: false, src: icon.value }),
  //   title: `📈 ${stockName} (${stockCodeDisplay})`,
  //   duration: 5000,
  //   meta: `当前价: ${price}`,
  //   content: () => h('div', { style: { 'text-align': 'left', 'font-size': '13px' } },
  //     alerts.map(a => h('div', { style: { 'margin-bottom': '4px' } }, a))
  //   ),
  // })

  if (triggeredType > 0) {
    const text = `### 📈 价位线预警\n\n### ${stockName} (${stockCodeDisplay})\n\n- 当前价格: ${price}\n- 预警类型: ${triggeredType === 4 ? '止盈触及' : '止损触及'}\n- 开仓价: ${followedStock.EntryPrice || '-'}\n- 止盈价: ${followedStock.TakeProfitPrice || '-'}\n- 止损价: ${followedStock.StopLossPrice || '-'}`;
    const msg = JSON.stringify({
      msgtype: "markdown",
      markdown: {
        title: `📈 价位线预警 ${stockName}(${stockCodeDisplay})`,
        text
      },
      at: {
        isAtAll: true
      }
    })
    SendDingDingMessageByType(msg, code, triggeredType)
  }
}

function getTypeName(type) {
  switch (type) {
    case 1:
      return "涨跌报警"
    case 2:
      return "股价报警"
    case 3:
      return "成本价报警"
    default:
      return ""
  }
}

//获取高度
function getHeight() {
  return document.documentElement.clientHeight
}

window.onerror = function (msg, source, lineno, colno, error) {
  // 将错误信息发送给后端（仅传可序列化的原始字段，响应式对象会导致 JSON 循环引用报错）
  EventsEmit("frontendError", {
    page: "stock.vue",
    message: msg,
    source: source,
    lineno: lineno,
    colno: colno,
    error: error ? error.stack : null,
  });
  message.error("发生错误:" + msg)
  return true;
};

function searchNotice(stockCode) {
  router.push({
    name: 'market',
    query: {
      name: '公司公告',
      stockCode: stockCode,
    },
  })
}

function searchStockReport(stockCode) {
  router.push({
    name: 'market',
    query: {
      name: '个股研报',
      stockCode: stockCode,
    },
  })
}

// 监听多周期 K 线模态框关闭，清除定时器；开关同时驱动图表高度自适应
watch(modalShow6, (newVal) => {
  if (newVal) {
    attachKlineFit()
  } else {
    detachKlineFit()
    if (klineAutoCloseTimer.value) {
      clearTimeout(klineAutoCloseTimer.value)
      klineAutoCloseTimer.value = null
    }
  }
})

</script>

<template>
  <n-tabs class="stock-page-tabs" type="card" style="--wails-draggable:no-drag"
          :style="{ '--stock-tab-nav-bg': tabNavBgColor }"
          addable :data-currentGroupId="currentGroupId"
          :value="String(currentGroupId)" @add="addTab" @update:value="updateTab" placement="top" @close="(key)=>{delTab(key)}">

    <template #suffix>
      <n-button v-if="currentGroupId>0" size="small" tertiary type="primary" @click="openRenameGroup" style="margin-left:4px;">
        <n-icon :component="CreateOutline"/>&nbsp;重命名
      </n-button>
    </template>

    <n-tab-pane class="stock-page-table-pane" closable name="0" :tab="'全部'" display-directive="show:lazy">
      <div class="stock-page-table-wrap" style="margin: 8px;">
        <div style="display:flex; align-items:center; gap:8px; margin-bottom:8px; flex-wrap:wrap;">
          <n-input v-model:value="tableSearchKeyword" clearable placeholder="搜索股票名称/代码"
                   style="width:280px;" />
          <n-select v-model:value="tableGroupFilter" :options="groupFilterOptions"
                    placeholder="全部分组" style="width:180px;" filterable
                    :consistent-menu-width="false" />
          <n-select v-model:value="tableConceptFilter" :options="conceptFilterOptions"
                    placeholder="全部概念" style="width:180px;" filterable
                    :consistent-menu-width="false" />
          <n-text depth="3" style="font-size:12px;">共 {{ allTableData.length }} 只</n-text>
        </div>
        <n-data-table
          :columns="allTableColumns"
          :data="allTableData"
          :pagination="allTablePagination"
          :row-key="(row) => row.key"
          size="small"
          striped
          flex-height
          style="height: 100%;"
        />
      </div>
    </n-tab-pane>
    <n-tab-pane closable v-for="group in groupList" :group-id="group.ID" :name="String(group.ID)" :tab="group.name" display-directive="show:lazy">
      <n-grid :x-gap="8" :cols="3" :y-gap="8">
        <n-gi :id="result['股票代码']+'_gi'" v-for="result in (groupedResults.get(group.ID) || {})" :key="result.key" style="margin-left: 2px;">
          <StockFollowCard
            :result="result"
            :group-id="group.ID"
            :holder-info-map="holderInfoMap"
            :open-ai-enable="data.openAiEnable"
            :set-group-options="setGroupOptions"
            :set-concept-options="setConceptOptions"
            :holder-date-text="holderDateText"
            :holder-num-text="holderNumText"
            :holder-ratio-type="holderRatioType"
            :is-a-share-card-code="isAShareCardCode"
            :render-set-group-label="renderSetGroupLabel"
            :render-set-concept-label="renderSetConceptLabel"
            :row-more-options="getRowMoreOptions(result, true)"
            @kline="showLightweightKline"
            @fenshi="showFenshi"
            @transaction="showTransactionDetail"
            @ai="aiCheckStock"
            @set-group="handleSetGroupSelect"
            @set-concept="handleSetConceptSelect"
            @more="(key) => handleMoreSelect(key, result, group.ID)"
            @remove="removeMonitor"
          />
        </n-gi>
        <!-- 行情返回前的占位卡片：页签切换立即可见，避免空白等待 -->
        <n-gi v-for="item in pendingGroupStocks" :key="'pending_' + item.StockCode" style="margin-left: 2px;">
          <n-card :id="item.StockCode" :data-code="item.StockCode" :title="item.Name" :bordered="true">
            <n-skeleton text width="65%" />
            <n-skeleton text width="40%" />
            <template #header-extra>
              <n-tag size="small" :bordered="false">{{ item.StockCode }}</n-tag>
            </template>
          </n-card>
        </n-gi>
      </n-grid>
    </n-tab-pane>
  </n-tabs>

  <div style="position: fixed;top: 58px;right:5px;z-index: 10;width: 400px">
    <!--    <n-card :bordered="false">-->
    <n-input-group>
      <!--        <n-button  type="error" @click="addBTN=!addBTN" > <n-icon :component="Search"/>&nbsp;<n-text  v-if="addBTN">隐藏</n-text></n-button>-->

      <n-auto-complete v-model:value="data.name" v-if="addBTN"
                       :input-props="{
                                autocomplete: 'disabled',
                              }"
                       :options="options"
                       placeholder="股票指数名称/代码/弹幕"
                       clearable @update-value="getStockList" :on-select="onSelect"/>

      <n-popover trigger="manual" :show="showPopover">
        <template #trigger>
          <n-dropdown trigger="click" :options="followGroupOptions" :menu-props="() => ({ style: 'max-height:300px; overflow-y:auto;' })" @select="handleFollowSelect" placement="top">
            <n-button type="primary" v-if="addBTN">
              <n-icon :component="Add"/> &nbsp;关注
            </n-button>
          </n-dropdown>
        </template>
        <span>输入股票名称/代码关键词开始吧~~~</span>
      </n-popover>
    </n-input-group>
    <!--    </n-card>-->
  </div>
  <StockPageModals
    v-model:modal-show="modalShow"
    v-model:add-tab-pane="addTabPane"
    v-model:add-concept-pane="addConceptPane"
    v-model:rename-tab-pane="renameTabPane"
    v-model:modal-show2="modalShow2"
    v-model:modal-show3="modalShow3"
    v-model:modal-show4="modalShow4"
    v-model:modal-show5="modalShow5"
    v-model:modal-show6="modalShow6"
    v-model:modal-show7="modalShow7"
    v-model:enable-tools="enableTools"
    v-model:thinking-mode="thinkingMode"
    v-model:ai-thinking-expanded="aiThinkingExpanded"
    v-model:tdx-selected-date-range="tdxSelectedDateRange"
    v-model:tdx-amount-filter="tdxAmountFilter"
    :form-model="formModel"
    :add-tab-model="addTabModel"
    :add-concept-model="addConceptModel"
    :rename-model="renameModel"
    :data="data"
    :theme="theme"
    :enable-editor="enableEditor"
    :toolbars="toolbars"
    :ai-thinking-preview="aiThinkingPreview"
    :ai-configs="aiConfigs"
    :sys-prompt-options="sysPromptOptions"
    :user-prompt-options="userPromptOptions"
    :update-cost-price-and-volume-new="updateCostPriceAndVolumeNew"
    :save-tab-pane="saveTabPane"
    :save-concept-pane="saveConceptPane"
    :save-rename-group="saveRenameGroup"
    :handle-feishi="handleFeishi"
    :clear-feishi="clearFeishi"
    :handle-k-line="handleKLine"
    :ai-re-check-stock="aiReCheckStock"
    :save-as-image="saveAsImage"
    :copy-to-clipboard="copyToClipboard"
    :save-as-markdown="saveAsMarkdown"
    :save-as-word="saveAsWord"
    :share="share"
    :lw-kline-name="lwKlineName"
    :lw-kline-code="lwKlineCode"
    :lw-kline-chart-height="lwKlineChartHeight"
    :current-stock-trading-price="currentStockTradingPrice"
    :handle-long-entry-price-update="handleLongEntryPriceUpdate"
    :handle-long-stop-loss-price-update="handleLongStopLossPriceUpdate"
    :handle-long-take-profit-price-update="handleLongTakeProfitPriceUpdate"
    :handle-cost-price-update="handleCostPriceUpdate"
    :tdx-real-time-info="tdxRealTimeInfo"
    :tdx-date-disabled="tdxDateDisabled"
    :tdx-active-quick-days="tdxActiveQuickDays"
    :tdx-amount-filter-options="tdxAmountFilterOptions"
    :tdx-auto-refresh="tdxAutoRefresh"
    :tdx-amount-stats="tdxAmountStats"
    :filtered-tdx-transaction-list="filteredTdxTransactionList"
    :tdx-transaction-pagination="tdxTransactionPagination"
    :tdx-transaction-loading="tdxTransactionLoading"
    :tdx-transaction-columns="tdxTransactionColumns"
    :on-tdx-date-range-change="onTdxDateRangeChange"
    :select-recent-days="selectRecentDays"
    :toggle-auto-refresh="toggleAutoRefresh"
    :refresh-tdx-transaction="refreshTdxTransaction"
    :handle-tdx-transaction-modal-close="handleTdxTransactionModalClose"
    :amount-tag-type="amountTagType"
    :format-wan="formatWan"
    :bind-k-line-chart-ref2="bindKLineChartRef2"
    :bind-k-line-chart-ref="bindKLineChartRef"
    :bind-md-editor-ref="bindMdEditorRef"
    :bind-ai-result-scroll-ref="bindAiResultScrollRef"
    :bind-md-preview-ref="bindMdPreviewRef"
    :bind-tips-ref="bindTipsRef"
    :bind-ai-thinking-scroll-ref="bindAiThinkingScrollRef"
    :bind-kline-wrap-ref="bindKlineWrapRef"
    :bind-tdx-transaction-chart-ref="bindTdxTransactionChartRef"
    :bind-tdx-net-inflow-chart-ref="bindTdxNetInflowChartRef"
    :bind-unusual-profile-ref="bindUnusualProfileRef"
  />
</template>

<style scoped src="./stock/stock-page.css"></style>
