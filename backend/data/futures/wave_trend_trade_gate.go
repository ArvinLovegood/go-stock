package futures

import (
	"fmt"
	"strings"

	"go-stock/backend/models"
)

// waveTrendCandle 是 MA144 开仓过滤用的已收盘 K 线。
type waveTrendCandle struct {
	tsSec   int64
	close   float64
	confirm bool
}

// isWaveTrendOnlyDetail 判断信号说明是否只有 WaveTrend 极值交叉。
// 这类信号仍要上报，反向平仓依赖它；MA144 只拦截开新仓。
func isWaveTrendOnlyDetail(detail string) bool {
	detail = strings.TrimSpace(detail)
	if detail == "" {
		return false
	}
	parts := strings.FieldsFunc(detail, func(r rune) bool {
		return r == ',' || r == '，' || r == '/' || r == '|' || r == '+' || r == '、'
	})
	if len(parts) == 0 {
		return false
	}
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "WT超卖金叉" && part != "WT超买死叉" {
			return false
		}
	}
	return true
}

// closesThroughBar 取信号所在已收盘 K 线及之前的收盘价。
// 找不到信号 K 线时退回最近一根已收盘 K 线，避免用未收盘价判断。
func closesThroughBar(rows []waveTrendCandle, barTime int64) ([]float64, float64, bool) {
	closes := make([]float64, 0, len(rows))
	var px float64
	found := false
	for _, row := range rows {
		if !row.confirm || !(row.close > 0) {
			continue
		}
		if barTime > 0 && row.tsSec > barTime {
			break
		}
		closes = append(closes, row.close)
		px = row.close
		if barTime > 0 && row.tsSec == barTime {
			found = true
		}
	}
	if len(closes) < 144 || !(px > 0) {
		return nil, 0, false
	}
	if barTime > 0 && !found {
		// 信号 K 线不在返回序列里时，不用更晚的收盘价替代。
		return nil, 0, false
	}
	return closes, px, true
}

func smaLast(closes []float64, n int) (float64, bool) {
	if n <= 0 || len(closes) < n {
		return 0, false
	}
	sum := 0.0
	for _, v := range closes[len(closes)-n:] {
		if !(v > 0) {
			return 0, false
		}
		sum += v
	}
	return sum / float64(n), true
}

// waveTrendMA144SideBlock 只决定能不能开新仓。
// 买：信号收盘须在 MA144 上方；卖：须在 MA144 下方。数据不足时拒绝开仓。
func waveTrendMA144SideBlock(kind string, px float64, closes []float64) string {
	ma, ok := smaLast(closes, 144)
	if !ok || !(ma > 0) || !(px > 0) {
		return "WaveTrend 开仓缺少 MA144，暂不开仓"
	}
	if kind == "buy" && px < ma {
		return fmt.Sprintf("WaveTrend 逆势：收盘 %.6g 低于 MA144 %.6g，只平不开多", px, ma)
	}
	if kind == "sell" && px > ma {
		return fmt.Sprintf("WaveTrend 逆势：收盘 %.6g 高于 MA144 %.6g，只平不开空", px, ma)
	}
	return ""
}

func waveTrendMA144OpenBlock(detail, kind string, rows []waveTrendCandle, barTime int64) string {
	if !isWaveTrendOnlyDetail(detail) {
		return ""
	}
	closes, px, ok := closesThroughBar(rows, barTime)
	if !ok {
		return "WaveTrend 开仓 MA144 数据不足，暂不开仓"
	}
	return waveTrendMA144SideBlock(kind, px, closes)
}

func okxWaveTrendCandles(instId, klt string) []waveTrendCandle {
	bar := okxBarFromKlt(klt)
	if bar == "" {
		return nil
	}
	rows := GetOKXCandles(instId, bar, 200, 0)
	out := make([]waveTrendCandle, 0, len(rows))
	for _, row := range rows {
		out = append(out, waveTrendCandle{tsSec: row.Ts / 1000, close: row.Close, confirm: row.Confirm})
	}
	return out
}

func binanceWaveTrendCandles(simulated bool, symbol, klt string) []waveTrendCandle {
	bar := okxBarFromKlt(klt)
	if bar == "" {
		return nil
	}
	rows := GetBinanceCandleListForEnv(simulated, symbol, bar, 200)
	out := make([]waveTrendCandle, 0, len(rows))
	for _, row := range rows {
		out = append(out, waveTrendCandle{tsSec: row.Ts / 1000, close: row.Close, confirm: row.Confirm})
	}
	return out
}

func okxWaveTrendMA144OpenBlock(r models.SignalRecord, instId string) string {
	if !isWaveTrendOnlyDetail(r.Detail) {
		return ""
	}
	return waveTrendMA144OpenBlock(r.Detail, r.Kind, okxWaveTrendCandles(instId, r.Klt), r.BarTime)
}

func binanceWaveTrendMA144OpenBlock(r models.SignalRecord, symbol string, simulated bool) string {
	if !isWaveTrendOnlyDetail(r.Detail) {
		return ""
	}
	return waveTrendMA144OpenBlock(r.Detail, r.Kind, binanceWaveTrendCandles(simulated, symbol, r.Klt), r.BarTime)
}
