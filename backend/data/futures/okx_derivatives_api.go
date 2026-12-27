package futures

import (
	"context"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"time"
)

// OKXDerivPoint 资金费率或持仓量历史点。Time 为 Unix 毫秒。
type OKXDerivPoint struct {
	Time  int64   `json:"time"`
	Value float64 `json:"value"`
}

// OKXDerivativesBundle 单个 OKX 合约的资金费率与持仓量历史。
type OKXDerivativesBundle struct {
	InstId              string          `json:"instId"`
	FundingRateHistory  []OKXDerivPoint `json:"fundingRateHistory"`
	OpenInterestHistory []OKXDerivPoint `json:"openInterestHistory"`
}

func okxHistPeriod(period string) string {
	switch period {
	case "5m", "15m", "30m", "1H", "2H", "4H", "1D":
		return period
	case "1h":
		return "1H"
	case "1d":
		return "1D"
	default:
		return "1H"
	}
}

// GetOKXDerivatives 拉取资金费率历史与持仓量历史。period 用于持仓量粒度。
func GetOKXDerivatives(symbol, period string, limit int) *OKXDerivativesBundle {
	instId, _, ok := ResolveOKXInstId(symbol, "")
	if !ok || instId == "" {
		return nil
	}
	if limit <= 0 {
		limit = 100
	}
	if limit > 100 {
		limit = 100
	}
	bundle := &OKXDerivativesBundle{InstId: instId}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()

	fundBody, err := okxCachedRequest(ctx, "funding-hist:"+instId, 60*time.Second,
		http.MethodGet, "/api/v5/public/funding-rate-history",
		url.Values{"instId": {instId}, "limit": {strconv.Itoa(limit)}})
	if err == nil {
		var rows []struct {
			FundingRate string `json:"fundingRate"`
			FundingTime string `json:"fundingTime"`
		}
		if okxDataList(fundBody, &rows) == nil {
			for _, r := range rows {
				ts, _ := strconv.ParseInt(r.FundingTime, 10, 64)
				rate, _ := strconv.ParseFloat(r.FundingRate, 64)
				if ts > 0 {
					bundle.FundingRateHistory = append(bundle.FundingRateHistory, OKXDerivPoint{Time: ts, Value: rate})
				}
			}
			sort.Slice(bundle.FundingRateHistory, func(i, j int) bool {
				return bundle.FundingRateHistory[i].Time < bundle.FundingRateHistory[j].Time
			})
		}
	}

	oiBody, err := okxCachedRequest(ctx, "oi-hist:"+instId+":"+okxHistPeriod(period), 60*time.Second,
		http.MethodGet, "/api/v5/rubik/stat/contracts/open-interest-history",
		url.Values{"instId": {instId}, "period": {okxHistPeriod(period)}})
	if err == nil {
		var rows [][]string
		if okxDataList(oiBody, &rows) == nil {
			for _, r := range rows {
				if len(r) < 2 {
					continue
				}
				ts, _ := strconv.ParseInt(r[0], 10, 64)
				oi, _ := strconv.ParseFloat(r[1], 64)
				if ts > 0 {
					bundle.OpenInterestHistory = append(bundle.OpenInterestHistory, OKXDerivPoint{Time: ts, Value: oi})
				}
			}
			sort.Slice(bundle.OpenInterestHistory, func(i, j int) bool {
				return bundle.OpenInterestHistory[i].Time < bundle.OpenInterestHistory[j].Time
			})
		}
	}
	return bundle
}
