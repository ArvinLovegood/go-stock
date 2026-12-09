package futures

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"go-stock/backend/data"
	"go-stock/backend/db"
	"go-stock/backend/logger"
	"go-stock/backend/models"
)

// 币安持仓止盈止损。收益口径为账户保证金收益率 = 价格收益率 × 持仓杠杆，与 OKX 固定模式对齐。
// 波动率模式按近 N 根 K 线平均振幅计算。不使用移动止盈：回测里它会砍掉少数大盈利单。

var binanceTPSLStartOnce sync.Once

func StartBinanceTPSLMonitor() {
	binanceTPSLStartOnce.Do(func() {
		go binanceTPSLLoop()
	})
}

type binanceTPSLAttempt struct {
	last       time.Time
	fails      int
	ghostUntil time.Time
}

func binanceTPSLLoop() {
	last := map[okxTPSLKey]binanceTPSLAttempt{}
	credWarned := map[bool]bool{}
	for {
		time.Sleep(okxTPSLInterval)
		if db.Dao == nil {
			continue
		}
		s := data.GetSettingConfig()
		if s == nil || s.Settings == nil || !s.BinanceTPSLEnable {
			continue
		}
		cfg := binanceTPSLConfig()
		if cfg.Mode == "fixed" && cfg.TpPct <= 0 && cfg.SlPct <= 0 {
			continue
		}
		for _, simulated := range []bool{true, false} {
			if binanceTradeGetCredentialsForEnv(simulated) == nil {
				if !credWarned[simulated] {
					credWarned[simulated] = true
					logger.SugaredLogger.Warnf("[币安止盈止损] %s未配置 API 凭证，跳过该环境", okxTradeEnvLabel(simulated))
				}
				continue
			}
			positions, err := GetBinancePositionListForEnv(simulated, "")
			if err != nil {
				continue
			}
			now := time.Now()
			for _, p := range positions {
				amt := p.PositionAmt.F()
				if amt == 0 {
					continue
				}
				key := okxTPSLKey{simulated: simulated, instId: "bn:" + p.Symbol, posSide: p.PositionSide}
				lever := okxEffLever(p.Leverage.F())
				roi := p.UplRatio() * lever
				action, line := binanceTPSLAction(simulated, cfg, p.Symbol, roi, lever)
				if action == "" {
					continue
				}
				if st, ok := last[key]; ok {
					if now.Before(st.ghostUntil) {
						continue
					}
					shift := st.fails
					if shift > 5 {
						shift = 5
					}
					gap := okxTPSLRetryGap * time.Duration(1<<shift)
					if gap > okxTPSLMaxGap {
						gap = okxTPSLMaxGap
					}
					if now.Sub(st.last) < gap {
						continue
					}
				}
				res, err := closeBinanceSignalPosition(simulated, p.Symbol, p.PositionSide, p.PositionAmt.S())
				kind := "sl"
				if strings.Contains(action, "盈") {
					kind = "tp"
				}
				closeSide := "sell"
				if amt < 0 || strings.EqualFold(p.PositionSide, "SHORT") {
					closeSide = "buy"
				}
				closeRec := models.SignalTradeRecord{
					Code: "bn:" + p.Symbol, InstId: p.Symbol, InstType: "SWAP", Family: "tpsl", Kind: kind,
					BarTime: now.Unix(), Name: p.Symbol, Side: closeSide, OrdType: "market",
					Sz: strconv.FormatFloat(math.Abs(amt), 'f', -1, 64), RefPrice: p.MarkPrice.F(),
					Env: okxTradeEnvLabel(simulated), Venue: binanceSignalVenue,
					ErrMsg:     fmt.Sprintf("%s 收益=%.2f%% 平仓线=%.2f%%", action, roi, line),
					AmountUSDT: math.Abs(amt) * p.MarkPrice.F(), At: now.UnixMilli(),
				}
				if err != nil || res == nil || res.SCode != "0" {
					msg := "平仓失败"
					if err != nil {
						msg = err.Error()
					}
					closeRec.Status = "failed"
					closeRec.ErrMsg = closeRec.ErrMsg + ": " + msg
					okxSaveSignalTradeRecord(closeRec)
					st := last[key]
					st.last, st.fails = now, st.fails+1
					if strings.Contains(msg, "-2022") {
						st.ghostUntil = now.Add(okxTPSLGhostTTL)
					}
					last[key] = st
					logger.SugaredLogger.Errorf("[币安止盈止损·%s] %s平仓失败 %s 收益=%.2f%%: %s", okxTradeEnvLabel(simulated), action, p.Symbol, roi, msg)
					continue
				}
				last[key] = binanceTPSLAttempt{last: now}
				closeRec.Status = "success"
				closeRec.OrdId = res.OrderId
				okxSaveSignalTradeRecord(closeRec)
				binanceCancelProtectionOrders(simulated, p.Symbol)
				openDir := "buy"
				if amt < 0 || strings.EqualFold(p.PositionSide, "SHORT") {
					openDir = "sell"
				}
				if cd := binanceSignalTradeConfig().ReentryCooldown; cd > 0 {
					binanceMarkCooldown(simulated, p.Symbol, openDir, cd)
				}
				logger.SugaredLogger.Infof("[币安止盈止损·%s] %s平仓已提交 %s 收益=%.2f%% 平仓线=%.2f%% 订单号=%s",
					okxTradeEnvLabel(simulated), action, p.Symbol, roi, line, res.OrderId)
			}
		}
	}
}

func binanceTPSLAction(simulated bool, cfg binanceTPSLConf, symbol string, roi, lever float64) (string, float64) {
	if cfg.Mode == "vol" {
		amp := binanceAvgAmplitudePct(simulated, symbol, cfg.VolKlt, cfg.VolBars)
		if amp <= 0 {
			return "", 0
		}
		tpLine := amp * cfg.TpMult * lever
		slLine := -math.Max(amp*cfg.SlMult*lever, okxTPSLMinSlAccountPct)
		switch {
		case cfg.TpMult > 0 && roi >= tpLine:
			return "止盈", tpLine
		case roi <= slLine:
			return "止损", slLine
		}
		return "", 0
	}
	if cfg.TpPct > 0 && roi >= cfg.TpPct {
		return "止盈", cfg.TpPct
	}
	if cfg.SlPct > 0 && roi <= -cfg.SlPct {
		return "止损", -cfg.SlPct
	}
	return "", 0
}
