package models

import "time"

// StockOrderFlowCache 订单流分钟聚合明细缓存表（gotdx 历史逐笔聚合结果持久化，避免重复请求）。
// 历史日期逐笔不可变 → 永久缓存；当日数据盘中变化 → 不落库。
// 联合唯一索引：(stock_code, trade_date, minute)，明细按列存储便于 SQL 过滤/聚合。
type StockOrderFlowCache struct {
	ID            uint      `json:"id" gorm:"primarykey"`
	StockCode     string    `json:"stockCode" gorm:"uniqueIndex:idx_unique_ofc;size:20"`  // 归一化的 6 位数字代码
	TradeDate     string    `json:"tradeDate" gorm:"uniqueIndex:idx_unique_ofc;size:10"`  // 交易日期 YYYY-MM-DD
	Minute        string    `json:"minute" gorm:"uniqueIndex:idx_unique_ofc;size:5"`      // 分钟 HH:MM
	BuyVol        int64     `json:"buyVol"`                                               // 主动买成交量（股）
	SellVol       int64     `json:"sellVol"`                                              // 主动卖成交量（股）
	Delta         int64     `json:"delta"`                                                // 分钟 Delta = 买量 − 卖量
	CumDelta      int64     `json:"cumDelta"`                                             // 截至该分钟累计 Delta
	Amount        float64   `json:"amount"`                                               // 分钟总成交额（元）
	TickCount     int       `json:"tickCount"`                                            // 分钟成交笔数（供动态大单阈值统计）
	BigBuyCount   int       `json:"bigBuyCount"`                                          // 大单主动买笔数（单笔≥当日动态阈值）
	BigSellCount  int       `json:"bigSellCount"`                                         // 大单主动卖笔数
	BigBuyAmount  float64   `json:"bigBuyAmount"`                                         // 大单主动买成交额（元）
	BigSellAmount float64   `json:"bigSellAmount"`                                        // 大单主动卖成交额（元）
	CachedAt      time.Time `json:"cachedAt"`                                             // 缓存时间
	CreatedAt     time.Time `json:"createdAt" gorm:"autoCreateTime"`
}

// TableName 表名
func (StockOrderFlowCache) TableName() string {
	return "stock_order_flow_cache"
}

// StockOrderFlowCacheMeta 订单流缓存元数据表（记录每股票每交易日最后同步时间/条数/是否空结果）。
type StockOrderFlowCacheMeta struct {
	ID           uint      `json:"id" gorm:"primarykey"`
	StockCode    string    `json:"stockCode" gorm:"uniqueIndex:idx_unique_ofc_meta;size:20"` // 归一化的 6 位数字代码
	TradeDate    string    `json:"tradeDate" gorm:"uniqueIndex:idx_unique_ofc_meta;size:10"` // 交易日期 YYYY-MM-DD
	LastSyncTime time.Time `json:"lastSyncTime"`                                             // 最后一次拉取 gotdx 的时间
	TotalCount   int       `json:"totalCount"`                                               // 缓存分钟条数
	IsEmpty      bool      `json:"isEmpty"`                                                  // 空结果（越界/停牌日期负缓存）
	CreatedAt    time.Time `json:"createdAt" gorm:"autoCreateTime"`
	UpdatedAt    time.Time `json:"updatedAt" gorm:"autoUpdateTime"`
}

// TableName 表名
func (StockOrderFlowCacheMeta) TableName() string {
	return "stock_order_flow_cache_meta"
}
