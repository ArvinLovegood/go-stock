package stock

import (
	"bytes"
	"errors"
	"fmt"
	stockdata "go-stock/backend/data"
	stockcode "go-stock/backend/data/code"
	"go-stock/backend/db"
	"go-stock/backend/logger"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/duke-git/lancet/v2/convertor"
	"github.com/xuri/excelize/v2"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
	"gorm.io/gorm"
)

func (receiver StockDataApi) AddTradingRecord(record stockdata.TradingRecord) (uint, error) {
	// 必填字段校验
	if strings.TrimSpace(record.StockCode) == "" {
		return 0, fmt.Errorf("股票代码不能为空")
	}
	if strings.TrimSpace(record.StockName) == "" {
		return 0, fmt.Errorf("股票名称不能为空")
	}
	if record.Direction != "买入" && record.Direction != "卖出" {
		return 0, fmt.Errorf("交易方向只能为买入或卖出")
	}
	if record.Price <= 0 {
		return 0, fmt.Errorf("价格必须大于0")
	}
	if record.Volume <= 0 {
		return 0, fmt.Errorf("成交数量必须大于0")
	}
	if record.Fee < 0 {
		return 0, fmt.Errorf("手续费不能为负数")
	}
	if record.StopLossPrice < 0 || record.TakeProfitPrice < 0 {
		return 0, fmt.Errorf("止损价/止盈价不能为负数")
	}

	// 设置交易时间为当前时间（如果未提供）
	if record.TradingTime.IsZero() {
		record.TradingTime = time.Now()
	}
	record.TradingTime = record.TradingTime.In(time.Local)

	// 频繁交易检查仅在前端提示用户，后端不再阻止添加（CheckFrequentTrading 接口保留供前端调用）

	// 自动计算金额（价格 * 数量）
	record.Amount = record.Price * float64(record.Volume)

	receiver.fillTradingRecordCloseSnapshot(&record)

	// 保存到数据库
	err := db.Dao.Model(&stockdata.TradingRecord{}).Create(&record).Error
	if err != nil {
		logger.SugaredLogger.Errorf("添加交易日志失败: %s", err.Error())
		return 0, err
	}

	return record.ID, nil
}

// tradingRecordFIFOLot 交易日志先入先出批次
type tradingRecordFIFOLot struct {
	Volume int64
	Price  float64
}

// fifoAvgUnitCost 按先入先出计算卖出数量对应的单位持仓成本（不修改批次）
func fifoAvgUnitCost(lots []tradingRecordFIFOLot, sellVol int64) (avg float64, ok bool) {
	if sellVol <= 0 {
		return 0, false
	}
	var cost float64
	var got int64
	for i := range lots {
		if got >= sellVol {
			break
		}
		if lots[i].Volume <= 0 {
			continue
		}
		need := sellVol - got
		take := need
		if take > lots[i].Volume {
			take = lots[i].Volume
		}
		cost += float64(take) * lots[i].Price
		got += take
	}
	if got < sellVol {
		return 0, false
	}
	return cost / float64(got), true
}

// normalizeTradingRecordAPI 将交易日志中的代码转为实时/K 线接口使用的代码
func normalizeTradingRecordAPI(stockCode string) string {
	apiCode := stockCode
	if strings.Contains(apiCode, " - ") {
		apiCode = strings.Split(apiCode, " - ")[0]
	}
	apiCode = strings.ToLower(apiCode)
	if strings.HasSuffix(apiCode, ".sh") {
		apiCode = "sh" + strings.TrimSuffix(apiCode, ".sh")
	} else if strings.HasSuffix(apiCode, ".sz") {
		apiCode = "sz" + strings.TrimSuffix(apiCode, ".sz")
	} else if strings.HasSuffix(apiCode, ".bj") {
		apiCode = "bj" + strings.TrimSuffix(apiCode, ".bj")
	} else if strings.HasPrefix(apiCode, "6") || len(apiCode) == 6 {
		apiCode = "sh" + apiCode
	} else if strings.HasPrefix(apiCode, "0") || strings.HasPrefix(apiCode, "3") {
		apiCode = "sz" + apiCode
	} else if strings.HasPrefix(apiCode, "4") || strings.HasPrefix(apiCode, "8") {
		apiCode = "bj" + apiCode
	}
	return apiCode
}

// resolveTradingRecordClosePrice 按交易日期解析收盘价或现价（无缓存，供写入快照与列表补拉共用）
func (receiver StockDataApi) resolveTradingRecordClosePrice(apiCode string, tradingTime time.Time, fallback float64) float64 {
	if strings.TrimSpace(apiCode) == "" {
		return fallback
	}
	tradingTime = tradingTime.In(time.Local)
	now := time.Now()
	tradingDateStr := tradingTime.Format("2006-01-02")
	todayStr := now.Format("2006-01-02")
	closePrice := fallback
	isToday := tradingDateStr == todayStr
	isFuture := tradingTime.After(now)
	if isToday || isFuture {
		stockDatas, err := receiver.GetStockCodeRealTimeData(apiCode)
		if err == nil && stockDatas != nil && len(*stockDatas) > 0 {
			price, _ := convertor.ToFloat((*stockDatas)[0].Price)
			if price > 0 {
				closePrice = price
			}
		}
	} else {
		// 按交易日期距今天数动态计算 K 线查询数量，避免 30 根不够导致查不到早期记录
		daysSince := int(now.Sub(tradingTime).Hours()/24) + 10
		if daysSince < 30 {
			daysSince = 30
		}
		if daysSince > 1000 {
			daysSince = 1000
		}
		klines := receiver.GetCommonKLineData(apiCode, "day", int64(daysSince))
		if klines != nil {
			for _, k := range *klines {
				if k.Day == tradingDateStr {
					cp, _ := convertor.ToFloat(k.Close)
					if cp > 0 {
						closePrice = cp
					}
					break
				}
			}
		}
	}
	return closePrice
}

// fillTradingRecordCloseSnapshot 写入/刷新记录的收盘价快照（添加、修改时调用）
func (receiver StockDataApi) fillTradingRecordCloseSnapshot(record *stockdata.TradingRecord) {
	if record == nil {
		return
	}
	apiCode := normalizeTradingRecordAPI(record.StockCode)
	record.RecordedClosePrice = receiver.resolveTradingRecordClosePrice(apiCode, record.TradingTime, record.Price)
}

// GetTradingRecordList 获取交易日志列表（分页、关键词、方向、交易日期范围）
func (receiver StockDataApi) GetTradingRecordList(query stockdata.TradingRecordListQuery) (*stockdata.TradingRecordPageData, error) {
	var records []stockdata.TradingRecord
	q := db.Dao.Model(&stockdata.TradingRecord{})

	page := query.Page
	pageSize := query.PageSize
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}

	if kw := strings.TrimSpace(query.Keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("stock_code LIKE ? OR stock_name LIKE ?", like, like)
	}
	if dir := strings.TrimSpace(query.Direction); dir != "" {
		q = q.Where("direction = ?", dir)
	}
	if sd := strings.TrimSpace(query.StartDate); sd != "" {
		if start, err := time.ParseInLocation("2006-01-02", sd, time.Local); err == nil {
			q = q.Where("trading_time >= ?", start)
		}
	}
	if ed := strings.TrimSpace(query.EndDate); ed != "" {
		if end, err := time.ParseInLocation("2006-01-02", ed, time.Local); err == nil {
			q = q.Where("trading_time < ?", end.Add(24*time.Hour))
		}
	}

	var total int64
	err := q.Count(&total).Error
	if err != nil {
		logger.SugaredLogger.Errorf("获取交易日志总数失败: %s", err.Error())
		return nil, err
	}

	offset := (page - 1) * pageSize
	err = q.Offset(offset).Limit(pageSize).Order("trading_time DESC, id DESC").Find(&records).Error
	if err != nil {
		logger.SugaredLogger.Errorf("获取交易日志列表失败: %s", err.Error())
		return nil, err
	}

	needProfitByID := make(map[uint]struct{}, len(records))
	for _, r := range records {
		needProfitByID[r.ID] = struct{}{}
	}

	var allGlobal []stockdata.TradingRecord
	if err := db.Dao.Model(&stockdata.TradingRecord{}).Order("trading_time ASC, id ASC").Find(&allGlobal).Error; err != nil {
		logger.SugaredLogger.Errorf("获取交易日志全局序失败: %s", err.Error())
		return nil, err
	}

	type rowProfit struct {
		closePrice    float64
		profitAmount  float64
		profitPercent float64
	}
	profitByID := make(map[uint]rowProfit, len(records))

	closeCache := make(map[string]float64)

	resolveClose := func(apiCode string, tradingTime time.Time, fallback float64, recorded float64) float64 {
		// 当天或未来日期的记录始终获取实时行情，不使用缓存快照
		tradingDateStr := tradingTime.Format("2006-01-02")
		key := apiCode + "|" + tradingDateStr
		if tradingDateStr == time.Now().Format("2006-01-02") || tradingTime.After(time.Now()) {
			closePrice := receiver.resolveTradingRecordClosePrice(apiCode, tradingTime, fallback)
			closeCache[key] = closePrice
			return closePrice
		}
		// 历史记录优先使用已保存的快照
		if recorded > 0 {
			return recorded
		}
		if v, ok := closeCache[key]; ok {
			return v
		}
		closePrice := receiver.resolveTradingRecordClosePrice(apiCode, tradingTime, fallback)
		closeCache[key] = closePrice
		return closePrice
	}

	// ===== FIFO 持仓引擎 =====
	// buyLot 记录每次买入的剩余数量（被后续卖出按 FIFO 扣减），recordID 用于回溯关联
	type buyLot struct {
		recordID uint
		volume   int64 // 剩余数量
		price    float64
	}
	holdings := make(map[string][]buyLot)

	// 需要回写收盘价快照的历史记录：RecordedClosePrice == 0 且成功获取到 closePrice
	type closeBackfill struct {
		id         uint
		closePrice float64
	}
	var backfills []closeBackfill
	todayStr := time.Now().Format("2006-01-02")
	now := time.Now()

	// Phase 1: 按时间顺序遍历全部记录，构建 FIFO 持仓、计算卖出已实现盈亏
	for _, r := range allGlobal {
		_, need := needProfitByID[r.ID]
		apiCode := normalizeTradingRecordAPI(r.StockCode)
		tradingDateStr := r.TradingTime.In(time.Local).Format("2006-01-02")

		if r.Direction == "买入" {
			// 加入 FIFO 持仓
			holdings[r.StockCode] = append(holdings[r.StockCode], buyLot{
				recordID: r.ID,
				volume:   r.Volume,
				price:    r.Price,
			})
			// 预解析收盘价并回写快照（仅当前页记录，填充缓存供 Phase 2 使用）
			if need {
				closePrice := resolveClose(apiCode, r.TradingTime, r.Price, r.RecordedClosePrice)
				if r.RecordedClosePrice == 0 && closePrice > 0 && tradingDateStr != todayStr && !r.TradingTime.After(now) {
					backfills = append(backfills, closeBackfill{id: r.ID, closePrice: closePrice})
				}
			}
		} else if r.Direction == "卖出" {
			// FIFO 扣减持仓并计算卖出对应的成本（合并计算与扣减，避免状态不一致）
			remaining := r.Volume
			var fifoCost float64
			var effectiveVol int64
			for i := range holdings[r.StockCode] {
				if remaining <= 0 {
					break
				}
				lot := &holdings[r.StockCode][i]
				if lot.volume <= 0 {
					continue
				}
				take := remaining
				if take > lot.volume {
					take = lot.volume
				}
				fifoCost += float64(take) * lot.price
				lot.volume -= take
				remaining -= take
				effectiveVol += take
			}
			if effectiveVol < r.Volume && effectiveVol >= 0 {
				logger.SugaredLogger.Warnf("交易日志: 股票 %s 卖出 %d 股超出持仓 %d 股，仅按 %d 股计算",
					r.StockCode, r.Volume, effectiveVol, effectiveVol)
			}

			if need {
				closePrice := resolveClose(apiCode, r.TradingTime, r.Price, r.RecordedClosePrice)
				if r.RecordedClosePrice == 0 && closePrice > 0 && tradingDateStr != todayStr && !r.TradingTime.After(now) {
					backfills = append(backfills, closeBackfill{id: r.ID, closePrice: closePrice})
				}
				if effectiveVol > 0 {
					// 已实现盈亏 = 卖出收入 - FIFO成本 - 手续费
					profitAmount := r.Price*float64(effectiveVol) - fifoCost - r.Fee
					profitPercent := 0.0
					if fifoCost > 0 {
						profitPercent = profitAmount / fifoCost * 100
					}
					profitByID[r.ID] = rowProfit{
						closePrice:    closePrice,
						profitAmount:  profitAmount,
						profitPercent: profitPercent,
					}
				} else {
					// 无持仓却卖出，数据异常，仅显示收盘价不计算盈亏
					profitByID[r.ID] = rowProfit{closePrice: closePrice}
				}
			}
		}
	}

	// Phase 2: 计算买入记录的浮动盈亏（仅对剩余未卖出部分）
	for _, r := range records {
		if r.Direction != "买入" {
			continue
		}
		apiCode := normalizeTradingRecordAPI(r.StockCode)
		closePrice := resolveClose(apiCode, r.TradingTime, r.Price, r.RecordedClosePrice)

		// 查找该买入记录的剩余数量（FIFO 扣减后的余额）
		remainingVol := int64(0)
		for _, lot := range holdings[r.StockCode] {
			if lot.recordID == r.ID {
				remainingVol += lot.volume
			}
		}

		if remainingVol > 0 {
			// 浮动盈亏 = (现价 - 买入价) * 剩余数量 - 按比例分摊的手续费
			profitAmount := (closePrice - r.Price) * float64(remainingVol)
			if r.Volume > 0 && r.Fee > 0 {
				profitAmount -= r.Fee * float64(remainingVol) / float64(r.Volume)
			}
			profitPercent := 0.0
			costBase := r.Price * float64(remainingVol)
			if costBase > 0 {
				profitPercent = profitAmount / costBase * 100
			}
			profitByID[r.ID] = rowProfit{
				closePrice:    closePrice,
				profitAmount:  profitAmount,
				profitPercent: profitPercent,
			}
		} else {
			// 已全部卖出，盈亏已体现在卖出记录中，买入行显示 0
			profitByID[r.ID] = rowProfit{closePrice: closePrice, profitAmount: 0, profitPercent: 0}
		}
	}

	seenBackfill := make(map[uint]struct{}, len(backfills))
	for _, bf := range backfills {
		if _, dup := seenBackfill[bf.id]; dup {
			continue
		}
		seenBackfill[bf.id] = struct{}{}
		res := db.Dao.Model(&stockdata.TradingRecord{}).Where("id = ? AND (recorded_close_price IS NULL OR recorded_close_price = 0)", bf.id).
			Update("recorded_close_price", bf.closePrice)
		if res.Error != nil {
			logger.SugaredLogger.Warnf("回写交易记录收盘价快照失败 id=%d: %s", bf.id, res.Error.Error())
		}
	}

	items := make([]stockdata.TradingRecordItem, 0, len(records))
	for _, r := range records {
		r.Amount = r.Price * float64(r.Volume)
		item := stockdata.TradingRecordItem{TradingRecord: r}
		if p, ok := profitByID[r.ID]; ok {
			item.ClosePrice = p.closePrice
			item.ProfitAmount = p.profitAmount
			item.ProfitPercent = p.profitPercent
		}
		items = append(items, item)
	}

	totalPages := int((total + int64(pageSize) - 1) / int64(pageSize))
	if totalPages < 1 {
		totalPages = 1
	}

	return &stockdata.TradingRecordPageData{
		List:       items,
		Total:      total,
		Page:       page,
		PageSize:   pageSize,
		TotalPages: totalPages,
	}, nil
}

// GetTradingRecordStatistics 获取交易日志统计数据
// 统计始终基于全部历史记录构建FIFO，确保总盈亏与当日盈亏真实准确，不受列表筛选条件影响
func (receiver StockDataApi) GetTradingRecordStatistics() (*stockdata.TradingRecordStatistics, error) {
	// FIFO 持仓批次，使用指针便于卖出扣减时直接修改剩余数量
	type BuyRecord struct {
		Volume  int64
		Price   float64
		IsToday bool // 标记是否今日买入，用于遍历结束后计算今日浮动盈亏
	}

	// 统计基于全部记录，FIFO需要完整历史才能正确计算持仓成本与已实现盈亏
	var records []stockdata.TradingRecord
	err := db.Dao.Model(&stockdata.TradingRecord{}).Order("trading_time ASC, id ASC").Find(&records).Error
	if err != nil {
		logger.SugaredLogger.Errorf("获取交易日志统计失败: %s", err.Error())
		return nil, err
	}

	stockMap := make(map[string][]*BuyRecord)
	totalBuyAmount := 0.0
	totalSellAmount := 0.0
	holdingsCost := 0.0
	holdingsValue := 0.0
	costOfSoldShares := 0.0
	totalFee := 0.0 // 累计买入+卖出手续费（仅有效记录），与列表行 profitAmount 口径一致

	// 当日盈亏统计
	todayStr := time.Now().Format("2006-01-02")
	todayBuyAmount := 0.0
	todaySellAmount := 0.0
	todayRealizedProfit := 0.0
	todayFloatingProfit := 0.0
	todayCostOfSold := 0.0 // 今日卖出对应的FIFO成本，用于收益率分母
	todayBuyFee := 0.0     // 今日买入手续费（在 todayProfit 中统一扣除，避免按比例分配到批次）

	for _, r := range records {
		isToday := r.TradingTime.In(time.Local).Format("2006-01-02") == todayStr
		if r.Direction == "买入" {
			amount := r.Price * float64(r.Volume)
			totalFee += r.Fee
			totalBuyAmount += amount
			stockMap[r.StockCode] = append(stockMap[r.StockCode], &BuyRecord{Volume: r.Volume, Price: r.Price, IsToday: isToday})
			if isToday {
				todayBuyAmount += amount
				todayBuyFee += r.Fee
			}
		} else if r.Direction == "卖出" {
			// 检查卖出数量是否超出当前持仓，超出部分不计入卖出收入与成本（避免利润虚高）
			availableVolume := int64(0)
			for _, br := range stockMap[r.StockCode] {
				if br.Volume > 0 {
					availableVolume += br.Volume
				}
			}
			effectiveSellVolume := r.Volume
			if r.Volume > availableVolume {
				if availableVolume > 0 {
					logger.SugaredLogger.Warnf("交易日志统计: 股票 %s 卖出量 %d 超出持仓 %d，仅按 %d 股计算",
						r.StockCode, r.Volume, availableVolume, availableVolume)
					effectiveSellVolume = availableVolume
				} else {
					logger.SugaredLogger.Warnf("交易日志统计: 股票 %s 无持仓却记录卖出 %d 股，跳过该记录",
						r.StockCode, r.Volume)
					effectiveSellVolume = 0
				}
			}
			if effectiveSellVolume <= 0 {
				// 无有效卖出，不计入手续费（数据异常由用户修正）
				continue
			}
			// 有效卖出才累加手续费（含截断情况，实际已支付）
			totalFee += r.Fee
			// 卖出收入按有效卖出数量折算
			sellRevenue := r.Price * float64(effectiveSellVolume)
			totalSellAmount += sellRevenue
			// FIFO 扣减并累加成本，记录扣减前后的差值用于当日已实现盈亏计算
			costBefore := costOfSoldShares
			remainingVolume := effectiveSellVolume
			for i := range stockMap[r.StockCode] {
				if remainingVolume == 0 {
					break
				}
				lot := stockMap[r.StockCode][i]
				if lot.Volume <= remainingVolume {
					costOfSoldShares += float64(lot.Volume) * lot.Price
					remainingVolume -= lot.Volume
					lot.Volume = 0
				} else {
					costOfSoldShares += float64(remainingVolume) * lot.Price
					lot.Volume -= remainingVolume
					remainingVolume = 0
				}
			}
			if isToday {
				deltaCost := costOfSoldShares - costBefore
				todaySellAmount += sellRevenue
				todayCostOfSold += deltaCost
				// 卖出已实现盈亏（含亏损），扣除卖出手续费
				todayRealizedProfit += sellRevenue - deltaCost - r.Fee
			}
		}
	}

	var stockCount int64
	for code, buyRecords := range stockMap {
		currentVolume := int64(0)
		currentCost := 0.0
		// 今日买入未卖出的剩余数量与成本
		todayBuyRemainingVolume := int64(0)
		todayBuyRemainingCost := 0.0
		for _, br := range buyRecords {
			if br.Volume > 0 {
				currentVolume += br.Volume
				currentCost += float64(br.Volume) * br.Price
				if br.IsToday {
					todayBuyRemainingVolume += br.Volume
					todayBuyRemainingCost += float64(br.Volume) * br.Price
				}
			}
		}
		if currentVolume > 0 {
			stockCount++
			holdingsCost += currentCost

			apiCode := normalizeTradingRecordAPI(code)
			stockDatas, err := receiver.GetStockCodeRealTimeData(apiCode)
			if err == nil && stockDatas != nil && len(*stockDatas) > 0 {
				stock := (*stockDatas)[0]
				price, _ := convertor.ToFloat(stock.Price)
				if price == 0 {
					price, _ = convertor.ToFloat(stock.A1P)
				}
				if price > 0 {
					holdingsValue += price * float64(currentVolume)

					// 当日浮动盈亏 = 历史持仓今日浮盈变化 + 今日买入未卖出浮盈
					historicalVolume := currentVolume - todayBuyRemainingVolume
					// 历史持仓（昨日及之前买入今日仍持有）按 (现价 - 昨收) 计算今日涨跌
					if historicalVolume > 0 {
						zrsp, _ := convertor.ToFloat(stock.PreClose)
						if zrsp > 0 {
							todayFloatingProfit += (price - zrsp) * float64(historicalVolume)
						}
					}
					// 今日买入未卖出部分按 (现价 - 买入价) 计算浮盈
					if todayBuyRemainingVolume > 0 {
						todayFloatingProfit += price*float64(todayBuyRemainingVolume) - todayBuyRemainingCost
					}
				}
			}
		}
	}

	// 总盈亏 = 已实现盈亏(卖出收入-卖出成本) + 未实现浮盈(持仓市值-持仓成本) - 累计手续费
	totalProfit := totalSellAmount - costOfSoldShares + (holdingsValue - holdingsCost) - totalFee
	// 收益率分母 = 总投入成本（剩余持仓成本 + 已卖出部分成本），避免部分清仓后收益率被放大
	denom := holdingsCost + costOfSoldShares
	if denom <= 0 && totalBuyAmount > 0 {
		// 完全清仓且无持仓时，回退到总买入额
		denom = totalBuyAmount
	}
	profitRate := 0.0
	if denom > 0 {
		profitRate = (totalProfit / denom) * 100
	}

	// 当日总盈亏 = 已实现盈亏(扣卖出手续费) + 浮动盈亏 - 今日买入手续费
	// 浮动盈亏包含：历史持仓今日涨跌(现价-昨收) + 今日买入未卖出浮盈(现价-买入价)
	todayProfit := todayRealizedProfit + todayFloatingProfit - todayBuyFee
	// 收益率分母 = 今日买入金额 + 今日卖出对应的FIFO成本
	todayDenom := todayBuyAmount + todayCostOfSold
	todayProfitRate := 0.0
	if todayDenom > 0 {
		todayProfitRate = (todayProfit / todayDenom) * 100
	}

	return &stockdata.TradingRecordStatistics{
		TotalBuyAmount:      totalBuyAmount,
		TotalSellAmount:     totalSellAmount,
		TotalProfit:         totalProfit,
		ProfitRate:          profitRate,
		HoldingsAmount:      holdingsCost,
		CurrentValue:        holdingsValue,
		StockCount:          stockCount,
		TodayBuyAmount:      todayBuyAmount,
		TodaySellAmount:     todaySellAmount,
		TodayRealizedProfit: todayRealizedProfit,
		TodayFloatingProfit: todayFloatingProfit,
		TodayProfit:         todayProfit,
		TodayProfitRate:     todayProfitRate,
	}, nil
}

// GetTradingRecordById 根据ID获取单个交易日志
func (receiver StockDataApi) GetTradingRecordById(id uint) (*stockdata.TradingRecord, error) {
	var record stockdata.TradingRecord
	err := db.Dao.Model(&stockdata.TradingRecord{}).Where("id = ?", id).First(&record).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		logger.SugaredLogger.Errorf("获取交易日志失败: %s", err.Error())
		return nil, err
	}
	return &record, nil
}

// UpdateTradingRecord 更新交易日志
func (receiver StockDataApi) UpdateTradingRecord(record stockdata.TradingRecord) error {
	if record.ID == 0 {
		return fmt.Errorf("记录ID不能为空")
	}
	if strings.TrimSpace(record.StockCode) == "" {
		return fmt.Errorf("股票代码不能为空")
	}
	if record.Direction != "买入" && record.Direction != "卖出" {
		return fmt.Errorf("交易方向只能为买入或卖出")
	}
	if record.Price <= 0 {
		return fmt.Errorf("价格必须大于0")
	}
	if record.Volume <= 0 {
		return fmt.Errorf("成交数量必须大于0")
	}
	if record.Fee < 0 {
		return fmt.Errorf("手续费不能为负数")
	}
	if record.StopLossPrice < 0 || record.TakeProfitPrice < 0 {
		return fmt.Errorf("止损价/止盈价不能为负数")
	}

	// 自动计算金额（价格 * 数量）
	record.Amount = record.Price * float64(record.Volume)

	if record.TradingTime.IsZero() {
		record.TradingTime = time.Now()
	}
	record.TradingTime = record.TradingTime.In(time.Local)

	// 查询原记录：仅当交易时间变化或快照为0时才重新拉取收盘价
	var old stockdata.TradingRecord
	if err := db.Dao.Model(&stockdata.TradingRecord{}).Where("id = ?", record.ID).First(&old).Error; err != nil {
		logger.SugaredLogger.Errorf("查询原交易日志失败: %s", err.Error())
		return err
	}
	oldTradingDate := old.TradingTime.In(time.Local).Format("2006-01-02")
	newTradingDate := record.TradingTime.Format("2006-01-02")
	needRefreshSnapshot := old.RecordedClosePrice == 0 || oldTradingDate != newTradingDate
	if needRefreshSnapshot {
		receiver.fillTradingRecordCloseSnapshot(&record)
	} else {
		// 保留原快照，避免编辑历史记录时被错误覆盖
		record.RecordedClosePrice = old.RecordedClosePrice
	}

	// 使用 map 更新避免 Gorm struct 模式忽略零值字段（止损价/止盈价/手续费/Reason/Mindset 等）
	// 注意：Amount 标记为 gorm:"-"（计算字段，非数据库列），不应出现在 updates 中
	updates := map[string]any{
		"stock_code":           record.StockCode,
		"stock_name":           record.StockName,
		"direction":            record.Direction,
		"price":                record.Price,
		"volume":               record.Volume,
		"trading_time":         record.TradingTime,
		"reason":               record.Reason,
		"stop_loss_price":      record.StopLossPrice,
		"take_profit_price":    record.TakeProfitPrice,
		"fee":                  record.Fee,
		"market_value":         record.MarketValue,
		"mindset":              record.Mindset,
		"recorded_close_price": record.RecordedClosePrice,
	}
	err := db.Dao.Model(&stockdata.TradingRecord{}).Where("id = ?", record.ID).Updates(updates).Error
	if err != nil {
		logger.SugaredLogger.Errorf("更新交易日志失败: %s", err.Error())
		return err
	}
	return nil
}

// DeleteTradingRecord 删除交易日志
func (receiver StockDataApi) DeleteTradingRecord(id uint) error {
	err := db.Dao.Model(&stockdata.TradingRecord{}).Where("id = ?", id).Delete(&stockdata.TradingRecord{}).Error
	if err != nil {
		logger.SugaredLogger.Errorf("删除交易日志失败: %s", err.Error())
		return err
	}
	return nil
}

// parseTradingImportFile 解析券商导出的成交记录文件。
// 支持三类内容：
//  1. 真正的 .xlsx 文件（zip 格式，经 excelize 解析）
//  2. UTF-8 编码的表格文本（Tab 分隔，或 .csv 的逗号分隔）
//  3. GBK 编码的表格文本（自动转码）
//
// 表头行定位：扫描前 10 行找到同时含日期列（成交日期/发生日期）与「证券代码」的行作为表头
// （兼容文件头带说明行、以及东方财富交割单用「发生日期」的情况），
// 返回以表头名为 key 的原始数据行数组。
func parseTradingImportFile(filePath string) ([]map[string]string, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}
	// xlsx 是 zip 包（PK 魔数），走 excelize 解析
	if len(data) > 4 && bytes.Equal(data[:2], []byte("PK")) {
		return parseTradingImportXLSX(data)
	}

	// GBK → UTF-8（仅当内容不是合法 UTF-8 时转码）
	if !utf8.Valid(data) {
		reader := transform.NewReader(bytes.NewReader(data), simplifiedchinese.GBK.NewDecoder())
		var buf bytes.Buffer
		if _, err := io.Copy(&buf, reader); err == nil {
			data = buf.Bytes()
		}
	}

	text := string(data)
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")
	if len(lines) == 0 {
		return nil, fmt.Errorf("文件内容为空")
	}

	// 扫描前 10 行定位表头（兼容 # 说明行开头的老模板/券商文件头）
	headerIdx := -1
	scanMax := len(lines)
	if scanMax > 10 {
		scanMax = 10
	}
	// 分隔符：券商「表格文本」导出为 Tab，直接导出的 .csv 为逗号，按能否识别出表头择优。
	delim := "\t"
	var colIdx map[string]int
	for i := 0; i < scanMax; i++ {
		if strings.TrimSpace(lines[i]) == "" {
			continue
		}
		for _, d := range []string{"\t", ","} {
			if idx := buildTradingColIdx(strings.Split(lines[i], d)); idx != nil {
				headerIdx, colIdx, delim = i, idx, d
				break
			}
		}
		if headerIdx >= 0 {
			break
		}
	}
	if headerIdx < 0 {
		return nil, fmt.Errorf("无法识别的成交记录文件格式：前 10 行中未找到同时含「成交日期/发生日期」与「证券代码」的表头行")
	}

	rows := make([]map[string]string, 0, len(lines)-headerIdx-1)
	for _, line := range lines[headerIdx+1:] {
		if strings.TrimSpace(line) == "" {
			continue
		}
		fields := strings.Split(line, delim)
		row := make(map[string]string, len(colIdx))
		for name, i := range colIdx {
			if i < len(fields) {
				row[name] = cleanImportCell(fields[i])
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// tradingImportAliases 规范字段 → 各券商导出表头别名（按优先级从高到低）。
// 用于抹平不同券商/不同导出口径的列名差异，典型如东方财富：
//   - 成交明细（历史成交）：买卖标志 / 成交价格
//   - 交割单（对账单）  ：发生日期 / 业务名称(证券买入、证券卖出) / 佣金 / 过户费 / 其他费
var tradingImportAliases = map[string][]string{
	"date":        {"成交日期", "发生日期", "交割日期", "委托日期"},
	"time":        {"成交时间", "委托时间"},
	"code":        {"证券代码"},
	"name":        {"证券名称"},
	"market":      {"市场名称", "交易市场"},
	"direction":   {"操作", "买卖标志", "业务名称"},
	"price":       {"成交均价", "成交价格"},
	"volume":      {"成交数量"},
	"fee":         {"手续费", "佣金"},
	"stampTax":    {"印花税"},
	"transferFee": {"过户费"},
	"otherFee":    {"其他杂费", "其他费"},
	// 成交编号用于区分同一秒内同价同量的多笔真实成交（交割单无「成交时间」时尤其重要）
	"ref": {"成交编号", "合同编号", "委托编号"},
}

// pickImportField 按别名优先级从一行数据中取第一个非空值。
func pickImportField(row map[string]string, field string) string {
	for _, name := range tradingImportAliases[field] {
		if v, ok := row[name]; ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// headerHasField 判断表头是否含某个规范字段的任一别名。
func headerHasField(header []string, field string) bool {
	for _, cell := range header {
		cell = strings.TrimSpace(cell)
		for _, alias := range tradingImportAliases[field] {
			if cell == alias {
				return true
			}
		}
	}
	return false
}

// buildTradingColIdx 由表头单元格构建列名→下标映射。
// 需同时含「日期」与「证券代码」类列才认作表头行（兼容不同券商的日期列命名）。
func buildTradingColIdx(header []string) map[string]int {
	colIdx := make(map[string]int, len(header))
	for i, name := range header {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		if _, ok := colIdx[name]; !ok {
			colIdx[name] = i
		}
	}
	if !headerHasField(header, "date") || !headerHasField(header, "code") {
		return nil
	}
	return colIdx
}

// cleanImportCell 去除单元格首尾空白与包裹的引号（兼容 .csv 直接导出）。
func cleanImportCell(s string) string {
	return strings.Trim(strings.TrimSpace(s), `"`)
}

// normalizeTradingDirection 将券商导出的方向字段归一化为「买入」/「卖出」。
// 兼容 操作/买卖标志 的 买入、卖出，以及东方财富交割单 业务名称 的 证券买入、证券卖出、融资买入 等；
// 红利入账、利息归本、银行转存、申购中签、新股入账 等非交易业务返回空串（导入时跳过）。
func normalizeTradingDirection(v string) string {
	switch {
	case strings.Contains(v, "买入"):
		return "买入"
	case strings.Contains(v, "卖出"):
		return "卖出"
	}
	return ""
}

// parseTradingImportXLSX 用 excelize 解析真正的 xlsx 成交记录。
// 逐 sheet 扫描前 10 行定位表头行（同时含日期列与证券代码列），其下非空行转为 map；
// 命中一个 sheet 即返回（模板/券商文件通常仅一个数据 sheet）。
func parseTradingImportXLSX(data []byte) ([]map[string]string, error) {
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("解析 xlsx 文件失败: %w", err)
	}
	defer f.Close()

	for _, sheet := range f.GetSheetList() {
		allRows, err := f.GetRows(sheet)
		if err != nil || len(allRows) == 0 {
			continue
		}
		scanMax := len(allRows)
		if scanMax > 10 {
			scanMax = 10
		}
		for i := 0; i < scanMax; i++ {
			colIdx := buildTradingColIdx(allRows[i])
			if colIdx == nil {
				continue
			}
			rows := make([]map[string]string, 0, len(allRows)-i-1)
			for _, cells := range allRows[i+1:] {
				// 跳过整行为空的行
				empty := true
				for _, c := range cells {
					if strings.TrimSpace(c) != "" {
						empty = false
						break
					}
				}
				if empty {
					continue
				}
				row := make(map[string]string, len(colIdx))
				for name, j := range colIdx {
					if j < len(cells) {
						row[name] = cleanImportCell(cells[j])
					}
				}
				rows = append(rows, row)
			}
			return rows, nil
		}
	}
	return nil, fmt.Errorf("无法识别的成交记录文件格式：各 sheet 前 10 行中未找到同时含日期与证券代码的表头行")
}

// normalizeImportedStockCode 将券商导出的证券代码归一化为前缀格式。
// 结合「市场名称」（上海Ａ股/深圳Ａ股/北京…）确定交易所前缀，并将纯数字代码补齐为 6 位。
func normalizeImportedStockCode(code, market string) string {
	code = strings.TrimSpace(code)
	if code == "" {
		return ""
	}
	lower := strings.ToLower(code)
	// 已带前缀（sh/sz/bj/hk/us）直接走统一归一化
	if strings.HasPrefix(lower, "sh") || strings.HasPrefix(lower, "sz") ||
		strings.HasPrefix(lower, "bj") || strings.HasPrefix(lower, "hk") ||
		strings.HasPrefix(lower, "us") {
		return stockcode.NormalizeStockCode(code)
	}
	if strings.Contains(code, ".") {
		return stockcode.NormalizeStockCode(code)
	}

	// 提取纯数字部分
	var digits strings.Builder
	for _, c := range code {
		if c >= '0' && c <= '9' {
			digits.WriteRune(c)
		}
	}
	numStr := digits.String()
	if numStr == "" {
		return ""
	}

	// 按市场名称确定前缀（兼容「上海Ａ股」中文写法与「SH/SZ/BJ/HK」代码写法）
	upperMarket := strings.ToUpper(market)
	var prefix string
	switch {
	case strings.Contains(market, "上海"), strings.Contains(market, "沪"), strings.Contains(upperMarket, "SH"):
		prefix = "sh"
	case strings.Contains(market, "深圳"), strings.Contains(market, "深"), strings.Contains(upperMarket, "SZ"):
		prefix = "sz"
	case strings.Contains(market, "北京"), strings.Contains(market, "京"), strings.Contains(upperMarket, "BJ"):
		prefix = "bj"
	case strings.Contains(market, "港"), strings.Contains(upperMarket, "HK"):
		prefix = "hk"
	}
	if prefix == "" {
		// 无市场信息时按首位数字兜底
		return stockcode.NormalizeStockCode(code)
	}
	if prefix == "hk" {
		// 港股代码 5 位，不足补前导 0
		for len(numStr) < 5 {
			numStr = "0" + numStr
		}
		return prefix + numStr
	}
	// A 股/北交所 6 位，不足补前导 0
	for len(numStr) < 6 {
		numStr = "0" + numStr
	}
	if len(numStr) > 6 {
		numStr = numStr[:6]
	}
	return prefix + numStr
}

// parseTradingImportTime 解析成交日期与成交时间（如 20260812 + 14:15:41）。
func parseTradingImportTime(dateStr, timeStr string) (time.Time, error) {
	ds := strings.TrimSpace(dateStr)
	ts := strings.TrimSpace(timeStr)
	if ds == "" {
		return time.Time{}, fmt.Errorf("成交日期为空")
	}
	datePart := strings.ReplaceAll(ds, "-", "")
	if len(datePart) != 8 {
		return time.Time{}, fmt.Errorf("成交日期格式错误: %s", ds)
	}
	layout := "20060102"
	s := datePart
	if ts != "" {
		s += " " + ts
		layout += " 15:04:05"
	}
	t, err := time.ParseInLocation(layout, s, time.Local)
	if err != nil {
		return time.Time{}, fmt.Errorf("成交时间解析失败: %s %s", ds, ts)
	}
	return t, nil
}

// parseFloatSafe 安全解析浮点字符串，失败返回 0。
func parseFloatSafe(s string) float64 {
	v, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return v
}

// ImportTradingRecords 批量导入券商导出的成交记录。
// 列名经别名表（tradingImportAliases）归一，兼容东方财富「成交明细」与「交割单（对账单）」两种口径。
// 交割单中的非交易业务（红利入账/利息归本/银行转存/申购中签等）会跳过，不计入失败。
// 同一文件中重复或与数据库已存在（股票代码+方向+交易时间+价格+数量完全一致）的记录会跳过。
func (receiver StockDataApi) ImportTradingRecords(filePath string) (*stockdata.TradingRecordImportResult, error) {
	rows, err := parseTradingImportFile(filePath)
	if err != nil {
		return nil, err
	}
	result := &stockdata.TradingRecordImportResult{Total: len(rows)}

	// 加载已有记录作为去重键（个人交易日志数据量有限，全量加载即可）
	existingKeys := make(map[string]struct{})
	var existing []stockdata.TradingRecord
	if err := db.Dao.Model(&stockdata.TradingRecord{}).Find(&existing).Error; err == nil {
		for _, r := range existing {
			existingKeys[tradingRecordDedupKey(r.StockCode, r.Direction, r.TradingTime, r.Price, r.Volume)] = struct{}{}
		}
	}
	seenInFile := make(map[string]struct{})

	var toCreate []stockdata.TradingRecord
	for _, row := range rows {
		rawDirection := pickImportField(row, "direction")
		direction := normalizeTradingDirection(rawDirection)
		if direction == "" {
			// 有方向列但不是买卖（如东方财富交割单的红利入账/利息归本/银行转存/申购中签）
			// 属于正常的非交易业务，跳过即可，不计入失败。
			if rawDirection != "" {
				result.Skipped++
			} else {
				result.Failed++
			}
			continue
		}
		stockName := pickImportField(row, "name")
		stockCode := normalizeImportedStockCode(pickImportField(row, "code"), pickImportField(row, "market"))
		if stockCode == "" || stockName == "" {
			result.Failed++
			continue
		}
		price := parseFloatSafe(pickImportField(row, "price"))
		volume := int64(parseFloatSafe(pickImportField(row, "volume")))
		if price <= 0 || volume <= 0 {
			result.Failed++
			continue
		}
		t, err := parseTradingImportTime(pickImportField(row, "date"), pickImportField(row, "time"))
		if err != nil {
			result.Failed++
			continue
		}
		// 手续费 = 手续费/佣金 + 印花税 + 过户费 + 其他费，使盈亏计算更准确
		fee := parseFloatSafe(pickImportField(row, "fee")) +
			parseFloatSafe(pickImportField(row, "stampTax")) +
			parseFloatSafe(pickImportField(row, "transferFee")) +
			parseFloatSafe(pickImportField(row, "otherFee"))

		rec := stockdata.TradingRecord{
			StockCode:   stockCode,
			StockName:   stockName,
			Direction:   direction,
			Price:       price,
			Volume:      volume,
			Fee:         fee,
			TradingTime: t,
			Amount:      price * float64(volume),
		}
		key := tradingRecordDedupKey(rec.StockCode, rec.Direction, rec.TradingTime, rec.Price, rec.Volume)
		if _, ok := existingKeys[key]; ok {
			result.Skipped++
			continue
		}
		// 文件内去重额外带上成交编号：交割单无「成交时间」，同一天同价同量的多笔真实成交
		// 仅靠基础键会被误判为重复而丢弃。与库中记录的比对仍用基础键，保证重复导入仍幂等。
		fileKey := key
		if ref := pickImportField(row, "ref"); ref != "" {
			fileKey = key + "|" + ref
		}
		if _, ok := seenInFile[fileKey]; ok {
			result.Skipped++
			continue
		}
		seenInFile[fileKey] = struct{}{}
		toCreate = append(toCreate, rec)
	}

	// 批量写入（事务，分批插入），不逐条拉取收盘价快照（由列表/统计按需回填，避免大量网络请求）
	if len(toCreate) > 0 {
		err := db.Dao.Transaction(func(tx *gorm.DB) error {
			const batchSize = 200
			for i := 0; i < len(toCreate); i += batchSize {
				end := i + batchSize
				if end > len(toCreate) {
					end = len(toCreate)
				}
				if err := tx.Create(toCreate[i:end]).Error; err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			logger.SugaredLogger.Errorf("批量导入交易日志失败: %s", err.Error())
			return nil, err
		}
	}
	result.Imported = len(toCreate)
	result.Message = fmt.Sprintf("共 %d 条：成功导入 %d 条，跳过 %d 条，失败 %d 条",
		result.Total, result.Imported, result.Skipped, result.Failed)
	return result, nil
}

// tradingRecordTemplateHeader 导入模板表头（列顺序与 parseTradingImportFile 解析所需列对齐）。
var tradingRecordTemplateHeader = []string{
	"成交日期", "成交时间", "证券代码", "证券名称", "市场名称", "操作", "成交均价", "成交数量", "手续费", "印花税", "其他杂费",
}

// tradingRecordTemplateExamples 模板示例数据行（日期用 2026-08-12 形式，解析器自动去 - 兼容）。
var tradingRecordTemplateExamples = [][]interface{}{
	{"2026-08-12", "09:31:05", "600519", "贵州茅台", "上海Ａ股", "买入", 1685.50, 200, 5.74, 0.00, 0.01},
	{"2026-08-15", "10:22:41", "300750", "宁德时代", "深圳Ａ股", "买入", 182.30, 300, 1.09, 0.00, 0.00},
	{"2026-08-20", "14:05:18", "600519", "贵州茅台", "上海Ａ股", "卖出", 1720.00, 200, 4.30, 3.44, 0.01},
}

// TradingRecordTemplateXLSX 生成 Excel（.xlsx）格式的交易记录导入模板。
// 两个 sheet：「使用说明」（填写规则）+「交易记录」（表头 + 3 行示例，示例行可删）。
// 由 App 层写入选定的保存路径。
func (receiver StockDataApi) TradingRecordTemplateXLSX() ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()

	// Sheet 1：使用说明
	instrSheet := "使用说明"
	if err := f.SetSheetName("Sheet1", instrSheet); err != nil {
		return nil, err
	}
	instructions := []string{
		"go-stock 交易记录导入模板使用说明",
		"",
		"1. 推荐直接从券商软件导出「历史成交/交割单」后导入，无需使用本模板。",
		"   常见路径：交易-查询-历史成交/交割单，选好日期区间导出 .xls/.xlsx/.csv。",
		"   东方财富：「成交明细（历史成交）」与「交割单（对账单）」两种导出均已适配，",
		"   含 发生日期/买卖标志/业务名称/成交价格/佣金/过户费/其他费 等不同列名，以及 证券买入/证券卖出 方向写法。",
		"2. 同一批交易请只用一个入口导出，不要既导「成交明细」又导「交割单」，否则会被当作两批记录重复入库。",
		"3. 手工填写：切换到「交易记录」工作表，在示例行下方追加数据，示例行可删除。",
		"4. 「操作」只填 买入 或 卖出；「市场名称」影响代码前缀识别（上海Ａ股/深圳Ａ股/北京Ａ股/港股）。",
		"5. 「证券代码」请以文本格式填写，避免前导零丢失（如 000001）。",
		"6. 费用列（手续费/佣金、印花税、过户费、其他费/其他杂费）可留空（留空按 0 处理）。",
		"7. 重复记录（代码+方向+时间+价格+数量一致）导入时自动跳过。",
	}
	for i, line := range instructions {
		cell, _ := excelize.CoordinatesToCellName(1, i+1)
		if err := f.SetCellValue(instrSheet, cell, line); err != nil {
			return nil, err
		}
	}
	// 标题加粗
	titleStyle, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Size: 14}})
	if err != nil {
		return nil, err
	}
	if err := f.SetCellStyle(instrSheet, "A1", "A1", titleStyle); err != nil {
		return nil, err
	}

	// Sheet 2：交易记录（表头 + 示例）
	dataSheet := "交易记录"
	if _, err := f.NewSheet(dataSheet); err != nil {
		return nil, err
	}
	for col, name := range tradingRecordTemplateHeader {
		cell, _ := excelize.CoordinatesToCellName(col+1, 1)
		if err := f.SetCellValue(dataSheet, cell, name); err != nil {
			return nil, err
		}
	}
	for r, example := range tradingRecordTemplateExamples {
		for col, v := range example {
			cell, _ := excelize.CoordinatesToCellName(col+1, r+2)
			if err := f.SetCellValue(dataSheet, cell, v); err != nil {
				return nil, err
			}
		}
	}
	// 表头样式：加粗 + 灰底 + 居中
	headerStyle, err := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"D9D9D9"}},
		Alignment: &excelize.Alignment{Horizontal: "center"},
	})
	if err != nil {
		return nil, err
	}
	if err := f.SetCellStyle(dataSheet, "A1", "K1", headerStyle); err != nil {
		return nil, err
	}
	// 列宽
	widths := []float64{12, 10, 10, 12, 10, 8, 10, 10, 8, 8, 8}
	for col, w := range widths {
		name, _ := excelize.ColumnNumberToName(col + 1)
		if err := f.SetColWidth(dataSheet, name, name, w); err != nil {
			return nil, err
		}
	}

	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// tradingRecordDedupKey 构造交易记录去重键（股票代码|方向|交易时间|价格|数量）
func tradingRecordDedupKey(stockCode, direction string, t time.Time, price float64, volume int64) string {
	return fmt.Sprintf("%s|%s|%s|%.4f|%d", stockCode, direction, t.In(time.Local).Format("2006-01-02 15:04:05"), price, volume)
}

// CheckFrequentTrading 检查是否频繁交易
// 返回值：(是否可以交易, 提示消息)
func (receiver StockDataApi) CheckFrequentTrading(stockCode string) (bool, string) {
	// 检查最近24小时内是否有同一只股票的交易日志
	var count int64
	cutoffTime := time.Now().Add(-24 * time.Hour)

	err := db.Dao.Model(&stockdata.TradingRecord{}).Where("stock_code = ? AND direction = ? AND trading_time > ?", stockCode, "买入", cutoffTime).Count(&count).Error
	if err != nil {
		logger.SugaredLogger.Errorf("检查频繁交易失败: %s", err.Error())
		return true, "检查频繁交易失败，默认允许交易"
	}

	if count > 0 {
		return false, "最近24小时内已对该股票进行过买入操作，为避免频繁交易，建议稍后再操作"
	}

	// 检查最近7天内的交易次数是否超过限制（例如：5次）
	cutoffTime7Days := time.Now().Add(-7 * 24 * time.Hour)
	err = db.Dao.Model(&stockdata.TradingRecord{}).Where("direction = ? AND trading_time > ?", "买入", cutoffTime7Days).Count(&count).Error
	if err != nil {
		logger.SugaredLogger.Errorf("检查频繁交易失败: %s", err.Error())
		return true, "检查频繁交易失败，默认允许交易"
	}

	if count >= 5 {
		return false, "最近7天内交易次数已达上限（5次），为避免频繁交易，建议稍后再操作"
	}

	return true, "可以交易"
}
