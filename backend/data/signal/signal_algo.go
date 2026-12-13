package signal

/**
 * 买卖点共振算法（Go 版）——与前端 kline/calc.ts 的 buySellPointsValues 逐行同口径。
 *
 * 背景：图上箭头与监控流水由前端 TS 算法负责（单一实现原则）；本包专为「全市场扫描器」
 * （market_signal_scanner.go）服务——几千只票批量打分不可能逐只走前端绑定调用，
 * 故在 Go 侧复刻一份完全相同的算法。口径与 TS 版保持逐行对齐，任何一侧调整必须两侧同步。
 *
 * 约定：无效值用 NaN 表示（对应 TS 版数组里的 null/undefined），判断统一走 isNaN。
 * 15 路基础信号分五组：0=震荡(osc) 1=动量(mom) 2=量价(vol) 3=趋势(trend) 4=摆动区(zone，SMI 区域事件独立组)，等权计数、分组门控，
 * 详见 TS 版函数头注释（此处不重复粘贴长注释）。
 *
 * 4 路扩展信号（仅日K类周期启用，前端图表侧以指标信号展示，此处接入共振打分）：
 *   BIAS 乖离率（组0，前端 biasValues）、K线形态（组0，candlePatternsValues）、
 *   获利盘比例（组2，chip.ts profitRatioSeries）、多周期共振（组3，multiTimeframe.ts mtfScoreBundle）。
 * 扩展启用时满分 15→19，命中门限按 19/15 等比放大以保持灵敏度档位语义。
 * RS 相对强度需逐只拉基准指数数据，全市场扫描成本过高，不接入打分。
 *
 * 实现按文件拆分：signal_algo_basic.go（基础指标）、signal_algo_score.go（扩展评分维度）、
 * signal_algo_buysell.go（共振打分主算法）。
 */
