package data

// K 线域经由 Wails 绑定暴露给前端、或被 data 留存代码 / 其它子包引用的数据类型。
// Wails 按类型所在包生成前端 TS 命名空间（见 frontend/wailsjs/go/models.ts 的 namespace data），
// 这些类型必须留在 data 包；K 线数据源实现已拆至 backend/data/kline，通过 data.KLineSourceResult 等引用。

type KLineSourceResult struct {
	Data   *[]KLineData `json:"data"`
	Source string       `json:"source"`
}

// GlobalIndexTrendItem 海外指数分时数据点
type GlobalIndexTrendItem struct {
	Time     string  `json:"time"`     // 时间 "2026-08-19 08:00"
	Price    float64 `json:"price"`    // 最新价
	AvgPrice float64 `json:"avgPrice"` // 均价
	Volume   float64 `json:"volume"`   // 成交量(手)
	Amount   float64 `json:"amount"`   // 成交额
}

// GlobalIndexTrendResult 海外指数分时走势返回
type GlobalIndexTrendResult struct {
	Code     string                 `json:"code"`     // 东财代码，如 KS11
	Name     string                 `json:"name"`     // 名称，如 韩国KOSPI
	PreClose float64                `json:"preClose"` // 昨收
	Date     string                 `json:"date"`     // 数据日期 YYYY-MM-DD
	Items    []GlobalIndexTrendItem `json:"items"`    // 分时数据
}
