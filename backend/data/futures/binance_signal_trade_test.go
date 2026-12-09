package futures

import "testing"

func TestBinanceCalcQtyFloorsToStep(t *testing.T) {
	spec := &BinanceSymbolSpec{Symbol: "BTCUSDT", StepSize: 0.001, MinQty: 0.001, MinNotional: 5, QuantityPrecision: 3}
	sz, err := binanceCalcQty(100, 50000, spec)
	if err != nil {
		t.Fatal(err)
	}
	if sz != "0.002" {
		t.Fatalf("got %s", sz)
	}
	if _, err := binanceCalcQty(10, 50000, spec); err == nil || !isBinanceBelowMin(err) {
		t.Fatalf("expected below min, err=%v", err)
	}
}

func TestBinanceTriggerPricesLong(t *testing.T) {
	cfg := binanceTPSLConf{Enable: true, Mode: "fixed", TpPct: 10, SlPct: 5}
	tp, sl := binanceTriggerPrices("buy", 100, 10, cfg, 0, nil)
	if tp != "101.00000000" || sl != "99.50000000" {
		t.Fatalf("tp=%s sl=%s", tp, sl)
	}
	tp, sl = binanceTriggerPrices("sell", 100, 10, cfg, 0, nil)
	if tp != "99.00000000" || sl != "100.50000000" {
		t.Fatalf("short tp=%s sl=%s", tp, sl)
	}
	if tp, sl := binanceTriggerPrices("buy", 100, 0, cfg, 0, nil); tp != "" || sl != "" {
		t.Fatalf("unknown leverage should not attach stops, tp=%s sl=%s", tp, sl)
	}
}

func TestBinancePositionSameDirection(t *testing.T) {
	if !binancePositionSameDirection("LONG", 1, "buy") || binancePositionSameDirection("LONG", 1, "sell") {
		t.Fatal("long")
	}
	if !binancePositionSameDirection("SHORT", -1, "sell") || binancePositionSameDirection("SHORT", -1, "buy") {
		t.Fatal("short")
	}
	if !binancePositionSameDirection("BOTH", -2, "sell") || binancePositionSameDirection("BOTH", -2, "buy") {
		t.Fatal("one-way short")
	}
}

func TestBinanceClampLever(t *testing.T) {
	spec := &BinanceSymbolSpec{MaxLeverage: 20}
	if got := binanceClampLever("50", spec); got != "20" {
		t.Fatalf("got %s", got)
	}
}
