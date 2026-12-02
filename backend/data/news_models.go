package data

import "time"

// 新闻域经由 Wails 绑定暴露给前端的数据类型。
// Wails 按类型所在包生成前端 TS 命名空间（见 frontend/wailsjs/go/models.ts 的 namespace data），
// 这些类型必须留在 data 包；新闻抓取逻辑已拆至 backend/data/news，通过 data.IndexTlineResult 等引用。

// BloombergNewsItem 彭博市场新闻条目
type BloombergNewsItem struct {
	Title       string    `json:"title"`
	Description string    `json:"description"`
	URL         string    `json:"url"`
	PublishedAt time.Time `json:"publishedAt"`
}

// IndexTlineItem 指数分时数据点
type IndexTlineItem struct {
	Date            int     `json:"date"`             // 日期 YYYYMMDD
	Minute          int     `json:"minute"`           // 时间 HHMM
	LastPx          float64 `json:"last_px"`          // 最新价
	Change          float64 `json:"change"`           // 涨跌幅
	ChangeColor     int     `json:"change_color"`     // 0=跌 1=涨
	Amp             float64 `json:"amp"`              // 振幅
	PreclosePx      float64 `json:"preclose_px"`      // 昨收
	OpenPx          float64 `json:"open_px"`          // 开盘
	ChangePx        float64 `json:"change_px"`        // 涨跌点数
	BusinessAmount  int64   `json:"business_amount"`  // 成交量(股)
	BusinessBalance float64 `json:"business_balance"` // 成交额(元)
}

// IndexTlineResult 指数分时数据返回
type IndexTlineResult struct {
	Date             string           `json:"date"`             // 日期 YYYY-MM-DD
	TotalBalance     float64          `json:"totalBalance"`     // 两市成交额(元)
	PrevBalance      float64          `json:"prevBalance"`      // 上一交易日成交额(元)
	BalanceChange    float64          `json:"balanceChange"`    // 成交额变化(元, 正=放量 负=缩量)
	BalanceChangePct float64          `json:"balanceChangePct"` // 成交额变化百分比(%)
	Items            []IndexTlineItem `json:"items"`            // 分时数据
}

// SectorAnchor 板块异动事件
type SectorAnchor struct {
	SymbolCode string `json:"symbol_code"` // 板块代码
	SymbolName string `json:"symbol_name"` // 板块名称
	ArticleID  int    `json:"article_id"`  // 文章ID
	CTime      string `json:"c_time"`      // 异动时间
	Float      string `json:"float"`       // up=涨, down=跌
}

// MarketEmotion 市场情绪数据
type MarketEmotion struct {
	MarketDegree      string `json:"market_degree"`          // 市场热度 0-100
	ShszBalance       string `json:"shsz_balance"`           // 两市成交额
	ShszBalanceChange string `json:"shsz_balance_change_px"` // 成交额变化
	UpRatio           string `json:"up_ratio"`               // 上涨比例
	UpRatioNum        string `json:"up_ratio_num"`           // 上涨家数
	Performance       string `json:"performance"`            // 表现(涨幅)
	UpOpenRatio       string `json:"up_open_ratio"`          // 开板率
	ProfitRatio       string `json:"profit_ratio"`           // 获利率
	UpDownDis         struct {
		SuspendNum int `json:"suspend_num"` // 停牌
		UpNum      int `json:"up_num"`      // 涨停
		DownNum    int `json:"down_num"`    // 跌停
		RiseNum    int `json:"rise_num"`    // 上涨
		FallNum    int `json:"fall_num"`    // 下跌
		FlatNum    int `json:"flat_num"`    // 平
	} `json:"up_down_dis"`
	LimitUpBoard struct {
		Row1 []string `json:"row1"` // ["一板","二板","三板","高度板"]
		Row2 []string `json:"row2"` // 数量
		Row3 []string `json:"row3"` // 连板率
	} `json:"limit_up_board"`
}

// IndexQuoteItem 指数行情
type IndexQuoteItem struct {
	SecuCode string  `json:"secu_code"` // 指数代码
	SecuName string  `json:"secu_name"` // 指数名称
	LastPx   float64 `json:"last_px"`   // 最新价格
	Change   float64 `json:"change"`    // 涨跌幅(小数, 如0.0152=1.52%)
	ChangePx float64 `json:"change_px"` // 涨跌点数
}

// ConceptPlate 概念板块字典项
type ConceptPlate struct {
	Code string `json:"code"` // 概念代码，如 307550
	Name string `json:"name"` // 概念名称，如 冰雪产业
}

// IndustryPlate 行业板块字典项
type IndustryPlate struct {
	Code string `json:"code"` // 行业代码，如 881121
	Name string `json:"name"` // 行业名称，如 半导体
}
