package signal

/**
 * 全市场 WaveTrend(10,21,4) 极值扫描器（TDX 数据源）。
 *
 * 只保留最新已收盘 K 线上 WT1 落在极值区的股票：
 *  - 超卖：WT1 <= -level（默认 -53，可选 -60）
 *  - 超买：WT1 >= +level
 * CrossOnly 时进一步要求该极值区内刚发生交叉：超卖区 WT1 上穿 WT2，或超买区 WT1 下穿 WT2。
 * 每条命中附带 WT1 斜率形态，以及恐慌底、扫低收回、结构转多等反弹共振。
 */

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	stockdata "go-stock/backend/data"
	stockcode "go-stock/backend/data/code"
	toolkit "go-stock/backend/data/toolkit"
	"go-stock/backend/logger"
)

const (
	waveTrendScanLimit   = 200
	waveTrendScanMinBars = 80
	waveTrendDefaultLvl  = 53.0
)

// WaveTrendHit 单条极值命中
type WaveTrendHit struct {
	StockCode    string   `json:"stockCode"`
	Code         string   `json:"code"`
	Name         string   `json:"name"`
	Market       string   `json:"market"`
	Klt          string   `json:"klt"`
	WT1          float64  `json:"wt1"`
	WT2          float64  `json:"wt2"`
	Zone         string   `json:"zone"` // oversold / overbought
	Level        float64  `json:"level"`
	Extreme      bool     `json:"extreme"` // |WT1| >= 60
	Cross        string   `json:"cross"`   // golden / death / none
	ZoneBars     int      `json:"zoneBars"`
	ZoneStart    string   `json:"zoneStart"`
	Close        float64  `json:"close"`
	Pct          float64  `json:"pct"`
	Day          string   `json:"day"`
	Bars         int      `json:"bars"`
	Slope        float64  `json:"slope"`        // 最新 WT1 斜率：WT1[t]-WT1[t-1]
	Turn         string   `json:"turn"`         // flat / turnUp / secondTurnUp / none
	Drawdown     float64  `json:"drawdown"`     // 近 20 根最高价到最新收盘的回撤%
	NewLow       bool     `json:"newLow"`       // 最新收盘仍是近 10 根最低收盘
	VolRatio     float64  `json:"volRatio"`     // 最新成交量 / 前 20 根均量
	Confirms     []string `json:"confirms"`     // 反弹共振标签
	ConfirmCount int      `json:"confirmCount"` // 共振项数
	ReboundScore int      `json:"reboundScore"` // 超卖反弹观察分，越高越靠前
}

// WaveTrendScanCallbacks 扫描事件回调
type WaveTrendScanCallbacks struct {
	OnProgress func(stockdata.WaveTrendScanProgress)
	OnHit      func(WaveTrendHit)
}

type waveTrendScanner struct {
	mu       sync.Mutex
	running  bool
	cancel   context.CancelFunc
	progress stockdata.WaveTrendScanProgress
}

var waveTrendScannerInst = &waveTrendScanner{}

// StartWaveTrendScan 启动全市场 WaveTrend 极值扫描
func StartWaveTrendScan(req stockdata.WaveTrendScanRequest, cbs WaveTrendScanCallbacks) error {
	s := waveTrendScannerInst
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return fmt.Errorf("扫描正在进行中，请先停止或等待完成")
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.running = true
	s.cancel = cancel
	s.progress = stockdata.WaveTrendScanProgress{
		Running:   true,
		StartedAt: time.Now().UnixMilli(),
	}
	s.mu.Unlock()

	go s.run(ctx, req, cbs)
	return nil
}

// StopWaveTrendScan 停止扫描
func StopWaveTrendScan() {
	s := waveTrendScannerInst
	s.mu.Lock()
	if s.cancel != nil {
		s.cancel()
	}
	s.mu.Unlock()
}

// GetWaveTrendScanStatus 查询扫描进度快照
func GetWaveTrendScanStatus() stockdata.WaveTrendScanProgress {
	s := waveTrendScannerInst
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.progress
}

func waveTrendKlt(klt string) string {
	switch klt {
	case "1", "5", "15", "30", "60", "101", "102":
		return klt
	}
	return "101"
}

func waveTrendLevel(level float64) float64 {
	if level >= 60 {
		return 60
	}
	return waveTrendDefaultLvl
}

func waveTrendSide(side string) string {
	switch strings.ToLower(strings.TrimSpace(side)) {
	case "oversold", "overbought":
		return strings.ToLower(strings.TrimSpace(side))
	}
	return "both"
}

func (s *waveTrendScanner) run(ctx context.Context, req stockdata.WaveTrendScanRequest, cbs WaveTrendScanCallbacks) {
	defer func() {
		if e := recover(); e != nil {
			logger.SugaredLogger.Errorf("WaveTrendScan panic: %v", e)
			s.finish("", fmt.Sprintf("扫描异常: %v", e), cbs)
		}
	}()

	req.Klt = waveTrendKlt(req.Klt)
	req.Level = waveTrendLevel(req.Level)
	req.Side = waveTrendSide(req.Side)

	list := stockdata.TdxAllStockList()
	if list == nil || len(*list) == 0 {
		s.finish("通达信未返回股票列表（可能行情主站不可达）", "", cbs)
		return
	}

	want := map[string]bool{}
	for _, m := range req.Markets {
		m = strings.ToUpper(strings.TrimSpace(m))
		if m == "SH" || m == "SZ" || m == "BJ" {
			want[m] = true
		}
	}
	boards := map[string]bool{}
	for _, b := range req.Boards {
		b = strings.ToLower(strings.TrimSpace(b))
		if b == "main" || b == "gem" || b == "star" || b == "bj" {
			boards[b] = true
		}
	}
	var stocks []stockdata.TdxStockBasic
	for _, it := range *list {
		if !stockdata.IsAShareStock(it) {
			continue
		}
		if len(boards) > 0 && !boards[stockdata.BoardOfStock(it)] {
			continue
		}
		if len(want) == 0 || want[it.Market] {
			stocks = append(stocks, it)
		}
	}
	if len(stocks) == 0 {
		s.finish("所选市场范围内没有股票", "", cbs)
		return
	}

	s.mu.Lock()
	s.progress.Total = len(stocks)
	s.mu.Unlock()

	lastEmit := time.Now()
	for idx, st := range stocks {
		select {
		case <-ctx.Done():
			s.finish("", "已手动停止", cbs)
			return
		default:
		}

		s.mu.Lock()
		s.progress.Scanned = idx + 1
		s.progress.Current = fmt.Sprintf("%s %s", st.Name, st.Code)
		s.mu.Unlock()

		now := time.Now()
		if cbs.OnProgress != nil && now.Sub(lastEmit) >= progressEmitThrottle {
			lastEmit = now
			cbs.OnProgress(GetWaveTrendScanStatus())
		}

		s.scanOne(ctx, st, req, cbs)
	}
	s.finish("", "", cbs)
}

func (s *waveTrendScanner) finish(errMsg, stopMsg string, cbs WaveTrendScanCallbacks) {
	s.mu.Lock()
	s.running = false
	s.cancel = nil
	s.progress.Running = false
	s.progress.FinishedAt = time.Now().UnixMilli()
	if errMsg != "" {
		s.progress.Error = errMsg
		logger.SugaredLogger.Errorf("WaveTrendScan 终止: %s", errMsg)
	} else if stopMsg != "" {
		s.progress.Error = stopMsg
	} else {
		logger.SugaredLogger.Infof("WaveTrendScan 完成: 共 %d 只, 命中 %d 条", s.progress.Scanned, s.progress.Hits)
	}
	p := s.progress
	s.mu.Unlock()
	if cbs.OnProgress != nil {
		cbs.OnProgress(p)
	}
}

func (s *waveTrendScanner) scanOne(ctx context.Context, st stockdata.TdxStockBasic, req stockdata.WaveTrendScanRequest, cbs WaveTrendScanCallbacks) {
	select {
	case <-ctx.Done():
		return
	default:
	}

	adjust := "qfq"
	if stockcode.IsOnExchangeFund(st.Code) {
		adjust = "none"
	}
	bars := stockdata.TdxKLineData(st.StockCode, req.Klt, waveTrendScanLimit, adjust)
	if bars == nil || len(*bars) < waveTrendScanMinBars {
		return
	}
	rows := dropFormingMarketRows(*bars, req.Klt, time.Now())
	if len(rows) < waveTrendScanMinBars-1 {
		return
	}
	n := len(rows)
	opens := make([]float64, n)
	highs := make([]float64, n)
	lows := make([]float64, n)
	closes := make([]float64, n)
	vols := make([]float64, n)
	for i, row := range rows {
		op, _ := strconv.ParseFloat(row.Open, 64)
		hi, _ := strconv.ParseFloat(row.High, 64)
		lo, _ := strconv.ParseFloat(row.Low, 64)
		cl, _ := strconv.ParseFloat(row.Close, 64)
		vo, _ := strconv.ParseFloat(row.Volume, 64)
		opens[i], highs[i], lows[i], closes[i], vols[i] = op, hi, lo, cl, vo
	}

	wt1, wt2 := toolkit.WaveTrend(highs, lows, closes, 10, 21, 4)
	hit, ok := toolkit.ClassifyWaveTrendExtreme(wt1, wt2, req.Level, req.Side, req.CrossOnly)
	if !ok {
		return
	}
	turn := toolkit.ClassifyWaveTrendTurn(wt1, hit.Zone)
	rebound := toolkit.MeasureWaveTrendRebound(highs, closes)
	last := n - 1
	pct, _ := strconv.ParseFloat(rows[last].ChangePercent, 64)
	volRatio := toolkit.MeasureWaveTrendVolRatio(vols)
	limitPct := toolkit.WaveTrendLimitPct(st.Name, st.Market, st.Code)
	rebound.Score = toolkit.ScoreWaveTrendRebound(hit.Zone, turn.Kind, hit.Cross, st.Name, hit.WT1, closes[last], pct, rebound.Drawdown, volRatio, limitPct, rebound.NewLow)
	confirm := toolkit.ClassifyReboundConfirms(opens, highs, lows, closes)
	rebound.Score = toolkit.ApplyReboundConfirmScore(rebound.Score, confirm)
	startIdx := last - hit.ZoneBars + 1
	if startIdx < 0 {
		startIdx = 0
	}
	out := WaveTrendHit{
		StockCode:    st.StockCode,
		Code:         st.Code,
		Name:         st.Name,
		Market:       st.Market,
		Klt:          req.Klt,
		WT1:          hit.WT1,
		WT2:          hit.WT2,
		Zone:         hit.Zone,
		Level:        req.Level,
		Extreme:      math.Abs(hit.WT1) >= 60,
		Cross:        hit.Cross,
		ZoneBars:     hit.ZoneBars,
		ZoneStart:    rows[startIdx].Day,
		Close:        closes[last],
		Pct:          pct,
		Day:          rows[last].Day,
		Bars:         n,
		Slope:        turn.Slope,
		Turn:         turn.Kind,
		Drawdown:     rebound.Drawdown,
		NewLow:       rebound.NewLow,
		VolRatio:     volRatio,
		Confirms:     confirm.Tags,
		ConfirmCount: confirm.Count,
		ReboundScore: rebound.Score,
	}
	s.mu.Lock()
	s.progress.Hits++
	s.mu.Unlock()
	if cbs.OnHit != nil {
		cbs.OnHit(out)
	}
}
