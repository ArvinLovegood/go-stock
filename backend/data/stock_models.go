package data

// 股票域拆分（backend/data/stock 子包）后留在 data 包的类型。
//
// 留在 data 的原因：
//  1. Wails 绑定类型（frontend/wailsjs/go/models.ts 的 namespace data）必须定义在 package data：
//     StockInfo、StockBasic、FollowedStock、TradingRecord*、KLineData、Group、GroupStock、Concept、ConceptStock、
//     StockChangeItem、StockChangesResponse、FuturesPosition* 等；
//  2. 被 data 包留存代码或其他子包引用的共享类型：StockDataApi（export_table_api.go 与 eastmoney_bridge.go
//     中 F10 相关方法仍以它为接收者）、Tushare 请求/响应类型（tushare_data_api.go 使用）、IndexBasic（openai_crawler.go）、
//     MinuteData（binance_bridge.go）、AllStockInfoQuery / AllStockInfoPageData、StockBoardInfo、盘口变动统计类型、
//     HolidayDayInfo（stock 子包 HolidayInfoOn 的返回类型，见 stock_bridge.go）。
//
// StockDataApi 在 data 侧只保留表格导出与东财 F10 方法：股票行情实现位于 backend/data/stock
// （stock.StockDataApi），需要这些方法的调用方请直接使用 stockapi.NewStockDataApi()。

import (
	"time"

	httpclient "go-stock/backend/data/httpclient"
	"go-stock/backend/models"

	"github.com/go-resty/resty/v2"
	"gorm.io/gorm"
	"gorm.io/plugin/soft_delete"
)

type StockDataApi struct {
	client *resty.Client
	config *SettingConfig
}

func NewStockDataApi() *StockDataApi {
	return &StockDataApi{
		client: httpclient.SharedHTTPClient,
		config: GetSettingConfig(),
	}
}

type StockInfo struct {
	gorm.Model
	Date     string  `json:"日期" gorm:"index"`
	Time     string  `json:"时间" gorm:"index" `
	Code     string  `json:"股票代码" gorm:"index"`
	Name     string  `json:"股票名称" gorm:"index"`
	PrePrice float64 `json:"上次当前价格"`
	Price    string  `json:"当前价格"`
	Volume   string  `json:"成交的股票数"`
	Amount   string  `json:"成交金额"`
	Open     string  `json:"今日开盘价"`
	PreClose string  `json:"昨日收盘价"`
	High     string  `json:"今日最高价"`
	Low      string  `json:"今日最低价"`
	Bid      string  `json:"竞买价"`
	Ask      string  `json:"竞卖价"`
	B1P      string  `json:"买一报价"`
	B1V      string  `json:"买一申报"`
	B2P      string  `json:"买二报价"`
	B2V      string  `json:"买二申报"`
	B3P      string  `json:"买三报价"`
	B3V      string  `json:"买三申报"`
	B4P      string  `json:"买四报价"`
	B4V      string  `json:"买四申报"`
	B5P      string  `json:"买五报价"`
	B5V      string  `json:"买五申报"`
	A1P      string  `json:"卖一报价"`
	A1V      string  `json:"卖一申报"`
	A2P      string  `json:"卖二报价"`
	A2V      string  `json:"卖二申报"`
	A3P      string  `json:"卖三报价"`
	A3V      string  `json:"卖三申报"`
	A4P      string  `json:"卖四报价"`
	A4V      string  `json:"卖四申报"`
	A5P      string  `json:"卖五报价"`
	A5V      string  `json:"卖五申报"`
	Market   string  `json:"市场"`
	BA       string  `json:"盘前盘后"`
	BAChange string  `json:"盘前盘后涨跌幅"`

	//以下是字段值需二次计算
	ChangePercent     float64 `json:"changePercent"`     //涨跌幅
	ChangePrice       float64 `json:"changePrice"`       //涨跌额
	HighRate          float64 `json:"highRate"`          //最高涨跌
	LowRate           float64 `json:"lowRate"`           //最低涨跌
	CostPrice         float64 `json:"costPrice"`         //成本价
	CostVolume        int64   `json:"costVolume"`        //持仓数量
	Profit            float64 `json:"profit"`            //总盈亏率
	ProfitAmount      float64 `json:"profitAmount"`      //总盈亏金额
	ProfitAmountToday float64 `json:"profitAmountToday"` //今日盈亏金额

	Sort               int64   `json:"sort"` //排序
	AlarmChangePercent float64 `json:"alarmChangePercent"`
	AlarmPrice         float64 `json:"alarmPrice"`

	// 量比：仅沪深A股有值（腾讯行情直接提供），港股/美股/北交所为空
	VolumeRatio string `json:"量比" gorm:"-"`

	Groups []GroupStock `gorm:"-:all"`
}

func (receiver StockInfo) TableName() string {
	return "stock_info"
}

type TushareRequest struct {
	ApiName string `json:"api_name"`
	Token   string `json:"token"`
	Params  any    `json:"params"`
	Fields  string `json:"fields"`
}
type TushareResponse struct {
	RequestId string `json:"request_id"`
	Code      int    `json:"code"`
	Data      any    `json:"data"`
	Msg       string `json:"msg"`
}

/*
	字段	类型	说明
	ts_code	str	TS代码
	symbol	str	股票代码
	name	str	股票名称
	area	str	地域
	industry	str	所属行业
	fullname	str	股票全称
	enname	str	英文全称
	cnspell	str	拼音缩写
	market	str	市场类型
	exchange	str	交易所代码
	curr_type	str	交易货币
	list_status	str	上市状态 L上市 D退市 P暂停上市
	list_date	str	上市日期
	delist_date	str	退市日期
	is_hs	str	是否沪深港通标的，N否 H沪股通 S深股通
	act_name	str	实控人名称
	act_ent_type	str	实控人企业性质*/

type StockBasic struct {
	gorm.Model
	TsCode     string `json:"ts_code" gorm:"index"`
	Symbol     string `json:"symbol" gorm:"index"`
	Name       string `json:"name" gorm:"index"`
	Area       string `json:"area"`
	Industry   string `json:"industry" gorm:"index"`
	Fullname   string `json:"fullname"`
	Ename      string `json:"enname"`
	Cnspell    string `json:"cnspell"`
	Market     string `json:"market"`
	Exchange   string `json:"exchange"`
	CurrType   string `json:"curr_type"`
	ListStatus string `json:"list_status"`
	ListDate   string `json:"list_date"`
	DelistDate string `json:"delist_date"`
	IsHs       string `json:"is_hs"`
	ActName    string `json:"act_name"`
	ActEntType string `json:"act_ent_type"`
	BKName     string `json:"bk_name"`
	BKCode     string `json:"bk_code"`
}

type FollowedStock struct {
	StockCode          string
	Name               string
	Volume             int64
	CostPrice          float64
	Price              float64
	PriceChange        float64
	ChangePercent      float64
	AlarmChangePercent float64
	AlarmPrice         float64
	Time               time.Time
	Sort               int64
	Cron               *string
	IsDel              soft_delete.DeletedAt `gorm:"softDelete:flag"`
	Groups             []GroupStock          `gorm:"foreignKey:StockCode;references:StockCode"`
	AiConfigId         int
	EntryPrice         float64
	TakeProfitPrice    float64
	StopLossPrice      float64
}

func (receiver FollowedStock) TableName() string {
	return "followed_stock"
}

// TradingRecord 交易日志结构体
type TradingRecord struct {
	ID              uint   `gorm:"primaryKey"`
	StockCode       string `gorm:"index"`
	StockName       string
	Direction       string `gorm:"index"` // 买入/卖出
	Price           float64
	Volume          int64
	Amount          float64   `gorm:"-"` // 计算字段: Price * Volume
	TradingTime     time.Time `gorm:"index"`
	Reason          string    `gorm:"type:text"`
	StopLossPrice   float64
	TakeProfitPrice float64
	Fee             float64
	MarketValue     float64
	Mindset         string `gorm:"type:text"`
	// RecordedClosePrice 保存时写入的当日收盘价或现价快照，列表盈亏计算优先使用，减少重复请求行情
	RecordedClosePrice float64 `json:"recordedClosePrice" gorm:"column:recorded_close_price"`
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

func (receiver TradingRecord) TableName() string {
	return "trading_records"
}

// TradingRecordListQuery 交易日志列表查询（与前端分页、筛选参数一致）
type TradingRecordListQuery struct {
	Page      int    `json:"page"`
	PageSize  int    `json:"pageSize"`
	Keyword   string `json:"keyword"`   // 股票代码或名称模糊匹配
	Direction string `json:"direction"` // 买入 / 卖出，空表示全部
	StartDate string `json:"startDate"` // yyyy-MM-dd，交易时间起始（含当日 0 点）
	EndDate   string `json:"endDate"`   // yyyy-MM-dd，交易时间结束（含当日）
}

// TradingRecordPageData 交易日志分页结果
type TradingRecordPageData struct {
	List       []TradingRecordItem `json:"list"`
	Total      int64               `json:"total"`
	Page       int                 `json:"page"`
	PageSize   int                 `json:"pageSize"`
	TotalPages int                 `json:"totalPages"`
}

// TradingRecordItem 交易日志项（包含盈亏信息）
type TradingRecordItem struct {
	TradingRecord
	ClosePrice    float64 `json:"closePrice"`    // 收盘价或最新价
	ProfitAmount  float64 `json:"profitAmount"`  // 盈亏金额
	ProfitPercent float64 `json:"profitPercent"` // 盈亏收益率
}

type TradingRecordStatistics struct {
	TotalBuyAmount  float64 `json:"totalBuyAmount"`
	TotalSellAmount float64 `json:"totalSellAmount"`
	TotalProfit     float64 `json:"totalProfit"`
	ProfitRate      float64 `json:"profitRate"`
	HoldingsAmount  float64 `json:"holdingsAmount"`
	CurrentValue    float64 `json:"currentValue"`
	StockCount      int64   `json:"stockCount"`
	// 当日交易盈亏与收益（基于今日交易记录计算）
	TodayBuyAmount      float64 `json:"todayBuyAmount"`      // 今日买入总额
	TodaySellAmount     float64 `json:"todaySellAmount"`     // 今日卖出总额
	TodayRealizedProfit float64 `json:"todayRealizedProfit"` // 今日已实现盈亏（卖出）
	TodayFloatingProfit float64 `json:"todayFloatingProfit"` // 今日浮动盈亏（今日买入按现价计算）
	TodayProfit         float64 `json:"todayProfit"`         // 今日总盈亏 = 已实现 + 浮动
	TodayProfitRate     float64 `json:"todayProfitRate"`     // 今日收益率
}

// TradingRecordImportResult 交易日志批量导入结果
type TradingRecordImportResult struct {
	Total    int    `json:"total"`    // 文件总记录数
	Imported int    `json:"imported"` // 成功导入条数
	Skipped  int    `json:"skipped"`  // 跳过（已存在/重复）条数
	Failed   int    `json:"failed"`   // 解析失败条数
	Message  string `json:"message"`  // 汇总提示
}

type TushareStockBasicResponse struct {
	TushareResponse
	Data StockBasicResponse `json:"data"`
}

type StockBasicResponse struct {
	Fields  []string `json:"fields"`
	Items   [][]any  `json:"items"`
	HasMore bool     `json:"has_more"`
	Count   int      `json:"count"`
}

func (receiver StockBasic) TableName() string {
	return "tushare_stock_basic"
}

type IndexBasic struct {
	gorm.Model
	TsCode        string  `json:"ts_code" gorm:"index"`
	Symbol        string  `json:"symbol" gorm:"index"`
	Name          string  `json:"name" gorm:"index"`
	FullName      string  `json:"fullname"`
	IndexType     string  `json:"index_type"`
	IndexCategory string  `json:"category"`
	Market        string  `json:"market"`
	ListDate      string  `json:"list_date"`
	BaseDate      string  `json:"base_date"`
	BasePoint     float64 `json:"base_point"`
	Publisher     string  `json:"publisher"`
	WeightRule    string  `json:"weight_rule"`
	DESC          string  `json:"desc"`
}

func (IndexBasic) TableName() string {
	return "tushare_index_basic"
}

type KLineData struct {
	Day           string            `json:"day" md:"时间/日期"`
	Open          string            `json:"open" md:"开盘价"`
	Close         string            `json:"close" md:"收盘价"`
	High          string            `json:"high" md:"最高价"`
	Low           string            `json:"low" md:"最低价"`
	Volume        string            `json:"volume" md:"成交量"`
	Amount        string            `json:"amount" md:"成交额"`
	ChangePercent string            `json:"changePercent" md:"涨跌幅"`
	ChangeValue   string            `json:"changeValue" md:"涨跌额"`
	Amplitude     string            `json:"amplitude" md:"振幅"`
	TurnoverRate  string            `json:"turnoverRate" md:"换手率"`
	VolumeRatio   string            `json:"volumeRatio" md:"量比"`
	MA            map[string]string `json:"ma,omitempty" md:"均线"` // 周期 -> 均线值，如 "5":"12.34"，由 GetKLineWithMA 填充
}

type MinuteData struct {
	Time   string  `json:"time"`
	Price  float64 `json:"price"`
	Volume float64 `json:"volume"`
	Amount float64 `json:"amount"`
}

// AllStockInfoQuery 分页查询参数
type AllStockInfoQuery struct {
	Page          int    `form:"page" json:"page"`                 // 页码
	PageSize      int    `form:"pageSize" json:"pageSize"`         // 每页大小
	SecurityCode  string `form:"securityCode" json:"securityCode"` // 股票代码筛选
	SecurityName  string `form:"securityName" json:"securityName"` // 股票名称筛选
	Market        string `form:"market" json:"market"`             // 交易所筛选
	Industry      string `form:"industry" json:"industry"`         // 行业筛选
	Concept       string `form:"concept" json:"concept"`           // 概念筛选
	MinPrice      string `form:"minPrice" json:"minPrice"`         // 最低价筛选
	MaxPrice      string `form:"maxPrice" json:"maxPrice"`         // 最高价筛选
	MinChange     string `form:"minChange" json:"minChange"`       // 最小涨跌幅筛选
	MaxChange     string `form:"maxChange" json:"maxChange"`       // 最大涨跌幅筛选
	SearchKeyWord string `form:"searchKeyWord" json:"searchKeyWord"`
}

// AllStockInfoPageData 分页查询结果
type AllStockInfoPageData struct {
	List       []models.AllStockInfo `json:"list"`
	Total      int64                 `json:"total"`
	Page       int                   `json:"page"`
	PageSize   int                   `json:"pageSize"`
	TotalPages int                   `json:"totalPages"`
}

// StockBoardInfo 股票所属行业/概念（供前端按板块、概念过滤信号）
type StockBoardInfo struct {
	Code     string   `json:"code"`     // 精简代码（000651）
	SecuCode string   `json:"secuCode"` // 全代码（000651.SZ）
	Name     string   `json:"name"`
	Industry string   `json:"industry"`
	Concepts []string `json:"concepts"`
}

type Group struct {
	gorm.Model
	Name string `json:"name" gorm:"index"`
	Sort int    `json:"sort"`
}

func (Group) TableName() string {
	return "stock_groups"
}

type GroupStock struct {
	gorm.Model
	StockCode string `json:"stockCode" gorm:"index"`
	GroupId   int    `json:"groupId" gorm:"index"`
	GroupInfo Group  `json:"groupInfo" gorm:"foreignKey:GroupId;references:ID"`
}

func (GroupStock) TableName() string {
	return "group_stock_info"
}

// Concept 概念标签（与分组系统完全独立，不产生页签）
type Concept struct {
	gorm.Model
	Name string `json:"name" gorm:"uniqueIndex"` // DB 级唯一索引（并发兜底）
	Sort int    `json:"sort"`
}

func (Concept) TableName() string {
	return "stock_concepts"
}

// ConceptStock 概念-股票归属关系（多对多）
type ConceptStock struct {
	gorm.Model
	StockCode   string  `json:"stockCode" gorm:"index"`
	ConceptId   int     `json:"conceptId" gorm:"index"`
	ConceptInfo Concept `json:"conceptInfo" gorm:"foreignKey:ConceptId;references:ID"`
}

func (ConceptStock) TableName() string {
	return "stock_concept_relation"
}

type StockChangeItem struct {
	Time       string  `json:"time" md:"时间"`
	Code       string  `json:"code" md:"股票代码"`
	Name       string  `json:"name" md:"股票名称"`
	Market     int     `json:"market" md:"-"`
	ChangeType int     `json:"changeType" md:"-"`
	TypeName   string  `json:"typeName" md:"异动类型"`
	Volume     int64   `json:"volume" md:"数量"`
	Price      float64 `json:"price" md:"价格"`
	ChangeRate float64 `json:"changeRate" md:"涨跌幅(%)"`
	Amount     float64 `json:"amount" md:"金额"`
	Industry   string  `json:"industry" md:"所属行业"`
	Concept    string  `json:"concept" md:"所属概念"`
}

type StockChangesResponse struct {
	TotalCount int               `json:"totalCount"`
	Data       []StockChangeItem `json:"data"`
}

type DailyChangeStats struct {
	ChangeDate string `json:"changeDate"`
	TotalCount int64  `json:"totalCount"`
	UpCount    int64  `json:"upCount"`
	DownCount  int64  `json:"downCount"`
	LimitUp    int64  `json:"limitUp"`
	LimitDown  int64  `json:"limitDown"`
}

type ChangeTypeDailyStats struct {
	ChangeDate string `json:"changeDate"`
	TypeName   string `json:"typeName"`
	Count      int64  `json:"count"`
}

type ChangeRankItem struct {
	Name      string `json:"name"`
	Code      string `json:"code,omitempty"`
	Count     int64  `json:"count"`
	UpCount   int64  `json:"upCount"`
	DownCount int64  `json:"downCount"`
}

type ChangeRankResult struct {
	TopStocks     []ChangeRankItem `json:"topStocks"`
	TopIndustries []ChangeRankItem `json:"topIndustries"`
	TopConcepts   []ChangeRankItem `json:"topConcepts"`
}

type DailyDimensionStats struct {
	ChangeDate string `json:"changeDate"`
	UpCount    int64  `json:"upCount"`
	DownCount  int64  `json:"downCount"`
	TotalCount int64  `json:"totalCount"`
}

type TypeCountStats struct {
	TypeName   string `json:"typeName"`
	UpCount    int64  `json:"upCount"`
	DownCount  int64  `json:"downCount"`
	TotalCount int64  `json:"totalCount"`
}

// FuturesPositionRow 单个交易日的前20会员持仓汇总（单位：手）
type FuturesPositionRow struct {
	TradeDate     string  `json:"tradeDate" md:"交易日"`
	SettlePrice   float64 `json:"settlePrice" md:"结算价"`
	LongPosition  int64   `json:"longPosition" md:"多单持仓(手)"`
	LongChange    int64   `json:"longChange" md:"多单增减(手)"`
	ShortPosition int64   `json:"shortPosition" md:"空单持仓(手)"`
	ShortChange   int64   `json:"shortChange" md:"空单增减(手)"`
	NetPosition   int64   `json:"netPosition" md:"净持仓(手)"`
	IndexClose    float64 `json:"indexClose" md:"现货指数收盘"`
	IndexChange   float64 `json:"indexChange" md:"指数涨跌"`
	Basis         float64 `json:"basis" md:"基差"`
}

// FuturesMemberRank 前20会员持仓明细（中金所 CSV，单位：手）
type FuturesMemberRank struct {
	Contract      string `json:"contract" md:"合约"`
	Rank          int    `json:"rank" md:"排名"`
	VolName       string `json:"volName" md:"成交量会员"`
	Volume        int64  `json:"volume" md:"成交量"`
	VolChange     int64  `json:"volChange" md:"成交量增减"`
	LongName      string `json:"longName" md:"持买单会员"`
	LongPosition  int64  `json:"longPosition" md:"持买单量"`
	LongChange    int64  `json:"longChange" md:"持买单增减"`
	ShortName     string `json:"shortName" md:"持卖单会员"`
	ShortPosition int64  `json:"shortPosition" md:"持卖单量"`
	ShortChange   int64  `json:"shortChange" md:"持卖单增减"`
}

// FuturesPositionResp 期指持仓趋势响应
type FuturesPositionResp struct {
	Variety      string               `json:"variety"`      // 品种代码：IF/IH/IC/IM
	VarietyName  string               `json:"varietyName"`  // 品种名称：沪深300股指期货...
	ContractCode string               `json:"contractCode"` // 主力合约：IF2609
	IndexCode    string               `json:"indexCode"`    // 对应现货指数代码：sh000300
	Source       string               `json:"source"`       // 数据源：eastmoney / cffex
	Rows         []FuturesPositionRow `json:"rows"`         // 按交易日升序
}

// FuturesPositionBrief 期指持仓概要（供 AI 工具输出）
type FuturesPositionBrief struct {
	Variety       string  `md:"品种"`
	ContractCode  string  `md:"主力合约"`
	TradeDate     string  `md:"数据日期"`
	LongPosition  int64   `md:"多单持仓(手)"`
	LongChange    int64   `md:"多单增减(手)"`
	ShortPosition int64   `md:"空单持仓(手)"`
	ShortChange   int64   `md:"空单增减(手)"`
	NetPosition   int64   `md:"净持仓(手)"`
	IndexClose    float64 `md:"指数收盘"`
	Basis         float64 `md:"基差"`
}

// BuildFuturesPositionBrief 从趋势数据提取最新一期概要
func BuildFuturesPositionBrief(resp *FuturesPositionResp) FuturesPositionBrief {
	brief := FuturesPositionBrief{
		Variety:      resp.Variety,
		ContractCode: resp.ContractCode,
	}
	if len(resp.Rows) == 0 {
		return brief
	}
	last := resp.Rows[len(resp.Rows)-1]
	brief.TradeDate = last.TradeDate
	brief.LongPosition = last.LongPosition
	brief.LongChange = last.LongChange
	brief.ShortPosition = last.ShortPosition
	brief.ShortChange = last.ShortChange
	brief.NetPosition = last.NetPosition
	brief.IndexClose = last.IndexClose
	brief.Basis = last.Basis
	return brief
}

// HolidayDayInfo 单日节假日信息（节假日名称/类型/工资倍数/连休天数）。
type HolidayDayInfo struct {
	IsHoliday bool   // true=法定假（休市），false=调休补班（上班）
	Name      string // 节假日/补班名称
	Wage      int    // 工资倍数：2=法定假（3倍工资），3=调休假（2倍工资），1=普通
	Rest      int    // 连休天数
}
