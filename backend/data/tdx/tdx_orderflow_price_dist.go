package tdx

import (
	"fmt"
	stockdata "go-stock/backend/data"
	"go-stock/backend/db"
	"go-stock/backend/logger"
	"go-stock/backend/models"
	"strings"
	"time"

	"github.com/bensema/gotdx/types"
)

// ---------- 价位档分布（筹码分布数据源）：逐笔 → 价位聚合 ----------
//
// 与 GetStockOrderFlow 同套路：当日走实时逐笔、历史走历史逐笔（保留范围有限），
// 历史日期结果按价位落库缓存（stock_order_flow_price_dist 表）。
// Price 即真实成交价（A股 0.01 精度），主买/主卖量分开统计，供前端随主图时间范围画筹码。

// GetStockOrderFlowPriceDist 获取某股票某交易日的价位档成交分布。
// 返回按价格升序的价位档列表：Price / BuyVol / SellVol / Amount / TickCount。
// tradeDate 为空取当日（实时逐笔，不缓存），历史日期 "YYYY-MM-DD"（落库永久缓存）。
func (t *TdxKLineApi) GetStockOrderFlowPriceDist(stockCode string, tradeDate string) (*stockdata.StockOrderFlowPriceDistResult, error) {
	if !isAShareOrderFlowCode(stockCode) {
		return nil, fmt.Errorf("价位分布仅支持A股代码：%s", stockCode)
	}
	market, _ := tdxMarketFromStockCode(stockCode)
	if market == uint8(types.MarketHK) || market == uint8(types.MarketUSA) {
		return nil, fmt.Errorf("价位分布仅支持A股：%s", stockCode)
	}

	result := &stockdata.StockOrderFlowPriceDistResult{Code: stockCode, TradeDate: strings.TrimSpace(tradeDate)}
	if result.TradeDate != "" {
		result.TradeDate = normalizeOrderFlowDate(result.TradeDate)
	}
	isToday := result.TradeDate == "" || result.TradeDate == time.Now().Format("2006-01-02")
	codeKey := orderFlowCacheCodeKey(stockCode)
	if !isToday {
		// 历史日期优先读缓存（含空结果短时效负缓存）
		if cached := loadOrderFlowPriceDistCache(codeKey, result.TradeDate); cached != nil {
			return cached, nil
		}
	}
	if isToday && result.TradeDate == "" {
		result.TradeDate = time.Now().Format("2006-01-02")
	}
	var ticks *[]stockdata.TdxTransactionData
	if isToday {
		ticks = t.GetAllTransactionDataAuto(stockCode, false)
	} else {
		ticks = t.GetHistoryTransactionDataAuto(stockCode, result.TradeDate, false)
	}
	if ticks == nil || len(*ticks) == 0 {
		if !isToday {
			saveOrderFlowPriceDistCache(codeKey, result.TradeDate, nil)
		}
		logger.SugaredLogger.Warnf("TdxKLine GetStockOrderFlowPriceDist: no transaction data: %s %s", stockCode, result.TradeDate)
		return nil, fmt.Errorf("未获取到逐笔成交数据：%s %s", stockCode, result.TradeDate)
	}
	aggregated := aggregateOrderFlowPriceDist(*ticks)
	aggregated.Code = stockCode
	aggregated.TradeDate = result.TradeDate
	if !isToday {
		saveOrderFlowPriceDistCache(codeKey, result.TradeDate, aggregated)
	}
	return aggregated, nil
}

// aggregateOrderFlowPriceDist 将逐笔按成交价聚合（价位升序）。
// 主买/主卖量分开统计；中性单（含集合竞价撮合）计入 Amount/TickCount，不计方向量。
func aggregateOrderFlowPriceDist(ticks []stockdata.TdxTransactionData) *stockdata.StockOrderFlowPriceDistResult {
	levelMap := make(map[float64]*stockdata.StockOrderFlowPriceLevel, 512)
	var totalBuyVol, totalSellVol int64
	var totalAmount float64
	for _, item := range ticks {
		price := item.Price
		if price <= 0 {
			continue
		}
		lv, ok := levelMap[price]
		if !ok {
			lv = &stockdata.StockOrderFlowPriceLevel{Price: price}
			levelMap[price] = lv
		}
		amount := item.Price * float64(item.Vol) * orderFlowVolUnit
		lv.Amount += amount
		lv.TickCount++
		totalAmount += amount
		switch item.BuyOrSell {
		case 0:
			lv.BuyVol += item.Vol
			totalBuyVol += item.Vol
		case 1:
			lv.SellVol += item.Vol
			totalSellVol += item.Vol
		}
	}
	levels := make([]stockdata.StockOrderFlowPriceLevel, 0, len(levelMap))
	for _, lv := range levelMap {
		levels = append(levels, *lv)
	}
	// 按价格升序
	for i := 1; i < len(levels); i++ {
		for j := i; j > 0 && levels[j].Price < levels[j-1].Price; j-- {
			levels[j], levels[j-1] = levels[j-1], levels[j]
		}
	}
	return &stockdata.StockOrderFlowPriceDistResult{
		BuyTotalVol:  totalBuyVol,
		SellTotalVol: totalSellVol,
		TotalAmount:  totalAmount,
		Levels:       levels,
	}
}

// loadOrderFlowPriceDistCache 读价位分布缓存：含空结果 24h 负缓存校验。
func loadOrderFlowPriceDistCache(codeKey, tradeDate string) *stockdata.StockOrderFlowPriceDistResult {
	if db.Dao == nil {
		return nil
	}
	rows, meta, err := db.GetStockOrderFlowPriceDistAuto(codeKey, tradeDate)
	if err != nil || (rows == nil && meta == nil) {
		return nil
	}
	if len(rows) == 0 {
		if meta == nil || !meta.IsEmpty || time.Since(meta.LastSyncTime) > orderFlowEmptyCacheTTL {
			return nil
		}
		return &stockdata.StockOrderFlowPriceDistResult{TradeDate: tradeDate}
	}
	levels := make([]stockdata.StockOrderFlowPriceLevel, 0, len(rows))
	var buyVol, sellVol int64
	var amount float64
	for _, r := range rows {
		levels = append(levels, stockdata.StockOrderFlowPriceLevel{
			Price: r.Price, BuyVol: r.BuyVol, SellVol: r.SellVol, Amount: r.Amount, TickCount: r.TickCount,
		})
		buyVol += r.BuyVol
		sellVol += r.SellVol
		amount += r.Amount
	}
	return &stockdata.StockOrderFlowPriceDistResult{
		TradeDate: tradeDate, BuyTotalVol: buyVol, SellTotalVol: sellVol, TotalAmount: amount, Levels: levels,
	}
}

// saveOrderFlowPriceDistCache 写价位分布缓存（明细行落库 + 元数据 upsert），当日数据不落库。
func saveOrderFlowPriceDistCache(codeKey, tradeDate string, result *stockdata.StockOrderFlowPriceDistResult) {
	if tradeDate == "" || tradeDate == time.Now().Format("2006-01-02") {
		return
	}
	if db.Dao == nil {
		return
	}
	var rows []models.StockOrderFlowPriceDist
	if result != nil {
		now := time.Now()
		rows = make([]models.StockOrderFlowPriceDist, 0, len(result.Levels))
		for _, lv := range result.Levels {
			rows = append(rows, models.StockOrderFlowPriceDist{
				StockCode: codeKey, TradeDate: tradeDate, Price: lv.Price,
				BuyVol: lv.BuyVol, SellVol: lv.SellVol, Amount: lv.Amount, TickCount: lv.TickCount,
				CachedAt: now,
			})
		}
	}
	if err := db.SaveStockOrderFlowPriceDist(codeKey, tradeDate, rows, len(rows) == 0); err != nil {
		logger.SugaredLogger.Warnf("orderflow price dist cache save failed: %s %s %v", codeKey, tradeDate, err)
	}
}
