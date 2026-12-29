package futures

import (
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go-stock/backend/data"
	"go-stock/backend/db"
	"go-stock/backend/logger"
	"go-stock/backend/models"
)

// 信号 → 币安 USDT-M 自动交易。
//
// 与 OKX 共用信号监控池与 sim/live 环境标注，但只吃 bn: 前缀代码，在币安测试网/主网下单。
// 门控顺序对齐 OKX：周期 → 分数 → 去重 → 同向不加仓 → 反向平仓 → 冷却 → WaveTrend MA144 → 方向/顺势/日限额
// → 持仓数与保证金率 → 杠杆 → 止盈区间 → 市价开仓（可附带交易所条件单）。
// 流水写入同一张 signal_trade_record，Venue=binance，与 OKX 流水互不去重、互不清空。

const binanceSignalVenue = "binance"

var binanceSignalTradeDispatching atomic.Bool
var binanceSignalTradeQueue = make(chan []models.SignalRecord, 4096)
var binanceSignalTradeWorkerOnce sync.Once

type binanceSignalTradeConf struct {
	Enable          bool
	AmountUSDT      float64
	Live            bool
	LiveAmountUSDT  float64
	AmountMode      string
	AmountRatio     float64
	SignalMinScore  float64
	ReverseMinScore float64
	ReentryCooldown time.Duration
	MaxPositions    int
	MaxMarginRatio  float64
	ReservedSlots   int
	HighScore       float64
	SignalLever     string
	DirMode         string
	RegimeGate      bool
	MaxPerDay       int
	MinTpPct        float64
	MaxTpPct        float64
	Klts            map[string]bool
}

type binanceTPSLConf struct {
	Enable  bool
	Mode    string
	TpPct   float64
	SlPct   float64
	VolKlt  string
	VolBars int
	TpMult  float64
	SlMult  float64
}

func binanceSignalTradeConfig() binanceSignalTradeConf {
	cfg := binanceSignalTradeConf{AmountMode: "fixed", DirMode: "both", AmountRatio: 0.25}
	if db.Dao == nil {
		return cfg
	}
	s := data.GetSettingConfig()
	if s == nil || s.Settings == nil {
		return cfg
	}
	cfg.Enable = s.BinanceSignalTradeEnable
	amount, err := strconv.ParseFloat(strings.TrimSpace(s.BinanceSignalTradeUSDT), 64)
	if err != nil || amount <= 0 {
		amount = 100
	}
	cfg.AmountUSDT = amount
	cfg.Live = s.BinanceSignalTradeLive
	liveAmount, err := strconv.ParseFloat(strings.TrimSpace(s.BinanceSignalTradeLiveUSDT), 64)
	if err != nil || liveAmount <= 0 {
		liveAmount = 10
	}
	cfg.LiveAmountUSDT = liveAmount
	if strings.EqualFold(strings.TrimSpace(s.BinanceSignalTradeAmountMode), "ratio") {
		cfg.AmountMode = "ratio"
		if r, err := strconv.ParseFloat(strings.TrimSpace(s.BinanceSignalTradeAmountRatio), 64); err == nil && r > 0 && r <= 1 {
			cfg.AmountRatio = r
		}
	}
	cfg.MaxPositions = 3
	if v, err := strconv.Atoi(strings.TrimSpace(s.BinanceRiskMaxPositions)); err == nil && v >= 0 {
		cfg.MaxPositions = v
	}
	cfg.MaxMarginRatio = 30
	if v, err := strconv.ParseFloat(strings.TrimSpace(s.BinanceRiskMaxMarginRatio), 64); err == nil && v >= 0 {
		cfg.MaxMarginRatio = v
	}
	cfg.ReservedSlots = 2
	if v, err := strconv.Atoi(strings.TrimSpace(s.BinanceRiskReservedSlots)); err == nil && v >= 0 {
		cfg.ReservedSlots = v
	}
	cfg.HighScore = 6
	if v, err := strconv.ParseFloat(strings.TrimSpace(s.BinanceRiskHighScore), 64); err == nil && v > 0 {
		cfg.HighScore = v
	}
	if v, err := strconv.ParseFloat(strings.TrimSpace(s.BinanceSignalTradeMinScore), 64); err == nil && v > 0 {
		cfg.SignalMinScore = v
	}
	cfg.ReverseMinScore = 6
	if v, err := strconv.ParseFloat(strings.TrimSpace(s.BinanceSignalReverseMinScore), 64); err == nil && v >= 0 {
		cfg.ReverseMinScore = v
	}
	if v, err := strconv.Atoi(strings.TrimSpace(s.BinanceSignalTradeCooldownMin)); err == nil {
		if v > 0 {
			cfg.ReentryCooldown = time.Duration(v) * time.Minute
		}
	} else {
		cfg.ReentryCooldown = 30 * time.Minute
	}
	if v := strings.TrimSpace(s.BinanceSignalTradeLever); v != "" {
		if n, err := strconv.ParseFloat(v, 64); err == nil && n >= 1 && n <= 125 {
			cfg.SignalLever = strconv.Itoa(int(n))
		}
	}
	switch strings.ToLower(strings.TrimSpace(s.BinanceSignalTradeDirMode)) {
	case "long":
		cfg.DirMode = "long"
	case "short":
		cfg.DirMode = "short"
	}
	cfg.RegimeGate = s.BinanceSignalTradeRegime
	if v, err := strconv.Atoi(strings.TrimSpace(s.BinanceSignalTradeMaxPerDay)); err == nil && v > 0 {
		cfg.MaxPerDay = v
	}
	if v, err := strconv.ParseFloat(strings.TrimSpace(s.BinanceSignalMinTpPct), 64); err == nil && v > 0 {
		cfg.MinTpPct = v
	}
	if v, err := strconv.ParseFloat(strings.TrimSpace(s.BinanceSignalMaxTpPct), 64); err == nil && v > 0 {
		cfg.MaxTpPct = v
	}
	cfg.Klts = map[string]bool{}
	for _, k := range strings.Split(s.BinanceSignalTradeKlts, ",") {
		if k = strings.TrimSpace(k); k != "" {
			cfg.Klts[k] = true
		}
	}
	return cfg
}

func binanceTPSLConfig() binanceTPSLConf {
	cfg := binanceTPSLConf{Mode: "fixed", VolKlt: "15m", VolBars: 20, TpMult: 1.5, SlMult: 1}
	s := data.GetSettingConfig()
	if s == nil || s.Settings == nil {
		return cfg
	}
	cfg.Enable = s.BinanceTPSLEnable
	if v, err := strconv.ParseFloat(strings.TrimSpace(s.BinanceTakeProfitPct), 64); err == nil && v > 0 {
		cfg.TpPct = v
	}
	if v, err := strconv.ParseFloat(strings.TrimSpace(s.BinanceStopLossPct), 64); err == nil && v > 0 {
		cfg.SlPct = v
	}
	if strings.EqualFold(strings.TrimSpace(s.BinanceTPSLMode), "vol") {
		cfg.Mode = "vol"
	}
	if v := strings.TrimSpace(s.BinanceTPSLVolKlt); v != "" {
		cfg.VolKlt = v
	}
	if cfg.Mode == "vol" {
		cfg.VolKlt = okxKltAtLeast(cfg.VolKlt, okxTPSLMinVolKltMin)
	}
	if v, err := strconv.Atoi(strings.TrimSpace(s.BinanceTPSLVolBars)); err == nil && v > 0 {
		cfg.VolBars = v
	}
	if v, err := strconv.ParseFloat(strings.TrimSpace(s.BinanceTPSLTpMult), 64); err == nil && v >= 0 {
		cfg.TpMult = v
	}
	if v, err := strconv.ParseFloat(strings.TrimSpace(s.BinanceTPSLSlMult), 64); err == nil && v >= 0 {
		cfg.SlMult = v
	}
	return cfg
}

// DispatchBinanceSignalTrades 把新落入库的 bn: 买卖点信号派发到币安自动交易。
func DispatchBinanceSignalTrades(news []models.SignalRecord) {
	if len(news) == 0 || db.Dao == nil {
		return
	}
	cfg := binanceSignalTradeConfig()
	if !cfg.Enable && !cfg.Live {
		return
	}
	pending := make([]models.SignalRecord, 0, len(news))
	for _, r := range news {
		if r.Family != "" && r.Family != "buysell" {
			continue
		}
		if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(r.Code)), "bn:") {
			continue
		}
		pending = append(pending, r)
	}
	if len(pending) == 0 {
		return
	}
	binanceSignalTradeWorkerOnce.Do(func() {
		go func() {
			for tasks := range binanceSignalTradeQueue {
				processBinanceSignalTasks(tasks)
			}
		}()
	})
	select {
	case binanceSignalTradeQueue <- pending:
	default:
		logger.SugaredLogger.Errorf("币安信号交易队列已满，丢弃 %d 条待处理信号", len(pending))
	}
}

func processBinanceSignalTasks(tasks []models.SignalRecord) {
	cfg := binanceSignalTradeConfig()
	for _, r := range tasks {
		if len(cfg.Klts) > 0 && !cfg.Klts[r.Klt] {
			continue
		}
		if cfg.SignalMinScore > 0 && okxScoreGateApplies(r.ScoreMode) && signalScoreOf(r) < cfg.SignalMinScore {
			logger.SugaredLogger.Infof("币安信号交易跳过: 共振路数 %.1f 低于门槛 %.1f code=%s klt=%s",
				signalScoreOf(r), cfg.SignalMinScore, r.Code, r.Klt)
			continue
		}
		if cfg.Enable && okxSignalEnvWants(r.Envs, "sim") {
			binanceSignalTradeOne(r, cfg, binanceResolveSignalAmount(true, cfg.AmountUSDT, cfg), true)
		}
		if cfg.Live && okxSignalEnvWants(r.Envs, "live") {
			binanceSignalTradeOne(r, cfg, binanceResolveSignalAmount(false, cfg.LiveAmountUSDT, cfg), false)
		}
	}
}

func binanceResolveSignalAmount(simulated bool, fixed float64, cfg binanceSignalTradeConf) float64 {
	if cfg.AmountMode != "ratio" || cfg.AmountRatio <= 0 || cfg.AmountRatio > 1 {
		return fixed
	}
	bal, err := GetBinanceBalanceForEnv(simulated)
	if err != nil || bal == nil {
		logger.SugaredLogger.Warnf("币安信号自动交易[%s]: 查询可用余额失败: %v", okxTradeEnvLabel(simulated), err)
		return 0
	}
	avail := 0.0
	for _, d := range bal.Details {
		if strings.EqualFold(d.Asset, "USDT") {
			avail = d.AvailableBalance.F()
			break
		}
	}
	if avail <= 0 {
		return 0
	}
	amount := math.Floor(avail*cfg.AmountRatio*10000) / 10000
	logger.SugaredLogger.Infof("币安信号自动交易[%s]: 可用USDT=%.4f 比例=%.4f → 名义=%.4f",
		okxTradeEnvLabel(simulated), avail, cfg.AmountRatio, amount)
	return amount
}

func binanceSignalTradeOne(r models.SignalRecord, cfg binanceSignalTradeConf, amountUSDT float64, simulated bool) {
	envLabel := okxTradeEnvLabel(simulated)
	rec := models.SignalTradeRecord{
		Code: r.Code, Klt: r.Klt, Family: r.Family, Kind: r.Kind, BarTime: r.BarTime,
		SignalPrice: signalPriceOf(r), SignalScore: signalScoreOf(r), Name: r.Name,
		Side: r.Kind, OrdType: "market", Env: envLabel, Venue: binanceSignalVenue,
		AmountUSDT: amountUSDT, InstType: "SWAP", At: time.Now().UnixMilli(),
	}
	if binanceSignalTradeDone(r, envLabel) {
		logger.SugaredLogger.Infof("币安信号自动交易跳过[%s]: 该信号已下单 code=%s klt=%s", envLabel, r.Code, r.Klt)
		return
	}
	fail := func(msg string) {
		rec.Status = "failed"
		rec.ErrMsg = msg
		if binancePersistentSymbolError(msg) && rec.InstId != "" {
			binanceMarkInstBlocked(simulated, rec.InstId)
		}
		okxSaveSignalTradeRecord(rec)
		logger.SugaredLogger.Warnf("币安信号自动交易失败[%s]: code=%s kind=%s err=%s", envLabel, r.Code, r.Kind, msg)
	}
	if amountUSDT <= 0 {
		fail("按仓位比例获取可用余额失败（余额查询异常或可用余额为 0）")
		return
	}
	symbol, ok := ResolveBinanceSymbol(r.Code)
	if !ok || symbol == "" {
		fail(fmt.Sprintf("无法识别币安合约: %s", r.Code))
		return
	}
	rec.InstId = symbol
	if d := binanceInstBlockedRemaining(simulated, symbol); d > 0 {
		logger.SugaredLogger.Infof("币安信号自动交易跳过[%s]: %s 合约熔断中（剩余 %s）", envLabel, symbol, d.Truncate(time.Minute))
		return
	}
	if d := binanceBelowMinRemaining(simulated, symbol); d > 0 {
		logger.SugaredLogger.Infof("币安信号自动交易跳过[%s]: %s 金额低于最小下单量冷却中（剩余 %s）", envLabel, symbol, d.Truncate(time.Second))
		return
	}
	same, posErr := binanceHasSameDirection(symbol, r.Kind, simulated)
	if posErr != nil {
		logger.SugaredLogger.Warnf("币安信号自动交易跳过[%s]: %s 查询持仓失败: %v", envLabel, symbol, posErr)
		return
	}
	if same {
		logger.SugaredLogger.Infof("币安信号自动交易跳过[%s]: %s 已有同向持仓", envLabel, symbol)
		return
	}
	spec := binanceLookupSymbolSpec(simulated, symbol)
	if spec == nil {
		getBinanceSymbolSpecs(simulated)
		spec = binanceLookupSymbolSpec(simulated, symbol)
	}
	if spec == nil {
		fail(fmt.Sprintf("币安合约规格获取失败，无法交易 %s", symbol))
		return
	}
	price := binanceLastPrice(simulated, symbol)
	if price <= 0 {
		fail(fmt.Sprintf("获取 %s 最新价失败", symbol))
		return
	}
	rec.RefPrice = price
	sz, err := binanceCalcQty(amountUSDT, price, spec)
	if err != nil {
		if isBinanceBelowMin(err) {
			binanceMarkBelowMin(simulated, symbol)
			rec.Status = "skipped"
			rec.ErrMsg = err.Error()
			okxSaveSignalTradeRecord(rec)
			return
		}
		fail(err.Error())
		return
	}
	rec.Sz = sz
	if closedDir := binanceCloseOpposite(r, symbol, price, simulated); closedDir != "" {
		binanceMarkCooldown(simulated, symbol, closedDir, cfg.ReentryCooldown)
		if cfg.ReverseMinScore > 0 && okxScoreGateApplies(r.ScoreMode) && signalScoreOf(r) < cfg.ReverseMinScore {
			binanceRecordSkipped(rec, fmt.Sprintf("反向平仓已成交，反手分数 %.6g < 门槛 %.6g，只平不开", signalScoreOf(r), cfg.ReverseMinScore))
			return
		}
	}
	// 冷却只拦同向再开仓。放在反向平仓之后，避免反向信号被整笔丢掉。
	if d := binanceCooldownRemaining(simulated, symbol, r.Kind); d > 0 {
		logger.SugaredLogger.Infof("币安信号自动交易跳过[%s]: %s %s 平仓后冷却中（剩余 %s）", envLabel, symbol, r.Kind, d.Truncate(time.Second))
		return
	}
	if reason := binanceWaveTrendMA144OpenBlock(r, symbol, simulated); reason != "" {
		logger.SugaredLogger.Infof("币安信号自动交易跳过[%s]: %s %s %s", envLabel, symbol, r.Kind, reason)
		return
	}
	if reason := binanceOpenBlock(cfg, r.Kind, symbol, simulated); reason != "" {
		logger.SugaredLogger.Infof("币安信号自动交易跳过[%s]: %s %s %s", envLabel, symbol, r.Kind, reason)
		return
	}
	if msg := binanceRiskGate(simulated, cfg, signalScoreOf(r)); msg != "" {
		binanceRecordSkipped(rec, msg)
		return
	}
	leverNum := binanceCurrentLever(simulated, symbol)
	if cfg.SignalLever != "" {
		lever := binanceClampLever(cfg.SignalLever, spec)
		leverNum, _ = strconv.ParseFloat(lever, 64)
		if _, err := SetBinanceLeverageEnv(simulated, symbol, lever); err != nil {
			fail(fmt.Sprintf("设置杠杆 %sx 失败: %v", lever, err))
			return
		}
	}
	tpcfg := binanceTPSLConfig()
	amp := 0.0
	if tpcfg.Enable && tpcfg.Mode == "vol" {
		amp = binanceAvgAmplitudePct(simulated, symbol, tpcfg.VolKlt, tpcfg.VolBars)
	}
	if (cfg.MinTpPct > 0 || cfg.MaxTpPct > 0) && tpcfg.Enable {
		if reason := okxSignalTpOutOfRange(binanceTpYieldPct(tpcfg, amp, leverNum), cfg.MinTpPct, cfg.MaxTpPct); reason != "" {
			logger.SugaredLogger.Infof("币安信号自动交易跳过[%s]: %s 预期止盈收益率 %s", envLabel, symbol, reason)
			return
		}
	}
	// 上一笔留下的止盈止损是 closePosition，不撤会在新仓一开出来就被打掉。
	binanceCancelProtectionOrders(simulated, symbol)
	req := &BinanceOrderRequest{Symbol: symbol, Side: r.Kind, Type: "market", Quantity: sz}
	if tpcfg.Enable {
		req.TpTriggerPx, req.SlTriggerPx = binanceTriggerPrices(r.Kind, price, leverNum, tpcfg, amp, spec)
	}
	res, err := PlaceBinanceSignalOrder(simulated, req)
	if err != nil {
		fail(err.Error())
		return
	}
	rec.Status = "success"
	rec.OrdId = res.OrderId
	if res.Warning != "" {
		rec.ErrMsg = res.Warning
	} else if req.TpTriggerPx != "" || req.SlTriggerPx != "" {
		rec.ErrMsg = fmt.Sprintf("TP=%s SL=%s", req.TpTriggerPx, req.SlTriggerPx)
	}
	okxSaveSignalTradeRecord(rec)
	logger.SugaredLogger.Infof("币安信号自动交易已提交[%s]: %s %s sz=%s 名义≈%.6g ordId=%s",
		envLabel, symbol, r.Kind, sz, amountUSDT, res.OrderId)
}

func binanceSignalTradeDone(r models.SignalRecord, env string) bool {
	if db.Dao == nil {
		return false
	}
	msStart, msEnd, secStart, secEnd := okxSignalBarTimeWindows(r.BarTime)
	var cnt int64
	db.Dao.Model(&models.SignalTradeRecord{}).
		Where("code = ? AND klt = ? AND family = ? AND "+
			"((bar_time >= ? AND bar_time < ?) OR (bar_time >= ? AND bar_time < ?)) AND env = ? AND status = ? AND venue = ?",
			r.Code, r.Klt, r.Family, msStart, msEnd, secStart, secEnd, env, "success", binanceSignalVenue).
		Limit(1).Count(&cnt)
	return cnt > 0
}

func binanceCalcQty(notional, price float64, spec *BinanceSymbolSpec) (string, error) {
	if notional <= 0 || price <= 0 {
		return "", fmt.Errorf("价格或金额无效")
	}
	qty := notional / price
	if spec != nil && spec.StepSize > 0 {
		qty = math.Floor(qty/spec.StepSize+1e-9) * spec.StepSize
	}
	if qty <= 0 || (spec != nil && spec.MinQty > 0 && qty+1e-12 < spec.MinQty) {
		need := 0.0
		if spec != nil {
			need = spec.MinQty * price
		}
		return "", fmt.Errorf("%w（按现价 %.6g，最低约 %.6g USDT）", ErrBelowMinSz, price, need)
	}
	if spec != nil && spec.MinNotional > 0 && qty*price+1e-9 < spec.MinNotional {
		return "", fmt.Errorf("%w（名义价值 %.6g 低于最小名义 %.6g USDT）", ErrBelowMinSz, qty*price, spec.MinNotional)
	}
	if spec != nil && spec.StepSize > 0 {
		return strconv.FormatFloat(qty, 'f', binanceStepDecimals(spec.StepSize), 64), nil
	}
	return formatBinanceQty(spec, qty), nil
}

func isBinanceBelowMin(err error) bool {
	return err != nil && strings.Contains(err.Error(), ErrBelowMinSz.Error())
}

func binanceClampLever(cfg string, spec *BinanceSymbolSpec) string {
	n, err := strconv.Atoi(strings.TrimSpace(cfg))
	if err != nil || n < 1 {
		n = 1
	}
	if spec != nil && spec.MaxLeverage > 0 && n > spec.MaxLeverage {
		n = spec.MaxLeverage
	}
	if n > 125 {
		n = 125
	}
	return strconv.Itoa(n)
}

func binanceLastPrice(simulated bool, symbol string) float64 {
	symbol = strings.ToUpper(symbol)
	for _, t := range GetBinanceTradeTickersForEnv(simulated) {
		if strings.EqualFold(t.Symbol, symbol) {
			v, _ := strconv.ParseFloat(t.LastPrice, 64)
			return v
		}
	}
	return 0
}

func binancePositionSameDirection(positionSide string, amt float64, kind string) bool {
	if amt == 0 || (kind != "buy" && kind != "sell") {
		return false
	}
	side := strings.ToUpper(strings.TrimSpace(positionSide))
	long := side == "LONG" || ((side == "BOTH" || side == "") && amt > 0)
	short := side == "SHORT" || ((side == "BOTH" || side == "") && amt < 0)
	if kind == "buy" {
		return long && amt > 0
	}
	return short && amt < 0
}

func binanceHasSameDirection(symbol, kind string, simulated bool) (bool, error) {
	pos, err := GetBinancePositionListForEnv(simulated, symbol)
	if err != nil {
		return false, err
	}
	for _, p := range pos {
		if strings.EqualFold(p.Symbol, symbol) && binancePositionSameDirection(p.PositionSide, p.PositionAmt.F(), kind) {
			return true, nil
		}
	}
	return false, nil
}

func binanceCloseOpposite(r models.SignalRecord, symbol string, refPrice float64, simulated bool) string {
	envLabel := okxTradeEnvLabel(simulated)
	pos, err := GetBinancePositionListForEnv(simulated, symbol)
	if err != nil {
		logger.SugaredLogger.Warnf("币安反向平仓查持仓失败[%s]: %s err=%v", envLabel, symbol, err)
		return ""
	}
	for _, p := range pos {
		if !strings.EqualFold(p.Symbol, symbol) {
			continue
		}
		amt := p.PositionAmt.F()
		if amt == 0 {
			continue
		}
		side := strings.ToUpper(p.PositionSide)
		var closedDir, closeSide string
		switch {
		case (side == "SHORT" || ((side == "BOTH" || side == "") && amt < 0)) && r.Kind == "buy":
			closedDir, closeSide = "sell", "buy"
		case (side == "LONG" || ((side == "BOTH" || side == "") && amt > 0)) && r.Kind == "sell":
			closedDir, closeSide = "buy", "sell"
		default:
			continue
		}
		res, err := closeBinanceSignalPosition(simulated, symbol, p.PositionSide, p.PositionAmt.S())
		closeRec := models.SignalTradeRecord{
			Code: r.Code, InstId: symbol, InstType: "SWAP", Klt: r.Klt, Family: "reverse", Kind: "close",
			BarTime: r.BarTime, SignalPrice: signalPriceOf(r), SignalScore: signalScoreOf(r), Name: r.Name,
			Side: closeSide, OrdType: "market", Sz: strconv.FormatFloat(math.Abs(amt), 'f', -1, 64),
			RefPrice: refPrice, Env: envLabel, Venue: binanceSignalVenue,
			AmountUSDT: math.Abs(amt) * refPrice, At: time.Now().UnixMilli(),
		}
		if err != nil {
			closeRec.Status = "failed"
			closeRec.ErrMsg = err.Error()
			okxSaveSignalTradeRecord(closeRec)
			logger.SugaredLogger.Warnf("币安反向平仓失败[%s]: %s err=%v", envLabel, symbol, err)
			return ""
		}
		closeRec.Status = "success"
		closeRec.OrdId = res.OrderId
		okxSaveSignalTradeRecord(closeRec)
		binanceCancelProtectionOrders(simulated, symbol)
		logger.SugaredLogger.Infof("币安反向信号自动平仓[%s]: %s %s信号 ordId=%s", envLabel, symbol, r.Kind, res.OrderId)
		return closedDir
	}
	return ""
}

func binanceOpenBlock(cfg binanceSignalTradeConf, kind, symbol string, simulated bool) string {
	switch cfg.DirMode {
	case "long":
		if kind == "sell" {
			return "只做多模式：卖出信号仅用于平多，不开空"
		}
	case "short":
		if kind == "buy" {
			return "只做空模式：买入信号仅用于平空，不开多"
		}
	}
	if cfg.RegimeGate {
		if v := binanceTrendRegime(simulated, symbol); v != 0 {
			if kind == "buy" && v < 0 {
				return "标的 1H 为空头趋势，拦截逆势做多"
			}
			if kind == "sell" && v > 0 {
				return "标的 1H 为多头趋势，拦截逆势做空"
			}
		}
	}
	if cfg.MaxPerDay > 0 {
		if n := binanceEntriesToday(simulated, symbol); n >= cfg.MaxPerDay {
			return fmt.Sprintf("该合约今日已开仓 %d 笔（上限 %d），不再新开", n, cfg.MaxPerDay)
		}
	}
	return ""
}

func binanceRiskGate(simulated bool, cfg binanceSignalTradeConf, score float64) string {
	if cfg.MaxPositions > 0 {
		poss, err := GetBinancePositionListForEnv(simulated, "")
		if err != nil {
			return fmt.Sprintf("风控检查失败（持仓查询异常: %v），拒绝开新仓", err)
		}
		cnt := 0
		for _, p := range poss {
			if p.PositionAmt.F() != 0 {
				cnt++
			}
		}
		if cnt >= cfg.MaxPositions {
			return fmt.Sprintf("已达最大并发持仓数 %d/%d，拒绝开新仓", cnt, cfg.MaxPositions)
		}
		if cfg.ReservedSlots > 0 {
			thr := cfg.MaxPositions - cfg.ReservedSlots
			if thr < 0 {
				thr = 0
			}
			if cnt >= thr && score < cfg.HighScore {
				return fmt.Sprintf("接近满仓（%d/%d），共振路数 %.1f 低于高分门槛 %.1f，预留槽位不占用", cnt, cfg.MaxPositions, score, cfg.HighScore)
			}
		}
	}
	if cfg.MaxMarginRatio > 0 {
		acct, err := GetBinanceAccountConfigForEnv(simulated)
		if err != nil {
			return fmt.Sprintf("风控检查失败（账户查询异常: %v），拒绝开新仓", err)
		}
		if ratio := acct.MaintMarginRatioPct(); ratio >= cfg.MaxMarginRatio {
			return fmt.Sprintf("保证金率 %.2f%% 达到上限 %.2f%%，拒绝开新仓", ratio, cfg.MaxMarginRatio)
		}
	}
	return ""
}

func binanceEntriesToday(simulated bool, symbol string) int {
	if db.Dao == nil || symbol == "" {
		return -1
	}
	dayStart := signalDayStartMs()
	var cnt int64
	err := db.Dao.Model(&models.SignalTradeRecord{}).
		Where("inst_id = ? AND env = ? AND venue = ? AND family = ? AND status = ? AND at >= ?",
			symbol, okxTradeEnvLabel(simulated), binanceSignalVenue, "buysell", "success", dayStart).
		Count(&cnt).Error
	if err != nil {
		return -1
	}
	return int(cnt)
}

func binanceTpYieldPct(tpcfg binanceTPSLConf, amp, lever float64) float64 {
	if !tpcfg.Enable {
		return 0
	}
	if tpcfg.Mode != "vol" {
		return tpcfg.TpPct
	}
	if amp <= 0 || tpcfg.TpMult <= 0 {
		return 0
	}
	return amp * tpcfg.TpMult * okxEffLever(lever)
}

// binanceCurrentLever 读取该合约当前杠杆。读不到返回 0，调用方不得用兜底杠杆去换算触发价。
func binanceCurrentLever(simulated bool, symbol string) float64 {
	m := GetBinanceLeverageMapForEnv(simulated)
	if m == nil {
		return 0
	}
	if n := m[strings.ToUpper(symbol)]; n >= 1 {
		return float64(n)
	}
	return 0
}

// binanceTriggerPrices 把止盈止损配置换成触发价。账户收益率 = 价格变动% × 杠杆。
// 杠杆未知时不挂固定止盈止损：用错杠杆会把止损放进手续费噪声区，平仓再开仓把收益磨掉。
func binanceTriggerPrices(side string, price, lever float64, tpcfg binanceTPSLConf, amp float64, spec *BinanceSymbolSpec) (tp, sl string) {
	if !tpcfg.Enable || price <= 0 {
		return "", ""
	}
	var tpPct, slPct float64
	if tpcfg.Mode == "vol" {
		if amp <= 0 {
			return "", ""
		}
		tpPct = amp * tpcfg.TpMult
		slPct = amp * tpcfg.SlMult
		if lever >= 1 {
			if floor := okxTPSLMinSlAccountPct / lever; floor > slPct {
				slPct = floor
			}
		}
	} else {
		if lever < 1 {
			return "", ""
		}
		if tpcfg.TpPct > 0 {
			tpPct = tpcfg.TpPct / lever
		}
		if tpcfg.SlPct > 0 {
			slPct = tpcfg.SlPct / lever
		}
	}
	tick := 0.0
	if spec != nil {
		tick = spec.TickSize
	}
	tpPx, slPx, ok := okxComputeTPSLPx(side, price, tpPct, slPct, tick)
	if !ok {
		return "", ""
	}
	if tpPx > 0 {
		tp = formatBinancePrice(spec, tpPx)
	}
	if slPx > 0 {
		sl = formatBinancePrice(spec, slPx)
	}
	return tp, sl
}

// binanceCancelProtectionOrders 撤销该合约未触发的止盈止损/跟踪条件单。
// 软件侧平仓或新开仓前调用，避免 closePosition 条件单打掉下一笔仓。
func binanceCancelProtectionOrders(simulated bool, symbol string) {
	symbol = strings.ToUpper(strings.TrimSpace(symbol))
	cred := binanceTradeGetCredentialsForEnv(simulated)
	if cred == nil || symbol == "" {
		return
	}
	orders, err := GetBinanceOpenOrdersForEnv(simulated)
	if err != nil {
		logger.SugaredLogger.Warnf("币安撤销条件单：查询委托失败 %s err=%v", symbol, err)
		return
	}
	n := 0
	for _, o := range orders {
		if !strings.EqualFold(o.Symbol, symbol) || !binanceIsProtectionOrder(o) {
			continue
		}
		id := strings.TrimSpace(string(o.AlgoId))
		path := "/fapi/v1/algoOrder"
		params := url.Values{"symbol": {symbol}, "algoId": {id}}
		if id == "" {
			id = strings.TrimSpace(string(o.OrderId))
			path = "/fapi/v1/order"
			params = url.Values{"symbol": {symbol}, "orderId": {id}}
		}
		if id == "" {
			continue
		}
		if _, err := binanceSignedDo(simulated, cred, http.MethodDelete, path, params); err != nil {
			logger.SugaredLogger.Warnf("币安撤销条件单失败 %s id=%s err=%v", symbol, id, err)
			continue
		}
		n++
	}
	if n > 0 {
		logger.SugaredLogger.Infof("币安已撤销 %s 的 %d 张止盈止损条件单", symbol, n)
	}
}

func binanceIsProtectionOrder(o BinanceOrder) bool {
	t := strings.ToUpper(o.Type)
	return strings.Contains(t, "STOP") || strings.Contains(t, "TAKE_PROFIT") || strings.Contains(t, "TRAILING")
}

func binanceAvgAmplitudePct(simulated bool, symbol, bar string, bars int) float64 {
	if bars <= 0 {
		bars = 20
	}
	candles := GetBinanceCandleListForEnv(simulated, symbol, bar, bars+2)
	sum, n := 0.0, 0
	for _, c := range candles {
		if !c.Confirm || c.Open <= 0 {
			continue
		}
		sum += (c.High - c.Low) / c.Open * 100
		n++
	}
	if n == 0 {
		return 0
	}
	return sum / float64(n)
}

type binanceRegimeEntry struct {
	value  int
	expiry time.Time
}

var (
	binanceRegimeMu    sync.Mutex
	binanceRegimeCache = map[string]binanceRegimeEntry{}
)

func binanceTrendRegime(simulated bool, symbol string) int {
	key := fmt.Sprintf("%v|%s", simulated, symbol)
	binanceRegimeMu.Lock()
	if e, ok := binanceRegimeCache[key]; ok && time.Now().Before(e.expiry) {
		binanceRegimeMu.Unlock()
		return e.value
	}
	binanceRegimeMu.Unlock()
	v := 0
	candles := GetBinanceCandleListForEnv(simulated, symbol, "1H", 300)
	closes := make([]float64, 0, len(candles))
	for _, c := range candles {
		if c.Confirm && c.Close > 0 {
			closes = append(closes, c.Close)
		}
	}
	if len(closes) >= 220 {
		ema50 := okxEMA(closes, 50)
		ema200 := okxEMA(closes, 200)
		last := closes[len(closes)-1]
		switch {
		case ema50 > ema200 && last > ema200:
			v = 1
		case ema50 < ema200 && last < ema200:
			v = -1
		}
	}
	binanceRegimeMu.Lock()
	binanceRegimeCache[key] = binanceRegimeEntry{value: v, expiry: time.Now().Add(5 * time.Minute)}
	binanceRegimeMu.Unlock()
	return v
}

func binancePersistentSymbolError(msg string) bool {
	return strings.Contains(msg, "-1121") || strings.Contains(msg, "-4140") || strings.Contains(strings.ToLower(msg), "invalid symbol")
}

type binanceMemKey struct {
	simulated bool
	symbol    string
	direction string
}

var (
	binanceBlockMu    sync.Mutex
	binanceBlockUntil = map[binanceMemKey]time.Time{}
	binanceCoolMu     sync.Mutex
	binanceCoolUntil  = map[binanceMemKey]time.Time{}
	binanceMinMu      sync.Mutex
	binanceMinUntil   = map[binanceMemKey]time.Time{}
	binanceSkipMu     sync.Mutex
	binanceSkipUntil  = map[string]time.Time{}
)

func binanceMarkInstBlocked(simulated bool, symbol string) {
	binanceBlockMu.Lock()
	binanceBlockUntil[binanceMemKey{simulated: simulated, symbol: symbol}] = time.Now().Add(6 * time.Hour)
	binanceBlockMu.Unlock()
}

func binanceInstBlockedRemaining(simulated bool, symbol string) time.Duration {
	return binanceMemRemaining(&binanceBlockMu, binanceBlockUntil, binanceMemKey{simulated: simulated, symbol: symbol})
}

func binanceMarkCooldown(simulated bool, symbol, direction string, d time.Duration) {
	if d <= 0 || (direction != "buy" && direction != "sell") {
		return
	}
	binanceCoolMu.Lock()
	binanceCoolUntil[binanceMemKey{simulated: simulated, symbol: symbol, direction: direction}] = time.Now().Add(d)
	binanceCoolMu.Unlock()
}

func binanceCooldownRemaining(simulated bool, symbol, direction string) time.Duration {
	binanceCoolMu.Lock()
	defer binanceCoolMu.Unlock()
	until := binanceCoolUntil[binanceMemKey{simulated: simulated, symbol: symbol, direction: direction}]
	if d := time.Until(until); d > 0 {
		return d
	}
	return 0
}

func binanceMarkBelowMin(simulated bool, symbol string) {
	binanceMinMu.Lock()
	binanceMinUntil[binanceMemKey{simulated: simulated, symbol: symbol}] = time.Now().Add(30 * time.Minute)
	binanceMinMu.Unlock()
}

func binanceBelowMinRemaining(simulated bool, symbol string) time.Duration {
	return binanceMemRemaining(&binanceMinMu, binanceMinUntil, binanceMemKey{simulated: simulated, symbol: symbol})
}

func binanceMemRemaining(mu *sync.Mutex, m map[binanceMemKey]time.Time, key binanceMemKey) time.Duration {
	mu.Lock()
	defer mu.Unlock()
	until, ok := m[key]
	if !ok {
		return 0
	}
	if d := time.Until(until); d > 0 {
		return d
	}
	delete(m, key)
	return 0
}

func binanceRecordSkipped(rec models.SignalTradeRecord, msg string) {
	key := rec.Env + "|" + rec.InstId + "|" + msg
	binanceSkipMu.Lock()
	if until, ok := binanceSkipUntil[key]; ok && time.Now().Before(until) {
		binanceSkipMu.Unlock()
		logger.SugaredLogger.Infof("币安信号自动交易跳过[%s]: %s %s", rec.Env, rec.InstId, msg)
		return
	}
	binanceSkipUntil[key] = time.Now().Add(30 * time.Minute)
	binanceSkipMu.Unlock()
	rec.Status = "skipped"
	rec.ErrMsg = msg
	rec.Venue = binanceSignalVenue
	okxSaveSignalTradeRecord(rec)
}
