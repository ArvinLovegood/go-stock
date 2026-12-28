package data

import (
	"encoding/json"
	"sort"
)

// 信号域经由 Wails 绑定暴露给前端的数据类型。
// Wails 按类型所在包生成前端 TS 命名空间（见 frontend/wailsjs/go/models.ts 的 namespace data），
// 这些类型必须留在 data 包；买卖点 / MASS 预警扫描、MASS 回测与筹码分布算法已拆至 backend/data/signal，
// 通过 data.MarketSignalScanRequest 等引用。

// ChipBin 表示某个价位区间的筹码占比/数量（用于筹码图/筹码分布）。
type ChipBin struct {
	Price float64 `json:"price"` // 价位（使用该 bin 的中心价）
	Vol   float64 `json:"vol"`   // 该价位筹码量（相对量，来源于成交量累计）
	Ratio float64 `json:"ratio"` // 占比（Vol / SumVol）
}

// ChipDistributionResult 输出给前端/AI 的筹码分布结果。
type ChipDistributionResult struct {
	StockCode   string    `json:"stockCode"`
	Days        int       `json:"days"`
	Bins        int       `json:"bins"`
	Current     float64   `json:"current"`     // 最新收盘价（取最后一根 K）
	AvgCost     float64   `json:"avgCost"`     // 平均成本（加权均价）
	ProfitRatio float64   `json:"profitRatio"` // 获利筹码占比（价位 <= Current）
	MinPrice    float64   `json:"minPrice"`
	MaxPrice    float64   `json:"maxPrice"`
	SumVol      float64   `json:"sumVol"`
	Items       []ChipBin `json:"items"`
}

func (r *ChipDistributionResult) TopN(n int) []ChipBin {
	if r == nil || len(r.Items) == 0 || n <= 0 {
		return nil
	}
	cp := make([]ChipBin, len(r.Items))
	copy(cp, r.Items)
	sort.Slice(cp, func(i, j int) bool { return cp[i].Ratio > cp[j].Ratio })
	if n > len(cp) {
		n = len(cp)
	}
	return cp[:n]
}

func (r *ChipDistributionResult) ToJSON(pretty bool) string {
	if r == nil {
		return "{}"
	}
	var b []byte
	var err error
	if pretty {
		b, err = json.MarshalIndent(r, "", "  ")
	} else {
		b, err = json.Marshal(r)
	}
	if err != nil {
		return "{}"
	}
	return string(b)
}

// MarketSignalScanRequest 全市场扫描请求
type MarketSignalScanRequest struct {
	Markets    []string `json:"markets"`    // 市场范围：SH/SZ/BJ 任意组合；空=全部
	Boards     []string `json:"boards"`     // 板块细分：main/gem/star/bj 任意组合；空=全部
	Klt        string   `json:"klt"`        // 周期（101=日K，5/15/30/60=分时…）
	MinScore   int      `json:"minScore"`   // 灵敏度档：4=灵敏 6=标准 7=严格（与前端 BUY_SELL_SCORE_OPTIONS 一致）
	RecentDays int      `json:"recentDays"` // 只保留最近 N 个交易日内的信号
	// Routes 参与共振的路由。空 = 全部 15 路加日K扩展维度，与旧扫描一致。
	Routes []string `json:"routes"`
	// CombMode score / any / all，空按 score。
	CombMode string `json:"combMode"`
}

// MarketSignalScanProgress 扫描进度快照
type MarketSignalScanProgress struct {
	Running    bool   `json:"running"`
	Total      int    `json:"total"`     // 本轮计划扫描的股票数
	Scanned    int    `json:"scanned"`   // 已扫描数
	Hits       int    `json:"hits"`      // 命中信号数
	Current    string `json:"current"`   // 当前正在扫描的股票（名称+代码）
	StartedAt  int64  `json:"startedAt"` // 开始时间（毫秒）
	FinishedAt int64  `json:"finishedAt"`
	Error      string `json:"error"`
}

// MassBacktestRequest 回测请求
type MassBacktestRequest struct {
	Markets      []string `json:"markets"`      // 市场范围：SH/SZ/BJ 任意组合；空=全部
	Boards       []string `json:"boards"`       // 板块细分：main/gem/star/bj 任意组合；空=全部
	LookbackBars int      `json:"lookbackBars"` // 日K回看根数（300~800，默认 500）
	SampleLimit  int      `json:"sampleLimit"`  // 只回测前 N 只（0=全部），用于快速抽样
}

// MassBacktestProgress 回测进度快照
type MassBacktestProgress struct {
	Running    bool   `json:"running"`
	Total      int    `json:"total"`
	Scanned    int    `json:"scanned"`
	Events     int    `json:"events"` // 已产生入场事件数
	Current    string `json:"current"`
	StartedAt  int64  `json:"startedAt"`
	FinishedAt int64  `json:"finishedAt"`
	Error      string `json:"error"`
}

// MassZoneScanRequest 全市场 MASS 预警扫描请求
type MassZoneScanRequest struct {
	Markets       []string `json:"markets"`       // 市场范围：SH/SZ/BJ 任意组合；空=全部
	Boards        []string `json:"boards"`        // 板块细分：main/gem/star/bj 任意组合；空=全部
	Klt           string   `json:"klt"`           // K线周期：101=日K 1/5/15/30/60=分钟 102=周K；空=日K
	MinTrendScore int      `json:"minTrendScore"` // 多头/上升趋势最低满足数（1~5，默认 3；大于自选个数时钳制到自选个数）
	TrendChecks   []string `json:"trendChecks"`   // 自选趋势指标：ma_align/ma20_up/supertrend/adx/donchian；空=全部 5 个
	MinZoneBars   int      `json:"minZoneBars"`   // 进入预警根数下限（一根K线=一个周期，0=不限）
	MaxZoneBars   int      `json:"maxZoneBars"`   // 进入预警根数上限（一根K线=一个周期，0=不限）
}

// MassZoneScanProgress 扫描进度快照
type MassZoneScanProgress struct {
	Running    bool   `json:"running"`
	Total      int    `json:"total"`
	Scanned    int    `json:"scanned"`
	Hits       int    `json:"hits"`
	Current    string `json:"current"`
	StartedAt  int64  `json:"startedAt"`
	FinishedAt int64  `json:"finishedAt"`
	Error      string `json:"error"`
}

// WaveTrendScanRequest 全市场 WaveTrend 极值扫描请求
type WaveTrendScanRequest struct {
	Markets   []string `json:"markets"`   // 市场范围：SH/SZ/BJ 任意组合；空=全部
	Boards    []string `json:"boards"`    // 板块细分：main/gem/star/bj 任意组合；空=全部
	Klt       string   `json:"klt"`       // K线周期：101=日K 1/5/15/30/60=分钟 102=周K；空=日K
	Side      string   `json:"side"`      // both / oversold / overbought；空=both
	Level     float64  `json:"level"`     // 极值阈值，默认 53；60 为极端区
	CrossOnly bool     `json:"crossOnly"` // true=只保留极值区内刚发生的金叉/死叉
}

// WaveTrendScanProgress 扫描进度快照
type WaveTrendScanProgress struct {
	Running    bool   `json:"running"`
	Total      int    `json:"total"`
	Scanned    int    `json:"scanned"`
	Hits       int    `json:"hits"`
	Current    string `json:"current"`
	StartedAt  int64  `json:"startedAt"`
	FinishedAt int64  `json:"finishedAt"`
	Error      string `json:"error"`
}
