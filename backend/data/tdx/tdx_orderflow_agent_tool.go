package tdx

import (
	"fmt"
	stockdata "go-stock/backend/data"
	toolkit "go-stock/backend/data/toolkit"
	toolsapi "go-stock/backend/data/tools"
	"go-stock/backend/db"
	"go-stock/backend/logger"
	"go-stock/backend/util"
	"strings"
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
	Date          string `md:"日期"`
	AuctionOpen   string `md:"09:25开盘成交额"`
	S0930         string `md:"09:30-10:00"`
	S1000         string `md:"10:00-10:30"`
	S1030         string `md:"10:30-11:00"`
	S1100         string `md:"11:00-11:30"`
	S1130         string `md:"11:30-12:00"`
	S1300         string `md:"13:00-13:30"`
	S1330         string `md:"13:30-14:00"`
	S1400         string `md:"14:00-14:30"`
	S1430         string `md:"14:30-15:00"`
	AuctionClose  string `md:"15:00收盘成交额"`
	DayTotal      string `md:"当日净量(手)"`
	DayBigNet     string `md:"当日大单净额"`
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
		slotDelta    [orderFlowHeatBucketCount]int64
		slotAmount   [orderFlowHeatBucketCount]float64
		slotBuyAmt   [orderFlowHeatBucketCount]float64
		slotSellAmt  [orderFlowHeatBucketCount]float64
		totalDelta   int64
		dayBuyAmount float64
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
	})
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, md)
	logger.SugaredLogger.Debugf("GetOrderFlowHeatmap handled: codes=%v days=%d", codes, days)
	return nil
}

func init() {
	toolsapi.RegisterToolHandler("GetOrderFlowHeatmap", handleGetOrderFlowHeatmap)
}
