package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/coocood/freecache"
	"github.com/duke-git/lancet/v2/convertor"
	"github.com/duke-git/lancet/v2/mathutil"
	"github.com/duke-git/lancet/v2/slice"
	"github.com/duke-git/lancet/v2/strutil"
	"github.com/robfig/cron/v3"
	"github.com/stretchr/testify/assert/yaml"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"go-stock/backend/agent"
	"go-stock/backend/agent/tools"
	"go-stock/backend/data"
	emapi "go-stock/backend/data/eastmoney"
	fundapi "go-stock/backend/data/fund"
	httpclient "go-stock/backend/data/httpclient"
	newsapi "go-stock/backend/data/news"
	"go-stock/backend/data/notify"
	signalapi "go-stock/backend/data/signal"
	stockapi "go-stock/backend/data/stock"
	toolkit "go-stock/backend/data/toolkit"
	"go-stock/backend/db"
	"go-stock/backend/logger"
	"go-stock/backend/models"
	"golang.org/x/exp/slices"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	_ "time/tzdata"
)

// App struct
type App struct {
	ctx          context.Context
	cache        *freecache.Cache
	cron         *cron.Cron
	cronEntrys   map[string]cron.EntryID
	cronEntrysMu sync.Mutex
	AiTools      []toolkit.Tool
	toolsOnce    sync.Once
	// SponsorInfo 会被定时任务（CheckUpdate）写入、Wails 绑定（GetSponsorInfo）与 isVip 并发读取，
	// 必须 sponsorMu 保护，否则触发 runtime "concurrent map writes" fatal 直接闪退
	SponsorInfo map[string]any
	sponsorMu   sync.RWMutex
	VipLevel    int64
	summaryMu   sync.Mutex
	// summarySessions 按 eventName 隔离的进行中总结会话（市场总结、悬浮助手等各用各的事件名，
	// 互不误杀：某一入口的新请求或手动中断只取消自己事件名下的会话）
	summarySessions    map[string]*summarySession
	agentMu            sync.Mutex
	agentSessions      map[string]*agentRunSession
	stockAlertMu       sync.Mutex
	stockAlertLastSent map[string]time.Time
	priceAtAlertReset  map[string]float64
	tdxUnusualMonitor  tdxUnusualMonitor
	feishuBotMu        sync.Mutex
	feishuBot          *agent.FeishuBot

	// 按域拆分的业务服务。App 嵌入它们的指针，方法通过 Go 的方法提升（method promotion）
	// 进入 *App 的方法集，因此 Wails 绑定路径（window.go.main.App.Xxx）与前端调用完全不变。
	// 状态仍集中在 App 上（上方的字段），服务只持有反向引用，避免拆分引入状态迁移风险。
	*SystemService
	*StockService
	*MarketService
	*AgentService
	*TradeService
	*StrategyService
	*NotifyService
	*MonitorService
	*LocalAPIService
}

// NewApp creates a new App application struct
func NewApp() *App {
	cacheSize := 512 * 1024
	cache := freecache.NewCache(cacheSize)
	c := cron.New(cron.WithSeconds(), cron.WithChain(cron.Recover(cron.DefaultLogger)))
	c.Start()
	app := &App{
		cache:              cache,
		cron:               c,
		cronEntrys:         make(map[string]cron.EntryID),
		agentSessions:      make(map[string]*agentRunSession),
		summarySessions:    make(map[string]*summarySession),
		stockAlertLastSent: make(map[string]time.Time),
		priceAtAlertReset:  make(map[string]float64),
	}
	// 服务初始化必须在返回前完成：所有服务方法都通过 app 反向引用访问共享状态
	app.SystemService = &SystemService{app: app}
	app.StockService = &StockService{app: app}
	app.MarketService = &MarketService{app: app}
	app.AgentService = &AgentService{app: app}
	app.TradeService = &TradeService{app: app}
	app.StrategyService = &StrategyService{app: app}
	app.NotifyService = &NotifyService{app: app}
	app.MonitorService = &MonitorService{app: app}
	app.LocalAPIService = &LocalAPIService{app: app}
	return app
}

// promptPlazaTryTimeout 单次广场请求超时：主地址无响应时尽快回退备用地址，
// 避免沿用全局 300s 超时导致界面长时间无响应。
const promptPlazaTryTimeout = 15 * time.Second

// isTrivialReleaseCommit 判断提交信息是否为无意义的版本发布提交（如 "release: v2026.11.27.2"）。
// 这类提交不包含任何更新内容，通知展示时应跳过，避免更新提醒里只出现一个版本号。
func isTrivialReleaseCommit(message, tagName string) bool {
	msg := strings.ToLower(strings.TrimSpace(message))
	// 提交信息与 tag 名一致视为版本提交
	if msg == strings.ToLower(strings.TrimSpace(tagName)) {
		return true
	}
	// 形如 "release: vX.Y.Z" / "release vX.Y.Z" / "发布 vX.Y.Z" 的提交，
	// 前缀后仅剩纯版本号才算无意义提交，"release: 修复 xx 问题" 应正常展示
	releasePrefixes := []string{"release:", "release ", "发布", "版本发布", "bump version", "bump to"}
	for _, prefix := range releasePrefixes {
		if strings.HasPrefix(msg, prefix) {
			return isVersionOnly(strings.TrimSpace(strings.TrimPrefix(msg, prefix)))
		}
	}
	return false
}

// isVersionOnly 判断字符串是否为纯版本号（可选 v 前缀 + 数字点分串，如 "v2026.11.27.2"）
func isVersionOnly(s string) bool {
	s = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(s), "v"))
	if s == "" {
		return true
	}
	for _, r := range s {
		if (r < '0' || r > '9') && r != '.' {
			return false
		}
	}
	return true
}

// buildRestartArgs 构造重启命令参数：注入 -wait-parent=<当前进程PID>，
// 新进程在 main 启动阶段等待当前进程完全退出（释放单实例锁）后再启动；
// 同时剔除历史残留的 -wait-parent 参数，避免重启链中等待陈旧 PID
func buildRestartArgs() []string {
	args := []string{"-wait-parent=" + strconv.Itoa(os.Getpid())}
	for _, arg := range os.Args[1:] {
		if strings.HasPrefix(arg, "-wait-parent=") {
			continue
		}
		args = append(args, arg)
	}
	return args
}

// downloadSource 更新下载的一个候选源（同一文件的镜像地址）。
type downloadSource struct {
	url, proxy string
	speed      float64 // 测速提示（bytes/s），仅分片下载使用
	isZip      bool    // 该源是否指向 ZIP 压缩包（与裸二进制源不可混合分片下载）
}

// adaptiveSwitchBytes 单流看门狗阈值：15 秒内下载量低于该值（平均 ~546KB/s）
// 判定当前源被限速，切换多源分片并行下载。
const adaptiveSwitchBytes = 8 * 1024 * 1024

func fiSizeOf(fi os.FileInfo) int64 {
	if fi == nil {
		return -1
	}
	return fi.Size()
}

func GetSource(tags []string) string {
	if slice.ContainAny(tags, []string{"外媒简讯", "外媒资讯", "外媒"}) {
		return "外媒"
	}
	if slices.Contains(tags, "财联社电报") {
		return "财联社电报"
	}
	if slices.Contains(tags, "新浪财经") {
		return "新浪财经"
	}
	return ""
}

// cleanHistoricalData 清理历史价值低、只增不减的表：资金流向快照（保留3天）、
// 快讯与标签、政策新闻、词频/情感分析结果（保留30天）。
// 这些表由高频采集任务写入，页面与工具只用到最近若干天。
//
// 清理只挂在凌晨 cron 上并不可靠：桌面应用夜里通常没有运行，cron 就不会执行，
// 表会一直膨胀（实测 concept_fund_flow 积累了 180 万行、跨 3 个月）。
// 因此启动后也会补跑一次，与凌晨低峰清理形成双保险。
func cleanHistoricalData() {
	defer PanicHandler()
	bk := emapi.NewBKFundFlowApi().CleanOldData(3)
	concept := emapi.NewConceptFundFlowApi().CleanOldData(3)
	telegraph, links := newsapi.NewMarketNewsApi().CleanOldTelegraph(30)
	policy := newsapi.NewPolicyNewsApi().CleanOldPolicyNews(30)
	words, sentiments := signalapi.CleanOldSentimentAnalyzes(30)
	// 异动历史 SQLite 侧清理：DuckDB 已全量保留且读取已切换，SQLite 仅是双写中转层；
	// 内部带防呆（DuckDB 未就绪或行数少于 SQLite 时自动跳过）
	changeHist := stockapi.NewStockChangeHistoryService().CleanSQLiteHistory(30)
	logger.SugaredLogger.Infof(
		"历史数据清理完成：bk_fund_flow=%d, concept_fund_flow=%d, telegraph=%d(标签%d), policy_news=%d, word_analyzes=%d, sentiment_result_analyzes=%d, change_history_sqlite=%d",
		bk, concept, telegraph, links, policy, words, sentiments, changeHist)
}

func syncAllStockInfo(ctx context.Context) {
	defer PanicHandler()
	defer func() {
		go runtime.EventsEmit(ctx, "loadingMsg", "done")
	}()
	db.Dao.Unscoped().Model(&models.AllStockInfo{}).Where("1=1").Delete(&models.AllStockInfo{})
	for page := 1; page < 3; page++ {
		res := stockapi.NewStockDataApi().GetAllStocks(page, 3000, "", models.TechnicalIndicators{})
		var datas []models.AllStockInfo
		for _, data := range (*res).Result.Data {
			datas = append(datas, data.ToAllStockInfo())
		}
		err := db.Dao.CreateInBatches(&datas, 1000).Error
		if err != nil {
			logger.SugaredLogger.Errorf("db.Dao.CreateInBatches error:%s", err.Error())
		}
	}
}

func refreshTelegraphList() *[]string {
	clsURL := "https://www.cls.cn/api/cache?app=CailianpressWeb&name=telegraph&os=web&sv=8.7.9"
	response, err := httpclient.SharedHTTPClient.R().
		SetHeader("Referer", "https://www.cls.cn/").
		SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36 Edg/120.0.0.0").
		Get(clsURL)
	if err != nil {
		return &[]string{}
	}
	res := map[string]any{}
	if err := json.Unmarshal(response.Body(), &res); err != nil {
		return &[]string{}
	}
	var telegraph []string
	if v, _ := convertor.ToInt(res["errno"]); v == 0 {
		if res["data"] == nil {
			return &[]string{}
		}
		dataMap, ok := res["data"].(map[string]any)
		if !ok {
			return &[]string{}
		}
		rollData, ok := dataMap["roll_data"].([]any)
		if !ok {
			return &[]string{}
		}
		for _, v := range rollData {
			news, ok := v.(map[string]any)
			if !ok {
				continue
			}
			content, _ := news["content"].(string)
			if content != "" {
				telegraph = append(telegraph, content)
			}
		}
	}
	return &telegraph
}

// isTradingDay 判断是否是交易日
var tradingDayCache = freecache.NewCache(64 * 1024)

func isTradingDay(date time.Time) bool {
	weekday := date.Weekday()
	dateStr := date.Format("2006-01-02")

	cacheKey := []byte(dateStr)
	if cached, err := tradingDayCache.Get(cacheKey); err == nil {
		return string(cached) == "1"
	}

	if weekday == time.Saturday || weekday == time.Sunday {
		_ = tradingDayCache.Set(cacheKey, []byte("0"), 86400)
		return false
	}

	isHoliday, apiOk := checkHolidayAPI(dateStr)
	if apiOk {
		if isHoliday {
			_ = tradingDayCache.Set(cacheKey, []byte("0"), 86400)
			return false
		}
		_ = tradingDayCache.Set(cacheKey, []byte("1"), 86400)
		return true
	}

	_ = tradingDayCache.Set(cacheKey, []byte("1"), 600)
	return true
}

func checkHolidayAPI(date string) (isHoliday bool, apiOk bool) {
	type holidayResp struct {
		Code    int `json:"code"`
		Holiday struct {
			Holiday bool   `json:"holiday"`
			Name    string `json:"name"`
		} `json:"holiday"`
	}
	var result holidayResp
	resp, err := httpclient.SharedHTTPClient.R().SetResult(&result).Get(fmt.Sprintf("https://timor.tech/api/holiday/info/%s", date))
	if err != nil || resp.StatusCode() != 200 {
		return false, false
	}
	if result.Code == 0 && result.Holiday.Holiday {
		return true, true
	}
	return false, true
}

func preCacheTradingDays() {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		loc = ShanghaiTimezone
	}
	now := time.Now().In(loc)
	go func() {
		for i := -7; i <= 7; i++ {
			d := now.AddDate(0, 0, i)
			isTradingDay(d)
		}
	}()
	go func() {
		for i := -7; i <= 7; i++ {
			d := now.AddDate(0, 0, i)
			isHKTradingDay(d)
		}
	}()
	go func() {
		est, _ := time.LoadLocation("America/New_York")
		for i := -7; i <= 7; i++ {
			d := now.AddDate(0, 0, i)
			if est != nil {
				d = d.In(est)
			}
			isUSTradingDay(d)
		}
	}()
}

// isTradingTime 判断是否是交易时间
func isTradingTime(date time.Time) bool {
	if !isTradingDay(date) {
		return false
	}

	hour, minute, _ := date.Clock()

	// 判断是否在9:15到11:30之间
	if (hour == 9 && minute >= 15) || (hour == 10) || (hour == 11 && minute <= 30) {
		return true
	}

	// 判断是否在13:00到15:00之间
	if (hour == 13) || (hour == 14) || (hour == 15 && minute <= 0) {
		return true
	}

	return false
}

// IsHKTradingTime 判断当前时间是否在港股交易时间内
func IsHKTradingTime(date time.Time) bool {
	if !isHKTradingDay(date) {
		return false
	}

	hour, minute, _ := date.Clock()

	if (hour == 9 && minute >= 0) || (hour == 9 && minute <= 30) {
		return true
	}

	if (hour == 9 && minute > 30) || (hour >= 10 && hour < 12) || (hour == 12 && minute == 0) {
		return true
	}

	if (hour == 13 && minute >= 0) || (hour >= 14 && hour < 16) || (hour == 16 && minute == 0) {
		return true
	}

	if (hour == 16 && minute >= 0) || (hour == 16 && minute <= 10) {
		return true
	}
	return false
}

func isHKTradingDay(date time.Time) bool {
	weekday := date.Weekday()
	dateStr := date.Format("2006-01-02")

	cacheKey := []byte("hk:" + dateStr)
	if cached, err := tradingDayCache.Get(cacheKey); err == nil {
		return string(cached) == "1"
	}

	if weekday == time.Saturday || weekday == time.Sunday {
		_ = tradingDayCache.Set(cacheKey, []byte("0"), 86400)
		return false
	}

	isHoliday, apiOk := checkHKHolidayAPI(dateStr)
	if apiOk {
		if isHoliday {
			_ = tradingDayCache.Set(cacheKey, []byte("0"), 86400)
			return false
		}
		_ = tradingDayCache.Set(cacheKey, []byte("1"), 86400)
		return true
	}

	_ = tradingDayCache.Set(cacheKey, []byte("1"), 600)
	return true
}

func checkHKHolidayAPI(date string) (isHoliday bool, apiOk bool) {
	type klineResp struct {
		Data struct {
			Klines []string `json:"klines"`
		} `json:"data"`
	}
	var result klineResp
	dateClean := strings.ReplaceAll(date, "-", "")
	apiURL := fmt.Sprintf("https://push2his.eastmoney.com/api/qt/stock/kline/get?secid=100.HSI&fields1=f1&fields2=f51&klt=101&fqt=0&beg=%s&end=%s", dateClean, dateClean)
	resp, err := httpclient.SharedHTTPClient.R().SetResult(&result).Get(apiURL)
	if err != nil || resp.StatusCode() != 200 {
		return false, false
	}
	if result.Data.Klines != nil && len(result.Data.Klines) > 0 {
		return false, true
	}
	return true, true
}

// IsUSTradingTime 判断当前时间是否在美股交易时间内
func IsUSTradingTime(date time.Time) bool {
	est, err := time.LoadLocation("America/New_York")
	var estTime time.Time
	if err != nil {
		estTime = date.Add(time.Hour * -12)
	} else {
		estTime = date.In(est)
	}

	if !isUSTradingDay(estTime) {
		return false
	}

	hour, minute, _ := estTime.Clock()

	if (hour == 4) || (hour == 5) || (hour == 6) || (hour == 7) || (hour == 8) || (hour == 9 && minute < 30) {
		return true
	}

	if (hour == 9 && minute >= 30) || (hour >= 10 && hour < 16) || (hour == 16 && minute == 0) {
		return true
	}

	if (hour == 16 && minute > 0) || (hour >= 17 && hour < 20) || (hour == 20 && minute == 0) {
		return true
	}

	return false
}

func isUSTradingDay(estTime time.Time) bool {
	weekday := estTime.Weekday()
	dateStr := estTime.Format("2006-01-02")

	cacheKey := []byte("us:" + dateStr)
	if cached, err := tradingDayCache.Get(cacheKey); err == nil {
		return string(cached) == "1"
	}

	if weekday == time.Saturday || weekday == time.Sunday {
		_ = tradingDayCache.Set(cacheKey, []byte("0"), 86400)
		return false
	}

	isHoliday, apiOk := checkUSHolidayAPI(dateStr)
	if apiOk {
		if isHoliday {
			_ = tradingDayCache.Set(cacheKey, []byte("0"), 86400)
			return false
		}
		_ = tradingDayCache.Set(cacheKey, []byte("1"), 86400)
		return true
	}

	_ = tradingDayCache.Set(cacheKey, []byte("1"), 600)
	return true
}

// fincalAuthWarnOnce 保证 fincalapi 鉴权失败的告警不刷屏（每进程最多间隔 30 分钟一次）。
var fincalAuthWarnOnce sync.Once

func checkUSHolidayAPI(date string) (isHoliday bool, apiOk bool) {
	type usHolidayResp struct {
		IsHoliday    bool   `json:"is_holiday"`
		IsEarlyClose bool   `json:"is_early_close"`
		IsWeekend    bool   `json:"is_weekend"`
		Status       string `json:"status"`
	}
	var result usHolidayResp
	apiURL := fmt.Sprintf("https://fincalapi.com/v1/day_status?calendar=NYSE&date=%s", date)
	req := httpclient.SharedHTTPClient.R()
	// fincalapi.com 自 2026-06-20 起要求 API Key（见 GitHub issue #200）。
	// 配置了 Key 就带 Bearer 鉴权；否则维持旧的无鉴权请求（兼容自建/历史行为）。
	apiKey := strings.TrimSpace(data.GetSettingConfig().FinCalApiKey)
	if apiKey != "" {
		req = req.SetHeader("Authorization", "Bearer "+apiKey)
	}
	resp, err := req.SetResult(&result).Get(apiURL)
	if err != nil || resp == nil {
		return false, false
	}
	if resp.StatusCode() == 401 || resp.StatusCode() == 403 {
		// 无 Key / Key 失效：此前静默当成"未知→交易日"，休市判断实际失效且用户无感。
		// 这里显式告警，提示去设置里填 FinCal API Key（只告警一次避免刷屏）。
		fincalAuthWarnOnce.Do(func() {
			logger.SugaredLogger.Warnf("fincalapi.com 美股休市检测返回 %d：该服务要求 API Key，请在设置中填写 FinCal API Key；未填写时休市判断不可用", resp.StatusCode())
		})
		return false, false
	}
	if resp.StatusCode() != 200 {
		return false, false
	}
	return result.IsHoliday, true
}
func MonitorFundPrices(a *App) {
	// 检查 A 股是否开市（基金交易时间与 A 股一致）
	if !isTradingTime(time.Now()) {
		logger.SugaredLogger.Debugf("当前 A 股未开市，跳过基金价格监控")
		return
	}

	logger.SugaredLogger.Debugf("A 股市场已开市，开始基金价格监控")

	dest := &[]data.FollowedFund{}
	db.Dao.Model(&data.FollowedFund{}).Find(dest)
	for _, follow := range *dest {
		_, err := fundapi.NewFundApi().CrawlFundBasic(follow.Code)
		if err != nil {
			logger.SugaredLogger.Errorf("获取基金基本信息失败，基金代码：%s，错误信息：%s", follow.Code, err.Error())
			continue
		}
		fundapi.NewFundApi().CrawlFundNetEstimatedUnit(follow.Code)
		fundapi.NewFundApi().CrawlFundNetUnitValue(follow.Code)
	}
}

// MonitorAiRecommendStockPrices 监控 AI 推荐股票的价格，当股价达到预警线时发送通知
func MonitorAiRecommendStockPrices(a *App) {
	isAStockOpen := isTradingTime(time.Now())
	isHKStockOpen := IsHKTradingTime(time.Now())
	isUSStockOpen := IsUSTradingTime(time.Now())

	if !isAStockOpen && !isHKStockOpen && !isUSStockOpen {
		logger.SugaredLogger.Debugf("当前所有市场均未开市，跳过 AI 推荐股票价格监控")
		return
	}

	var aiRecommendStocks []models.AiRecommendStocks
	db.Dao.Model(&models.AiRecommendStocks{}).Where("enable_alert = ?", true).Find(&aiRecommendStocks)

	if len(aiRecommendStocks) == 0 {
		return
	}

	stockCodes := make([]string, 0)
	stockCodeMap := make(map[string]*models.AiRecommendStocks)
	for i := range aiRecommendStocks {
		stock := &aiRecommendStocks[i]
		if stockapi.IsSoftDeletedFollowedStock(stock.StockCode) {
			continue
		}
		stopLossPrice, _ := convertor.ToFloat(stock.RecommendStopLossPrice)
		if stock.RecommendBuyPriceMin <= 0 && stock.RecommendStopProfitPriceMin <= 0 && stopLossPrice <= 0 {
			continue
		}
		stockCodes = append(stockCodes, tools.GetStockCode(stock.StockCode))
		stockCodeMap[tools.GetStockCode(stock.StockCode)] = stock
	}

	if len(stockCodes) == 0 {
		logger.SugaredLogger.Debugf("没有设置预警价格的 AI 推荐股票，跳过价格监控")
		return
	}

	stockData, err := stockapi.NewStockDataApi().GetStockCodeRealTimeData(stockCodes...)
	if err != nil || stockData == nil || len(*stockData) == 0 {
		logger.SugaredLogger.Errorf("获取 AI 推荐股票实时数据失败: %v", err)
		return
	}

	for _, stockInfo := range *stockData {
		aiStock, ok := stockCodeMap[tools.GetStockCode(stockInfo.Code)]
		if !ok {
			continue
		}

		currentPrice, _ := convertor.ToFloat(stockInfo.Price)
		if currentPrice <= 0 {
			continue
		}

		baseAlertKey := fmt.Sprintf("%s:%s", aiStock.StockCode, aiStock.DataTime.Format("20060102"))

		buyAlertKey := baseAlertKey + ":BUY"
		if aiStock.RecommendBuyPriceMin > 0 && currentPrice <= aiStock.RecommendBuyPriceMin {
			priceSinceLastBuyAlert := a.getPriceAtAlertReset(buyAlertKey)
			if priceSinceLastBuyAlert == 0 || priceSinceLastBuyAlert > aiStock.RecommendBuyPriceMin {
				title := fmt.Sprintf("【买入预警】%s", aiStock.StockName)
				content := fmt.Sprintf("## %s\n\n- **股票代码**: %s\n- **当前价格**: %.2f\n- **建议买入价**: %.2f - %.2f\n- **推荐时间**: %s",
					aiStock.StockName, aiStock.StockCode, currentPrice, aiStock.RecommendBuyPriceMin, aiStock.RecommendBuyPriceMax,
					aiStock.DataTime.Format("2006-01-02 15:04:05"))
				plainContent := fmt.Sprintf("%s(%s)\n当前价格: %.2f\n建议买入价: %.2f-%.2f",
					aiStock.StockName, aiStock.StockCode, currentPrice, aiStock.RecommendBuyPriceMin, aiStock.RecommendBuyPriceMax)
				if a.canSendAlert(buyAlertKey, 5*time.Minute) {
					go notify.NewAlertWindowsApi("go-stock价格预警", title, content, "").SendNotification()
					go notify.NewDingDingAPI().SendToDingDing(title, content)
					go notify.NewFeishuAPI().SendToFeishu(title, content)
					go runtime.EventsEmit(a.ctx, "newsPush", map[string]any{
						"time":    title,
						"isRed":   true,
						"source":  "go-stock",
						"content": plainContent,
					})
					a.updateAlertSentTime(buyAlertKey)
					a.updatePriceAtAlertReset(buyAlertKey, currentPrice)
				}
			} else {
				a.updatePriceAtAlertReset(buyAlertKey, currentPrice)
			}
		} else {
			priceSinceLastBuyAlert := a.getPriceAtAlertReset(buyAlertKey)
			if currentPrice > aiStock.RecommendBuyPriceMin && (priceSinceLastBuyAlert == 0 || currentPrice > priceSinceLastBuyAlert) {
				a.updatePriceAtAlertReset(buyAlertKey, currentPrice)
			}
		}

		profitAlertKey := baseAlertKey + ":PROFIT"
		if aiStock.RecommendStopProfitPriceMin > 0 && currentPrice >= aiStock.RecommendStopProfitPriceMin {
			priceSinceLastProfitAlert := a.getPriceAtAlertReset(profitAlertKey)
			if priceSinceLastProfitAlert == 0 || priceSinceLastProfitAlert < aiStock.RecommendStopProfitPriceMin {
				title := fmt.Sprintf("【止盈预警】%s", aiStock.StockName)
				content := fmt.Sprintf("## %s\n\n- **股票代码**: %s\n- **当前价格**: %.2f\n- **建议止盈价**: %.2f - %.2f\n- **推荐时间**: %s",
					aiStock.StockName, aiStock.StockCode, currentPrice, aiStock.RecommendStopProfitPriceMin, aiStock.RecommendStopProfitPriceMax,
					aiStock.DataTime.Format("2006-01-02 15:04:05"))
				plainContent := fmt.Sprintf("%s(%s)\n当前价格: %.2f\n建议止盈价: %.2f-%.2f",
					aiStock.StockName, aiStock.StockCode, currentPrice, aiStock.RecommendStopProfitPriceMin, aiStock.RecommendStopProfitPriceMax)
				if a.canSendAlert(profitAlertKey, 5*time.Minute) {
					go notify.NewAlertWindowsApi("go-stock价格预警", title, content, "").SendNotification()
					go notify.NewDingDingAPI().SendToDingDing(title, content)
					go notify.NewFeishuAPI().SendToFeishu(title, content)
					go runtime.EventsEmit(a.ctx, "newsPush", map[string]any{
						"time":    title,
						"isRed":   true,
						"source":  "go-stock",
						"content": plainContent,
					})
					a.updateAlertSentTime(profitAlertKey)
					a.updatePriceAtAlertReset(profitAlertKey, currentPrice)
				}
			} else {
				a.updatePriceAtAlertReset(profitAlertKey, currentPrice)
			}
		} else {
			priceSinceLastProfitAlert := a.getPriceAtAlertReset(profitAlertKey)
			if currentPrice < aiStock.RecommendStopProfitPriceMin && (priceSinceLastProfitAlert == 0 || currentPrice < priceSinceLastProfitAlert) {
				a.updatePriceAtAlertReset(profitAlertKey, currentPrice)
			}
		}

		stopLossAlertKey := baseAlertKey + ":LOSS"
		stopLossPrice, _ := convertor.ToFloat(aiStock.RecommendStopLossPrice)
		if stopLossPrice > 0 && currentPrice <= stopLossPrice {
			priceSinceLastLossAlert := a.getPriceAtAlertReset(stopLossAlertKey)
			if priceSinceLastLossAlert == 0 || priceSinceLastLossAlert > stopLossPrice {
				title := fmt.Sprintf("【止损预警】%s", aiStock.StockName)
				content := fmt.Sprintf("## %s\n\n- **股票代码**: %s\n- **当前价格**: %.2f\n- **建议止损价**: %s\n- **推荐时间**: %s",
					aiStock.StockName, aiStock.StockCode, currentPrice, aiStock.RecommendStopLossPrice,
					aiStock.DataTime.Format("2006-01-02 15:04:05"))
				plainContent := fmt.Sprintf("%s(%s)\n当前价格: %.2f\n建议止损价: %s",
					aiStock.StockName, aiStock.StockCode, currentPrice, aiStock.RecommendStopLossPrice)
				if a.canSendAlert(stopLossAlertKey, 5*time.Minute) {
					go notify.NewAlertWindowsApi("go-stock价格预警", title, content, "").SendNotification()
					go notify.NewDingDingAPI().SendToDingDing(title, content)
					go notify.NewFeishuAPI().SendToFeishu(title, content)
					go runtime.EventsEmit(a.ctx, "newsPush", map[string]any{
						"time":    title,
						"isRed":   true,
						"source":  "go-stock",
						"content": plainContent,
					})
					a.updateAlertSentTime(stopLossAlertKey)
					a.updatePriceAtAlertReset(stopLossAlertKey, currentPrice)
				}
			} else {
				a.updatePriceAtAlertReset(stopLossAlertKey, currentPrice)
			}
		} else {
			priceSinceLastLossAlert := a.getPriceAtAlertReset(stopLossAlertKey)
			if currentPrice > stopLossPrice && (priceSinceLastLossAlert == 0 || currentPrice > priceSinceLastLossAlert) {
				a.updatePriceAtAlertReset(stopLossAlertKey, currentPrice)
			}
		}
	}
}

// MonitorFollowedStockCostPrices 监控自选股的持仓成本价，当股价低于成本价时发送预警
func MonitorFollowedStockCostPrices(a *App) {
	isAStockOpen := isTradingTime(time.Now())
	isHKStockOpen := IsHKTradingTime(time.Now())
	isUSStockOpen := IsUSTradingTime(time.Now())

	if !isAStockOpen && !isHKStockOpen && !isUSStockOpen {
		logger.SugaredLogger.Debugf("当前所有市场均未开市，跳过自选股成本价监控")
		return
	}

	var followedStocks []data.FollowedStock
	db.Dao.Model(&data.FollowedStock{}).Where("cost_price > 0 AND is_del = 0").Find(&followedStocks)

	if len(followedStocks) == 0 {
		return
	}

	stockCodes := make([]string, 0)
	stockMap := make(map[string]*data.FollowedStock)
	for i := range followedStocks {
		stock := &followedStocks[i]
		stockCodes = append(stockCodes, tools.GetStockCode(stock.StockCode))
		stockMap[tools.GetStockCode(stock.StockCode)] = stock
	}

	stockData, err := stockapi.NewStockDataApi().GetStockCodeRealTimeData(stockCodes...)
	if err != nil || stockData == nil || len(*stockData) == 0 {
		logger.SugaredLogger.Errorf("获取自选股实时数据失败: %v", err)
		return
	}

	for _, stockInfo := range *stockData {
		followedStock, ok := stockMap[tools.GetStockCode(stockInfo.Code)]
		if !ok {
			continue
		}

		currentPrice, _ := convertor.ToFloat(stockInfo.Price)
		if currentPrice <= 0 {
			continue
		}

		costPrice := followedStock.CostPrice
		if costPrice <= 0 {
			continue
		}

		alertKey := fmt.Sprintf("COST:%s:%s", followedStock.StockCode, followedStock.Time.Format("20060102"))

		if currentPrice < costPrice {
			priceSinceLastAlert := a.getPriceAtAlertReset(alertKey)
			if priceSinceLastAlert == 0 || priceSinceLastAlert >= costPrice {
				dropPercent := ((costPrice - currentPrice) / costPrice) * 100
				title := fmt.Sprintf("【成本价预警】%s", followedStock.Name)
				content := fmt.Sprintf("## %s\n\n- **股票代码**: %s\n- **当前价格**: %.2f\n- **持仓成本价**: %.2f\n- **亏损比例**: %.2f%%\n- **关注时间**: %s",
					followedStock.Name, followedStock.StockCode, currentPrice, costPrice, dropPercent,
					followedStock.Time.Format("2006-01-02 15:04:05"))
				plainContent := fmt.Sprintf("%s(%s)\n当前价格: %.2f\n成本价: %.2f\n亏损: %.2f%%",
					followedStock.Name, followedStock.StockCode, currentPrice, costPrice, dropPercent)
				if a.canSendAlert(alertKey, 5*time.Minute) {
					go notify.NewAlertWindowsApi("go-stock价格预警", title, content, "").SendNotification()
					go notify.NewDingDingAPI().SendToDingDing(title, content)
					go notify.NewFeishuAPI().SendToFeishu(title, content)
					go runtime.EventsEmit(a.ctx, "newsPush", map[string]any{
						"time":    title,
						"isRed":   true,
						"source":  "go-stock",
						"content": plainContent,
					})
					a.updateAlertSentTime(alertKey)
					a.updatePriceAtAlertReset(alertKey, currentPrice)
				}
			} else {
				a.updatePriceAtAlertReset(alertKey, currentPrice)
			}
		} else {
			priceSinceLastAlert := a.getPriceAtAlertReset(alertKey)
			if currentPrice >= costPrice && (priceSinceLastAlert == 0 || currentPrice < priceSinceLastAlert) {
				a.updatePriceAtAlertReset(alertKey, currentPrice)
			}
		}
	}
}

func GetStockInfos(follows ...data.FollowedStock) *[]data.StockInfo {
	stockInfos := make([]data.StockInfo, 0)
	stockCodes := make([]string, 0)
	for _, follow := range follows {
		if strutil.HasPrefixAny(follow.StockCode, []string{"SZ", "SH", "sh", "sz"}) && (!isTradingTime(time.Now())) {
			continue
		}
		if strutil.HasPrefixAny(follow.StockCode, []string{"hk", "HK"}) && (!IsHKTradingTime(time.Now())) {
			continue
		}
		if strutil.HasPrefixAny(follow.StockCode, []string{"us", "US", "gb_"}) && (!IsUSTradingTime(time.Now())) {
			continue
		}
		stockCodes = append(stockCodes, follow.StockCode)
	}
	stockData, err := stockapi.NewStockDataApi().GetStockCodeRealTimeData(stockCodes...)
	if err != nil || stockData == nil {
		return &stockInfos
	}
	for _, info := range *stockData {
		v, ok := slice.FindBy(follows, func(idx int, follow data.FollowedStock) bool {
			if strutil.HasPrefixAny(follow.StockCode, []string{"US", "us"}) {
				return strings.ToLower(strings.Replace(follow.StockCode, "us", "gb_", 1)) == info.Code
			}

			return follow.StockCode == info.Code
		})
		if ok {
			addStockFollowData(v, &info)
			stockInfos = append(stockInfos, info)
		}
	}
	return &stockInfos
}
func getStockInfo(follow data.FollowedStock) *data.StockInfo {
	stockCode := follow.StockCode
	stockDatas, err := stockapi.NewStockDataApi().GetStockCodeRealTimeData(stockCode)
	if err != nil || stockDatas == nil || len(*stockDatas) == 0 {
		return &data.StockInfo{}
	}
	stockData := (*stockDatas)[0]
	addStockFollowData(follow, &stockData)
	return &stockData
}

func addStockFollowData(follow data.FollowedStock, stockData *data.StockInfo) {
	stockData.PrePrice = follow.Price //上次当前价格
	stockData.Sort = follow.Sort
	stockData.CostPrice = follow.CostPrice //成本价
	stockData.CostVolume = follow.Volume   //成本量
	stockData.AlarmChangePercent = follow.AlarmChangePercent
	stockData.AlarmPrice = follow.AlarmPrice
	stockData.Groups = follow.Groups

	//当前价格
	price, _ := convertor.ToFloat(stockData.Price)
	//当前价格为0 时 使用卖一价格作为当前价格
	if price == 0 {
		price, _ = convertor.ToFloat(stockData.A1P)
	}
	//当前价格依然为0 时 使用买一报价作为当前价格
	if price == 0 {
		price, _ = convertor.ToFloat(stockData.B1P)
	}

	//昨日收盘价
	preClosePrice, _ := convertor.ToFloat(stockData.PreClose)

	//当前价格依然为0 时 使用昨日收盘价为当前价格
	if price == 0 {
		price = preClosePrice
	}

	//今日最高价
	highPrice, _ := convertor.ToFloat(stockData.High)
	if highPrice == 0 {
		highPrice, _ = convertor.ToFloat(stockData.Open)
	}

	//今日最低价
	lowPrice, _ := convertor.ToFloat(stockData.Low)
	if lowPrice == 0 {
		lowPrice, _ = convertor.ToFloat(stockData.Open)
	}
	//开盘价
	//openPrice, _ := convertor.ToFloat(stockData.Open)

	if price > 0 && preClosePrice > 0 {
		stockData.ChangePrice = mathutil.RoundToFloat(price-preClosePrice, 2)
		stockData.ChangePercent = mathutil.RoundToFloat(mathutil.Div(price-preClosePrice, preClosePrice)*100, 3)
	}
	if highPrice > 0 && preClosePrice > 0 {
		stockData.HighRate = mathutil.RoundToFloat(mathutil.Div(highPrice-preClosePrice, preClosePrice)*100, 3)
	}
	if lowPrice > 0 && preClosePrice > 0 {
		stockData.LowRate = mathutil.RoundToFloat(mathutil.Div(lowPrice-preClosePrice, preClosePrice)*100, 3)
	}
	if follow.CostPrice > 0 && follow.Volume > 0 {
		if price > 0 {
			stockData.Profit = mathutil.RoundToFloat(mathutil.Div(price-follow.CostPrice, follow.CostPrice)*100, 3)
			stockData.ProfitAmount = mathutil.RoundToFloat((price-follow.CostPrice)*float64(follow.Volume), 2)
			stockData.ProfitAmountToday = mathutil.RoundToFloat((price-preClosePrice)*float64(follow.Volume), 2)
		} else {
			//未开盘时当前价格为昨日收盘价
			stockData.Profit = mathutil.RoundToFloat(mathutil.Div(preClosePrice-follow.CostPrice, follow.CostPrice)*100, 3)
			stockData.ProfitAmount = mathutil.RoundToFloat((preClosePrice-follow.CostPrice)*float64(follow.Volume), 2)
			// 未开盘时，今日盈亏为 0
			stockData.ProfitAmountToday = 0
		}

	}

	//logger.SugaredLogger.Debugf("stockData:%+v", stockData)
	if follow.Price != price && price > 0 {
		go db.Dao.Model(follow).Where("stock_code = ?", follow.StockCode).Updates(map[string]interface{}{
			"price": price,
		})
	}
}

func canonicalFollowStockCode(code string) string {
	code = strings.ToLower(strings.TrimSpace(code))
	if strings.HasPrefix(code, "us") {
		return "gb_" + code[2:]
	}
	return code
}

// StockRealtimeQuote 轻量实时行情：只带列表展示所需的最新价、昨收与当日涨跌幅。
type StockRealtimeQuote struct {
	Code          string  `json:"code"`
	Price         float64 `json:"price"`
	PreClose      float64 `json:"preClose"`
	ChangePercent float64 `json:"changePercent"`
}

//// checkChromeOnWindows 在 Windows 系统上检查谷歌浏览器是否安装
//func checkChromeOnWindows() bool {
//	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\chrome.exe`, registry.QUERY_VALUE)
//	if err != nil {
//		// 尝试在 WOW6432Node 中查找（适用于 64 位系统上的 32 位程序）
//		key, err = registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\App Paths\chrome.exe`, registry.QUERY_VALUE)
//		if err != nil {
//			return false
//		}
//		defer key.Close()
//	}
//	defer key.Close()
//	_, _, err = key.GetValue("Path", nil)
//	return err == nil
//}
//
//// checkEdgeOnWindows 在 Windows 系统上检查Edge浏览器是否安装，并返回安装路径
//func checkEdgeOnWindows() (string, bool) {
//	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\msedge.exe`, registry.QUERY_VALUE)
//	if err != nil {
//		// 尝试在 WOW6432Node 中查找（适用于 64 位系统上的 32 位程序）
//		key, err = registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\App Paths\msedge.exe`, registry.QUERY_VALUE)
//		if err != nil {
//			return "", false
//		}
//		defer key.Close()
//	}
//	defer key.Close()
//	path, _, err := key.GetStringValue("Path")
//	if err != nil {
//		return "", false
//	}
//	return path, true
//}

func GetImageBase(bytes []byte) string {
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(bytes)
}

func GenNotificationMsg(stockInfo *data.StockInfo) string {
	Price, err := convertor.ToFloat(stockInfo.Price)
	if err != nil {
		Price = 0
	}
	PreClose, err := convertor.ToFloat(stockInfo.PreClose)
	if err != nil {
		PreClose = 0
	}
	var RF float64
	if PreClose > 0 {
		RF = mathutil.RoundToFloat(((Price-PreClose)/PreClose)*100, 2)
	}

	return "[" + stockInfo.Name + "] " + stockInfo.Price + " " + convertor.ToString(RF) + "% " + stockInfo.Date + " " + stockInfo.Time
}

// msgType : 1 涨跌报警(5分钟);2 股价报警(30分钟) 3 成本价报警(30分钟) 4 止盈报警(5分钟) 5 止损报警(5分钟)
func getMsgTypeTTL(msgType int) int {
	switch msgType {
	case 1:
		return 60 * 5
	case 2:
		return 60 * 30
	case 3:
		return 60 * 30
	case 4:
		return 60 * 5
	case 5:
		return 60 * 5
	default:
		return 60 * 5
	}
}

func getMsgTypeName(msgType int) string {
	switch msgType {
	case 1:
		return "涨跌报警"
	case 2:
		return "股价报警"
	case 3:
		return "成本价报警"
	case 4:
		return "止盈报警"
	case 5:
		return "止损报警"
	default:
		return "未知类型"
	}
}

func onExit(a *App) {
	// 清理操作
	//logger.SugaredLogger.Infof("systray onExit")
	//systray.Quit()
	//runtime.Quit(a.ctx)
}

// shareUploadTryTimeout 单次分享上传超时：与广场请求一致，主地址无响应时尽快回退备用地址。
const shareUploadTryTimeout = 15 * time.Second

// shareUploadURLs 返回分析报告分享上传的候选地址（主地址优先，备用地址兜底）：
// 广场服务地址为固定配置（定制版不可修改），官网与广场服务同进程部署，/upload 挂在 /api 前缀下。
func shareUploadURLs() []string {
	base := strings.TrimSpace(data.GetSettingConfig().PromptPlazaApiBase)
	urls := make([]string, 0, 2)
	for _, b := range data.PromptPlazaApiBases(base) {
		urls = append(urls, strings.TrimSuffix(b, "/")+"/upload")
	}
	return urls
}

// postShareUpload 依次尝试主/备用广场地址上传分享内容，网络层失败时自动回退备用地址。
// 返回服务端响应文本；全部失败时返回最后一次错误。
func postShareUpload(form map[string]string) (string, error) {
	client := httpclient.CreateHTTPClientWithTimeout(shareUploadTryTimeout)
	var lastErr error
	for _, url := range shareUploadURLs() {
		resp, err := client.R().SetHeader("ua-x", "go-stock").SetFormData(form).Post(url)
		if err != nil {
			lastErr = err
			logger.SugaredLogger.Warnf("分享上传失败，尝试下一个地址：%s | err=%v", url, err)
			continue
		}
		return resp.String(), nil
	}
	return "", lastErr
}

// snippetForLog 返回用于日志打印的正文片段：截断到 maxSnippetRunes 个字符，换行转义为字面量 \n。
func snippetForLog(s string) string {
	const maxSnippetRunes = 200
	r := []rune(s)
	if len(r) > maxSnippetRunes {
		r = r[:maxSnippetRunes]
	}
	return strings.ReplaceAll(string(r), "\n", `\n`)
}

// sanitizeQuestionTitle 把用户提问清理为可作标题的单行文本：
// 剥离开头 Markdown 标题符 # 与强调符，换行/制表符折叠为空格，压缩连续空白，截断到 maxLen 字符。
func sanitizeQuestionTitle(s string) string {
	s = strings.TrimSpace(s)
	// 剥离开头的 Markdown 标题符号 #
	for strings.HasPrefix(s, "#") {
		s = strings.TrimSpace(strings.TrimPrefix(s, "#"))
	}
	// 剥离首尾强调/代码修饰符
	s = strings.Trim(s, "*`~_")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\t", " ")
	for strings.Contains(s, "  ") {
		s = strings.ReplaceAll(s, "  ", " ")
	}
	s = strings.TrimSpace(s)
	const maxLen = 60
	r := []rune(s)
	if len(r) <= maxLen {
		return s
	}
	return string(r[:maxLen]) + "…"
}

// ===== 币安 USDT-M 永续合约 =====

// 快讯抓取节流：市场快讯页每 10 秒刷新一次，若每次刷新都重新抓取三个数据源，
// 会形成约 54 次/分钟的网络请求与大量写库操作（去重 COUNT + 插入 + 标签 FirstOrCreate），
// 在 SQLite 单写者模型下直接拖慢页面自身查询。这里限制最短抓取间隔，
// 期间页面刷新只重新读库返回；抓取本身由后台 cron（app.go 中的新闻推送任务）继续保证。
const telegraphRefetchInterval = 60 * time.Second

var (
	telegraphRefetchMu   sync.Mutex
	telegraphRefetchTime time.Time
)

// telegraphShouldRefetch 判断距上次抓取是否已超过最小间隔，并记录本次抓取时间
func telegraphShouldRefetch() bool {
	telegraphRefetchMu.Lock()
	defer telegraphRefetchMu.Unlock()
	if !telegraphRefetchTime.IsZero() && time.Since(telegraphRefetchTime) < telegraphRefetchInterval {
		return false
	}
	telegraphRefetchTime = time.Now()
	return true
}

// summarySession 标识一次进行中的 SummaryStockNews 流式会话。
// 使用可比较的指针类型，便于会话结束时判断自己是否仍是当前会话，
// 避免误清后来新会话的取消句柄。
type summarySession struct {
	cancel context.CancelFunc
}

// agentRunSession 标识一次进行中的 AI Agent 流式会话（按 sessionId 隔离）。
// 使用可比较的指针类型，便于会话结束时判断自己是否仍是该 sessionId 的当前会话，
// 避免误清后来新会话的取消句柄。
type agentRunSession struct {
	cancel context.CancelFunc
}

type AiModelInfo struct {
	ModelName     string `json:"modelName"`
	MaxTokens     int    `json:"maxTokens"`     // 输出上限（max_tokens API 参数）
	ContextWindow int    `json:"contextWindow"` // 上下文窗口（输入+输出总容量）
	Source        string `json:"source"`
}

// recommendBacktestCatchUpHours 推荐回测启动补偿阈值：距上次回测超过该时长则开机补跑一次。
// 取 20 小时（<24 小时）既保证"每天至少执行一次"，又避免同一天多次启动重复执行。
const recommendBacktestCatchUpHours = 20

// ---------------- 每日复盘 / 盘前策略 ----------------

// ==================== 自定义知识库向量管理 ====================
//
// 以下方法委托给 agent.KnowledgeBaseApi，前端通过 Wails IPC 调用。
// 业务逻辑在 backend/agent/knowledge_base.go 与 knowledge_base_api.go 中实现。

// ============ 知识图谱 ============

// FilesystemSkillInfo 文件系统技能信息（从 SKILL.md 解析）
type FilesystemSkillInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	DirName     string `json:"dirName"`
	// Disabled 技能处于停用状态（SKILL.md 已重命名为 SKILL.md.disabled）：
	// 不出现在 Agent 可用技能列表中，无法被自动路由或显式选择，仅技能管理页面可见。
	Disabled bool `json:"disabled"`
}

// 文件系统技能的清单文件名。停用机制基于重命名：
// 启用态为 skillMdFileName；停用时重命名为 skillMdDisabledName，
// DeepAgents 技能扫描（glob */SKILL.md）与显式选择加载（读取 SKILL.md）均不会命中停用技能，
// 而 Agent 每次对话重建，因此停用/启用在下一次对话即实时生效。
const (
	skillMdFileName     = "SKILL.md"
	skillMdDisabledName = "SKILL.md.disabled"
)

// skillsDir 返回文件系统技能目录路径（与 agent.RootDir 保持一致）。
//
// 统一走 agent.RootDir：Windows/Linux 即程序所在目录（与旧行为一致，老用户零变化），
// macOS 双击 .app 时为应用支持目录，技能不再随 .app 覆盖安装被清除。
func skillsDir() string {
	return filepath.Join(agent.RootDir(), "skills")
}

// replaceFrontmatterDescription 替换 SKILL.md frontmatter 中的 description 字段。
// 采用行级处理而非 YAML 反序列化回写，保证 frontmatter 其他字段与文件正文的格式完全不被改动。
// 支持：单行值（含引号包裹）、块标量（| / |- / > / >- 及其后续缩进行）；无 frontmatter 时补建。
func replaceFrontmatterDescription(content, description, fallbackName string) (string, error) {
	newDescLine := "description: " + yamlDoubleQuote(description)

	// 统一按 \n 处理；原文件为 CRLF 时最终恢复，避免整文件换行符被改动
	usedCRLF := strings.Contains(content, "\r\n")
	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")

	// 无 frontmatter（首行不是 ---）：补建，name 取目录名
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		out := "---\nname: " + fallbackName + "\n" + newDescLine + "\n---\n\n" + normalized
		if usedCRLF {
			out = strings.ReplaceAll(out, "\n", "\r\n")
		}
		return out, nil
	}

	// 定位闭合 ---；未闭合视为无 frontmatter
	endIdx := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			endIdx = i
			break
		}
	}
	if endIdx == -1 {
		return "", errors.New("SKILL.md frontmatter 未闭合（缺少结束 ---）")
	}

	// 在 frontmatter 内定位 description 行（顶层键，无缩进）
	descIdx := -1
	for i := 1; i < endIdx; i++ {
		if strings.HasPrefix(lines[i], "description:") {
			descIdx = i
			break
		}
	}

	if descIdx >= 0 {
		// 块标量值（| / |- / > / >- 等）：连同后续缩进行一并移除
		indicator := strings.TrimSpace(strings.TrimPrefix(lines[descIdx], "description:"))
		if indicator == "|" || indicator == "|-" || indicator == "|+" ||
			indicator == ">" || indicator == ">-" || indicator == ">+" {
			last := descIdx
			for i := descIdx + 1; i < endIdx; i++ {
				if lines[i] == "" || strings.HasPrefix(lines[i], " ") || strings.HasPrefix(lines[i], "\t") {
					last = i
				} else {
					break
				}
			}
			lines = append(lines[:descIdx], append([]string{newDescLine}, lines[last+1:]...)...)
		} else {
			lines[descIdx] = newDescLine
		}
	} else {
		// 无 description 字段：插入到 name 行之后，否则插到 frontmatter 首行
		insertAt := 1
		for i := 1; i < endIdx; i++ {
			if strings.HasPrefix(lines[i], "name:") {
				insertAt = i + 1
				break
			}
		}
		lines = append(lines[:insertAt], append([]string{newDescLine}, lines[insertAt:]...)...)
	}

	out := strings.Join(lines, "\n")
	if usedCRLF {
		out = strings.ReplaceAll(out, "\n", "\r\n")
	}
	return out, nil
}

// yamlDoubleQuote 将字符串编码为 YAML 双引号标量（转义反斜杠、双引号与控制字符），
// 使描述中任意字符（含冒号、# 号、换行）都无需担心破坏 frontmatter 结构。
func yamlDoubleQuote(s string) string {
	return "\"" + strings.NewReplacer(
		`\`, `\\`,
		`"`, `\"`,
		"\n", `\n`,
		"\r", `\r`,
		"\t", `\t`,
	).Replace(s) + "\""
}

// SkillFileInfo 技能目录中的文件信息
type SkillFileInfo struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	IsDir   bool   `json:"isDir"`
	Size    int64  `json:"size"`
	ModTime string `json:"modTime"`
}

// parseSkillFrontmatter 从 SKILL.md 内容中解析 frontmatter 元数据
func parseSkillFrontmatter(content string) FilesystemSkillInfo {
	info := FilesystemSkillInfo{}
	const delimiter = "---"
	content = strings.TrimSpace(content)
	if !strings.HasPrefix(content, delimiter) {
		return info
	}
	rest := content[len(delimiter):]
	endIdx := strings.Index(rest, "\n"+delimiter)
	if endIdx == -1 {
		return info
	}
	frontmatter := strings.TrimSpace(rest[:endIdx])

	// 解析 YAML frontmatter
	var fm struct {
		Name        string `yaml:"name"`
		Description string `yaml:"description"`
	}
	if err := yaml.Unmarshal([]byte(frontmatter), &fm); err == nil {
		info.Name = fm.Name
		info.Description = fm.Description
	}
	return info
}

// buildSkillContext 读取多个文件系统技能（逗号分隔目录名，支持多选），
// 合并构建系统提示词与用户消息激活块。单个技能读取失败时记录警告并跳过，不影响其他技能加载。
//
// 激活设计（提高技能实际生效成功率，尤其 DeepAgents 模式）：
//   - 系统提示词返回值：技能全文 + 激活纪律（强制主 Agent 应用方法论并在委派时传播技能要求）
//   - 问题块返回值：随用户消息提交。用户消息是唯一能经 task 委派描述传播到子 Agent 的通道
//     （子 Agent 不继承系统提示词），激活要求必须随问题文本下发才能触达子 Agent。
func buildSkillContext(dirNames string) (sysPrompt string, questionBlock string) {
	var sb strings.Builder
	var skillNames []string
	loaded := 0
	for _, name := range strings.Split(dirNames, ",") {
		name = sanitizeSkillDirName(name)
		if name == "" {
			continue
		}
		section, skillName, ok := buildSingleSkillSection(name)
		if !ok {
			logger.SugaredLogger.Warnf("技能 %s 加载失败（SKILL.md 读取失败或为空），已跳过", name)
			continue
		}
		if loaded == 0 {
			sb.WriteString("## 你具备以下专业技能：\n")
		}
		sb.WriteString(section)
		if skillName == "" {
			skillName = name
		}
		skillNames = append(skillNames, skillName)
		loaded++
	}
	if loaded == 0 {
		return "", ""
	}
	sb.WriteString(buildSkillDiscipline(skillNames))
	return sb.String(), buildSkillQuestionBlock(skillNames)
}

// buildSkillDiscipline 生成注入系统提示词的技能激活纪律。
// 技能全文注入系统提示词只代表主 Agent"具备"该知识，模型仍可能用通用泛泛分析替代；
// 纪律将"应用方法论"与"委派传播"变为强制要求。措辞对 Agent 模式自适应：
// 委派条款仅在环境提供 task 委派能力（DeepAgents）时被模型采用，React/PlanExecute 无 task 工具时自动忽略。
func buildSkillDiscipline(skillNames []string) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("\n## 技能激活纪律（用户显式选择，必须遵守）\n用户在本次会话中显式选择了技能：%s。技能内容不是参考资料，而是本次分析的强制执行标准：\n\n", strings.Join(skillNames, "、")))
	sb.WriteString("1. 【立即应用】从第一条分析开始就必须使用上述技能的方法论、术语体系和输出框架，禁止用通用泛泛分析替代。\n")
	sb.WriteString("2. 【委派传播】若你具备 task 委派能力（DeepAgents 模式），委派任何子任务时，description 必须原样包含所需技能名称，并明确要求子 Agent 先调用 skill 工具加载该技能、严格按其方法论执行。禁止委派不带技能要求的分析任务。\n")
	sb.WriteString("3. 【输出自查】最终输出前自查：结论是否呈现技能方法论的特征步骤（该技能定义的分析框架、清单、评级体系等）。若未体现，必须重新按技能流程执行后再输出。\n")
	return sb.String()
}

// buildSkillQuestionBlock 生成注入用户消息（问题文本前）的技能激活块。
// 用户消息会随 task 委派描述被主 Agent 提炼传播给子 Agent，是触达子 Agent 的关键通道；
// 块中技能名称必须与 skill 工具 <name> 参数一致（均取自 SKILL.md frontmatter name）。
func buildSkillQuestionBlock(skillNames []string) string {
	var sb strings.Builder
	sb.WriteString("<selected_skills>\n")
	sb.WriteString("用户已显式选择以下技能，本次分析必须使用（不是可选参考）：\n")
	for i, name := range skillNames {
		sb.WriteString(fmt.Sprintf("%d. %s\n", i+1, name))
	}
	sb.WriteString("\n执行纪律：\n")
	sb.WriteString("- 全程严格遵循技能的方法论与输出格式，最终结论必须体现技能的分析框架\n")
	sb.WriteString("- 若委派子任务（task 工具可用时），任务描述必须原样包含技能名称，并要求子 Agent 先调用 skill 工具加载该技能后再执行\n")
	sb.WriteString("</selected_skills>\n\n")
	return sb.String()
}

// buildSingleSkillSection 读取单个技能的 SKILL.md，剥离 frontmatter 后返回该技能的提示词片段与 frontmatter 名称。
// 与技能管理页面（ListFilesystemSkills）数据源一致，确保 / 斜杠指令选择的就是用户在技能管理中看到的技能。
// 名称用于激活纪律与 skill 工具参数匹配（skill 工具按 frontmatter name 精确匹配）。
func buildSingleSkillSection(dirName string) (section string, skillName string, ok bool) {
	skillMdPath := filepath.Join(skillsDir(), dirName, "SKILL.md")
	data, err := os.ReadFile(skillMdPath)
	if err != nil {
		return "", "", false
	}
	content := strings.TrimSpace(string(data))
	if content == "" {
		return "", "", false
	}
	info := parseSkillFrontmatter(content)
	// 剥离 frontmatter（--- ... ---），取正文指令
	const delimiter = "---"
	if strings.HasPrefix(content, delimiter) {
		rest := content[len(delimiter):]
		endIdx := strings.Index(rest, "\n"+delimiter)
		if endIdx != -1 {
			body := strings.TrimSpace(rest[endIdx+len(delimiter)+2:])
			var sb strings.Builder
			if info.Name != "" {
				sb.WriteString(fmt.Sprintf("\n### %s\n", info.Name))
			}
			if info.Description != "" {
				sb.WriteString(info.Description + "\n")
			}
			if body != "" {
				sb.WriteString(body + "\n")
			}
			return sb.String(), info.Name, true
		}
	}
	// 无 frontmatter 时直接返回内容
	return content, info.Name, true
}

// sanitizeSkillDirName 清理技能目录名，只保留安全字符
func sanitizeSkillDirName(name string) string {
	name = strings.TrimSpace(name)
	name = strings.ReplaceAll(name, "..", "")
	name = strings.ReplaceAll(name, "/", "")
	name = strings.ReplaceAll(name, "\\", "")
	name = strings.ReplaceAll(name, ":", "")
	name = strings.ReplaceAll(name, ";", "")
	name = strings.ReplaceAll(name, "|", "")
	name = strings.ReplaceAll(name, "?", "")
	name = strings.ReplaceAll(name, "*", "")
	name = strings.ReplaceAll(name, "\"", "")
	name = strings.ReplaceAll(name, "<", "")
	name = strings.ReplaceAll(name, ">", "")
	return strings.TrimSpace(name)
}
