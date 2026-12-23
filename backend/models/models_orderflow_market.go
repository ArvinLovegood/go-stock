package models

// OrderFlowMarketDaily 全市场订单流日报聚合行（盘后定时任务落 DuckDB orderflow_market_daily 表）。
// 口径与 K 线弹窗「订单流」一致（aggregateOrderFlow）：
//   - 买/卖量为主动买/主动卖量（手），中性单不计入方向但计入成交额与笔数
//   - 大单按动态阈值（近20日均单笔成交额×2，下限1万，无缓存历史回退50万），
//     同一交易日全市场执行时各股阈值不同，big_net_amount 为该股当日口径
//   - big_net_ratio = 大单净买额 / 总成交额（吸筹强度，剔除规模影响）
type OrderFlowMarketDaily struct {
	TradeDate     string  `json:"tradeDate"`
	StockCode     string  `json:"stockCode"` // 6 位代码
	StockName     string  `json:"stockName"`
	BuyVol        int64   `json:"buyVol"`
	SellVol       int64   `json:"sellVol"`
	DeltaVol      int64   `json:"deltaVol"`
	TotalAmount   float64 `json:"totalAmount"`
	BigBuyAmount  float64 `json:"bigBuyAmount"`
	BigSellAmount float64 `json:"bigSellAmount"`
	BigNetAmount  float64 `json:"bigNetAmount"`
	BigNetRatio   float64 `json:"bigNetRatio"`
	BigBuyCount   int64   `json:"bigBuyCount"`
	BigSellCount  int64   `json:"bigSellCount"`
	TickCount     int64   `json:"tickCount"`
}

// OrderFlowJobStatus 订单流盘后任务执行状态（前端轮询展示实时进度）。
// Phase 取值：idle / collecting（采集逐笔）/ saving（DuckDB 落库）/ report（生成报告）
// / done / failed。
type OrderFlowJobStatus struct {
	Running    bool   `json:"running"`
	Phase      string `json:"phase"`
	TradeDate  string `json:"tradeDate"`
	Total      int    `json:"total"` // 待采集标的总数
	Collected  int    `json:"collected"`
	Skipped    int    `json:"skipped"`
	Saved      int    `json:"saved"` // 已落库行数（saving 阶段由 db 计数器实时填充）
	Message    string `json:"message"`
	ElapsedSec int64  `json:"elapsedSec"`
}

// ConsecutiveNetBuyRow 连续 N 日大单净买为正的标的（吸筹趋势挖掘结果）。
type ConsecutiveNetBuyRow struct {
	StockCode   string  `json:"stockCode"`
	StockName   string  `json:"stockName"`
	Days        int     `json:"days"`
	TotalAmount float64 `json:"totalAmount"`
	TotalNet    float64 `json:"totalNet"`
}

// OrderFlowDailyReport 订单流盘后机会挖掘报告（结构化数据，前端直接用 naive-ui 组件渲染）。
// Error 非空表示计算失败（如日期非法/数据读取失败）；无数据时接口返回 nil。
type OrderFlowDailyReport struct {
	TradeDate  string                       `json:"tradeDate"`
	Title      string                       `json:"title"`
	BoardLabel string                       `json:"boardLabel"`
	Complete   bool                         `json:"complete"` // 该日期数据是否已完整落库
	Error      string                       `json:"error,omitempty"`
	Notes      []string                     `json:"notes"` // 报告头部口径说明
	Sections   []OrderFlowDailyReportSection `json:"sections"`
	Footer     string                       `json:"footer"` // 报告尾部使用提示
}

// OrderFlowDailyReportSection 报告分节：Lines 为纯文本要点，Table 为可选数据表。
type OrderFlowDailyReportSection struct {
	Key   string                    `json:"key"`
	Title string                    `json:"title"`
	Lines []string                  `json:"lines,omitempty"`
	Table *OrderFlowDailyReportTable `json:"table,omitempty"`
}

// OrderFlowDailyReportTable 报告表格（列定义 + 已格式化的字符串行数据，格式化口径由后端统一）。
type OrderFlowDailyReportTable struct {
	Columns []OrderFlowDailyReportColumn `json:"columns"`
	Rows    [][]string                   `json:"rows"`
}

// OrderFlowDailyReportColumn 报告表格列：Align 为对齐方式（left/right），
// Signed 标识资金净额列（前端按正负着色：正红负绿）。
type OrderFlowDailyReportColumn struct {
	Title  string `json:"title"`
	Align  string `json:"align"`
	Signed bool   `json:"signed"`
}

// OrderFlowDateInfo 日期下拉项：某交易日是否已完整落库（以完成标记为准）。
// Complete=false 表示仅有部分数据（盘中临时快照/中断残留），前端标注「部分数据」。
type OrderFlowDateInfo struct {
	Date     string `json:"date"`
	Complete bool   `json:"complete"`
}
