package data

import "go-stock/backend/models"

// 通达信（tdx）域经由 Wails 绑定暴露给前端、或被 data 包内留存代码引用的数据类型。
// Wails 按类型所在包生成前端 TS 命名空间（见 frontend/wailsjs/go/models.ts 的 namespace data），
// 这些类型必须留在 data 包；通达信行情 / ICFQS / 异动统计逻辑已拆至 backend/data/tdx，通过 data.TdxXxx 等引用。
//
// 以下声明均自原 tdx_kline_api.go / tdx_unusual_stats.go 原样迁入（保持原有顺序）：
//   - Wails 绑定类型（models.ts 的 namespace data）：TdxFinanceInfo / TdxXDXRItem / TdxCompanyInfoSection /
//     TdxCompanyInfoBundle / TdxMinuteTimeData / TdxMinuteTimeDataBundle / TdxUnusualDashboard / TdxUnusualEventPage；
//   - App 绑定方法签名引用的类型：TdxCallAuctionData / TdxTransactionData / TdxCompanyCategory / MACBelongBoardItem；
//   - data 留存代码引用的类型：TdxStockBasic（买卖点扫描 / MASS 预警 / 策略回测）、MACCapitalFlowData（工具处理函数）。

type TdxCallAuctionData struct {
	Time      string `json:"time"`
	Price     string `json:"price"`
	Matched   string `json:"matched"`
	Unmatched string `json:"unmatched"`
	Flag      string `json:"flag"`
}

type TdxCompanyInfoSection struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

type TdxFinanceInfo struct {
	Market              uint8   `json:"market"`
	Code                string  `json:"code"`
	FloatShares         float64 `json:"floatShares"`
	TotalShares         float64 `json:"totalShares"`
	EPS                 float64 `json:"eps"`
	TotalAssets         float64 `json:"totalAssets"`
	CurrentAssets       float64 `json:"currentAssets"`
	FixedAssets         float64 `json:"fixedAssets"`
	IntangibleAssets    float64 `json:"intangibleAssets"`
	ShareholderCount    float64 `json:"shareholderCount"`
	CurrentLiabilities  float64 `json:"currentLiabilities"`
	LongTermLiabilities float64 `json:"longTermLiabilities"`
	CapitalReserve      float64 `json:"capitalReserve"`
	TotalEquity         float64 `json:"totalEquity"`
	OperatingRevenue    float64 `json:"operatingRevenue"`
	OperatingCost       float64 `json:"operatingCost"`
	AccountsReceivable  float64 `json:"accountsReceivable"`
	OperatingProfit     float64 `json:"operatingProfit"`
	InvestmentIncome    float64 `json:"investmentIncome"`
	NetCashFlow         float64 `json:"netCashFlow"`
	Inventory           float64 `json:"inventory"`
	TotalProfit         float64 `json:"totalProfit"`
	AfterTaxProfit      float64 `json:"afterTaxProfit"`
	NetProfit           float64 `json:"netProfit"`
	UndistributedProfit float64 `json:"undistributedProfit"`
	NetAssetsPerShare   float64 `json:"netAssetsPerShare"`
	IPODate             string  `json:"ipoDate"`
	UpdatedDate         string  `json:"updatedDate"`
}

type TdxXDXRItem struct {
	Date            string   `json:"date"`
	Category        uint8    `json:"category"`
	Name            string   `json:"name"`
	Fenhong         *float64 `json:"fenhong"`
	Peigujia        *float64 `json:"peigujia"`
	Songzhuangu     *float64 `json:"songzhuangu"`
	Peigu           *float64 `json:"peigu"`
	Suogu           *float64 `json:"suogu"`
	PreFloatShares  *float64 `json:"preFloatShares"`
	PreTotalShares  *float64 `json:"preTotalShares"`
	PostFloatShares *float64 `json:"postFloatShares"`
	PostTotalShares *float64 `json:"postTotalShares"`
}

type TdxCompanyInfoBundle struct {
	Sections []TdxCompanyInfoSection `json:"sections"`
	XDXR     []TdxXDXRItem           `json:"xdxr"`
	Finance  *TdxFinanceInfo         `json:"finance"`
}

type TdxCompanyCategory struct {
	Name     string `json:"name"`
	Filename string `json:"filename"`
}

// MACBelongBoardItem 股票所属板块信息
type MACBelongBoardItem struct {
	BoardType      string  `json:"boardType" md:"板块类型"`
	BoardCode      string  `json:"boardCode" md:"板块代码"`
	BoardName      string  `json:"boardName" md:"板块名称"`
	Price          float64 `json:"price" md:"板块价格/指数"`
	PreClose       float64 `json:"preClose" md:"板块昨收"`
	LimitUpCount   float64 `json:"limitUpCount" md:"涨停数"`
	LimitDownCount float64 `json:"limitDownCount" md:"跌停数"`
}

// MACCapitalFlowData 通达信MAC资金流向数据（个股，单位：元）
type MACCapitalFlowData struct {
	StockCode        string  `md:"股票代码"`
	TodayMainIn      float64 `md:"今日主力流入"`
	TodayMainOut     float64 `md:"今日主力流出"`
	TodayMainNetIn   float64 `md:"今日主力净流入"`
	TodayRetailIn    float64 `md:"今日散户流入"`
	TodayRetailOut   float64 `md:"今日散户流出"`
	TodayRetailNetIn float64 `md:"今日散户净流入"`
	FiveDayMainBuy   float64 `md:"5日主力买入"`
	FiveDayMainSell  float64 `md:"5日主力卖出"`
	FiveDayMainNetIn float64 `md:"5日主力净流入"`
	FiveDaySuperNet  float64 `md:"5日超大单净流入"`
	FiveDayLargeNet  float64 `md:"5日大单净流入"`
	FiveDayMediumNet float64 `md:"5日中单净流入"`
	FiveDaySmallNet  float64 `md:"5日小单净流入"`
}

// TdxStockBasic 通达信返回的股票基础信息（代码+名称+昨收+小数位+量单位）
type TdxStockBasic struct {
	StockCode    string  // 带市场前缀的小写代码，如 sh600519 / sz000001 / bj430047
	Code         string  // 不带前缀的纯代码，如 600519
	Name         string  // 证券名称
	Market       string  // 市场标识：SH/SZ/BJ
	PreClose     float64 // 昨收价
	DecimalPoint int8    // 价格小数位数
	VolUnit      uint16  // 成交量单位
}

// isAShareStock / boardOf 是 TdxStockBasic 的板块判定，调用方（买卖点扫描 / MASS 预警扫描 / 策略回测）
// 全部留在 data 包，故随 TdxStockBasic 一并留在 data（原样迁入自 tdx_kline_api.go）。

// isAShareStock 判断通达信标的是否为 A 股个股（代码前缀白名单）。
// 供买卖点扫描 / MASS 预警扫描 / 策略回测的标的池过滤：
// GetAllStockList 里场内基金（ETF/LOF）由 IsOnExchangeFund 放行，
// 这里按代码前缀统一剔除基金、债券（可转债/国债/公司债）、B 股等非个股标的。
func isAShareStock(st TdxStockBasic) bool {
	code := st.Code
	if len(code) != 6 {
		return false
	}
	switch st.Market {
	case "SH":
		switch code[:3] {
		case "600", "601", "603", "605", "688", "689": // 沪主板 A 股 / 科创板
			return true
		}
	case "SZ":
		switch code[:3] {
		case "000", "001", "002", "003", "300", "301", "302": // 深主板 / 创业板
			return true
		}
	case "BJ":
		switch code[:2] {
		case "43", "83", "87", "92": // 北交所（含 920 新段）
			return true
		}
	}
	return false
}

// boardOf 返回 A 股个股所属板块：main=主板 gem=创业板 star=科创板 bj=北交所。
// 供买卖点扫描 / MASS 预警扫描 / 策略回测的「板块细分」过滤使用。
func boardOf(st TdxStockBasic) string {
	if st.Market == "BJ" {
		return "bj"
	}
	if len(st.Code) != 6 {
		return ""
	}
	switch st.Market {
	case "SH":
		switch st.Code[:3] {
		case "688", "689":
			return "star" // 科创板
		case "600", "601", "603", "605":
			return "main" // 沪主板
		}
	case "SZ":
		switch st.Code[:3] {
		case "300", "301", "302":
			return "gem" // 创业板
		case "000", "001", "002", "003":
			return "main" // 深主板（含原中小板）
		}
	}
	return ""
}

// TdxMinuteTimeData 分时图数据点
type TdxMinuteTimeData struct {
	Time  string  `json:"time" md:"时间"`  // "HH:MM"（A股按交易时间轴生成）或 "HH:MM:SS"（港美股 MAC）
	Price float64 `json:"price" md:"价格"` // 当前价
	Avg   float64 `json:"avg" md:"均价"`   // 均价
	Vol   int     `json:"vol" md:"成交量"`  // 成交量
}

// TdxMinuteTimeDataBundle 分时图数据包（含当日行情概览，供前端绘制分时图）
type TdxMinuteTimeDataBundle struct {
	StockCode string              `json:"stockCode"`
	Date      string              `json:"date"`     // "2006-01-02"
	PreClose  float64             `json:"preClose"` // 昨收
	Open      float64             `json:"open"`     // 今开
	High      float64             `json:"high"`
	Low       float64             `json:"low"`
	Close     float64             `json:"close"`
	Vol       uint32              `json:"vol"`    // 总成交量
	Amount    float64             `json:"amount"` // 总成交额
	Items     []TdxMinuteTimeData `json:"items"`  // 分时点
}

// TdxTransactionData 分笔成交明细
type TdxTransactionData struct {
	Time      string  `json:"time"`      // "HH:MM"（A股）或 "HH:MM:SS"（港美股）
	Price     float64 `json:"price"`     // 成交价
	Vol       int64   `json:"vol"`       // 成交量（股）
	Num       int     `json:"num"`       // 笔数（A股为委托笔数 Num，港美股为 TradeCount）
	BuyOrSell int     `json:"buyOrSell"` // 0=买, 1=卖, 2=中性
	Action    string  `json:"action"`    // "BUY"/"SELL"/"NEUTRAL"
}

// StockOrderFlowMinute 单分钟订单流聚合数据（K线弹窗「订单流」窗格）。
// 由逐笔成交按分钟分桶聚合：Delta = 主动买量 − 主动卖量；中性单不计入 Delta 但计入成交额。
// 大单阈值动态计算：该股前 20 个缓存交易日平均单笔成交额的 2 倍（无缓存历史时回退固定 50 万）。
type StockOrderFlowMinute struct {
	Time          string  `json:"time"`          // "HH:MM"
	BuyVol        int64   `json:"buyVol"`        // 该分钟主动买成交量
	SellVol       int64   `json:"sellVol"`       // 该分钟主动卖成交量
	Delta         int64   `json:"delta"`         // 分钟 Delta = 主动买量 − 主动卖量
	CumDelta      int64   `json:"cumDelta"`      // 截至该分钟的 Delta 累积值
	Amount        float64 `json:"amount"`        // 该分钟总成交额（元）
	TickCount     int     `json:"tickCount"`     // 该分钟成交笔数（供动态大单阈值统计）
	BigBuyCount   int     `json:"bigBuyCount"`   // 该分钟大单主动买笔数（单笔成交额≥当日大单阈值）
	BigSellCount  int     `json:"bigSellCount"`  // 该分钟大单主动卖笔数
	BigBuyAmount  float64 `json:"bigBuyAmount"`  // 该分钟大单主动买成交额（元）
	BigSellAmount float64 `json:"bigSellAmount"` // 该分钟大单主动卖成交额（元）
}

// StockOrderFlowResult 订单流聚合结果：分钟 Delta 序列 + 累积 Delta + 大单统计汇总。
type StockOrderFlowResult struct {
	Code          string                 `json:"code"`          // 股票代码（入参原样）
	Name          string                 `json:"name"`          // 股票名称（前端已知时自行展示，后端暂不填充）
	TradeDate     string                 `json:"tradeDate"`     // "YYYY-MM-DD"
	BuyTotal      int64                  `json:"buyTotal"`      // 主动买总成交量
	SellTotal     int64                  `json:"sellTotal"`     // 主动卖总成交量
	BigBuyTotal   int64                  `json:"bigBuyTotal"`   // 大单主动买总笔数
	BigSellTotal  int64                  `json:"bigSellTotal"`  // 大单主动卖总笔数
	BigBuyAmount  float64                `json:"bigBuyAmount"`  // 大单主动买总成交额（元）
	BigSellAmount float64                `json:"bigSellAmount"` // 大单主动卖总成交额（元）
	Minutes       []StockOrderFlowMinute `json:"minutes"`       // 分钟聚合序列（从早到晚）
}

// StockOrderFlowPriceLevel 单价位档成交分布（筹码分布数据源）。
type StockOrderFlowPriceLevel struct {
	Price     float64 `json:"price"`     // 成交价（元，A股 0.01 精度）
	BuyVol    int64   `json:"buyVol"`    // 该价位主动买成交量（股）
	SellVol   int64   `json:"sellVol"`   // 该价位主动卖成交量（股）
	Amount    float64 `json:"amount"`    // 该价位总成交额（元）
	TickCount int     `json:"tickCount"` // 该价位成交笔数
}

// StockOrderFlowPriceDistResult 单交易日价位档分布结果（按价格升序）。
type StockOrderFlowPriceDistResult struct {
	Code         string                    `json:"code"`         // 股票代码（入参原样）
	TradeDate    string                    `json:"tradeDate"`    // "YYYY-MM-DD"
	BuyTotalVol  int64                     `json:"buyTotalVol"`  // 主动买总成交量（股）
	SellTotalVol int64                     `json:"sellTotalVol"` // 主动卖总成交量（股）
	TotalAmount  float64                   `json:"totalAmount"`  // 总成交额（元）
	Levels       []StockOrderFlowPriceLevel `json:"levels"`      // 价位档序列（价格升序）
}

// TdxUnusualDashboard 实时看板/统计分析汇总结果。
type TdxUnusualDashboard struct {
	Today         map[string]any   `json:"today"`         // 今日汇总：total/bull/bear/neutral/activeStocks
	Trend         []map[string]any `json:"trend"`         // 近 N 日逐日趋势
	HotStocks     []map[string]any `json:"hotStocks"`     // 近 N 日异动次数 Top N（含连续异动天数）
	TopTypes      []map[string]any `json:"topTypes"`      // 近 N 日异动类型分布 Top N
	TopTypesToday []map[string]any `json:"topTypesToday"` // 今日异动类型分布 Top N
	TopSectors    []map[string]any `json:"topSectors"`    // 板块/概念异动统计（行业+概念，今日/近 N 日对比）
	TimeHeat      []map[string]any `json:"timeHeat"`      // 今日分时热度（按 30 分钟桶）
	NewActive     []map[string]any `json:"newActive"`     // 今日首次异动的股票
	MarketDist    []map[string]any `json:"marketDist"`    // 近 N 日市场分布（沪深北，含今日对比）
	UpdatedAt     string           `json:"updatedAt"`
}

// TdxUnusualEventPage 异动明细服务端分页结果。
type TdxUnusualEventPage struct {
	List       []models.TdxUnusualEvent `json:"list"`
	Total      int64                    `json:"total"`
	Page       int                      `json:"page"`
	PageSize   int                      `json:"pageSize"`
	TotalPages int                      `json:"totalPages"`
}

// TdxUnusualStockProfile 单只股票的近 N 日异动画像（看板点击股票名后的弹窗数据）。
//
// 与看板整体口径保持一致：利好/利空/中性仍按 TdxUnusualTrend 的关键词判定，
// 保证「个股多空」与「大盘多空」可加总对齐，不出现两套算法各说各话。
type TdxUnusualStockProfile struct {
	StockCode string `json:"stockCode"` // 6 位裸代码
	StockName string `json:"stockName"`
	Industry  string `json:"industry"`
	Concept   string `json:"concept"`
	Days      int    `json:"days"`      // 统计窗口（含今日）
	StartDate string `json:"startDate"` // 窗口起始日 YYYY-MM-DD
	EndDate   string `json:"endDate"`   // 窗口结束日

	Total   int `json:"total"`   // 窗口内异动总次数
	Bull    int `json:"bull"`    // 利好异动次数
	Bear    int `json:"bear"`    // 利空异动次数
	Neutral int `json:"neutral"` // 中性异动次数

	BullRatio float64 `json:"bullRatio"` // 利好占比（0-100，两位小数）
	BearRatio float64 `json:"bearRatio"` // 利空占比

	// 多空判定：净多空 = (利好 - 利空) / 总数，据此给出方向与强度标签
	NetScore  float64 `json:"netScore"`  // -1 ~ 1，正为偏多
	Direction string  `json:"direction"` // 偏多 / 偏空 / 多空均衡
	Strength  string  `json:"strength"`  // 强 / 中 / 弱（按 |NetScore|）

	// Types 类型分布（按次数降序），Trend 逐日趋势（按日期升序）
	Types []TdxUnusualStockType `json:"types"`
	Trend []TdxUnusualStockDay  `json:"trend"`

	// TopType 最高频异动类型，便于列表/弹窗摘要一行展示
	TopType string `json:"topType"`
	// ActiveDays 有异动的天数，ConsecutiveDays 末尾连续有异动的天数
	ActiveDays      int `json:"activeDays"`
	ConsecutiveDays int `json:"consecutiveDays"`
}

// TdxUnusualStockType 个股异动类型分布项。
type TdxUnusualStockType struct {
	TypeName string `json:"typeName"`
	Count    int    `json:"count"`
	Trend    int    `json:"trend"` // 1=利好 -1=利空 0=中性
}

// TdxUnusualStockDay 个股逐日多空趋势项。
type TdxUnusualStockDay struct {
	Date    string `json:"date"`
	Total   int    `json:"total"`
	Bull    int    `json:"bull"`
	Bear    int    `json:"bear"`
	Neutral int    `json:"neutral"`
}
