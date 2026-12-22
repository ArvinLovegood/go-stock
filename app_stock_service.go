package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/duke-git/lancet/v2/convertor"
	"github.com/duke-git/lancet/v2/mathutil"
	"github.com/tidwall/gjson"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"go-stock/backend/data"
	stockcode "go-stock/backend/data/code"
	emapi "go-stock/backend/data/eastmoney"
	fundapi "go-stock/backend/data/fund"
	httpclient "go-stock/backend/data/httpclient"
	klineapi "go-stock/backend/data/kline"
	signalapi "go-stock/backend/data/signal"
	stockapi "go-stock/backend/data/stock"
	tdxapi "go-stock/backend/data/tdx"
	"go-stock/backend/db"
	"go-stock/backend/logger"
	"go-stock/backend/models"
	"strings"
)

// StockService 个股域：自选/分组/概念、K 线与分时、盘口与逐笔、股东与筹码、基金与通达信行情。
//
// 拆分自 app.go：方法体逐字保留，仅把接收者 a 换成 s、把 s.app.X 换成 s.app.X，
// 通过 App 嵌入对外暴露同一套方法名，Wails 绑定与前端调用路径不变。
type StockService struct {
	app *App
}

func (s *StockService) CheckStockBaseInfo(ctx context.Context) {
	defer PanicHandler()
	defer func() {
		go runtime.EventsEmit(ctx, "loadingMsg", "done")
	}()
	stockBasics := &[]data.StockBasic{}
	httpclient.SharedHTTPClient.R().
		SetHeader("user", "go-stock").
		SetResult(stockBasics).
		Get("http://8.134.249.145:18080/go-stock/stock_basic.json")

	// 增量更新：按 ts_code 比对，只插入新增、更新改名行，不再全量删除重插。
	// 全量删除重插的问题：每次启动 rowid 增长数千、写放大拖慢启动，且远程 JSON 拉取失败时
	// 会"清空后插入空"直接把基础表清成空表；清空窗口内并发搜索/推荐会拿到空结果。
	// 退市股保留（ListStatus 随源更新），历史搜索与推荐仍可命中。
	s.upsertStockBasicIncremental(stockBasics)

	// 全量覆盖完成后，用通达信即时数据对 A 股做增量校准（新股上市当天即可见）
	go s.app.syncStockBasicFromTdx()

	stockHKBasics := &[]models.StockInfoHK{}
	httpclient.SharedHTTPClient.R().
		SetHeader("user", "go-stock").
		SetResult(stockHKBasics).
		Get("http://8.134.249.145:18080/go-stock/stock_base_info_hk.json")

	s.upsertStockInfoHKIncremental(stockHKBasics)

	stockUSBasics := &[]models.StockInfoUS{}
	httpclient.SharedHTTPClient.R().
		SetHeader("user", "go-stock").
		SetResult(stockUSBasics).
		Get("http://8.134.249.145:18080/go-stock/stock_base_info_us.json")

	s.upsertStockInfoUSIncremental(stockUSBasics)
	// 港股/美股全量覆盖完成后，用通达信扩展行情即时数据做增量校准
	go s.app.syncHKUSStockBasicFromTdx()
}

// upsertStockBasicIncremental A 股基础信息增量更新：按 ts_code 比对，只插入新增、更新改名行。
// 替代旧的"全量删除+重插"：全删会清空搜索/推荐数据源并造成写放大，远程 JSON 拉取失败时
// 旧逻辑会把表清成空表。退市股保留历史行，不影响增量新增。
func (s *StockService) upsertStockBasicIncremental(stockBasics *[]data.StockBasic) {
	if stockBasics == nil || len(*stockBasics) == 0 {
		logger.SugaredLogger.Warnf("StockBasic 远程数据为空，跳过本次增量更新（避免误清空）")
		return
	}
	// 现有键集（Unscoped 含软删除行，防止对已删除行重复插入）
	existing := make(map[string]struct{}, 10000)
	rows := &[]data.StockBasic{}
	db.Dao.Unscoped().Select("ts_code", "name").Model(&data.StockBasic{}).Find(rows)
	for _, r := range *rows {
		existing[r.TsCode] = struct{}{}
	}
	// 现有行名（改名检测用）
	nameOf := make(map[string]string, 10000)
	db.Dao.Select("ts_code", "name").Model(&data.StockBasic{}).Find(rows)
	for _, r := range *rows {
		nameOf[r.TsCode] = r.Name
	}
	var inserts []data.StockBasic
	var renames []data.StockBasic
	for _, item := range *stockBasics {
		if item.TsCode == "" {
			continue
		}
		if _, ok := existing[item.TsCode]; !ok {
			inserts = append(inserts, item)
			continue
		}
		if nameOf[item.TsCode] != item.Name && item.Name != "" {
			renames = append(renames, item)
		}
	}
	if len(inserts) > 0 {
		if err := db.Dao.CreateInBatches(&inserts, 400).Error; err != nil {
			logger.SugaredLogger.Errorf("StockBasic 增量插入失败:%s", err.Error())
			return
		}
	}
	for _, r := range renames {
		if err := db.Dao.Model(&data.StockBasic{}).Where("ts_code = ?", r.TsCode).
			Updates(map[string]any{"name": r.Name, "industry": r.Industry, "area": r.Area, "list_status": r.ListStatus}).Error; err != nil {
			logger.SugaredLogger.Errorf("StockBasic 增量更新失败 ts_code=%s: %s", r.TsCode, err.Error())
		}
	}
	logger.SugaredLogger.Infof("StockBasic 增量更新完成：新增 %d，更新 %d，存量 %d",
		len(inserts), len(renames), len(existing))
}

// upsertStockInfoHKIncremental 港股基础信息增量更新（键为 code，含软删除恢复）
func (s *StockService) upsertStockInfoHKIncremental(stockHKBasics *[]models.StockInfoHK) {
	if stockHKBasics == nil || len(*stockHKBasics) == 0 {
		logger.SugaredLogger.Warnf("StockInfoHK 远程数据为空，跳过本次增量更新（避免误清空）")
		return
	}
	existing := make(map[string]struct{}, 10000)
	keys := &[]models.StockInfoHK{}
	// Unscoped 含软删除行（IsDel=1）：已软删除的代码仍视为存在，避免重复插入
	db.Dao.Unscoped().Select("code").Model(&models.StockInfoHK{}).Find(keys)
	for _, r := range *keys {
		existing[r.Code] = struct{}{}
	}
	nameOf := make(map[string]string, 10000)
	db.Dao.Select("code", "name").Model(&models.StockInfoHK{}).Find(keys)
	for _, r := range *keys {
		nameOf[r.Code] = r.Name
	}
	var inserts []models.StockInfoHK
	var renames []models.StockInfoHK
	for _, item := range *stockHKBasics {
		if item.Code == "" {
			continue
		}
		if _, ok := existing[item.Code]; !ok {
			inserts = append(inserts, item)
			continue
		}
		if nameOf[item.Code] != item.Name && item.Name != "" {
			renames = append(renames, item)
		}
	}
	if len(inserts) > 0 {
		if err := db.Dao.CreateInBatches(&inserts, 400).Error; err != nil {
			logger.SugaredLogger.Errorf("StockInfoHK 增量插入失败:%s", err.Error())
			return
		}
	}
	for _, r := range renames {
		if err := db.Dao.Model(&models.StockInfoHK{}).Where("code = ?", r.Code).
			Updates(map[string]any{"name": r.Name, "full_name": r.FullName, "e_name": r.EName}).Error; err != nil {
			logger.SugaredLogger.Errorf("StockInfoHK 增量更新失败 code=%s: %s", r.Code, err.Error())
		}
	}
	// 远程数据中出现但本地被软删除的行：恢复可见
	live := make(map[string]struct{}, len(*stockHKBasics))
	for _, item := range *stockHKBasics {
		live[item.Code] = struct{}{}
	}
	softDeleted := &[]models.StockInfoHK{}
	db.Dao.Unscoped().Select("code").Model(&models.StockInfoHK{}).Where("is_del = ?", 1).Find(softDeleted)
	restored := 0
	for _, r := range *softDeleted {
		if _, ok := live[r.Code]; ok {
			if err := db.Dao.Unscoped().Model(&models.StockInfoHK{}).Where("code = ?", r.Code).
				Updates(map[string]any{"is_del": 0}).Error; err == nil {
				restored++
			}
		}
	}
	if restored > 0 {
		logger.SugaredLogger.Infof("StockInfoHK 恢复软删除行 %d 条", restored)
	}
	logger.SugaredLogger.Infof("StockInfoHK 增量更新完成：新增 %d，更新 %d，存量 %d",
		len(inserts), len(renames), len(existing))
}

// upsertStockInfoUSIncremental 美股基础信息增量更新（键为 code，含软删除恢复）
func (s *StockService) upsertStockInfoUSIncremental(stockUSBasics *[]models.StockInfoUS) {
	if stockUSBasics == nil || len(*stockUSBasics) == 0 {
		logger.SugaredLogger.Warnf("StockInfoUS 远程数据为空，跳过本次增量更新（避免误清空）")
		return
	}
	existing := make(map[string]struct{}, 30000)
	keys := &[]models.StockInfoUS{}
	// Unscoped 含软删除行（IsDel=1）：已软删除的代码仍视为存在，避免重复插入
	db.Dao.Unscoped().Select("code").Model(&models.StockInfoUS{}).Find(keys)
	for _, r := range *keys {
		existing[r.Code] = struct{}{}
	}
	nameOf := make(map[string]string, 30000)
	db.Dao.Select("code", "name").Model(&models.StockInfoUS{}).Find(keys)
	for _, r := range *keys {
		nameOf[r.Code] = r.Name
	}
	var inserts []models.StockInfoUS
	var renames []models.StockInfoUS
	for _, item := range *stockUSBasics {
		if item.Code == "" {
			continue
		}
		if _, ok := existing[item.Code]; !ok {
			inserts = append(inserts, item)
			continue
		}
		if nameOf[item.Code] != item.Name && item.Name != "" {
			renames = append(renames, item)
		}
	}
	if len(inserts) > 0 {
		if err := db.Dao.CreateInBatches(&inserts, 400).Error; err != nil {
			logger.SugaredLogger.Errorf("StockInfoUS 增量插入失败:%s", err.Error())
			return
		}
	}
	for _, r := range renames {
		if err := db.Dao.Model(&models.StockInfoUS{}).Where("code = ?", r.Code).
			Updates(map[string]any{"name": r.Name, "full_name": r.FullName, "e_name": r.EName}).Error; err != nil {
			logger.SugaredLogger.Errorf("StockInfoUS 增量更新失败 code=%s: %s", r.Code, err.Error())
		}
	}
	// 远程数据中出现但本地被软删除的行：恢复可见
	live := make(map[string]struct{}, len(*stockUSBasics))
	for _, item := range *stockUSBasics {
		live[item.Code] = struct{}{}
	}
	softDeleted := &[]models.StockInfoUS{}
	db.Dao.Unscoped().Select("code").Model(&models.StockInfoUS{}).Where("is_del = ?", 1).Find(softDeleted)
	restored := 0
	for _, r := range *softDeleted {
		if _, ok := live[r.Code]; ok {
			if err := db.Dao.Unscoped().Model(&models.StockInfoUS{}).Where("code = ?", r.Code).
				Updates(map[string]any{"is_del": 0}).Error; err == nil {
				restored++
			}
		}
	}
	if restored > 0 {
		logger.SugaredLogger.Infof("StockInfoUS 恢复软删除行 %d 条", restored)
	}
	logger.SugaredLogger.Infof("StockInfoUS 增量更新完成：新增 %d，更新 %d，存量 %d",
		len(inserts), len(renames), len(existing))
}

// syncStockBasicFromTdx 用通达信即时数据对 A 股基础信息做增量校准。
// 在 CheckStockBaseInfo 全量覆盖之后调用：通达信本地证券列表新股上市当天即可见，
// 以 upsert 方式补充全量 JSON 未及时覆盖的新上市/改名/退市股票。
func (s *StockService) syncStockBasicFromTdx() {
	defer PanicHandler()
	added, updated, err := tdxapi.NewTdxKLineApi().SyncStockBasicToDB()
	if err != nil {
		logger.SugaredLogger.Warnf("通达信同步股票基础信息失败:%s", err.Error())
		return
	}
	logger.SugaredLogger.Infof("通达信同步股票基础信息完成：新增 %d 条，更新 %d 条", added, updated)
}

// syncHKUSStockBasicFromTdx 用通达信扩展行情即时数据对港股/美股基础信息做增量校准。
func (s *StockService) syncHKUSStockBasicFromTdx() {
	defer PanicHandler()
	hkAdded, hkUpdated, usAdded, usUpdated, err := tdxapi.NewTdxKLineApi().SyncHKUSStockBasicToDB()
	if err != nil {
		logger.SugaredLogger.Warnf("通达信同步港美股基础信息失败:%s", err.Error())
		return
	}
	logger.SugaredLogger.Infof("通达信同步港美股基础信息完成：港股新增 %d 更新 %d，美股新增 %d 更新 %d",
		hkAdded, hkUpdated, usAdded, usUpdated)
}

// GetFollowStockInfos batches the realtime quote request for the currently selected follow group.
// The quote service accepts multiple symbols per request, avoiding one Wails call and one HTTP
// round trip for every followed stock during page load or group switching.
func (s *StockService) GetFollowStockInfos(groupId int) *[]data.StockInfo {
	empty := make([]data.StockInfo, 0)
	follows := stockapi.NewStockDataApi().GetFollowList(groupId)
	if follows == nil || len(*follows) == 0 {
		return &empty
	}

	const batchSize = 100
	quoteByCode := make(map[string]data.StockInfo, len(*follows))
	api := stockapi.NewStockDataApi()
	for start := 0; start < len(*follows); start += batchSize {
		end := min(start+batchSize, len(*follows))
		codes := make([]string, 0, end-start)
		for _, follow := range (*follows)[start:end] {
			codes = append(codes, follow.StockCode)
		}
		quotes, err := api.GetStockCodeRealTimeData(codes...)
		if err != nil || quotes == nil {
			logger.SugaredLogger.Warnf("batch follow quotes failed: %v", err)
			continue
		}
		for _, quote := range *quotes {
			quoteByCode[canonicalFollowStockCode(quote.Code)] = quote
		}
	}

	// Keep the database sort order stable for the frontend even when quote providers
	// return the mixed-market symbols in a different order.
	infos := make([]data.StockInfo, 0, len(quoteByCode))
	for _, follow := range *follows {
		quote, ok := quoteByCode[canonicalFollowStockCode(follow.StockCode)]
		if !ok {
			continue
		}
		addStockFollowData(follow, &quote)
		infos = append(infos, quote)
	}
	return &infos
}

// GetStocksRealtimeQuotes 批量取标的最新行情（自动去重；查不到的代码不出现在结果里）。
// 供「股票推荐记录-买卖点信号」等前端列表展示最新价与当日涨跌幅使用。
func (s *StockService) GetStocksRealtimeQuotes(stockCodes []string) []StockRealtimeQuote {
	quotes := make([]StockRealtimeQuote, 0)
	if len(stockCodes) == 0 {
		return quotes
	}
	// 去重保序，避免同一代码在列表里重复请求
	seen := make(map[string]bool, len(stockCodes))
	codes := make([]string, 0, len(stockCodes))
	for _, c := range stockCodes {
		c = strings.TrimSpace(c)
		if c == "" || seen[c] {
			continue
		}
		seen[c] = true
		codes = append(codes, c)
	}
	infos, err := stockapi.NewStockDataApi().GetStockCodeRealTimeData(codes...)
	if err != nil || infos == nil {
		return quotes
	}
	for _, info := range *infos {
		price, _ := convertor.ToFloat(info.Price)
		// 停牌/无成交时回退卖一/买一报价
		if price == 0 {
			price, _ = convertor.ToFloat(info.A1P)
		}
		if price == 0 {
			price, _ = convertor.ToFloat(info.B1P)
		}
		if price <= 0 {
			continue
		}
		preClose, _ := convertor.ToFloat(info.PreClose)
		changePercent := 0.0
		if preClose > 0 {
			changePercent = mathutil.RoundToFloat(mathutil.Div(price-preClose, preClose)*100, 3)
		}
		quotes = append(quotes, StockRealtimeQuote{
			Code:          info.Code,
			Price:         mathutil.RoundToFloat(price, 3),
			PreClose:      preClose,
			ChangePercent: changePercent,
		})
	}
	return quotes
}

func (s *StockService) Follow(stockCode string) string {
	return stockapi.NewStockDataApi().Follow(stockCode)
}

func (s *StockService) UnFollow(stockCode string) string {
	return stockapi.NewStockDataApi().UnFollow(stockCode)
}

func (s *StockService) GetFollowList(groupId int) *[]data.FollowedStock {
	return stockapi.NewStockDataApi().GetFollowList(groupId)
}

func (s *StockService) GetStockList(key string) []data.StockBasic {
	return stockapi.NewStockDataApi().GetStockList(key)
}

func (s *StockService) SetCostPriceAndVolume(stockCode string, price float64, volume int64) string {
	return stockapi.NewStockDataApi().SetCostPriceAndVolume(price, volume, stockCode)
}

func (s *StockService) SetTradingPrice(stockCode string, entryPrice, takeProfitPrice, stopLossPrice, costPrice float64) string {
	return stockapi.NewStockDataApi().SetTradingPrice(entryPrice, takeProfitPrice, stopLossPrice, costPrice, stockCode)
}

func (s *StockService) SetAlarmChangePercent(val, alarmPrice float64, stockCode string) string {
	return stockapi.NewStockDataApi().SetAlarmChangePercent(val, alarmPrice, stockCode)
}

func (s *StockService) SetStockSort(sort int64, stockCode string) {
	stockapi.NewStockDataApi().SetStockSort(sort, stockCode)
}

func (s *StockService) GetfundList(key string) []data.FundBasic {
	return fundapi.NewFundApi().GetFundList(key)
}

func (s *StockService) GetFollowedFund() []data.FollowedFund {
	return fundapi.NewFundApi().GetFollowedFund()
}

func (s *StockService) FollowFund(fundCode string) string {
	return fundapi.NewFundApi().FollowFund(fundCode)
}

func (s *StockService) UnFollowFund(fundCode string) string {
	return fundapi.NewFundApi().UnFollowFund(fundCode)
}

func (s *StockService) GetFundKLine(fundCode string, klt string, limit int) *data.KLineSourceResult {
	return fundapi.NewFundKLineApi().GetFundKLineWithFallback(fundCode, klt, limit)
}

func (s *StockService) GetFundHistoryNetValue(fundCode string, pageSize int, startDate string, endDate string) []data.FundHistoryNetValue {
	res, _ := fundapi.NewFundApi().GetFundHistoryNetValue(fundCode, 1, pageSize, startDate, endDate)
	if res == nil {
		return []data.FundHistoryNetValue{}
	}
	return res
}

func (s *StockService) GetFundTop10Holdings(fundCode string) []data.FundHoldingStock {
	res, err := fundapi.NewFundApi().GetFundTop10Holdings(fundCode)
	if err != nil || res == nil {
		return []data.FundHoldingStock{}
	}
	return res
}

func (s *StockService) GetFundRanking(marketType, fundType, sortField, sortOrder string, pageIndex, pageSize int) *data.FundRankingResult {
	res, err := fundapi.NewFundApi().GetFundRanking(marketType, fundType, sortField, sortOrder, pageIndex, pageSize)
	if err != nil || res == nil {
		return &data.FundRankingResult{}
	}
	return res
}

func (s *StockService) SearchFundCodes(keyword string) []data.FundSearchItem {
	return fundapi.NewFundApi().SearchFundCodes(keyword)
}

func (s *StockService) GetFollowedFundPaged(pageIndex, pageSize int, keyword string) *data.FollowedFundPagedResult {
	return fundapi.NewFundApi().GetFollowedFundPaged(pageIndex, pageSize, keyword)
}

func (s *StockService) AddGroup(group data.Group) string {
	ok := stockapi.NewStockGroupApi(db.Dao).AddGroup(group)
	if ok {
		return "添加成功"
	} else {
		return "添加失败"
	}
}

func (s *StockService) GetGroupList() []data.Group {
	return stockapi.NewStockGroupApi(db.Dao).GetGroupList()
}

func (s *StockService) UpdateGroupSort(id int, newSort int) bool {
	return stockapi.NewStockGroupApi(db.Dao).UpdateGroupSort(id, newSort)
}

// UpdateGroup 修改分组名称
func (s *StockService) UpdateGroup(id int, name string) string {
	ok := stockapi.NewStockGroupApi(db.Dao).UpdateGroup(id, name)
	if ok {
		return "修改成功"
	}
	return "修改失败"
}

func (s *StockService) InitializeGroupSort() bool {
	return stockapi.NewStockGroupApi(db.Dao).InitializeGroupSort()
}

func (s *StockService) GetGroupStockList(groupId int) []data.GroupStock {
	return stockapi.NewStockGroupApi(db.Dao).GetGroupStockByGroupId(groupId)
}

// GetAllGroupStocks 返回全部分组-股票归属记录（含分组信息），供前端「全部」标签页表格渲染分组列。
func (s *StockService) GetAllGroupStocks() []data.GroupStock {
	return stockapi.NewStockGroupApi(db.Dao).GetAllGroupStocks()
}

func (s *StockService) AddStockGroup(groupId int, stockCode string) string {
	ok := stockapi.NewStockGroupApi(db.Dao).AddStockGroup(groupId, stockCode)
	if ok {
		return "添加成功"
	} else {
		return "添加失败"
	}
}

func (s *StockService) RemoveStockGroup(code, name string, groupId int) string {
	ok := stockapi.NewStockGroupApi(db.Dao).RemoveStockGroup(code, name, groupId)
	if ok {
		return "移除成功"
	} else {
		return "移除失败"
	}
}

func (s *StockService) RemoveGroup(groupId int) string {
	ok := stockapi.NewStockGroupApi(db.Dao).RemoveGroup(groupId)
	if ok {
		return "移除成功"
	} else {
		return "移除失败"
	}
}

func (s *StockService) AddConcept(concept data.Concept) string {
	ok := stockapi.NewStockConceptApi(db.Dao).AddConcept(concept)
	if ok {
		return "添加成功"
	} else {
		return "添加失败"
	}
}

func (s *StockService) GetConceptList() []data.Concept {
	return stockapi.NewStockConceptApi(db.Dao).GetConceptList()
}

// UpdateConcept 修改概念名称
func (s *StockService) UpdateConcept(id int, name string) string {
	ok := stockapi.NewStockConceptApi(db.Dao).UpdateConcept(id, name)
	if ok {
		return "修改成功"
	}
	return "修改失败"
}

func (s *StockService) RemoveConcept(conceptId int) string {
	ok := stockapi.NewStockConceptApi(db.Dao).RemoveConcept(conceptId)
	if ok {
		return "移除成功"
	} else {
		return "移除失败"
	}
}

func (s *StockService) AddStockConcept(conceptId int, stockCode string) string {
	ok := stockapi.NewStockConceptApi(db.Dao).AddStockConcept(conceptId, stockCode)
	if ok {
		return "添加成功"
	} else {
		return "添加失败"
	}
}

func (s *StockService) RemoveStockConcept(code, name string, conceptId int) string {
	ok := stockapi.NewStockConceptApi(db.Dao).RemoveStockConcept(code, name, conceptId)
	if ok {
		return "移除成功"
	} else {
		return "移除失败"
	}
}

// GetAllStockConcepts 返回全部概念-股票归属记录（含概念信息），供前端「全部」标签页表格渲染概念列。
func (s *StockService) GetAllStockConcepts() []data.ConceptStock {
	return stockapi.NewStockConceptApi(db.Dao).GetAllStockConcepts()
}

func (s *StockService) GetStockConceptsByStockCode(stockCode string) []data.ConceptStock {
	return stockapi.NewStockConceptApi(db.Dao).GetStockConceptsByStockCode(stockCode)
}

// GetStockHolderNumData 获取股票最新一期股东户数、较上期变化及筹码集中度数据（仅A股，港股/美股返回空）
func (s *StockService) GetStockHolderNumData(stockCode string) *models.StockHolderNumRespResult {
	if stockcode.IsHKStockCode(stockCode) || stockcode.IsUSStockCode(stockCode) {
		return nil
	}
	res := stockapi.NewStockDataApi().GetStockHolderNum(stockCode)
	if res == nil || len(res.Result.Data) == 0 {
		return nil
	}
	return &res.Result.Data[0]
}

func (s *StockService) GetStockKLine(stockCode, stockName string, days int64) *[]data.KLineData {
	// 港股优先使用 gotdx (通达信 ExKLine2) 获取日K线，失败再降级到腾讯接口
	if stockcode.IsHKStockCode(stockCode) {
		tdxData := tdxapi.NewTdxKLineApi().GetMACKLineData(stockCode, "101", int(days))
		if tdxData != nil && len(*tdxData) > 0 {
			return tdxData
		}
	}
	return stockapi.NewStockDataApi().GetHK_KLineData(stockCode, "day", days)
}

func (s *StockService) GetStockMinutePriceLineData(stockCode, stockName string) map[string]any {
	res := make(map[string]any, 4)
	priceData, date := stockapi.NewStockDataApi().GetStockMinutePriceData(stockCode)
	res["priceData"] = priceData
	res["date"] = date
	res["stockName"] = stockName
	res["stockCode"] = stockCode
	return res
}

// GetTdxMinuteTimeData 通过 gotdx 获取当日分时图数据（A股走标准协议，港美股走 MAC MACTickCharts）。
// 返回分时点列表（时间/价格/均价/成交量）+ 当日行情概览（昨收/今开/最高/最低/收盘/总量/总额）。
func (s *StockService) GetTdxMinuteTimeData(stockCode string) *data.TdxMinuteTimeDataBundle {
	return tdxapi.NewTdxKLineApi().GetMinuteTimeDataAuto(stockCode)
}

// GetHistoryTdxMinuteTimeData 通过 gotdx 获取历史日期的分时图数据。
// A 股走标准协议 StockHistoryTickChart（用 buildAShareMinuteTimeSlots 生成时间轴），
// 港美股走扩展行情 ExTickChart（date>0 时返回历史分时，自带 Time 字段）。
// tradeDate 格式 "YYYY-MM-DD"（如 "2026-07-17"）。
func (s *StockService) GetHistoryTdxMinuteTimeData(stockCode, tradeDate string) *data.TdxMinuteTimeDataBundle {
	return tdxapi.NewTdxKLineApi().GetHistoryMinuteTimeDataAuto(stockCode, tradeDate)
}

// GetTdxTransactionData 通过 gotdx 获取当日分笔成交明细（A股走标准协议，港美股走 MAC MACTransactions）。
// start 为起始偏移，count 为请求条数（A股最大 500，港美股最大 1000）。
func (s *StockService) GetTdxTransactionData(stockCode string, start uint32, count uint32) *[]data.TdxTransactionData {
	return tdxapi.NewTdxKLineApi().GetTransactionDataAuto(stockCode, start, count)
}

// GetAllTdxTransactionData 通过 gotdx 循环分页拉取当日全量分笔成交明细。
// A 股走 StockFullTransaction（内部循环 count=600），港美股走 MAC 循环 count=1000。
// 返回顺序为「从早到晚」，安全上限 50000 笔。
// 默认走数据库缓存（5 分钟 TTL），命中缓存直接返回不请求 gotdx。
func (s *StockService) GetAllTdxTransactionData(stockCode string) *[]data.TdxTransactionData {
	return tdxapi.NewTdxKLineApi().GetAllTransactionDataAuto(stockCode, false)
}

// RefreshAllTdxTransactionData 强制刷新：跳过缓存直接走 gotdx 拉取全量，并刷新缓存。
// 供前端「刷新」按钮使用，确保拿到最新数据。
func (s *StockService) RefreshAllTdxTransactionData(stockCode string) *[]data.TdxTransactionData {
	return tdxapi.NewTdxKLineApi().GetAllTransactionDataAuto(stockCode, true)
}

// GetHistoryTdxTransactionData 通过 gotdx 获取历史日期的全量分笔成交明细（带买卖方向）。
// A 股走 StockHistoryFullTransactionWithTrans，港美股走 ExHistoryTransaction。
// tradeDate 格式 "YYYY-MM-DD"（如 "2026-07-17"）。默认走缓存，5 分钟 TTL。
func (s *StockService) GetHistoryTdxTransactionData(stockCode, tradeDate string) *[]data.TdxTransactionData {
	return tdxapi.NewTdxKLineApi().GetHistoryTransactionDataAuto(stockCode, tradeDate, false)
}

// GetStockOrderFlow 获取 A 股订单流聚合数据（分钟 Delta / 累积 Delta / 大单统计）。
// stockCode 支持 600519 / 600519.SH 等格式；tradeDate 为空取当日，历史日期格式 "YYYY-MM-DD"。
// 仅支持 A 股（gb_/hk_/us_ 前缀代码返回错误）；逐笔聚合在后端完成，前端只收聚合结果。
func (s *StockService) GetStockOrderFlow(stockCode, tradeDate string) (*data.StockOrderFlowResult, error) {
	return tdxapi.NewTdxKLineApi().GetStockOrderFlow(stockCode, tradeDate)
}

// GetStockOrderFlowPriceDist 获取 A 股某交易日价位档成交分布（筹码分布数据源）。
// tradeDate 为空取当日（实时逐笔），历史日期 "YYYY-MM-DD"（落库缓存）；仅支持 A 股。
func (s *StockService) GetStockOrderFlowPriceDist(stockCode, tradeDate string) (*data.StockOrderFlowPriceDistResult, error) {
	return tdxapi.NewTdxKLineApi().GetStockOrderFlowPriceDist(stockCode, tradeDate)
}

// RefreshHistoryTdxTransactionData 强制刷新历史分笔成交：跳过缓存直接走 gotdx 拉取，并刷新缓存。
func (s *StockService) RefreshHistoryTdxTransactionData(stockCode, tradeDate string) *[]data.TdxTransactionData {
	return tdxapi.NewTdxKLineApi().GetHistoryTransactionDataAuto(stockCode, tradeDate, true)
}

func (s *StockService) GetStockCommonKLine(stockCode, stockName string, days int64) *[]data.KLineData {
	return stockapi.NewStockDataApi().GetCommonKLineData(stockCode, "day", days)
}

// GetStockEastMoneyKLine 东方财富多周期 K 线（分钟：1/5/10/60/120；日 101、周 102、半年 105、年 106）。
// klt 与东方财富接口一致；10 分钟由 1 分钟数据聚合。limit 为根数上限（最大 5000）。
func (s *StockService) GetStockEastMoneyKLine(stockCode, stockName string, klt string, limit int) *[]data.KLineData {
	return s.app.GetStockEastMoneyKLinePage(stockCode, stockName, klt, limit, "")
}

// GetStockEastMoneyKLinePage 分页拉取 K 线：end 为东财 end 参数（YYYYMMDD 或 YYYYMMDDHHmmss），空字符串表示取最新一段（同 GetStockEastMoneyKLine）。
func (s *StockService) GetStockEastMoneyKLinePage(stockCode, stockName string, klt string, limit int, end string) *[]data.KLineData {
	if limit <= 0 {
		limit = 500
	}
	if limit > 5000 {
		limit = 5000
	}
	klt = strings.TrimSpace(klt)
	if klt == "" {
		klt = "1"
	}
	api := klineapi.NewEastMoneyKLineApi(data.GetSettingConfig())
	end = strings.TrimSpace(end)
	//if klt == "10" {
	//	fetchN := limit * 10
	//	if fetchN > 5000 {
	//		fetchN = 5000
	//	}
	//	raw := api.GetKLineDataBefore(stockCode, "1", "", fetchN, end)
	//	return data.AggregateKLineEveryN(raw, 10)
	//}
	return api.GetKLineDataBefore(stockCode, klt, "", limit, end)
}

// GetStockKLineWithFallback 多数据源自动切换 K 线：优先东方财富，不可用时自动切换新浪财经。
// 返回 KLineSourceResult，包含 data（K 线数组）和 source（实际使用的数据源标识：eastmoney / sina）。
// adjustFlag 控制复权类型："qfq"前复权、"hfq"后复权、"none"/"0"不复权、""沿用各数据源默认行为。
func (s *StockService) GetStockKLineWithFallback(stockCode, stockName string, klt string, limit int, adjustFlag string) *data.KLineSourceResult {
	if limit <= 0 {
		limit = 500
	}
	if limit > 5000 {
		limit = 5000
	}
	klt = strings.TrimSpace(klt)
	if klt == "" {
		klt = "101"
	}
	return klineapi.FetchKLineWithFallback(stockCode, stockName, klt, limit, "", adjustFlag)
}

// GetStockKLinePageWithFallback 多数据源自动切换 K 线（分页取更早历史）。
// end 非空表示向前翻页：MAC（按 end 过滤）、东方财富、币安/Bitget/OKX 支持日期游标，其余源自动跳过。
// adjustFlag 控制复权类型："qfq"前复权、"hfq"后复权、"none"/"0"不复权、""沿用各数据源默认行为。
func (s *StockService) GetStockKLinePageWithFallback(stockCode, stockName string, klt string, limit int, end string, adjustFlag string) *data.KLineSourceResult {
	if limit <= 0 {
		limit = 500
	}
	if limit > 5000 {
		limit = 5000
	}
	klt = strings.TrimSpace(klt)
	if klt == "" {
		klt = "101"
	}
	return klineapi.FetchKLineWithFallback(stockCode, stockName, klt, limit, end, adjustFlag)
}

// GetChipDistribution 获取/计算股票筹码分布（筹码图）数据（用于前端绘图）。
// days：近多少个交易日；bins：分箱数量；adjustFlag：""/qfq/hfq
func (s *StockService) GetChipDistribution(stockCode string, days int, bins int, adjustFlag string) (*data.ChipDistributionResult, error) {
	stockCode = strings.TrimSpace(stockCode)
	if stockCode == "" {
		return nil, fmt.Errorf("stockCode 不能为空")
	}
	if days <= 0 {
		days = 120
	}
	if bins <= 0 {
		bins = 80
	}
	adjustFlag = strings.TrimSpace(strings.ToLower(adjustFlag))
	if adjustFlag != "" && adjustFlag != "qfq" && adjustFlag != "hfq" {
		adjustFlag = "qfq"
	}

	api := klineapi.NewEastMoneyKLineApi(data.GetSettingConfig())
	if !api.ValidateStockCode(stockCode) {
		return nil, fmt.Errorf("股票代码无效：%s", stockCode)
	}

	var kLines *[]data.KLineData

	if adjustFlag != "" {
		kLines = api.GetKLineData(stockCode, "101", adjustFlag, days)
	} else {
		result := klineapi.FetchKLineWithFallback(stockCode, "", "101", days, "")
		if result != nil && result.Data != nil {
			kLines = result.Data
		}
	}

	if kLines == nil || len(*kLines) == 0 {
		return nil, fmt.Errorf("未获取到K线数据")
	}
	calculator := signalapi.NewChipDistributionCalculator()
	return calculator.Calculate(stockCode, *kLines, bins)
}

// GetTdxCallAuction 通过通达信协议获取集合竞价数据。
// stockCode 格式如 600519.SH、000001.SZ、430047.BJ；start 为起始位置（0=最新）；count 为请求数量（最大 500）。
func (s *StockService) GetTdxCallAuction(stockCode string, start uint32, count uint32) *[]data.TdxCallAuctionData {
	if count <= 0 {
		count = 500
	}
	api := tdxapi.NewTdxKLineApi()
	return api.GetCallAuction(stockCode, start, count)
}

func (s *StockService) GetTdxCompanyInfo(stockCode string) *data.TdxCompanyInfoBundle {
	api := tdxapi.NewTdxKLineApi()
	return api.GetF10Data(stockCode)
}

func (s *StockService) GetTdxFinanceInfo(stockCode string) *data.TdxFinanceInfo {
	api := tdxapi.NewTdxKLineApi()
	return api.GetFinanceInfo(stockCode)
}

func (s *StockService) GetTdxXDXRInfo(stockCode string) *[]data.TdxXDXRItem {
	api := tdxapi.NewTdxKLineApi()
	return api.GetXDXRInfo(stockCode)
}

func (s *StockService) GetTdxCompanyCategoryList(stockCode string) *[]data.TdxCompanyCategory {
	api := tdxapi.NewTdxKLineApi()
	return api.GetF10CategoryList(stockCode)
}

func (s *StockService) GetTdxCompanyCategoryContent(stockCode string, categoryName string) *data.TdxCompanyInfoSection {
	api := tdxapi.NewTdxKLineApi()
	return api.GetF10CategoryContent(stockCode, categoryName)
}

// GetTdxSymbolBelongBoard 通过通达信 MAC 接口获取股票所属板块信息
func (s *StockService) GetTdxSymbolBelongBoard(stockCode string) *[]data.MACBelongBoardItem {
	api := tdxapi.NewTdxKLineApi()
	return api.GetMACSymbolBelongBoard(stockCode)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *StockService) SearchStock(words string) map[string]any {
	return emapi.NewSearchStockApi(words).SearchStock(5000)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *StockService) GetAllStocks(page int, pageSize int, name string, technicalIndicators models.TechnicalIndicators) *models.AllStocksResp {
	return stockapi.NewStockDataApi().GetAllStocks(page, pageSize, name, technicalIndicators)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *StockService) GetAllStockInfoList(query data.AllStockInfoQuery) *data.AllStockInfoPageData {
	page, err := stockapi.NewStockDataApi().GetAllStockInfoList(&query)
	if err != nil {
		return &data.AllStockInfoPageData{}
	}
	return page
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *StockService) GetAllStockInfoById(id uint) *models.AllStockInfo {
	stock, err := stockapi.NewStockDataApi().GetAllStockInfoById(id)
	if err != nil {
		return &models.AllStockInfo{}
	}
	return stock
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *StockService) AddAllStockInfo(stock models.AllStockInfo) string {
	err := stockapi.NewStockDataApi().AddAllStockInfo(stock)
	if err != nil {
		return "操作失败: " + err.Error()
	}
	return "操作成功"
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *StockService) DeleteAllStockInfo(id uint) string {
	err := stockapi.NewStockDataApi().DeleteAllStockInfo(id)
	if err != nil {
		return "删除失败: " + err.Error()
	}
	return "删除成功"
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *StockService) BatchDeleteAllStockInfo(ids []uint) string {
	err := stockapi.NewStockDataApi().BatchDeleteAllStockInfo(ids)
	if err != nil {
		return "批量删除失败: " + err.Error()
	}
	return "批量删除成功"
}

// GetStockBoardInfoList 全量返回股票所属行业/概念映射（本地 all_stock_info 表），
// 供前端信号列表/全市场扫描按所属板块、概念做纯前端过滤，无需改动扫描算法。
// GetBKFundFlowList 获取板块资金流向历史数据（折线图用）
// GetBKFundFlowListByDate 获取板块指定日期的资金流向历史数据
// GetBKFundFlowTopList 获取最新板块资金排名
// GetBKFundFlowTopListByDate 获取指定日期的板块资金排名
// GetAllBKCodes 获取所有已记录的板块代码
// GetConceptFundFlowList 获取概念资金流向历史数据（折线图用）
// GetConceptFundFlowListByDate 获取概念指定日期的资金流向历史数据
// GetConceptFundFlowTopList 获取最新概念资金排名
// GetConceptFundFlowTopListByDate 获取指定日期的概念资金排名
// GetAllConceptCodes 获取所有概念代码
// GetBKConstituentStocks 获取板块/概念的成分股实时行情（按主力净流入降序）
// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *StockService) GetStockBoardInfoList() []data.StockBoardInfo {
	return stockapi.NewStockDataApi().GetStockBoardInfoList()
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *StockService) GetStockRealTimePrice(stockCode string) map[string]any {
	stockDatas, err := stockapi.NewStockDataApi().GetStockCodeRealTimeData(stockCode)
	if err != nil || stockDatas == nil || len(*stockDatas) == 0 {
		return map[string]any{
			"code":    -1,
			"message": "获取股票价格失败",
			"price":   0,
		}
	}
	stock := (*stockDatas)[0]
	price, _ := convertor.ToFloat(stock.Price)
	if price == 0 {
		price, _ = convertor.ToFloat(stock.A1P)
	}
	if price == 0 {
		price, _ = convertor.ToFloat(stock.B1P)
	}
	if price == 0 {
		price, _ = convertor.ToFloat(stock.PreClose)
	}
	preClose, _ := convertor.ToFloat(stock.PreClose)
	changePercent := 0.0
	if preClose > 0 {
		changePercent = (price - preClose) / preClose * 100
	}
	return map[string]any{
		"code":          0,
		"message":       "success",
		"price":         price,
		"name":          stock.Name,
		"preClose":      preClose,
		"changePercent": changePercent,
	}
}

// GetTdxUnusualDashboard 近 days 日异动统计汇总（今日概览/今日类型分布/逐日趋势/活跃股排行/
// 类型分布/板块概念统计/分时热度/今日首次异动/市场分布）。days<=0 默认 10，hotTopN<=0 默认 30。
// GetTdxUnusualDashboard 近 days 日异动统计汇总（今日概览/今日类型分布/逐日趋势/活跃股排行/
// 类型分布/板块概念统计/分时热度/今日首次异动/市场分布）。days<=0 默认 10，hotTopN<=0 默认 30。
// 拆分自 app_tdx_unusual_stats.go（方法体逐字保留，接收者 a 换成 s）
func (s *StockService) GetTdxUnusualDashboard(days int, hotTopN int) *data.TdxUnusualDashboard {
	return tdxapi.GetTdxUnusualDashboard(days, hotTopN)
}

// GetTdxUnusualTypeLeaders 异动类型 → 领先股票（近 days 日，每种类型异动次数 Top 股票）。
// GetTdxUnusualTypeLeaders 异动类型 → 领先股票（近 days 日，每种类型异动次数 Top 股票）。
// 拆分自 app_tdx_unusual_stats.go（方法体逐字保留，接收者 a 换成 s）
func (s *StockService) GetTdxUnusualTypeLeaders(days int, topN int) []map[string]any {
	return tdxapi.QueryTdxUnusualTypeLeaders(days, topN)
}

// GetTdxUnusualEventList 异动明细服务端分页查询。
// query 支持的键：page、pageSize、stockCode、stockName、typeNames（字符串数组）、market（sh/sz/bj）、
// startDate、endDate（YYYY-MM-DD HH:mm:ss，支持仅日期）。
// GetTdxUnusualEventList 异动明细服务端分页查询。
// query 支持的键：page、pageSize、stockCode、stockName、typeNames（字符串数组）、market（sh/sz/bj）、
// startDate、endDate（YYYY-MM-DD HH:mm:ss，支持仅日期）。
// 拆分自 app_tdx_unusual_stats.go（方法体逐字保留，接收者 a 换成 s）
func (s *StockService) GetTdxUnusualEventList(query map[string]any) *data.TdxUnusualEventPage {
	raw, err := json.Marshal(query)
	if err != nil {
		return tdxapi.QueryTdxUnusualEventPage(1, 20, "", "", nil, "", "", "")
	}
	args := gjson.ParseBytes(raw)
	typeNames := make([]string, 0)
	for _, t := range args.Get("typeNames").Array() {
		if t.String() != "" {
			typeNames = append(typeNames, t.String())
		}
	}
	return tdxapi.QueryTdxUnusualEventPage(
		int(args.Get("page").Int()),
		int(args.Get("pageSize").Int()),
		args.Get("stockCode").String(),
		args.Get("stockName").String(),
		typeNames,
		args.Get("market").String(),
		args.Get("startDate").String(),
		args.Get("endDate").String(),
	)
}

// GetTdxUnusualTypeOptions 异动类型下拉选项（全部去重类型名）。
// GetTdxUnusualTypeOptions 异动类型下拉选项（全部去重类型名）。
// 拆分自 app_tdx_unusual_stats.go（方法体逐字保留，接收者 a 换成 s）
func (s *StockService) GetTdxUnusualTypeOptions() []string {
	return tdxapi.QueryTdxUnusualTypeOptions()
}

// GetTdxUnusualStockProfile 单只股票近 days 日的异动画像：类型分布、逐日多空趋势、
// 利好/利空占比与多空强度。供看板点击股票名后的弹窗使用。days<=0 默认 10。
// GetTdxUnusualStockProfile 单只股票近 days 日的异动画像：类型分布、逐日多空趋势、
// 利好/利空占比与多空强度。供看板点击股票名后的弹窗使用。days<=0 默认 10。
// 拆分自 app_tdx_unusual_stats.go（方法体逐字保留，接收者 a 换成 s）
func (s *StockService) GetTdxUnusualStockProfile(stockCode string, days int) *data.TdxUnusualStockProfile {
	return tdxapi.GetTdxUnusualStockProfile(stockCode, days)
}
