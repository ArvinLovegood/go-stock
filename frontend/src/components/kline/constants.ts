export const CLR_RISE = '#ef5350'
export const CLR_FALL = '#26a69a'

export const DAILY_LIKE_KLT = new Set(['101', '102', '103', '104', '106'])
export const CN_TZ = 'Asia/Shanghai'

export const HISTORY_PAGE_SIZE = 400
export const BARS_BEFORE_LOAD_MORE = 45
export const DEFAULT_VISIBLE_BARS = 180
export const DEFAULT_RIGHT_LOGICAL_GAP = 18
export const SHOW_CHIP_TOOLBAR_BUTTON = false

// 复权类型：qfq=前复权（默认）、hfq=后复权、none=不复权
// 仅日K及更长周期（DAILY_LIKE_KLT）有效；分时周期传空串走各数据源默认行为
export const DEFAULT_ADJUST = 'qfq'
export const ADJUST_OPTIONS = [
  { value: 'qfq', label: '前复权' },
  { value: 'hfq', label: '后复权' },
  { value: 'none', label: '不复权' },
]

/**
 * 买卖点共振档位：命中的信号路数（等权计数，每路 1 分）>= minScore，且需覆盖 minGroups 个信号组（震荡/动量/量价/趋势/摆动区）。
 * 15 路信号集（震荡组 CCI/RSI/KDJ、动量组 MACD/TEMA/TRIX/ADX、量价组 均价线/放量/MFI/CMF、趋势组 Donchian/Supertrend/BBI、
 * 摆动区组 SMI区域买卖点）下，minGroups 统一取 2：
 * 实测要求覆盖 3 组会强制「放量」共振，而放量的卖向边际为负（-0.42%），标准档卖点超额变差；故三档同用 2 组、仅以路数阈值区分。
 * 9 路构成时代的 3/4/5 路（对应原加权制 2/3/4 分档）实测卖侧三档持平或改善；2026-10 扩至 14 路后
 * 按相同百分比口径重定为 4/6/7（≈29%/43%/50%），2026-11 并入第 15 路 SMI 后档位值保持 4/6/7 不变
 * （旧 localStorage 档位校验依赖这三个值，百分比口径略变灵敏），15 路构成尚未做箭头级 A/B 复核。
 * 图表与后台信号监控共用，避免两处档位定义漂移。
 */
export const BUY_SELL_SCORE_OPTIONS = [
  { value: 4, label: '灵敏', minScore: 4, minGroups: 2 },
  { value: 6, label: '标准', minScore: 6, minGroups: 2 },
  { value: 7, label: '严格', minScore: 7, minGroups: 2 },
]

export const INTERVALS = [
  { klt: '1', label: '1分', limit: 1000 },
  { klt: '3', label: '3分', limit: 600, contractsOnly: true },
  { klt: '5', label: '5分', limit: 600 },
  { klt: '15', label: '15分', limit: 500 },
  { klt: '30', label: '30分', limit: 500 },
  { klt: '60', label: '60分', limit: 500 },
  // 2H / 4H / 6H / 8H / 12H 仅合约（OKX / 币安 / Bitget）支持，与交易面板周期对齐；非合约标的不展示
  { klt: '120', label: '2H', limit: 300, contractsOnly: true },
  { klt: '240', label: '4H', limit: 300, contractsOnly: true },
  { klt: '360', label: '6H', limit: 300, contractsOnly: true },
  { klt: '480', label: '8H', limit: 240, contractsOnly: true },
  { klt: '720', label: '12H', limit: 300, contractsOnly: true },
  { klt: '101', label: '日K', limit: 800 },
  { klt: '102', label: '周K', limit: 520 },
  { klt: '103', label: '月K', limit: 240 },
  { klt: '104', label: '季K', limit: 120 },
  { klt: '106', label: '年K', limit: 40 },
]
