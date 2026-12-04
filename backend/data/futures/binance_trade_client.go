package futures

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"go-stock/backend/db"
	"go-stock/backend/logger"

	"github.com/go-resty/resty/v2"

	stockdata "go-stock/backend/data"
)

// 币安 USDT-M 合约交易签名客户端。
//
// 与 OKX 客户端（okx_client.go）同模式：
//   - 双通道网络：直连优先，失败自动降级到设置里的「合约代理」（Settings.BinanceProxy，
//     与 OKX/Bitget 共用同一设置项），复用币安行情客户端的通道状态与并发闸门；
//   - 双环境：模拟盘走 testnet.binancefuture.com（币安测试网，密钥与主网完全独立），
//     实盘走 fapi.binance.com，按调用方显式指定的环境选用对应密钥，不做全局开关；
//   - 私有接口签名：全部参数放查询串，追加 timestamp（毫秒）与 recvWindow，
//     signature = hex(hmac_sha256(secretKey, 查询串))，请求头 X-MBX-APIKEY 携带 API Key；
//     POST 同样用查询串传参（币安支持），避免请求体参与签名带来的编码问题。
//
// 凭证存于 Settings 表：实盘 binance_api_key/binance_secret_key，
// 模拟盘 binance_test_api_key/binance_test_secret_key（testnet 与主网密钥互不通用）。

const (
	binanceTradeTestBase = "https://testnet.binancefuture.com"
	binanceRecvWindow    = 10000
)

// binanceTradeCredentials 一套环境凭证。
type binanceTradeCredentials struct {
	apiKey    string
	secretKey string
	simulated bool
}

// binanceTradeGetCredentialsForEnv 按环境读取凭证：simulated=true 取 testnet 模拟盘密钥，
// false 取实盘密钥。未配置时返回 nil。
func binanceTradeGetCredentialsForEnv(simulated bool) *binanceTradeCredentials {
	if db.Dao == nil {
		return nil
	}
	cfg := stockdata.GetSettingConfig()
	if cfg == nil || cfg.Settings == nil {
		return nil
	}
	key := strings.TrimSpace(cfg.BinanceApiKey)
	secret := strings.TrimSpace(cfg.BinanceSecretKey)
	if simulated {
		key = strings.TrimSpace(cfg.BinanceTestApiKey)
		secret = strings.TrimSpace(cfg.BinanceTestSecretKey)
	}
	if key == "" || secret == "" {
		return nil
	}
	return &binanceTradeCredentials{apiKey: key, secretKey: secret, simulated: simulated}
}

// binanceTradeCredMissingErrorForEnv 按环境给出针对性的凭证缺失提示。
func binanceTradeCredMissingErrorForEnv(simulated bool) error {
	if simulated {
		return errors.New("未配置币安模拟盘（testnet）API 凭证，请在设置页币安区块填写「模拟盘 API Key/SecretKey」（币安测试网单独申请，与实盘密钥不通用）")
	}
	return errors.New("未配置币安实盘 API 凭证，请在设置页币安区块填写「实盘 API Key/SecretKey」")
}

// binanceTradeEnabled 交易开关：关闭时 AI/面板不允许下单/撤单（查询不受限）。
func binanceTradeEnabled() bool {
	if db.Dao == nil {
		return false
	}
	cfg := stockdata.GetSettingConfig()
	if cfg == nil || cfg.Settings == nil {
		return false
	}
	return cfg.BinanceEnableTrade
}

// ===== 错误类型 =====

// binanceTradeBizError 币安业务错误（HTTP 非 200 且响应体带 {code,msg}，如 -1121 invalid symbol）。
// 业务错误不触发通道切换。
type binanceTradeBizError struct {
	code int
	msg  string
}

func (e *binanceTradeBizError) Error() string {
	return fmt.Sprintf("币安错误 %d: %s", e.code, e.msg)
}

// isBinanceTradeChannelFailure 判断错误是否应触发通道切换。
// 复用行情侧的 binanceHTTPError 判定；交易侧业务错误（签名失败、参数错误）不切换。
func isBinanceTradeChannelFailure(err error) bool {
	var be *binanceTradeBizError
	if errors.As(err, &be) {
		return false
	}
	var he *binanceHTTPError
	if errors.As(err, &he) {
		switch he.statusCode {
		case http.StatusForbidden, http.StatusRequestTimeout, 418, http.StatusTooManyRequests,
			http.StatusUnavailableForLegalReasons, http.StatusInternalServerError,
			http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
			return true
		}
		return false
	}
	return true
}

// parseBinanceTradeError 非 200 响应转错误：响应体带 {code,msg} 时返回业务错误（保留完整错误信息），
// 否则返回 HTTP 错误（复用行情侧类型，供通道判定）。
func parseBinanceTradeError(statusCode int, body string) error {
	var env struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.Unmarshal([]byte(body), &env); err == nil && env.Code != 0 {
		return &binanceTradeBizError{code: env.Code, msg: env.Msg}
	}
	return &binanceHTTPError{statusCode: statusCode, body: stockdata.TruncateForLog(body)}
}

// ===== 签名与请求 =====

// binanceTradeSign 计算签名：hex(hmac_sha256(secretKey, 查询串))。
func binanceTradeSign(secretKey, queryString string) string {
	mac := hmac.New(sha256.New, []byte(secretKey))
	mac.Write([]byte(queryString))
	return hex.EncodeToString(mac.Sum(nil))
}

// ===== 服务器时间校准 =====

// 币安签名接口校验 timestamp 与服务器时间的偏差（默认 ±1s + recvWindow），
// 本机时钟偏差过大时会返回 -1021。此处按环境缓存「本机时间 - 服务器时间」偏移，
// 签名时间戳用本机时间减去偏移得到服务器口径时间；偏移定期（10 分钟）刷新。
var binanceTimeOffsetMs = [2]atomic.Int64{}
var binanceTimeOffsetFetchedAt = [2]atomic.Int64{}

// binanceFetchTimeOffset 拉取 /fapi/v1/time 计算偏移（本机 - 服务器，毫秒）；失败返回 0。
func binanceFetchTimeOffset(simulated bool) int64 {
	ctx, cancel := context.WithTimeout(context.Background(), binanceProxyTimeout)
	defer cancel()
	body, err := doBinanceTradeRequest(ctx, simulated, nil, http.MethodGet, "/fapi/v1/time", nil)
	if err != nil {
		logger.SugaredLogger.Warnf("获取币安服务器时间失败: sim=%v err=%v", simulated, err)
		return 0
	}
	var st struct {
		ServerTime int64 `json:"serverTime"`
	}
	if err := json.Unmarshal(body, &st); err != nil || st.ServerTime <= 0 {
		return 0
	}
	return time.Now().UnixMilli() - st.ServerTime
}

// binanceResetTimeOffset 偏移失效（如 -1021 重试前调用）。
func binanceResetTimeOffset(simulated bool) {
	binanceTimeOffsetMs[specIdx(simulated)].Store(0)
	binanceTimeOffsetFetchedAt[specIdx(simulated)].Store(0)
}

// binanceServerTimestamp 服务器口径的毫秒时间戳（用于签名参数 timestamp）。
func binanceServerTimestamp(simulated bool) int64 {
	idx := specIdx(simulated)
	now := time.Now().UnixMilli()
	fetchedAt := binanceTimeOffsetFetchedAt[idx].Load()
	off := binanceTimeOffsetMs[idx].Load()
	if off == 0 || fetchedAt == 0 || now-fetchedAt > 10*60*1000 {
		off = binanceFetchTimeOffset(simulated)
		if off != 0 {
			binanceTimeOffsetMs[idx].Store(off)
			binanceTimeOffsetFetchedAt[idx].Store(now)
		}
	}
	return now - off
}

// binanceTradeDoOnce 通过指定通道发起一次请求。private=true 时签名并携带 API Key；
// 全部参数放查询串（POST 亦然），签名针对最终发送的查询串原文计算。
func binanceTradeDoOnce(ctx context.Context, cli *resty.Client, cred *binanceTradeCredentials, method, base, path string, params url.Values) ([]byte, error) {
	if cli == nil {
		return nil, errors.New("币安 HTTP 客户端不可用")
	}

	query := ""
	if len(params) > 0 {
		query = params.Encode()
	}
	if cred != nil {
		if query != "" {
			query += "&"
		}
		query += "timestamp=" + strconv.FormatInt(binanceServerTimestamp(cred.simulated), 10) +
			"&recvWindow=" + strconv.Itoa(binanceRecvWindow)
		sig := binanceTradeSign(cred.secretKey, query)
		query += "&signature=" + sig
	}

	req := cli.R().SetContext(ctx)
	req.SetHeader("X-MBX-APIKEY", func() string {
		if cred != nil {
			return cred.apiKey
		}
		return ""
	}())

	full := base + path
	if query != "" {
		full += "?" + query
	}
	var resp *resty.Response
	var err error
	if method == http.MethodPost {
		resp, err = req.Post(full)
	} else if method == http.MethodDelete {
		resp, err = req.Delete(full)
	} else {
		resp, err = req.Get(full)
	}
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, parseBinanceTradeError(resp.StatusCode(), resp.String())
	}
	return resp.Body(), nil
}

// binanceTradeBaseURL 环境对应的基础地址。
func binanceTradeBaseURL(simulated bool) string {
	if simulated {
		return binanceTradeTestBase
	}
	return binanceFapiBase
}

// doBinanceTradeRequest 带双通道降级的币安交易请求。
// 复用行情客户端的直连/代理 resty client 与通道状态（网络条件相同，故障感知共享）；
// cred 为 nil 表示公共接口（如 testnet 的 exchangeInfo/ticker）。
func doBinanceTradeRequest(ctx context.Context, simulated bool, cred *binanceTradeCredentials, method, path string, params url.Values) ([]byte, error) {
	// 信号量获取加超时：并发积压时快速失败并给出明确错误，而不是无限 pending
	select {
	case binanceSemaphore <- struct{}{}:
		defer func() { <-binanceSemaphore }()
	case <-ctx.Done():
		return nil, fmt.Errorf("币安并发通道繁忙（等待超时）: path=%s", path)
	}

	base := binanceTradeBaseURL(simulated)
	var lastErr error
	var proxyErr, directErr error
	proxyCli := binanceProxyClient()
	// 配置了「合约代理」：代理优先（币安需翻墙，直连大概率被墙），失败兜底直连；
	// 未配置代理：直连优先，失败按冷却机制临时切换代理重试
	attemptDirectFirst := proxyCli == nil && !binancePreferProxy()

	if proxyCli != nil {
		body, err := binanceTradeDoOnce(ctx, proxyCli, cred, method, base, path, params)
		if err == nil {
			return body, nil
		}
		lastErr = err
		proxyErr = err
		logger.SugaredLogger.Warnf("币安交易代理通道失败，兜底直连: path=%s err=%v", path, err)
	} else if attemptDirectFirst {
		body, err := binanceTradeDoOnce(ctx, binanceDirectClient(), cred, method, base, path, params)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !isBinanceTradeChannelFailure(err) {
			return nil, err
		}
		binanceMarkDirectFailed()
		directErr = err
		logger.SugaredLogger.Warnf("币安交易直连失败，尝试代理通道: path=%s err=%v", path, err)
	}

	if proxyCli == nil {
		if proxyCli = binanceProxyClient(); proxyCli != nil {
			body, err := binanceTradeDoOnce(ctx, proxyCli, cred, method, base, path, params)
			if err == nil {
				return body, nil
			}
			lastErr = err
			proxyErr = err
			logger.SugaredLogger.Warnf("币安交易代理通道失败: path=%s err=%v", path, err)
		}
	} else {
		// 代理优先失败，兜底回试直连
		body, err := binanceTradeDoOnce(ctx, binanceDirectClient(), cred, method, base, path, params)
		if err == nil {
			return body, nil
		}
		lastErr = err
		directErr = err
	}

	if lastErr == nil {
		lastErr = errors.New("币安交易接口不可达，请在设置中配置合约代理")
	}
	// 业务错误（服务器明确响应）优先直传：不能与通道错误合并包装，否则
	// errors.As 取不到 binanceTradeBizError，调用方（如错误码翻译）会误判
	var pe *binanceTradeBizError
	if errors.As(proxyErr, &pe) {
		return nil, pe
	}
	if errors.As(directErr, &pe) {
		return nil, pe
	}
	if proxyErr != nil && directErr != nil {
		lastErr = fmt.Errorf("代理通道: %v；直连通道: %w", proxyErr, directErr)
	}
	return nil, lastErr
}
