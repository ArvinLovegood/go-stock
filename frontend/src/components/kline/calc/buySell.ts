// 15 路买卖点共振体系（从 calc.ts 拆分，公共 API 由上层 calc.ts 统一 re-export）
import { vwap as taVwap } from 'ta-lib/js'
import { smiZoneThresholds, computeSmiSignals } from '../smiZonePrimitive.js'
import { onPrice, taValues } from './talib'
import { smaValues, macdBundle, rsiBundle, atrValues, vwapValues } from './core'
import { kdjBundle, mfiValues, supertrendValues, cciValues, donchianChannelValues, adxValues, cmfValues, bbiValues } from './indicators'
import { trixSlopeValues, chopValues, temaVelocityBundle, smiValues } from './maFamily'
import { waveTrendValues } from './extras'

/**
 * 买卖点各路信号采用等权计数制（2026-09 由加权制简化而来）：每路信号命中记 1 分，
 * 综合得分 = 命中信号路数，满分 = 路数 15（9 路 → 2026-10 扩至 14 路 → 2026-11 并入 SMI 区域买卖点至 15 路）；命中越多，箭头强度标识越强。
 *
 * 简化依据（箭头级 A/B，50 只 / 32.2 万根 hfq 日线 / 1991-2026，前向 20 根超额、分段基准）：
 * 加权与等权在选择性对齐后几乎等效（历史实测差异 ≤0.06pp、胜率 ≤0.4pp、Jaccard 78~98%）。
 * 等权 3/4/5 路（对应原加权 2/3/4 分档）对比加权基线：卖侧三档全面持平或改善
 * （+1.08→+1.30 / +1.52→+1.55 / +1.67→+1.71%，标准/严格档 Jaccard 97.9%/99.2% 几乎重合），
 * 买侧小幅 −0.06~−0.12pp（灵敏档箭头 −32%，因等权 3 路比加权 2 分更严），滞后与折让不变。
 * 注意：本文件注释里的回测数字均测于指标改用 TA-Lib 之前（RSI、SMI 等口径已变），阈值取舍需重跑回测确认。
 *
 * 信号集构成与取舍教训（加权时代实测、等权制下依然成立——决定「哪些信号入集」的是组内
 * 多样性而非单信号边际强弱）：震荡组 RSI/KDJ/CCI、动量组 MACD/TEMA/TRIX/ADX、量价组 均价线/放量，
 * 后增趋势组 Donchian 突破/跌破（通道极值与 EMA 族/震荡族均不同源，扩展第 10 路仍循此原则）。
 * 2026-10 再扩 4 路补组间平衡（量价组 2→4：MFI 超卖回升/超买回落、CMF 资金流零轴翻转；
 * 趋势组 1→3：Supertrend 方向翻转、BBI 上穿/下穿）：分组门控下量价/趋势两组此前参与度过低，
 * 新 4 路均与组内既有信号不同源。注意：下方「其余指标」教训是 9 路构成下的单路边际 A/B，
 * 本次扩路未经箭头级 A/B 复核——若回测显示稀释共振，应优先回退这 4 路。
 * CCI 单信号边际为负但必须保留（换成同属 EMA 派生的 TRIX 会让卖点标准档 +0.80%→+0.40%）；
 * ADX 来自 Wilder 的 DI 平滑（与 EMA 族不同源），是唯一单信号边际正且传导到箭头级的成员；
 * 同根顶部形态类信号（长上影/破上轨/顶背离等）边际全负，不纳入。
 */

/**
 * 买卖点指标路由注册表（15 路）：监控面板可按路由勾选参与自动交易的指标组合。
 * routeId 买卖两侧共用（同一指标的两个方向事件），命中标签按方向区分；
 * group：0=震荡(osc) 1=动量(mom) 2=量价(vol) 3=趋势(trend) 4=摆动区(zone，SMI 区域事件独立组，
 * 与 EMA 族/随机指标族均不同源，按「分组门控」哲学单独成组，避免动量组内同源双响虚增组覆盖）
 */
export const BUY_SELL_ROUTES = [
  { id: 'rsiCross', group: 0, buy: 'RSI上穿30', sell: 'RSI下穿70' },
  { id: 'kdjCross', group: 0, buy: 'KDJ低位金叉', sell: 'KDJ高位死叉' },
  { id: 'cciCross', group: 0, buy: 'CCI回穿-100', sell: 'CCI回穿+100' },
  { id: 'macdCross', group: 1, buy: 'MACD金叉', sell: 'MACD死叉' },
  { id: 'temaSlope', group: 1, buy: 'TEMA斜率转正', sell: 'TEMA斜率转负' },
  { id: 'trixSlope', group: 1, buy: 'TRIX斜率转正', sell: 'TRIX斜率转负' },
  { id: 'adxSlope', group: 1, buy: 'ADX转强', sell: 'ADX转弱' },
  { id: 'vwapCross', group: 2, buy: '收复VWAP', sell: '跌破VWAP' },
  { id: 'volSpike', group: 2, buy: '放量', sell: '放量' },
  { id: 'mfiCross', group: 2, buy: 'MFI上穿20', sell: 'MFI下穿80' },
  { id: 'cmfZero', group: 2, buy: 'CMF转正', sell: 'CMF转负' },
  { id: 'donBreak', group: 3, buy: '突破20期高', sell: '跌破20期低' },
  { id: 'stFlip', group: 3, buy: '趋势翻多', sell: '趋势翻空' },
  { id: 'bbiCross', group: 3, buy: '上穿BBI', sell: '下穿BBI' },
  { id: 'smiZone', group: 4, buy: 'SMI底部区转强', sell: 'SMI顶部区转弱' },
  // 可选第 16 路：不进入「留空 = 全部 15 路」。只在监控/扫描显式勾选 waveTrend 时参与，
  // 避免把历史共振口径改成 16 路。超卖金叉 / 超买死叉是均值回归事件，单独命中时跳过顺势门控。
  { id: 'waveTrend', group: 4, buy: 'WT超卖金叉', sell: 'WT超买死叉' },
]

/** 买卖点路由分组中文名（面板分组下拉用） */
export const BUY_SELL_ROUTE_GROUPS = ['震荡组', '动量组', '量价组', '趋势组', '摆动区组']

/** 共振强度满分（默认 15 路全部命中）；箭头标签按 命中路数/15 折算百分比。可选 WaveTrend 不计入满分。 */
export const BUY_SELL_MAX_SCORE = 15

/** WaveTrend(10,21,4) 极值区。只在 ±level 以外发生金叉/死叉才出买卖点，与指标说明一致。 */
export const WAVE_TREND_EXTREME_LEVEL = 53

/**
 * 第 i 根是否为 WaveTrend 极值交叉。
 * 买：WT1 ≤ -level 且上穿 WT2；卖：WT1 ≥ +level 且下穿 WT2。未交叉或在区内钝化返回 null。
 */
export function waveTrendExtremeSide(wt1, wt2, i, level = WAVE_TREND_EXTREME_LEVEL) {
  if (i < 1 || !wt1 || !wt2) return null
  const v = wt1[i]
  const s = wt2[i]
  const p1 = wt1[i - 1]
  const p2 = wt2[i - 1]
  if (![v, s, p1, p2].every((x) => x != null && Number.isFinite(x))) return null
  if (v <= -level && p1 <= p2 && v > s) return 'buy'
  if (v >= level && p1 >= p2 && v < s) return 'sell'
  return null
}

/** 理由是否只含 WaveTrend 极值交叉。这类信号是均值回归，不套 MA20/MA144 顺势过滤。 */
export function isWaveTrendOnlyReasons(reasons) {
  return Array.isArray(reasons)
    && reasons.length > 0
    && reasons.every((r) => r === 'WT超卖金叉' || r === 'WT超买死叉')
}

/**
 * 「买卖点预测」多指标共振检测（纯因果：第 i 根只用 [0, i] 数据，无未来函数）
 *
 * 买点看「超卖修复 + 动量转强 + 趋势突破」，卖点看「超买衰竭 + 动量转弱 + 趋势破位」，各自 15 路信号，按五类分组：
 *  - 震荡组 osc：RSI(14) 上穿 30 / 下穿 70、KDJ(9) 低位金叉(K<35)/高位死叉(K>65)、CCI(20) 回穿 -100/+100
 *  - 动量组 mom：MACD(12,26,9) 金叉/死叉、TEMA(21,5) 斜率转向、TRIX(15) 斜率转向、
 *                ADX(14) 单根斜率上行且 DI+>DI- / 斜率下行且 DI+<DI-
 *  - 量价组 vol：收复/跌破均价线、放量（本根量 > 1.5 × 近 5 根均量）、
 *                MFI(14) 上穿 20 / 下穿 80（量加权 RSI）、CMF(20) 零轴翻转（转正=资金流入 / 转负=资金流出）
 *  - 趋势组 trend：Donchian(20) 通道突破/跌破（收盘越过上一根的 20 期极值，一次性事件后重新武装）、
 *                Supertrend(10,3) 方向翻转（-1→1 翻多 / 1→-1 翻空，一次性事件）、BBI(3,6,12,24) 收盘上穿/下穿
 *
 * 四类信号中前三类同源性强（RSI/KDJ/CCI 都是震荡指标，MACD/TEMA/TRIX 都派生自 EMA），
 * 因此采用「分组门控」而非纯计数：综合得分 >= minScore 且覆盖组数 >= minGroups 才算信号点，
 * 避免「MACD金叉 + TEMA斜率转正」这类同源双响被误判为强共振。ADX 由 Wilder 的 DI 平滑而来，
 * 与 EMA 族不同源，故加入动量组不产生同源冗余（实测箭头级不劣于原 8 路）。
 * 已知共线提示：MFI 即量加权 RSI，与震荡组「RSI 上穿30/下穿70」同构、常同根触发而分属两组，
 * 会让组覆盖计数轻度虚增（「RSI+MFI 同响」被计为两组）——若回测证实可合并为只计一组。
 *
 * 综合得分 = 共振窗口内命中的信号路数（等权计数，每路 1 分，满分 15）。
 * 第 15 路（2026-11 追加）：SMI 区域买卖点（独立摆动区组，routeId=smiZone）——
 * SMI 进入滚动 P20/P80 分位底部区域后上穿 Signal = 买 / 顶部区域后下穿 Signal = 卖，
 * 复用 smiZonePrimitive.js 的纯因果函数（smiZoneThresholds/computeSmiSignals，逐根窗口以 i 结尾、
 * 顺序状态机，无未来函数）。它是「区域武装 + 双确认」事件型信号，与 Donchian/Supertrend 的一次性
 * 事件语义一致。自动交易支持按路由勾选组合：routes 指定参与路由（null=全部）、mode 指定触发模式
 * （score=共振分数门槛 / any=任一路命中 / all=窗口内全部选中路由齐备），详见 @param opts。
 * 历史上曾按「各信号出现后 20 根均收益 − 基准」的实测边际定权（0.585~1.051、两侧合计 7.25），
 * 后经箭头级 A/B 验证：选择性对齐后加权与等权几乎等效（差异 ≤0.06pp、胜率 ≤0.4pp），
 * 权重的增益仅在连续刻度（更细的灵敏度步进），故 2026-09 简化为等权计数制。
 * 边际排序时代的关键结论依然约束信号集构成：单信号边际为负的 CCI/KDJ 必须保留——
 * 其价值在组内多样性（箭头级 A/B 已证：把 CCI 换成同属 EMA 派生的 TRIX 会让卖点标准档 +0.80%→+0.40%）。
 *
 * 滚动共振窗口：真实共振是先后到达的（震荡指标先转向、动量随后确认、量能最后放大），
 * 要求三类信号在同一根同时出现会几乎无信号（实测 1440 根真实噪声数据为 0 个）。
 * 故以 window 根滚动窗口累计命中，只要窗口内覆盖 minGroups 个组即视为共振；
 * 窗口只回看过去，不引入未来函数。
 *
 * 关于「贴近波段极值」：曾试过「极值快速通道」（本根创近 N 根新低/新高即放宽门控、把箭头落到
 * 该根），但实测显著降低准确率——创近 20 根新低的那根本质上多处于下跌途中而非波段底部，等于
 * 半山腰接飞刀（标准档胜率 50%→32%，前向 20 根均收益 +0.6%→-0.9%）。波段低点只能由随后的
 * 反转来确认，不做未来函数就必然滞后几根，故此处不做任何提前。
 *
 * 关于「其余指标」：把 calc.ts 内另约 30 个指标（SAR/一目/九转/Aroon/Coppock/溃疡指数/CHOP/
 * Supertrend/Keltner/ADX/ROC…）因果化后逐个实测前向 20 根超额边际，确有若干显著为正
 * （涨停 +0.66、CHOP<38.2且价在MA20上 +0.48、溃疡指数见顶回落 +0.37、九转买入计9 +0.27、
 * SAR翻多 +0.19；卖向 Aroon下穿且>70 +0.56、一目转换下穿基准 +0.49、Coppock下穿0 +0.41），
 * 但把它们作为**新增得分成员**加入信号集，在箭头级 A/B 中一律无增益、只稀释既有共振
 * （标准档买点超额 +0.11→+0.08/+0.04，提高阈值保持同等选择性后仍不占优），故不纳入信号集。
 * 唯一例外是 ADX 的「单根斜率 + DI 方向」（见上方 2026-09 追加说明）：它不是拐点事件，
 * 而是趋势强度的连续状态，箭头级 A/B 三档双向均不劣于原 8 路，故纳入动量组。
 * 真正有效的是把它们揭示的方向用作**顺势门控**（下述 MA20 门控），见实测数据。
 *
 * 顺势门控：买点候选须收在 MA20 上方、卖点候选须收在 MA20 下方（日K类周期）。
 * 实测（48 只 / 23.6 万根 / 2001-2026，前向 20 根超额、分段基准）标准档：
 * 买点 4097→3440 根、胜率 53.9%→54.9%、超额 +0.11%→+0.37%；卖点 4541→3690 根、
 * 48.4%→49.2%、+0.09%→+0.35%；灵敏/标准/严格三档双向全部改善，MA20 与 EMA21 效果相当，
 * 分时（5 分钟K）实测无增益，故 intraday 时不启用。
 *
 * 波动放大门控（仅卖点、仅日K类周期）：当日 ATR14 高于「近 250 根 ATR 均值」的 1.3 倍时不出卖点。
 * 实测（50 只 / 24.9 万根 / 2001-2026，前向 20 根超额、分段基准）标准档卖点：
 * 3787→2661 根、胜率 55.2%→56.4%、超额 +0.18%→+0.74%，且由「段1 正 / 段2 负」转为两段同号为正
 * （段1 +0.46%→+1.29%、段2 -0.07%→+0.29%）；灵敏（+0.39%→+0.86%）、严格（+0.02%→+0.58%）同向改善。
 * 阈值 1.3 是唯一未在样本内挑选的稳健取值：放宽到 1.4/1.5 改善减半、收紧到 1.2 只是多砍 8% 信号。
 * 正反两向样本外检验（用一段选规则、另一段验证）均通过：段1 选出「剔除波动放大」→ 段2 超额
 * -0.07%→+0.23%；段2 选出同一规则 → 段1 +0.46%→+1.56%。
 * 原因：波动放大阶段由情绪/趋势主导，均值回归型超买回落（CCI/RSI/KDJ 回穿）会踏空在趋势中继上。
 * 2026-09 复测（20 只 / 2.9 万根、前向 20 根）买点侧同样受害：ATR 比值 >1.3 的买点胜率仅 15%~33%，
 * 故买点质量门控（见下）同步纳入「波动平稳」条件（与卖点共用 1.3 阈值）。
 *
 * 状态门控（仅日K/周K等非分时周期）：用 CHOP(14) 区分「趋势 / 过渡 / 震荡」状态。
 * 实测（50 只 / 23.7 万根 / 2001-2026，前向 20 根超额、分段基准）A股日线由动量延续主导：
 * 买点在趋势市（CHOP<45）三档超额 +0.85%/+0.97%/+0.64%（无门控仅 +0.23%/+0.30%/+0.32%），
 * 而震荡市（CHOP>61.8）买点为 +0.00%/+0.07%/-0.59% —— 「震荡市低吸」在日线上更差，故买点只留趋势市；
 * 卖点在趋势市（CHOP<38.2）+1.33%/+1.69%/+1.50%、震荡市（CHOP>61.8）+1.14%/+1.40%/+1.38%，
 * 而过渡区（38.2~61.8）仅 +0.90%，故卖点排除过渡区、取 CHOP 两侧极值。
 * 把基线阈值提到相同箭头数后超额仅 +0.33%~0.36%，说明增益来自状态识别而非「变严格」；
 * 三档双向两段同号为正，CHOP 窗口不足（值 null）时不拦截。分时周期未验证，不启用。
 *
 * 买点质量门控（仅日K类周期，2026-09 调优）：「杠铃」双分支，动量或反转其一成立——
 *   动量分支 = 波动平稳（atrRatio<1.3，与卖点同阈值）&& 60 日涨幅 ≤15%（不追过度延伸）
 *              && RSI14 ≥50（动量确认）&& 收盘不低于 MA250（年线上方才顺势做多）；
 *   反转分支 = 收盘较 MA250 贴水 ≥5%（深跌后已收复 MA20 的企稳反弹，吃超跌修复）。
 * 实测（20 只 / 2.86 万根、前向 20 根；前 ~3.4 年训练段选参，后一年为样本外验证段）：
 *   训练段买胜率 49.0%→60.8%（n 255→130）、均收益 +0.92%→+2.73%，前后两半 58.6%/63.3% 稳定；
 *   验证段（弱市年，全池基准涨占比 42.4%）胜率 41.5%→47.6%、均收益 -0.61%→+0.95%；
 *   上一验证段（牛市年）胜率 56.7%→80.0%、超额 +1.51%→+6.96pp；leave-one-out 无单股依赖。
 *   注意：纯动量分支（无反转分支）在弱市验证段胜率仅 36%——反转分支是弱市对冲，勿删。
 *   各条件窗口不足（null）时该条件放行（与 MA20/CHOP 惯例一致）；分钟周期不启用。
 *
 * 卖点确认门控（仅日K类周期，2026-09 调优）：当根收盘须低于前根（阴跌确认）且 RSI14 ≤50
 * （须处弱势区），避免在强势整理中过早离场。实测同上：训练段卖胜率 55.3%→58.7%（n 161→126）、
 * 前后两半 58.2%/58.9%；验证段 71.9%→74.1%。RSI 窗口不足时放行。
 *
 * 箭头落点：固定在信号首次确认的那根 K 线（簇起点），价格取该根的 low（买）/ high（卖）。
 * 不做极值回填——回填会把箭头画到信号出现之前的几根 K 线上。
 *
 * 跨方向不设约束：买卖点各自独立聚类（同类 minGap 合并），不要求「卖点高于前一个买点、
 * 买点低于前一个卖点」，也不限制买卖点之间的间隔。原先的交替校验会把「下跌中跌破上一个买点」
 * 这类真实信号丢掉（该卖点价格低于前一个买点），故已移除。
 *
 * @param {number[]} highs 最高价序列
 * @param {number[]} lows 最低价序列
 * @param {number[]} closes 收盘价序列
 * @param {number[]} vols 成交量序列
 * @param {{minScore?:number,minGroups?:number,minGap?:number,window?:number,sellWindow?:number,dayKeys?:string[]|null,intraday?:boolean,routes?:string[]|null,mode?:'score'|'any'|'all'}} [opts]
 *   minScore 命中最少信号路数（等权计数，每路 1 分、满分 15，三档 4/6/7）；minGroups 需覆盖的信号组数（默认 2；取 3 会强制
 *   卖点依赖卖向边际为负的「放量」信号，实测更差，勿改回 3）；minGap 同类聚类间距；
 *   window 买点共振累计窗口根数；sellWindow 卖点共振累计窗口根数（更短=确认更快，默认 2）；
 *   dayKeys 与序列等长的交易日键（分钟周期传入以启用当日累计均价线）；intraday 是否分钟周期；
 *   routes 参与共振的路由 id 数组（BUY_SELL_ROUTES 的子集；null/空 = 全部 15 路，不含可选 waveTrend）；
 *   mode 组合触发模式：'score' 共振分数≥minScore（默认，只统计选中路由）/ 'any' 任一选中路由命中即出信号
 *   （needScore=1、不要求组覆盖，适合单指标实操）/ 'all' 窗口内全部选中路由齐备（忽略 minScore/minGroups，
 *   路由越多信号越稀疏）。三种模式下 MA20/ATR/CHOP/质量等位置级门控对 15 路共振保留；
 *   窗口内只有 WaveTrend 极值交叉时跳过这些顺势门控（超卖金叉常在均线下方）
 * @returns {{buys:Array,sells:Array}} 每项 { i, price, score, reasons: string[] }
 */
export function buySellPointsValues(highs, lows, closes, vols, {
  minScore = 6,
  minGroups = 2,
  minGap = 5,
  window = 4,
  sellWindow = 2,
  dayKeys = null,
  intraday = false,
  routes = null,
  mode = 'score',
} = {}) {
  const len = closes.length
  const empty = { buys: [], sells: [] }
  if (len < 30) return empty

  // 路由组合：active = 选中的路由集合（null = 全部 15 路，不含可选 waveTrend）。
  // 采集层按路由过滤，窗口累计/聚类/理由自然只含选中路由。mode 见 @param opts
  const active = Array.isArray(routes) && routes.length ? new Set(routes) : null
  const wantWaveTrend = !!(active && active.has('waveTrend'))
  const isAny = mode === 'any'
  const isAll = mode === 'all'
  // 命中入组 helper：统一追加 routeId 并按选中路由过滤（hit = [组别, 标签, 1, routeId]）
  const pushHit = (arr, group, label, routeId) => {
    if (!active || active.has(routeId)) arr.push([group, label, 1, routeId])
  }

  // SMI 区域买卖点（第 15 路，摆动区组）：仅选中 smiZone 时计算。
  // smiZoneThresholds 逐根滚动窗口以 i 结尾、computeSmiSignals 顺序状态机，均为纯因果，无未来函数
  let smiBuySet = null
  let smiSellSet = null
  if (!active || active.has('smiZone')) {
    const { smi, signal } = smiValues(highs, lows, closes)
    const th = smiZoneThresholds(smi)
    const smiSig = computeSmiSignals(smi, signal, th.bottoms, th.tops)
    smiBuySet = new Set(smiSig.buys)
    smiSellSet = new Set(smiSig.sells)
  }

  const rsi = rsiBundle(closes, 14)
  const { K, D } = kdjBundle(highs, lows, closes, 9)
  const { dif, dea } = macdBundle(closes)
  // TEMA 通道改用「ATR 标准化的回归斜率速度」（temaVelocityBundle）：比原「EMA(5) 平滑一阶差分」
  // 更低噪声、更低滞后、尺度无关，零轴穿越更干净（仍与 TRIX/MACD 同属动量组，不新增路数）。
  const { vel: temaVel } = temaVelocityBundle(highs, lows, closes, { period: 21, slopePeriod: 3 })
  const trixSlope = trixSlopeValues(closes, 15)
  const cci = cciValues(highs, lows, closes, 20)
  const { adx, diP, diM } = adxValues(highs, lows, closes, 14)
  // 分钟周期用「当日累计均价线」（分时本义），日K类周期沿用滚动 20 根 VWAP
  const vwap = (intraday && Array.isArray(dayKeys) && dayKeys.length === len)
    ? cumulativeVwapByDay(highs, lows, closes, vols, dayKeys)
    : vwapValues(highs, lows, closes, vols, 20)
  const volMa = smaValues(vols, 5)
  const crossUp = (arr, i, lv) => arr[i] != null && arr[i - 1] != null && arr[i] > lv && arr[i - 1] <= lv
  const crossDown = (arr, i, lv) => arr[i] != null && arr[i - 1] != null && arr[i] < lv && arr[i - 1] >= lv
  const slopeUp = (i) => temaVel[i] != null && temaVel[i - 1] != null && temaVel[i] > 0 && temaVel[i - 1] <= 0
  const slopeDown = (i) => temaVel[i] != null && temaVel[i - 1] != null && temaVel[i] < 0 && temaVel[i - 1] >= 0
  const trixUp = (i) => trixSlope[i] != null && trixSlope[i - 1] != null && trixSlope[i] > 0 && trixSlope[i - 1] <= 0
  const trixDown = (i) => trixSlope[i] != null && trixSlope[i - 1] != null && trixSlope[i] < 0 && trixSlope[i - 1] >= 0
  const adxUpBar = (i) => adx[i] != null && adx[i - 1] != null && adx[i] > adx[i - 1]
  const adxDownBar = (i) => adx[i] != null && adx[i - 1] != null && adx[i] < adx[i - 1]
  // 趋势组：Donchian(20) 通道突破/跌破。通道含当根，故与「上一根的通道值」比较：
  // 突破=本根收在上一根的 20 期最高价之上，且前一根尚未收在其自身 20 期最高价之上
  //（一次性事件，突破后重新武装，避免趋势延续段每根都加分把「事件」变成「状态」）
  const don = donchianChannelValues(highs, lows, 20)
  const donBreakUp = (i) => don.upper[i - 1] != null && don.upper[i - 2] != null
    && closes[i] > don.upper[i - 1] && closes[i - 1] <= don.upper[i - 2]
  const donBreakDown = (i) => don.lower[i - 1] != null && don.lower[i - 2] != null
    && closes[i] < don.lower[i - 1] && closes[i - 1] >= don.lower[i - 2]
  // 量价组扩路：MFI(14) 超卖回升上穿 20（买）/ 超买回落下穿 80（卖）——量加权 RSI，比 RSI 多量维度；
  // CMF(20) CLV 资金流向零轴翻转（转正=流入占优 买 / 转负=流出占优 卖），均为一次性穿越事件
  const mfi = mfiValues(highs, lows, closes, vols, 14)
  const cmf = cmfValues(highs, lows, closes, vols, 20)
  // 趋势组扩路：Supertrend(10,3) 方向翻转（-1→1 买 / 1→-1 卖，一次性事件；ATR 未就绪时 direction=0 不触发）；
  // BBI(3,6,12,24) 收盘上穿/下穿（多均线聚合的多空分界，一次性穿越事件）
  const { direction: stDir } = supertrendValues(highs, lows, closes, 10, 3)
  const stFlipUp = (i) => stDir[i] === 1 && stDir[i - 1] === -1
  const stFlipDown = (i) => stDir[i] === -1 && stDir[i - 1] === 1
  const bbi = bbiValues(closes)
  const bbiUp = (i) => bbi[i] != null && bbi[i - 1] != null && closes[i] > bbi[i] && closes[i - 1] <= bbi[i - 1]
  const bbiDown = (i) => bbi[i] != null && bbi[i - 1] != null && closes[i] < bbi[i] && closes[i - 1] >= bbi[i - 1]
  // WaveTrend(10,21,4) 极值交叉：仅显式勾选时计算。超卖区金叉=买，超买区死叉=卖。
  const wave = wantWaveTrend ? waveTrendValues(highs, lows, closes, 10, 21, 4) : null

  // 逐根采集命中：组别 0=震荡(osc) 1=动量(mom) 2=量价(vol) 3=趋势(trend) 4=摆动区(zone)，
  // 等权计数（每路 1 分）；hit 第 4 元素为 routeId（面板路由勾选与组合模式用）
  const buyHits = new Array(len)
  const sellHits = new Array(len)
  for (let i = 1; i < len; i++) {
    const volOk = volMa[i] != null && volMa[i] > 0 && vols[i] > volMa[i] * 1.5

    const b = []
    if (crossUp(rsi, i, 30)) pushHit(b, 0, 'RSI上穿30', 'rsiCross')
    if (K[i] != null && D[i] != null && K[i - 1] != null && D[i - 1] != null && K[i] > D[i] && K[i - 1] <= D[i - 1] && K[i] < 35) pushHit(b, 0, 'KDJ低位金叉', 'kdjCross')
    if (crossUp(cci, i, -100)) pushHit(b, 0, 'CCI回穿-100', 'cciCross')
    if (dif[i] != null && dea[i] != null && dif[i - 1] != null && dea[i - 1] != null && dif[i] > dea[i] && dif[i - 1] <= dea[i - 1]) {
      pushHit(b, 1, dif[i] < 0 ? 'MACD零轴下金叉' : 'MACD金叉', 'macdCross')
    }
    if (slopeUp(i)) pushHit(b, 1, 'TEMA斜率转正', 'temaSlope')
    if (trixUp(i)) pushHit(b, 1, 'TRIX斜率转正', 'trixSlope')
    if (adxUpBar(i) && diP[i] > diM[i]) pushHit(b, 1, 'ADX转强(DI+>DI-)', 'adxSlope')
    if (vwap[i] != null && vwap[i - 1] != null && closes[i] > vwap[i] && closes[i - 1] <= vwap[i - 1]) pushHit(b, 2, intraday ? '收复均价线' : '收复VWAP', 'vwapCross')
    if (volOk) pushHit(b, 2, '放量', 'volSpike')
    if (crossUp(mfi, i, 20)) pushHit(b, 2, 'MFI上穿20', 'mfiCross')
    if (crossUp(cmf, i, 0)) pushHit(b, 2, 'CMF转正', 'cmfZero')
    if (donBreakUp(i)) pushHit(b, 3, '突破20期高', 'donBreak')
    if (stFlipUp(i)) pushHit(b, 3, '趋势翻多', 'stFlip')
    if (bbiUp(i)) pushHit(b, 3, '上穿BBI', 'bbiCross')
    if (smiBuySet && smiBuySet.has(i)) pushHit(b, 4, 'SMI底部区转强', 'smiZone')
    if (wave && waveTrendExtremeSide(wave.wt1, wave.wt2, i) === 'buy') b.push([4, 'WT超卖金叉', 1, 'waveTrend'])
    buyHits[i] = b

    const s = []
    if (crossDown(rsi, i, 70)) pushHit(s, 0, 'RSI下穿70', 'rsiCross')
    if (K[i] != null && D[i] != null && K[i - 1] != null && D[i - 1] != null && K[i] < D[i] && K[i - 1] >= D[i - 1] && K[i] > 65) pushHit(s, 0, 'KDJ高位死叉', 'kdjCross')
    if (crossDown(cci, i, 100)) pushHit(s, 0, 'CCI回穿+100', 'cciCross')
    if (dif[i] != null && dea[i] != null && dif[i - 1] != null && dea[i - 1] != null && dif[i] < dea[i] && dif[i - 1] >= dea[i - 1]) {
      pushHit(s, 1, dif[i] > 0 ? 'MACD零轴上死叉' : 'MACD死叉', 'macdCross')
    }
    if (slopeDown(i)) pushHit(s, 1, 'TEMA斜率转负', 'temaSlope')
    if (trixDown(i)) pushHit(s, 1, 'TRIX斜率转负', 'trixSlope')
    if (adxDownBar(i) && diP[i] < diM[i]) pushHit(s, 1, 'ADX转弱(DI+<DI-)', 'adxSlope')
    if (vwap[i] != null && vwap[i - 1] != null && closes[i] < vwap[i] && closes[i - 1] >= vwap[i - 1]) pushHit(s, 2, intraday ? '跌破均价线' : '跌破VWAP', 'vwapCross')
    if (volOk) pushHit(s, 2, '放量', 'volSpike')
    if (crossDown(mfi, i, 80)) pushHit(s, 2, 'MFI下穿80', 'mfiCross')
    if (crossDown(cmf, i, 0)) pushHit(s, 2, 'CMF转负', 'cmfZero')
    if (donBreakDown(i)) pushHit(s, 3, '跌破20期低', 'donBreak')
    if (stFlipDown(i)) pushHit(s, 3, '趋势翻空', 'stFlip')
    if (bbiDown(i)) pushHit(s, 3, '下穿BBI', 'bbiCross')
    if (smiSellSet && smiSellSet.has(i)) pushHit(s, 4, 'SMI顶部区转弱', 'smiZone')
    if (wave && waveTrendExtremeSide(wave.wt1, wave.wt2, i) === 'sell') s.push([4, 'WT超买死叉', 1, 'waveTrend'])
    sellHits[i] = s
  }

  // 顺势门控（仅日K类周期）：买点须收在 MA20 上方、卖点须收在 MA20 下方。
  // 实测（48 只 / 23.6 万根，前向 20 根超额、分段基准）三档双向均改善，故对日K类周期启用；
  // 分钟周期（intraday）实测无增益（箭头数腰斩、质量持平或略差），不启用。
  const ma20 = intraday ? null : smaValues(closes, 20)
  const trendOk = (i, buy) => !ma20 || ma20[i] == null
    || (buy ? closes[i] > ma20[i] : closes[i] < ma20[i])

  // 波动放大门控（仅卖点、仅日K类周期）：当日 ATR14 >= 近 250 根 ATR 均值 × 1.3 时不出卖点。
  // 基准波动只用「过去 250 根（不含当根）」，故无未来函数；窗口不足 250 根时不拦截。
  // 实测见函数头注释：三档卖点超额均改善，且正反两向样本外检验通过；买点侧实测不受影响，不设门控。
  const ATR_VOL_RATIO = 1.3
  const atr14 = intraday ? null : atrValues(highs, lows, closes, 14)
  let atrRatio = null
  if (atr14) {
    atrRatio = new Array(len).fill(null)
    let sum = 0
    let cnt = 0
    for (let i = 0; i < len; i++) {
      if (i > 0 && atr14[i - 1] != null) { sum += atr14[i - 1]; cnt++ }
      const drop = i - 1 - 250
      if (drop >= 0 && atr14[drop] != null) { sum -= atr14[drop]; cnt-- }
      if (cnt >= 250 && sum > 0 && atr14[i] != null) atrRatio[i] = atr14[i] / (sum / cnt)
    }
  }
  const calmOk = (i) => !atrRatio || atrRatio[i] == null || atrRatio[i] < ATR_VOL_RATIO

  // 状态门控（仅日K/周K等非分时周期）：用 CHOP(14) 区分「趋势 / 过渡 / 震荡」状态。
  // 实测（50 只 / 23.7 万根，前向 20 根超额、分段基准）A股日线是动量延续主导，而非均值回归：
  //   买点在趋势市（CHOP<45）超额 +0.85%/+0.97%/+0.64%（灵敏/标准/严格），无门控仅 +0.23%/+0.30%/+0.32%；
  //   震荡市买点（CHOP>61.8）为 +0.00%/+0.07%/-0.59% —— 「震荡市低吸」在日线上反而更差，故买点只留趋势市。
  //   卖点在趋势市（CHOP<38.2）+1.33%/+1.69%/+1.50%、震荡市（CHOP>61.8）+1.14%/+1.40%/+1.38%，
  //   而过渡区（38.2~61.8）仅 +0.90%，故卖点排除过渡区、取 CHOP 两侧极值。
  // 把基线阈值提到相同箭头数后超额仅 +0.33%~0.36%，说明增益来自状态识别而非「变严格」。
  // 三档双向两段同号为正；CHOP 窗口不足时（值为 null）不拦截。
  const CHOP_TREND = 45
  const CHOP_OSC = 61.8
  const chop14 = intraday ? null : chopValues(highs, lows, closes, 14)
  const regimeBuyOk = (i) => !chop14 || chop14[i] == null || chop14[i] < CHOP_TREND
  const regimeSellOk = (i) => !chop14 || chop14[i] == null
    || chop14[i] < 38.2 || chop14[i] > CHOP_OSC

  // 买点质量门控（仅日K类周期）：「杠铃」双分支（动量 OR 反转），实测与设计说明见函数头注释。
  // 各条件窗口不足（null）时该条件放行；分钟周期不启用（与 MA20/CHOP/ATR 门控一致）。
  const BUY_MOMO60_MAX = 0.15
  const BUY_RSI_MIN = 50
  const BUY_DMA250_MIN = 0
  const BUY_DMA250_MAX = -0.05
  const ma250 = intraday ? null : smaValues(closes, 250)
  const buyQualityOk = (i) => {
    if (intraday) return true
    const m60 = i >= 60 && closes[i - 60] > 0 ? closes[i] / closes[i - 60] - 1 : null
    const d250 = ma250 && ma250[i] != null && ma250[i] > 0 ? closes[i] / ma250[i] - 1 : null
    const momentumOk = calmOk(i)
      && (m60 == null || m60 <= BUY_MOMO60_MAX)
      && (rsi[i] == null || rsi[i] >= BUY_RSI_MIN)
      && (d250 == null || d250 >= BUY_DMA250_MIN)
    const contrarianOk = d250 != null && d250 <= BUY_DMA250_MAX
    return momentumOk || contrarianOk
  }

  // 卖点确认门控（仅日K类周期）：当根收盘须低于前根（阴跌确认）且 RSI14 ≤50（弱势区），
  // 避免在强势整理中过早离场；RSI 窗口不足（null）时放行。实测见函数头注释。
  const SELL_RSI_MAX = 50
  const sellConfirmOk = (i) => intraday
    || (i > 0 && closes[i] < closes[i - 1] && (rsi[i] == null || rsi[i] <= SELL_RSI_MAX))

  // 滚动窗口累计命中 → 共振候选（窗口只回看过去）
  // 卖点用更短的共振窗口（默认 2 根）：卖点信号全是「转折确认型」，窗口越长确认越晚。
  // 实测（50 只 / 23.7 万根 / 2001-2026，前向 20 根超额、分段基准）卖点窗口由 4 收窄到 2：
  //   标准档 超额 +1.42%→+1.53%（段2 +1.08%→+1.51%）、箭头相对局部顶点滞后 6.03→5.45 根、
  //   峰值折让 5.42%→4.72%；灵敏档 +1.15%→+1.09%（两段各 +1.09%）；严格档 +1.39%→+1.76%。
  //   代价是箭头数减少（标准档 3331→1401），可用灵敏度档位补回。买点窗口实测收窄到 2 根无改善，保持 4 根。
  const w = Math.max(1, window)
  const wSell = Math.max(1, sellWindow)
  const candBuys = []
  const candSells = []
  // 组合模式判定（三模式统一保留 MA20/ATR/CHOP/质量等位置级门控，它们与路由组合正交）：
  // - score（默认）：共振分数 >= minScore 且覆盖 >= minGroups（只统计选中路由的命中）
  // - any：任一选中路由命中即过分数关（needScore=1、不要求组覆盖），适合单指标实操
  // - all：窗口内全部选中路由齐备（忽略 minScore/minGroups，路由覆盖已蕴含路数与组数）
  const needScore = isAny ? 1 : minScore
  const needGroups = isAny ? 1 : minGroups
  const allRoutesOk = (win) => {
    if (!isAll || !active) return true
    for (const r of active) if (!win.routeIds.has(r)) return false
    return true
  }
  // 窗口里只有 WaveTrend 极值交叉时，这是均值回归事件：日K 的 MA20/CHOP/质量门控会把超卖金叉滤掉。
  const waveTrendOnly = (win) => win.routeIds.size === 1 && win.routeIds.has('waveTrend')
  for (let i = Math.max(w, wSell); i < len; i++) {
    const b = collectWindowHits(buyHits, i, w)
    const buyGate = waveTrendOnly(b) || (trendOk(i, true) && regimeBuyOk(i) && buyQualityOk(i))
    if (b.score >= needScore && b.groups >= needGroups && allRoutesOk(b) && buyGate) candBuys.push({ i, ...b })
    const s = collectWindowHits(sellHits, i, wSell)
    const sellGate = waveTrendOnly(s) || (trendOk(i, false) && calmOk(i) && regimeSellOk(i) && sellConfirmOk(i))
    if (s.score >= needScore && s.groups >= needGroups && allRoutesOk(s) && sellGate) candSells.push({ i, ...s })
  }

  // 聚类（同类信号在 minGap 内合并为一簇）
  const clusters = []
  buildClusters(candBuys, true, minGap, clusters)
  buildClusters(candSells, false, minGap, clusters)
  clusters.sort((a, b) => a.start - b.start)

  // 落点固定在信号首次确认的那根 K 线（簇起点），不向前回填极值：
  // 信号在最新一根 K 线上确认时，箭头必须就画在该跟上，否则会出现
  // 「新信号出现、箭头却标在之前几根 K 线」的错位。
  // 不做跨方向的交替校验：卖点低于前一个买点、或买卖点相邻时同样保留，
  // 否则「下跌中跌破了上一个买点」这类真实信号会被丢掉。
  const picked = clusters.map(cl => ({
    i: cl.start,
    price: cl.buy ? lows[cl.start] : highs[cl.start],
    score: cl.score,
    reasons: cl.reasons,
    buy: cl.buy,
  }))

  return {
    buys: picked.filter(p => p.buy).map(({ buy, ...rest }) => rest),
    sells: picked.filter(p => !p.buy).map(({ buy, ...rest }) => rest),
  }
}

/**
 * OKX 全市场上升趋势扫描（最后一根收盘时点的「状态」判定，供交易面板「趋势扫描」工具用）。
 * 5 路趋势证据等权计分（0~5），满足 >= 4 视为「明显上升趋势」：
 *  1. 多头排列：close > MA20 > MA60
 *  2. 均线向上：MA20 较 5 根前上行（斜率比较降噪，不看单根抖动）
 *  3. Supertrend(10,3) 方向为多（direction=1，趋势跟踪确认）
 *  4. ADX(14) >= 25 且 +DI > -DI（趋势市且多头力量占优）
 *  5. 通道上半区：close >= Donchian(20) 中轨 ((20期高+20期低)/2)
 * 与买卖点共振（buySellPointsValues）互不依赖：那是「择时事件」检测，这是「当前状态」快照；
 * 无未来函数：全部条件只用截至最后一根的数据。
 *
 * @param {number[]} highs 最高价序列（升序）
 * @param {number[]} lows 最低价序列
 * @param {number[]} closes 收盘价序列
 * @returns {null|{score:number,checks:Object,adx:number,diP:number,diM:number,close:number,pct:number,ma20:number,ma60:number,donUpper:number,donLower:number,roomToHigh:number}}
 *   score 0~5；checks 五路明细；roomToHigh = 到 20 期高点的剩余空间（donUpper/close-1，>=0，0=恰在最高）。
 *   根数 < 70（MA60+ADX 平滑期）返回 null。
 */
export function okxUptrendScan(highs, lows, closes) {
  const n = closes.length
  if (n < 70) return null
  const i = n - 1
  const ma20 = smaValues(closes, 20)
  const ma60 = smaValues(closes, 60)
  const { adx, diP, diM } = adxValues(highs, lows, closes, 14)
  const { direction } = supertrendValues(highs, lows, closes, 10, 3)
  const don = donchianChannelValues(highs, lows, 20)
  const maAlign = ma20[i] != null && ma60[i] != null && closes[i] > ma20[i] && ma20[i] > ma60[i]
  const maRising = ma20[i] != null && ma20[i - 5] != null && ma20[i] > ma20[i - 5]
  const stLong = direction[i] === 1
  const adxTrend = adx[i] != null && adx[i] >= 25 && diP[i] != null && diM[i] != null && diP[i] > diM[i]
  const donMid = don.upper[i] != null && don.lower[i] != null ? (don.upper[i] + don.lower[i]) / 2 : null
  const upperHalf = donMid != null && closes[i] >= donMid
  const score = [maAlign, maRising, stLong, adxTrend, upperHalf].filter(Boolean).length
  return {
    score,
    checks: { maAlign, maRising, stLong, adxTrend, upperHalf },
    adx: adx[i],
    diP: diP[i],
    diM: diM[i],
    close: closes[i],
    pct: closes[i - 1] > 0 ? closes[i] / closes[i - 1] - 1 : 0,
    ma20: ma20[i],
    ma60: ma60[i],
    donUpper: don.upper[i],
    donLower: don.lower[i],
    roomToHigh: don.upper[i] > 0 ? don.upper[i] / closes[i] - 1 : null,
  }
}

/** 累计窗口内的命中：按信号名去重（避免同源信号在窗口内重复计分），返回命中路数（等权得分）、覆盖组数、理由与路由 id 集合 */
function collectWindowHits(hitsByBar, i, w) {
  const labels = new Map()
  for (let k = Math.max(0, i - w + 1); k <= i; k++) {
    const hits = hitsByBar[k]
    if (!hits) continue
    for (const h of hits) if (!labels.has(h[1])) labels.set(h[1], h)
  }
  const groups = new Set()
  const routeIds = new Set()
  let score = 0
  for (const h of labels.values()) {
    groups.add(h[0])
    score += h[2]
    if (h[3]) routeIds.add(h[3])
  }
  return {
    score: Math.round(score * 100) / 100,
    groups: groups.size,
    reasons: Array.from(labels.keys()),
    routeIds,
  }
}

/** 时序聚类：minGap 根以内的同类候选归为一簇，评分与理由取簇起点（即箭头所在那根 K 线） */
function buildClusters(cands, buy, minGap, out) {
  let cur = null
  for (const c of cands) {
    if (!cur || c.i - cur.end > minGap) {
      if (cur) out.push(cur)
      cur = { buy, start: c.i, end: c.i, score: c.score, reasons: c.reasons }
    } else {
      cur.end = c.i
    }
  }
  if (cur) out.push(cur)
}

/**
 * 当日累计均价线（分时 VWAP）：按交易日分组，日内累计 典型价×量 / 累计量
 * 开盘前 warmup 根不输出（此时均价≈现价，穿越无意义）
 */
function cumulativeVwapByDay(highs, lows, closes, vols, dayKeys, warmup = 5) {
  const out = []
  let start = 0
  for (let i = 1; i <= closes.length; i++) {
    if (i < closes.length && dayKeys[i] === dayKeys[start]) continue
    const day = a => a.slice(start, i)
    const line = taValues(taVwap, { high: day(highs), low: day(lows), close: day(closes), volume: day(vols) })
    // 当日尚无成交时 TA-Lib 输出 0
    out.push(...onPrice(line, day(closes)).map((v, k) => (k >= warmup - 1 && v > 0 ? v : null)))
    start = i
  }
  return out
}
