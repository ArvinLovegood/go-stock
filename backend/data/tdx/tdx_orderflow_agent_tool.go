package tdx

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/tidwall/gjson"
	stockdata "go-stock/backend/data"
	toolkit "go-stock/backend/data/toolkit"
	toolsapi "go-stock/backend/data/tools"
	"go-stock/backend/db"
	"go-stock/backend/logger"
	"go-stock/backend/util"
)

// ---------- GetOrderFlowHeatmap：订单流时段热力图统计（本地缓存，零行情请求） ----------
//
// 与 K 线弹窗「订单流时段热力图」同口径：把逐笔成交分钟聚合（stock_order_flow_cache 表）
// 按 30 分钟时段分桶，输出最近 N 个交易日的时段净 Delta 矩阵。
// 集合竞价两列（09:25 开盘 / 15:00 收盘）为撮合成交，无主动买卖方向，显示成交额。

// orderFlowHeatSlotLabels 时段列名（与前端热力图列顺序一致）
var orderFlowHeatSlotLabels = []string{
	"09:25开盘成交额", "09:30-10:00", "10:00-10:30", "10:30-11:00", "11:00-11:30", "11:30-12:00",
	"13:00-13:30", "13:30-14:00", "14:00-14:30", "14:30-15:00", "15:00收盘成交额",
}

// orderFlowHeatBucketCount 时段桶数：0=开盘竞价，1~10=连续竞价 30 分钟桶
const orderFlowHeatBucketCount = 11

// orderFlowHeatSlotIdx 分钟 → 时段桶索引（与前端 orderFlowHeatSlotIdx 完全同口径）
func orderFlowHeatSlotIdx(minute string) int {
	var h, m int
	if _, err := fmt.Sscanf(minute, "%d:%d", &h, &m); err != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return -1
	}
	mins := h*60 + m
	if mins >= 565 && mins < 570 {
		return 0 // 09:25 开盘集合竞价
	}
	if mins < 570 {
		return -1 // 盘前（无成交）
	}
	if mins < 690 { // 09:30~11:25
		off := (mins - 570) / 30
		if off > 3 {
			off = 3
		}
		return 1 + off
	}
	if mins < 720 {
		return 5 // 11:30
	}
	if mins < 780 {
		return -1 // 午休
	}
	if mins < 900 { // 13:00~14:59
		off := (mins - 780) / 30
		if off > 3 {
			off = 3
		}
		return 6 + off
	}
	return 10 // 15:00 收盘集合竞价
}

// orderFlowHeatFmtAmount 金额格式化：≥1亿 显示 X.XX亿，否则 X.X万
func orderFlowHeatFmtAmount(v float64) string {
	if v >= 1e8 {
		return fmt.Sprintf("%.2f亿", v/1e8)
	}
	return fmt.Sprintf("%.1f万", v/1e4)
}

// OrderFlowHeatmapDayData 单个交易日的时段净 Delta 矩阵行（md 标签即表格列名）
type OrderFlowHeatmapDayData struct {
	Date         string `md:"日期"`
	AuctionOpen  string `md:"09:25开盘成交额"`
	S0930        string `md:"09:30-10:00"`
	S1000        string `md:"10:00-10:30"`
	S1030        string `md:"10:30-11:00"`
	S1100        string `md:"11:00-11:30"`
	S1130        string `md:"11:30-12:00"`
	S1300        string `md:"13:00-13:30"`
	S1330        string `md:"13:30-14:00"`
	S1400        string `md:"14:00-14:30"`
	S1430        string `md:"14:30-15:00"`
	AuctionClose string `md:"15:00收盘成交额"`
	DayTotal     string `md:"当日净量(手)"`
	DayBigNet    string `md:"当日大单净额"`
}

// getOrderFlowHeatmapRows 从本地缓存聚合某股票最近 N 个交易日的时段矩阵；无数据返回 nil
func getOrderFlowHeatmapRows(stockCode string, days int) []OrderFlowHeatmapDayData {
	if db.Dao == nil {
		return nil
	}
	codeKey := orderFlowCacheCodeKey(stockCode)
	rows, dates, err := db.GetStockOrderFlowRecentDays(codeKey, days)
	if err != nil || len(dates) == 0 {
		return nil
	}
	// 按日期分桶聚合
	type dayAgg struct {
		slotDelta     [orderFlowHeatBucketCount]int64
		slotAmount    [orderFlowHeatBucketCount]float64
		slotBuyAmt    [orderFlowHeatBucketCount]float64
		slotSellAmt   [orderFlowHeatBucketCount]float64
		totalDelta    int64
		dayBuyAmount  float64
		daySellAmount float64
	}
	byDate := make(map[string]*dayAgg, len(dates))
	for _, r := range rows {
		idx := orderFlowHeatSlotIdx(r.Minute)
		if idx < 0 {
			continue
		}
		agg, ok := byDate[r.TradeDate]
		if !ok {
			agg = &dayAgg{}
			byDate[r.TradeDate] = agg
		}
		agg.slotDelta[idx] += r.Delta
		agg.slotAmount[idx] += r.Amount
		agg.slotBuyAmt[idx] += r.BigBuyAmount // 仅大单金额，用于净额估算参考（非全量买卖金额）
		agg.slotSellAmt[idx] += r.BigSellAmount
		agg.totalDelta += r.Delta
	}
	var out []OrderFlowHeatmapDayData
	for _, d := range dates {
		agg, ok := byDate[d]
		if !ok {
			continue
		}
		row := OrderFlowHeatmapDayData{Date: d}
		// 竞价两列显示成交额
		row.AuctionOpen = orderFlowHeatFmtAmount(agg.slotAmount[0])
		row.AuctionClose = orderFlowHeatFmtAmount(agg.slotAmount[10])
		// 连续竞价列显示净 Delta（手）
		slotStr := [orderFlowHeatBucketCount]string{}
		for i := 1; i <= 9; i++ {
			slotStr[i] = fmt.Sprintf("%d手", agg.slotDelta[i]/100)
		}
		row.S0930, row.S1000, row.S1030, row.S1100, row.S1130 = slotStr[1], slotStr[2], slotStr[3], slotStr[4], slotStr[5]
		row.S1300, row.S1330, row.S1400, row.S1430 = slotStr[6], slotStr[7], slotStr[8], slotStr[9]
		row.DayTotal = fmt.Sprintf("%d手", agg.totalDelta/100)
		// 当日大单净额：大单买金额 − 大单卖金额（缓存未存全量买卖金额，用大单口径）
		var bigBuy, bigSell float64
		for i := 0; i < orderFlowHeatBucketCount; i++ {
			bigBuy += agg.slotBuyAmt[i]
			bigSell += agg.slotSellAmt[i]
		}
		row.DayBigNet = orderFlowHeatFmtAmount(bigBuy - bigSell)
		out = append(out, row)
	}
	return out
}

// OrderFlowHeatmapMarkdown 输出某股票最近 N 个缓存交易日的订单流时段热力图 Markdown 段落。
// 数据层 OpenAI 工具与 agent 层 eino 工具共用此实现，保证口径（时段分桶/格式化/无缓存提示）一致。
// days<=0 取默认 10，上限 30。
func OrderFlowHeatmapMarkdown(stockCode string, days int) string {
	if days <= 0 {
		days = 10
	}
	if days > 30 {
		days = 30
	}
	rows := getOrderFlowHeatmapRows(stockCode, days)
	if len(rows) == 0 {
		return stockCode + "：本地订单流缓存无数据。请先在K线图弹窗展开「订单流」窗格加载该股数据后再查询（缓存按交易日持久化）。" +
			"也可改用 GetStockOrderFlow/GetAllTransactionData 实时拉取逐笔明细。"
	}
	var sb strings.Builder
	sb.WriteString(util.MarkdownTableWithTitle(fmt.Sprintf("%s 订单流时段热力图（净Delta，近%d个缓存交易日）", stockCode, len(rows)), rows))
	sb.WriteString("\n口径说明：连续竞价列=该时段主动买量−主动卖量（手，1手=100股，正值=净买入）；")
	sb.WriteString("集合竞价两列为撮合成交（无主动方向），显示成交额；当日大单净额=大单买金额−大单卖金额（大单口径）。\n")
	return sb.String()
}

func handleGetOrderFlowHeatmap(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetOrderFlowHeatmap", funcArguments)
	codes := stockdata.ParseStockCodesFromToolArgs(funcArguments, "stockCode")
	if len(codes) == 0 {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments,
			"参数 stockCode 或 stockCodes 不能为空，请传入股票代码（多只可用英文逗号分隔）。")
		return nil
	}
	days := macIntArg(funcArguments, "days", 10, 30)
	md := stockdata.ParallelStockToolSections(codes, func(stockCode string) string {
		return OrderFlowHeatmapMarkdown(stockCode, days)
	})
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, md)
	logger.SugaredLogger.Debugf("GetOrderFlowHeatmap handled: codes=%v days=%d", codes, days)
	return nil
}

// ---------- StockOrderFlowReportMarkdown：个股订单流报告（单股指定交易日） ----------

// stockOrderFlowReportPhaseNames 分时段报告固定时段顺序（与 A 股交易时段一致）。
var stockOrderFlowReportPhaseNames = []string{
	"集合竞价(09:25)",
	"开盘30分钟(09:30-10:00)",
	"上午中段(10:00-11:00)",
	"上午尾段(11:00-11:30)",
	"午后开盘(13:00-13:30)",
	"午后中段(13:30-14:30)",
	"尾盘30分钟(14:30-15:00)",
}

type stockOrderFlowPhaseStat struct {
	Name      string
	BuyVol    int64
	SellVol   int64
	Delta     int64
	BigNet    float64
	Amount    float64
	TickCount int
}

func stockOrderFlowParseHHMM(ts string) int {
	var h, m int
	if _, err := fmt.Sscanf(strings.TrimSpace(ts), "%d:%d", &h, &m); err != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return -1
	}
	return h*60 + m
}

func stockOrderFlowPhaseName(mins int) string {
	switch {
	case mins >= 9*60+15 && mins < 9*60+30:
		return "集合竞价(09:25)"
	case mins >= 9*60+30 && mins < 10*60:
		return "开盘30分钟(09:30-10:00)"
	case mins >= 10*60 && mins < 11*60:
		return "上午中段(10:00-11:00)"
	case mins >= 11*60 && mins <= 11*60+30:
		return "上午尾段(11:00-11:30)"
	case mins >= 13*60 && mins < 13*60+30:
		return "午后开盘(13:00-13:30)"
	case mins >= 13*60+30 && mins < 14*60+30:
		return "午后中段(13:30-14:30)"
	case mins >= 14*60+30 && mins <= 15*60:
		return "尾盘30分钟(14:30-15:00)"
	}
	return ""
}

func formatOrderFlowMoney(v float64) string {
	sign := ""
	if v < 0 {
		sign = "-"
		v = math.Abs(v)
	}
	if v >= 1e8 {
		return fmt.Sprintf("%s%.2f亿元", sign, v/1e8)
	}
	return fmt.Sprintf("%s%.1f万元", sign, v/1e4)
}

// StockOrderFlowReportMarkdown 输出单只 A 股指定交易日的个股订单流报告 Markdown。
// 数据源：GetStockOrderFlow（当日实时逐笔 / 历史缓存或历史逐笔），口径与日报/前端订单流一致。
// stockCode 支持 600519.SH/000001 等；tradeDate 为空默认当日，历史日期格式 YYYY-MM-DD。
func StockOrderFlowReportMarkdown(stockCode, tradeDate string) string {
	code := strings.TrimSpace(stockCode)
	if code == "" {
		return "请提供股票代码 stockCode（如 600519.SH）"
	}
	dateLabel := strings.TrimSpace(tradeDate)
	if dateLabel == "" {
		dateLabel = time.Now().Format("2006-01-02")
	}
	api := NewTdxKLineApi()
	res, err := api.GetStockOrderFlow(code, tradeDate)
	if err != nil {
		if errors.Is(err, ErrOrderFlowNoTransactions) {
			return fmt.Sprintf("%s %s：暂无逐笔成交数据（可能停牌、当日未交易或非交易日）。", code, dateLabel)
		}
		return fmt.Sprintf("%s %s 个股订单流报告获取失败：%v", code, dateLabel, err)
	}
	if res == nil || len(res.Minutes) == 0 {
		return fmt.Sprintf("%s %s：暂无逐笔成交数据（可能停牌、当日未交易或非交易日）。", code, dateLabel)
	}
	date := res.TradeDate
	if date == "" {
		date = dateLabel
	}
	name := ""
	if row, err := db.GetOrderFlowMarketDailyByStock(date, code); err == nil && row != nil {
		name = row.StockName
	}

	var totalAmount float64
	var tickCount int64
	phaseStats := make(map[string]*stockOrderFlowPhaseStat, len(stockOrderFlowReportPhaseNames))
	for _, n := range stockOrderFlowReportPhaseNames {
		phaseStats[n] = &stockOrderFlowPhaseStat{Name: n}
	}
	peak := res.Minutes[0]
	trough := res.Minutes[0]
	var maxBigNetMin, minBigNetMin *stockdata.StockOrderFlowMinute
	var maxBigNet, minBigNet float64
	for i := range res.Minutes {
		m := &res.Minutes[i]
		totalAmount += m.Amount
		tickCount += int64(m.TickCount)
		if mins := stockOrderFlowParseHHMM(m.Time); mins >= 0 {
			if st := phaseStats[stockOrderFlowPhaseName(mins)]; st != nil {
				st.BuyVol += m.BuyVol
				st.SellVol += m.SellVol
				st.Delta += m.Delta
				st.BigNet += m.BigBuyAmount - m.BigSellAmount
				st.Amount += m.Amount
				st.TickCount += m.TickCount
			}
		}
		if m.CumDelta > peak.CumDelta {
			peak = *m
		}
		if m.CumDelta < trough.CumDelta {
			trough = *m
		}
		bn := m.BigBuyAmount - m.BigSellAmount
		if i == 0 || bn > maxBigNet {
			maxBigNet = bn
			copy := *m
			maxBigNetMin = &copy
		}
		if i == 0 || bn < minBigNet {
			minBigNet = bn
			copy := *m
			minBigNetMin = &copy
		}
	}
	bigNet := res.BigBuyAmount - res.BigSellAmount
	delta := res.BuyTotal - res.SellTotal
	bigRatio := 0.0
	if totalAmount > 0 {
		bigRatio = bigNet / totalAmount * 100
	}
	activeVol := res.BuyTotal + res.SellTotal
	buyPct := 0.0
	if activeVol > 0 {
		buyPct = float64(res.BuyTotal) / float64(activeVol) * 100
	}
	endCum := res.Minutes[len(res.Minutes)-1].CumDelta

	title := fmt.Sprintf("%s 订单流报告（%s）", code, date)
	if name != "" {
		title = fmt.Sprintf("%s %s 订单流报告（%s）", code, name, date)
	}
	var sb strings.Builder
	sb.WriteString("# " + title + "\n\n")

	sb.WriteString("## 一、当日汇总\n\n")
	sb.WriteString("| 指标 | 数值 |\n| --- | ---: |\n")
	sb.WriteString(fmt.Sprintf("| 主动买量 | %d 手 |\n", res.BuyTotal))
	sb.WriteString(fmt.Sprintf("| 主动卖量 | %d 手 |\n", res.SellTotal))
	sb.WriteString(fmt.Sprintf("| 净主动量(Delta) | %d 手 |\n", delta))
	sb.WriteString(fmt.Sprintf("| 主动买占比 | %.1f%% |\n", buyPct))
	sb.WriteString(fmt.Sprintf("| 总成交额 | %s |\n", formatOrderFlowMoney(totalAmount)))
	sb.WriteString(fmt.Sprintf("| 成交笔数 | %d |\n", tickCount))
	sb.WriteString(fmt.Sprintf("| 大单买入额 | %s |\n", formatOrderFlowMoney(res.BigBuyAmount)))
	sb.WriteString(fmt.Sprintf("| 大单卖出额 | %s |\n", formatOrderFlowMoney(res.BigSellAmount)))
	sb.WriteString(fmt.Sprintf("| 大单净买额 | %s |\n", formatOrderFlowMoney(bigNet)))
	sb.WriteString(fmt.Sprintf("| 吸筹强度(大单净买/成交额) | %.1f%% |\n", bigRatio))
	sb.WriteString(fmt.Sprintf("| 大单买笔数/卖笔数 | %d / %d |\n\n", res.BigBuyTotal, res.BigSellTotal))

	sb.WriteString("## 二、分时段订单流\n\n")
	sb.WriteString("| 时段 | 主动买量(手) | 主动卖量(手) | 净主动量(手) | 大单净买(万) | 成交额(万) | 成交笔数 |\n")
	sb.WriteString("| --- | ---: | ---: | ---: | ---: | ---: | ---: |\n")
	for _, n := range stockOrderFlowReportPhaseNames {
		st := phaseStats[n]
		sb.WriteString(fmt.Sprintf("| %s | %d | %d | %d | %.0f | %.0f | %d |\n",
			st.Name, st.BuyVol, st.SellVol, st.Delta, st.BigNet/1e4, st.Amount/1e4, st.TickCount))
	}
	sb.WriteString("\n")

	sb.WriteString("## 三、盘中资金流向关键点\n\n")
	sb.WriteString(fmt.Sprintf("- 累计 Delta 峰值：%d 手（%s）；谷值：%d 手（%s）；收盘累计：%d 手。\n",
		peak.CumDelta, peak.Time, trough.CumDelta, trough.Time, endCum))
	if maxBigNetMin != nil && maxBigNet > 0 {
		sb.WriteString(fmt.Sprintf("- 大单净流入最集中分钟：%s（+%s）。\n", maxBigNetMin.Time, formatOrderFlowMoney(maxBigNet)))
	}
	if minBigNetMin != nil && minBigNet < 0 {
		sb.WriteString(fmt.Sprintf("- 大单净流出最集中分钟：%s（-%s）。\n", minBigNetMin.Time, formatOrderFlowMoney(math.Abs(minBigNet))))
	}
	sb.WriteString("\n")

	sb.WriteString("## 四、规则引擎信号解读\n\n")
	if activeVol > 0 {
		switch {
		case buyPct >= 55:
			sb.WriteString(fmt.Sprintf("- 主动买卖结构：主动买占比 %.1f%%，盘面主动买盘明显占优。\n", buyPct))
		case buyPct <= 45:
			sb.WriteString(fmt.Sprintf("- 主动买卖结构：主动买占比 %.1f%%，盘面主动卖盘明显占优。\n", buyPct))
		default:
			sb.WriteString(fmt.Sprintf("- 主动买卖结构：主动买占比 %.1f%%，多空力量相对均衡。\n", buyPct))
		}
	}
	if totalAmount > 0 {
		switch {
		case bigRatio >= 8:
			sb.WriteString(fmt.Sprintf("- 大单资金：大单净买 %s，占成交额 %.1f%%（≥8%%），属于显著吸筹/大单净流入。\n", formatOrderFlowMoney(bigNet), bigRatio))
		case bigRatio > 1:
			sb.WriteString(fmt.Sprintf("- 大单资金：大单净买 %s，占成交额 %.1f%%，大单资金温和流入。\n", formatOrderFlowMoney(bigNet), bigRatio))
		case bigRatio <= -8:
			sb.WriteString(fmt.Sprintf("- 大单资金：大单净卖 %s，占成交额 %.1f%%（≤-8%%），属于明显出货/抛压。\n", formatOrderFlowMoney(math.Abs(bigNet)), bigRatio))
		case bigRatio < -1:
			sb.WriteString(fmt.Sprintf("- 大单资金：大单净卖 %s，占成交额 %.1f%%，大单资金温和流出。\n", formatOrderFlowMoney(math.Abs(bigNet)), bigRatio))
		default:
			sb.WriteString(fmt.Sprintf("- 大单资金：大单净额占成交额 %.1f%%，大单资金基本平衡。\n", bigRatio))
		}
	}
	if openSt := phaseStats[stockOrderFlowReportPhaseNames[1]]; openSt != nil {
		if tailSt := phaseStats[stockOrderFlowReportPhaseNames[6]]; tailSt != nil {
			sb.WriteString(fmt.Sprintf("- 盘中节奏：开盘30分钟净主动量 %d 手、大单净买 %.0f 万；尾盘30分钟净主动量 %d 手、大单净买 %.0f 万。\n",
				openSt.Delta, openSt.BigNet/1e4, tailSt.Delta, tailSt.BigNet/1e4))
		}
	}
	sb.WriteString("\n")
	sb.WriteString("口径说明：数据来自通达信逐笔成交主动买卖聚合；Delta=主动买量−主动卖量（手）；大单阈值按该股近20日均单笔成交额×2动态计算（下限1万元，无历史回退50万元）；大单净买额=大单主动买额−大单主动卖额；吸筹强度=大单净买额/总成交额。\n")
	if date == time.Now().Format("2006-01-02") {
		sb.WriteString("注意：当日为盘中/最新实时逐笔聚合结果，数据会随交易进行变化。\n")
	}
	sb.WriteString("本报告由规则引擎生成，仅供研究参考，不构成投资建议。\n")
	return sb.String()
}

func handleGetStockOrderFlowReport(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetStockOrderFlowReport", funcArguments)
	codes := stockdata.ParseStockCodesFromToolArgs(funcArguments, "stockCode")
	if len(codes) == 0 {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments,
			"参数 stockCode 或 stockCodes 不能为空，请传入股票代码（多只可用英文逗号分隔）。")
		return nil
	}
	date := strings.TrimSpace(gjson.Get(funcArguments, "date").String())
	md := stockdata.ParallelStockToolSections(codes, func(stockCode string) string {
		return StockOrderFlowReportMarkdown(stockCode, date)
	})
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, md)
	logger.SugaredLogger.Debugf("GetStockOrderFlowReport handled: codes=%v date=%s", codes, date)
	return nil
}

func init() {
	toolsapi.RegisterToolHandler("GetOrderFlowHeatmap", handleGetOrderFlowHeatmap)
	toolsapi.RegisterToolHandler("GetStockOrderFlowReport", handleGetStockOrderFlowReport)
}
