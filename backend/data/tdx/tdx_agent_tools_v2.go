package tdx

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	stockdata "go-stock/backend/data"
	toolkit "go-stock/backend/data/toolkit"
	toolsapi "go-stock/backend/data/tools"
	"go-stock/backend/logger"
	"go-stock/backend/util"

	gotdx "github.com/bensema/gotdx"
	"github.com/bensema/gotdx/proto"
	"github.com/tidwall/gjson"
)

// ---------- GetMACDeepQuote：MAC 深度盘口/资金/指标 ----------

// macDeepQuoteFieldBits GetMACDeepQuote 请求的 MAC 动态字段位：
// 现价/昨收、近日指标提示(0x7d)、封板状态(0x8d)、DDX/DDY/DDZ(0x73~0x75)、
// 主力净额系列(0x6e~0x72)、活跃度(0x59)、连续上涨天数(0x5c)、年内涨停天数(0x58)、
// 量涨速(0x68)、亮点数(0x8f)、股息率(0x5b)。
var macDeepQuoteFieldBits = []int{
	int(gotdx.MACFieldPreClose), int(gotdx.MACFieldClose),
	int(gotdx.MACFieldAnnualLimitUpDays), int(gotdx.MACFieldActivity),
	int(gotdx.MACFieldDividendYieldRate), int(gotdx.MACFieldConsecutiveUpDays),
	int(gotdx.MACFieldVolSpeedPct), int(gotdx.MACFieldMainNet5mAmount),
	int(gotdx.MACFieldMainNet3DAmount), int(gotdx.MACFieldMainNet5DAmount),
	int(gotdx.MACFieldMainNet10DAmount), int(gotdx.MACFieldMainBuyNetAmount),
	int(gotdx.MACFieldDDX), int(gotdx.MACFieldDDY), int(gotdx.MACFieldDDZ),
	int(gotdx.MACFieldRecentIndicator), int(gotdx.MACFieldChangeUpType),
	int(gotdx.MACFieldHighlightCount),
}

// MACDeepQuoteData MAC 单只股票深度盘口摘要（指标/资金字段缺失时显示"无数据"）
type MACDeepQuoteData struct {
	StockCode         string `md:"股票代码"`
	Name              string `md:"名称"`
	Close             string `md:"现价"`
	ChangePct         string `md:"涨跌幅(%)"`
	RecentIndicator   string `md:"近日指标提示"`
	ChangeUpType      string `md:"封板状态"`
	DDX               string `md:"DDX"`
	DDY               string `md:"DDY"`
	DDZ               string `md:"DDZ"`
	MainNet5mAmount   string `md:"主力净额5分钟(元)"`
	MainNet3DAmount   string `md:"主力净额3日(元)"`
	MainNet5DAmount   string `md:"主力净额5日(元)"`
	MainNet10DAmount  string `md:"主力净额10日(元)"`
	MainBuyNetAmount  string `md:"主买净额(元)"`
	Activity          string `md:"活跃度"`
	ConsecutiveUpDays string `md:"连续上涨天数"`
	AnnualLimitUpDays string `md:"年内涨停天数"`
	VolSpeedPct       string `md:"量涨速(%)"`
	HighlightCount    string `md:"亮点数"`
	DividendYieldRate string `md:"股息率(%)"`
}

// macQuoteValue 从 MAC 动态字段取值映射中查找字段值：先按精确键名匹配，
// 再按关键词模糊匹配（键名包含关键词即命中），兼容主字段名与别名的差异。
func macQuoteValue(values map[string]any, keywords ...string) (any, bool) {
	for _, keyword := range keywords {
		if v, ok := values[keyword]; ok {
			return v, true
		}
	}
	for _, keyword := range keywords {
		needle := strings.ToLower(keyword)
		for key, v := range values {
			if v == nil {
				continue
			}
			if strings.Contains(strings.ToLower(key), needle) {
				return v, true
			}
		}
	}
	return nil, false
}

// macQuoteFloat 把 MAC 动态字段值取为 float64；取不到时返回 false
func macQuoteFloat(values map[string]any, keywords ...string) (float64, bool) {
	v, ok := macQuoteValue(values, keywords...)
	if !ok || v == nil {
		return 0, false
	}
	switch num := v.(type) {
	case float64:
		return num, true
	case int32:
		return float64(num), true
	case uint32:
		return float64(num), true
	case int64:
		return float64(num), true
	case int:
		return float64(num), true
	}
	return 0, false
}

// macQuoteNumber 把 MAC 动态字段值格式化为文本；取不到时返回"无数据"
func macQuoteNumber(values map[string]any, keywords ...string) string {
	v, ok := macQuoteValue(values, keywords...)
	if !ok || v == nil {
		return "无数据"
	}
	switch num := v.(type) {
	case float64:
		return strconv.FormatFloat(num, 'f', 2, 64)
	case int32:
		return strconv.FormatInt(int64(num), 10)
	case uint32:
		return strconv.FormatUint(uint64(num), 10)
	case int64:
		return strconv.FormatInt(num, 10)
	case int:
		return strconv.Itoa(num)
	}
	return fmt.Sprint(v)
}

// macQuoteInt 把 MAC 动态字段值取为 int；取不到时返回 false
func macQuoteInt(values map[string]any, keywords ...string) (int, bool) {
	v, ok := macQuoteValue(values, keywords...)
	if !ok || v == nil {
		return 0, false
	}
	switch num := v.(type) {
	case float64:
		return int(int32(num)), true
	case int32:
		return int(num), true
	case uint32:
		return int(int32(num)), true
	case int64:
		return int(num), true
	case int:
		return num, true
	}
	return 0, false
}

// macRecentIndicatorText 解析 0x7d 近日指标提示：输出中文名+多空属性，
// 多头用 ✅ 标注、空头用 ⚠️ 标注；取不到时显示"无数据"
func macRecentIndicatorText(values map[string]any) string {
	code, ok := macQuoteInt(values, "recent_indicator")
	if !ok || code == 0 {
		return "无数据"
	}
	indicator := gotdx.MACRecentIndicator(int32(code))
	mark := "✅"
	if indicator.IsBear() {
		mark = "⚠️"
	}
	return fmt.Sprintf("%s（%s）%s", indicator.DisplayName(), indicator.Polarity(), mark)
}

// macChangeUpTypeText 解析 0x8d 封板状态并输出中文名称；取不到时显示"无数据"
func macChangeUpTypeText(values map[string]any) string {
	code, ok := macQuoteInt(values, "change_up_type")
	if !ok {
		return "无数据"
	}
	return gotdx.MACChangeUpType(int32(code)).DisplayName()
}

// GetMACDeepQuote 获取 MAC 深度盘口摘要：现价、涨跌幅、近日指标提示、封板状态、
// DDX/DDY/DDZ、主力净额系列、活跃度、连续上涨天数、年内涨停天数、量涨速、亮点数、股息率。
func (t *TdxKLineApi) GetMACDeepQuote(stockCode string) *MACDeepQuoteData {
	market, code := tdxMarketFromStockCode(stockCode)
	bitmap := gotdx.MACSymbolQuotesFieldBitmapFromBits(macDeepQuoteFieldBits...)
	reply, err := macCallWithRetry(t, false, func(client *gotdx.Client) (*proto.MACSymbolQuotesReply, error) {
		return client.MACSymbolQuotes([]uint8{market}, []string{code}, bitmap)
	})
	if err != nil {
		logger.SugaredLogger.Warnf("TdxKLine GetMACDeepQuote(%s) error: %v", stockCode, err)
		return nil
	}
	if reply == nil || len(reply.Stocks) == 0 {
		return nil
	}
	item := reply.Stocks[0]
	closePrice, hasClose := macQuoteFloat(item.Values, "close")
	preClose, hasPreClose := macQuoteFloat(item.Values, "pre_close")
	closeText := "无数据"
	changePct := "无数据"
	if hasClose {
		closeText = strconv.FormatFloat(closePrice, 'f', 2, 64)
	}
	if hasClose && hasPreClose && preClose > 0 {
		changePct = fmt.Sprintf("%.2f", (closePrice-preClose)/preClose*100)
	}
	return &MACDeepQuoteData{
		StockCode:         stockCode,
		Name:              item.Name,
		Close:             closeText,
		ChangePct:         changePct,
		RecentIndicator:   macRecentIndicatorText(item.Values),
		ChangeUpType:      macChangeUpTypeText(item.Values),
		DDX:               macQuoteNumber(item.Values, "ddx"),
		DDY:               macQuoteNumber(item.Values, "ddy"),
		DDZ:               macQuoteNumber(item.Values, "ddz"),
		MainNet5mAmount:   macQuoteNumber(item.Values, "main_net_5m_amount"),
		MainNet3DAmount:   macQuoteNumber(item.Values, "main_net_3d_amount"),
		MainNet5DAmount:   macQuoteNumber(item.Values, "main_net_5d_amount"),
		MainNet10DAmount:  macQuoteNumber(item.Values, "main_net_10d_amount"),
		MainBuyNetAmount:  macQuoteNumber(item.Values, "main_buy_net_amount"),
		Activity:          macQuoteNumber(item.Values, "activity"),
		ConsecutiveUpDays: macQuoteNumber(item.Values, "consecutive_up_days"),
		AnnualLimitUpDays: macQuoteNumber(item.Values, "annual_limit_up_days"),
		VolSpeedPct:       macQuoteNumber(item.Values, "vol_speed_pct"),
		HighlightCount:    macQuoteNumber(item.Values, "highlight_count"),
		DividendYieldRate: macQuoteNumber(item.Values, "dividend_yield_rate"),
	}
}

// ---------- GetTdxVolumeProfile：价位成交量分布 ----------

// TdxVolumeProfileRow 价位成交量分布档位
type TdxVolumeProfileRow struct {
	Price float64 `md:"价位"`
	Vol   int64   `md:"总成交量"`
	Buy   int64   `md:"主买量"`
	Sell  int64   `md:"主卖量"`
	Ratio string  `md:"占比(%)"`
	Tag   string  `md:"备注"`
}

// TdxVolumeProfileData 成交分布概览与价位分布明细
type TdxVolumeProfileData struct {
	StockCode   string                `md:"股票代码"`
	Close       float64               `md:"最新价"`
	PreClose    float64               `md:"昨收"`
	Open        float64               `md:"今开"`
	High        float64               `md:"最高"`
	Low         float64               `md:"最低"`
	ServerTime  string                `md:"数据时间"`
	LevelCount  int                   `md:"分布档位数"`
	MaxVolPrice float64               `md:"最大量密集价位"`
	Rows        []TdxVolumeProfileRow `md:"-"`
}

// GetTdxVolumeProfile 获取个股成交分布（价位成交量分布）与盘口快照，标注最大量密集价位
func (t *TdxKLineApi) GetTdxVolumeProfile(stockCode string) *TdxVolumeProfileData {
	market, code := tdxMarketFromStockCode(stockCode)
	reply, err := macCallWithRetry(t, false, func(client *gotdx.Client) (*proto.GetVolumeProfileReply, error) {
		return client.StockVolumeProfile(market, code)
	})
	if err != nil {
		logger.SugaredLogger.Warnf("TdxKLine GetTdxVolumeProfile(%s) error: %v", stockCode, err)
		return nil
	}
	if reply == nil || len(reply.VolProfiles) == 0 {
		return nil
	}
	var totalVol int64
	maxIndex := -1
	for i, p := range reply.VolProfiles {
		totalVol += int64(p.Vol)
		if maxIndex < 0 || int64(p.Vol) > int64(reply.VolProfiles[maxIndex].Vol) {
			maxIndex = i
		}
	}
	maxPrice := 0.0
	if maxIndex >= 0 {
		maxPrice = reply.VolProfiles[maxIndex].Price
	}
	rows := make([]TdxVolumeProfileRow, 0, len(reply.VolProfiles))
	for i, p := range reply.VolProfiles {
		ratio := 0.0
		if totalVol > 0 {
			ratio = float64(p.Vol) / float64(totalVol) * 100
		}
		tag := ""
		if i == maxIndex {
			tag = "★最大量密集价位"
		}
		rows = append(rows, TdxVolumeProfileRow{
			Price: p.Price,
			Vol:   int64(p.Vol),
			Buy:   int64(p.Buy),
			Sell:  int64(p.Sell),
			Ratio: fmt.Sprintf("%.2f", ratio),
			Tag:   tag,
		})
	}
	return &TdxVolumeProfileData{
		StockCode:   stockCode,
		Close:       reply.Close,
		PreClose:    reply.PreClose,
		Open:        reply.Open,
		High:        reply.High,
		Low:         reply.Low,
		ServerTime:  reply.ServerTime,
		LevelCount:  len(reply.VolProfiles),
		MaxVolPrice: maxPrice,
		Rows:        rows,
	}
}

// ---------- GetTdxAuctionDetail：集合竞价明细 ----------

// TdxCallAuctionRow 集合竞价明细行（中文表头）
type TdxCallAuctionRow struct {
	Time      string `md:"时间"`
	Price     string `md:"价格"`
	Matched   string `md:"已成交量"`
	Unmatched string `md:"未成交量"`
	Flag      string `md:"方向"`
}

// GetTdxAuctionDetail 获取集合竞价明细（A股走标准协议，港美股走 MAC 协议）
func (t *TdxKLineApi) GetTdxAuctionDetail(stockCode string, count uint32) *[]TdxCallAuctionRow {
	list := t.GetCallAuctionAuto(stockCode, 0, count)
	if list == nil {
		return nil
	}
	rows := make([]TdxCallAuctionRow, 0, len(*list))
	for _, item := range *list {
		rows = append(rows, TdxCallAuctionRow{
			Time:      item.Time,
			Price:     item.Price,
			Matched:   item.Matched,
			Unmatched: item.Unmatched,
			Flag:      item.Flag,
		})
	}
	return &rows
}

// ---------- GetMACMultiDayTickChart：多日分时摘要 ----------

// MACTickDaySummary 单个交易日的分时摘要
type MACTickDaySummary struct {
	Date      string `md:"日期"`
	PreClose  string `md:"昨收"`
	FirstTime string `md:"首个时间"`
	LastTime  string `md:"末个时间"`
	Points    int    `md:"分时点数"`
	High      string `md:"日内最高"`
	Low       string `md:"日内最低"`
	Close     string `md:"收盘(末点价)"`
	ChangePct string `md:"涨跌幅(%)"`
}

// MACMultiDayTickChartData 多日分时概览
type MACMultiDayTickChartData struct {
	StockCode string              `md:"股票代码"`
	Name      string              `md:"名称"`
	DateTime  string              `md:"数据时间"`
	PreClose  string              `md:"昨收"`
	Open      string              `md:"今开"`
	High      string              `md:"最高"`
	Low       string              `md:"最低"`
	Close     string              `md:"最新"`
	Days      []MACTickDaySummary `md:"-"`
}

// macTickPriceFormatter 按协议给的小数位数构造价格格式化函数，异常精度回退 2 位
func macTickPriceFormatter(decimal uint8) func(float64) string {
	precision := int(decimal)
	if precision <= 0 || precision > 4 {
		precision = 2
	}
	return func(v float64) string {
		return fmt.Sprintf("%.*f", precision, v)
	}
}

// GetMACMultiDayTickChart 获取 MAC 多日分时摘要（每日首尾时间/点数/最高/最低/收盘价）
func (t *TdxKLineApi) GetMACMultiDayTickChart(stockCode string, days int) *MACMultiDayTickChartData {
	if days <= 0 {
		days = 2
	}
	if days > 10 {
		days = 10
	}
	market, code := tdxMarketFromStockCode(stockCode)
	reply, err := macCallWithRetry(t, false, func(client *gotdx.Client) (*proto.MACTickChartsReply, error) {
		return client.MACTickCharts(market, code, 0, uint16(days))
	})
	if err != nil {
		logger.SugaredLogger.Warnf("TdxKLine GetMACMultiDayTickChart(%s) error: %v", stockCode, err)
		return nil
	}
	if reply == nil || len(reply.Charts) == 0 {
		return nil
	}
	formatPrice := macTickPriceFormatter(reply.Decimal)
	data := &MACMultiDayTickChartData{
		StockCode: stockCode,
		Name:      reply.Name,
		DateTime:  reply.DateTime.Format("2006-01-02 15:04:05"),
		PreClose:  formatPrice(reply.PreClose),
		Open:      formatPrice(reply.Open),
		High:      formatPrice(reply.High),
		Low:       formatPrice(reply.Low),
		Close:     formatPrice(reply.Close),
	}
	for _, day := range reply.Charts {
		if len(day.Ticks) == 0 {
			continue
		}
		last := day.Ticks[len(day.Ticks)-1]
		high := day.Ticks[0].Price
		low := day.Ticks[0].Price
		for _, tick := range day.Ticks {
			if tick.Price > high {
				high = tick.Price
			}
			if tick.Price < low {
				low = tick.Price
			}
		}
		summary := MACTickDaySummary{
			Date:      day.Date,
			PreClose:  formatPrice(day.PreClose),
			FirstTime: day.Ticks[0].Time,
			LastTime:  last.Time,
			Points:    len(day.Ticks),
			High:      formatPrice(high),
			Low:       formatPrice(low),
			Close:     formatPrice(last.Price),
		}
		if day.PreClose > 0 {
			summary.ChangePct = fmt.Sprintf("%.2f", (last.Price-day.PreClose)/day.PreClose*100)
		} else {
			summary.ChangePct = "无数据"
		}
		data.Days = append(data.Days, summary)
	}
	if len(data.Days) == 0 {
		return nil
	}
	return data
}

// ---------- ICFQS：每日复盘 / 主题列表 / 搜索 / 详情 / 事件 ----------

// GetICFQSDailyReview 每日复盘数据；date 为空时先取最新可用日期，再按 reviewType 查询
func (api *IcfqsApi) GetICFQSDailyReview(date, reviewType string, limit int) ([]string, [][]any, error) {
	date = icfqsNormalizeDate(date)
	if date == "" || date == "0" {
		raw, err := api.newHotClient().ICFQSMRFPLatestDateRaw(context.Background())
		if err != nil {
			logger.SugaredLogger.Warnf("ICFQS MRFPLatestDate error: %v", err)
			return nil, nil, err
		}
		if err := icfqsError(raw); err != nil {
			return nil, nil, err
		}
		_, rows := icfqsDataTable(raw)
		if len(rows) == 0 || len(rows[0]) == 0 {
			return nil, nil, fmt.Errorf("未能从接口获取到最新复盘日期")
		}
		date = strings.TrimSpace(fmt.Sprint(rows[0][0]))
		if date == "" {
			return nil, nil, fmt.Errorf("未能从接口获取到最新复盘日期")
		}
	}
	if strings.TrimSpace(reviewType) == "" {
		reviewType = "jrpm"
	}
	if limit <= 0 {
		limit = 10
	}
	raw, err := api.newHotClient().ICFQSMRFPRaw(context.Background(), reviewType, date, limit)
	if err != nil {
		logger.SugaredLogger.Warnf("ICFQS MRFP error: %v", err)
		return nil, nil, err
	}
	if err := icfqsError(raw); err != nil {
		return nil, nil, err
	}
	columns, rows := icfqsDataTable(raw)
	return columns, rows, nil
}

// GetTopicList 主题（题材）分页列表
func (api *IcfqsApi) GetTopicList(category, setcode string, page int) ([]string, [][]any, error) {
	raw, err := api.newClient().ICFQSTopicListRaw(context.Background(), strings.TrimSpace(category), strings.TrimSpace(setcode), page)
	if err != nil {
		logger.SugaredLogger.Warnf("ICFQS TopicList error: %v", err)
		return nil, nil, err
	}
	if err := icfqsError(raw); err != nil {
		return nil, nil, err
	}
	columns, rows := icfqsDataTable(raw)
	return columns, rows, nil
}

// SearchTopic 按关键词搜索主题
func (api *IcfqsApi) SearchTopic(keyword string) ([]string, [][]any, error) {
	raw, err := api.newClient().ICFQSSearchTopicsRaw(context.Background(), strings.TrimSpace(keyword))
	if err != nil {
		logger.SugaredLogger.Warnf("ICFQS SearchTopics error: %v", err)
		return nil, nil, err
	}
	if err := icfqsError(raw); err != nil {
		return nil, nil, err
	}
	columns, rows := icfqsDataTable(raw)
	return columns, rows, nil
}

// GetTopicDetail 主题详情
func (api *IcfqsApi) GetTopicDetail(code, setcode string) ([]string, [][]any, error) {
	raw, err := api.newClient().ICFQSTopicDetailRaw(context.Background(), strings.TrimSpace(code), strings.TrimSpace(setcode))
	if err != nil {
		logger.SugaredLogger.Warnf("ICFQS TopicDetail error: %v", err)
		return nil, nil, err
	}
	if err := icfqsError(raw); err != nil {
		return nil, nil, err
	}
	columns, rows := icfqsDataTable(raw)
	return columns, rows, nil
}

// GetTopicEvents 题材事件列表
func (api *IcfqsApi) GetTopicEvents() ([]string, [][]any, error) {
	raw, err := api.newClient().ICFQSEventsRaw(context.Background())
	if err != nil {
		logger.SugaredLogger.Warnf("ICFQS Events error: %v", err)
		return nil, nil, err
	}
	if err := icfqsError(raw); err != nil {
		return nil, nil, err
	}
	columns, rows := icfqsDataTable(raw)
	return columns, rows, nil
}

// ---------- GetTdxGoodsQuotesList：商品现货（贵金属/能源等扩展市场）行情 ----------

// TdxGoodsQuoteItem 扩展市场商品行情条目
type TdxGoodsQuoteItem struct {
	Market    uint8   `md:"市场类别"`
	Code      string  `md:"代码"`
	Close     float64 `md:"最新价"`
	ChangePct string  `md:"涨跌幅(%)"`
	Open      float64 `md:"今开"`
	High      float64 `md:"最高"`
	Low       float64 `md:"最低"`
	PreClose  float64 `md:"昨收"`
	Vol       int64   `md:"成交量"`
	Amount    float64 `md:"成交额(元)"`
}

// GetTdxGoodsQuotesList 获取扩展市场商品（贵金属/能源/外汇等）排序行情列表
func (t *TdxKLineApi) GetTdxGoodsQuotesList(market uint8, start uint16, count uint16, sortType uint16, reverse bool) *[]TdxGoodsQuoteItem {
	items, err := macCallWithRetry(t, false, func(client *gotdx.Client) ([]proto.ExQuoteItem, error) {
		return client.GoodsQuotesList(market, start, count, sortType, reverse)
	})
	if err != nil {
		logger.SugaredLogger.Warnf("TdxKLine GetTdxGoodsQuotesList(market=%d) error: %v", market, err)
		return nil
	}
	rows := make([]TdxGoodsQuoteItem, 0, len(items))
	for _, item := range items {
		changePct := ""
		if item.PreClose > 0 {
			changePct = fmt.Sprintf("%.2f", (item.Close-item.PreClose)/item.PreClose*100)
		} else {
			changePct = "无数据"
		}
		rows = append(rows, TdxGoodsQuoteItem{
			Market:    market,
			Code:      item.Code,
			Close:     item.Close,
			ChangePct: changePct,
			Open:      item.Open,
			High:      item.High,
			Low:       item.Low,
			PreClose:  item.PreClose,
			Vol:       int64(item.Vol),
			Amount:    item.Amount,
		})
	}
	return &rows
}

// ---------- 共享 Markdown 输出（数据层 OpenAI 工具与 agent 层 eino 工具共用） ----------
//
// 与 OrderFlowHeatmapMarkdown 同套路：格式化/参数钳制/无数据提示收敛在此，
// 两条工具链路只做参数提取与结果转发，保证口径一致。

// MACDeepQuoteSection 单只股票 MAC 深度盘口 Markdown 段落
func MACDeepQuoteSection(stockCode string) string {
	row := NewTdxKLineApi().GetMACDeepQuote(stockCode)
	if row == nil {
		return stockCode + "：获取MAC深度盘口失败或无数据"
	}
	return util.MarkdownTableWithTitle(stockCode+" MAC深度盘口（现价/指标提示/封板状态/资金/活跃度）", []MACDeepQuoteData{*row})
}

// TdxVolumeProfileSection 单只股票成交分布 Markdown 段落（概览 + 价位档明细）
func TdxVolumeProfileSection(stockCode string) string {
	data := NewTdxKLineApi().GetTdxVolumeProfile(stockCode)
	if data == nil {
		return stockCode + "：获取成交分布失败或无数据"
	}
	var sb strings.Builder
	sb.WriteString(util.MarkdownTableWithTitle(stockCode+" 成交分布概览（通达信）", []TdxVolumeProfileData{*data}))
	sb.WriteString(util.MarkdownTableWithTitle(fmt.Sprintf("%s 价位成交量分布（共%d档）", stockCode, data.LevelCount), data.Rows))
	return sb.String()
}

// TdxAuctionDetailSection 单只股票集合竞价明细 Markdown 段落；count<=0 取 30，上限 500
func TdxAuctionDetailSection(stockCode string, count int) string {
	if count <= 0 {
		count = 30
	}
	if count > 500 {
		count = 500
	}
	rows := NewTdxKLineApi().GetTdxAuctionDetail(stockCode, uint32(count))
	if rows == nil || len(*rows) == 0 {
		return stockCode + "：获取集合竞价明细失败或无数据（可能为非竞价时段）"
	}
	return util.MarkdownTableWithTitle(fmt.Sprintf("%s 集合竞价明细（共%d条）", stockCode, len(*rows)), *rows)
}

// MACMultiDayTickChartSection 单只股票多日分时摘要 Markdown 段落；days<=0 取 2，上限 10
func MACMultiDayTickChartSection(stockCode string, days int) string {
	if days <= 0 {
		days = 2
	}
	if days > 10 {
		days = 10
	}
	data := NewTdxKLineApi().GetMACMultiDayTickChart(stockCode, days)
	if data == nil {
		return stockCode + "：获取多日分时失败或无数据"
	}
	var sb strings.Builder
	sb.WriteString(util.MarkdownTableWithTitle(stockCode+" 多日分时概览（通达信MAC）", []MACMultiDayTickChartData{*data}))
	sb.WriteString(util.MarkdownTableWithTitle(fmt.Sprintf("%s 近%d日分时摘要", stockCode, len(data.Days)), data.Days))
	return sb.String()
}

// ICFQSDailyReviewSection 每日复盘 Markdown 段落；limit<=0 取 10，上限 200
func ICFQSDailyReviewSection(date, reviewType string, limit int) string {
	if limit <= 0 {
		limit = 10
	}
	if limit > 200 {
		limit = 200
	}
	columns, rows, err := NewIcfqsApi().GetICFQSDailyReview(date, reviewType, limit)
	if err != nil {
		return "每日复盘数据获取失败：" + err.Error()
	}
	title := "每日复盘（ICFQS）"
	if strings.TrimSpace(date) != "" {
		title = "每日复盘 " + strings.TrimSpace(date) + "（ICFQS）"
	}
	return IcfqsMarkdown(title, columns, rows, nil, limit)
}

// TopicListSection 主题（题材）分页列表 Markdown 段落；page<=0 取 1
func TopicListSection(category, setcode string, page int) string {
	if page <= 0 {
		page = 1
	}
	columns, rows, err := NewIcfqsApi().GetTopicList(category, setcode, page)
	if err != nil {
		return "主题列表获取失败：" + err.Error()
	}
	return IcfqsMarkdown(fmt.Sprintf("主题（题材）列表 第%d页（ICFQS）", page), columns, rows, nil, 50)
}

// TopicSearchSection 主题关键词搜索 Markdown 段落；keyword 为空时返回参数引导
func TopicSearchSection(keyword string) string {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return "参数 keyword 不能为空，请传入主题搜索关键词（如 固态电池）。"
	}
	columns, rows, err := NewIcfqsApi().SearchTopic(keyword)
	if err != nil {
		return "主题搜索失败：" + err.Error()
	}
	return IcfqsMarkdown(fmt.Sprintf("主题搜索「%s」（ICFQS）", keyword), columns, rows, nil, 30)
}

// TopicDetailSection 主题详情 Markdown 段落；setcode 为空时默认 2
func TopicDetailSection(code, setcode string) string {
	code = strings.TrimSpace(code)
	if code == "" {
		return "参数 code 不能为空，请传入主题代码（可先通过 SearchTopic / GetTopicList 获取）。"
	}
	setcode = strings.TrimSpace(setcode)
	if setcode == "" {
		setcode = "2"
	}
	columns, rows, err := NewIcfqsApi().GetTopicDetail(code, setcode)
	if err != nil {
		return "主题详情获取失败：" + err.Error()
	}
	return IcfqsMarkdown(fmt.Sprintf("主题 %s 详情（ICFQS）", code), columns, rows, nil, 0)
}

// TopicEventsSection 题材事件列表 Markdown 段落；limit<=0 取 20，上限 200
func TopicEventsSection(limit int) string {
	if limit <= 0 {
		limit = 20
	}
	if limit > 200 {
		limit = 200
	}
	columns, rows, err := NewIcfqsApi().GetTopicEvents()
	if err != nil {
		return "题材事件获取失败：" + err.Error()
	}
	return IcfqsMarkdown("题材事件（ICFQS）", columns, rows, nil, limit)
}

// GoodsQuotesListSection 商品现货行情列表 Markdown 段落；count<=0 取 20，上限 50
func GoodsQuotesListSection(market, start, count, sortType int, reverse bool) string {
	if count <= 0 {
		count = 20
	}
	if count > 50 {
		count = 50
	}
	rows := NewTdxKLineApi().GetTdxGoodsQuotesList(uint8(market), uint16(start), uint16(count), uint16(sortType), reverse)
	if rows == nil || len(*rows) == 0 {
		return fmt.Sprintf("未获取到商品行情列表（market=%d），请确认市场类别是否有效（如 46=上海黄金贵金属、28/29/30=郑商所/大商所/上期所期货、60=期货主力合约）。", market)
	}
	return util.MarkdownTableWithTitle(fmt.Sprintf("商品现货行情列表（market=%d，共%d条，通达信扩展行情）", market, len(*rows)), *rows)
}

// ---------- 工具处理函数 ----------

func init() {
	toolsapi.RegisterToolHandler("GetMACDeepQuote", handleGetMACDeepQuote)
	toolsapi.RegisterToolHandler("GetTdxVolumeProfile", handleGetTdxVolumeProfile)
	toolsapi.RegisterToolHandler("GetTdxAuctionDetail", handleGetTdxAuctionDetail)
	toolsapi.RegisterToolHandler("GetMACMultiDayTickChart", handleGetMACMultiDayTickChart)
	toolsapi.RegisterToolHandler("GetICFQSDailyReview", handleGetICFQSDailyReview)
	toolsapi.RegisterToolHandler("GetTopicList", handleGetTopicList)
	toolsapi.RegisterToolHandler("SearchTopic", handleSearchTopic)
	toolsapi.RegisterToolHandler("GetTopicDetail", handleGetTopicDetail)
	toolsapi.RegisterToolHandler("GetTopicEvents", handleGetTopicEvents)
	toolsapi.RegisterToolHandler("GetTdxGoodsQuotesList", handleGetTdxGoodsQuotesList)
}

func handleGetMACDeepQuote(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetMACDeepQuote", funcArguments)
	codes := stockdata.ParseStockCodesFromToolArgs(funcArguments, "stockCode")
	if len(codes) == 0 {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments,
			"参数 stockCode 或 stockCodes 不能为空，请传入股票代码（多只可用英文逗号分隔）。")
		return nil
	}
	md := stockdata.ParallelStockToolSections(codes, func(stockCode string) string {
		return MACDeepQuoteSection(stockCode)
	})
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, md)
	return nil
}

func handleGetTdxVolumeProfile(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetTdxVolumeProfile", funcArguments)
	codes := stockdata.ParseStockCodesFromToolArgs(funcArguments, "stockCode")
	if len(codes) == 0 {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments,
			"参数 stockCode 或 stockCodes 不能为空，请传入股票代码（多只可用英文逗号分隔）。")
		return nil
	}
	md := stockdata.ParallelStockToolSections(codes, func(stockCode string) string {
		return TdxVolumeProfileSection(stockCode)
	})
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, md)
	return nil
}

func handleGetTdxAuctionDetail(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetTdxAuctionDetail", funcArguments)
	codes := stockdata.ParseStockCodesFromToolArgs(funcArguments, "stockCode")
	if len(codes) == 0 {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments,
			"参数 stockCode 或 stockCodes 不能为空，请传入股票代码（多只可用英文逗号分隔）。")
		return nil
	}
	count := macIntArg(funcArguments, "count", 30, 500)
	md := stockdata.ParallelStockToolSections(codes, func(stockCode string) string {
		return TdxAuctionDetailSection(stockCode, count)
	})
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, md)
	return nil
}

func handleGetMACMultiDayTickChart(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetMACMultiDayTickChart", funcArguments)
	codes := stockdata.ParseStockCodesFromToolArgs(funcArguments, "stockCode")
	if len(codes) == 0 {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments,
			"参数 stockCode 或 stockCodes 不能为空，请传入股票代码（多只可用英文逗号分隔）。")
		return nil
	}
	days := macIntArg(funcArguments, "days", 2, 10)
	md := stockdata.ParallelStockToolSections(codes, func(stockCode string) string {
		return MACMultiDayTickChartSection(stockCode, days)
	})
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, md)
	return nil
}

func handleGetICFQSDailyReview(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetICFQSDailyReview", funcArguments)
	date := strings.TrimSpace(gjson.Get(funcArguments, "date").String())
	reviewType := strings.TrimSpace(gjson.Get(funcArguments, "reviewType").String())
	limit := macIntArg(funcArguments, "limit", 10, 200)

	md := ICFQSDailyReviewSection(date, reviewType, limit)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, md)
	return nil
}

func handleGetTopicList(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetTopicList", funcArguments)
	category := strings.TrimSpace(gjson.Get(funcArguments, "category").String())
	setcode := strings.TrimSpace(gjson.Get(funcArguments, "setcode").String())
	page := macIntArg(funcArguments, "page", 1, 0)

	md := TopicListSection(category, setcode, page)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, md)
	return nil
}

func handleSearchTopic(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "SearchTopic", funcArguments)
	keyword := strings.TrimSpace(gjson.Get(funcArguments, "keyword").String())

	md := TopicSearchSection(keyword)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, md)
	return nil
}

func handleGetTopicDetail(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetTopicDetail", funcArguments)
	code := strings.TrimSpace(gjson.Get(funcArguments, "code").String())
	setcode := strings.TrimSpace(gjson.Get(funcArguments, "setcode").String())

	md := TopicDetailSection(code, setcode)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, md)
	return nil
}

func handleGetTopicEvents(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetTopicEvents", funcArguments)
	limit := macIntArg(funcArguments, "limit", 20, 200)

	md := TopicEventsSection(limit)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, md)
	return nil
}

func handleGetTdxGoodsQuotesList(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetTdxGoodsQuotesList", funcArguments)
	market := macIntArg(funcArguments, "market", 0, 255)
	start := macIntArg(funcArguments, "start", 0, 65535)
	count := macIntArg(funcArguments, "count", 20, 50)
	sortType := macIntArg(funcArguments, "sortType", 0, 65535)
	reverse := gjson.Get(funcArguments, "reverse").Bool()

	md := GoodsQuotesListSection(market, start, count, sortType, reverse)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, md)
	return nil
}
