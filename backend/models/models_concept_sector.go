package models

import (
	"gorm.io/gorm"
)

// 概念与板块：题材事件、概念行情、板块成分、板块字典。
//
// 拆分自 models.go：声明逐字保留，仅按业务切片归位。同包拆文件、不改包路径，
// 因此 87 个 import 方与 Wails 绑定里的类型全名都不受影响。

// ConceptEventDay 同花顺每日炒作题材接口按日分组的数据
type ConceptEventDay struct {
	Date      string         `json:"date" md:"日期"`
	EventList []ConceptEvent `json:"eventList" md:"事件列表"`
}

// ConceptEvent 炒作题材事件
type ConceptEvent struct {
	EventID             string            `json:"eventId" md:"-"`
	Title               string            `json:"title" md:"事件标题"`
	Heat                int64             `json:"heat" md:"热度"`
	Themes              []ConceptTheme    `json:"themes" md:"关联题材"`
	TopStocks           []ConceptTopStock `json:"topStocks" md:"龙头股"`
	CreateTime          int64             `json:"createTime" md:"创建时间"`
	HasTopped           bool              `json:"hasTopped" md:"-"`
	InvestmentDirection string            `json:"investmentDirection" md:"投资方向"`
}

// ConceptTheme 事件关联的题材/行业
type ConceptTheme struct {
	ID        string  `json:"id" md:"-"`
	Type      string  `json:"type" md:"类型"`
	ShowName  string  `json:"showName" md:"题材名称"`
	IndexCode string  `json:"indexCode" md:"指数代码"`
	MarketID  string  `json:"marketId" md:"-"`
	IndexName string  `json:"indexName" md:"指数名称"`
	BlockID   *string `json:"blockId" md:"-"`
}

// ConceptTopStock 事件龙头股
type ConceptTopStock struct {
	MarketID     string  `json:"marketId" md:"-"`
	StockCode    string  `json:"stockCode" md:"股票代码"`
	StockName    string  `json:"stockName" md:"股票名称"`
	RisePercent  float64 `json:"risePercent" md:"涨幅(%)"`
	LimitUpState *int    `json:"limitUpState" md:"涨停状态"`
	Reason       *string `json:"reason" md:"-"`
}

type BKDict struct {
	gorm.Model  `md:"-"`
	BkCode      string `json:"bkCode" md:"行业/板块代码"`
	BkName      string `json:"bkName" md:"行业/板块名称"`
	FirstLetter string `json:"firstLetter" md:"first_letter"`
	FubkCode    string `json:"fubkCode" md:"fubk_code"`
	PublishCode string `json:"publishCode" md:"publish_code"`
}

func (b BKDict) TableName() string {
	return "bk_dict"
}

// ConceptDetailInfo 同花顺概念详情页解析结果
type ConceptDetailInfo struct {
	ConceptCode string         `json:"conceptCode"` // 概念代码（URL 中的 code，如 309269）
	PlateCode   string         `json:"plateCode"`   // 板块代码（用于 K 线接口，如 886112）
	Name        string         `json:"name"`        // 概念名称，如 MLCC概念
	Definition  string         `json:"definition"`  // 板块简介
	Market      ConceptMarket  `json:"market"`      // 板块行情数据
	Stocks      []ConceptStock `json:"stocks"`      // 成分股列表
}

// ConceptMarket 概念板块行情数据
type ConceptMarket struct {
	Open          string `json:"open"`          // 今开
	PreClose      string `json:"preClose"`      // 昨收
	Low           string `json:"low"`           // 最低
	High          string `json:"high"`          // 最高
	Volume        string `json:"volume"`        // 成交量
	ChangePercent string `json:"changePercent"` // 板块涨幅(%)
	ChangeRank    string `json:"changeRank"`    // 涨幅排名
	UpDownCount   string `json:"upDownCount"`   // 涨跌家数
	NetInflow     string `json:"netInflow"`     // 资金净流入
	DealAmount    string `json:"dealAmount"`    // 成交额
}

// ConceptStock 概念成分股
type ConceptStock struct {
	Code          string `json:"code"`          // 代码
	Name          string `json:"name"`          // 名称
	Price         string `json:"price"`         // 现价
	ChangePercent string `json:"changePercent"` // 涨跌幅(%)
	Change        string `json:"change"`        // 涨跌
	Speed         string `json:"speed"`         // 涨速(%)
	Turnover      string `json:"turnover"`      // 换手(%)
	VolumeRatio   string `json:"volumeRatio"`   // 量比
	Amplitude     string `json:"amplitude"`     // 振幅(%)
	DealAmount    string `json:"dealAmount"`    // 成交额
	FlowShares    string `json:"flowShares"`    // 流通股
	FlowMarketCap string `json:"flowMarketCap"` // 流通市值
	PERatio       string `json:"peRatio"`       // 市盈率
}

// ConceptKLineData 同花顺概念板块 K 线数据
type ConceptKLineData struct {
	Name       string             `json:"name"`       // 板块名称
	Total      int                `json:"total"`      // K 线总数
	Start      string             `json:"start"`      // 起始日期 YYYYMMDD
	Factor     float64            `json:"factor"`     // 价格缩放因子（如 1000）
	IssuePrice float64            `json:"issuePrice"` // 基准价
	KLines     []ConceptKLineItem `json:"kLines"`     // K 线列表
}

// ConceptKLineItem 单根 K 线
type ConceptKLineItem struct {
	Date   string  `json:"date"`   // 日期 YYYYMMDD
	Open   float64 `json:"open"`   // 开盘价
	Close  float64 `json:"close"`  // 收盘价
	Low    float64 `json:"low"`    // 最低价
	High   float64 `json:"high"`   // 最高价
	Volume float64 `json:"volume"` // 成交量
}
