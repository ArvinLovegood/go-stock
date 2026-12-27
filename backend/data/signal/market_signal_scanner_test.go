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
