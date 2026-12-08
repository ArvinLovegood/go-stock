package models

import (
	"time"

	"gorm.io/gorm"
)

// 宏观与市场统计：GDP/CPI/PPI/PMI、市场统计、全球指数。
//
// 拆分自 models.go：声明逐字保留，仅按业务切片归位。同包拆文件、不改包路径，
// 因此 87 个 import 方与 Wails 绑定里的类型全名都不受影响。

type GDP struct {
	REPORTDATE           string  `json:"REPORT_DATE" md:"报告时间"`
	TIME                 string  `json:"TIME" md:"报告期"`
	DOMESTICLPRODUCTBASE float64 `json:"DOMESTICL_PRODUCT_BASE" md:"国内生产总值(亿元)"`
	SUMSAME              float64 `json:"SUM_SAME" md:"国内生产总值同比增长(%)"`
	FIRSTPRODUCTBASE     float64 `json:"FIRST_PRODUCT_BASE" md:"第一产业(亿元)"`
	FIRSTSAME            int     `json:"FIRST_SAME" md:"第一产业同比增长(%)"`
	SECONDPRODUCTBASE    float64 `json:"SECOND_PRODUCT_BASE" md:"第二产业(亿元)"`
	SECONDSAME           float64 `json:"SECOND_SAME" md:"第二产业同比增长(%)"`
	THIRDPRODUCTBASE     float64 `json:"THIRD_PRODUCT_BASE" md:"第三产业(亿元)"`
	THIRDSAME            float64 `json:"THIRD_SAME" md:"第三产业同比增长(%)"`
}

type CPI struct {
	REPORTDATE         string  `json:"REPORT_DATE" md:"报告时间"`
	TIME               string  `json:"TIME" md:"报告期"`
	NATIONALBASE       float64 `json:"NATIONAL_BASE" md:"全国当月"`
	NATIONALSAME       float64 `json:"NATIONAL_SAME" md:"全国当月同比增长(%)"`
	NATIONALSEQUENTIAL float64 `json:"NATIONAL_SEQUENTIAL" md:"全国当月环比增长(%)"`
	NATIONALACCUMULATE float64 `json:"NATIONAL_ACCUMULATE" md:"全国当月累计"`
	CITYBASE           float64 `json:"CITY_BASE" md:"城市当月"`
	CITYSAME           float64 `json:"CITY_SAME" md:"城市当月同比增长(%)"`
	CITYSEQUENTIAL     float64 `json:"CITY_SEQUENTIAL" md:"城市当月环比增长(%)"`
	CITYACCUMULATE     int     `json:"CITY_ACCUMULATE" md:"城市当月累计"`
	RURALBASE          float64 `json:"RURAL_BASE" md:"农村当月"`
	RURALSAME          float64 `json:"RURAL_SAME" md:"农村当月同比增长(%)"`
	RURALSEQUENTIAL    int     `json:"RURAL_SEQUENTIAL" md:"农村当月环比增长(%)"`
	RURALACCUMULATE    float64 `json:"RURAL_ACCUMULATE" md:"农村当月累计"`
}

type PPI struct {
	REPORTDATE     string  `json:"REPORT_DATE" md:"报告时间"`
	TIME           string  `json:"TIME" md:"报告期"`
	BASE           float64 `json:"BASE" md:"当月"`
	BASESAME       float64 `json:"BASE_SAME" md:"当月同比增长(%)"`
	BASEACCUMULATE float64 `json:"BASE_ACCUMULATE" md:"累计"`
}

type PMI struct {
	REPORTDATE string  `md:"报告时间" json:"REPORT_DATE"`
	TIME       string  `md:"报告期" json:"TIME"`
	MAKEINDEX  float64 `md:"制造业指数" json:"MAKE_INDEX"`
	MAKESAME   float64 `md:"制造业指数同比增长(%)" json:"MAKE_SAME"`
	NMAKEINDEX float64 `md:"非制造业" json:"NMAKE_INDEX"`
	NMAKESAME  float64 `md:"非制造业同比增长(%)" json:"NMAKE_SAME"`
}

type GDPResult struct {
	Pages int   `json:"pages"`
	Data  []GDP `json:"data"`
	Count int   `json:"count"`
}

type CPIResult struct {
	Pages int   `json:"pages"`
	Data  []CPI `json:"data"`
	Count int   `json:"count"`
}

type PPIResult struct {
	Pages int   `json:"pages"`
	Data  []PPI `json:"data"`
	Count int   `json:"count"`
}

type PMIResult struct {
	Pages int   `json:"pages"`
	Data  []PMI `json:"data"`
	Count int   `json:"count"`
}

type GDPResp struct {
	DCResp
	GDPResult GDPResult `json:"result"`
}

type CPIResp struct {
	DCResp
	CPIResult CPIResult `json:"result"`
}

type PPIResp struct {
	DCResp
	PPIResult PPIResult `json:"result"`
}

type PMIResp struct {
	DCResp
	PMIResult PMIResult `json:"result"`
}

// GlobalStockIndex 全球股市指数缓存表
type GlobalStockIndex struct {
	gorm.Model
	Code       string `json:"code" gorm:"index"`   // 指数代码，如 DJI, IXIC, 000001
	Name       string `json:"name" md:"指数名称"`      // 指数名称，如 道琼斯, 上证指数
	Location   string `json:"location" md:"地区"`    // 地区，如 纽约, 上海
	Qtcode     string `json:"qtcode" gorm:"index"` // 行情代码，如 s_usDJI, sh000001
	State      string `json:"state" md:"状态"`       // 状态：open(开盘), close(收盘), break(休市)
	Zdf        string `json:"zdf" md:"涨跌幅(%)"`     // 涨跌幅百分比
	Zxj        string `json:"zxj" md:"最新点位"`       // 最新点位/价格
	Img        string `json:"img" md:"图标URL"`      // 图标URL
	Region     string `json:"region" gorm:"index"` // 区域：america(美洲), asia(亚洲), europe(欧洲), common(重点关注), other(其他)
	RegionName string `json:"regionName" md:"区域名称"`
}

func (GlobalStockIndex) TableName() string {
	return "global_stock_index"
}

type MarketStatistic struct {
	ID            uint      `json:"id" gorm:"primarykey"`
	DataDate      string    `json:"dataDate" gorm:"index;size:10"` // 日期 YYYY-MM-DD
	DataTime      string    `json:"dataTime" gorm:"index;size:8"`  // 时间 HH:MM
	UpCount       int       `json:"upCount"`                       // 上涨家数
	DownCount     int       `json:"downCount"`                     // 下跌家数
	UpRatio       float64   `json:"upRatio"`                       // 涨跌比(上涨家数占比)
	UpDownRatio   float64   `json:"upDownRatio"`                   // 市场情绪指标(上涨家数/下跌家数)
	SentimentDesc string    `json:"sentimentDesc" gorm:"size:20"`  // 市场情绪描述
	LimitUp       int       `json:"limitUp"`                       // 涨停家数
	LimitDown     int       `json:"limitDown"`                     // 跌停家数
	LimitRatio    float64   `json:"limitRatio"`                    // 涨跌停比(涨停/跌停)
	ShUpCount     int       `json:"shUpCount"`                     // 上海上涨家数
	ShDownCount   int       `json:"shDownCount"`                   // 上海下跌家数
	SzUpCount     int       `json:"szUpCount"`                     // 深圳上涨家数
	SzDownCount   int       `json:"szDownCount"`                   // 深圳下跌家数
	CreatedAt     time.Time `json:"createdAt" gorm:"autoCreateTime"`
}

func (MarketStatistic) TableName() string {
	return "market_statistic"
}
