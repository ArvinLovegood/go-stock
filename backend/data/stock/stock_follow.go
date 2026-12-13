package stock

import (
	stockdata "go-stock/backend/data"
	stockcode "go-stock/backend/data/code"
	fundapi "go-stock/backend/data/fund"
	"go-stock/backend/data/sponsor"
	"go-stock/backend/db"
	"go-stock/backend/logger"
	"go-stock/backend/models"
	"strings"
	"time"

	"github.com/duke-git/lancet/v2/convertor"
	"github.com/duke-git/lancet/v2/strutil"
	"github.com/samber/lo"
	"gorm.io/gorm"
)

func (receiver StockDataApi) Follow(stockCode string) string {
	//logger.SugaredLogger.Infof("Follow %s", stockCode)
	stockInfos, err := receiver.GetStockCodeRealTimeData(stockCode)
	if err != nil || len(*stockInfos) == 0 {
		logger.SugaredLogger.Error(err)
		return "关注失败"
	}
	if strings.HasPrefix(stockCode, "us") {
		stockCode = strings.Replace(stockCode, "us", "gb_", 1)
	}
	if strings.HasPrefix(stockCode, "US") {
		stockCode = strings.Replace(stockCode, "US", "gb_", 1)
	}
	count := int64(0)
	db.Dao.Model(&stockdata.FollowedStock{}).Where("is_del = ?", 0).Count(&count)
	//logger.SugaredLogger.Errorf("Follow-count %v", count)
	// VIP 用户（有效期内）不限制关注数量，非 VIP 用户最多关注 63 只
	if _, active := sponsor.EffectiveSponsorVipLevel(); !active && count >= 63 {
		return "最多只能关注63只股票，升级VIP后不限数量"
	}

	stockCode = stockcode.NormalizeStockCode(stockCode)

	// 检查是否已经关注过该股票
	var existingStock stockdata.FollowedStock
	result := db.Dao.Model(&stockdata.FollowedStock{}).Where("stock_code = ? AND is_del = ?", stockCode, 0).First(&existingStock)
	if result.Error == nil {
		// 股票已经关注过
		return "已经关注了"
	}

	maxSort := int64(0)
	db.Dao.Model(&stockdata.FollowedStock{}).Raw("select max(sort) as sort from followed_stock").Scan(&maxSort)

	//logger.SugaredLogger.Infof("Follow-maxSort %v", maxSort)

	stockInfo := (*stockInfos)[0]
	price, _ := convertor.ToFloat(stockInfo.Price)
	db.Dao.Model(&stockdata.FollowedStock{}).FirstOrCreate(&stockdata.FollowedStock{
		StockCode:          stockCode,
		Name:               stockInfo.Name,
		Price:              price,
		Time:               time.Now(),
		ChangePercent:      0,
		PriceChange:        0,
		Sort:               maxSort + 1,
		AlarmChangePercent: 3,
		AlarmPrice:         price + 1,
	}, &stockdata.FollowedStock{StockCode: stockCode})
	return "关注成功"
}

// stockCodeVariants 生成股票代码的常见等价写法（如 sh600519 / 600519.SH / 600519），
// 用于跨表（followed_stock / ai_recommend_stocks / daily_operation_plans）联动匹配。
func stockCodeVariants(code string) []string {
	c := strings.TrimSpace(code)
	if c == "" {
		return nil
	}
	seen := make(map[string]struct{})
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s != "" {
			seen[s] = struct{}{}
		}
	}
	add(c)
	norm := stockcode.NormalizeStockCode(c)
	add(norm)
	lower := strings.ToLower(norm)
	add(lower)
	upper := strings.ToUpper(norm)
	add(upper)

	for _, prefix := range []string{"sh", "sz", "bj", "hk"} {
		if strings.HasPrefix(lower, prefix) && len(lower) > len(prefix) {
			num := lower[len(prefix):]
			add(num)
			add(num + "." + strings.ToUpper(prefix))
			add(num + "." + prefix)
		}
	}
	if strings.HasPrefix(lower, "us") && len(lower) > 2 {
		sym := norm[2:]
		add(sym)
		add(strings.ToUpper(sym))
		add(strings.ToUpper(sym) + ".US")
		add("gb_" + strings.ToLower(sym))
	}
	if idx := strings.Index(lower, "."); idx > 0 && idx < len(lower)-1 {
		num := c[:idx]
		mkt := strings.ToLower(c[idx+1:])
		add(mkt + num)
		add(num)
	}

	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	return out
}

// IsSoftDeletedFollowedStock 判断股票是否曾经加入过自选但已被删除（只存在 is_del=1 记录，不存在 is_del=0 记录）。
// 若从未加过自选则返回 false，确保未加自选的 AI 推荐/操作计划预警不受影响。
func IsSoftDeletedFollowedStock(stockCode string) bool {
	if db.Dao == nil {
		return false
	}
	variants := stockCodeVariants(stockCode)
	if len(variants) == 0 {
		return false
	}
	var activeCount int64
	db.Dao.Model(&stockdata.FollowedStock{}).Where("stock_code IN ?", variants).Count(&activeCount)
	if activeCount > 0 {
		return false
	}
	var deletedCount int64
	db.Dao.Unscoped().Model(&stockdata.FollowedStock{}).Where("stock_code IN ? AND is_del != 0", variants).Count(&deletedCount)
	return deletedCount > 0
}

func (receiver StockDataApi) UnFollow(stockCode string) string {
	if strutil.HasPrefixAny(stockCode, []string{"gb_"}) {
		stockCode = strings.ToUpper(stockCode)
		stockCode = strings.Replace(stockCode, "gb_", "us", 1)
		stockCode = strings.Replace(stockCode, "GB_", "us", 1)
	}
	norm := stockcode.NormalizeStockCode(stockCode)
	db.Dao.Model(&stockdata.FollowedStock{}).Where("stock_code = ?", norm).Delete(&stockdata.FollowedStock{})

	// 取消关注时联动关闭该股票在 AI 推荐股票与每日操作计划中的价格预警，避免删除后继续弹窗
	if variants := stockCodeVariants(norm); len(variants) > 0 {
		db.Dao.Model(&models.AiRecommendStocks{}).Where("stock_code IN ? AND enable_alert = ?", variants, true).Update("enable_alert", false)
		db.Dao.Model(&models.DailyOperationPlan{}).Where("stock_code IN ? AND enable_alert = ?", variants, true).Update("enable_alert", false)
	}
	return "取消关注成功"
}

func (receiver StockDataApi) SetCostPriceAndVolume(price float64, volume int64, stockCode string) string {
	if strutil.HasPrefixAny(stockCode, []string{"gb_"}) {
		stockCode = strings.ToUpper(stockCode)
		stockCode = strings.Replace(stockCode, "gb_", "us", 1)
		stockCode = strings.Replace(stockCode, "GB_", "us", 1)
	}
	err := db.Dao.Model(&stockdata.FollowedStock{}).Where("stock_code = ?", stockcode.NormalizeStockCode(stockCode)).Update("cost_price", price).Update("volume", volume).Error
	if err != nil {
		logger.SugaredLogger.Error(err.Error())
		return "设置失败"
	}
	return "设置成功"
}

func (receiver StockDataApi) SetAlarmChangePercent(val, alarmPrice float64, stockCode string) string {
	if strutil.HasPrefixAny(stockCode, []string{"gb_"}) {
		stockCode = strings.ToUpper(stockCode)
		stockCode = strings.Replace(stockCode, "gb_", "us", 1)
		stockCode = strings.Replace(stockCode, "GB_", "us", 1)
	}
	err := db.Dao.Model(&stockdata.FollowedStock{}).Where("stock_code = ?", stockcode.NormalizeStockCode(stockCode)).Updates(&map[string]any{
		"alarm_change_percent": val,
		"alarm_price":          alarmPrice,
	}).Error
	if err != nil {
		logger.SugaredLogger.Error(err.Error())
		return "设置失败"
	}
	return "设置成功"
}

func (receiver StockDataApi) SetStockSort(newSort int64, stockCode string) {
	//if strutil.HasPrefixAny(stockCode, []string{"gb_"}) {
	//	stockCode = stockcode.NormalizeStockCode(stockCode)
	//	stockCode = strings.Replace(stockCode, "gb_", "us", 1)
	//}

	// 获取当前排序值
	var currentStock stockdata.FollowedStock
	if err := db.Dao.Model(&stockdata.FollowedStock{}).Where("stock_code = ?", stockcode.NormalizeStockCode(stockCode)).First(&currentStock).Error; err != nil {
		logger.SugaredLogger.Error("找不到当前股票: ", err.Error())
		return
	}

	oldSort := currentStock.Sort

	// 如果排序值没有变化，直接返回
	if oldSort == newSort {
		return
	}
	// 检查新排序位置是否被占用
	var count int64
	if err := db.Dao.Model(&stockdata.FollowedStock{}).Where("sort = ?", newSort).Count(&count).Error; err != nil {
		logger.SugaredLogger.Error("检查新排序位置被占用失败: ", err.Error())
		return
	}
	if count == 0 {
		// 新位置未被占用，直接更新当前记录
		if err := db.Dao.Model(&stockdata.FollowedStock{}).
			Where("stock_code = ?", stockcode.NormalizeStockCode(stockCode)).
			Update("sort", newSort).Error; err != nil {
			logger.SugaredLogger.Error("更新排序位置失败: ", err.Error())
		}
	} else {
		// 新位置已被占用，需要移动其他记录
		if newSort < oldSort {
			// 向前移动：将中间记录向后移动
			if err := db.Dao.Model(&stockdata.FollowedStock{}).
				Where("sort >= ? AND sort < ?", newSort, oldSort).
				Update("sort", gorm.Expr("sort + 1")).Error; err != nil {
				logger.SugaredLogger.Error("向前排序更新失败: ", err.Error())
			}
		} else {
			// 向后移动：将中间记录向前移动
			if err := db.Dao.Model(&stockdata.FollowedStock{}).
				Where("sort > ? AND sort <= ?", oldSort, newSort).
				Update("sort", gorm.Expr("sort - 1")).Error; err != nil {
				logger.SugaredLogger.Error("向后排序更新失败: ", err.Error())
			}
		}

		// 更新目标记录的排序
		if err := db.Dao.Model(&stockdata.FollowedStock{}).
			Where("stock_code = ?", stockcode.NormalizeStockCode(stockCode)).
			Update("sort", newSort).Error; err != nil {
			logger.SugaredLogger.Error("更新股票排序失败: ", err.Error())
		}
	}

}
func (receiver StockDataApi) SetStockAICron(cron string, stockCode string) {
	if strutil.HasPrefixAny(stockCode, []string{"gb_"}) {
		stockCode = strings.ToUpper(stockCode)
		stockCode = strings.Replace(stockCode, "gb_", "us", 1)
		stockCode = strings.Replace(stockCode, "GB_", "us", 1)
	}
	db.Dao.Model(&stockdata.FollowedStock{}).Where("stock_code = ?", stockcode.NormalizeStockCode(stockCode)).Update("cron", cron)

}
func (receiver StockDataApi) SetTradingPrice(entryPrice, takeProfitPrice, stopLossPrice, costPrice float64, stockCode string) string {
	stockCode = strings.ToUpper(stockCode)
	if strings.HasSuffix(stockCode, ".SZ") {
		stockCode = "sz" + strings.TrimSuffix(stockCode, ".SZ")
	} else if strings.HasSuffix(stockCode, ".SH") {
		stockCode = "sh" + strings.TrimSuffix(stockCode, ".SH")
	} else if strings.HasSuffix(stockCode, ".HK") {
		stockCode = "hk" + strings.TrimSuffix(stockCode, ".HK")
	} else if strings.HasSuffix(stockCode, ".BJ") {
		stockCode = "bj" + strings.TrimSuffix(stockCode, ".BJ")
	} else if strings.HasPrefix(stockCode, "GB_") {
		stockCode = strings.Replace(stockCode, "GB_", "us", 1)
	}
	lowerStockCode := stockcode.NormalizeStockCode(stockCode)

	var stock stockdata.FollowedStock
	if err := db.Dao.Model(&stockdata.FollowedStock{}).Where("stock_code = ?", lowerStockCode).First(&stock).Error; err != nil {
		return "股票未关注"
	}

	updates := &map[string]any{
		"entry_price":       entryPrice,
		"take_profit_price": takeProfitPrice,
		"stop_loss_price":   stopLossPrice,
		"cost_price":        costPrice,
	}
	result := db.Dao.Model(&stockdata.FollowedStock{}).Where("stock_code = ?", lowerStockCode).Updates(updates)
	if result.Error != nil {
		return "设置失败"
	}
	if result.RowsAffected == 0 {
		return "设置失败"
	}
	return "设置成功"
}
func (receiver StockDataApi) GetFollowList(groupId int) *[]stockdata.FollowedStock {
	//logger.SugaredLogger.Infof("GetFollowList %d", groupId)

	var result *[]stockdata.FollowedStock
	if groupId == 0 {
		db.Dao.Model(&stockdata.FollowedStock{}).Order("sort asc,time desc").Find(&result)
	} else {
		infos := NewStockGroupApi(db.Dao).GetGroupStockByGroupId(groupId)
		codes := lo.FlatMap(infos, func(info stockdata.GroupStock, idx int) []string {
			return []string{info.StockCode}
		})
		db.Dao.Model(&stockdata.FollowedStock{}).Where("stock_code in ?", codes).Order("sort asc,time desc").Find(&result)
		//logger.SugaredLogger.Infof("GetFollowList %+v", result)
	}
	return result
}

func (receiver StockDataApi) GetStockList(key string) []stockdata.StockBasic {
	var result []stockdata.StockBasic
	db.Dao.Model(&stockdata.StockBasic{}).Where("name like ? or ts_code like ?", "%"+key+"%", "%"+key+"%").Find(&result)
	var result2 []stockdata.IndexBasic
	db.Dao.Model(&stockdata.IndexBasic{}).Where("market in ?", []string{"SSE", "SZSE"}).Where("name like ? or ts_code like ?", "%"+key+"%", "%"+key+"%").Find(&result2)

	var result3 []models.StockInfoHK
	db.Dao.Model(&models.StockInfoHK{}).Where("name like ? or code like ?", "%"+key+"%", "%"+key+"%").Find(&result3)

	var result4 []models.StockInfoUS
	db.Dao.Model(&models.StockInfoUS{}).Where("name like ? or code like ? or e_name like ?", "%"+key+"%", "%"+key+"%", "%"+key+"%").Find(&result4)

	var result5 []models.AllStockInfo
	db.Dao.Model(&models.AllStockInfo{}).Where("secucode like ? or sec_uri_tynameabbr like ?", "%"+key+"%", "%"+key+"%").Find(&result5)

	// 创建一个 map 来存储已存在的股票，用于去重
	// 使用 TsCode 作为唯一标识符
	existingStocks := make(map[string]bool)
	for _, item := range result {
		existingStocks[item.TsCode] = true
	}
	for _, item := range result2 {
		if existingStocks[item.TsCode] {
			continue
		}
		result = append(result, stockdata.StockBasic{
			TsCode:   item.TsCode,
			Name:     item.Name,
			Fullname: item.FullName,
			Symbol:   item.Symbol,
			Market:   item.Market,
			ListDate: item.ListDate,
		})
		existingStocks[item.TsCode] = true

	}
	for _, item := range result3 {
		if existingStocks[item.Code] {
			continue
		}
		result = append(result, stockdata.StockBasic{
			TsCode:   item.Code,
			Name:     item.Name,
			Fullname: item.Name,
			Market:   "HK",
		})
		existingStocks[item.Code] = true
	}
	for _, item := range result4 {
		code := strings.ToLower(strings.Replace(item.Code, "us", "gb_", 1))
		if existingStocks[code] {
			continue
		}
		result = append(result, stockdata.StockBasic{
			TsCode:   code,
			Name:     item.Name,
			Fullname: item.Name,
			Market:   "US",
		})
		existingStocks[code] = true
	}
	for _, item := range result5 {
		if existingStocks[item.SECUCODE] {
			continue
		}
		result = append(result, stockdata.StockBasic{
			TsCode:   item.SECUCODE,
			Name:     item.SECURITYNAMEABBR,
			Fullname: item.SECURITYNAMEABBR,
			Market:   item.MARKET,
		})
		existingStocks[item.SECUCODE] = true
	}

	// 场内基金（ETF）也纳入搜索：GetFundList 会在本地 FundBasic 缺失时触发东方财富在线搜索并缓存。
	// 这样即使通达信同步未覆盖 ETF（未重启 / 同步失败 / 本地无缓存），也能立即搜到如 513310 中韩半导体。
	if key != "" {
		funds := fundapi.NewFundApi().GetFundList(key)
		for _, fund := range funds {
			if !stockcode.IsOnExchangeFund(fund.Code) {
				continue
			}
			tsCode := fundCodeToTsCode(fund.Code)
			if tsCode == "" || existingStocks[tsCode] {
				continue
			}
			result = append(result, stockdata.StockBasic{
				TsCode:   tsCode,
				Name:     fund.Name,
				Fullname: fund.FullName,
				Market:   tsCode[len(tsCode)-2:],
			})
			existingStocks[tsCode] = true
		}
	}

	return result
}

// fundCodeToTsCode 场内基金纯代码转 ts_code（如 513310 → 513310.SH，159915 → 159915.SZ）
func fundCodeToTsCode(code string) string {
	if len(code) == 0 {
		return ""
	}
	if strings.HasPrefix(code, "5") || strings.HasPrefix(code, "6") {
		return code + ".SH"
	}
	if strings.HasPrefix(code, "1") || strings.HasPrefix(code, "0") || strings.HasPrefix(code, "3") {
		return code + ".SZ"
	}
	return code + ".SH"
}

func (receiver StockDataApi) GetFollowedStockByStockCode(code string) stockdata.FollowedStock {
	var result stockdata.FollowedStock
	db.Dao.Model(&stockdata.FollowedStock{}).Where("stock_code = ?", stockcode.NormalizeStockCode(code)).First(&result)
	return result
}
