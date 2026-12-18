package models

import "time"

// StockOrderFlowPriceDist 订单流价位档分布缓存表（筹码分布数据源）。
// 由逐笔成交按成交价聚合（A股最小价位变动 0.01 元，Price 即真实成交价）：
// 每股票每交易日每价位一行，可按价位 SQL 过滤/聚合。
// 历史日期不可变 → 永久缓存；当日数据盘中变化 → 不落库。
// 联合唯一索引：(stock_code, trade_date, price)。
type StockOrderFlowPriceDist struct {
	ID        uint      `json:"id" gorm:"primarykey"`
	StockCode string    `json:"stockCode" gorm:"uniqueIndex:idx_unique_ofpd;size:20"` // 归一化的 6 位数字代码
	TradeDate string    `json:"tradeDate" gorm:"uniqueIndex:idx_unique_ofpd;size:10"` // 交易日期 YYYY-MM-DD
	Price     float64   `json:"price" gorm:"uniqueIndex:idx_unique_ofpd"`             // 成交价（元，0.01 精度）
	BuyVol    int64     `json:"buyVol"`                                               // 该价位主动买成交量（股）
	SellVol   int64     `json:"sellVol"`                                              // 该价位主动卖成交量（股）
	Amount    float64   `json:"amount"`                                               // 该价位总成交额（元）
	TickCount int       `json:"tickCount"`                                            // 该价位成交笔数
	CachedAt  time.Time `json:"cachedAt"`                                             // 缓存时间
	CreatedAt time.Time `json:"createdAt" gorm:"autoCreateTime"`
}

// TableName 表名
func (StockOrderFlowPriceDist) TableName() string {
	return "stock_order_flow_price_dist"
}

// StockOrderFlowPriceDistMeta 价位档分布缓存元数据表（与分钟缓存 meta 分开，避免 total_count/IsEmpty 互覆）。
type StockOrderFlowPriceDistMeta struct {
	ID           uint      `json:"id" gorm:"primarykey"`
	StockCode    string    `json:"stockCode" gorm:"uniqueIndex:idx_unique_ofpd_meta;size:20"`
	TradeDate    string    `json:"tradeDate" gorm:"uniqueIndex:idx_unique_ofpd_meta;size:10"`
	LastSyncTime time.Time `json:"lastSyncTime"`
	TotalCount   int       `json:"totalCount"` // 价位档数
	IsEmpty      bool      `json:"isEmpty"`    // 空结果（越界/停牌日期负缓存）
	CreatedAt    time.Time `json:"createdAt" gorm:"autoCreateTime"`
	UpdatedAt    time.Time `json:"updatedAt" gorm:"autoUpdateTime"`
}

// TableName 表名
func (StockOrderFlowPriceDistMeta) TableName() string {
	return "stock_order_flow_price_dist_meta"
}
