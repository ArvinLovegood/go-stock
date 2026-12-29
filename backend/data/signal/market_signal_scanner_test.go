package signal

import (
	"testing"
	"time"

	stockdata "go-stock/backend/data"
)

func TestDropFormingMarketRowsWeekly(t *testing.T) {
	cst := time.FixedZone("CST", 8*3600)
	rows := []stockdata.KLineData{{Day: "2026-12-18"}, {Day: "2026-12-25"}}

	fridayBefore := time.Date(2026, 12, 25, 14, 59, 0, 0, cst)
	if got := dropFormingMarketRows(rows, "102", fridayBefore); len(got) != 1 {
		t.Fatalf("周五收盘前应丢掉当周周线, got %d", len(got))
	}

	fridayAfter := time.Date(2026, 12, 25, 15, 0, 0, 0, cst)
	if got := dropFormingMarketRows(rows, "102", fridayAfter); len(got) != 2 {
		t.Fatalf("周五收盘后应保留当周周线, got %d", len(got))
	}

	monday := time.Date(2026, 12, 28, 10, 0, 0, 0, cst)
	if got := dropFormingMarketRows(rows, "102", monday); len(got) != 2 {
		t.Fatalf("下周一应保留上周五已收盘周线, got %d", len(got))
	}
}

func TestWaveTrendExtremeSide(t *testing.T) {
	if got := waveTrendExtremeSide([]float64{-60, -56}, []float64{-58, -57}, 1, 53); got != "buy" {
		t.Fatalf("超卖金叉应为 buy, got %s", got)
	}
	if got := waveTrendExtremeSide([]float64{58, 56}, []float64{55, 57}, 1, 53); got != "sell" {
		t.Fatalf("超买死叉应为 sell, got %s", got)
	}
	if got := waveTrendExtremeSide([]float64{-40, -30}, []float64{-42, -35}, 1, 53); got != "" {
		t.Fatalf("区内外未交叉应为空, got %s", got)
	}
}

func TestBuySellWaveTrendRouteOptional(t *testing.T) {
	n := 80
	highs := make([]float64, n)
	lows := make([]float64, n)
	closes := make([]float64, n)
	vols := make([]float64, n)
	for i := 0; i < n; i++ {
		if i < 40 {
			closes[i] = 100
		} else if i < 55 {
			closes[i] = 100 - float64(i-40)*8
		} else {
			closes[i] = 20 + float64(i-55)*3
		}
		if i < 55 {
			highs[i] = closes[i] + 0.4
			lows[i] = closes[i] - 1.8
		} else {
			highs[i] = closes[i] + 1.8
			lows[i] = closes[i] - 0.4
		}
		vols[i] = 1000 + float64(i%5)*200
	}
	allBuys, allSells := BuySellPointsValues(highs, lows, closes, vols, &BuySellPointsOptions{
		MinScore: 1, MinGroups: 1, Intraday: true,
	})
	for _, p := range append(allBuys, allSells...) {
		for _, r := range p.Reasons {
			if r == "WT超卖金叉" || r == "WT超买死叉" {
				t.Fatalf("默认 15 路不应含 WaveTrend, reasons=%v", p.Reasons)
			}
		}
	}
	buys, sells := BuySellPointsValues(highs, lows, closes, vols, &BuySellPointsOptions{
		MinScore: 1, MinGroups: 1, Intraday: true,
		Routes: []string{"waveTrend"}, Mode: "any",
	})
	if len(buys)+len(sells) == 0 {
		t.Fatal("急跌后反弹应出现 WaveTrend 极值交叉")
	}
	hasBuy := false
	for _, p := range append(buys, sells...) {
		for _, r := range p.Reasons {
			if r != "WT超卖金叉" && r != "WT超买死叉" {
				t.Fatalf("只勾选 waveTrend 时不应混入其他理由: %v", p.Reasons)
			}
			if r == "WT超卖金叉" {
				hasBuy = true
			}
		}
	}
	if !hasBuy {
		t.Fatal("应变出 WT超卖金叉")
	}
}

func TestCollectWindowHitsRoutes(t *testing.T) {
	hits := make([][]signalHit, 3)
	hits[2] = []signalHit{
		{0, "RSI上穿30", 1, "rsiCross"},
		{1, "MACD金叉", 1, "macdCross"},
		{0, "BIAS超卖回升", 1, ""},
	}
	all := collectWindowHits(hits, 2, 1, nil)
	if all.score != 3 || all.groups != 2 {
		t.Fatalf("空路由应保留扩展维度, score=%v groups=%d", all.score, all.groups)
	}
	onlyRsi := collectWindowHits(hits, 2, 1, map[string]bool{"rsiCross": true})
	if onlyRsi.score != 1 || !onlyRsi.routes["rsiCross"] || onlyRsi.routes["macdCross"] {
		t.Fatalf("指定路由应丢掉未选路由和扩展维度, %+v", onlyRsi)
	}
}
