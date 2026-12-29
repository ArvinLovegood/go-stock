<script setup>
import { computed, ref } from 'vue'
import { useMessage } from 'naive-ui'
import HelpTip from './SettingsHelpTip.vue'
import './settings-panes.css'

const props = defineProps({
  form: { type: Object, required: true },
  isCustomBuild: { type: Boolean, default: false },
})

const message = useMessage()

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
  get: () => (props.form.okxSignalTradeKlts || '').split(',').map(s => s.trim()).filter(Boolean),
  set: arr => {
    props.form.okxSignalTradeKlts = Array.from(new Set(arr)).join(',')
  },
})
const binanceSignalTradeKltsSel = computed({
  get: () => (props.form.binanceSignalTradeKlts || '').split(',').map(s => s.trim()).filter(Boolean),
  set: arr => {
    props.form.binanceSignalTradeKlts = Array.from(new Set(arr)).join(',')
  },
})

// 仓位比例选项（按可用余额比例下单模式）
const okxAmountRatioOptions = [
  { label: '1/4 仓', value: '0.25' },
  { label: '1/3 仓', value: '0.3333' },
  { label: '1/2 仓', value: '0.5' },
  { label: '全仓', value: '1' },
]

// 杠杆选项（OKX / 币安信号自动下单共用）。与交易面板常见档位对齐，后端按 1~125 校验，
// 超过合约上限时下单前自动收到该合约最大杠杆。
const okxLeverOptions = [
  { label: '账户默认', value: '' },
  { label: '1x', value: '1' },
  { label: '2x', value: '2' },
  { label: '3x', value: '3' },
  { label: '5x', value: '5' },
  { label: '10x', value: '10' },
  { label: '20x', value: '20' },
  { label: '25x', value: '25' },
  { label: '50x', value: '50' },
  { label: '75x', value: '75' },
  { label: '100x', value: '100' },
  { label: '125x', value: '125' },
]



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
    props.form.okxSignalTradeKlts = ''
    message.info('已清除周期过滤（全部周期都会自动下单），记得保存')
    return
  }
  const p = SIGNAL_PRESETS[key]
  if (!p) return
  props.form.okxSignalTradeKlts = p.klts
  props.form.okxSignalTradeMinScore = p.ms
  props.form.okxSignalTradeDirMode = p.dir
  props.form.okxSignalTradeRegime = p.regime
  props.form.okxSignalTradeMaxPerDay = p.mpd
  props.form.okxSignalTradeCooldownMin = p.cd
  props.form.okxSignalTradeLever = '1'
  props.form.okxTpSlEnable = !!p.tpsl
  if (p.tpsl) {
    props.form.okxTpSlMode = p.tpMode || 'vol'
    // TPSL 参考周期用 OKX bar 口径（1H 而非 60m）：非法的 bar 会导致振幅取 0、vol 模式监控静默跳过
    props.form.okxTpSlVolKlt = p.klts === '60' ? '1H' : '15m'
    props.form.okxTpSlVolBars = p.volBars || '14'
    props.form.okxTpSlSlMult = p.slMult || '8'
    props.form.okxTpSlTpMult = p.tpMult || '1.5'
  }
  message.success(`已填入「${p.label}」，点击保存生效`)
}
</script>

<template>

          <n-grid :cols="24" :x-gap="20" :y-gap="4" style="text-align: left">
            <n-gi :span="24">
              <n-divider title-placement="left">合约代理</n-divider>
            </n-gi>
            <n-form-item-gi v-if="!isCustomBuild" :span="12" path="binanceProxy">
              <template #label>
                合约代理
                <HelpTip :lines="['币圈数据源专用，与「AI配置」页的爬虫代理完全独立', '覆盖币安合约、OKX、Bitget 及其公告、快讯接口', '配置后优先走代理，直连兜底；留空表示直连']"/>
              </template>
              <n-input type="text" placeholder="如 http://127.0.0.1:7890" v-model:value="form.binanceProxy" clearable/>
            </n-form-item-gi>

            <!-- 定制版本不含 OKX/合约相关功能，整块隐藏 -->
            <template v-if="!isCustomBuild">
            <n-gi :span="24">
              <n-divider title-placement="left">欧易密钥</n-divider>
            </n-gi>
            <n-form-item-gi :span="8" label="模拟盘 API Key" path="okxApiKey">
              <n-input type="password" show-password-on="click" placeholder="OKX 模拟交易环境创建的 API Key" v-model:value="form.okxApiKey" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" label="模拟盘 Secret Key" path="okxSecretKey">
              <n-input type="password" show-password-on="click" placeholder="模拟盘 Secret Key" v-model:value="form.okxSecretKey" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" label="模拟盘口令" path="okxPassphrase">
              <n-input type="password" show-password-on="click" placeholder="模拟盘密钥的「口令」（非备注名）" v-model:value="form.okxPassphrase" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" label="实盘 API Key" path="okxLiveApiKey">
              <n-input type="password" show-password-on="click" placeholder="OKX 真实环境创建的 API Key" v-model:value="form.okxLiveApiKey" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" label="实盘 Secret Key" path="okxLiveSecretKey">
              <n-input type="password" show-password-on="click" placeholder="实盘 Secret Key" v-model:value="form.okxLiveSecretKey" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" label="实盘口令" path="okxLivePassphrase">
              <n-input type="password" show-password-on="click" placeholder="实盘密钥的「口令」（非备注名）" v-model:value="form.okxLivePassphrase" clearable/>
            </n-form-item-gi>
            <n-gi :span="24">
              <n-divider title-placement="left">欧易开关</n-divider>
            </n-gi>
            <n-form-item-gi :span="8" path="okxEnableTrade">
              <template #label>OKX 交易<HelpTip :lines="['AI 助手交易权限总开关：开启后 AI 助手才可实际下单/撤单（如对话中说「用 OKX 市价买入 0.01 BTC」），关闭时仅可查询行情、持仓、账户等只读操作。', '「合约行情」页的 OKX「模拟盘 / 实盘」交易页签也受此开关控制：开启后才展示对应页签，关闭则隐藏。', '与下方「模拟盘/实盘自动下单」无关：信号自动交易只受各自开关控制，不受此开关限制。']"/></template>
              <n-switch v-model:value="form.okxEnableTrade"/>
              <n-text depth="3" style="margin-left: 12px; font-size: 12px;">
                开启后展示 OKX 交易页签，AI 助手可实际下单/撤单；关闭时隐藏页签、仅允许查询
              </n-text>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxSimulated">
              <template #label>交易环境（全局）<HelpTip :lines="['全局环境开关：决定 AI 助手交易（下单/撤单/查询持仓余额）等所有未显式指定环境的 OKX 请求走模拟盘还是实盘；开启（默认）= 模拟盘（模拟盘密钥 + x-simulated-trading:1 头），关闭 = 实盘（真实资金）。', '信号自动交易不受此开关限制：「模拟盘自动下单」「实盘自动下单」两个开关各自决定各自环境，双环境并行、各下各的单、各查各的持仓。', '切换到实盘前请确认已填写「实盘 API Key / Secret Key / 口令」并在 OKX 后台绑定 IP 白名单，否则实盘私有接口会报错。']"/></template>
              <n-radio-group v-model:value="form.okxSimulated" name="okxSimulated">
                <n-radio :value="true">模拟盘</n-radio>
                <n-radio :value="false">实盘</n-radio>
              </n-radio-group>
              <n-tag v-if="!form.okxSimulated" type="error" size="small" style="margin-left: 12px;">实盘 · 真实资金！</n-tag>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxSignalTradeEnable">
              <template #label>模拟盘自动下单<HelpTip :lines="['信号→自动交易链路：信号监控「OKX 模拟盘池」上报买卖点信号 → 命中加密代码（ok:/bn:/bt: 前缀）时按市价自动在 OKX 模拟盘下单，不动真实资金。', '防重复开仓四道闸：① 同一信号同一分钟去重；② 同向已有持仓不加仓；③ 止盈/止损平仓后同向冷却；④ 合约不可交易（51001）熔断 6 小时。', '下单结果落流水：success=已成交 / failed=失败(含原因) / skipped=正常跳过(如金额低于最小下单量)。']"/></template>
              <n-switch v-model:value="form.okxSignalTradeEnable"/>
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
              <n-input type="text" placeholder="模拟盘每笔信号投入金额（名义价值，不乘杠杆），默认 100" v-model:value="form.okxSignalTradeUSDT" :disabled="form.okxSignalTradeAmountMode === 'ratio'" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxSignalTradeInstType">
              <template #label>信号下单品种<HelpTip :lines="['永续合约 SWAP：按合约面值换算张数，支持杠杆与交易所侧附带止盈止损。', '币币现货 SPOT：按币种数量下单，无杠杆，最小下单量以交易所规则为准。']"/></template>
              <n-select v-model:value="form.okxSignalTradeInstType"
                        :options="[{label:'永续合约 SWAP',value:'SWAP'},{label:'币币现货 SPOT',value:'SPOT'}]"/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxSignalTradeLever">
              <template #label>信号下单杠杆<HelpTip :lines="['仅 SWAP 有效：下单前按环境（模拟盘/实盘）设置该合约杠杆（全仓模式），设置失败该笔拒绝下单；超过合约最大杠杆时自动收敛到上限。', '杠杆只影响保证金占用（保证金 = 名义 ÷ 杠杆），不影响仓位大小：数量始终按名义价值金额换算。', '留空 = 不显式设置、沿用账户当前杠杆；此时交易所侧附带止盈止损可能不下发，仅由软件侧监控兜底，建议显式设置。']"/></template>
              <n-select v-model:value="form.okxSignalTradeLever" :options="okxLeverOptions"/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxSignalTradeLive">
              <template #label>实盘自动下单<HelpTip :lines="['信号监控「OKX 实盘池」上报的买卖点信号自动在 OKX 实盘下单，动用真实资金，请充分评估风险后开启。', '与「模拟盘自动下单」相互独立：同一信号两个池都有时，两个环境各下一笔、各落一条流水。', '模拟盘与实盘是两个独立账户（密钥各自独立），反向平仓、止盈止损也按环境各查各的持仓。']"/></template>
              <n-switch v-model:value="form.okxSignalTradeLive">
                <template #checked>启用</template>
                <template #unchecked>暂停</template>
              </n-switch>
              <n-tag type="error" size="small" style="margin-left: 12px;">实盘 · 真实资金！</n-tag>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxAutoPoolEnable">
              <template #label>自动调池·模拟盘<HelpTip :lines="['趋势跟随链路：监控面板「趋势跟随」开启后，引擎定时全市场扫描 OKX 永续——达到入池门槛（默认 5/5 路趋势证据）自动加入模拟盘监控池；跌破出池线进入移除流程。', '趋势跟随绝不主动平仓：失趋势但仍有持仓的品种会暂留池中，由买卖点自动交易平仓后，下轮扫描自动移除。', '双重确认之一：本开关是全局总闸，面板「趋势跟随」还要单独开启，两者都开才生效。', '只自动处置 ok: 前缀品种；跨所品种（bn:/bt:）不会被自动调池。']"/></template>
              <n-switch v-model:value="form.okxAutoPoolEnable">
                <template #checked>启用</template>
                <template #unchecked>暂停</template>
              </n-switch>
              <n-text depth="3" style="margin-left: 12px; font-size: 12px;">趋势跟随自动调模拟盘池（总闸）</n-text>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxAutoPoolLive">
              <template #label>自动调池·实盘<HelpTip :lines="['与「自动调池·模拟盘」同一套机制，作用于实盘监控池：趋势跟随只调池不下单，实盘的买入/平仓仍由「实盘自动下单」的信号自动交易执行（真实资金风险在自动交易一侧）。', '失趋势但仍有实盘持仓的品种会暂留池中，待自动交易平仓后下轮扫描自动移除，趋势跟随绝不主动平仓。', '双重确认之一：本开关是全局总闸，实盘面板「趋势跟随」还要单独开启，两者都开才生效。', '建议先在模拟盘验证趋势跟随的出入池节奏，确认后再开实盘总闸。']"/></template>
              <n-switch v-model:value="form.okxAutoPoolLive">
                <template #checked>启用</template>
                <template #unchecked>暂停</template>
              </n-switch>
              <n-tag type="warning" size="small" style="margin-left: 12px;">实盘（下单由自动交易负责）</n-tag>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxSignalTradeLiveUSDT">
              <template #label>实盘每笔金额(USDT)<HelpTip :lines="['名义价值口径（不乘杠杆），与模拟盘金额完全独立，请按风险承受能力设置。', '比例模式下此项禁用：实盘按实盘账户可用余额 × 仓位比例开仓，模拟盘按模拟盘余额计算，互不干扰。', '金额低于合约最小下单量时记 skipped 跳过（每合约半小时最多记一条，不刷流水）。']"/></template>
              <n-space vertical :size="4" style="width: 100%">
                <n-input type="text" placeholder="实盘每笔信号投入金额（名义价值，不乘杠杆），默认 10" v-model:value="form.okxSignalTradeLiveUSDT" :disabled="form.okxSignalTradeAmountMode === 'ratio'" clearable/>
                <n-text type="error" depth="3" style="font-size: 12px;">
                  实盘金额独立于模拟盘，请按风险承受能力设置
                </n-text>
              </n-space>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxSignalTradeAmountMode">
              <template #label>下单金额模式<HelpTip :lines="['固定金额（默认）：每笔信号按上方固定金额开仓。', '按可用余额比例（仓位）：每笔按下单环境账户可用 USDT × 仓位比例作为名义价值开仓（不乘杠杆）；模拟盘/实盘共用该模式，各自按各自余额计算。', '比例模式下每笔金额随余额实时浮动：盈利后金额变大、亏损后变小；余额查询失败或为 0 时该笔落失败流水。']"/></template>
              <n-select v-model:value="form.okxSignalTradeAmountMode" :options="[{label:'固定金额',value:'fixed'},{label:'按可用余额比例（仓位）',value:'ratio'}]"/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxSignalTradeAmountRatio">
              <template #label>仓位比例<HelpTip :lines="['仅比例模式生效：每笔名义价值 = 下单环境账户可用 USDT × 该比例。', '0.25 = 1/4 仓、0.3333 = 1/3 仓、0.5 = 半仓、1 = 全仓；名义价值口径不随杠杆放大。', '注意：全仓 + 高杠杆下连续信号会快速叠加仓位（20x 下每笔保证金只占名义 1/20，余额几乎不消耗），建议配合「最大持仓数」与「最大保证金率」使用。']"/></template>
              <n-select v-model:value="form.okxSignalTradeAmountRatio" :options="okxAmountRatioOptions" :disabled="form.okxSignalTradeAmountMode !== 'ratio'"/>
            </n-form-item-gi>
            <n-gi :span="24">
              <n-divider title-placement="left">防爆仓</n-divider>
            </n-gi>
            <n-form-item-gi :span="8" path="okxRiskMaxPositions">
              <template #label>防爆仓·最大持仓数<HelpTip :lines="['当前环境账户非零持仓笔数 ≥ 上限时拒绝开新仓（平仓、止盈止损不受影响）。', '防止连续信号在几分钟内累加成超额仓位；默认 3，0 = 不限制。', '模拟盘与实盘各自计数、互不干扰。']"/></template>
              <n-space vertical :size="4" style="width: 100%">
                <n-input type="text" placeholder="默认 3；0=不限制" v-model:value="form.okxRiskMaxPositions" clearable/>
                <n-text depth="3" style="font-size: 12px;">
                  当前环境账户持仓笔数达到上限后拒绝开新仓（不影响的平仓），防止连续信号累加成超额仓位
                </n-text>
              </n-space>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxRiskMaxMarginRatio">
              <template #label>防爆仓·最大保证金率(%)<HelpTip :lines="['维持保证金合计 ÷ 总权益 ≥ 该阈值(%)时拒绝开新仓——这是距离强制平仓最直接的指标，越接近 100% 越危险。', '默认 30，0 = 不限制；建议配合止盈止损一起使用。', '模拟盘与实盘各自按各自账户计算。']"/></template>
              <n-space vertical :size="4" style="width: 100%">
                <n-input type="text" placeholder="默认 30；0=不限制" v-model:value="form.okxRiskMaxMarginRatio" clearable/>
                <n-text type="warning" depth="3" style="font-size: 12px;">
                  维持保证金÷总权益 ≥ 阈值时拒绝开新仓——这是距强平最直接的指标，建议配合止盈止损使用
                </n-text>
              </n-space>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxRiskReservedSlots">
              <template #label>防爆仓·高分预留槽位<HelpTip :lines="['接近满仓时（持仓占用 ≥ 最大持仓数 − 预留槽位），分数低于「高分门槛」的信号不再开新仓。', '最后几个槽位只留给高分信号：防止低分小仓把槽位占满后高分信号吃闭门羹（劣币驱逐良币）。', '默认 2，0 = 关闭预留（任何分数都能用满全部槽位）；预留 ≥ 最大持仓数时全部槽位只留给高分信号。']"/></template>
              <n-space vertical :size="4" style="width: 100%">
                <n-input type="text" placeholder="默认 2；0=关闭预留" v-model:value="form.okxRiskReservedSlots" clearable/>
                <n-text depth="3" style="font-size: 12px;">
                  接近满仓时最后几个槽位只留给高分信号，避免低分信号占满槽位后好信号进不来
                </n-text>
              </n-space>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxRiskHighScore">
              <template #label>防爆仓·高分门槛<HelpTip :lines="['「高分预留槽位」对应的信号分数门槛：接近满仓时只有共振路数 ≥ 该值的信号可占用预留槽位开新仓。', '分数 = 参与共振的指标路数（满分 15），默认 6；仅预留槽位生效时使用，非满仓区间不拦截。']"/></template>
              <n-space vertical :size="4" style="width: 100%">
                <n-input type="text" placeholder="默认 6" v-model:value="form.okxRiskHighScore" clearable/>
                <n-text depth="3" style="font-size: 12px;">
                  接近满仓区间内，只有分数 ≥ 该值的信号可占用预留槽位开新仓
                </n-text>
              </n-space>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxRiskSwapGap">
              <template #label>防爆仓·换仓分差门槛<HelpTip :lines="['满仓时高分信号可平掉在场「最弱浮亏仓」腾槽换入（截弱留强）。', '分差守门：新信号分数 − 被换出仓的入场分数 < 该值时不触发——边际优势必须付得起平仓+开仓双份手续费；无成功开仓记录的手动仓按 0 分算。', '默认 3；0=关闭满仓换仓（与截亏线任一为 0 均整体关闭）。']"/></template>
              <n-space vertical :size="4" style="width: 100%">
                <n-input type="text" placeholder="默认 3；0=关闭换仓" v-model:value="form.okxRiskSwapGap" clearable/>
                <n-text depth="3" style="font-size: 12px;">
                  新信号须比被换出仓的入场分高出该值才触发换仓，防止无优势换仓磨损手续费
                </n-text>
              </n-space>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxRiskSwapLossPct">
              <template #label>防爆仓·换仓截亏线(%)<HelpTip :lines="['满仓换仓只截亏：仅当最弱持仓浮动收益率（保证金口径）≤ −该值时才允许被平掉腾槽。', '所有持仓都在盈利/浅亏时不满仓换仓——不卖盈利仓追高；换出的仓会登记同向冷却并撤掉遗留条件单。', '默认 5；0=关闭满仓换仓。']"/></template>
              <n-space vertical :size="4" style="width: 100%">
                <n-input type="text" placeholder="默认 5；0=关闭换仓" v-model:value="form.okxRiskSwapLossPct" clearable/>
                <n-text depth="3" style="font-size: 12px;">
                  最弱持仓浮亏达到该线才可被高分信号换出，只截亏、不卖盈利仓
                </n-text>
              </n-space>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxRiskSwapMaxPerDay">
              <template #label>防爆仓·换仓日限额<HelpTip :lines="['满仓换仓的单日次数上限（模拟盘/实盘各自计数，东八区自然日，按换仓平仓流水统计）。', '防止震荡日反复「换出浮亏→新仓再亏→再换出」磨损手续费；换入的合约有 1 小时保护期，不会被连环换出。', '默认 2；0=不限制。']"/></template>
              <n-space vertical :size="4" style="width: 100%">
                <n-input type="text" placeholder="默认 2；0=不限制" v-model:value="form.okxRiskSwapMaxPerDay" clearable/>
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
              <template #label>最低信号分数<HelpTip :lines="['买卖点信号为多路指标共振产生（满分 15 分）：分数 = 参与共振的路数，路数越多信号越可靠。', '低于该分数的信号不自动下单；建议设 8~10 过滤低分噪声（15 路制 ≈ 53%~67%，相当于旧 10 路制 6~7 的严格度），留空 = 不限制（所有信号都下单）。', '注意：信号集扩路后满分变大，若此前设过 6~7，建议同步上调以免门槛变松；监控里选了「任一命中/全部命中」组合模式的信号不受该门槛限制。', 'WaveTrend 极值交叉须在监控里单独勾选，并建议用「任一路命中」：该模式下不受本分数门槛限制。']"/></template>
              <n-input type="text" placeholder="如 8，留空=不限制" v-model:value="form.okxSignalTradeMinScore" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxSignalReverseMinScore">
              <template #label>反手分数门槛<HelpTip :lines="['反向信号平掉持仓后立刻反手开仓，是震荡市鞭打的主要来源：实盘反手新腿胜率仅 18%、78% 换向两头亏。', '该门槛要求反手开仓满足更高的共振路数：分数不够时只平仓、不反手开新仓；信号足够强才允许换向，普通开仓不受影响。', '留空 = 默认 6（与高分预留同档）；0 = 不限制反手。']"/></template>
              <n-input type="text" placeholder="留空=默认 6，0=不限制" v-model:value="form.okxSignalReverseMinScore" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxSignalTradeCooldownMin">
              <template #label>止盈止损冷却(分钟)<HelpTip :lines="['止盈/止损或反向平仓后，同合约同方向在该冷却时长内不再自动开仓，防止震荡行情中被反复止损。', '反向换向不受冷却影响（平多后仍可立即开空，但反手开仓须满足「反手分数门槛」）；默认 30 分钟，0 = 关闭冷却。']"/></template>
              <n-input type="text" placeholder="留空=默认 30 分钟" v-model:value="form.okxSignalTradeCooldownMin" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxSignalMinTpPct">
              <template #label>开单最低止盈(%)<HelpTip :lines="['开仓前按当前止盈止损配置估算本笔预期止盈收益率（保证金口径，与止盈线同口径），低于该值不开单。', '固定收益率模式 = 止盈收益率本身；波动率自适应 = 平均振幅 × 止盈倍数 × 生效杠杆（杠杆未知按 10x 估算）。', '低波动合约算出的止盈线过近，扣掉双边手续费后无利可图，可用此门槛过滤这类信号。', '止盈止损未开启或未配置止盈时无法估算、不拦截；留空 = 不限制。']"/></template>
              <n-input type="text" placeholder="如 5 表示预期止盈不足 +5% 不开单，留空=不限制" v-model:value="form.okxSignalMinTpPct" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxSignalMaxTpPct">
              <template #label>开单最大止盈(%)<HelpTip :lines="['与「开单最低止盈」同口径、同开仓门槛：预期止盈收益率高于该值不开单。', '波动率自适应模式下振幅过大意味着止损线同样过远、单笔最大回撤远超常规，可用于过滤极端行情/妖币合约。', '预期止盈恰好落在上下限之间才开单；止盈止损未开启或未配置止盈时无法估算、不拦截。留空 = 不限制。']"/></template>
              <n-input type="text" placeholder="如 50 表示预期止盈超过 +50% 不开单，留空=不限制" v-model:value="form.okxSignalMaxTpPct" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxSignalTradeDirMode">
              <template #label>开仓方向<HelpTip :lines="['多空都做：买入信号开多、卖出信号开空。', '只做多：仅执行买入信号开多；卖出信号只用于平掉多头持仓，不开空。', '只做空：仅执行卖出信号开空；买入信号只用于平掉空头持仓，不开多。']"/></template>
              <n-select v-model:value="form.okxSignalTradeDirMode"
                        :options="[{label:'多空都做',value:'both'},{label:'只做多（卖出信号仅平多）',value:'long'},{label:'只做空（买入信号仅平空）',value:'short'}]"/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxSignalTradeRegime">
              <template #label>顺大势门控（标的自身 1H）<HelpTip :lines="['按标的自身 1 小时线趋势过滤逆势单：多头趋势只开多、空头趋势只开空、多空过渡区不限制。', '用于减少下跌段中错误做多、上涨段中错误做空这类逆势亏损单。', '趋势判定基于标的自身 1H 均线体系，与其他标的无关。']"/></template>
              <n-switch v-model:value="form.okxSignalTradeRegime"/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxSignalTradeMassGate">
              <template #label>Mass Index 反转闸门（标的自身 1H）<HelpTip :lines="['按标的自身 1 小时线的 Mass Index(9,9,25) 判定：区间扩张「凸起」到回落确认的窗口内不开新仓，确认后 2 根内仍不开。', '进入线按该合约自身 MI 历史的 90% 分位自动取（钳制在 24~31），离开线低 0.5；波动特性不同的品种自动适配，历史不足时回退 27/26.5。', '该指标只说明区间扩张已衰竭、不指明方向，所以只拦开仓、不拦平仓（反向信号照常平掉持仓）。', '对应 K 线主图上的琥珀色竖带；取不到行情时按不拦截处理。默认关闭。']"/></template>
              <n-switch v-model:value="form.okxSignalTradeMassGate"/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxSignalTradeMaxPerDay">
              <template #label>单合约单日开仓上限<HelpTip :lines="['同一合约单个自然日（UTC+8）累计开仓笔数达到上限后，当日不再对该合约自动开仓。', '避免同一波行情被反复进出、手续费不断累积；短周期信号尤其需要限制。', '留空 = 不限制。']"/></template>
              <n-input type="text" placeholder="如 2，留空=不限制" v-model:value="form.okxSignalTradeMaxPerDay" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxSignalStockEnable">
              <template #label>股票信号下单<HelpTip :lines="['股票永续信号（名称带「美股/港股永续」标记）的独立开关，与加密货币信号互不影响。', '当前暂仅模拟盘语义：OKX 模拟盘未上架股票永续合约，实盘 xStocks 类产品可用。']"/></template>
              <n-switch v-model:value="form.okxSignalStockEnable"/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxSignalStockUSDT">
              <template #label>股票每笔金额(USDT)<HelpTip :lines="['股票永续信号每笔投入金额（名义价值口径）。', 'OKX 模拟盘未上架股票永续，实盘 xStocks 类产品可用；金额独立于加密信号设置。']"/></template>
              <n-space vertical :size="4" style="width: 100%">
                <n-input type="text" placeholder="股票信号每笔投入金额，默认 100" v-model:value="form.okxSignalStockUSDT" clearable/>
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
              <n-switch v-model:value="form.okxTpSlEnable"/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="okxTpSlMode">
              <template #label>平仓线模式<HelpTip :lines="['固定收益率：用 OKX 保证金收益率 uplRatio（含杠杆、多空同号）与固定百分比比较，所有合约共用同一组阈值。', '波动率自适应（推荐）：按各合约近 N 根参考周期 K 线的平均振幅（(high-low)/open）动态缩放平仓线，波动大的合约自动放宽、波动小的自动收紧，避免固定百分比对不同合约失配。', '两种模式的阈值参数两环境（模拟盘/实盘）共用。']"/></template>
              <n-select v-model:value="form.okxTpSlMode"
                        :options="[{label:'固定收益率(%)',value:'fixed'},{label:'波动率自适应',value:'vol'}]"/>
            </n-form-item-gi>
            <template v-if="form.okxTpSlMode==='fixed'">
              <n-form-item-gi key="okxTakeProfitPct" :span="8" path="okxTakeProfitPct">
                <template #label>止盈收益率(%)<HelpTip :lines="['保证金口径（含杠杆）：如 5 表示持仓浮盈达 +5% 平仓（20x 杠杆下约等于价格涨 0.25%）。', '多空同号：空头持仓按浮盈为正同样适用；0 或留空 = 不启用固定止盈。']"/></template>
                <n-input type="text" placeholder="如 5 表示 +5% 平仓；0/留空=不启用" v-model:value="form.okxTakeProfitPct" clearable/>
              </n-form-item-gi>
              <n-form-item-gi key="okxStopLossPct" :span="8" path="okxStopLossPct">
                <template #label>止损收益率(%)<HelpTip :lines="['保证金口径（含杠杆）：如 3 表示持仓浮亏达 -3% 平仓（20x 杠杆下约等于价格反向波动 0.15%）。', '注意高杠杆下固定止损百分比会非常贴近成本区，容易在正常波动中被扫出场；可改用「波动率自适应」模式。', '0 或留空 = 不启用固定止损（风险自负）。']"/></template>
                <n-input type="text" placeholder="如 3 表示 -3% 平仓；0/留空=不启用" v-model:value="form.okxStopLossPct" clearable/>
              </n-form-item-gi>
            </template>
            <template v-else>
              <n-form-item-gi key="okxTpSlVolKlt" :span="8" path="okxTpSlVolKlt">
                <template #label>波动率参考周期<HelpTip :lines="['取该周期的近 N 根 K 线计算平均振幅，作为平仓线缩放基准。', '实际生效不低于 15 分钟：5m 及更短周期振幅噪声大、阈值抖动剧烈且常得出过窄的止损线；1H 以上又过于迟钝，15m 是折中。', '默认 15m。']"/></template>
                <n-select v-model:value="form.okxTpSlVolKlt"
                          :options="[{label:'1 分钟',value:'1m'},{label:'5 分钟',value:'5m'},{label:'15 分钟',value:'15m'},{label:'30 分钟',value:'30m'},{label:'1 小时',value:'1H'},{label:'4 小时',value:'4H'},{label:'1 天',value:'1D'}]"/>
              </n-form-item-gi>
              <n-form-item-gi key="okxTpSlVolBars" :span="8" path="okxTpSlVolBars">
                <template #label>回看K线根数<HelpTip :lines="['参与平均振幅计算的参考周期 K 线根数，默认 20；实际按 N+1 根取数（含当前尚未收线的一根），振幅数据缓存 5 分钟。', '根数越多振幅越平滑、平仓线越稳定，过少则阈值抖动、平仓线忽宽忽窄。']"/></template>
                <n-input type="text" placeholder="默认 20" v-model:value="form.okxTpSlVolBars" clearable/>
              </n-form-item-gi>
              <n-form-item-gi key="okxTpSlTpMult" :span="8" path="okxTpSlTpMult">
                <template #label>止盈倍数<HelpTip :lines="['止盈线 = 平均振幅 × 止盈倍数（价格口径；账户口径阈值 = 该值 × 持仓杠杆）。', '不使用移动止盈：回测里从浮盈峰值回吐一半离场，会把少数拿得久的盈利单提前砍掉，胜率变高、总收益变差。', '填 0 = 关闭固定止盈，只保留止损。']"/></template>
                <n-input type="text" placeholder="默认 1.5；填 0 = 关闭固定止盈" v-model:value="form.okxTpSlTpMult" clearable/>
              </n-form-item-gi>
              <n-form-item-gi key="okxTpSlSlMult" :span="8" path="okxTpSlSlMult">
                <template #label>止损倍数<HelpTip :lines="['止损线 = 平均振幅 × 止损倍数（价格口径；账户口径 = 该值 × 杠杆）。', '倍数越小止损线越窄、越容易被盘中噪声扫出场：实测 5m×20 根得出的止损线常落进手续费+滑点成本区，导致止损笔数远超止盈。建议放大到 ≥8 倍平均振幅，给波动留足空间。', '账户口径下限 10%：价格止损线最低 = 10% ÷ 持仓实际杠杆，保证不同杠杆下账户最大亏损一致（10x → 价格 1%、1x → 价格 10%）。']"/></template>
                <n-input type="text" placeholder="默认 1；建议 ≥8（约 8 倍平均振幅）" v-model:value="form.okxTpSlSlMult" clearable/>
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
              <n-input type="password" show-password-on="click" placeholder="币安测试网 testnet.binancefuture.com 申请的 API Key" v-model:value="form.binanceTestApiKey" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="12" label="模拟盘 Secret Key" path="binanceTestSecretKey">
              <n-input type="password" show-password-on="click" placeholder="币安测试网申请的 Secret Key" v-model:value="form.binanceTestSecretKey" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="12" label="实盘 API Key" path="binanceApiKey">
              <n-input type="password" show-password-on="click" placeholder="币安主网（fapi.binance.com）创建的 API Key，需开通合约交易权限" v-model:value="form.binanceApiKey" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="12" label="实盘 Secret Key" path="binanceSecretKey">
              <n-input type="password" show-password-on="click" placeholder="币安主网创建的 Secret Key" v-model:value="form.binanceSecretKey" clearable/>
            </n-form-item-gi>
            <n-gi :span="24">
              <div class="basic-switches">
                <div class="basic-switch-row">
                  <span>
                    币安交易
                    <HelpTip :lines="['开启后展示币安交易页签，AI 助手可实际下单/撤单', '关闭时隐藏页签，仅允许查询', '「合约行情」页的币安模拟盘/实盘页签也受此开关控制']"/>
                  </span>
                  <n-switch v-model:value="form.binanceEnableTrade"/>
                </div>
              </div>
            </n-gi>
            <n-gi :span="24">
              <n-divider title-placement="left">币安自动策略</n-divider>
            </n-gi>
            <n-form-item-gi :span="8" path="binanceSignalTradeEnable">
              <template #label>模拟盘自动下单<HelpTip :lines="['信号监控「币安模拟盘池」里的 bn: 买卖点，按市价在币安测试网下单，不动真实资金。', '股池、周期、灵敏度和指标组合在该页签的「检测参数」里单独设置，与 OKX 池无关。', '与「币安交易」总开关无关：自动交易只看本开关。', 'ok:/bt: 代码不会在币安下单。']"/></template>
              <n-switch v-model:value="form.binanceSignalTradeEnable"/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="binanceSignalTradeUSDT">
              <template #label>模拟盘每笔金额<HelpTip :lines="['名义价值（USDT），不乘杠杆。', '比例模式下禁用，按测试网可用 USDT × 仓位比例计算。']"/></template>
              <n-input type="text" placeholder="默认 100" v-model:value="form.binanceSignalTradeUSDT" :disabled="form.binanceSignalTradeAmountMode === 'ratio'" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="binanceSignalTradeLive">
              <template #label>实盘自动下单<HelpTip :lines="['信号监控「币安实盘池」里的 bn: 买卖点在币安主网下单，动用真实资金。', '股池和买卖点策略与模拟盘池分开保存。', '与模拟盘开关相互独立，同一合约两池都有时各下一笔。']"/></template>
              <n-switch v-model:value="form.binanceSignalTradeLive"/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="binanceSignalTradeLiveUSDT">
              <template #label>实盘每笔金额<HelpTip :lines="['主网每笔名义价值（USDT），默认 10。', '比例模式下按主网可用 USDT 计算。']"/></template>
              <n-input type="text" placeholder="默认 10" v-model:value="form.binanceSignalTradeLiveUSDT" :disabled="form.binanceSignalTradeAmountMode === 'ratio'" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="binanceSignalTradeAmountMode">
              <template #label>金额模式</template>
              <n-select v-model:value="form.binanceSignalTradeAmountMode" :options="[{label:'固定金额',value:'fixed'},{label:'按可用余额比例',value:'ratio'}]"/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="binanceSignalTradeAmountRatio">
              <template #label>仓位比例</template>
              <n-select v-model:value="form.binanceSignalTradeAmountRatio" :options="okxAmountRatioOptions" :disabled="form.binanceSignalTradeAmountMode !== 'ratio'"/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="binanceSignalTradeLever">
              <template #label>杠杆<HelpTip :lines="['下单前设置该合约杠杆。超过合约上限时自动收到上限。', '留空 = 沿用账户当前杠杆。设置失败则本笔不下单。']"/></template>
              <n-select v-model:value="form.binanceSignalTradeLever" :options="okxLeverOptions"/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="binanceSignalTradeKlts">
              <template #label>交易周期过滤</template>
              <n-select v-model:value="binanceSignalTradeKltsSel" multiple :options="okxKltOptions" placeholder="留空=全部周期" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="binanceSignalTradeMinScore">
              <template #label>最低信号分数<HelpTip :lines="['共振路数低于该值不下单。', 'any/all 组合模式不拦截。留空=不限制。']"/></template>
              <n-input type="text" placeholder="如 8，留空=不限制" v-model:value="form.binanceSignalTradeMinScore" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="binanceSignalReverseMinScore">
              <template #label>反手分数门槛<HelpTip :lines="['刚平掉反向仓后，分数不够则只平不开。', '留空=默认 6；填 0=不限制。']"/></template>
              <n-input type="text" placeholder="留空=6，0=不限制" v-model:value="form.binanceSignalReverseMinScore" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="binanceSignalTradeCooldownMin">
              <template #label>平仓冷却(分钟)<HelpTip :lines="['止盈、止损或反向平仓后，同合约同方向在冷却期内不再开仓。', '留空=30 分钟；填 0=关闭。']"/></template>
              <n-input type="text" placeholder="留空=30" v-model:value="form.binanceSignalTradeCooldownMin" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="binanceSignalTradeDirMode">
              <template #label>开仓方向</template>
              <n-select v-model:value="form.binanceSignalTradeDirMode" :options="[{label:'多空都做',value:'both'},{label:'只做多',value:'long'},{label:'只做空',value:'short'}]"/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="binanceSignalTradeRegime">
              <template #label>顺大势<HelpTip :lines="['按该合约自身 1 小时 EMA50/EMA200 过滤。', '多头趋势只开多，空头趋势只开空。平仓不受限。']"/></template>
              <n-switch v-model:value="form.binanceSignalTradeRegime"/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="binanceSignalTradeMaxPerDay">
              <template #label>单日开仓上限</template>
              <n-input type="text" placeholder="留空=不限制" v-model:value="form.binanceSignalTradeMaxPerDay" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="binanceSignalMinTpPct">
              <template #label>最低止盈(%)</template>
              <n-input type="text" placeholder="预期止盈低于该值不开仓" v-model:value="form.binanceSignalMinTpPct" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="binanceSignalMaxTpPct">
              <template #label>最高止盈(%)</template>
              <n-input type="text" placeholder="预期止盈高于该值不开仓" v-model:value="form.binanceSignalMaxTpPct" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="6" path="binanceRiskMaxPositions">
              <template #label>最大持仓数<HelpTip :lines="['非零持仓达到该数量后不再开新仓。', '留空=默认 3；填 0=不限制。']"/></template>
              <n-input type="text" placeholder="默认 3" v-model:value="form.binanceRiskMaxPositions" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="6" path="binanceRiskMaxMarginRatio">
              <template #label>最大保证金率(%)</template>
              <n-input type="text" placeholder="默认 30" v-model:value="form.binanceRiskMaxMarginRatio" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="6" path="binanceRiskReservedSlots">
              <template #label>高分预留槽位</template>
              <n-input type="text" placeholder="默认 2" v-model:value="form.binanceRiskReservedSlots" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="6" path="binanceRiskHighScore">
              <template #label>高分门槛</template>
              <n-input type="text" placeholder="默认 6" v-model:value="form.binanceRiskHighScore" clearable/>
            </n-form-item-gi>
            <n-gi :span="24">
              <n-divider title-placement="left">币安止盈止损</n-divider>
            </n-gi>
            <n-form-item-gi :span="8" path="binanceTpSlEnable">
              <template #label>止盈止损(持仓)<HelpTip :lines="['每 10 秒检查测试网与主网持仓。', '收益按账户口径：价格收益率 × 杠杆。', '开仓时会附带交易所条件单；软件侧到线后市价平仓。']"/></template>
              <n-switch v-model:value="form.binanceTpSlEnable"/>
            </n-form-item-gi>
            <n-form-item-gi :span="8" path="binanceTpSlMode">
              <template #label>平仓线模式</template>
              <n-select v-model:value="form.binanceTpSlMode" :options="[{label:'固定收益率(%)',value:'fixed'},{label:'波动率自适应',value:'vol'}]"/>
            </n-form-item-gi>
            <template v-if="form.binanceTpSlMode==='fixed'">
              <n-form-item-gi :span="8" path="binanceTakeProfitPct">
                <template #label>止盈收益率(%)</template>
                <n-input type="text" placeholder="如 5 表示账户浮盈 +5%" v-model:value="form.binanceTakeProfitPct" clearable/>
              </n-form-item-gi>
              <n-form-item-gi :span="8" path="binanceStopLossPct">
                <template #label>止损收益率(%)</template>
                <n-input type="text" placeholder="如 3 表示账户浮亏 -3%" v-model:value="form.binanceStopLossPct" clearable/>
              </n-form-item-gi>
            </template>
            <template v-else>
              <n-form-item-gi :span="8" path="binanceTpSlVolKlt">
                <template #label>波动率参考周期</template>
                <n-select v-model:value="form.binanceTpSlVolKlt" :options="[{label:'15 分钟',value:'15m'},{label:'30 分钟',value:'30m'},{label:'1 小时',value:'1H'},{label:'4 小时',value:'4H'},{label:'1 天',value:'1D'}]"/>
              </n-form-item-gi>
              <n-form-item-gi :span="8" path="binanceTpSlVolBars">
                <template #label>回看K线根数</template>
                <n-input type="text" placeholder="默认 20" v-model:value="form.binanceTpSlVolBars" clearable/>
              </n-form-item-gi>
              <n-form-item-gi :span="8" path="binanceTpSlTpMult">
                <template #label>止盈倍数</template>
                <n-input type="text" placeholder="默认 1.5" v-model:value="form.binanceTpSlTpMult" clearable/>
              </n-form-item-gi>
              <n-form-item-gi :span="8" path="binanceTpSlSlMult">
                <template #label>止损倍数</template>
                <n-input type="text" placeholder="默认 1" v-model:value="form.binanceTpSlSlMult" clearable/>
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
</template>
