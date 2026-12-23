<script setup>
import {computed, defineComponent, h, onBeforeUnmount, onMounted, reactive, ref} from "vue";
import {useRouter} from "vue-router";
import { ExportConfig, GetConfig, UpdateConfig, CheckSponsorCode, GetVersionInfo, GetEffectiveSponsorVip, GetMachineId } from '../../wailsjs/go/main/SystemService'
import { AddPrompt, DelPrompt, GetPromptTemplates, UpdateAiConfigs, PromptPlazaRequest } from '../../wailsjs/go/main/AgentService'
import { TestDingDingNotice, TestFeishuNotice, StartFeishuBot, StopFeishuBot, GetFeishuBotStatus } from '../../wailsjs/go/main/NotifyService'
import { GetLocalAPIStatus, SetLocalAPIEnabled, SetLocalAPIWriteEnabled, SetLocalAPIDomains, RegenerateLocalAPIToken } from '../../wailsjs/go/main/LocalAPIService';
import {NTag, NTooltip, NIcon, useMessage, useDialog} from "naive-ui";
import {data, models} from "../../wailsjs/go/models";
import {EventsEmit} from "../../wailsjs/runtime";
import {HelpCircleOutline} from "@vicons/ionicons5";
import PlazaAuthModal from './plazaAuthModal.vue'
import { syncSponsorCode } from '../utils/syncSponsorCode.mjs'
import QRCode from 'qrcode'

const message = useMessage()
const dialog = useDialog()
const router = useRouter()

// HelpTip 表单项 label 的问号图标 + 悬停提示（lines 支持字符串或多行数组，每行一个 div）
const HelpTip = defineComponent({
  props: { lines: { type: [String, Array], required: true } },
  setup(props) {
    return () => h(NTooltip, { trigger: 'hover', placement: 'top-start' }, {
      trigger: () => h(NIcon, {
        size: 14,
        color: '#8a8a8a',
        style: 'cursor:help;vertical-align:-2px;margin-left:3px;'
      }, () => h(HelpCircleOutline)),
      default: () => h('div', { style: 'max-width:380px;text-align:left;line-height:1.7;font-size:12px;' },
        (Array.isArray(props.lines) ? props.lines : [props.lines]).map(l => h('div', l)))
    })
  }
})

// 合约行情相关配置（启用合约行情开关、合约代理）在 custom 编译中隐藏；
// 普通编译（build-prod / build-dev 等）正常显示
const isCustomBuild = ref(false)
GetVersionInfo().then(result => {
  isCustomBuild.value = result.customBuild === true
}).catch(err => {
  console.error("GetVersionInfo error:", err)
})

// ===== 账号（与「提示词广场」共用同一套账号与 token） =====
const plazaToken = ref(localStorage.getItem('promptPlazaToken') || '')
const plazaUser = ref(null)
const plazaUserLoading = ref(false)
const plazaAuth = reactive({show: false, tab: 'login'})

function openPlazaAuth(tab) {
  plazaAuth.tab = tab || 'login'
  plazaAuth.show = true
}

// 拉取当前登录账号信息；token 失效时清除本地登录态，避免界面停留在「已登录」
async function fetchPlazaUser() {
  if (!plazaToken.value) {
    plazaUser.value = null
    return
  }
  plazaUserLoading.value = true
  try {
    const resp = await PromptPlazaRequest('GET', formValue.value.promptPlazaApiBase, '/user/me', null, '', plazaToken.value)
    if (resp.code !== 0) {
      throw new Error(resp.message || '获取账号信息失败')
    }
    plazaUser.value = resp.data
  } catch (e) {
    plazaToken.value = ''
    plazaUser.value = null
    localStorage.removeItem('promptPlazaToken')
  } finally {
    plazaUserLoading.value = false
  }
}

function onPlazaLoggedIn(data) {
  plazaToken.value = data?.token || localStorage.getItem('promptPlazaToken') || ''
  plazaUser.value = data?.user || null
  fetchPlazaUser()
}

function handlePlazaLogout() {
  dialog.warning({
    title: '提示',
    content: '确定要退出登录吗？退出后将无法同步 VIP、分享提示词与技能。',
    positiveText: '确定',
    negativeText: '取消',
    onPositiveClick: () => {
      plazaToken.value = ''
      plazaUser.value = null
      localStorage.removeItem('promptPlazaToken')
      message.success('已退出登录')
    }
  })
}

const formRef = ref(null)
const settingsTab = ref('basic')
const formValue = ref({
  ID: 1,
  tushareToken: '',
  iwencaiApiKey: '',
  emApiKey: '',
  deepSeekSearchApiKey: '',
  dingPush: {
    enable: false,
    dingRobot: ''
  },
  feishuPush: {
    enable: false,
    feishuRobot: '',
    feishuSecret: '',
    atMode: 'all',
    atUsers: ''
  },
  feishuBot: {
    enable: false,
    appId: '',
    appSecret: '',
    aiConfigId: 0,
    sysPromptId: 0,
    asrConfigId: 0,
    allowMentionAll: false,
    replyMode: 'auto',
    enableTools: true,
    thinking: false,
    memoryEnable: false,
    agentMode: 'react',
    status: 'stopped'
  },
  localPush: {
    enable: true,
  },
  updateBasicInfoOnStart: false,
  refreshInterval: 1,
  openAI: {
    enable: true, // AI诊股默认开启
    aiConfigs: [], // AI配置列表
    prompt: "",
    questionTemplate: "{{stockName}}分析和总结",
    crawlTimeOut: 30,
    kDays: 30,
    httpProxy:"",
    httpProxyEnabled:false,
    httpProxyMode:"overseas",
  },
  enableDanmu: false,
  browserPath: '',
  enableNews: false,
  darkTheme: true,
  enableFund: false,
  enableContracts: true,
  enablePushNews: true,
  tdxUnusualNotify: false,
  enableOnlyPushRedNews: false,
  sponsorCode: "",
  finCalApiKey: "",
  httpProxy:"",
  httpProxyEnabled:false,
  binanceProxy:"",
  bitgetProxy:"",
  binanceApiKey:"",
  binanceSecretKey:"",
  binanceTestApiKey:"",
  binanceTestSecretKey:"",
  binanceEnableTrade:false,
  binanceSignalTradeEnable:false,
  binanceSignalTradeUSDT:"100",
  binanceSignalTradeLive:false,
  binanceSignalTradeLiveUSDT:"10",
  binanceSignalTradeAmountMode:"fixed",
  binanceSignalTradeAmountRatio:"0.25",
  binanceSignalTradeMinScore:"",
  binanceSignalReverseMinScore:"",
  binanceSignalTradeCooldownMin:"",
  binanceSignalMinTpPct:"",
  binanceSignalMaxTpPct:"",
  binanceRiskMaxPositions:"",
  binanceRiskMaxMarginRatio:"",
  binanceRiskReservedSlots:"",
  binanceRiskHighScore:"",
  binanceSignalTradeLever:"",
  binanceSignalTradeKlts:"",
  binanceSignalTradeDirMode:"both",
  binanceSignalTradeRegime:false,
  binanceSignalTradeMaxPerDay:"",
  binanceTpSlEnable:false,
  binanceTakeProfitPct:"",
  binanceStopLossPct:"",
  binanceTpSlMode:"fixed",
  binanceTpSlVolKlt:"15m",
  binanceTpSlVolBars:"20",
  binanceTpSlTpMult:"1.5",
  binanceTpSlSlMult:"1",
  okxApiKey:"",
  okxSecretKey:"",
  okxPassphrase:"",
  okxLiveApiKey:"",
  okxLiveSecretKey:"",
  okxLivePassphrase:"",
  okxEnableTrade:false,
  okxSimulated:true,
  okxSignalTradeEnable:false,
  okxSignalTradeUSDT:"100",
  okxSignalTradeLive:false,
  okxSignalTradeLiveUSDT:"10",
  okxAutoPoolEnable:false,
  okxAutoPoolLive:false,
  okxSignalTradeAmountMode:"fixed",
  okxSignalTradeAmountRatio:"0.25",
  okxRiskMaxPositions:"3",
  okxRiskMaxMarginRatio:"30",
  okxRiskReservedSlots:"2",
  okxRiskHighScore:"6",
  okxRiskSwapGap:"3",
  okxRiskSwapLossPct:"5",
  okxRiskSwapMaxPerDay:"2",
  okxSignalTradeInstType:"SWAP",
  okxSignalTradeLever:"",
  okxSignalTradeKlts:"",
  okxSignalTradeMinScore:"",
  okxSignalReverseMinScore:"",
  okxSignalTradeCooldownMin:"",
  okxSignalMinTpPct:"",
  okxSignalMaxTpPct:"",
  okxSignalTradeDirMode:"both",
  okxSignalTradeRegime:false,
  okxSignalTradeMassGate:false,
  okxSignalTradeMaxPerDay:"",
  okxSignalStockEnable:false,
  okxSignalStockUSDT:"100",
  okxTpSlEnable:false,
  okxTakeProfitPct:"",
  okxStopLossPct:"",
  okxTpSlMode:"fixed",
  okxTpSlVolKlt:"15m",
  okxTpSlVolBars:"20",
  okxTpSlTpMult:"1.5",
  okxTpSlSlMult:"1",
  enableAgent: false,
  qgqpBId: '',
  updateChannel: 'release',
  // 广场服务地址：由后端下发初始值，设置页从白名单域名中选择
  promptPlazaApiBase: '',
})
// 广场服务可选地址白名单：由后端 GetSettingConfig 下发（promptPlazaApiOptions），前端仅渲染下拉
const promptPlazaApiOptions = ref([])
const promptPlazaApiBaseOptions = computed(() =>
  promptPlazaApiOptions.value.map(b => ({ label: b, value: b }))
)

const updateChannelOptions = [
  { label: 'Release（稳定版）', value: 'release' },
  { label: 'Pre-release（预发布版）', value: 'pre' },
  { label: 'Dev（开发版）', value: 'dev' },
]

// OKX 信号自动交易周期白名单：多选下拉 ↔ 逗号分隔字符串（后端存储格式）
const okxKltOptions = [
  { label: '1分钟', value: '1' },
  { label: '5分钟', value: '5' },
  { label: '15分钟', value: '15' },
  { label: '30分钟', value: '30' },
  { label: '60分钟', value: '60' },
  { label: '日线', value: '101' },
  { label: '周线', value: '102' },
]
const okxSignalTradeKltsSel = computed({
  get: () => (formValue.value.okxSignalTradeKlts || '').split(',').map(s => s.trim()).filter(Boolean),
  set: arr => {
    formValue.value.okxSignalTradeKlts = Array.from(new Set(arr)).join(',')
  },
})
const binanceSignalTradeKltsSel = computed({
  get: () => (formValue.value.binanceSignalTradeKlts || '').split(',').map(s => s.trim()).filter(Boolean),
  set: arr => {
    formValue.value.binanceSignalTradeKlts = Array.from(new Set(arr)).join(',')
  },
})

function applyBinanceSignalForm(src) {
  const f = formValue.value
  f.binanceSignalTradeEnable = src?.binanceSignalTradeEnable === true
  f.binanceSignalTradeUSDT = src?.binanceSignalTradeUSDT || "100"
  f.binanceSignalTradeLive = src?.binanceSignalTradeLive === true
  f.binanceSignalTradeLiveUSDT = src?.binanceSignalTradeLiveUSDT || "10"
  f.binanceSignalTradeAmountMode = src?.binanceSignalTradeAmountMode || "fixed"
  f.binanceSignalTradeAmountRatio = src?.binanceSignalTradeAmountRatio || "0.25"
  f.binanceSignalTradeMinScore = src?.binanceSignalTradeMinScore || ""
  f.binanceSignalReverseMinScore = src?.binanceSignalReverseMinScore || ""
  f.binanceSignalTradeCooldownMin = src?.binanceSignalTradeCooldownMin || ""
  f.binanceSignalMinTpPct = src?.binanceSignalMinTpPct || ""
  f.binanceSignalMaxTpPct = src?.binanceSignalMaxTpPct || ""
  f.binanceRiskMaxPositions = src?.binanceRiskMaxPositions ?? ""
  f.binanceRiskMaxMarginRatio = src?.binanceRiskMaxMarginRatio ?? ""
  f.binanceRiskReservedSlots = src?.binanceRiskReservedSlots ?? ""
  f.binanceRiskHighScore = src?.binanceRiskHighScore ?? ""
  f.binanceSignalTradeLever = src?.binanceSignalTradeLever || ""
  f.binanceSignalTradeKlts = src?.binanceSignalTradeKlts || ""
  f.binanceSignalTradeDirMode = src?.binanceSignalTradeDirMode || "both"
  f.binanceSignalTradeRegime = src?.binanceSignalTradeRegime === true
  f.binanceSignalTradeMaxPerDay = src?.binanceSignalTradeMaxPerDay || ""
  f.binanceTpSlEnable = src?.binanceTpSlEnable === true
  f.binanceTakeProfitPct = src?.binanceTakeProfitPct || ""
  f.binanceStopLossPct = src?.binanceStopLossPct || ""
  f.binanceTpSlMode = src?.binanceTpSlMode || "fixed"
  f.binanceTpSlVolKlt = src?.binanceTpSlVolKlt || "15m"
  f.binanceTpSlVolBars = src?.binanceTpSlVolBars || "20"
  f.binanceTpSlTpMult = src?.binanceTpSlTpMult || "1.5"
  f.binanceTpSlSlMult = src?.binanceTpSlSlMult || "1"
}

function binanceSignalPayload() {
  const f = formValue.value
  return {
    binanceSignalTradeEnable: f.binanceSignalTradeEnable === true,
    binanceSignalTradeUSDT: f.binanceSignalTradeUSDT || "100",
    binanceSignalTradeLive: f.binanceSignalTradeLive === true,
    binanceSignalTradeLiveUSDT: f.binanceSignalTradeLiveUSDT || "10",
    binanceSignalTradeAmountMode: f.binanceSignalTradeAmountMode || "fixed",
    binanceSignalTradeAmountRatio: f.binanceSignalTradeAmountRatio || "0.25",
    binanceSignalTradeMinScore: f.binanceSignalTradeMinScore || "",
    binanceSignalReverseMinScore: f.binanceSignalReverseMinScore || "",
    binanceSignalTradeCooldownMin: f.binanceSignalTradeCooldownMin || "",
    binanceSignalMinTpPct: f.binanceSignalMinTpPct || "",
    binanceSignalMaxTpPct: f.binanceSignalMaxTpPct || "",
    binanceRiskMaxPositions: f.binanceRiskMaxPositions ?? "",
    binanceRiskMaxMarginRatio: f.binanceRiskMaxMarginRatio ?? "",
    binanceRiskReservedSlots: f.binanceRiskReservedSlots ?? "",
    binanceRiskHighScore: f.binanceRiskHighScore ?? "",
    binanceSignalTradeLever: f.binanceSignalTradeLever || "",
    binanceSignalTradeKlts: f.binanceSignalTradeKlts || "",
    binanceSignalTradeDirMode: f.binanceSignalTradeDirMode || "both",
    binanceSignalTradeRegime: f.binanceSignalTradeRegime === true,
    binanceSignalTradeMaxPerDay: f.binanceSignalTradeMaxPerDay || "",
    binanceTpSlEnable: f.binanceTpSlEnable === true,
    binanceTakeProfitPct: f.binanceTakeProfitPct || "",
    binanceStopLossPct: f.binanceStopLossPct || "",
    binanceTpSlMode: f.binanceTpSlMode || "fixed",
    binanceTpSlVolKlt: f.binanceTpSlVolKlt || "15m",
    binanceTpSlVolBars: f.binanceTpSlVolBars || "20",
    binanceTpSlTpMult: f.binanceTpSlTpMult || "1.5",
    binanceTpSlSlMult: f.binanceTpSlSlMult || "1",
  }
}

// 仓位比例选项（按可用余额比例下单模式）
const okxAmountRatioOptions = [
  { label: '1/4 仓', value: '0.25' },
  { label: '1/3 仓', value: '0.3333' },
  { label: '1/2 仓', value: '0.5' },
  { label: '全仓', value: '1' },
]

// 杠杆选项（手动下单与信号自动下单共用）
const okxLeverOptions = [
  { label: '账户默认', value: '' },
  { label: '1x', value: '1' },
  { label: '2x', value: '2' },
  { label: '3x', value: '3' },
  { label: '5x', value: '5' },
  { label: '10x', value: '10' },
  { label: '20x', value: '20' },
]

const promptTemplates = ref([])

// 跳转到独立的 AI 模型服务管理页面
function goAiConfigs() {
  router.push({name: 'aiConfigs'})
}

// 配置二维码：将配置 JSON 生成为二维码，移动端扫码即可读取
const configQR = reactive({show: false, img: '', bytes: 0, title: ''})

async function showConfigQR(payload, title) {
  const json = JSON.stringify(payload)
  const bytes = new TextEncoder().encode(json).length
  // 二维码容量上限：Version 40 + L 级纠错约 2953 字节，留出余量
  if (bytes > 2800) {
    message.error(`配置内容 ${bytes} 字节，超出单张二维码容量上限，请精简配置后重试`)
    return
  }
  try {
    configQR.img = await QRCode.toDataURL(json, {width: 360, margin: 1, errorCorrectionLevel: 'L'})
    configQR.bytes = bytes
    configQR.title = title
    configQR.show = true
  } catch (e) {
    message.error('二维码生成失败: ' + (e?.message || e))
  }
}

// 基础配置二维码：常规选项 + 数据源密钥 + 社区账号
function generateBasicConfigQR() {
  const basic = {
    updateBasicInfoOnStart: formValue.value.updateBasicInfoOnStart,
    darkTheme: formValue.value.darkTheme,
    enableFund: formValue.value.enableFund,
    enableContracts: formValue.value.enableContracts,
    refreshInterval: formValue.value.refreshInterval,
    updateChannel: formValue.value.updateChannel,
    browserPath: formValue.value.browserPath,
    qgqpBId: formValue.value.qgqpBId,
    iwencaiApiKey: formValue.value.iwencaiApiKey,
    emApiKey: formValue.value.emApiKey,
    deepSeekSearchApiKey: formValue.value.deepSeekSearchApiKey,
    finCalApiKey: formValue.value.finCalApiKey,
    tushareToken: formValue.value.tushareToken,
    promptPlazaApiBase: formValue.value.promptPlazaApiBase,
    sponsorCode: formValue.value.sponsorCode,
  }
  showConfigQR(basic, '基础配置二维码')
}

// 消息通知配置二维码：提醒开关 + 钉钉/飞书推送 + 飞书应用机器人（status 为运行状态，不导出）
function generateNotifyConfigQR() {
  const fv = formValue.value
  showConfigQR({
    dingPush: fv.dingPush,
    feishuPush: fv.feishuPush,
    localPush: fv.localPush,
    feishuBot: {...fv.feishuBot, status: undefined},
    enableDanmu: fv.enableDanmu,
    enableNews: fv.enableNews,
    enablePushNews: fv.enablePushNews,
    tdxUnusualNotify: fv.tdxUnusualNotify,
    enableOnlyPushRedNews: fv.enableOnlyPushRedNews,
  }, '消息通知配置二维码')
}

onMounted(() => {
  GetConfig().then(res => {
    formValue.value.ID = res.ID
    formValue.value.tushareToken = res.tushareToken
    formValue.value.iwencaiApiKey = res.iwencaiApiKey || ''
    formValue.value.emApiKey = res.emApiKey || ''
    formValue.value.deepSeekSearchApiKey = res.deepSeekSearchApiKey || ''
    formValue.value.dingPush = {
      enable: res.dingPushEnable,
      dingRobot: res.dingRobot
    }
    formValue.value.feishuPush = {
      enable: res.feishuPushEnable,
      feishuRobot: res.feishuRobot,
      feishuSecret: res.feishuSecret,
      atMode: res.feishuAtMode || 'all',
      atUsers: res.feishuAtUsers || ''
    }
    formValue.value.feishuBot = {
      enable: res.feishuBotEnable,
      appId: res.feishuAppId || '',
      appSecret: res.feishuAppSecret || '',
      aiConfigId: res.feishuBotAiConfigId || 0,
      sysPromptId: res.feishuBotSysPromptId || 0,
      asrConfigId: res.feishuBotAsrConfigId || 0,
      allowMentionAll: res.feishuBotAllowMentionAll === true,
      replyMode: res.feishuBotReplyMode || 'auto',
      enableTools: res.feishuBotEnableTools !== false,
      thinking: res.feishuBotThinking === true,
      memoryEnable: res.feishuBotMemoryEnable === true,
      // 兼容旧数据：历史上「自动」用空串表示，统一映射为 'auto'，避免 || 'react' 把它错误显示成快速模式
      agentMode: res.feishuBotAgentMode || 'auto',
      status: 'stopped'
    }
    formValue.value.localPush = {
      enable: res.localPushEnable,
    }
    formValue.value.updateBasicInfoOnStart = res.updateBasicInfoOnStart
    formValue.value.refreshInterval = res.refreshInterval
    // 加载AI配置
    formValue.value.openAI = {
      enable: res.openAiEnable,
      aiConfigs: res.aiConfigs || [],
      prompt: res.prompt,
      questionTemplate: res.questionTemplate ? res.questionTemplate : '{{stockName}}分析和总结',
      crawlTimeOut: res.crawlTimeOut,
      kDays: res.kDays,
      httpProxy:"",
      httpProxyEnabled:false,
    }


    // 弹幕聊天室默认关闭：仅显式开启过（true）才启用，未配置/关闭均视为关闭并禁止发言
    formValue.value.enableDanmu = res.enableDanmu === true
    formValue.value.browserPath = res.browserPath
    formValue.value.enableNews = res.enableNews
    formValue.value.darkTheme = res.darkTheme
    formValue.value.enableFund = res.enableFund
    formValue.value.enableContracts = res.enableContracts !== false
    formValue.value.enablePushNews = res.enablePushNews
    formValue.value.tdxUnusualNotify = res.tdxUnusualNotify === true
    formValue.value.enableOnlyPushRedNews = res.enableOnlyPushRedNews
    formValue.value.sponsorCode = res.sponsorCode
    formValue.value.finCalApiKey = res.finCalApiKey || ""
    formValue.value.httpProxy=res.httpProxy;
    formValue.value.httpProxyEnabled=res.httpProxyEnabled;
    formValue.value.httpProxyMode=res.httpProxyMode || "overseas";
    formValue.value.binanceProxy=res.binanceProxy || "";
    formValue.value.bitgetProxy=res.bitgetProxy || "";
    formValue.value.binanceApiKey=res.binanceApiKey || "";
    formValue.value.binanceSecretKey=res.binanceSecretKey || "";
    formValue.value.binanceTestApiKey=res.binanceTestApiKey || "";
    formValue.value.binanceTestSecretKey=res.binanceTestSecretKey || "";
    formValue.value.binanceEnableTrade=res.binanceEnableTrade === true;
    applyBinanceSignalForm(res)
    formValue.value.okxApiKey=res.okxApiKey || "";
    formValue.value.okxSecretKey=res.okxSecretKey || "";
    formValue.value.okxPassphrase=res.okxPassphrase || "";
    formValue.value.okxLiveApiKey=res.okxLiveApiKey || "";
    formValue.value.okxLiveSecretKey=res.okxLiveSecretKey || "";
    formValue.value.okxLivePassphrase=res.okxLivePassphrase || "";
    formValue.value.okxEnableTrade=res.okxEnableTrade === true;
    formValue.value.okxSimulated=res.okxSimulated === true;
    formValue.value.okxSignalTradeEnable=res.okxSignalTradeEnable === true;
    formValue.value.okxSignalTradeUSDT=res.okxSignalTradeUSDT || "100";
    formValue.value.okxSignalTradeLive=res.okxSignalTradeLive === true;
    formValue.value.okxSignalTradeLiveUSDT=res.okxSignalTradeLiveUSDT || "10";
    formValue.value.okxAutoPoolEnable=res.okxAutoPoolEnable === true;
    formValue.value.okxAutoPoolLive=res.okxAutoPoolLive === true;
    formValue.value.okxSignalTradeAmountMode=res.okxSignalTradeAmountMode || "fixed";
    formValue.value.okxSignalTradeAmountRatio=res.okxSignalTradeAmountRatio || "0.25";
    formValue.value.okxRiskMaxPositions=res.okxRiskMaxPositions || "3";
    formValue.value.okxRiskMaxMarginRatio=res.okxRiskMaxMarginRatio || "30";
    formValue.value.okxRiskReservedSlots=res.okxRiskReservedSlots || "2";
    formValue.value.okxRiskHighScore=res.okxRiskHighScore || "6";
    formValue.value.okxRiskSwapGap=res.okxRiskSwapGap || "3";
    formValue.value.okxRiskSwapLossPct=res.okxRiskSwapLossPct || "5";
    formValue.value.okxRiskSwapMaxPerDay=res.okxRiskSwapMaxPerDay || "2";
    formValue.value.okxSignalTradeInstType=res.okxSignalTradeInstType || "SWAP";
    formValue.value.okxSignalTradeLever=res.okxSignalTradeLever || "";
    formValue.value.okxSignalTradeKlts=res.okxSignalTradeKlts || "";
    formValue.value.okxSignalTradeMinScore=res.okxSignalTradeMinScore || "";
    formValue.value.okxSignalReverseMinScore=res.okxSignalReverseMinScore || "";
    formValue.value.okxSignalTradeCooldownMin=res.okxSignalTradeCooldownMin || "";
    formValue.value.okxSignalMinTpPct=res.okxSignalMinTpPct || "";
    formValue.value.okxSignalMaxTpPct=res.okxSignalMaxTpPct || "";
    formValue.value.okxSignalTradeDirMode=res.okxSignalTradeDirMode || "both";
    formValue.value.okxSignalTradeRegime=res.okxSignalTradeRegime === true;
    formValue.value.okxSignalTradeMassGate=res.okxSignalTradeMassGate === true;
    formValue.value.okxSignalTradeMaxPerDay=res.okxSignalTradeMaxPerDay || "";
    formValue.value.okxSignalStockEnable=res.okxSignalStockEnable === true;
    formValue.value.okxSignalStockUSDT=res.okxSignalStockUSDT || "100";
    formValue.value.okxTpSlEnable=res.okxTpSlEnable === true;
    formValue.value.okxTakeProfitPct=res.okxTakeProfitPct || "";
    formValue.value.okxStopLossPct=res.okxStopLossPct || "";
    formValue.value.okxTpSlMode=res.okxTpSlMode || "fixed";
    formValue.value.okxTpSlVolKlt=res.okxTpSlVolKlt || "15m";
    formValue.value.okxTpSlVolBars=res.okxTpSlVolBars || "20";
    formValue.value.okxTpSlTpMult=res.okxTpSlTpMult || "1.5";
    formValue.value.okxTpSlSlMult=res.okxTpSlSlMult || "1";
    formValue.value.enableAgent = res.enableAgent;
    formValue.value.qgqpBId = res.qgqpBId;
    formValue.value.updateChannel = res.updateChannel || 'release';
    // 运行状态不在配置里，加载完配置后向后端查询真实状态
    refreshFeishuBotStatus(true)
    // 广场服务地址与可选域名白名单均由后端下发；为空时后端按默认地址处理
    formValue.value.promptPlazaApiBase = res.promptPlazaApiBase || '';
    promptPlazaApiOptions.value = res.promptPlazaApiOptions?.length
      ? res.promptPlazaApiOptions
      : (res.promptPlazaApiBase ? [res.promptPlazaApiBase] : []);

  }).catch(err => {
    console.error("GetConfig(settings) error:", err)
    message.error("加载设置失败，请返回后重试")
  })

  GetPromptTemplates("", "").then(res => {
    promptTemplates.value = res
  })

  fetchPlazaUser()
  loadLocalApiStatus()
  feishuBotStatusTimer = setInterval(() => refreshFeishuBotStatus(true), 2000)
})
onBeforeUnmount(() => {
  message.destroyAll()
  if (feishuBotStatusTimer) {
    clearInterval(feishuBotStatusTimer)
    feishuBotStatusTimer = null
  }
})

// ===== 本地接口（REST + MCP） =====
// 这一块是「对外能力」的开关与凭据管理：状态与工具清单来自后端 CurrentStatus()，
// 开关走独立接口即时生效，不参与页面底部的「保存设置」。
const localApi = ref(null)
const localApiLoading = ref(false)
const localApiSaving = ref(false)
const tokenVisible = ref(false)

const localApiReadTools = computed(() => (localApi.value?.tools || []).filter(t => (t.tier || (t.mutating ? 'write' : 'read')) === 'read'))
const localApiWriteTools = computed(() => (localApi.value?.tools || []).filter(t => (t.tier || (t.mutating ? 'write' : 'read')) === 'write'))
const localApiDangerTools = computed(() => (localApi.value?.tools || []).filter(t => (t.tier || (t.mutating ? 'write' : 'read')) === 'danger'))
// 业务域：后端按 opt-out 记录「关闭了哪些」，前端直接用 enabled 判断勾选状态。
const localApiDomains = computed(() => localApi.value?.domains || [])
const localApiDisabledDomains = computed(() => localApi.value?.disabledDomains || [])
const localApiDomainClosing = ref(false)
const tokenMasked = computed(() => {
  const t = localApi.value?.token || ''
  if (!t) return ''
  if (t.length <= 12) return '••••••••'
  return `${t.slice(0, 6)}••••••••${t.slice(-4)}`
})

async function loadLocalApiStatus() {
  localApiLoading.value = true
  try {
    localApi.value = await GetLocalAPIStatus()
  } catch (e) {
    message.error(`读取本地接口状态失败：${e}`)
  } finally {
    localApiLoading.value = false
  }
}

async function applyLocalApiEnabled(enable) {
  localApiSaving.value = true
  try {
    await SetLocalAPIEnabled(enable)
    message.success(enable ? '本地接口已开启' : '本地接口已关闭')
  } catch (e) {
    message.error(`${e}`)
  } finally {
    localApiSaving.value = false
    await loadLocalApiStatus()
  }
}

function toggleLocalApi(enable) {
  if (!enable) {
    applyLocalApiEnabled(false)
    return
  }
  dialog.warning({
    title: '开启本地接口',
    content: '开启后，本机程序可用 token 访问行情、自选、AI 推荐等数据；接口只监听 127.0.0.1，不会暴露到局域网。确定开启？',
    positiveText: '开启',
    negativeText: '取消',
    onPositiveClick: () => applyLocalApiEnabled(true),
  })
}

async function applyLocalApiWrite(enable) {
  localApiSaving.value = true
  try {
    await SetLocalAPIWriteEnabled(enable)
    message.success(enable ? '写权限已开启' : '写权限已关闭')
  } catch (e) {
    message.error(`${e}`)
  } finally {
    localApiSaving.value = false
    await loadLocalApiStatus()
  }
}

function toggleLocalApiWrite(enable) {
  if (!enable) {
    applyLocalApiWrite(false)
    return
  }
  dialog.warning({
    title: '开启写权限',
    content: '开启后，持有 token 的本机程序可以新建、修改、删除提示词模板与技能、自选分组与概念、交易计划，并可向钉钉/飞书推送消息，这会直接影响后续 AI 分析结果与通知。只在需要外部程序管理数据时开启。',
    positiveText: '确定开启',
    negativeText: '取消',
    onPositiveClick: () => applyLocalApiWrite(true),
  })
}

/**
 * 域订阅是 opt-out：只把"关闭的域"发给后端，空数组表示全部启用。
 * 切换即时生效（不参与底部保存），因为它是能力边界而不是普通配置项。
 */
async function applyLocalApiDomains(disabled) {
  localApiDomainClosing.value = true
  try {
    await SetLocalAPIDomains(disabled)
    const n = disabled.length
    message.success(n === 0 ? '已启用全部业务域' : `已关闭 ${n} 个业务域`)
  } catch (e) {
    message.error(`${e}`)
  } finally {
    localApiDomainClosing.value = false
    await loadLocalApiStatus()
  }
}

function toggleLocalApiDomain(key, enable) {
  const next = new Set(localApiDisabledDomains.value)
  if (enable) next.delete(key)
  else next.add(key)
  applyLocalApiDomains([...next])
}

/** 预设：全部启用；或只保留"看数据 + 选股 + AI"这类常用域，把配置/推送/交易能力关掉。 */
function setLocalApiDomainPreset(preset) {
  if (preset === 'all') {
    applyLocalApiDomains([])
    return
  }
  const keep = new Set(['quote', 'market', 'select', 'research', 'ai'])
  const disabled = localApiDomains.value.map(d => d.key).filter(k => !keep.has(k))
  dialog.warning({
    title: '切换到精简订阅',
    content: '将关闭资讯、基金与其它品种、知识与记忆、配置与自选数据、消息推送、数字货币、系统与联网这些域。'
      + '关掉「配置与自选数据」后，外部程序将看不到提示词模板与技能接口。确定切换？',
    positiveText: '切换',
    negativeText: '取消',
    onPositiveClick: () => applyLocalApiDomains(disabled),
  })
}

async function copyLocalApiText(text, label) {
  if (!text) return
  try {
    await navigator.clipboard.writeText(text)
    message.success(`${label}已复制`)
  } catch (e) {
    message.error('复制失败，请手动选中复制')
  }
}

function regenerateLocalApiToken() {
  dialog.warning({
    title: '重置访问 token',
    content: '重置后旧 token 立即失效，已经接入的 MCP 客户端与脚本需要更新为新 token。确定重置？',
    positiveText: '重置',
    negativeText: '取消',
    onPositiveClick: async () => {
      try {
        await RegenerateLocalAPIToken()
        tokenVisible.value = false
        message.success('token 已重置')
      } catch (e) {
        message.error(`${e}`)
      } finally {
        await loadLocalApiStatus()
      }
    },
  })
}

/**
 * 信号自动交易参数模板。
 * 每个模板是一组「交易周期 / 信号分数门槛 / 开仓方向 / 顺大势门控 / 单日开仓上限 / 冷却 / 止盈止损」的预设，
 * 按自己的交易风格选一组，点「应用模板」填入后仍可对单个参数微调。
 */
const SIGNAL_PRESETS = {
  h1_flat: {
    label: '① 1h 双向 + 顺大势 + 冷却 120 分钟',
    klts: '60', ms: '6', dir: 'both', regime: true, mpd: '2', cd: '120', tpsl: false,
    desc: '交易最稀疏的一组：只做 60 分钟信号、只做高共振（≥6 路）、顺大势过滤、单日最多 2 笔、冷却 120 分钟，适合想尽量少动手的人。',
  },
  h1_long: {
    label: '② 1h 趋势跟随（只做多 + 顺大势）',
    klts: '60', ms: '6', dir: 'long', regime: true, mpd: '2', cd: '120', tpsl: false,
    desc: '只吃上涨段：只做 60 分钟多头信号，空头行情里会长期不出手（既是特点也是取舍）。',
  },
  h1_guard: {
    label: '③ 1h 双向 + 顺大势 + 只止损保护',
    klts: '60', ms: '6', dir: 'both', regime: true, mpd: '2', cd: '120',
    tpsl: true, tpMode: 'vol', volBars: '14', slMult: '8', tpMult: '0',
    desc: '在①的基础上开启止盈止损：用较宽的波动率止损（8 倍振幅）限制单笔亏损，不设固定止盈，也不做移动止盈。',
  },
  m15_sel: {
    label: '④ 15m 精选（7 路共振 + 只多 + 顺大势）',
    klts: '15', ms: '7', dir: 'long', regime: true, mpd: '2', cd: '60', tpsl: false,
    desc: '15 分钟周期的稳健写法：门槛提到 7 路共振、只做多、冷却 60 分钟，出手更少更挑。',
  },
  m5_fast: {
    label: '⑤ 5m 高频（仅适合想练盘感的人）',
    klts: '5', ms: '6', dir: 'long', regime: true, mpd: '2', cd: '60', tpsl: false,
    desc: '5 分钟周期、交易最频繁；信号密集、手续费累积快，仅建议想看盘感的人使用。',
  },
  legacy15: {
    label: '⑥ 15m 双向（上一版默认）',
    klts: '15', ms: '6', dir: 'both', regime: true, mpd: '2', cd: '60', tpsl: false,
    desc: '保留备查的一组：15 分钟双向、6 路共振，比 ④ 门槛低、出手更多。',
  },
  stock15: {
    label: '⑦ 股票类合约（SOXL / NVDA）15m 双向',
    klts: '15', ms: '6', dir: 'both', regime: true, mpd: '0', cd: '60', tpsl: false,
    desc: '面向股票类永续：必须配合「顺大势（标的自身 1H）」使用，用 BTC 当趋势代理会反向；仅对股票类标的适用。',
  },
}
const presetKey = ref('h1_flat')
const signalPresetOptions = Object.entries(SIGNAL_PRESETS).map(([k, v]) => ({ label: v.label, value: k }))
const curPreset = computed(() => SIGNAL_PRESETS[presetKey.value] || null)

/** 一键应用参数模板：只改自动交易相关字段，不碰密钥与下单金额 */
function applySignalPreset(key) {
  if (key === 'off') {
    formValue.value.okxSignalTradeKlts = ''
    message.info('已清除周期过滤（全部周期都会自动下单），记得保存')
    return
  }
  const p = SIGNAL_PRESETS[key]
  if (!p) return
  formValue.value.okxSignalTradeKlts = p.klts
  formValue.value.okxSignalTradeMinScore = p.ms
  formValue.value.okxSignalTradeDirMode = p.dir
  formValue.value.okxSignalTradeRegime = p.regime
  formValue.value.okxSignalTradeMaxPerDay = p.mpd
  formValue.value.okxSignalTradeCooldownMin = p.cd
  formValue.value.okxSignalTradeLever = '1'
  formValue.value.okxTpSlEnable = !!p.tpsl
  if (p.tpsl) {
    formValue.value.okxTpSlMode = p.tpMode || 'vol'
    // TPSL 参考周期用 OKX bar 口径（1H 而非 60m）：非法的 bar 会导致振幅取 0、vol 模式监控静默跳过
    formValue.value.okxTpSlVolKlt = p.klts === '60' ? '1H' : '15m'
    formValue.value.okxTpSlVolBars = p.volBars || '14'
    formValue.value.okxTpSlSlMult = p.slMult || '8'
    formValue.value.okxTpSlTpMult = p.tpMult || '1.5'
  }
  message.success(`已填入「${p.label}」，点击保存生效`)
}

async function saveConfig() {
  // AI 模型服务配置已迁移到独立页面，此处不传 aiConfigs（后端收到 nil 保留现有配置，避免覆盖）
  let config = new data.SettingConfig({
    ID: formValue.value.ID,
    dingPushEnable: formValue.value.dingPush.enable,
    dingRobot: formValue.value.dingPush.dingRobot,
    feishuPushEnable: formValue.value.feishuPush.enable,
    feishuRobot: formValue.value.feishuPush.feishuRobot,
    feishuSecret: formValue.value.feishuPush.feishuSecret,
    feishuAtMode: formValue.value.feishuPush.atMode,
    feishuAtUsers: formValue.value.feishuPush.atUsers,
    feishuBotEnable: formValue.value.feishuBot.enable,
    feishuAppId: formValue.value.feishuBot.appId,
    feishuAppSecret: formValue.value.feishuBot.appSecret,
    feishuBotAiConfigId: formValue.value.feishuBot.aiConfigId,
    feishuBotSysPromptId: formValue.value.feishuBot.sysPromptId,
    feishuBotAsrConfigId: formValue.value.feishuBot.asrConfigId,
    feishuBotAllowMentionAll: formValue.value.feishuBot.allowMentionAll,
    feishuBotReplyMode: formValue.value.feishuBot.replyMode,
    feishuBotEnableTools: formValue.value.feishuBot.enableTools,
    feishuBotThinking: formValue.value.feishuBot.thinking,
    feishuBotMemoryEnable: formValue.value.feishuBot.memoryEnable,
    feishuBotAgentMode: formValue.value.feishuBot.agentMode,
    localPushEnable: formValue.value.localPush.enable,
    updateBasicInfoOnStart: formValue.value.updateBasicInfoOnStart,
    refreshInterval: formValue.value.refreshInterval,
    openAiEnable: formValue.value.openAI.enable,
    tushareToken: formValue.value.tushareToken,
    iwencaiApiKey: formValue.value.iwencaiApiKey,
    emApiKey: formValue.value.emApiKey,
    deepSeekSearchApiKey: formValue.value.deepSeekSearchApiKey,
    prompt: formValue.value.openAI.prompt,
    questionTemplate: formValue.value.openAI.questionTemplate,
    crawlTimeOut: formValue.value.openAI.crawlTimeOut,
    kDays: formValue.value.openAI.kDays,
    enableDanmu: formValue.value.enableDanmu,
    browserPath: formValue.value.browserPath,
    enableNews: formValue.value.enableNews,
    darkTheme: formValue.value.darkTheme,
    enableFund: formValue.value.enableFund,
    enableContracts: formValue.value.enableContracts,
    enablePushNews: formValue.value.enablePushNews,
    tdxUnusualNotify: formValue.value.tdxUnusualNotify,
    enableOnlyPushRedNews: formValue.value.enableOnlyPushRedNews,
    sponsorCode: formValue.value.sponsorCode,
    finCalApiKey: formValue.value.finCalApiKey,
    httpProxy:formValue.value.httpProxy,
    httpProxyEnabled:formValue.value.httpProxyEnabled,
    httpProxyMode:formValue.value.httpProxyMode || "overseas",
    binanceProxy:formValue.value.binanceProxy,
    bitgetProxy:formValue.value.bitgetProxy,
    binanceApiKey:formValue.value.binanceApiKey,
    binanceSecretKey:formValue.value.binanceSecretKey,
    binanceTestApiKey:formValue.value.binanceTestApiKey,
    binanceTestSecretKey:formValue.value.binanceTestSecretKey,
    binanceEnableTrade:formValue.value.binanceEnableTrade,
    ...binanceSignalPayload(),
    okxApiKey:formValue.value.okxApiKey,
    okxSecretKey:formValue.value.okxSecretKey,
    okxPassphrase:formValue.value.okxPassphrase,
    okxLiveApiKey:formValue.value.okxLiveApiKey,
    okxLiveSecretKey:formValue.value.okxLiveSecretKey,
    okxLivePassphrase:formValue.value.okxLivePassphrase,
    okxEnableTrade:formValue.value.okxEnableTrade,
    okxSimulated:formValue.value.okxSimulated,
    okxSignalTradeEnable:formValue.value.okxSignalTradeEnable,
    okxSignalTradeUSDT:formValue.value.okxSignalTradeUSDT,
    okxSignalTradeLive:formValue.value.okxSignalTradeLive,
    okxSignalTradeLiveUSDT:formValue.value.okxSignalTradeLiveUSDT,
    okxAutoPoolEnable:formValue.value.okxAutoPoolEnable,
    okxAutoPoolLive:formValue.value.okxAutoPoolLive,
    okxSignalTradeAmountMode:formValue.value.okxSignalTradeAmountMode || "fixed",
    okxSignalTradeAmountRatio:formValue.value.okxSignalTradeAmountRatio || "0.25",
    okxRiskMaxPositions:formValue.value.okxRiskMaxPositions ?? "",
    okxRiskMaxMarginRatio:formValue.value.okxRiskMaxMarginRatio ?? "",
    okxRiskReservedSlots:formValue.value.okxRiskReservedSlots ?? "",
    okxRiskHighScore:formValue.value.okxRiskHighScore ?? "",
    okxRiskSwapGap:formValue.value.okxRiskSwapGap ?? "",
    okxRiskSwapLossPct:formValue.value.okxRiskSwapLossPct ?? "",
    okxRiskSwapMaxPerDay:formValue.value.okxRiskSwapMaxPerDay ?? "",
    okxSignalTradeInstType:formValue.value.okxSignalTradeInstType,
    okxSignalTradeLever:formValue.value.okxSignalTradeLever || "",
    okxSignalTradeKlts:formValue.value.okxSignalTradeKlts,
    okxSignalTradeMinScore:formValue.value.okxSignalTradeMinScore || "",
    okxSignalReverseMinScore:formValue.value.okxSignalReverseMinScore || "",
    okxSignalTradeCooldownMin:formValue.value.okxSignalTradeCooldownMin || "",
    okxSignalMinTpPct:formValue.value.okxSignalMinTpPct || "",
    okxSignalMaxTpPct:formValue.value.okxSignalMaxTpPct || "",
    okxSignalTradeDirMode:formValue.value.okxSignalTradeDirMode || "both",
    okxSignalTradeRegime:formValue.value.okxSignalTradeRegime === true,
    okxSignalTradeMassGate:formValue.value.okxSignalTradeMassGate === true,
    okxSignalTradeMaxPerDay:formValue.value.okxSignalTradeMaxPerDay || "",
    okxSignalStockEnable:formValue.value.okxSignalStockEnable,
    okxSignalStockUSDT:formValue.value.okxSignalStockUSDT,
    okxTpSlEnable:formValue.value.okxTpSlEnable,
    okxTakeProfitPct:formValue.value.okxTakeProfitPct,
    okxStopLossPct:formValue.value.okxStopLossPct,
    okxTpSlMode:formValue.value.okxTpSlMode,
    okxTpSlVolKlt:formValue.value.okxTpSlVolKlt,
    okxTpSlVolBars:formValue.value.okxTpSlVolBars,
    okxTpSlTpMult:formValue.value.okxTpSlTpMult,
    okxTpSlSlMult:formValue.value.okxTpSlSlMult,
    enableAgent: formValue.value.enableAgent,
    qgqpBId: formValue.value.qgqpBId,
    updateChannel: formValue.value.updateChannel,
    // 广场服务地址：提交当前选中值，后端 UpdateConfig 会按白名单校验、非法值回退默认
    promptPlazaApiBase: formValue.value.promptPlazaApiBase,
  })

  const res = await UpdateConfig(config)
  if (res !== '保存成功！') {
    message.error(res)
    return
  }
  message.success(res)
  EventsEmit("updateSettings", config)
  // 通知主界面刷新 VIP 状态（控制订单流日报等 VIP 专属菜单可见性）
  window.dispatchEvent(new CustomEvent('go-stock-vip-updated'))

  if (!config.sponsorCode?.trim()) return
  try {
    const checked = await CheckSponsorCode(config.sponsorCode)
    if (!checked.code) message.warning(checked.msg || '赞助码验证失败')

    const savedConfig = await GetConfig()
    const result = await syncSponsorCode({
      sponsorCode: savedConfig.sponsorCode,
      apiBase: savedConfig.promptPlazaApiBase,
      token: localStorage.getItem('promptPlazaToken') || '',
      getVipStatus: GetEffectiveSponsorVip,
      getMachineId: GetMachineId,
      request: PromptPlazaRequest
    })
    if (result.status === 'not-logged-in') {
      message.warning('设置已保存，请登录账号以同步赞助码')
    } else if (result.status === 'synced' && plazaUser.value && result.data) {
      plazaUser.value.vipLevel = result.data.vipLevel
      plazaUser.value.vipExpireAt = result.data.vipExpireAt
    }
  } catch (e) {
    message.warning('设置已保存，但赞助码同步失败：' + (e?.message || String(e)))
  }
}


function getHeight() {
  return document.documentElement.clientHeight
}

function sendTestNotice() {
  // 测试通知使用页面上当前填写的机器人地址，不依赖已保存的数据库配置
  const robot = (formValue.value.dingPush.dingRobot || '').trim()
  if (!robot) {
    message.warning('请先填写钉钉机器人地址')
    return
  }
  const now = new Date()
  // 必须用 JSON.stringify 生成合法 JSON：手工拼串中的换行会破坏 JSON，钉钉返回 40035
  const msg = JSON.stringify({
    msgtype: "markdown",
    markdown: {
      title: "go-stock " + now,
      text: "### go-stock test\n" + now
    },
    at: {
      isAtAll: true
    }
  })

  TestDingDingNotice(msg, robot).then(res => {
    if (res && res.includes('失败')) {
      message.error(res)
    } else {
      message.info(res)
    }
  })
}

function sendFeishuTestNotice() {
  // 测试通知使用页面上当前填写的机器人地址与签名密钥，不依赖已保存的数据库配置
  const robot = (formValue.value.feishuPush.feishuRobot || '').trim()
  if (!robot) {
    message.warning('请先填写飞书机器人地址')
    return
  }
  const secret = (formValue.value.feishuPush.feishuSecret || '').trim()
  let markdown = "### go-stock 飞书测试\n" + new Date()
  // 与后端 buildFeishuAtMarks 一致：all(@所有人) / users(@指定成员) / none(不@)
  const atMode = formValue.value.feishuPush.atMode || 'all'
  let atMarks = ''
  if (atMode === 'all') {
    atMarks = '<at id=all></at>\n'
  } else if (atMode === 'users') {
    const ids = (formValue.value.feishuPush.atUsers || '')
      .split(/[,，;；\s]+/)
      .map(id => id.replace(/[<>]/g, '').trim())
      .filter(Boolean)
    atMarks = ids.map(id => `<at id=${id}></at>`).join('') + (ids.length ? '\n' : '')
  }
  markdown = atMarks + markdown
  // 飞书卡片 JSON 2.0 协议：schema="2.0" + body.elements + markdown 元素
  // 文档：https://open.feishu.cn/document/feishu-cards/card-json-v2-components/content-components/rich-text
  let msg = JSON.stringify({
    msg_type: "interactive",
    card: {
      schema: "2.0",
      header: {
        title: {
          tag: "plain_text",
          content: "go-stock 飞书测试 " + new Date()
        }
      },
      body: {
        elements: [
          {
            tag: "markdown",
            content: markdown
          }
        ]
      }
    }
  })

  TestFeishuNotice(msg, robot, secret).then(res => {
    if (res && res.includes('失败')) {
      message.error(res)
    } else {
      message.info(res)
    }
  })
}

// 飞书应用机器人运行状态轮询。启动在后台协程里完成，页面不能只靠按钮返回值写死状态。
let feishuBotStatusTimer = null

async function refreshFeishuBotStatus(silent = false) {
  try {
    const res = String(await GetFeishuBotStatus() || '').trim().toLowerCase()
    formValue.value.feishuBot.status = res === 'running' ? 'running' : 'stopped'
    if (!silent) {
      message.info(res === 'running' ? '当前状态：运行中' : '当前状态：已停止')
    }
  } catch (e) {
    formValue.value.feishuBot.status = 'stopped'
    if (!silent) {
      message.error('查询状态失败：' + e)
    }
  }
}

// 飞书应用机器人控制函数（与 feishuPush 自定义机器人推送独立）
async function startFeishuBot() {
  // 先保存配置，确保最新 appID/appSecret/aiConfigId 已写入
  await saveConfig()
  try {
    const res = await StartFeishuBot()
    if (res && res.includes('失败')) {
      message.error(res)
    } else {
      message.success(res)
    }
  } catch (e) {
    message.error('启动失败：' + e)
  }
  // 长连接在后台协程里置为 running，稍后再查一次，避免刚返回时仍是 stopped
  await refreshFeishuBotStatus(true)
  setTimeout(() => refreshFeishuBotStatus(true), 500)
}

async function stopFeishuBot() {
  try {
    const res = await StopFeishuBot()
    message.success(res)
  } catch (e) {
    message.error('停止失败：' + e)
  }
  await refreshFeishuBotStatus(true)
}

// AI 配置下拉选项（来自 openAI.aiConfigs）
function aiConfigOptions() {
  if (!formValue.value.openAI || !formValue.value.openAI.aiConfigs) {
    return []
  }
  return formValue.value.openAI.aiConfigs.map(c => ({
    label: `${c.name || '未命名'} [${c.modelName || '未指定'}]`,
    value: Number(c.ID) || 0
  }))
}

// 飞书应用机器人「系统提示词」下拉选项：从提示词模板加载，0=默认（不使用系统提示词）
function promptTemplateOptions() {
  const opts = [{ label: '默认（不使用系统提示词）', value: 0 }]
  if (!promptTemplates.value || promptTemplates.value.length === 0) {
    return opts
  }
  promptTemplates.value.forEach(t => {
    const id = Number(t.ID ?? t.id) || 0
    if (id === 0) return
    const name = t.name ?? '未命名'
    const type = t.type ? ` [${t.type}]` : ''
    opts.push({ label: `${name}${type}`, value: id })
  })
  return opts
}

// 飞书应用机器人「Agent 模式」下拉选项
// 注意：不能用空字符串表示「自动」——空值保存后会被 || 'react' 回退逻辑覆盖，表现为切换模式保存无效
function agentModeOptions() {
  return [
    { label: '快速模式（React，多轮工具调用）', value: 'react' },
    { label: '规划模式（先规划再执行）', value: 'plan_execute' },
    { label: '深度模式（任务规划+子Agent委派）', value: 'deepagents' },
    { label: '直接模式（跳过Agent框架，直连OpenAI+工具调用）', value: 'direct' },
    { label: '自动（根据问题复杂度判断）', value: 'auto' }
  ]
}

function exportConfig() {
  ExportConfig().then(res => {
    message.info(res)
  })
}

function importConfig() {
  let input = document.createElement('input');
  input.type = 'file';
  input.accept = '.json';
  input.onchange = (e) => {
    let file = e.target.files[0];
    let reader = new FileReader();
    reader.onload = (e) => {
      let config = JSON.parse(e.target.result);
      formValue.value.ID = config.ID
      formValue.value.tushareToken = config.tushareToken
      formValue.value.iwencaiApiKey = config.iwencaiApiKey || ''
      formValue.value.emApiKey = config.emApiKey || ''
      formValue.value.deepSeekSearchApiKey = config.deepSeekSearchApiKey || ''
      formValue.value.dingPush = {
        enable: config.dingPushEnable,
        dingRobot: config.dingRobot
      }
      formValue.value.feishuPush = {
        enable: config.feishuPushEnable,
        feishuRobot: config.feishuRobot,
        feishuSecret: config.feishuSecret,
        atMode: config.feishuAtMode || 'all',
        atUsers: config.feishuAtUsers || ''
      }
      formValue.value.feishuBot = {
        enable: config.feishuBotEnable,
        appId: config.feishuAppId || '',
        appSecret: config.feishuAppSecret || '',
        aiConfigId: config.feishuBotAiConfigId || 0,
        sysPromptId: config.feishuBotSysPromptId || 0,
        asrConfigId: config.feishuBotAsrConfigId || 0,
        allowMentionAll: config.feishuBotAllowMentionAll === true,
        replyMode: config.feishuBotReplyMode || 'auto',
        enableTools: config.feishuBotEnableTools !== false,
        thinking: config.feishuBotThinking === true,
        memoryEnable: config.feishuBotMemoryEnable === true,
        agentMode: config.feishuBotAgentMode || 'auto',
        status: formValue.value.feishuBot.status || 'stopped'
      }
      formValue.value.localPush = {
        enable: config.localPushEnable,
      }
      formValue.value.updateBasicInfoOnStart = config.updateBasicInfoOnStart
      formValue.value.refreshInterval = config.refreshInterval
      // 导入AI配置（仅用于页面显示，保存时通过 UpdateAiConfigs 单独保存）
      formValue.value.openAI = {
        enable: config.openAiEnable,
        aiConfigs: config.aiConfigs || [],
        prompt: config.prompt,
        questionTemplate: config.questionTemplate,
        crawlTimeOut: config.crawlTimeOut,
        kDays: config.kDays
      }
      formValue.value.enableDanmu = config.enableDanmu === true
      formValue.value.browserPath = config.browserPath
      formValue.value.enableNews = config.enableNews
      formValue.value.darkTheme = config.darkTheme
      formValue.value.enableFund = config.enableFund
      formValue.value.enableContracts = config.enableContracts !== false
      formValue.value.enablePushNews = config.enablePushNews
      formValue.value.tdxUnusualNotify = config.tdxUnusualNotify === true
      formValue.value.enableOnlyPushRedNews = config.enableOnlyPushRedNews
      formValue.value.sponsorCode = config.sponsorCode
      formValue.value.finCalApiKey = config.finCalApiKey || ""
      formValue.value.httpProxy=config.httpProxy
      formValue.value.httpProxyEnabled=config.httpProxyEnabled
      formValue.value.httpProxyMode=config.httpProxyMode || "overseas"
      formValue.value.binanceProxy=config.binanceProxy || ""
      formValue.value.bitgetProxy=config.bitgetProxy || ""
      formValue.value.binanceApiKey=config.binanceApiKey || ""
      formValue.value.binanceSecretKey=config.binanceSecretKey || ""
      formValue.value.binanceTestApiKey=config.binanceTestApiKey || ""
      formValue.value.binanceTestSecretKey=config.binanceTestSecretKey || ""
      formValue.value.binanceEnableTrade=config.binanceEnableTrade === true
      applyBinanceSignalForm(config)
      formValue.value.okxApiKey=config.okxApiKey || ""
      formValue.value.okxSecretKey=config.okxSecretKey || ""
      formValue.value.okxPassphrase=config.okxPassphrase || ""
      formValue.value.okxLiveApiKey=config.okxLiveApiKey || ""
      formValue.value.okxLiveSecretKey=config.okxLiveSecretKey || ""
      formValue.value.okxLivePassphrase=config.okxLivePassphrase || ""
      formValue.value.okxEnableTrade=config.okxEnableTrade === true
      formValue.value.okxSimulated=config.okxSimulated === true
      formValue.value.okxSignalTradeEnable=config.okxSignalTradeEnable === true
      formValue.value.okxSignalTradeUSDT=config.okxSignalTradeUSDT || "100"
      formValue.value.okxSignalTradeLive=config.okxSignalTradeLive === true
      formValue.value.okxSignalTradeLiveUSDT=config.okxSignalTradeLiveUSDT || "10"
      formValue.value.okxAutoPoolEnable=config.okxAutoPoolEnable === true
      formValue.value.okxAutoPoolLive=config.okxAutoPoolLive === true
      formValue.value.okxSignalTradeAmountMode=config.okxSignalTradeAmountMode || "fixed"
      formValue.value.okxSignalTradeAmountRatio=config.okxSignalTradeAmountRatio || "0.25"
      formValue.value.okxRiskMaxPositions=config.okxRiskMaxPositions || "3"
      formValue.value.okxRiskMaxMarginRatio=config.okxRiskMaxMarginRatio || "30"
      formValue.value.okxRiskReservedSlots=config.okxRiskReservedSlots || "2"
      formValue.value.okxRiskHighScore=config.okxRiskHighScore || "6"
      formValue.value.okxRiskSwapGap=config.okxRiskSwapGap || "3"
      formValue.value.okxRiskSwapLossPct=config.okxRiskSwapLossPct || "5"
      formValue.value.okxRiskSwapMaxPerDay=config.okxRiskSwapMaxPerDay || "2"
      formValue.value.okxSignalTradeInstType=config.okxSignalTradeInstType || "SWAP"
      formValue.value.okxSignalTradeLever=config.okxSignalTradeLever || ""
      formValue.value.okxSignalTradeKlts=config.okxSignalTradeKlts || ""
      formValue.value.okxSignalTradeMinScore=config.okxSignalTradeMinScore || ""
      formValue.value.okxSignalReverseMinScore=config.okxSignalReverseMinScore || ""
      formValue.value.okxSignalTradeCooldownMin=config.okxSignalTradeCooldownMin || ""
      formValue.value.okxSignalMinTpPct=config.okxSignalMinTpPct || ""
      formValue.value.okxSignalMaxTpPct=config.okxSignalMaxTpPct || ""
      formValue.value.okxSignalTradeDirMode=config.okxSignalTradeDirMode || "both"
      formValue.value.okxSignalTradeRegime=config.okxSignalTradeRegime === true
      formValue.value.okxSignalTradeMassGate=config.okxSignalTradeMassGate === true
      formValue.value.okxSignalTradeMaxPerDay=config.okxSignalTradeMaxPerDay || ""
      formValue.value.okxSignalStockEnable=config.okxSignalStockEnable === true
      formValue.value.okxSignalStockUSDT=config.okxSignalStockUSDT || "100"
      formValue.value.okxTpSlEnable=config.okxTpSlEnable === true
      formValue.value.okxTakeProfitPct=config.okxTakeProfitPct || ""
      formValue.value.okxStopLossPct=config.okxStopLossPct || ""
      formValue.value.okxTpSlMode=config.okxTpSlMode || "fixed"
      formValue.value.okxTpSlVolKlt=config.okxTpSlVolKlt || "15m"
      formValue.value.okxTpSlVolBars=config.okxTpSlVolBars || "20"
      formValue.value.okxTpSlTpMult=config.okxTpSlTpMult || "1.5"
      formValue.value.okxTpSlSlMult=config.okxTpSlSlMult || "1"
      formValue.value.enableAgent = config.enableAgent
      formValue.value.qgqpBId = config.qgqpBId
      formValue.value.updateChannel = config.updateChannel || 'release'

      // 导入的 AI 配置单独保存到独立管理页面所用的表
      if (Array.isArray(config.aiConfigs) && config.aiConfigs.length > 0) {
        UpdateAiConfigs(config.aiConfigs).then(res => {
          if (res === '保存成功！') {
            message.success('已导入 ' + config.aiConfigs.length + ' 个 AI 模型服务配置')
          } else {
            message.error('AI 模型服务配置导入失败：' + res)
          }
        }).catch(err => {
          message.error('AI 模型服务配置导入失败：' + err)
        })
      }
    };
    reader.readAsText(file);
  };
  input.click();
}


window.onerror = function (event, source, lineno, colno, error) {
  EventsEmit("frontendError", {
    page: "settings.vue",
    message: event,
    source: source,
    lineno: lineno,
    colno: colno,
    error: error ? error.stack : null
  });
  return true;
};

const showManagePromptsModal = ref(false)
const promptTypeOptions = [
  {label: "模型系统Prompt", value: '模型系统Prompt'},
  {label: "模型用户Prompt", value: '模型用户Prompt'},]
const formPromptRef = ref(null)
const formPrompt = ref({
  ID: 0,
  Name: '',
  Content: '',
  Type: '',
})

function managePrompts() {
  formPrompt.value.ID = 0
  showManagePromptsModal.value = true
}

function savePrompt() {
  AddPrompt(formPrompt.value).then(res => {
    message.success(res)
    GetPromptTemplates("", "").then(res => {
      promptTemplates.value = res
    })
    showManagePromptsModal.value = false
  })
}

function editPrompt(prompt) {
  formPrompt.value.ID = prompt.ID
  formPrompt.value.Name = prompt.name
  formPrompt.value.Content = prompt.content
  formPrompt.value.Type = prompt.type
  showManagePromptsModal.value = true
}

function deletePrompt(ID) {
  DelPrompt(ID).then(res => {
    message.success(res)
    GetPromptTemplates("", "").then(res => {
      promptTemplates.value = res
    })
  })
}
</script>

<template>
  <n-flex class="settings-page" vertical style="text-align: left; --wails-draggable:no-drag">
    <n-form ref="formRef" class="settings-form" :model="formValue" :label-placement="'top'" :label-align="'left'">
      <n-tabs class="settings-tabs" type="line" animated v-model:value="settingsTab">
        <n-tab-pane name="basic" tab="基础设置" display-directive="show" class="basic-pane">
          <div class="basic-fit">
          <n-grid class="basic-fit-top" :cols="24" :x-gap="20" :y-gap="4" style="text-align: left">
            <n-gi :span="24">
              <n-divider title-placement="left">常规</n-divider>
            </n-gi>
            <n-gi :span="24">
              <div class="basic-switches">
                <div class="basic-switch-row">
                  <span>启动时更新基础信息</span>
                  <n-switch v-model:value="formValue.updateBasicInfoOnStart"/>
                </div>
                <div class="basic-switch-row">
                  <span>暗黑主题</span>
                  <n-switch v-model:value="formValue.darkTheme"/>
                </div>
                <div class="basic-switch-row">
                  <span>指数基金</span>
                  <n-switch v-model:value="formValue.enableFund"/>
                </div>
                <div v-if="!isCustomBuild" class="basic-switch-row">
                  <span>合约行情</span>
                  <n-switch v-model:value="formValue.enableContracts"/>
                </div>
              </div>
            </n-gi>
            <n-form-item-gi :span="6" label="数据刷新间隔" path="refreshInterval">
              <n-input-number v-model:value="formValue.refreshInterval" placeholder="间隔" style="width: 100%">
                <template #suffix>秒</template>
              </n-input-number>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="updateChannel">
              <template #label>
                更新通道
                <HelpTip :lines="['Release（稳定版）：仅接收正式发布版本，稳定性最高', 'Pre-release（预发布版）：包含预发布版本，可提前体验新功能', 'Dev（开发版）：包含所有可用版本，获取最新开发进度']"/>
              </template>
              <n-select v-model:value="formValue.updateChannel" :options="updateChannelOptions"/>
            </n-form-item-gi>
            <n-form-item-gi :span="10" label="浏览器安装路径" path="browserPath">
              <n-input type="text" placeholder="浏览器安装路径" v-model:value="formValue.browserPath" clearable/>
            </n-form-item-gi>

            <n-gi :span="24">
              <n-divider title-placement="left">数据源</n-divider>
            </n-gi>
            <n-form-item-gi :span="12" path="qgqpBId">
              <template #label>
                东财唯一标识
                <HelpTip :lines="['打开浏览器访问东财网站', '按 F12 打开开发人员工具，切到网络面板', '随便点开一个请求，复制 cookie 中 qgqp_b_id 的值']"/>
              </template>
              <n-input type="text" placeholder="qgqp_b_id" v-model:value="formValue.qgqpBId" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="12" path="iwencaiApiKey">
              <template #label>
                问财 API 密钥
                <HelpTip :lines="['访问同花顺问财开放平台 https://www.iwencai.com/skillhub', '注册并登录后，在控制台获取 API Key', '配置后可使用问财智能选股、行情查询、研报搜索']"/>
              </template>
              <n-input type="password" placeholder="同花顺问财开放平台 API Key" v-model:value="formValue.iwencaiApiKey" clearable show-password-on="click"/>
            </n-form-item-gi>
            <n-form-item-gi :span="12" path="emApiKey">
              <template #label>
                东财 AI 密钥
                <HelpTip :lines="['访问东方财富妙想 AI 平台获取 API Key', 'https://ai.eastmoney.com/mxClaw', '配置后可使用个股业绩点评']"/>
              </template>
              <n-input type="password" placeholder="东方财富 AI SaaS API Key" v-model:value="formValue.emApiKey" clearable show-password-on="click"/>
            </n-form-item-gi>
            <n-form-item-gi :span="12" path="deepSeekSearchApiKey">
              <template #label>
                DeepSeek 搜索密钥
                <HelpTip :lines="['在 https://platform.deepseek.com 创建 API Key', '配置后 AI 助手可联网搜索、抓取网页正文', '按成功请求次数计费，仅 AI 需要时才会调用']"/>
              </template>
              <n-input type="password" placeholder="api.deepseek.com 的 API Key" v-model:value="formValue.deepSeekSearchApiKey" clearable show-password-on="click"/>
            </n-form-item-gi>
            <n-form-item-gi :span="12" path="finCalApiKey">
              <template #label>
                FinCal API Key
                <HelpTip :lines="['用于判断美股当天是否休市，可选', '该服务自 2026-06-20 起需鉴权，未填写时休市检测失效', '免费申请：https://fincalapi.com/auth.html']"/>
              </template>
              <n-input type="password" show-password-on="click" placeholder="留空则美股休市检测不可用"
                       v-model:value="formValue.finCalApiKey" clearable/>
            </n-form-item-gi>

            <n-gi :span="24" style="text-align: right">
              <n-button size="small" @click="generateBasicConfigQR">基础配置二维码</n-button>
            </n-gi>

          </n-grid>
          <div class="basic-fit-bottom">
            <n-divider title-placement="left">社区账号</n-divider>
            <div class="basic-account-row">
            <div class="sponsor-code-box">
                <div class="sponsor-code-label">
                  <n-tag type="warning" size="small" :bordered="false" round>VIP</n-tag>
                  <span class="sponsor-code-label-text">赞助码</span>
                  <HelpTip :lines="['联系作者获取赞助码，激活 VIP 功能', '享受更多高级功能和优先支持']"/>
                </div>
                <div class="sponsor-code-field">
                  <n-input type="textarea" class="sponsor-code-input"
                           placeholder="填写后激活 VIP 高级功能"
                           :autosize="{ minRows: 3, maxRows: 4 }"
                           v-model:value="formValue.sponsorCode"/>
                  <n-button type="warning" strong class="sponsor-code-btn"
                            @click="CheckSponsorCode(formValue.sponsorCode).then((res) => {message.warning(res.msg)})">验证
                  </n-button>
                </div>
              </div>
            <div class="plaza-account-box">
                <div class="plaza-account-label">
                  <n-tag type="info" size="small" :bordered="false" round>账号</n-tag>
                  <span class="plaza-account-label-text">登录 / 注册</span>
                  <span class="plaza-account-label-sub">同步 VIP、分享与订阅提示词、技能</span>
                </div>
                <n-flex v-if="plazaToken" align="center" :size="10" style="flex-wrap: wrap">
                  <n-text strong style="font-size: 14px">{{ plazaUser?.nickname || plazaUser?.username || '已登录' }}</n-text>
                  <n-tag v-if="plazaUser?.vipLevel > 0" type="warning" size="small" :bordered="false" round>VIP{{ plazaUser.vipLevel }}</n-tag>
                  <n-text v-if="plazaUser?.email" depth="3" style="font-size: 12px">{{ plazaUser.email }}</n-text>
                  <n-button size="small" quaternary :loading="plazaUserLoading" @click="fetchPlazaUser">刷新</n-button>
                  <n-button size="small" type="error" ghost @click="handlePlazaLogout">退出登录</n-button>
                </n-flex>
                <n-flex v-else align="center" :size="10" style="flex-wrap: wrap">
                  <n-button type="primary" @click="openPlazaAuth('login')">登录</n-button>
                  <n-button @click="openPlazaAuth('register')">注册</n-button>
                  <n-text depth="3" style="font-size: 12px">注册需邮箱验证码，忘记密码可通过绑定邮箱找回</n-text>
                </n-flex>
                <n-form-item path="promptPlazaApiBase" :show-feedback="false" style="margin-top: 12px">
                  <template #label>
                    提示词广场地址
                    <HelpTip :lines="['可选不同域名，保存后生效', '选中地址不可用时自动回退备用域名']"/>
                  </template>
                  <n-select v-model:value="formValue.promptPlazaApiBase" :options="promptPlazaApiBaseOptions"/>
                </n-form-item>
              </div>
            </div>
          </div>
          </div>
        </n-tab-pane>

        <n-tab-pane name="notify" tab="消息通知" display-directive="show">
          <n-grid :cols="24" :x-gap="20" :y-gap="4" style="text-align: left">
            <n-gi :span="24">
              <n-divider title-placement="left">提醒开关</n-divider>
            </n-gi>
            <n-gi :span="24">
              <div class="basic-switches">
                <div class="basic-switch-row">
                  <span>钉钉推送</span>
                  <n-switch v-model:value="formValue.dingPush.enable"/>
                </div>
                <div class="basic-switch-row">
                  <span>飞书推送</span>
                  <n-switch v-model:value="formValue.feishuPush.enable"/>
                </div>
                <div class="basic-switch-row">
                  <span>本地推送</span>
                  <n-switch v-model:value="formValue.localPush.enable"/>
                </div>
                <div class="basic-switch-row">
                  <span>项目公告和通知</span>
                  <n-switch v-model:value="formValue.enableDanmu"/>
                </div>
                <div class="basic-switch-row">
                  <span>滚动快讯</span>
                  <n-switch v-model:value="formValue.enableNews"/>
                </div>
                <div class="basic-switch-row">
                  <span>市场资讯提醒</span>
                  <n-switch v-model:value="formValue.enablePushNews"/>
                </div>
                <div class="basic-switch-row">
                  <span>
                    通达信异动
                    <HelpTip :lines="['沪深 A 股盘中异动每 30 秒合并为软件内提醒', '每次展示前 8 条及总数', '首次读取只建立基线，不推送历史异动']"/>
                  </span>
                  <n-switch v-model:value="formValue.tdxUnusualNotify"/>
                </div>
                <div v-if="formValue.enablePushNews" class="basic-switch-row">
                  <span>只提醒红字或关注个股</span>
                  <n-switch v-model:value="formValue.enableOnlyPushRedNews"/>
                </div>
              </div>
            </n-gi>

            <template v-if="formValue.dingPush.enable">
              <n-gi :span="24">
                <n-divider title-placement="left">钉钉推送</n-divider>
              </n-gi>
              <n-form-item-gi :span="24" label="机器人接口地址" path="dingPush.dingRobot">
                <n-input-group>
                  <n-input placeholder="请输入钉钉机器人接口地址" v-model:value="formValue.dingPush.dingRobot"/>
                  <n-button type="primary" @click="sendTestNotice">发送测试</n-button>
                </n-input-group>
              </n-form-item-gi>
            </template>

            <template v-if="formValue.feishuPush.enable">
              <n-gi :span="24">
                <n-divider title-placement="left">飞书推送</n-divider>
              </n-gi>
              <n-form-item-gi :span="12" label="机器人 Webhook" path="feishuPush.feishuRobot">
                <n-input placeholder="https://open.feishu.cn/open-apis/bot/v2/hook/..."
                         v-model:value="formValue.feishuPush.feishuRobot"/>
              </n-form-item-gi>
              <n-form-item-gi :span="12" label="签名校验 Secret" path="feishuPush.feishuSecret">
                <n-input-group>
                  <n-input type="password" show-password-on="click"
                           placeholder="可选，留空则不签名"
                           v-model:value="formValue.feishuPush.feishuSecret"/>
                  <n-button type="primary" @click="sendFeishuTestNotice">发送测试</n-button>
                </n-input-group>
              </n-form-item-gi>
              <n-form-item-gi :span="12" path="feishuPush.atMode">
                <template #label>
                  推送 @ 对象
                  <HelpTip :lines="['all：@所有人（默认）', 'users：@指定成员，需填 open_id', 'none：不 @ 任何人', '群里未开放 @所有人或成员无效时，会自动去掉 @ 标记后重试']"/>
                </template>
                <n-select v-model:value="formValue.feishuPush.atMode"
                          :options="[
                            {label: '@所有人（默认）', value: 'all'},
                            {label: '@指定成员', value: 'users'},
                            {label: '不 @ 任何人', value: 'none'}
                          ]"/>
              </n-form-item-gi>
              <n-form-item-gi :span="12" v-if="formValue.feishuPush.atMode === 'users'"
                              label="被 @ 成员 open_id" path="feishuPush.atUsers">
                <n-input placeholder="ou_xxx，多个用逗号、空格或换行分隔"
                         v-model:value="formValue.feishuPush.atUsers"/>
              </n-form-item-gi>
            </template>

            <n-gi :span="24">
              <n-divider title-placement="left">飞书应用机器人</n-divider>
            </n-gi>
            <n-gi :span="24">
              <div class="basic-switches">
                <div class="basic-switch-row">
                  <span>
                    启用应用机器人
                    <HelpTip :lines="['通过长连接接收飞书用户消息，由 AI Agent 自动回复', '与上方自定义机器人推送完全独立']"/>
                  </span>
                  <n-switch v-model:value="formValue.feishuBot.enable"/>
                </div>
              </div>
            </n-gi>

            <template v-if="formValue.feishuBot.enable">
              <n-form-item-gi :span="12" label="App ID" path="feishuBot.appId">
                <n-input placeholder="飞书应用 App ID（cli_xxx）" v-model:value="formValue.feishuBot.appId"/>
              </n-form-item-gi>
              <n-form-item-gi :span="12" label="App Secret" path="feishuBot.appSecret">
                <n-input type="password" show-password-on="click"
                         placeholder="飞书应用 App Secret" v-model:value="formValue.feishuBot.appSecret"/>
              </n-form-item-gi>
              <n-form-item-gi :span="12" label="AI 配置" path="feishuBot.aiConfigId">
                <n-select v-model:value="formValue.feishuBot.aiConfigId"
                          :options="aiConfigOptions()"
                          filterable
                          placeholder="选择 AI 模型服务配置"/>
              </n-form-item-gi>
              <n-form-item-gi :span="12" label="系统提示词" path="feishuBot.sysPromptId">
                <n-select v-model:value="formValue.feishuBot.sysPromptId"
                          :options="promptTemplateOptions()"
                          filterable
                          placeholder="选择系统提示词模板（可选）"/>
              </n-form-item-gi>
              <n-form-item-gi :span="12" label="Agent 模式" path="feishuBot.agentMode">
                <n-select v-model:value="formValue.feishuBot.agentMode" :options="agentModeOptions()"/>
              </n-form-item-gi>
              <n-form-item-gi :span="12" path="feishuBot.replyMode">
                <template #label>
                  回答形式
                  <HelpTip :lines="['自动按内容长短和表格选择', '图片失败会自动降级为卡片']"/>
                </template>
                <n-select v-model:value="formValue.feishuBot.replyMode"
                          :options="[
                            {label: '智能自动（推荐）', value: 'auto'},
                            {label: '始终图片', value: 'image'},
                            {label: 'Markdown 卡片', value: 'card'}
                          ]"/>
              </n-form-item-gi>
              <n-form-item-gi :span="12" path="feishuBot.asrConfigId">
                <template #label>
                  语音识别模型
                  <HelpTip :lines="['不选则复用上方 AI 模型配置', '语音消息需 OpenAI 兼容转录模型（如 whisper-1）']"/>
                </template>
                <n-select v-model:value="formValue.feishuBot.asrConfigId"
                          :options="aiConfigOptions()"
                          clearable
                          placeholder="不选则复用 AI 模型配置"/>
              </n-form-item-gi>
              <n-gi :span="24">
                <div class="basic-switches">
                  <div class="basic-switch-row">
                    <span>响应 @所有人<HelpTip :lines="['默认关闭，仅显式 @机器人 才回复']"/></span>
                    <n-switch v-model:value="formValue.feishuBot.allowMentionAll"/>
                  </div>
                  <div class="basic-switch-row">
                    <span>启用工具调用<HelpTip :lines="['关闭后走单轮对话，不调用工具']"/></span>
                    <n-switch v-model:value="formValue.feishuBot.enableTools"/>
                  </div>
                  <div class="basic-switch-row">
                    <span>深度思考<HelpTip :lines="['推理模型启用后输出思考过程']"/></span>
                    <n-switch v-model:value="formValue.feishuBot.thinking"/>
                  </div>
                  <div class="basic-switch-row">
                    <span>多轮记忆<HelpTip :lines="['开启后携带最近一轮对话上下文']"/></span>
                    <n-switch v-model:value="formValue.feishuBot.memoryEnable"/>
                  </div>
                </div>
              </n-gi>
              <n-gi :span="24">
                <n-space align="center" style="margin: 8px 0 4px">
                  <n-button type="primary" @click="startFeishuBot">启动机器人</n-button>
                  <n-button type="warning" @click="stopFeishuBot">停止机器人</n-button>
                  <n-button @click="refreshFeishuBotStatus">查询状态</n-button>
                  <n-tag :type="formValue.feishuBot.status === 'running' ? 'success' : 'default'">
                    {{ formValue.feishuBot.status === 'running' ? '运行中' : '已停止' }}
                  </n-tag>
                </n-space>
              </n-gi>
              <n-gi :span="24">
                <n-collapse>
                  <n-collapse-item title="配置步骤" name="feishu-bot-help">
                    <div class="settings-note">
                      1. 在飞书开放平台创建企业自建应用，获取 App ID 和 App Secret<br>
                      2. 启用「机器人」能力，添加事件订阅 im.message.receive_v1<br>
                      3. 事件订阅页选择「使用长连接接收事件」（无需公网 IP）<br>
                      4. 应用需发布并通过审核；权限需添加「获取用户发给机器人的单聊消息」「获取群组中所有消息」或「获取用户在群组中@机器人的消息」，收发图片/语音还需「获取消息中的资源文件」<br>
                      5. 单聊直接回复；群聊需 @机器人才会回复；多轮对话记忆按 sessionID 自动隔离<br>
                      6. 图片需在 AI 模型服务配置中开启「支持视觉理解」；语音需选择 OpenAI 兼容转录模型（接口：/v1/audio/transcriptions）<br>
                      文档：https://open.feishu.cn/document/server-side-sdk/golang-sdk-guide/handle-events
                    </div>
                  </n-collapse-item>
                </n-collapse>
              </n-gi>
            </template>

            <n-gi :span="24" style="text-align: right">
              <n-button size="small" @click="generateNotifyConfigQR">消息通知二维码</n-button>
            </n-gi>
          </n-grid>
        </n-tab-pane>

        <n-tab-pane name="ai" tab="AI配置" display-directive="show">
          <n-grid :cols="24" :x-gap="20" :y-gap="4" style="text-align: left">
            <n-gi :span="24">
              <n-divider title-placement="left">诊股与采集</n-divider>
            </n-gi>
            <n-gi :span="24">
              <div class="basic-switches">
                <div class="basic-switch-row">
                  <span>AI 诊股</span>
                  <n-switch v-model:value="formValue.openAI.enable"/>
                </div>
                <div class="basic-switch-row">
                  <span>爬虫 HTTP 代理</span>
                  <n-switch v-model:value="formValue.httpProxyEnabled"/>
                </div>
              </div>
            </n-gi>
            <n-form-item-gi :span="8" v-if="formValue.openAI.enable" path="openAI.crawlTimeOut">
              <template #label>
                资讯采集超时
                <HelpTip :lines="['资讯采集超时时间，单位秒']"/>
              </template>
              <n-input-number :min="30" :step="1" v-model:value="formValue.openAI.crawlTimeOut" style="width: 100%">
                <template #suffix>秒</template>
              </n-input-number>
            </n-form-item-gi>
            <n-form-item-gi :span="8" v-if="formValue.openAI.enable" path="openAI.kDays">
              <template #label>
                日 K 线数据
                <HelpTip :lines="['天数越多消耗 tokens 越多']"/>
              </template>
              <n-input-number :min="30" :step="1" :max="60" v-model:value="formValue.openAI.kDays" style="width: 100%">
                <template #suffix>天</template>
              </n-input-number>
            </n-form-item-gi>
            <n-form-item-gi :span="12" v-if="formValue.httpProxyEnabled" label="代理地址" path="httpProxy">
              <n-input type="text" placeholder="爬虫 HTTP 代理地址" v-model:value="formValue.httpProxy" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="12" v-if="formValue.httpProxyEnabled" path="httpProxyMode">
              <template #label>
                代理作用范围
                <HelpTip :lines="['仅国外站点与数据：国内数据源保持直连（推荐）', '全局所有请求：全部请求走代理']"/>
              </template>
              <n-radio-group v-model:value="formValue.httpProxyMode" name="httpProxyMode">
                <n-radio value="overseas">仅国外站点与数据</n-radio>
                <n-radio value="global">全局所有请求</n-radio>
              </n-radio-group>
            </n-form-item-gi>

            <template v-if="formValue.openAI.enable">
              <n-gi :span="24">
                <n-divider title-placement="left">默认提示词</n-divider>
              </n-gi>
              <n-form-item-gi :span="12" label="默认系统提示词" path="openAI.prompt">
                <n-input v-model:value="formValue.openAI.prompt" type="textarea" :show-count="true"
                         placeholder="请输入系统提示词" :autosize="{ minRows: 4, maxRows: 8 }"/>
              </n-form-item-gi>
              <n-form-item-gi :span="12" label="默认个股分析提示词" path="openAI.questionTemplate">
                <n-input v-model:value="formValue.openAI.questionTemplate" type="textarea" :show-count="true"
                         placeholder="例如 {{stockName}}[{{stockCode}}]分析和总结"
                         :autosize="{ minRows: 4, maxRows: 8 }"/>
              </n-form-item-gi>
              <n-gi :span="24">
                <n-divider title-placement="left">模型服务</n-divider>
              </n-gi>
              <n-gi :span="24">
                <n-alert type="info" :bordered="false">
                  <n-space align="center">
                    <n-text>模型服务在独立页面管理（共 {{ formValue.openAI.aiConfigs?.length || 0 }} 个配置，可在管理页为单个配置生成二维码）</n-text>
                    <n-button type="primary" size="small" tag="a" @click="goAiConfigs">前往管理</n-button>
                  </n-space>
                </n-alert>
              </n-gi>
            </template>
          </n-grid>
        </n-tab-pane>

        <n-tab-pane v-if="!isCustomBuild" name="trade" tab="合约交易" display-directive="show">
          <n-grid :cols="24" :x-gap="20" :y-gap="4" style="text-align: left">
            <n-gi :span="24">
              <n-divider title-placement="left">合约代理</n-divider>
            </n-gi>
            <n-form-item-gi v-if="!isCustomBuild" :span="12" path="binanceProxy">
              <template #label>
                合约代理
                <HelpTip :lines="['币圈数据源专用，与「AI配置」页的爬虫代理完全独立', '覆盖币安合约、OKX、Bitget 及其公告、快讯接口', '配置后优先走代理，直连兜底；留空表示直连']"/>
              </template>
              <n-input type="text" placeholder="如 http://127.0.0.1:7890" v-model:value="formValue.binanceProxy" clearable/>
            </n-form-item-gi>

            <!-- 定制版本不含 OKX/合约相关功能，整块隐藏 -->
            <template v-if="!isCustomBuild">
            <n-gi :span="24">
              <n-divider title-placement="left">欧易密钥</n-divider>
            </n-gi>
            <n-form-item-gi :span="8" label="模拟盘 API Key" path="okxApiKey">
              <n-input type="password" show-password-on="click" placeholder="OKX 模拟交易环境创建的 API Key" v-model:value="formValue.okxApiKey" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" label="模拟盘 Secret Key" path="okxSecretKey">
              <n-input type="password" show-password-on="click" placeholder="模拟盘 Secret Key" v-model:value="formValue.okxSecretKey" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" label="模拟盘口令" path="okxPassphrase">
              <n-input type="password" show-password-on="click" placeholder="模拟盘密钥的「口令」（非备注名）" v-model:value="formValue.okxPassphrase" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" label="实盘 API Key" path="okxLiveApiKey">
              <n-input type="password" show-password-on="click" placeholder="OKX 真实环境创建的 API Key" v-model:value="formValue.okxLiveApiKey" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" label="实盘 Secret Key" path="okxLiveSecretKey">
              <n-input type="password" show-password-on="click" placeholder="实盘 Secret Key" v-model:value="formValue.okxLiveSecretKey" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" label="实盘口令" path="okxLivePassphrase">
              <n-input type="password" show-password-on="click" placeholder="实盘密钥的「口令」（非备注名）" v-model:value="formValue.okxLivePassphrase" clearable/>
            </n-form-item-gi>
            <n-gi :span="24">
              <n-divider title-placement="left">欧易开关</n-divider>
            </n-gi>
            <n-form-item-gi :span="8" path="okxEnableTrade">
              <template #label>OKX 交易<HelpTip :lines="['AI 助手交易权限总开关：开启后 AI 助手才可实际下单/撤单（如对话中说「用 OKX 市价买入 0.01 BTC」），关闭时仅可查询行情、持仓、账户等只读操作。', '「合约行情」页的 OKX「模拟盘 / 实盘」交易页签也受此开关控制：开启后才展示对应页签，关闭则隐藏。', '与下方「模拟盘/实盘自动下单」无关：信号自动交易只受各自开关控制，不受此开关限制。']"/></template>
              <n-switch v-model:value="formValue.okxEnableTrade"/>
              <n-text depth="3" style="margin-left: 12px; font-size: 12px;">
                开启后展示 OKX 交易页签，AI 助手可实际下单/撤单；关闭时隐藏页签、仅允许查询
              </n-text>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxSimulated">
              <template #label>交易环境（全局）<HelpTip :lines="['全局环境开关：决定 AI 助手交易（下单/撤单/查询持仓余额）等所有未显式指定环境的 OKX 请求走模拟盘还是实盘；开启（默认）= 模拟盘（模拟盘密钥 + x-simulated-trading:1 头），关闭 = 实盘（真实资金）。', '信号自动交易不受此开关限制：「模拟盘自动下单」「实盘自动下单」两个开关各自决定各自环境，双环境并行、各下各的单、各查各的持仓。', '切换到实盘前请确认已填写「实盘 API Key / Secret Key / 口令」并在 OKX 后台绑定 IP 白名单，否则实盘私有接口会报错。']"/></template>
              <n-radio-group v-model:value="formValue.okxSimulated" name="okxSimulated">
                <n-radio :value="true">模拟盘</n-radio>
                <n-radio :value="false">实盘</n-radio>
              </n-radio-group>
              <n-tag v-if="!formValue.okxSimulated" type="error" size="small" style="margin-left: 12px;">实盘 · 真实资金！</n-tag>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxSignalTradeEnable">
              <template #label>模拟盘自动下单<HelpTip :lines="['信号→自动交易链路：信号监控「OKX 模拟盘池」上报买卖点信号 → 命中加密代码（ok:/bn:/bt: 前缀）时按市价自动在 OKX 模拟盘下单，不动真实资金。', '防重复开仓四道闸：① 同一信号同一分钟去重；② 同向已有持仓不加仓；③ 止盈/止损平仓后同向冷却；④ 合约不可交易（51001）熔断 6 小时。', '下单结果落流水：success=已成交 / failed=失败(含原因) / skipped=正常跳过(如金额低于最小下单量)。']"/></template>
              <n-switch v-model:value="formValue.okxSignalTradeEnable"/>
              <n-text depth="3" style="margin-left: 12px; font-size: 12px;">
                加密买卖点信号自动在 OKX 模拟盘下单，不动真实资金
              </n-text>
            </n-form-item-gi>
            <n-gi :span="24">
              <n-divider title-placement="left">下单参数</n-divider>
            </n-gi>
            <n-gi :span="24">
              <n-space align="center" :size="8" style="flex-wrap: wrap; margin-bottom: 8px">
                <n-text depth="3" style="font-size: 12px;">参数模板</n-text>
                <n-select size="small" style="width: 320px" v-model:value="presetKey" :options="signalPresetOptions"/>
                <n-button size="small" type="primary" secondary @click="applySignalPreset(presetKey)">应用模板</n-button>
                <n-button size="small" tertiary @click="applySignalPreset('off')">关闭周期过滤</n-button>
              </n-space>
              <n-text v-if="curPreset" depth="3" style="font-size: 12px; line-height: 1.6; display: block; margin-bottom: 8px">
                {{ curPreset.desc }}
              </n-text>
            </n-gi>
            <n-form-item-gi :span="8" path="okxSignalTradeUSDT">
              <template #label>模拟盘每笔金额(USDT)<HelpTip :lines="['名义价值口径（不乘杠杆）：SWAP 按张数换算（张数 = 金额 ÷ 现价 ÷ 每张面值），SPOT 按基础币数量换算（数量 = 金额 ÷ 现价）；20x 杠杆下 SWAP 实际占用保证金 ≈ 名义 ÷ 20，杠杆只影响保证金占用、不影响仓位大小。', '金额低于该合约最小下单量时记 skipped 跳过、不视为失败（每合约半小时最多记一条流水）。', '仅「固定金额」模式生效；比例模式下此项禁用，按可用余额 × 仓位比例开仓。']"/></template>
              <n-input type="text" placeholder="模拟盘每笔信号投入金额（名义价值，不乘杠杆），默认 100" v-model:value="formValue.okxSignalTradeUSDT" :disabled="formValue.okxSignalTradeAmountMode === 'ratio'" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxSignalTradeInstType">
              <template #label>信号下单品种<HelpTip :lines="['永续合约 SWAP：按合约面值换算张数，支持杠杆与交易所侧附带止盈止损。', '币币现货 SPOT：按币种数量下单，无杠杆，最小下单量以交易所规则为准。']"/></template>
              <n-select v-model:value="formValue.okxSignalTradeInstType"
                        :options="[{label:'永续合约 SWAP',value:'SWAP'},{label:'币币现货 SPOT',value:'SPOT'}]"/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxSignalTradeLever">
              <template #label>信号下单杠杆<HelpTip :lines="['仅 SWAP 有效：下单前按环境（模拟盘/实盘）设置该合约杠杆（全仓模式），设置失败该笔拒绝下单；超过合约最大杠杆时自动收敛到上限。', '杠杆只影响保证金占用（保证金 = 名义 ÷ 杠杆），不影响仓位大小：数量始终按名义价值金额换算。', '留空 = 不显式设置、沿用账户当前杠杆；此时交易所侧附带止盈止损可能不下发，仅由软件侧监控兜底，建议显式设置。']"/></template>
              <n-select v-model:value="formValue.okxSignalTradeLever" :options="okxLeverOptions"/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxSignalTradeLive">
              <template #label>实盘自动下单<HelpTip :lines="['信号监控「OKX 实盘池」上报的买卖点信号自动在 OKX 实盘下单，动用真实资金，请充分评估风险后开启。', '与「模拟盘自动下单」相互独立：同一信号两个池都有时，两个环境各下一笔、各落一条流水。', '模拟盘与实盘是两个独立账户（密钥各自独立），反向平仓、止盈止损也按环境各查各的持仓。']"/></template>
              <n-switch v-model:value="formValue.okxSignalTradeLive">
                <template #checked>启用</template>
                <template #unchecked>暂停</template>
              </n-switch>
              <n-tag type="error" size="small" style="margin-left: 12px;">实盘 · 真实资金！</n-tag>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxAutoPoolEnable">
              <template #label>自动调池·模拟盘<HelpTip :lines="['趋势跟随链路：监控面板「趋势跟随」开启后，引擎定时全市场扫描 OKX 永续——达到入池门槛（默认 5/5 路趋势证据）自动加入模拟盘监控池；跌破出池线进入移除流程。', '趋势跟随绝不主动平仓：失趋势但仍有持仓的品种会暂留池中，由买卖点自动交易平仓后，下轮扫描自动移除。', '双重确认之一：本开关是全局总闸，面板「趋势跟随」还要单独开启，两者都开才生效。', '只自动处置 ok: 前缀品种；跨所品种（bn:/bt:）不会被自动调池。']"/></template>
              <n-switch v-model:value="formValue.okxAutoPoolEnable">
                <template #checked>启用</template>
                <template #unchecked>暂停</template>
              </n-switch>
              <n-text depth="3" style="margin-left: 12px; font-size: 12px;">趋势跟随自动调模拟盘池（总闸）</n-text>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxAutoPoolLive">
              <template #label>自动调池·实盘<HelpTip :lines="['与「自动调池·模拟盘」同一套机制，作用于实盘监控池：趋势跟随只调池不下单，实盘的买入/平仓仍由「实盘自动下单」的信号自动交易执行（真实资金风险在自动交易一侧）。', '失趋势但仍有实盘持仓的品种会暂留池中，待自动交易平仓后下轮扫描自动移除，趋势跟随绝不主动平仓。', '双重确认之一：本开关是全局总闸，实盘面板「趋势跟随」还要单独开启，两者都开才生效。', '建议先在模拟盘验证趋势跟随的出入池节奏，确认后再开实盘总闸。']"/></template>
              <n-switch v-model:value="formValue.okxAutoPoolLive">
                <template #checked>启用</template>
                <template #unchecked>暂停</template>
              </n-switch>
              <n-tag type="warning" size="small" style="margin-left: 12px;">实盘（下单由自动交易负责）</n-tag>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxSignalTradeLiveUSDT">
              <template #label>实盘每笔金额(USDT)<HelpTip :lines="['名义价值口径（不乘杠杆），与模拟盘金额完全独立，请按风险承受能力设置。', '比例模式下此项禁用：实盘按实盘账户可用余额 × 仓位比例开仓，模拟盘按模拟盘余额计算，互不干扰。', '金额低于合约最小下单量时记 skipped 跳过（每合约半小时最多记一条，不刷流水）。']"/></template>
              <n-space vertical :size="4" style="width: 100%">
                <n-input type="text" placeholder="实盘每笔信号投入金额（名义价值，不乘杠杆），默认 10" v-model:value="formValue.okxSignalTradeLiveUSDT" :disabled="formValue.okxSignalTradeAmountMode === 'ratio'" clearable/>
                <n-text type="error" depth="3" style="font-size: 12px;">
                  实盘金额独立于模拟盘，请按风险承受能力设置
                </n-text>
              </n-space>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxSignalTradeAmountMode">
              <template #label>下单金额模式<HelpTip :lines="['固定金额（默认）：每笔信号按上方固定金额开仓。', '按可用余额比例（仓位）：每笔按下单环境账户可用 USDT × 仓位比例作为名义价值开仓（不乘杠杆）；模拟盘/实盘共用该模式，各自按各自余额计算。', '比例模式下每笔金额随余额实时浮动：盈利后金额变大、亏损后变小；余额查询失败或为 0 时该笔落失败流水。']"/></template>
              <n-select v-model:value="formValue.okxSignalTradeAmountMode" :options="[{label:'固定金额',value:'fixed'},{label:'按可用余额比例（仓位）',value:'ratio'}]"/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxSignalTradeAmountRatio">
              <template #label>仓位比例<HelpTip :lines="['仅比例模式生效：每笔名义价值 = 下单环境账户可用 USDT × 该比例。', '0.25 = 1/4 仓、0.3333 = 1/3 仓、0.5 = 半仓、1 = 全仓；名义价值口径不随杠杆放大。', '注意：全仓 + 高杠杆下连续信号会快速叠加仓位（20x 下每笔保证金只占名义 1/20，余额几乎不消耗），建议配合「最大持仓数」与「最大保证金率」使用。']"/></template>
              <n-select v-model:value="formValue.okxSignalTradeAmountRatio" :options="okxAmountRatioOptions" :disabled="formValue.okxSignalTradeAmountMode !== 'ratio'"/>
            </n-form-item-gi>
            <n-gi :span="24">
              <n-divider title-placement="left">防爆仓</n-divider>
            </n-gi>
            <n-form-item-gi :span="8" path="okxRiskMaxPositions">
              <template #label>防爆仓·最大持仓数<HelpTip :lines="['当前环境账户非零持仓笔数 ≥ 上限时拒绝开新仓（平仓、止盈止损不受影响）。', '防止连续信号在几分钟内累加成超额仓位；默认 3，0 = 不限制。', '模拟盘与实盘各自计数、互不干扰。']"/></template>
              <n-space vertical :size="4" style="width: 100%">
                <n-input type="text" placeholder="默认 3；0=不限制" v-model:value="formValue.okxRiskMaxPositions" clearable/>
                <n-text depth="3" style="font-size: 12px;">
                  当前环境账户持仓笔数达到上限后拒绝开新仓（不影响的平仓），防止连续信号累加成超额仓位
                </n-text>
              </n-space>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxRiskMaxMarginRatio">
              <template #label>防爆仓·最大保证金率(%)<HelpTip :lines="['维持保证金合计 ÷ 总权益 ≥ 该阈值(%)时拒绝开新仓——这是距离强制平仓最直接的指标，越接近 100% 越危险。', '默认 30，0 = 不限制；建议配合止盈止损一起使用。', '模拟盘与实盘各自按各自账户计算。']"/></template>
              <n-space vertical :size="4" style="width: 100%">
                <n-input type="text" placeholder="默认 30；0=不限制" v-model:value="formValue.okxRiskMaxMarginRatio" clearable/>
                <n-text type="warning" depth="3" style="font-size: 12px;">
                  维持保证金÷总权益 ≥ 阈值时拒绝开新仓——这是距强平最直接的指标，建议配合止盈止损使用
                </n-text>
              </n-space>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxRiskReservedSlots">
              <template #label>防爆仓·高分预留槽位<HelpTip :lines="['接近满仓时（持仓占用 ≥ 最大持仓数 − 预留槽位），分数低于「高分门槛」的信号不再开新仓。', '最后几个槽位只留给高分信号：防止低分小仓把槽位占满后高分信号吃闭门羹（劣币驱逐良币）。', '默认 2，0 = 关闭预留（任何分数都能用满全部槽位）；预留 ≥ 最大持仓数时全部槽位只留给高分信号。']"/></template>
              <n-space vertical :size="4" style="width: 100%">
                <n-input type="text" placeholder="默认 2；0=关闭预留" v-model:value="formValue.okxRiskReservedSlots" clearable/>
                <n-text depth="3" style="font-size: 12px;">
                  接近满仓时最后几个槽位只留给高分信号，避免低分信号占满槽位后好信号进不来
                </n-text>
              </n-space>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxRiskHighScore">
              <template #label>防爆仓·高分门槛<HelpTip :lines="['「高分预留槽位」对应的信号分数门槛：接近满仓时只有共振路数 ≥ 该值的信号可占用预留槽位开新仓。', '分数 = 参与共振的指标路数（满分 15），默认 6；仅预留槽位生效时使用，非满仓区间不拦截。']"/></template>
              <n-space vertical :size="4" style="width: 100%">
                <n-input type="text" placeholder="默认 6" v-model:value="formValue.okxRiskHighScore" clearable/>
                <n-text depth="3" style="font-size: 12px;">
                  接近满仓区间内，只有分数 ≥ 该值的信号可占用预留槽位开新仓
                </n-text>
              </n-space>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxRiskSwapGap">
              <template #label>防爆仓·换仓分差门槛<HelpTip :lines="['满仓时高分信号可平掉在场「最弱浮亏仓」腾槽换入（截弱留强）。', '分差守门：新信号分数 − 被换出仓的入场分数 < 该值时不触发——边际优势必须付得起平仓+开仓双份手续费；无成功开仓记录的手动仓按 0 分算。', '默认 3；0=关闭满仓换仓（与截亏线任一为 0 均整体关闭）。']"/></template>
              <n-space vertical :size="4" style="width: 100%">
                <n-input type="text" placeholder="默认 3；0=关闭换仓" v-model:value="formValue.okxRiskSwapGap" clearable/>
                <n-text depth="3" style="font-size: 12px;">
                  新信号须比被换出仓的入场分高出该值才触发换仓，防止无优势换仓磨损手续费
                </n-text>
              </n-space>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxRiskSwapLossPct">
              <template #label>防爆仓·换仓截亏线(%)<HelpTip :lines="['满仓换仓只截亏：仅当最弱持仓浮动收益率（保证金口径）≤ −该值时才允许被平掉腾槽。', '所有持仓都在盈利/浅亏时不满仓换仓——不卖盈利仓追高；换出的仓会登记同向冷却并撤掉遗留条件单。', '默认 5；0=关闭满仓换仓。']"/></template>
              <n-space vertical :size="4" style="width: 100%">
                <n-input type="text" placeholder="默认 5；0=关闭换仓" v-model:value="formValue.okxRiskSwapLossPct" clearable/>
                <n-text depth="3" style="font-size: 12px;">
                  最弱持仓浮亏达到该线才可被高分信号换出，只截亏、不卖盈利仓
                </n-text>
              </n-space>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxRiskSwapMaxPerDay">
              <template #label>防爆仓·换仓日限额<HelpTip :lines="['满仓换仓的单日次数上限（模拟盘/实盘各自计数，东八区自然日，按换仓平仓流水统计）。', '防止震荡日反复「换出浮亏→新仓再亏→再换出」磨损手续费；换入的合约有 1 小时保护期，不会被连环换出。', '默认 2；0=不限制。']"/></template>
              <n-space vertical :size="4" style="width: 100%">
                <n-input type="text" placeholder="默认 2；0=不限制" v-model:value="formValue.okxRiskSwapMaxPerDay" clearable/>
                <n-text depth="3" style="font-size: 12px;">
                  每天最多换仓次数，超限后满仓只跳过不再拆仓
                </n-text>
              </n-space>
            </n-form-item-gi>
            <n-gi :span="24">
              <n-divider title-placement="left">信号过滤</n-divider>
            </n-gi>
            <n-form-item-gi :span="8" path="okxSignalTradeKlts">
              <template #label>交易周期过滤<HelpTip :lines="['只允许勾选周期的买卖点信号自动下单：监控池信号按 K 线周期（1m/5m/15m/30m/60m 等）分级，这里决定哪些周期有资格触发下单。', '建议只勾选「60分钟」：周期越短信号越密集、噪声越大，短线信号反复进出会让手续费快速吞噬本金。', '留空 = 不过滤，全部周期的信号都会下单（不推荐）。']"/></template>
              <n-select v-model:value="okxSignalTradeKltsSel" multiple :options="okxKltOptions" placeholder="留空=不过滤（全部周期都会下单）" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxSignalTradeMinScore">
              <template #label>最低信号分数<HelpTip :lines="['买卖点信号为多路指标共振产生（满分 15 分）：分数 = 参与共振的路数，路数越多信号越可靠。', '低于该分数的信号不自动下单；建议设 8~10 过滤低分噪声（15 路制 ≈ 53%~67%，相当于旧 10 路制 6~7 的严格度），留空 = 不限制（所有信号都下单）。', '注意：信号集扩路后满分变大，若此前设过 6~7，建议同步上调以免门槛变松；监控里选了「任一命中/全部命中」组合模式的信号不受该门槛限制。']"/></template>
              <n-input type="text" placeholder="如 8，留空=不限制" v-model:value="formValue.okxSignalTradeMinScore" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxSignalReverseMinScore">
              <template #label>反手分数门槛<HelpTip :lines="['反向信号平掉持仓后立刻反手开仓，是震荡市鞭打的主要来源：实盘反手新腿胜率仅 18%、78% 换向两头亏。', '该门槛要求反手开仓满足更高的共振路数：分数不够时只平仓、不反手开新仓；信号足够强才允许换向，普通开仓不受影响。', '留空 = 默认 6（与高分预留同档）；0 = 不限制反手。']"/></template>
              <n-input type="text" placeholder="留空=默认 6，0=不限制" v-model:value="formValue.okxSignalReverseMinScore" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxSignalTradeCooldownMin">
              <template #label>止盈止损冷却(分钟)<HelpTip :lines="['止盈/止损或反向平仓后，同合约同方向在该冷却时长内不再自动开仓，防止震荡行情中被反复止损。', '反向换向不受冷却影响（平多后仍可立即开空，但反手开仓须满足「反手分数门槛」）；默认 30 分钟，0 = 关闭冷却。']"/></template>
              <n-input type="text" placeholder="留空=默认 30 分钟" v-model:value="formValue.okxSignalTradeCooldownMin" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxSignalMinTpPct">
              <template #label>开单最低止盈(%)<HelpTip :lines="['开仓前按当前止盈止损配置估算本笔预期止盈收益率（保证金口径，与止盈线同口径），低于该值不开单。', '固定收益率模式 = 止盈收益率本身；波动率自适应 = 平均振幅 × 止盈倍数 × 生效杠杆（杠杆未知按 10x 估算）。', '低波动合约算出的止盈线过近，扣掉双边手续费后无利可图，可用此门槛过滤这类信号。', '止盈止损未开启或未配置止盈时无法估算、不拦截；留空 = 不限制。']"/></template>
              <n-input type="text" placeholder="如 5 表示预期止盈不足 +5% 不开单，留空=不限制" v-model:value="formValue.okxSignalMinTpPct" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxSignalMaxTpPct">
              <template #label>开单最大止盈(%)<HelpTip :lines="['与「开单最低止盈」同口径、同开仓门槛：预期止盈收益率高于该值不开单。', '波动率自适应模式下振幅过大意味着止损线同样过远、单笔最大回撤远超常规，可用于过滤极端行情/妖币合约。', '预期止盈恰好落在上下限之间才开单；止盈止损未开启或未配置止盈时无法估算、不拦截。留空 = 不限制。']"/></template>
              <n-input type="text" placeholder="如 50 表示预期止盈超过 +50% 不开单，留空=不限制" v-model:value="formValue.okxSignalMaxTpPct" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxSignalTradeDirMode">
              <template #label>开仓方向<HelpTip :lines="['多空都做：买入信号开多、卖出信号开空。', '只做多：仅执行买入信号开多；卖出信号只用于平掉多头持仓，不开空。', '只做空：仅执行卖出信号开空；买入信号只用于平掉空头持仓，不开多。']"/></template>
              <n-select v-model:value="formValue.okxSignalTradeDirMode"
                        :options="[{label:'多空都做',value:'both'},{label:'只做多（卖出信号仅平多）',value:'long'},{label:'只做空（买入信号仅平空）',value:'short'}]"/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxSignalTradeRegime">
              <template #label>顺大势门控（标的自身 1H）<HelpTip :lines="['按标的自身 1 小时线趋势过滤逆势单：多头趋势只开多、空头趋势只开空、多空过渡区不限制。', '用于减少下跌段中错误做多、上涨段中错误做空这类逆势亏损单。', '趋势判定基于标的自身 1H 均线体系，与其他标的无关。']"/></template>
              <n-switch v-model:value="formValue.okxSignalTradeRegime"/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxSignalTradeMassGate">
              <template #label>Mass Index 反转闸门（标的自身 1H）<HelpTip :lines="['按标的自身 1 小时线的 Mass Index(9,9,25) 判定：区间扩张「凸起」到回落确认的窗口内不开新仓，确认后 2 根内仍不开。', '进入线按该合约自身 MI 历史的 90% 分位自动取（钳制在 24~31），离开线低 0.5；波动特性不同的品种自动适配，历史不足时回退 27/26.5。', '该指标只说明区间扩张已衰竭、不指明方向，所以只拦开仓、不拦平仓（反向信号照常平掉持仓）。', '对应 K 线主图上的琥珀色竖带；取不到行情时按不拦截处理。默认关闭。']"/></template>
              <n-switch v-model:value="formValue.okxSignalTradeMassGate"/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxSignalTradeMaxPerDay">
              <template #label>单合约单日开仓上限<HelpTip :lines="['同一合约单个自然日（UTC+8）累计开仓笔数达到上限后，当日不再对该合约自动开仓。', '避免同一波行情被反复进出、手续费不断累积；短周期信号尤其需要限制。', '留空 = 不限制。']"/></template>
              <n-input type="text" placeholder="如 2，留空=不限制" v-model:value="formValue.okxSignalTradeMaxPerDay" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxSignalStockEnable">
              <template #label>股票信号下单<HelpTip :lines="['股票永续信号（名称带「美股/港股永续」标记）的独立开关，与加密货币信号互不影响。', '当前暂仅模拟盘语义：OKX 模拟盘未上架股票永续合约，实盘 xStocks 类产品可用。']"/></template>
              <n-switch v-model:value="formValue.okxSignalStockEnable"/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxSignalStockUSDT">
              <template #label>股票每笔金额(USDT)<HelpTip :lines="['股票永续信号每笔投入金额（名义价值口径）。', 'OKX 模拟盘未上架股票永续，实盘 xStocks 类产品可用；金额独立于加密信号设置。']"/></template>
              <n-space vertical :size="4" style="width: 100%">
                <n-input type="text" placeholder="股票信号每笔投入金额，默认 100" v-model:value="formValue.okxSignalStockUSDT" clearable/>
                <n-text depth="3" style="font-size: 12px;">
                  OKX 模拟盘未上架股票永续，实盘 xStocks 类产品可用
                </n-text>
              </n-space>
            </n-form-item-gi>
            <n-gi :span="24">
              <n-divider title-placement="left">止盈止损</n-divider>
            </n-gi>
            <n-form-item-gi :span="8" path="okxTpSlEnable">
              <template #label>止盈止损(持仓)<HelpTip :lines="['软件侧兜底监控：后台每 10 秒分别拉取模拟盘与实盘两个账户的全部持仓，任一持仓达到平仓线立即市价 reduceOnly 平仓（只减仓、不加仓）。', '与开仓时附带的交易所侧条件单（止盈止损触发价）互补：软件侧算的是账户收益率口径，交易所侧算的是价格口径，双方谁先到线谁先平，先触发的一侧平掉后软件会自动撤销另一侧的孤儿条件单。', '平仓失败自动指数退避重试（60s→2min→…封顶 30min）；强烈建议开启，关闭后仓位无自动兜底、风险敞口显著放大。']"/></template>
              <n-switch v-model:value="formValue.okxTpSlEnable"/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxTpSlMode">
              <template #label>平仓线模式<HelpTip :lines="['固定收益率：用 OKX 保证金收益率 uplRatio（含杠杆、多空同号）与固定百分比比较，所有合约共用同一组阈值。', '波动率自适应（推荐）：按各合约近 N 根参考周期 K 线的平均振幅（(high-low)/open）动态缩放平仓线，波动大的合约自动放宽、波动小的自动收紧，避免固定百分比对不同合约失配。', '两种模式的阈值参数两环境（模拟盘/实盘）共用。']"/></template>
              <n-select v-model:value="formValue.okxTpSlMode"
                        :options="[{label:'固定收益率(%)',value:'fixed'},{label:'波动率自适应',value:'vol'}]"/>
            </n-form-item-gi>
            <template v-if="formValue.okxTpSlMode==='fixed'">
              <n-form-item-gi key="okxTakeProfitPct" :span="8" path="okxTakeProfitPct">
                <template #label>止盈收益率(%)<HelpTip :lines="['保证金口径（含杠杆）：如 5 表示持仓浮盈达 +5% 平仓（20x 杠杆下约等于价格涨 0.25%）。', '多空同号：空头持仓按浮盈为正同样适用；0 或留空 = 不启用固定止盈。']"/></template>
                <n-input type="text" placeholder="如 5 表示 +5% 平仓；0/留空=不启用" v-model:value="formValue.okxTakeProfitPct" clearable/>
              </n-form-item-gi>
              <n-form-item-gi key="okxStopLossPct" :span="8" path="okxStopLossPct">
                <template #label>止损收益率(%)<HelpTip :lines="['保证金口径（含杠杆）：如 3 表示持仓浮亏达 -3% 平仓（20x 杠杆下约等于价格反向波动 0.15%）。', '注意高杠杆下固定止损百分比会非常贴近成本区，容易在正常波动中被扫出场；可改用「波动率自适应」模式。', '0 或留空 = 不启用固定止损（风险自负）。']"/></template>
                <n-input type="text" placeholder="如 3 表示 -3% 平仓；0/留空=不启用" v-model:value="formValue.okxStopLossPct" clearable/>
              </n-form-item-gi>
            </template>
            <template v-else>
              <n-form-item-gi key="okxTpSlVolKlt" :span="8" path="okxTpSlVolKlt">
                <template #label>波动率参考周期<HelpTip :lines="['取该周期的近 N 根 K 线计算平均振幅，作为平仓线缩放基准。', '实际生效不低于 15 分钟：5m 及更短周期振幅噪声大、阈值抖动剧烈且常得出过窄的止损线；1H 以上又过于迟钝，15m 是折中。', '默认 15m。']"/></template>
                <n-select v-model:value="formValue.okxTpSlVolKlt"
                          :options="[{label:'1 分钟',value:'1m'},{label:'5 分钟',value:'5m'},{label:'15 分钟',value:'15m'},{label:'30 分钟',value:'30m'},{label:'1 小时',value:'1H'},{label:'4 小时',value:'4H'},{label:'1 天',value:'1D'}]"/>
              </n-form-item-gi>
              <n-form-item-gi key="okxTpSlVolBars" :span="8" path="okxTpSlVolBars">
                <template #label>回看K线根数<HelpTip :lines="['参与平均振幅计算的参考周期 K 线根数，默认 20；实际按 N+1 根取数（含当前尚未收线的一根），振幅数据缓存 5 分钟。', '根数越多振幅越平滑、平仓线越稳定，过少则阈值抖动、平仓线忽宽忽窄。']"/></template>
                <n-input type="text" placeholder="默认 20" v-model:value="formValue.okxTpSlVolBars" clearable/>
              </n-form-item-gi>
              <n-form-item-gi key="okxTpSlTpMult" :span="8" path="okxTpSlTpMult">
                <template #label>止盈倍数<HelpTip :lines="['止盈线 = 平均振幅 × 止盈倍数（价格口径；账户口径阈值 = 该值 × 持仓杠杆）。', '不使用移动止盈：回测里从浮盈峰值回吐一半离场，会把少数拿得久的盈利单提前砍掉，胜率变高、总收益变差。', '填 0 = 关闭固定止盈，只保留止损。']"/></template>
                <n-input type="text" placeholder="默认 1.5；填 0 = 关闭固定止盈" v-model:value="formValue.okxTpSlTpMult" clearable/>
              </n-form-item-gi>
              <n-form-item-gi key="okxTpSlSlMult" :span="8" path="okxTpSlSlMult">
                <template #label>止损倍数<HelpTip :lines="['止损线 = 平均振幅 × 止损倍数（价格口径；账户口径 = 该值 × 杠杆）。', '倍数越小止损线越窄、越容易被盘中噪声扫出场：实测 5m×20 根得出的止损线常落进手续费+滑点成本区，导致止损笔数远超止盈。建议放大到 ≥8 倍平均振幅，给波动留足空间。', '账户口径下限 10%：价格止损线最低 = 10% ÷ 持仓实际杠杆，保证不同杠杆下账户最大亏损一致（10x → 价格 1%、1x → 价格 10%）。']"/></template>
                <n-input type="text" placeholder="默认 1；建议 ≥8（约 8 倍平均振幅）" v-model:value="formValue.okxTpSlSlMult" clearable/>
              </n-form-item-gi>
            </template>
            <n-gi :span="24">
              <n-collapse>
                <n-collapse-item title="欧易配置说明" name="okx-help">
              <div class="settings-note">
                  1. 在 OKX「交易所-API」创建 API 密钥，权限勾选「读取」与「交易」，并将本机出口 IP 加入白名单（IP 不在白名单时私有接口会报错）<br>
                  2. Passphrase 为创建密钥时自行设置的「口令」，不是密钥备注名<br>
                  3. 支持 SPOT 现货与 SWAP 永续合约，AI 助手中说「查一下我的 OKX 持仓」「用 OKX 市价买入 0.01 BTC」即可调用<br>
                  4. 模拟盘与实盘的 API 密钥是两套：模拟盘密钥在 OKX「模拟交易」环境单独创建；
                     实盘密钥在正式环境创建并绑定 IP 白名单。AI 助手交易等未显式指定环境的 OKX 请求
                     由「交易环境（全局）」开关决定走模拟盘还是实盘；手动交易环境由「合约行情」页的
                     「模拟盘 / 实盘」双页签显式决定（各自固定用对应密钥，互不影响），
                     信号自动交易由「模拟盘自动下单 / 实盘自动下单」两个独立开关控制<br>
                  5. 「模拟盘自动下单」与「实盘自动下单」相互独立，可同时启用或各自暂停；
                     监控池也按环境分成两套（信号监控页签「OKX 模拟盘池 / 实盘池」，
                     交易面板「模拟盘 / 实盘」页签各自编辑对应池）：
                     模拟盘池的信号只在模拟盘下单、实盘池只在实盘下单（真实资金，请谨慎！）；
                     同一加密买卖点信号（buysell 族，ok:/bn:/bt: 代码）放入两池时两个环境各下一笔（金额各自独立）；
                     成交记录见信号监控面板「自动交易」记录，并按环境（模拟盘/实盘）标注；
                     「股票信号下单」为股票永续信号（Name 带美股/港股永续标记）的独立开关与金额，暂仅模拟盘<br>
                  6. 「止盈止损(持仓)」：固定模式按保证金收益率 uplRatio（含杠杆）与固定百分比比较；
                     波动率自适应模式按各合约近 N 根参考周期 K 线的平均振幅动态计算平仓线
                     （止盈线=振幅×止盈倍数、止损线=振幅×止损倍数，均以账户口径=价格口径收益×实际杠杆比较；
                     止损下限恒为账户 10%，价格止损线=10%÷实际杠杆，不同杠杆下账户最大亏损一致），
                     不使用移动止盈，避免把少数大盈利单提前砍掉；
                     手动开仓与信号自动开的仓都会被监控（模拟盘与实盘两个账户独立检查）；
                     平仓事件记录在应用日志（关键词「止盈止损·模拟盘 / 止盈止损·实盘」）
              </div>
                </n-collapse-item>
              </n-collapse>
            </n-gi>
            </template><!-- /定制版隐藏 OKX 交易设置 -->

            <!-- 币安（Binance USDT-M 合约）交易 API：模拟盘走 testnet，密钥与实盘完全独立；定制版同样隐藏 -->
            <template v-if="!isCustomBuild">
            <n-gi :span="24">
              <n-divider title-placement="left">币安密钥</n-divider>
            </n-gi>
            <n-form-item-gi :span="12" label="模拟盘 API Key" path="binanceTestApiKey">
              <n-input type="password" show-password-on="click" placeholder="币安测试网 testnet.binancefuture.com 申请的 API Key" v-model:value="formValue.binanceTestApiKey" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="12" label="模拟盘 Secret Key" path="binanceTestSecretKey">
              <n-input type="password" show-password-on="click" placeholder="币安测试网申请的 Secret Key" v-model:value="formValue.binanceTestSecretKey" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="12" label="实盘 API Key" path="binanceApiKey">
              <n-input type="password" show-password-on="click" placeholder="币安主网（fapi.binance.com）创建的 API Key，需开通合约交易权限" v-model:value="formValue.binanceApiKey" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="12" label="实盘 Secret Key" path="binanceSecretKey">
              <n-input type="password" show-password-on="click" placeholder="币安主网创建的 Secret Key" v-model:value="formValue.binanceSecretKey" clearable/>
            </n-form-item-gi>
            <n-gi :span="24">
              <div class="basic-switches">
                <div class="basic-switch-row">
                  <span>
                    币安交易
                    <HelpTip :lines="['开启后展示币安交易页签，AI 助手可实际下单/撤单', '关闭时隐藏页签，仅允许查询', '「合约行情」页的币安模拟盘/实盘页签也受此开关控制']"/>
                  </span>
                  <n-switch v-model:value="formValue.binanceEnableTrade"/>
                </div>
              </div>
            </n-gi>
            <n-gi :span="24">
              <n-divider title-placement="left">币安自动策略</n-divider>
            </n-gi>
            <n-form-item-gi :span="8" path="binanceSignalTradeEnable">
              <template #label>模拟盘自动下单<HelpTip :lines="['信号监控「币安模拟盘池」里的 bn: 买卖点，按市价在币安测试网下单，不动真实资金。', '股池、周期、灵敏度和指标组合在该页签的「检测参数」里单独设置，与 OKX 池无关。', '与「币安交易」总开关无关：自动交易只看本开关。', 'ok:/bt: 代码不会在币安下单。']"/></template>
              <n-switch v-model:value="formValue.binanceSignalTradeEnable"/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="binanceSignalTradeUSDT">
              <template #label>模拟盘每笔金额<HelpTip :lines="['名义价值（USDT），不乘杠杆。', '比例模式下禁用，按测试网可用 USDT × 仓位比例计算。']"/></template>
              <n-input type="text" placeholder="默认 100" v-model:value="formValue.binanceSignalTradeUSDT" :disabled="formValue.binanceSignalTradeAmountMode === 'ratio'" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="binanceSignalTradeLive">
              <template #label>实盘自动下单<HelpTip :lines="['信号监控「币安实盘池」里的 bn: 买卖点在币安主网下单，动用真实资金。', '股池和买卖点策略与模拟盘池分开保存。', '与模拟盘开关相互独立，同一合约两池都有时各下一笔。']"/></template>
              <n-switch v-model:value="formValue.binanceSignalTradeLive"/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="binanceSignalTradeLiveUSDT">
              <template #label>实盘每笔金额<HelpTip :lines="['主网每笔名义价值（USDT），默认 10。', '比例模式下按主网可用 USDT 计算。']"/></template>
              <n-input type="text" placeholder="默认 10" v-model:value="formValue.binanceSignalTradeLiveUSDT" :disabled="formValue.binanceSignalTradeAmountMode === 'ratio'" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="binanceSignalTradeAmountMode">
              <template #label>金额模式</template>
              <n-select v-model:value="formValue.binanceSignalTradeAmountMode" :options="[{label:'固定金额',value:'fixed'},{label:'按可用余额比例',value:'ratio'}]"/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="binanceSignalTradeAmountRatio">
              <template #label>仓位比例</template>
              <n-select v-model:value="formValue.binanceSignalTradeAmountRatio" :options="okxAmountRatioOptions" :disabled="formValue.binanceSignalTradeAmountMode !== 'ratio'"/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="binanceSignalTradeLever">
              <template #label>杠杆<HelpTip :lines="['下单前设置该合约杠杆。超过合约上限时自动收到上限。', '留空 = 沿用账户当前杠杆。设置失败则本笔不下单。']"/></template>
              <n-select v-model:value="formValue.binanceSignalTradeLever" :options="okxLeverOptions"/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="binanceSignalTradeKlts">
              <template #label>交易周期过滤</template>
              <n-select v-model:value="binanceSignalTradeKltsSel" multiple :options="okxKltOptions" placeholder="留空=全部周期" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="binanceSignalTradeMinScore">
              <template #label>最低信号分数<HelpTip :lines="['共振路数低于该值不下单。', 'any/all 组合模式不拦截。留空=不限制。']"/></template>
              <n-input type="text" placeholder="如 8，留空=不限制" v-model:value="formValue.binanceSignalTradeMinScore" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="binanceSignalReverseMinScore">
              <template #label>反手分数门槛<HelpTip :lines="['刚平掉反向仓后，分数不够则只平不开。', '留空=默认 6；填 0=不限制。']"/></template>
              <n-input type="text" placeholder="留空=6，0=不限制" v-model:value="formValue.binanceSignalReverseMinScore" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="binanceSignalTradeCooldownMin">
              <template #label>平仓冷却(分钟)<HelpTip :lines="['止盈、止损或反向平仓后，同合约同方向在冷却期内不再开仓。', '留空=30 分钟；填 0=关闭。']"/></template>
              <n-input type="text" placeholder="留空=30" v-model:value="formValue.binanceSignalTradeCooldownMin" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="binanceSignalTradeDirMode">
              <template #label>开仓方向</template>
              <n-select v-model:value="formValue.binanceSignalTradeDirMode" :options="[{label:'多空都做',value:'both'},{label:'只做多',value:'long'},{label:'只做空',value:'short'}]"/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="binanceSignalTradeRegime">
              <template #label>顺大势<HelpTip :lines="['按该合约自身 1 小时 EMA50/EMA200 过滤。', '多头趋势只开多，空头趋势只开空。平仓不受限。']"/></template>
              <n-switch v-model:value="formValue.binanceSignalTradeRegime"/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="binanceSignalTradeMaxPerDay">
              <template #label>单日开仓上限</template>
              <n-input type="text" placeholder="留空=不限制" v-model:value="formValue.binanceSignalTradeMaxPerDay" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="binanceSignalMinTpPct">
              <template #label>最低止盈(%)</template>
              <n-input type="text" placeholder="预期止盈低于该值不开仓" v-model:value="formValue.binanceSignalMinTpPct" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="binanceSignalMaxTpPct">
              <template #label>最高止盈(%)</template>
              <n-input type="text" placeholder="预期止盈高于该值不开仓" v-model:value="formValue.binanceSignalMaxTpPct" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="6" path="binanceRiskMaxPositions">
              <template #label>最大持仓数<HelpTip :lines="['非零持仓达到该数量后不再开新仓。', '留空=默认 3；填 0=不限制。']"/></template>
              <n-input type="text" placeholder="默认 3" v-model:value="formValue.binanceRiskMaxPositions" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="6" path="binanceRiskMaxMarginRatio">
              <template #label>最大保证金率(%)</template>
              <n-input type="text" placeholder="默认 30" v-model:value="formValue.binanceRiskMaxMarginRatio" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="6" path="binanceRiskReservedSlots">
              <template #label>高分预留槽位</template>
              <n-input type="text" placeholder="默认 2" v-model:value="formValue.binanceRiskReservedSlots" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="6" path="binanceRiskHighScore">
              <template #label>高分门槛</template>
              <n-input type="text" placeholder="默认 6" v-model:value="formValue.binanceRiskHighScore" clearable/>
            </n-form-item-gi>
            <n-gi :span="24">
              <n-divider title-placement="left">币安止盈止损</n-divider>
            </n-gi>
            <n-form-item-gi :span="8" path="binanceTpSlEnable">
              <template #label>止盈止损(持仓)<HelpTip :lines="['每 10 秒检查测试网与主网持仓。', '收益按账户口径：价格收益率 × 杠杆。', '开仓时会附带交易所条件单；软件侧到线后市价平仓。']"/></template>
              <n-switch v-model:value="formValue.binanceTpSlEnable"/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="binanceTpSlMode">
              <template #label>平仓线模式</template>
              <n-select v-model:value="formValue.binanceTpSlMode" :options="[{label:'固定收益率(%)',value:'fixed'},{label:'波动率自适应',value:'vol'}]"/>
            </n-form-item-gi>
            <template v-if="formValue.binanceTpSlMode==='fixed'">
              <n-form-item-gi :span="8" path="binanceTakeProfitPct">
                <template #label>止盈收益率(%)</template>
                <n-input type="text" placeholder="如 5 表示账户浮盈 +5%" v-model:value="formValue.binanceTakeProfitPct" clearable/>
              </n-form-item-gi>
              <n-form-item-gi :span="8" path="binanceStopLossPct">
                <template #label>止损收益率(%)</template>
                <n-input type="text" placeholder="如 3 表示账户浮亏 -3%" v-model:value="formValue.binanceStopLossPct" clearable/>
              </n-form-item-gi>
            </template>
            <template v-else>
              <n-form-item-gi :span="8" path="binanceTpSlVolKlt">
                <template #label>波动率参考周期</template>
                <n-select v-model:value="formValue.binanceTpSlVolKlt" :options="[{label:'15 分钟',value:'15m'},{label:'30 分钟',value:'30m'},{label:'1 小时',value:'1H'},{label:'4 小时',value:'4H'},{label:'1 天',value:'1D'}]"/>
              </n-form-item-gi>
              <n-form-item-gi :span="8" path="binanceTpSlVolBars">
                <template #label>回看K线根数</template>
                <n-input type="text" placeholder="默认 20" v-model:value="formValue.binanceTpSlVolBars" clearable/>
              </n-form-item-gi>
              <n-form-item-gi :span="8" path="binanceTpSlTpMult">
                <template #label>止盈倍数</template>
                <n-input type="text" placeholder="默认 1.5" v-model:value="formValue.binanceTpSlTpMult" clearable/>
              </n-form-item-gi>
              <n-form-item-gi :span="8" path="binanceTpSlSlMult">
                <template #label>止损倍数</template>
                <n-input type="text" placeholder="默认 1" v-model:value="formValue.binanceTpSlSlMult" clearable/>
              </n-form-item-gi>
            </template>
            <n-gi :span="24">
              <n-collapse>
                <n-collapse-item title="币安配置说明" name="binance-help">
              <div class="settings-note">
                  1. 在币安「API 管理」创建 API Key，权限勾选「读取」与「合约交易」（启用期货），建议绑定本机出口 IP 白名单<br>
                  2. 模拟盘走币安测试网 testnet.binancefuture.com：需在测试网单独注册并申请 API Key（与主网密钥完全不通用），
                     测试网通过 GitHub 登录即可申请，自带模拟资金<br>
                  3. 手动交易环境由「合约行情」页的「币安模拟盘 / 币安实盘」双页签显式决定（各自固定用对应密钥，互不影响）；
                     AI 助手中说「查一下我的币安持仓」「用币安市价买入 0.01 BTC」即可调用（env 参数指定环境）<br>
                  4. 数量单位为基础币数量（BTCUSDT 的 0.01 即 0.01 BTC）；止盈止损随下单附带（触发后市价全平），
                     持仓模式（单向/双向）自动适配，双向持仓账户开仓需指定 LONG/SHORT<br>
                  5. 国内网络无法直连币安时，请配置本页「合约代理」（与 OKX/Bitget 共用同一代理设置）<br>
                  6. 股池和买卖点策略在信号监控的「币安模拟盘池 / 币安实盘池」里单独设置（周期、灵敏度、指标组合各自保存）。
                     本页只负责下单金额、过滤和止盈止损。「模拟盘自动下单 / 实盘自动下单」只处理对应池里的 bn: 合约：同一分钟去重、同向不加仓、反向先平再开、平仓后同向冷却。
                     打开币安页签即可查看成交流水。修改后要点保存才生效
              </div>
                </n-collapse-item>
              </n-collapse>
            </n-gi>
            </template><!-- /定制版隐藏币安交易设置 -->
          </n-grid>
        </n-tab-pane>

        <n-tab-pane name="localapi" tab="本地接口" display-directive="show">
        <!-- 开关即时生效，不参与底部「保存设置」 -->
          <n-grid :cols="24" :x-gap="20" :y-gap="8" style="text-align: left">
            <n-gi :span="24">
              <p class="settings-note">
                在 127.0.0.1 上提供 REST 与 MCP，供本机程序调用与桌面端 AI 相同的工具。服务只监听回环地址，不会暴露到局域网。
              </p>
            </n-gi>
            <n-gi v-if="localApi?.envLocked" :span="24">
              <n-alert type="warning" :bordered="false">
                {{ localApi.envLockedReason }}，设置页的开关不再生效；请调整环境变量后重启应用。
              </n-alert>
            </n-gi>
            <n-gi v-if="localApi?.lastError" :span="24">
              <n-alert type="error" :bordered="false" title="上次启动失败">
                {{ localApi.lastError }}
              </n-alert>
            </n-gi>
            <n-gi :span="24">
              <n-divider title-placement="left">服务</n-divider>
            </n-gi>
            <n-gi :span="24">
              <div class="basic-switches">
                <div class="basic-switch-row">
                  <span>
                    服务状态
                    <n-tag :type="localApi?.running ? 'success' : 'default'" size="small" :bordered="false" style="margin-left: 8px">
                      {{ localApi?.running ? '运行中' : '已停止' }}
                    </n-tag>
                    <n-text v-if="localApi?.running && localApi?.uptime" depth="3" style="font-size: 12px; margin-left: 8px">
                      {{ localApi.uptime }}
                    </n-text>
                  </span>
                  <n-button size="small" :loading="localApiLoading" @click="loadLocalApiStatus">刷新</n-button>
                </div>
                <div class="basic-switch-row">
                  <span>启用本地接口</span>
                  <n-switch :value="!!localApi?.enabled"
                            :disabled="localApiSaving || localApiLoading || !!localApi?.envLocked"
                            @update:value="toggleLocalApi"/>
                </div>
                <div class="basic-switch-row">
                  <span>
                    允许写入
                    <n-tag v-if="localApi?.writeEnabled" type="warning" size="small" :bordered="false" style="margin-left: 8px">已开启</n-tag>
                  </span>
                  <n-switch :value="!!localApi?.writeEnabled"
                            :disabled="localApiSaving || localApiLoading || !!localApi?.envLocked"
                            @update:value="toggleLocalApiWrite"/>
                </div>
              </div>
            </n-gi>

            <n-gi :span="24">
              <n-divider title-placement="left">连接信息</n-divider>
            </n-gi>
              <n-form-item-gi :span="12" label="REST 地址">
                <n-input :value="localApi?.baseUrl || ''" readonly placeholder="服务未运行">
                  <template #suffix>
                    <n-button text size="tiny" :disabled="!localApi?.baseUrl"
                              @click="copyLocalApiText(localApi?.baseUrl, 'REST 地址')">复制
                    </n-button>
                  </template>
                </n-input>
              </n-form-item-gi>
              <n-form-item-gi :span="12" label="MCP 地址">
                <n-input :value="localApi?.mcpUrl || ''" readonly placeholder="服务未运行">
                  <template #suffix>
                    <n-button text size="tiny" :disabled="!localApi?.mcpUrl"
                              @click="copyLocalApiText(localApi?.mcpUrl, 'MCP 地址')">复制
                    </n-button>
                  </template>
                </n-input>
              </n-form-item-gi>
              <n-form-item-gi :span="18" label="访问 token">
                <n-input :value="tokenVisible ? (localApi?.token || '') : tokenMasked" readonly placeholder="服务未运行">
                  <template #suffix>
                    <n-space :size="4">
                      <n-button text size="tiny" :disabled="!localApi?.token"
                                @click="tokenVisible = !tokenVisible">{{ tokenVisible ? '隐藏' : '显示' }}
                      </n-button>
                      <n-button text size="tiny" :disabled="!localApi?.token"
                                @click="copyLocalApiText(localApi?.token, 'token')">复制
                      </n-button>
                    </n-space>
                  </template>
                </n-input>
              </n-form-item-gi>
              <n-form-item-gi :span="6" label=" ">
                <n-button size="small" type="warning" secondary :disabled="!localApi?.running"
                          @click="regenerateLocalApiToken">重置 token
                </n-button>
              </n-form-item-gi>

            <n-gi :span="24">
              <n-divider title-placement="left">业务域</n-divider>
            </n-gi>
            <n-gi :span="24">
              <n-space align="center" :size="8" style="flex-wrap: wrap; margin-bottom: 8px">
                <n-text depth="3" style="font-size: 12px">
                  关掉的域不会出现在工具列表里，直接调用返回 403；改动即时生效。
                </n-text>
                <n-button text size="tiny" :disabled="localApiDomainClosing || localApiLoading || !localApi?.running"
                          @click="setLocalApiDomainPreset('all')">全部启用
                </n-button>
                <n-button text size="tiny" :disabled="localApiDomainClosing || localApiLoading || !localApi?.running"
                          @click="setLocalApiDomainPreset('lean')">精简订阅
                </n-button>
              </n-space>
              <div class="basic-domains">
                <div v-for="d in localApiDomains" :key="d.key" class="basic-domain">
                  <n-checkbox :checked="!!d.enabled"
                              :disabled="localApiDomainClosing || localApiLoading || !localApi?.running"
                              @update:checked="v => toggleLocalApiDomain(d.key, v)">
                    <n-text style="font-size: 13px">{{ d.name }}</n-text>
                    <n-text depth="3" style="font-size: 11px; margin-left: 6px">
                      {{ d.enabledToolCount }}/{{ d.toolCount }}
                    </n-text>
                  </n-checkbox>
                  <div class="settings-note">{{ d.desc }}</div>
                </div>
              </div>
              <p class="settings-note">
                数字是「当前可用 / 该域工具总数」。写权限或高危开关关闭时可用数会小于总数，那是权限在生效。关掉的域即使重新开写权限也不会出现。
              </p>
            </n-gi>

            <n-gi :span="24">
            <n-collapse>
              <n-collapse-item :title="`只读工具（${localApiReadTools.length}）`" name="read">
                <n-space :size="6">
                  <n-tag v-for="t in localApiReadTools" :key="t.name" size="small" :bordered="false"
                         :title="t.description">
                    {{ t.title }}
                  </n-tag>
                </n-space>
              </n-collapse-item>
              <n-collapse-item :title="`写入工具（${localApiWriteTools.length}）`" name="write">
                <n-space :size="6">
                  <n-tag v-for="t in localApiWriteTools" :key="t.name" size="small" :bordered="false"
                         :type="t.enabled ? 'warning' : 'default'" :title="t.description">
                    {{ t.title }}
                  </n-tag>
                </n-space>
                <n-text depth="3" style="font-size: 12px; display: block; margin-top: 8px">
                  开启写权限后，这些工具才会出现在 MCP 客户端的 tools/list 里；关闭时客户端看不到它们。
                </n-text>
              </n-collapse-item>
              <n-collapse-item :title="`高危工具（${localApiDangerTools.length}，默认不开放）`" name="danger">
                <n-space :size="6">
                  <n-tag v-for="t in localApiDangerTools" :key="t.name" size="small" :bordered="false"
                         :type="t.enabled ? 'error' : 'default'" :title="t.riskNote || t.description">
                    {{ t.title }}
                  </n-tag>
                </n-space>
                <n-text depth="3" style="font-size: 12px; display: block; margin-top: 8px">
                  涉及真实资金下单、本地文件写入与 MCP 服务配置变更，没有设置页开关：
                  需要设置环境变量 <n-text code>{{ localApi?.dangerToggle || 'GO_STOCK_LOCAL_API_DANGEROUS=1' }}</n-text> 后重启应用才会暴露。
                  {{ localApi?.dangerEnabled ? '当前已开放，请确认只有可信程序持有 token。' : '当前未开放。' }}
                </n-text>
              </n-collapse-item>
            </n-collapse>
            </n-gi>
            <n-gi :span="24">
              <p class="settings-note">
                配置文件：{{ localApi?.configPath || '-' }}<br>
                状态文件（含 token，权限 0600）：{{ localApi?.statePath || '-' }}
              </p>
            </n-gi>
          </n-grid>
        </n-tab-pane>
      </n-tabs>
      <div class="settings-savebar">
        <n-button type="primary" strong @click="saveConfig">保存设置</n-button>
        <n-button type="info" @click="exportConfig">导出配置</n-button>
        <n-button type="error" @click="importConfig">导入配置</n-button>
      </div>
    </n-form>
  </n-flex>

  <n-modal v-model:show="showManagePromptsModal" closable :mask-closable="false">
    <n-card style="width: 800px; height: 600px; text-align: left" :bordered="false"
            :title="(formPrompt.ID > 0 ? '修改' : '添加') + '提示词'" size="huge" role="dialog" aria-modal="true">
      <n-form ref="formPromptRef" :label-placement="'left'" :label-align="'left'">
        <n-form-item label="名称">
          <n-input v-model:value="formPrompt.Name" placeholder="请输入提示词名称"/>
        </n-form-item>
        <n-form-item label="类型">
          <n-select v-model:value="formPrompt.Type" :options="promptTypeOptions" placeholder="请选择提示词类型"/>
        </n-form-item>
        <n-form-item label="内容">
          <n-input v-model:value="formPrompt.Content" type="textarea" :show-count="true" placeholder="请输入prompt"
                   :autosize="{ minRows: 12, maxRows: 12, }"/>
        </n-form-item>
      </n-form>
      <template #footer>
        <n-flex justify="end">
          <n-button type="primary" @click="savePrompt">保存</n-button>
          <n-button type="warning" @click="showManagePromptsModal = false">取消</n-button>
        </n-flex>
      </template>
    </n-card>
  </n-modal>

  <!-- 登录/注册/忘记密码：与「提示词广场」共用同一组件与账号 -->
  <PlazaAuthModal
    v-model:show="plazaAuth.show"
    v-model:tab="plazaAuth.tab"
    :api-base="formValue.promptPlazaApiBase"
    @logged-in="onPlazaLoggedIn"
  />

  <!-- 配置二维码：移动端扫码读取配置 JSON（含 apiKey/赞助码等敏感信息） -->
  <n-modal v-model:show="configQR.show" preset="card" :title="configQR.title" style="width: 480px">
    <n-alert type="warning" :bordered="false" style="margin-bottom: 12px">
      二维码内容为配置 JSON 明文（含 apiKey、赞助码等敏感信息），请勿在不可信场合展示；扫描后请及时关闭。
    </n-alert>
    <div style="display: flex; justify-content: center; padding-bottom: 12px">
      <img :src="configQR.img" alt="配置二维码" style="width: 360px; height: 360px"/>
    </div>
    <n-text depth="3" style="display: block; text-align: center">
      使用手机扫码工具读取，得到配置 JSON 文本（{{ configQR.bytes }} 字节），可粘贴到其他设备或应用导入。
    </n-text>
  </n-modal>
</template>

<style scoped>
.settings-page {
  width: 100%;
  height: 100%;
  min-height: 0;
  box-sizing: border-box;
  padding: 0 24px;
}

.settings-form {
  width: 100%;
  flex: 1 1 auto;
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

.settings-tabs {
  flex: 1 1 auto;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

.settings-tabs :deep(.n-tabs-nav) {
  flex: 0 0 auto;
}

.settings-tabs :deep(.n-tabs-pane-wrapper) {
  flex: 1 1 auto;
  min-height: 0;
}

.settings-tabs :deep(.n-tab-pane) {
  height: 100%;
  box-sizing: border-box;
  overflow-x: hidden;
  overflow-y: auto;
  padding: 8px 0 16px;
}

.basic-fit-bottom {
  flex: 0 0 auto;
  display: flex;
  flex-direction: column;
}

.basic-account-row {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 20px;
  align-items: stretch;
}

.settings-savebar {
  flex: 0 0 auto;
  display: flex;
  justify-content: center;
  gap: 12px;
  padding: 10px 0 2px;
  border-top: 1px solid rgba(128, 128, 128, 0.28);
}

.basic-switches {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
  gap: 10px;
  margin-bottom: 4px;
}

.basic-switch-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-height: 40px;
  padding: 8px 12px;
  border-radius: 8px;
  background: rgba(128, 128, 128, 0.08);
}

.basic-switch-row span {
  font-size: 13px;
  line-height: 1.4;
}

.basic-domains {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(240px, 1fr));
  gap: 10px;
}

.basic-domain {
  padding: 10px 12px;
  border-radius: 8px;
  background: rgba(128, 128, 128, 0.08);
}

.settings-note {
  margin: 6px 0 0;
  font-size: 12px;
  line-height: 1.6;
  opacity: 0.75;
}

.cardHeaderClass {
  font-size: 16px;
  font-weight: bold;
  color: red;
}

/* 赞助码醒目样式 */
.sponsor-code-item :deep(.n-form-item-blank) {
  display: block;
  width: 100%;
}

.sponsor-code-box {
  width: 100%;
  height: auto;
  box-sizing: border-box;
  display: flex;
  flex-direction: column;
  padding: 14px 16px;
  border-radius: 10px;
  background: linear-gradient(135deg, rgba(240, 160, 32, 0.10), rgba(240, 160, 32, 0.03));
  border: 1.5px dashed rgba(240, 160, 32, 0.55);
  box-shadow: 0 2px 10px rgba(240, 160, 32, 0.12);
  transition: border-color 0.3s ease, box-shadow 0.3s ease;
}

.sponsor-code-box:hover,
.sponsor-code-box:focus-within {
  border-color: #f0a020;
  border-style: solid;
  box-shadow: 0 2px 14px rgba(240, 160, 32, 0.35);
}

.sponsor-code-label {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 10px;
}

.sponsor-code-label-text {
  font-size: 16px;
  font-weight: bold;
  color: #f0a020;
}

.sponsor-code-label-sub {
  font-size: 12px;
  color: rgba(240, 160, 32, 0.75);
}

.sponsor-code-field {
  display: flex;
  align-items: center;
  gap: 8px;
}

.sponsor-code-input {
  flex: 1 1 auto;
  width: auto;
  min-width: 0;
}

.sponsor-code-btn {
  flex: 0 0 auto;
}

.sponsor-code-input :deep(.n-input__textarea-el) {
  font-weight: 600;
  letter-spacing: 1px;
  line-height: 1.45;
}

/* 账号（登录/注册）区域样式，与赞助码区块同构但用蓝色区分 */
.plaza-account-item :deep(.n-form-item-blank) {
  display: block;
  width: 100%;
}

.plaza-account-box {
  width: 100%;
  height: auto;
  box-sizing: border-box;
  padding: 14px 16px;
  border-radius: 10px;
  background: linear-gradient(135deg, rgba(32, 128, 240, 0.10), rgba(32, 128, 240, 0.03));
  border: 1.5px dashed rgba(32, 128, 240, 0.55);
  box-shadow: 0 2px 10px rgba(32, 128, 240, 0.12);
  transition: border-color 0.3s ease, box-shadow 0.3s ease;
}

.plaza-account-box:hover,
.plaza-account-box:focus-within {
  border-color: #2080f0;
  border-style: solid;
  box-shadow: 0 2px 14px rgba(32, 128, 240, 0.35);
}

.plaza-account-label {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 10px;
  flex-wrap: wrap;
}

.plaza-account-label-text {
  font-size: 16px;
  font-weight: bold;
  color: #2080f0;
}

.plaza-account-label-sub {
  font-size: 12px;
  color: rgba(32, 128, 240, 0.75);
}
</style>