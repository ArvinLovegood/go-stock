<script setup>
import {computed, onBeforeUnmount, onMounted, reactive, ref} from "vue";
import { ExportConfig, GetConfig, UpdateConfig, CheckSponsorCode, GetVersionInfo, GetEffectiveSponsorVip, GetMachineId } from '../../wailsjs/go/main/SystemService'
import { AddPrompt, DelPrompt, GetPromptTemplates, UpdateAiConfigs, PromptPlazaRequest } from '../../wailsjs/go/main/AgentService'
import {useMessage, useDialog} from "naive-ui";
import {data} from "../../wailsjs/go/models";
import {EventsEmit} from "../../wailsjs/runtime";
import PlazaAuthModal from './plazaAuthModal.vue'
import SettingsBasicPane from './settings/SettingsBasicPane.vue'
import SettingsNotifyPane from './settings/SettingsNotifyPane.vue'
import SettingsAiPane from './settings/SettingsAiPane.vue'
import SettingsTradePane from './settings/SettingsTradePane.vue'
import SettingsLocalApiPane from './settings/SettingsLocalApiPane.vue'
import { syncSponsorCode } from '../utils/syncSponsorCode.mjs'
import QRCode from 'qrcode'

const message = useMessage()
const dialog = useDialog()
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

const promptTemplates = ref([])
const notifyPaneRef = ref(null)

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
    notifyPaneRef.value?.refreshFeishuBotStatus(true)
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
})
onBeforeUnmount(() => {
  message.destroyAll()
})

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
          <SettingsBasicPane
            :form="formValue"
            :is-custom-build="isCustomBuild"
            :prompt-plaza-api-base-options="promptPlazaApiBaseOptions"
            :plaza-token="plazaToken"
            :plaza-user="plazaUser"
            :plaza-user-loading="plazaUserLoading"
            :generate-basic-config-q-r="generateBasicConfigQR"
            :fetch-plaza-user="fetchPlazaUser"
            :handle-plaza-logout="handlePlazaLogout"
            :open-plaza-auth="openPlazaAuth"
          />
        </n-tab-pane>

        <n-tab-pane name="notify" tab="消息通知" display-directive="show">
          <SettingsNotifyPane
            ref="notifyPaneRef"
            :form="formValue"
            :prompt-templates="promptTemplates"
            :save-config="saveConfig"
            :generate-notify-config-q-r="generateNotifyConfigQR"
          />
        </n-tab-pane>

        <n-tab-pane name="ai" tab="AI配置" display-directive="show">
          <SettingsAiPane :form="formValue" />
        </n-tab-pane>

        <n-tab-pane v-if="!isCustomBuild" name="trade" tab="合约交易" display-directive="show">
          <SettingsTradePane :form="formValue" :is-custom-build="isCustomBuild" />
        </n-tab-pane>

        <n-tab-pane name="localapi" tab="本地接口" display-directive="show">
          <SettingsLocalApiPane />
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

.settings-savebar {
  flex: 0 0 auto;
  display: flex;
  justify-content: center;
  gap: 12px;
  padding: 10px 0 2px;
  border-top: 1px solid rgba(128, 128, 128, 0.28);
}

.cardHeaderClass {
  font-size: 16px;
  font-weight: bold;
  color: red;
}

</style>