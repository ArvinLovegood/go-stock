package data

import "gorm.io/gorm"

// 基金域经由 Wails 绑定暴露给前端的数据类型。
// Wails 按类型所在包生成前端 TS 命名空间（见 frontend/wailsjs/go/models.ts 的 namespace data），
// 这些类型必须留在 data 包；基金抓取逻辑已拆至 backend/data/fund，通过 data.FundBasic 等引用。

type FollowedFund struct {
	gorm.Model
	Code string `json:"code" gorm:"index"`
	Name string `json:"name"`

	NetUnitValue     *float64 `json:"netUnitValue"`
	NetUnitValueDate string   `json:"netUnitValueDate"`
	NetEstimatedUnit *float64 `json:"netEstimatedUnit"`
	NetEstimatedTime string   `json:"netEstimatedUnitTime"`
	NetAccumulated   *float64 `json:"netAccumulated"`

	NetEstimatedRate *float64 `json:"netEstimatedRate"`

	NetUnitValuePrev *float64 `json:"netUnitValuePrev"`
	NetActualRate    *float64 `json:"netActualRate"`

	FundBasic FundBasic `json:"fundBasic" gorm:"foreignKey:Code;references:Code"`
}

func (FollowedFund) TableName() string {
	return "followed_fund"
}

type FundBasic struct {
	gorm.Model
	Code           string `json:"code" gorm:"index"`
	Name           string `json:"name"`
	FullName       string `json:"fullName"`
	Type           string `json:"type"`
	Establishment  string `json:"establishment"`
	Scale          string `json:"scale"`
	Company        string `json:"company"`
	Manager        string `json:"manager"`
	Rating         string `json:"rating"`
	TrackingTarget string `json:"trackingTarget"`

	NetUnitValue     *float64 `json:"netUnitValue"`
	NetUnitValueDate string   `json:"netUnitValueDate"`
	NetEstimatedUnit *float64 `json:"netEstimatedUnit"`
	NetEstimatedTime string   `json:"netEstimatedUnitTime"`
	NetAccumulated   *float64 `json:"netAccumulated"`

	NetGrowth1   *float64 `json:"netGrowth1"`
	NetGrowth3   *float64 `json:"netGrowth3"`
	NetGrowth6   *float64 `json:"netGrowth6"`
	NetGrowth12  *float64 `json:"netGrowth12"`
	NetGrowth36  *float64 `json:"netGrowth36"`
	NetGrowth60  *float64 `json:"netGrowth60"`
	NetGrowthYTD *float64 `json:"netGrowthYTD"`
	NetGrowthAll *float64 `json:"netGrowthAll"`
}

func (FundBasic) TableName() string {
	return "fund_basic"
}

type FollowedFundPagedResult struct {
	Items      []FollowedFund `json:"items"`
	TotalCount int64          `json:"totalCount"`
	PageIndex  int            `json:"pageIndex"`
	PageSize   int            `json:"pageSize"`
	TotalPages int            `json:"totalPages"`
}

type FundHistoryNetValue struct {
	Date        string  `json:"date"`
	NetValue    float64 `json:"netValue"`
	AccumValue  float64 `json:"accumValue"`
	DailyGrowth float64 `json:"dailyGrowth"`
	BuyStatus   string  `json:"buyStatus"`
	SellStatus  string  `json:"sellStatus"`
}

type FundHoldingStock struct {
	Rank       int      `json:"rank"`
	StockCode  string   `json:"stockCode"`
	StockName  string   `json:"stockName"`
	Ratio      float64  `json:"ratio"`
	Shares     string   `json:"shares"`
	MarketCap  string   `json:"marketCap"`
	Quarter    string   `json:"quarter"`
	Price      *float64 `json:"price"`
	ChangeRate *float64 `json:"changeRate"`
	Market     string   `json:"market"`
}

type FundRankingItem struct {
	Code             string   `json:"code"`
	Name             string   `json:"name"`
	Pinyin           string   `json:"pinyin"`
	NetValueDate     string   `json:"netValueDate"`
	NetUnitValue     *float64 `json:"netUnitValue"`
	NetAccumulated   *float64 `json:"netAccumulated"`
	DailyGrowth      *float64 `json:"dailyGrowth"`
	WeekGrowth       *float64 `json:"weekGrowth"`
	MonthGrowth      *float64 `json:"monthGrowth"`
	ThreeMonthGrowth *float64 `json:"threeMonthGrowth"`
	SixMonthGrowth   *float64 `json:"sixMonthGrowth"`
	YearGrowth       *float64 `json:"yearGrowth"`
	TwoYearGrowth    *float64 `json:"twoYearGrowth"`
	ThreeYearGrowth  *float64 `json:"threeYearGrowth"`
	YTDGrowth        *float64 `json:"ytdGrowth"`
	SinceInception   *float64 `json:"sinceInception"`
	EstablishDate    string   `json:"establishDate"`
	Purchasable      bool     `json:"purchasable"`
	Scale            *float64 `json:"scale"`
	PurchaseRate     *float64 `json:"purchaseRate"`
	DiscountRate     *float64 `json:"discountRate"`
	FundTypeDetail   string   `json:"fundTypeDetail"`
}

type FundRankingResult struct {
	Items      []FundRankingItem `json:"items"`
	TotalCount int               `json:"totalCount"`
	PageIndex  int               `json:"pageIndex"`
	PageSize   int               `json:"pageSize"`
	TotalPages int               `json:"totalPages"`
}

type FundSearchItem struct {
	Code string `json:"code"`
	Name string `json:"name"`
	Type string `json:"type"`
}
