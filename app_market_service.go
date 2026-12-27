package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"github.com/duke-git/lancet/v2/slice"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"go-stock/backend/data"
	emapi "go-stock/backend/data/eastmoney"
	futures "go-stock/backend/data/futures"
	httpclient "go-stock/backend/data/httpclient"
	klineapi "go-stock/backend/data/kline"
	llmapi "go-stock/backend/data/llm"
	newsapi "go-stock/backend/data/news"
	signalapi "go-stock/backend/data/signal"
	stockapi "go-stock/backend/data/stock"
	toolsapi "go-stock/backend/data/tools"
	"go-stock/backend/db"
	"go-stock/backend/logger"
	"go-stock/backend/models"
	"strings"
	"time"
)

// MarketService 市场域：大盘指数、板块与行业、资金流、资讯与政策、市场统计与总结、加密合约行情。
//
// 拆分自 app.go：方法体逐字保留，仅把接收者 a 换成 s、把 s.app.X 换成 s.app.X，
// 通过 App 嵌入对外暴露同一套方法名，Wails 绑定与前端调用路径不变。
type MarketService struct {
	app *App
}

func (s *MarketService) syncNews() {
	defer PanicHandler()
	client := httpclient.SharedHTTPClient
	url := fmt.Sprintf("http://go-stock.sparkmemory.top:16666/FinancialNews/json?since=%d", time.Now().Add(-24*time.Hour).Unix())
	//logger.SugaredLogger.Infof("syncNews:%s", url)
	resp, err := client.R().SetDoNotParseResponse(true).Get(url)
	body := resp.RawBody()
	defer body.Close()
	if err != nil {
		logger.SugaredLogger.Errorf("syncNews error:%s", err.Error())
	}
	scanner := bufio.NewScanner(body)
	for scanner.Scan() {
		//line := scanner.Text()
		//logger.SugaredLogger.Infof("Received data: %s", line)
		news := &models.NtfyNews{}
		err := json.Unmarshal(scanner.Bytes(), news)
		if err != nil {
			return
		}
		dataTime := time.UnixMilli(int64(news.Time * 1000))

		if slice.ContainAny(news.Tags, []string{"外媒资讯", "财联社电报", "新浪财经", "外媒简讯", "外媒"}) {
			isRed := false
			if slice.Contain(news.Tags, "rotating_light") {
				isRed = true
			}
			telegraph := &models.Telegraph{
				Title:           news.Title,
				Content:         news.Message,
				DataTime:        &dataTime,
				IsRed:           isRed,
				Time:            dataTime.Format("15:04:05"),
				Source:          GetSource(news.Tags),
				SentimentResult: signalapi.AnalyzeSentiment(news.Message).Description,
			}
			cnt := int64(0)
			if telegraph.Title == "" {
				db.Dao.Model(telegraph).Where("content=?", telegraph.Content).Count(&cnt)
			} else {
				db.Dao.Model(telegraph).Where("title=?", telegraph.Title).Count(&cnt)
			}
			if cnt == 0 {
				db.Dao.Model(telegraph).Create(&telegraph)
				//计算时间差如果<5分钟则推送
				if time.Now().Sub(dataTime) < 5*time.Minute {
					s.app.NewsPush(&[]models.Telegraph{*telegraph})
				}
				tags := slice.Filter(news.Tags, func(index int, item string) bool {
					return !(item == "rotating_light" || item == "loudspeaker")
				})
				for _, subject := range tags {
					tag := &models.Tags{
						Name: subject,
						Type: "subject",
					}
					db.Dao.Model(tag).Where("name=? and type=?", subject, "subject").FirstOrCreate(&tag)
					db.Dao.Model(models.TelegraphTags{}).Where("telegraph_id=? and tag_id=?", telegraph.ID, tag.ID).FirstOrCreate(&models.TelegraphTags{
						TelegraphId: telegraph.ID,
						TagId:       tag.ID,
					})
				}
			}
		}
	}
}

// GetBinanceFuturesSymbols 获取全部币安 USDT-M 永续合约基础信息（品种列表）。
func (s *MarketService) GetBinanceFuturesSymbols() []data.BinanceSymbolInfo {
	return futures.BinanceSymbolList()
}

// GetBinanceFuturesTicker 获取永续合约 24h 行情；symbols 为英文逗号分隔的合约标识，为空时返回全部。
func (s *MarketService) GetBinanceFuturesTicker(symbols string) []data.BinanceTicker24h {
	api := futures.NewBinanceFuturesApi()
	list := strings.TrimSpace(symbols)
	if list == "" {
		return api.GetAllTickers()
	}
	out := make([]data.BinanceTicker24h, 0)
	for _, s := range strings.Split(list, ",") {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if t := api.GetTicker24h(s); t != nil {
			out = append(out, *t)
		}
	}
	return out
}

// GetBinanceFuturesPremium 获取全部合约的标记价与当期资金费率（榜单排序用）。
func (s *MarketService) GetBinanceFuturesPremium() []data.BinancePremiumIndex {
	return futures.NewBinanceFuturesApi().GetAllPremiumIndex()
}

// GetBinanceFuturesDerivatives 获取单个合约的永续衍生指标（资金费率/未平仓量/多空比 + 历史序列）。
func (s *MarketService) GetBinanceFuturesDerivatives(symbol, period string, limit int) *data.BinanceDerivativesBundle {
	return futures.NewBinanceFuturesApi().GetDerivatives(symbol, period, limit)
}

// GetBinanceFundingRateHistory 获取资金费率历史。
func (s *MarketService) GetBinanceFundingRateHistory(symbol string, limit int) []data.BinanceFundingRate {
	return futures.NewBinanceFuturesApi().GetFundingRateHistory(symbol, limit)
}

// GetBinanceOpenInterestHist 获取未平仓量历史序列。
func (s *MarketService) GetBinanceOpenInterestHist(symbol, period string, limit int) []data.BinanceOpenInterestHist {
	return futures.NewBinanceFuturesApi().GetOpenInterestHist(symbol, period, limit)
}

// GetBinanceLongShortRatio 获取多空比历史；ratioType 取 global（全局账户比）/ topPosition（大户持仓比）/ taker（主动买卖比）。
func (s *MarketService) GetBinanceLongShortRatio(symbol, period, ratioType string, limit int) []data.BinanceLongShortRatio {
	api := futures.NewBinanceFuturesApi()
	switch ratioType {
	case "topPosition", "top":
		return api.GetTopLongShortPositionRatio(symbol, period, limit)
	case "taker":
		return api.GetTakerLongShortRatio(symbol, period, limit)
	default:
		return api.GetLongShortAccountRatio(symbol, period, limit)
	}
}

// GetExchangeAnnouncements 获取交易所公告资讯（币安 CMS + OKX v5 公告聚合）。
// source: all/binance/okx；catalog: 币安为分类ID（如 48 新币上线），OKX 为 annType（如 announcements-new-listings），空为全部；page 从 1 开始。
func (s *MarketService) GetExchangeAnnouncements(source, catalog string, page int) []data.ExchangeAnnouncement {
	return futures.FetchExchangeAnnouncements(source, catalog, page)
}

// GetBitgetFuturesSymbols 获取全部 Bitget 美股永续合约基础信息（已过滤为非股票 RWA 之外的品种）。
func (s *MarketService) GetBitgetFuturesSymbols() []data.BitgetSymbolInfo {
	return futures.BitgetSymbolList()
}

// GetBitgetFuturesTicker 获取美股永续合约 24h 行情；symbols 为英文逗号分隔的合约标识，为空时返回全部。
func (s *MarketService) GetBitgetFuturesTicker(symbols string) []data.BitgetTicker {
	api := futures.NewBitgetFuturesApi()
	list := strings.TrimSpace(symbols)
	if list == "" {
		return api.GetAllTickers()
	}
	out := make([]data.BitgetTicker, 0)
	for _, s := range strings.Split(list, ",") {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if t := api.GetTicker(s); t != nil {
			out = append(out, *t)
		}
	}
	return out
}

// GetBitgetFuturesDerivatives 获取单个美股永续合约的衍生指标（资金费率/标记价基差/当前未平仓量）。
// 注意：Bitget 美股永续不提供多空持仓比，且无 OI 历史端点，故只有当前值。
func (s *MarketService) GetBitgetFuturesDerivatives(symbol string) *data.BitgetDerivativesBundle {
	return futures.NewBitgetFuturesApi().GetDerivatives(symbol)
}

// GetBitgetFundingRateHistory 获取美股永续合约资金费率历史（按时间升序）。
func (s *MarketService) GetBitgetFundingRateHistory(symbol string, limit int) []data.BitgetFundingRate {
	return futures.NewBitgetFuturesApi().GetFundingRateHistory(symbol, limit)
}

// GetOKXDerivatives 获取 OKX 合约的资金费率历史与持仓量历史。
func (s *MarketService) GetOKXDerivatives(symbol, period string, limit int) *futures.OKXDerivativesBundle {
	return futures.GetOKXDerivatives(symbol, period, limit)
}

// GetFuturesPositionTrend 获取股指期货（IF/IH/IC/IM）前20会员多空单持仓趋势，
// 用于与大盘指数K线走势对照分析。variety 支持 IF/if/IF主力/沪深300 等写法；
// contract 为空时自动定位主力合约；days 为最近交易日数量（默认 60，上限 500）。
// 主源为东方财富数据中心（含现货指数收盘价与基差），失败自动降级中金所官网 CSV。
func (s *MarketService) GetFuturesPositionTrend(variety string, contract string, days int) *data.FuturesPositionResp {
	return stockapi.NewFuturesPositionApi().GetFuturesPositionTrend(variety, contract, days)
}

// GetFuturesMemberRank 获取股指期货某交易日前20会员持仓明细龙虎榜（中金所官网）。
// variety 支持 IF/IH/IC/IM；tradeDate 格式 YYYY-MM-DD，为空取最近一个交易日。
func (s *MarketService) GetFuturesMemberRank(variety string, tradeDate string) []data.FuturesMemberRank {
	return stockapi.NewFuturesPositionApi().GetFuturesMemberRank(variety, tradeDate)
}

func (s *MarketService) GetTelegraphList(source string) *[]*models.Telegraph {
	telegraphs := newsapi.NewMarketNewsApi().GetTelegraphList(source)
	return telegraphs
}

func (s *MarketService) ReFleshTelegraphList(source string) *[]*models.Telegraph {
	if telegraphShouldRefetch() {
		go newsapi.NewMarketNewsApi().TelegraphList(30)
		go newsapi.NewMarketNewsApi().GetSinaNews(30)
		go newsapi.NewMarketNewsApi().TradingViewNews()
		go newsapi.NewMarketNewsApi().GetGelonghuiNews()
	}
	telegraphs := newsapi.NewMarketNewsApi().GetTelegraphList(source)
	return telegraphs
}

func (s *MarketService) GlobalStockIndexes() map[string]any {
	return newsapi.NewMarketNewsApi().GlobalStockIndexes(30)
}

// GetGovDepartments 获取国务院各部门网站列表（来自中国政府网部门网站列表页）
func (s *MarketService) GetGovDepartments() *[]newsapi.GovDepartment {
	return newsapi.NewPolicyNewsApi().GetGovDepartments()
}

// GetPolicyNews 获取指定部门发布的最新政策新闻
func (s *MarketService) GetPolicyNews(department string, limit int) *[]newsapi.PolicyNewsItem {
	return newsapi.NewPolicyNewsApi().GetPolicyNews(department, limit)
}

// GetKeyDeptPolicyNews 聚合重点部门最新政策新闻
func (s *MarketService) GetKeyDeptPolicyNews(limit int) *[]newsapi.PolicyNewsItem {
	return newsapi.NewPolicyNewsApi().GetKeyDeptPolicyNews(limit)
}

// GetAllDeptPolicyNews 聚合全部部门最新政策新闻（默认视图）
func (s *MarketService) GetAllDeptPolicyNews(limit int) *[]newsapi.PolicyNewsItem {
	return newsapi.NewPolicyNewsApi().GetAllDeptPolicyNews(limit)
}

// GetStoredPolicyNews 从数据库读取已持久化的政策新闻（department/keyword 可空，日期倒序分页）
func (s *MarketService) GetStoredPolicyNews(department, keyword string, page, pageSize int) *[]newsapi.PolicyNewsItem {
	return newsapi.NewPolicyNewsApi().GetStoredPolicyNews(department, keyword, page, pageSize)
}

// GetKeyDepartments 获取重点部门列表（用户自定义优先，未自定义时返回默认列表）
func (s *MarketService) GetKeyDepartments() *[]string {
	return newsapi.NewPolicyNewsApi().GetKeyDepartments()
}

// SaveKeyDepartments 保存用户自定义重点部门列表（空列表=恢复默认）
func (s *MarketService) SaveKeyDepartments(departments []string) string {
	return newsapi.NewPolicyNewsApi().SaveKeyDepartments(departments)
}

// GlobalStockIndexesReadable 将全球指数 JSON 转为 AI 易读 Markdown 文本。
func (s *MarketService) GlobalStockIndexesReadable() string {
	return newsapi.NewMarketNewsApi().GlobalStockIndexesReadable(30)
}

func (s *MarketService) SummaryStockNews(question string, aiConfigId int, sysPromptId *int, enableTools bool, think bool, eventName string, historyJSON string, imagesJSON string) {
	// 允许前端自定义事件名，避免不同页面之间的事件冲突
	if strings.TrimSpace(eventName) == "" {
		eventName = "summaryStockNews"
	}

	ctx, cancel := context.WithCancel(s.app.ctx)

	// 保存当前会话（按 eventName 隔离），用于前端中断；同一入口的新会话开始时取消旧会话
	session := &summarySession{cancel: cancel}
	s.app.summaryMu.Lock()
	if prev := s.app.summarySessions[eventName]; prev != nil {
		prev.cancel()
	}
	s.app.summarySessions[eventName] = session
	s.app.summaryMu.Unlock()
	// 仅当自己仍是该事件名的当前会话时才清空，防止误清新会话的取消句柄
	clearSession := func() {
		s.app.summaryMu.Lock()
		if s.app.summarySessions[eventName] == session {
			delete(s.app.summarySessions, eventName)
		}
		s.app.summaryMu.Unlock()
	}

	// 解析对话历史（AI 助手记忆）：空字符串或解析失败则无历史
	// 注意：历史消息中的图片不重发（base64 体积大，多轮重发会迅速撑爆请求体），
	// 仅当前提问携带的图片（imagesJSON）会作为 image_url 内容块发送。
	var history []map[string]interface{}
	if strings.TrimSpace(historyJSON) != "" {
		var list []models.AiAssistantMessage
		if err := json.Unmarshal([]byte(historyJSON), &list); err == nil && len(list) > 0 {
			history = make([]map[string]interface{}, 0, len(list))
			for _, m := range list {
				item := map[string]interface{}{"role": m.Role, "content": m.Content}
				if m.Role == "assistant" && m.Reasoning != "" {
					item["reasoning_content"] = m.Reasoning
				}
				history = append(history, item)
			}
		}
	}

	// 解析当前提问携带的图片（base64 data URL 或 http(s) 图片链接，仅视觉模型生效）
	var images []string
	if strings.TrimSpace(imagesJSON) != "" {
		_ = json.Unmarshal([]byte(imagesJSON), &images)
	}

	aiClient := llmapi.NewDeepSeekOpenAi(ctx, aiConfigId)
	var msgs <-chan map[string]any
	if enableTools {
		// 临时屏蔽响应较慢的工具（见 data.tempDisabledToolNames），避免拖长 AI 总结等待时间
		msgs = aiClient.NewSummaryStockNewsStreamWithTools(question, sysPromptId, toolsapi.FilterTempDisabledTools(s.app.getAiTools()), think, history, images)
	} else {
		msgs = aiClient.NewSummaryStockNewsStream(question, sysPromptId, think, history, images)
	}

	// 无输出看门狗：数据抓取、工具调用或流式输出长时间没有任何消息时强制结束，
	// 保证前端一定能收到结束事件，避免界面一直停留在“AI分析中”
	requestTimeout := time.Duration(aiClient.GetTimeout()) * time.Second
	if requestTimeout <= 0 {
		requestTimeout = 300 * time.Second
	}
	stallTimeout := requestTimeout + 120*time.Second
	timer := time.NewTimer(stallTimeout)
	defer timer.Stop()

	// 流式增量合并：模型每秒可能推送数十个 token，逐条 EventsEmit 会产生大量 IPC 调用，
	// 前端每收到一条消息就要把整篇 markdown 重新解析一次。这里把连续同字段的增量合并，
	// 每 streamFlushInterval 统一发送一次，内容顺序与逐条发送时完全一致。
	const streamFlushInterval = 100 * time.Millisecond

	// streamDelta 判断消息是否为可合并的纯文本增量，是则返回字段名与增量文本
	streamDelta := func(msg any) (string, string, bool) {
		m, ok := msg.(map[string]any)
		if !ok {
			return "", "", false
		}
		if code, ok := m["code"].(int); !ok || code != 1 {
			return "", "", false
		}
		if extra, _ := m["extraContent"].(string); extra != "" {
			return "", "", false
		}
		field, text := "", ""
		if c, _ := m["content"].(string); c != "" {
			field, text = "content", c
		}
		if r, _ := m["reasoning_content"].(string); r != "" {
			if field != "" {
				return "", "", false // 同时携带两种内容，不合并，按原样发送
			}
			field, text = "reasoning_content", r
		}
		if field == "" {
			return "", "", false
		}
		return field, text, true
	}

	flushTimer := time.NewTimer(streamFlushInterval)
	if !flushTimer.Stop() {
		<-flushTimer.C
	}
	defer flushTimer.Stop()
	flushTimerRunning := false
	startFlushTimer := func() {
		if flushTimerRunning {
			return
		}
		flushTimer.Reset(streamFlushInterval)
		flushTimerRunning = true
	}
	stopFlushTimer := func() {
		if !flushTimerRunning {
			return
		}
		if !flushTimer.Stop() {
			select {
			case <-flushTimer.C:
			default:
			}
		}
		flushTimerRunning = false
	}

	var (
		pendingMsg   map[string]any
		pendingField string
		pendingText  strings.Builder
	)
	// flushStream 把缓冲区里已合并的增量发给前端；无缓冲内容时不做任何事
	flushStream := func() {
		stopFlushTimer()
		if pendingMsg == nil {
			return
		}
		pendingMsg[pendingField] = pendingText.String()
		runtime.EventsEmit(s.app.ctx, eventName, pendingMsg)
		pendingMsg = nil
		pendingField = ""
		pendingText.Reset()
	}

	for {
		select {
		case msg, ok := <-msgs:
			// 当前会话已被新的请求或手动中断取代：丢弃残余消息（避免污染新会话的输出），
			// 发送 CANCELLED 而非 DONE，避免前端把刚开始的新分析误标为“分析完成”
			if ctx.Err() != nil {
				if ok {
					go func() {
						for range msgs {
						}
					}()
				}
				clearSession()
				runtime.EventsEmit(s.app.ctx, eventName, "CANCELLED")
				return
			}
			if !ok {
				// 流正常结束：先把缓冲区里剩余的内容发出，再通知结束
				flushStream()
				clearSession()
				runtime.EventsEmit(s.app.ctx, eventName, "DONE")
				return
			}
			timer.Reset(stallTimeout)
			if field, text, isDelta := streamDelta(msg); isDelta {
				if field != pendingField {
					flushStream()
					pendingField = field
				}
				pendingMsg = msg
				pendingText.WriteString(text)
				startFlushTimer()
			} else {
				// 非增量消息（工具调用日志、错误等）：先落地缓冲区，保证前端拼接顺序不变
				flushStream()
				runtime.EventsEmit(s.app.ctx, eventName, msg)
			}
		case <-flushTimer.C:
			flushTimerRunning = false
			flushStream()
		case <-timer.C:
			// 长时间无输出，强制结束，防止前端永远停在“AI分析中”
			logger.SugaredLogger.Errorf("SummaryStockNews no message for %s, force finishing", stallTimeout)
			flushStream()
			cancel()
			go func() {
				for range msgs {
				}
			}()
			runtime.EventsEmit(s.app.ctx, eventName, map[string]any{
				"code":     0,
				"question": question,
				"content":  "\n\n---\n**AI 分析超时或长时间无响应，已强制结束。**请重试，或检查网络/代理/模型服务配置。",
			})
			clearSession()
			runtime.EventsEmit(s.app.ctx, eventName, "DONE")
			return
		case <-ctx.Done():
			// 被新请求或前端手动中断取代，静默结束
			go func() {
				for range msgs {
				}
			}()
			clearSession()
			runtime.EventsEmit(s.app.ctx, eventName, "CANCELLED")
			return
		}
	}
}

func (s *MarketService) GetIndustryRank(sort string, cnt int) []any {
	res := newsapi.NewMarketNewsApi().GetIndustryRank(sort, cnt)
	return res["data"].([]any)
}

func (s *MarketService) GetIndustryMoneyRankSina(fenlei, sort string) []map[string]any {
	res := newsapi.NewMarketNewsApi().GetIndustryMoneyRankSina(fenlei, sort)
	return res
}

func (s *MarketService) GetMoneyRankSina(sort string) []map[string]any {
	res := newsapi.NewMarketNewsApi().GetMoneyRankSina(sort)
	return res
}

func (s *MarketService) GetStockMoneyTrendByDay(stockCode string, days int) []map[string]any {
	res := newsapi.NewMarketNewsApi().GetStockMoneyTrendByDay(stockCode, days)
	slice.Reverse(res)
	return res
}

// AbortSummaryStockNews 取消全部正在进行的 SummaryStockNews 流式回答，保持"全停"语义
func (s *MarketService) AbortSummaryStockNews() {
	s.app.summaryMu.Lock()
	defer s.app.summaryMu.Unlock()
	for name, session := range s.app.summarySessions {
		session.cancel()
		delete(s.app.summarySessions, name)
	}
}

// AbortSummaryStockNewsByEvent 仅取消指定事件名（页面入口）正在进行的总结会话，
// 多入口并行时互不影响（如市场总结的中断按钮不影响悬浮助手的回答）。
func (s *MarketService) AbortSummaryStockNewsByEvent(eventName string) {
	if strings.TrimSpace(eventName) == "" {
		eventName = "summaryStockNews"
	}
	s.app.summaryMu.Lock()
	defer s.app.summaryMu.Unlock()
	if session := s.app.summarySessions[eventName]; session != nil {
		session.cancel()
		delete(s.app.summarySessions, eventName)
	}
}

func (s *MarketService) FetchAndSaveMarketStatistic() {
	if !isTradingTime(time.Now()) {
		logger.SugaredLogger.Debugf("当前非交易时间，跳过市场统计数据采集")
		return
	}
	err := emapi.NewMarketStatisticApi().FetchAndSave()
	if err != nil {
		logger.SugaredLogger.Errorf("获取市场统计数据失败: %v", err)
	}
}

func (s *MarketService) GetTodayMarketStatistic() []models.MarketStatistic {
	return emapi.NewMarketStatisticApi().GetTodayData()
}

func (s *MarketService) GetMarketStatisticByDate(date string) []models.MarketStatistic {
	return emapi.NewMarketStatisticApi().GetByDate(date)
}

func (s *MarketService) GetRecentDaysMarketStatistic(days int) []models.MarketStatistic {
	return emapi.NewMarketStatisticApi().GetRecentDaysData(days)
}

// GetIndexTline 获取指数分时数据（财联社）
// date 格式: "2026-07-22" 或 "20260722"，空字符串取当日
func (s *MarketService) GetIndexTline(date string) *data.IndexTlineResult {
	res, err := newsapi.NewClsMarketApi().GetIndexTline(date)
	if err != nil {
		logger.SugaredLogger.Errorf("GetIndexTline error: %v", err)
		return nil
	}
	return res
}

// GetSectorAnchors 获取板块异动时间点（财联社）
// date 格式: "2026-07-22" 或 "20260722"，空字符串取当日
func (s *MarketService) GetSectorAnchors(date string) []data.SectorAnchor {
	res, err := newsapi.NewClsMarketApi().GetSectorAnchors(date)
	if err != nil {
		logger.SugaredLogger.Errorf("GetSectorAnchors error: %v", err)
		return nil
	}
	return res
}

func (s *MarketService) GetMarketEmotion() *data.MarketEmotion {
	res, err := newsapi.NewClsMarketApi().GetMarketEmotion()
	if err != nil {
		logger.SugaredLogger.Errorf("GetMarketEmotion error: %v", err)
		return nil
	}
	return res
}

func (s *MarketService) GetIndexQuotes() []data.IndexQuoteItem {
	res, err := newsapi.NewClsMarketApi().GetIndexQuotes()
	if err != nil {
		logger.SugaredLogger.Errorf("GetIndexQuotes error: %v", err)
		return nil
	}
	return res
}

// GetGlobalIndexTrend 获取海外指数/韩股当日实时分时走势
// 主源：东方财富 trends2（内置 3 次重试）；东财失败且为韩股个股时自动切换 Naver 分时兜底
// （Naver fchart 不支持 KOSPI 指数分时，KOSPI 仅东财源）
func (s *MarketService) GetGlobalIndexTrend(stockCode string) *data.GlobalIndexTrendResult {
	res := klineapi.NewEastMoneyKLineApi(data.GetSettingConfig()).GetGlobalIndexTrend(stockCode)
	if res == nil || len(res.Items) == 0 {
		if naver := stockapi.GetKoreaMinuteTrend(stockCode); naver != nil && len(naver.Items) > 0 {
			return naver
		}
	}
	return res
}

// GetKoreaDayKLine 获取韩股日K（Naver fchart，支持 KOSPI 指数与韩股个股，全历史）
// stockCode 形如 "100.KS11"（韩国KOSPI）、"177.005930"（三星电子）、"177.000660"（SK海力士）
func (s *MarketService) GetKoreaDayKLine(stockCode string, days int) *[]data.KLineData {
	return stockapi.GetKoreaDayKLine(stockCode, days)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) LongTigerRank(date string) *[]models.LongTigerRankData {
	return newsapi.NewMarketNewsApi().LongTiger(date)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) GetBloombergMarketNews() ([]data.BloombergNewsItem, error) {
	return newsapi.NewBloombergNewsAPI().GetMarketNews()
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) GetLhbSeatDetail(stockCode, date string) *models.LhbSeatDetailData {
	return emapi.NewLhbSeatApi().GetLhbSeatDetail(stockCode, date)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) GetLhbDailySummary(date string) *models.LhbDailySummary {
	return emapi.NewLhbSeatApi().GetLhbDailySummary(date)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) RefreshHotMoneySeats(url string) error {
	return emapi.RefreshHotMoneySeats(url)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) GetHotMoneySeats() *data.HotMoneySeatFile {
	return emapi.GetHotMoneySeats()
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) SaveHotMoneySeats(f *data.HotMoneySeatFile) error {
	return emapi.SaveHotMoneySeats(f)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) ResetHotMoneySeats() error {
	return emapi.ResetHotMoneySeats()
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) StockResearchReport(stockCode string) []any {
	return newsapi.NewMarketNewsApi().StockResearchReport(stockCode, 7)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) StockNotice(stockCode string) []any {
	return newsapi.NewMarketNewsApi().StockNotice(stockCode)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) IndustryResearchReport(industryCode string) []any {
	return newsapi.NewMarketNewsApi().IndustryResearchReport(industryCode, 7)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) EMDictCode(code string) []any {
	return newsapi.NewMarketNewsApi().EMDictCode(code, s.app.cache)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) HotStock(marketType string) *[]models.HotItem {
	// "20"/"21"/"22" 为币安 USDT-M 永续合约榜单（涨跌幅/成交额/资金费率），
	// "30"/"31"/"32" 为 Bitget 美股永续合约榜单
	switch strings.TrimSpace(marketType) {
	case "20":
		return futures.BinanceHotStock(100, "percent")
	case "21":
		return futures.BinanceHotStock(100, "amount")
	case "22":
		return futures.BinanceHotStock(100, "funding")
	case "30":
		return futures.BitgetHotStock(100, "percent")
	case "31":
		return futures.BitgetHotStock(100, "amount")
	case "32":
		return futures.BitgetHotStock(100, "funding")
	}
	// 股票热度榜三源 + 自动降级：
	// - 同花顺热股榜为主源（免 Cookie，覆盖 A/HK/US，含绝对热度值；全球("10")为三市场榜单按热度合并）
	// - 雪球次之；东财股吧人气榜（仅沪深A股）最后兜底
	thsStocks := func() *[]models.HotItem { return newsapi.NewMarketNewsApi().THSHotStock(100, marketType) }
	emStocks := func() *[]models.HotItem { return newsapi.NewMarketNewsApi().EMHotStock(100) }
	xueqiuStocks := func() *[]models.HotItem { return newsapi.NewMarketNewsApi().XUEQIUHotStock(100, marketType) }
	switch strings.TrimSpace(marketType) {
	case "12", "10":
		if items := thsStocks(); len(*items) > 0 {
			return items
		}
		if items := xueqiuStocks(); len(*items) > 0 {
			return items
		}
		return emStocks()
	case "13", "11":
		if items := thsStocks(); len(*items) > 0 {
			return items
		}
		return xueqiuStocks()
	}
	return xueqiuStocks()
}

// GetUSStockRanking 美股涨跌幅/活跃榜（Yahoo Finance 预定义筛选器，盘中为准实时快照）。
// kind: gainer 涨幅榜 / loser 跌幅榜 / active 活跃榜；limit 1~100。
// 条目 Code 为内部代码（gb_xxx），可直接用于自选与 K 线组件。
func (s *MarketService) GetUSStockRanking(kind string, limit int) []klineapi.YahooRankItem {
	items, err := klineapi.NewYahooFinanceAPI().USMarketRanking(kind, limit)
	if err != nil {
		logger.SugaredLogger.Errorf("GetUSStockRanking %s: %s", kind, err.Error())
		return []klineapi.YahooRankItem{}
	}
	return items
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) HotEvent(size int) *[]models.HotEvent {
	if size <= 0 {
		size = 10
	}
	return newsapi.NewMarketNewsApi().HotEvent(size)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) HotTopic(size int) []any {
	if size <= 0 {
		size = 10
	}
	return newsapi.NewMarketNewsApi().HotTopic(size)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) InvestCalendarTimeLine(yearMonth string) []any {
	return newsapi.NewMarketNewsApi().InvestCalendar(yearMonth)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) ClsCalendar() []any {
	return newsapi.NewMarketNewsApi().ClsCalendar()
}

// ConceptEventList 同花顺每日炒作题材事件列表
// ConceptDetail 同花顺概念详情页数据（板块代码、行情、定义、成分股）
// ConceptKLine 同花顺概念板块 K 线数据
// ConceptRealHead 同花顺概念板块实时行情
// GetAllConceptPlates 同花顺所有概念板块字典
// FindConceptCodeByName 通过名称查找概念代码
// ConceptStocks 同花顺概念成分股列表（分页）
// GetAllIndustryPlates 同花顺所有行业板块字典
// IndustryDetail 同花顺行业板块详情页数据
// IndustryKLine 同花顺行业板块 K 线数据
// IndustryRealHead 同花顺行业板块实时行情
// RzrqRank 融资融券排名数据
// IsTradingDay 判断 yyyy-MM-dd 是否为 A 股交易日（周末、法定节假日为 false）。
// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) ConceptEventList(date string) *[]models.ConceptEventDay {
	return newsapi.NewMarketNewsApi().ConceptEventList(date)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) ConceptDetail(conceptCode string) *models.ConceptDetailInfo {
	return newsapi.NewMarketNewsApi().ConceptDetail(conceptCode)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) ConceptKLine(plateCode string) *models.ConceptKLineData {
	return newsapi.NewMarketNewsApi().ConceptKLine(plateCode)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) ConceptRealHead(plateCode string) *models.ConceptMarket {
	return newsapi.NewMarketNewsApi().ConceptRealHead(plateCode)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) GetAllConceptPlates() []data.ConceptPlate {
	return newsapi.NewMarketNewsApi().GetAllConceptPlates()
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) FindConceptCodeByName(name string) string {
	return newsapi.NewMarketNewsApi().FindConceptCodeByName(name)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) ConceptStocks(conceptCode string, page int) []models.ConceptStock {
	return newsapi.NewMarketNewsApi().ConceptStocks(conceptCode, page)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) GetAllIndustryPlates() []data.IndustryPlate {
	return newsapi.NewMarketNewsApi().GetAllIndustryPlates()
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) IndustryDetail(industryCode string) *models.ConceptDetailInfo {
	return newsapi.NewMarketNewsApi().IndustryDetail(industryCode)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) IndustryKLine(plateCode string) *models.ConceptKLineData {
	return newsapi.NewMarketNewsApi().IndustryKLine(plateCode)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) IndustryRealHead(plateCode string) *models.ConceptMarket {
	return newsapi.NewMarketNewsApi().IndustryRealHead(plateCode)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) GetUplimitHot(date string, limit int) map[string]any {
	return newsapi.NewMarketNewsApi().GetUplimitHot(date, limit)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) RzrqRank(rzrqType, sortKey, sortType, date string, length, offset int) *models.RzrqRankData {
	return newsapi.NewMarketNewsApi().RzrqRank(rzrqType, sortKey, sortType, date, length, offset)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) RzrqTrend(rzrqType, code string) *models.RzrqTrendData {
	return newsapi.NewMarketNewsApi().RzrqTrend(rzrqType, code)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) IsTradingTime() bool {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		loc = ShanghaiTimezone
	}
	return isTradingTime(time.Now().In(loc))
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) IsHKTradingTime() bool {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		loc = ShanghaiTimezone
	}
	return IsHKTradingTime(time.Now().In(loc))
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) IsUSTradingTime() bool {
	return IsUSTradingTime(time.Now())
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) IsTradingDay(date string) bool {
	date = strings.TrimSpace(date)
	if date == "" {
		return false
	}
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		loc = ShanghaiTimezone
	}
	t, err := time.ParseInLocation("2006-01-02", date, loc)
	if err != nil {
		return false
	}
	return isTradingDay(t)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) GetLatestTradingDay() string {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		loc = ShanghaiTimezone
	}
	now := time.Now().In(loc)
	if isTradingDay(now) {
		hour, minute, _ := now.Clock()
		if hour < 15 || (hour == 15 && minute == 0) {
			return now.AddDate(0, 0, -1).Format("2006-01-02")
		}
		return now.Format("2006-01-02")
	}
	for i := 1; i <= 7; i++ {
		d := now.AddDate(0, 0, -i)
		if isTradingDay(d) {
			return d.Format("2006-01-02")
		}
	}
	return now.Format("2006-01-02")
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) GetAllMarkets() []string {
	markets, err := stockapi.NewStockDataApi().GetAllMarkets()
	if err != nil {
		return []string{}
	}
	return markets
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) GetAllIndustries() []string {
	industries, err := stockapi.NewStockDataApi().GetAllIndustries()
	if err != nil {
		return []string{}
	}
	return industries
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) GetAllConcepts() []string {
	concepts, err := stockapi.NewStockDataApi().GetAllConcepts()
	if err != nil {
		return []string{}
	}
	return concepts
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) GetBKFundFlowList(code string, limit int) []models.BKFundFlowPoint {
	return emapi.NewBKFundFlowApi().GetBKFundFlowList(code, limit)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) GetBKFundFlowListByDate(code string, date string) []models.BKFundFlowPoint {
	return emapi.NewBKFundFlowApi().GetBKFundFlowListByDate(code, date)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) GetBKFundFlowTopList(topN int) []models.BKFundFlow {
	return emapi.NewBKFundFlowApi().GetBKFundFlowTopList(topN)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) GetBKFundFlowTopListByDate(date string, topN int) []models.BKFundFlow {
	return emapi.NewBKFundFlowApi().GetBKFundFlowTopListByDate(date, topN)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) GetAllBKCodes() []map[string]string {
	return emapi.NewBKFundFlowApi().GetAllBKCodes()
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) GetConceptFundFlowList(code string, limit int) []models.ConceptFundFlowPoint {
	return emapi.NewConceptFundFlowApi().GetConceptFundFlowList(code, limit)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) GetConceptFundFlowListByDate(code string, date string) []models.ConceptFundFlowPoint {
	return emapi.NewConceptFundFlowApi().GetConceptFundFlowListByDate(code, date)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) GetConceptFundFlowTopList(topN int) []models.ConceptFundFlow {
	return emapi.NewConceptFundFlowApi().GetConceptFundFlowTopList(topN)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) GetConceptFundFlowTopListByDate(date string, topN int) []models.ConceptFundFlow {
	return emapi.NewConceptFundFlowApi().GetConceptFundFlowTopListByDate(date, topN)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) GetAllConceptCodes() []map[string]string {
	return emapi.NewConceptFundFlowApi().GetAllConceptCodes()
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MarketService) GetBKConstituentStocks(bkCode string) []models.BKConstituentStock {
	return emapi.NewBKConstituentsApi().GetBKConstituentStocks(bkCode)
}
