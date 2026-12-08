package models

import (
	"time"
)

// 资金与席位：龙虎榜、席位、沪深港通、主力资金流、两融排名。
//
// 拆分自 models.go：声明逐字保留，仅按业务切片归位。同包拆文件、不改包路径，
// 因此 87 个 import 方与 Wails 绑定里的类型全名都不受影响。

// LhbSeatItem 龙虎榜单个席位（营业部/机构）买卖明细
type LhbSeatItem struct {
	OperateDeptName string  `json:"operateDeptName"` // 营业部/席位名称
	Buy             float64 `json:"buy"`             // 买入金额（元）
	Sell            float64 `json:"sell"`            // 卖出金额（元）
	Net             float64 `json:"net"`             // 净额（元）
	BuyRatio        float64 `json:"buyRatio"`        // 买入占总成交比例
	SellRatio       float64 `json:"sellRatio"`       // 卖出占总成交比例
	SeatType        string  `json:"seatType"`        // 席位类型：机构/北向资金/游资/散户/量化/营业部
	HotMoneyName    string  `json:"hotMoneyName"`    // 命中的游资昵称/席位标签（普通营业部为空）
	Tier            string  `json:"tier"`            // 游资量级/梯队（如"元老级百亿"）
	Style           string  `json:"style"`           // 操作风格描述
	RiskLevel       string  `json:"riskLevel"`       // 风险等级
}

// LhbHotMoneyStockAction 游资在单只股票上的动向
type LhbHotMoneyStockAction struct {
	StockCode  string  `json:"stockCode"`
	StockName  string  `json:"stockName"`
	ChangeRate float64 `json:"changeRate"` // 当日涨跌幅(%)
	ClosePrice float64 `json:"closePrice"`
	Buy        float64 `json:"buy"`  // 该游资此股买入金额（元）
	Sell       float64 `json:"sell"` // 该游资此股卖出金额（元）
	Net        float64 `json:"net"`
}

// LhbHotMoneyActivity 单个游资当日全部动向
type LhbHotMoneyActivity struct {
	HotMoneyName string                   `json:"hotMoneyName"`
	Tier         string                   `json:"tier"`
	Style        string                   `json:"style"`
	RiskLevel    string                   `json:"riskLevel"`
	TotalBuy     float64                  `json:"totalBuy"` // 当日合计买入（元）
	TotalSell    float64                  `json:"totalSell"`
	Stocks       []LhbHotMoneyStockAction `json:"stocks"`
}

// LhbInstitutionStockAction 机构席位在单只股票上的动向
type LhbInstitutionStockAction struct {
	StockCode  string  `json:"stockCode"`
	StockName  string  `json:"stockName"`
	ChangeRate float64 `json:"changeRate"`
	BuyCount   int     `json:"buyCount"`  // 买入侧机构席位数
	SellCount  int     `json:"sellCount"` // 卖出侧机构席位数
	Buy        float64 `json:"buy"`       // 机构合计买入（元）
	Sell       float64 `json:"sell"`
	Net        float64 `json:"net"`
}

// LhbDailySummary 当日龙虎榜游资/机构动向汇总
type LhbDailySummary struct {
	Date               string                      `json:"date"`
	StockCount         int                         `json:"stockCount"` // 当日上榜个股数
	HotMoneyActivities []LhbHotMoneyActivity       `json:"hotMoneyActivities"`
	InstitutionActions []LhbInstitutionStockAction `json:"institutionActions"`
}

type LhbSeatDetailData struct {
	StockCode   string        `json:"stockCode"`
	TradeDate   string        `json:"tradeDate"`
	Explanation string        `json:"explanation"` // 上榜原因
	ChangeRate  float64       `json:"changeRate"`  // 当日涨跌幅(%)
	ClosePrice  float64       `json:"closePrice"`
	AccumAmount float64       `json:"accumAmount"` // 市场总成交额
	BuySeats    []LhbSeatItem `json:"buySeats"`
	SellSeats   []LhbSeatItem `json:"sellSeats"`
}

type LongTigerRankData struct {
	ACCUMAMOUNT      float64 `json:"ACCUM_AMOUNT"`
	BILLBOARDBUYAMT  float64 `json:"BILLBOARD_BUY_AMT"`
	BILLBOARDDEALAMT float64 `json:"BILLBOARD_DEAL_AMT"`
	BILLBOARDNETAMT  float64 `json:"BILLBOARD_NET_AMT"`
	BILLBOARDSELLAMT float64 `json:"BILLBOARD_SELL_AMT"`
	CHANGERATE       float64 `json:"CHANGE_RATE"`
	CLOSEPRICE       float64 `json:"CLOSE_PRICE"`
	DEALAMOUNTRATIO  float64 `json:"DEAL_AMOUNT_RATIO"`
	DEALNETRATIO     float64 `json:"DEAL_NET_RATIO"`
	EXPLAIN          string  `json:"EXPLAIN"`
	EXPLANATION      string  `json:"EXPLANATION"`
	FREEMARKETCAP    float64 `json:"FREE_MARKET_CAP"`
	SECUCODE         string  `json:"SECUCODE" gorm:"index"`
	SECURITYCODE     string  `json:"SECURITY_CODE"`
	SECURITYNAMEABBR string  `json:"SECURITY_NAME_ABBR"`
	SECURITYTYPECODE string  `json:"SECURITY_TYPE_CODE"`
	TRADEDATE        string  `json:"TRADE_DATE" gorm:"index"`
	TURNOVERRATE     float64 `json:"TURNOVERRATE"`
}

func (l LongTigerRankData) TableName() string {
	return "long_tiger_rank"
}

type StockMoneyDataResp struct {
	Rc     int            `json:"rc"`
	Rt     int            `json:"rt"`
	Svr    int            `json:"svr"`
	Lt     int            `json:"lt"`
	Full   int            `json:"full"`
	Dlmkts string         `json:"dlmkts"`
	Data   StockMoneyData `json:"data"`
}

type StockMoneyData struct {
	Total int                  `json:"total"`
	Diff  []StockMoneyDataDiff `json:"diff"`
}

type StockMoneyDataDiff struct {
	//F1   int     `json:"f1" md:"-"`
	F12 string `json:"f12" md:"股票代码"`
	//F13  int     `json:"f13" md:"-"`
	F14  string  `json:"f14" md:"股票名称"`
	F2   float64 `json:"f2" md:"最新价"`
	F3   float64 `json:"f3" md:"今日涨跌幅(%)"`
	F62  float64 `json:"f62" md:"今日主力净额(元)"`
	F184 float64 `json:"f184" md:"今日主力净占比(%)"`
	F66  float64 `json:"f66" md:"今日超大单净额(元)"`
	F69  float64 `json:"f69" md:"今日超大单净占比(%)"`
	F72  float64 `json:"f72" md:"今日大单净额(元)"`
	F75  float64 `json:"f75" md:"今日大单净占比(%)"`
	F78  float64 `json:"f78" md:"今日中单净额(元)"`
	F81  float64 `json:"f81" md:"今日中单净占比(%)"`
	F84  float64 `json:"f84" md:"今日小单净额(元)"`
	F87  float64 `json:"f87" md:"今日小单净占比(%)"`
	//F124 int     `json:"f124" md:"f124"`
	F100 string `json:"f100" md:"所属板块"`
	F265 string `json:"f265" md:"板块代码"`
}

// MutualTop10DealResp 沪深港通十大成交股响应
type MutualTop10DealResp struct {
	Code    int                 `json:"code"`
	Message string              `json:"message"`
	Result  MutualTop10DealData `json:"result"`
	Success bool                `json:"success"`
	Version string              `json:"version"`
}

// MutualTop10DealData 结果集
type MutualTop10DealData struct {
	Pages int                 `json:"pages"`
	Data  []MutualTop10Record `json:"data"`
	Count int                 `json:"count"`
}

// MutualTop10Record 单条互联互通十大成交股记录
// MUTUAL_TYPE 含义：001=沪股通十大成交股, 002=港股通(沪)十大成交股, 003=深股通十大成交股, 004=港股通(深)十大成交股
// 字段名参考东方财富 datacenter RPT_MUTUAL_TOP10DEAL 报表
type MutualTop10Record struct {
	MUTUALTYPE         string      `json:"MUTUAL_TYPE" md:"通道类型"`
	SECURITYCODE       string      `json:"SECURITY_CODE" md:"股票代码"`
	DERIVESECURITYCODE string      `json:"DERIVE_SECURITY_CODE" md:"完整股票代码"`
	SECURITYNAME       string      `json:"SECURITY_NAME" md:"股票名称"`
	TRADEDATE          string      `json:"TRADE_DATE" md:"交易日期"`
	CLOSEPRICE         float64     `json:"CLOSE_PRICE" md:"收盘价"`
	CHANGERATE         float64     `json:"CHANGE_RATE" md:"涨跌幅"`
	NETBUYAMT          interface{} `json:"NET_BUY_AMT" md:"净买入额"`
	RANK               int         `json:"RANK" md:"成交金额排名"`
	BUYAMT             interface{} `json:"BUY_AMT" md:"买入额"`
	SELLAMT            interface{} `json:"SELL_AMT" md:"卖出额"`
	DEALAMT            int64       `json:"DEAL_AMT" md:"成交金额"`
	DEALAMOUNT         float64     `json:"DEAL_AMOUNT" md:"总成交金额"`
	MUTUALRATIO        float64     `json:"MUTUAL_RATIO" md:"占比成交"`
	TURNOVERRATE       float64     `json:"TURNOVERRATE" md:"换手率"`
	CHANGE             float64     `json:"CHANGE" md:"涨跌额"`
}

type StockHistoryMoneyDataResp struct {
	Rc     int    `json:"rc"`
	Rt     int    `json:"rt"`
	Svr    int    `json:"svr"`
	Lt     int    `json:"lt"`
	Full   int    `json:"full"`
	Dlmkts string `json:"dlmkts"`
	Data   struct {
		Code   string   `json:"code"`
		Market int      `json:"market"`
		Name   string   `json:"name"`
		Klines []string `json:"klines"`
	} `json:"data"`
}

type StockMoneyDataHis struct {
	Date string `json:"date" md:"日期"`
	F2   string `json:"f2" md:"最新价"`
	F3   string `json:"f3" md:"涨跌幅(%)"`
	F62  string `json:"f62" md:"主力净额(元)"`
	F184 string `json:"f184" md:"主力净占比(%)"`
	F66  string `json:"f66" md:"超大单净额(元)"`
	F69  string `json:"f69" md:"超大单净占比(%)"`
	F72  string `json:"f72" md:"大单净额(元)"`
	F75  string `json:"f75" md:"大单净占比(%)"`
	F78  string `json:"f78" md:"中单净额(元)"`
	F81  string `json:"f81" md:"中单净占比(%)"`
	F84  string `json:"f84" md:"小单净额(元)"`
	F87  string `json:"f87" md:"小单净占比(%)"`
}

// BKFundFlow 板块资金流向数据
type BKFundFlow struct {
	ID        uint      `json:"id" gorm:"primarykey"`
	Code      string    `json:"code" gorm:"size:20;index:idx_bk_code_time"`           // 板块代码 BK0475
	Name      string    `json:"name" gorm:"size:50"`                                  // 板块名称
	NetInflow int64     `json:"netInflow"`                                            // 主力净流入金额（元）
	SnapTime  string    `json:"snapTime" gorm:"size:19;index:idx_bk_code_time;index"` // 快照时间 YYYY-MM-DD HH:MM:SS
	CreatedAt time.Time `json:"createdAt" gorm:"autoCreateTime"`
}

func (BKFundFlow) TableName() string {
	return "bk_fund_flow"
}

// BKFundFlowPoint 板块资金流向数据点（前端折线图用）
type BKFundFlowPoint struct {
	SnapTime  string `json:"snapTime"`
	NetInflow int64  `json:"netInflow"`
}

// ConceptFundFlow 概念资金流向数据
type ConceptFundFlow struct {
	ID        uint      `json:"id" gorm:"primarykey"`
	Code      string    `json:"code" gorm:"size:20;index:idx_concept_code_time"`           // 概念代码
	Name      string    `json:"name" gorm:"size:50"`                                       // 概念名称
	NetInflow int64     `json:"netInflow"`                                                 // 主力净流入金额（元）
	SnapTime  string    `json:"snapTime" gorm:"size:19;index:idx_concept_code_time;index"` // 快照时间 YYYY-MM-DD HH:MM:SS
	CreatedAt time.Time `json:"createdAt" gorm:"autoCreateTime"`
}

func (ConceptFundFlow) TableName() string {
	return "concept_fund_flow"
}

// ConceptFundFlowPoint 概念资金流向数据点（前端折线图用）
type ConceptFundFlowPoint struct {
	SnapTime  string `json:"snapTime"`
	NetInflow int64  `json:"netInflow"`
}

// BKConstituentStock 板块/概念成分股（东财实时行情，非入库模型）
type BKConstituentStock struct {
	Code             string  `json:"code"`             // 股票代码
	Name             string  `json:"name"`             // 股票名称
	Price            float64 `json:"price"`            // 最新价
	ChangePercent    float64 `json:"changePercent"`    // 涨跌幅 %
	Change           float64 `json:"change"`           // 涨跌额
	Volume           float64 `json:"volume"`           // 成交量（手）
	DealAmount       float64 `json:"dealAmount"`       // 成交额（元）
	TurnoverRate     float64 `json:"turnoverRate"`     // 换手率 %
	VolumeRatio      float64 `json:"volumeRatio"`      // 量比
	FlowMarketCap    float64 `json:"flowMarketCap"`    // 流通市值（元）
	TotalMarketCap   float64 `json:"totalMarketCap"`   // 总市值（元）
	PERatio          float64 `json:"peRatio"`          // 市盈率（动态）
	MainNetInflow    float64 `json:"mainNetInflow"`    // 主力净流入（元）
	MainNetInflowPct float64 `json:"mainNetInflowPct"` // 主力净流入占比 %
}

// RzrqRankItem 融资融券排名项
type RzrqRankItem struct {
	StockCode   string `json:"stockCode" md:"代码"`
	StockName   string `json:"stockName" md:"名称"`
	Date        int64  `json:"date" md:"-"` // 日期(Unix时间戳)，由调用方在标题中展示
	Lrye        string `json:"lrye" md:"两融余额"`
	LryeRate    string `json:"lryeRate" md:"两融余额占比"`
	Rzye        string `json:"rzye" md:"融资余额"`
	RzyeRate    string `json:"rzyeRate" md:"融资余额占比"`
	Rqye        string `json:"rqye" md:"融券余额"`
	RqyeRate    string `json:"rqyeRate" md:"融券余额占比"`
	Jmr         string `json:"jmr" md:"净买入额"`
	JmrRate     string `json:"jmrRate" md:"净买入占比"`
	Rzmre       string `json:"rzmre" md:"融资买入额"`
	Rzche       string `json:"rzche" md:"融资偿还额"`
	Rzjmce      string `json:"rzjmce" md:"融资净买入"`
	Yezf        string `json:"yezf" md:"余额增幅"`
	ClosePrice  string `json:"close_price" md:"收盘价"`
	CloseProfit string `json:"close_profit" md:"涨跌幅"`
	MarketId    string `json:"marketId" md:"-"` // 市场ID，内部字段不展示
}

// RzrqRankData 融资融券排名数据
type RzrqRankData struct {
	Type string         `json:"type"` // hyList/gnList/ggList
	List []RzrqRankItem `json:"list"`
}

// RzrqTrendItem 融资融券走势数据点
type RzrqTrendItem struct {
	Date  string `json:"date" md:"日期"`
	Rzye  string `json:"rzye" md:"融资余额"`
	Rzjlr string `json:"rzjlr" md:"融资净买入"`
	Spj   string `json:"spj" md:"上证收盘价"`
	Spzf  string `json:"spzf" md:"上证涨幅"`
}

// RzrqTrendData 融资融券走势数据
type RzrqTrendData struct {
	Type       string          `json:"type"`       // hyList/gnList/ggList
	Code       string          `json:"code"`       // 板块/股票代码，空字符串表示全市场汇总
	Items      []RzrqTrendItem `json:"items"`      // 走势数据点列表
	RzyeUnit   string          `json:"rzyeUnit"`   // 融资余额单位
	RzjlrUnit  string          `json:"rzjlrUnit"`  // 融资净买入单位
	SpjUnit    string          `json:"spjUnit"`    // 收盘价单位
	SpzfUnit   string          `json:"spzfUnit"`   // 涨幅单位
	UpdateTime string          `json:"updateTime"` // 数据更新日期
}
