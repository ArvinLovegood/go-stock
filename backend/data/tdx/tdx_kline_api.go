package tdx

import (
	"fmt"
	stockdata "go-stock/backend/data"
	stockcode "go-stock/backend/data/code"
	"go-stock/backend/db"
	"go-stock/backend/logger"
	"go-stock/backend/models"
	"sort"
	"strings"
	"sync"
	"time"

	gotdx "github.com/bensema/gotdx"
	"github.com/bensema/gotdx/proto"
	"github.com/bensema/gotdx/types"
)

type TdxKLineApi struct {
	client      *gotdx.Client
	macClient   *gotdx.Client
	macExClient *gotdx.Client
	mu          sync.Mutex // 保护 client
	macMu       sync.Mutex // 保护 macClient
	macExMu     sync.Mutex // 保护 macExClient
}

var (
	tdxApiInstance *TdxKLineApi
	tdxApiOnce     sync.Once
)

func NewTdxKLineApi() *TdxKLineApi {
	tdxApiOnce.Do(func() {
		tdxApiInstance = &TdxKLineApi{}
	})
	return tdxApiInstance
}

// tdxTimeoutSec 返回 TDX 客户端的连接与读写超时（秒）。
// TDX 是 TCP 二进制行情协议，正常 RTT 亚秒级，8 秒已足够宽裕。
// 注意：不能沿用 CrawlTimeOut（默认 60s，为 HTTP 爬虫设计）——
// 配合逐地址重试会导致网络不佳时单次工具调用卡数分钟（用户反馈"AI 分析卡住"的根因）。
func tdxTimeoutSec() int {
	return 8
}

const (
	// tdxProbeTimeout 拨测单个行情主站的 TCP 超时
	tdxProbeTimeout = 3 * time.Second
	// tdxProbeCacheTTL 拨测结果缓存时长：主站可达性分钟级稳定，避免每次重连都全量拨测
	tdxProbeCacheTTL = 10 * time.Minute
	// tdxAllDownFallbackCount 全部主站不可达时保留的原始地址数（仅用于让连接快速失败返回错误）
	tdxAllDownFallbackCount = 3
)

type tdxProbeResult struct {
	addresses []string // 可达地址（按延迟升序）；全挂时为截断的原始地址
	allDown   bool
	expireAt  time.Time
}

var (
	tdxProbeMu    sync.Mutex
	tdxProbeCache = map[string]*tdxProbeResult{}
)

// tdxReachableAddresses 拨测主站列表，返回「首地址 + 备用地址池」（只含可达节点，按延迟升序）。
// 结果缓存 tdxProbeCacheTTL；全部不可达时只保留前 tdxAllDownFallbackCount 个原始地址，
// 让 gotdx 的逐地址连接快速失败，而不是遍历 38 个地址各等满超时。
func tdxReachableAddresses(kind string, hosts []gotdx.HostInfo) (string, []string) {
	tdxProbeMu.Lock()
	if entry, ok := tdxProbeCache[kind]; ok && time.Now().Before(entry.expireAt) {
		tdxProbeMu.Unlock()
		return entry.addresses[0], entry.addresses[1:]
	}
	tdxProbeMu.Unlock()

	// 锁外拨测（最多 tdxProbeTimeout，ProbeHosts 内部并发），避免持锁做网络等待
	results := gotdx.ProbeHosts(hosts, tdxProbeTimeout)
	addresses := make([]string, 0, len(hosts))
	for _, r := range results {
		if r.Reachable {
			addresses = append(addresses, r.Address)
		}
	}
	entry := &tdxProbeResult{expireAt: time.Now().Add(tdxProbeCacheTTL)}
	if len(addresses) == 0 {
		// 全部不可达（断网/防火墙）：保留少量原始地址让连接快速报错
		entry.allDown = true
		for _, h := range hosts {
			if len(addresses) >= tdxAllDownFallbackCount {
				break
			}
			addresses = append(addresses, h.Address())
		}
	}
	entry.addresses = addresses

	tdxProbeMu.Lock()
	tdxProbeCache[kind] = entry
	tdxProbeMu.Unlock()
	return addresses[0], addresses[1:]
}

// tdxClientOptions 组装三个客户端共用的基础选项：
// 短超时 + 只传可达地址（替代 WithAutoSelectFastest，避免 gotdx 对 unreachable 地址逐个等满超时的慢路径）。
func tdxClientOptions(addr string, pool []string) []gotdx.Option {
	opts := []gotdx.Option{
		gotdx.WithTimeoutSec(tdxTimeoutSec()),
		gotdx.WithTCPAddress(addr),
	}
	if len(pool) > 0 {
		opts = append(opts, gotdx.WithTCPAddressPool(pool...))
	}
	return opts
}

func (t *TdxKLineApi) newClient() *gotdx.Client {
	addr, pool := tdxReachableAddresses("main", gotdx.MainHosts())
	return gotdx.New(tdxClientOptions(addr, pool)...)
}

func (t *TdxKLineApi) newMACClient() *gotdx.Client {
	addr, pool := tdxReachableAddresses("mac", gotdx.MACHosts())
	opts := []gotdx.Option{
		gotdx.WithTimeoutSec(tdxTimeoutSec()),
		gotdx.WithMacTCPAddress(addr),
	}
	if len(pool) > 0 {
		opts = append(opts, gotdx.WithMacTCPAddressPool(pool...))
	}
	return gotdx.NewMAC(opts...)
}

func (t *TdxKLineApi) newMACExClient() *gotdx.Client {
	addr, pool := tdxReachableAddresses("macEx", gotdx.MACExHosts())
	opts := []gotdx.Option{
		gotdx.WithTimeoutSec(tdxTimeoutSec()),
		gotdx.WithMacExTCPAddress(addr),
	}
	if len(pool) > 0 {
		opts = append(opts, gotdx.WithMacExTCPAddressPool(pool...))
	}
	return gotdx.NewMACEx(opts...)
}

func (t *TdxKLineApi) ensureClient() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.client == nil {
		t.client = t.newClient()
	}
	return nil
}

func (t *TdxKLineApi) reconnect() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.client != nil {
		t.client.Disconnect()
	}
	t.client = t.newClient()
	return nil
}

func (t *TdxKLineApi) ensureMACClient() error {
	t.macMu.Lock()
	defer t.macMu.Unlock()
	if t.macClient == nil {
		t.macClient = t.newMACClient()
	}
	return nil
}

func (t *TdxKLineApi) reconnectMAC() error {
	t.macMu.Lock()
	defer t.macMu.Unlock()
	if t.macClient != nil {
		t.macClient.Disconnect()
	}
	t.macClient = t.newMACClient()
	return nil
}

func (t *TdxKLineApi) ensureMACExClient() error {
	t.macExMu.Lock()
	defer t.macExMu.Unlock()
	if t.macExClient == nil {
		t.macExClient = t.newMACExClient()
	}
	return nil
}

func (t *TdxKLineApi) reconnectMACEx() error {
	t.macExMu.Lock()
	defer t.macExMu.Unlock()
	if t.macExClient != nil {
		t.macExClient.Disconnect()
	}
	t.macExClient = t.newMACExClient()
	return nil
}

func tdxMarketFromStockCode(stockCode string) (uint8, string) {
	code := strings.ToUpper(strings.TrimSpace(stockCode))
	if strings.Contains(code, ".") {
		parts := strings.Split(code, ".")
		if len(parts) == 2 {
			market := parts[1]
			pureCode := parts[0]
			switch market {
			case "SH", "SS":
				return uint8(types.MarketSH), pureCode
			case "SZ":
				return uint8(types.MarketSZ), pureCode
			case "BJ":
				return uint8(types.MarketBJ), pureCode
			case "HK":
				return uint8(types.MarketHK), pureCode
			case "US":
				return uint8(types.MarketUSA), pureCode
			}
		}
	}
	if strings.HasPrefix(code, "SH") || strings.HasPrefix(code, "SZ") || strings.HasPrefix(code, "BJ") {
		marketStr := code[:2]
		pureCode := code[2:]
		switch strings.ToUpper(marketStr) {
		case "SH":
			return uint8(types.MarketSH), pureCode
		case "SZ":
			return uint8(types.MarketSZ), pureCode
		case "BJ":
			return uint8(types.MarketBJ), pureCode
		}
	}
	// hk00700 → MarketHK, "00700"
	if strings.HasPrefix(code, "HK") {
		return uint8(types.MarketHK), code[2:]
	}
	// usAAPL → MarketUSA, "AAPL"
	if strings.HasPrefix(code, "US") {
		return uint8(types.MarketUSA), code[2:]
	}
	// gb_AAPL → MarketUSA, "AAPL"
	if strings.HasPrefix(code, "GB_") {
		return uint8(types.MarketUSA), code[3:]
	}
	if len(code) >= 1 {
		first := code[0:1]
		switch first {
		case "6":
			return uint8(types.MarketSH), code
		case "0", "3":
			return uint8(types.MarketSZ), code
		case "8", "9":
			return uint8(types.MarketBJ), code
		}
	}
	return uint8(types.MarketSH), code
}

// TdxMarketFromStockCode 是 tdxMarketFromStockCode 的导出版本，供外部包调用
func TdxMarketFromStockCode(stockCode string) (uint8, string) {
	return tdxMarketFromStockCode(stockCode)
}

// macExMarketFromStockCode 将港美股/中证指数代码转为扩展行情的 category 值和纯代码。
// 港股：主板 category=31，创业板 category=48（代码 08 开头为创业板）。
// 美股：category=74。
// 中证指数（.CSI 后缀，如 930599.CSI）：category=62（ExCategoryCSIIndex），
//
//	用于 930XXX/000XXX 等中证指数公司发布且无沪/深市镜像代码的指数（如中证高端装备制造 930599）。
//	注意：000300.SH/000852.SH/000510.SH 等有沪市镜像代码的指数仍走 tdxMarketFromStockCode + MAC 主客户端。
//
// A股代码返回 ok=false，应使用 tdxMarketFromStockCode + MAC 客户端。
func macExMarketFromStockCode(stockCode string) (category uint8, code string, ok bool) {
	upper := strings.ToUpper(strings.TrimSpace(stockCode))
	if strings.Contains(upper, ".") {
		parts := strings.Split(upper, ".")
		if len(parts) == 2 {
			switch parts[1] {
			case "HK":
				return hkCategoryFromCode(parts[0]), parts[0], true
			case "US":
				return uint8(types.ExCategoryUSStock), parts[0], true
			case "CSI":
				return uint8(types.ExCategoryCSIIndex), parts[0], true
			}
		}
	}
	if strings.HasPrefix(upper, "HK") {
		c := upper[2:]
		return hkCategoryFromCode(c), c, true
	}
	if strings.HasPrefix(upper, "US") {
		return uint8(types.ExCategoryUSStock), upper[2:], true
	}
	if strings.HasPrefix(upper, "GB_") {
		return uint8(types.ExCategoryUSStock), upper[3:], true
	}
	return 0, "", false
}

// hkCategoryFromCode 根据港股代码判断板块分类：08 开头为创业板(48)，其余为主板(31)
func hkCategoryFromCode(code string) uint8 {
	if len(code) >= 2 && code[:2] == "08" {
		return 48 // 香港创业板
	}
	return 31 // 香港主板
}

func (t *TdxKLineApi) GetCallAuction(stockCode string, start uint32, count uint32) *[]stockdata.TdxCallAuctionData {
	result := &[]stockdata.TdxCallAuctionData{}
	if err := t.ensureClient(); err != nil {
		logger.SugaredLogger.Errorf("TdxKLine ensureClient error: %v", err)
		return result
	}
	if count <= 0 {
		count = 500
	}
	market, code := tdxMarketFromStockCode(stockCode)

	t.mu.Lock()
	list, err := t.client.StockAuction(market, code, start, count)
	t.mu.Unlock()

	if err != nil {
		logger.SugaredLogger.Warnf("TdxKLine StockAuction error: %v, reconnecting...", err)
		if reconnectErr := t.reconnect(); reconnectErr != nil {
			logger.SugaredLogger.Errorf("TdxKLine reconnect error: %v", reconnectErr)
			return result
		}
		t.mu.Lock()
		list, err = t.client.StockAuction(market, code, start, count)
		t.mu.Unlock()
		if err != nil {
			logger.SugaredLogger.Errorf("TdxKLine StockAuction retry error: %v", err)
			return result
		}
	}

	converted := convertAuctionData(list)
	return &converted
}

func convertAuctionData(list []proto.AuctionData) []stockdata.TdxCallAuctionData {
	result := make([]stockdata.TdxCallAuctionData, 0, len(list))
	for _, item := range list {
		flagStr := "买盘"
		if item.Flag < 0 {
			flagStr = "卖盘"
		}
		result = append(result, stockdata.TdxCallAuctionData{
			Time:      item.Time,
			Price:     fmt.Sprintf("%.2f", item.Price),
			Matched:   fmt.Sprintf("%d", item.Matched),
			Unmatched: fmt.Sprintf("%d", item.Unmatched),
			Flag:      flagStr,
		})
	}
	return result
}

func (t *TdxKLineApi) GetCallAuctionLatest(stockCode string) *stockdata.TdxCallAuctionData {
	data := t.GetCallAuction(stockCode, 0, 500)
	if data == nil || len(*data) == 0 {
		return nil
	}
	last := &(*data)[len(*data)-1]
	return last
}

// convertMACAuctionData 将 gotdx 的 MAC 竞价数据（港美股，proto.MACAuctionItem）转换为统一的 TdxCallAuctionData。
// 与 A股的 proto.AuctionData 差异：Unmatched 为 int32（带符号），用 %d 即可正确格式化。
func convertMACAuctionData(list []proto.MACAuctionItem) []stockdata.TdxCallAuctionData {
	result := make([]stockdata.TdxCallAuctionData, 0, len(list))
	for _, item := range list {
		flagStr := "买盘"
		if item.Flag < 0 {
			flagStr = "卖盘"
		}
		result = append(result, stockdata.TdxCallAuctionData{
			Time:      item.Time,
			Price:     fmt.Sprintf("%.2f", item.Price),
			Matched:   fmt.Sprintf("%d", item.Matched),
			Unmatched: fmt.Sprintf("%d", item.Unmatched),
			Flag:      flagStr,
		})
	}
	return result
}

// GetMACCallAuction 通过 MAC 主客户端（gotdx.NewMAC，端口7709）获取港美股集合竞价明细。
// MACAuction 走 MAC 主行情协议（0x123D），用 market+code 寻址，必须用 macClient，不能用 macExClient。
func (t *TdxKLineApi) GetMACCallAuction(stockCode string, start uint32, count uint32) *[]stockdata.TdxCallAuctionData {
	result := &[]stockdata.TdxCallAuctionData{}
	if err := t.ensureMACClient(); err != nil {
		logger.SugaredLogger.Errorf("TdxKLine ensureMACClient error: %v", err)
		return result
	}
	if count <= 0 {
		count = 500
	}
	market, code := tdxMarketFromStockCode(stockCode)

	t.macMu.Lock()
	list, err := t.macClient.MACAuction(market, code, start, count)
	t.macMu.Unlock()

	if err != nil {
		logger.SugaredLogger.Warnf("TdxKLine MACAuction error: %v, reconnecting...", err)
		if reconnectErr := t.reconnectMAC(); reconnectErr != nil {
			logger.SugaredLogger.Errorf("TdxKLine reconnectMAC error: %v", reconnectErr)
			return result
		}
		t.macMu.Lock()
		list, err = t.macClient.MACAuction(market, code, start, count)
		t.macMu.Unlock()
		if err != nil {
			logger.SugaredLogger.Errorf("TdxKLine MACAuction retry error: %v", err)
			return result
		}
	}

	converted := convertMACAuctionData(list)
	return &converted
}

// GetCallAuctionAuto 统一集合竞价调度入口：港股/美股走 MAC 主客户端的 MACAuction，A股走主行情客户端的 StockAuction。
func (t *TdxKLineApi) GetCallAuctionAuto(stockCode string, start uint32, count uint32) *[]stockdata.TdxCallAuctionData {
	market, _ := tdxMarketFromStockCode(stockCode)
	// 港股(MarketHK)/美股(MarketUSA) 走 MAC 主客户端的 MACAuction
	if market == uint8(types.MarketHK) || market == uint8(types.MarketUSA) {
		return t.GetMACCallAuction(stockCode, start, count)
	}
	// A股(SH/SZ/BJ) 走主行情客户端的 StockAuction
	return t.GetCallAuction(stockCode, start, count)
}

// tdxAdjustFromFlag 将前端传入的复权标识字符串映射为 gotdx 的复权常量。
// adjustFlag 取值："qfq"→前复权(AdjustQFQ)、"hfq"→后复权(AdjustHFQ)、"none"/"0"→不复权(AdjustNone)。
// 当 adjustFlag 为空或无法识别时，返回 legacyDefault，保持各调用方原有硬编码默认行为。
func tdxAdjustFromFlag(adjustFlag string, legacyDefault uint16) uint16 {
	switch strings.ToLower(strings.TrimSpace(adjustFlag)) {
	case "qfq":
		return types.AdjustQFQ
	case "hfq":
		return types.AdjustHFQ
	case "none", "0":
		return types.AdjustNone
	default:
		return legacyDefault
	}
}

func (t *TdxKLineApi) GetKLineData(stockCode string, klt string, limit int, adjustFlag ...string) *[]stockdata.KLineData {
	result := &[]stockdata.KLineData{}
	if err := t.ensureClient(); err != nil {
		logger.SugaredLogger.Errorf("TdxKLine ensureClient error: %v", err)
		return result
	}
	if limit <= 0 {
		limit = 500
	}
	market, code := tdxMarketFromStockCode(stockCode)

	aggSrc, aggN := tdxAggregationParams(klt)
	actualKlt := klt
	if aggSrc != "" {
		actualKlt = aggSrc
	}

	klineType := tdxKLineTypeFromKlt(actualKlt)
	if klineType < 0 {
		logger.SugaredLogger.Warnf("TdxKLine: unsupported klt %s", klt)
		return result
	}

	fetchCount := limit
	if aggN > 1 {
		fetchCount = limit * aggN
		if fetchCount > 8000 {
			fetchCount = 8000
		}
	}

	adjust := tdxAdjustFromFlag(stockdata.AdjustFlagFromVariadic(adjustFlag...), types.AdjustQFQ)

	t.mu.Lock()
	bars, err := t.client.StockKLine(uint16(klineType), market, code, 0, uint16(fetchCount), 0, adjust)
	t.mu.Unlock()

	if err != nil {
		logger.SugaredLogger.Warnf("TdxKLine StockKLine error: %v, reconnecting...", err)
		if reconnectErr := t.reconnect(); reconnectErr != nil {
			logger.SugaredLogger.Errorf("TdxKLine reconnect error: %v", reconnectErr)
			return result
		}
		t.mu.Lock()
		bars, err = t.client.StockKLine(uint16(klineType), market, code, 0, uint16(fetchCount), 0, adjust)
		t.mu.Unlock()
		if err != nil {
			logger.SugaredLogger.Errorf("TdxKLine StockKLine retry error: %v", err)
			return result
		}
	}

	if len(bars) == 0 {
		return result
	}

	converted := convertTdxKLine(bars)

	if aggN > 1 {
		converted = *AggregateKLineEveryN(&converted, aggN)
	}

	return &converted
}

func tdxKLineTypeFromKlt(klt string) int {
	switch klt {
	case "1":
		return 8
	case "5":
		return 0
	case "15":
		return 1
	case "30":
		return 2
	case "60":
		return 3
	case "101":
		return 4
	case "102":
		return 5
	case "103":
		return 6
	case "104":
		return 10
	case "106":
		return 11
	default:
		return -1
	}
}

func tdxAggregationParams(klt string) (srcKlt string, n int) {
	switch klt {
	case "10":
		return "1", 10
	case "120":
		return "60", 2
	case "105":
		return "102", 26
	default:
		return "", 1
	}
}

// GetMACKLineData 通过 MAC 行情接口获取 K 线数据
// A股使用 MAC 主客户端（MACSymbolBars），港美股/中证指数使用 MAC Ex 扩展行情客户端（ExKLine2）
// adjustFlag 可选，控制复权类型："qfq"前复权(默认A股)、"hfq"后复权、"none"/"0"不复权(默认港股)；
// 港美股/中证指数 ExKLine2 协议不支持复权参数，adjustFlag 对其无效；东方财富降级源支持复权。
func (t *TdxKLineApi) GetMACKLineData(stockCode string, klt string, limit int, adjustFlag ...string) *[]stockdata.KLineData {
	if limit <= 0 {
		limit = 500
	}

	// 海外指数（100.XXX，如 100.DJIA 道琼斯/100.SPX 标普500/100.NDX 纳斯达克/100.HSI 恒生）：
	// MAC 主客户端不识别此类代码（tdxMarketFromStockCode 会落入 default 返回 MarketSH，
	// MACSymbolBars 把 "100.DJIA" 当沪市代码查询返回错误非空数据），直接返回空让回退链走东方财富。
	// 东方财富 secid=100.DJIA 等即为有效格式（convertStockCode 原样返回）。
	if stockcode.IsGlobalIndexCode(stockCode) {
		return &[]stockdata.KLineData{}
	}

	flag := stockdata.AdjustFlagFromVariadic(adjustFlag...)

	// 判断是否港美股/中证指数（.CSI 后缀）
	if exMarket, exCode, ok := macExMarketFromStockCode(stockCode); ok {
		// 港美股/中证指数统一走 MAC Ex 扩展行情（ExKLine2，港股主板=31/创业板=48/美股=74/中证指数=62）。
		// 注意：MAC 主客户端（MACSymbolBars）不支持港美股 market=3/4，会忽略 market 参数，
		// 把 5 位港股代码当 A 股 6 位代码处理（如 02202→002202.SZ 金风科技），返回错误的非空数据，
		// 因此港美股不再尝试 MAC 主源，直接走 ExKLine2（ExKLine2 协议不支持复权参数，忽略 adjustFlag）。
		// 中证指数（930XXX 等）无沪/深市镜像代码，MAC 主客户端同样无法寻址，必须走 ExKLine2 + category=62。
		return t.getMACExKLineData(exMarket, exCode, klt, limit)
	}

	// A股走 MAC 客户端，默认前复权
	aAdjust := tdxAdjustFromFlag(flag, types.AdjustQFQ)
	return t.getMACMainKLineDataEx(stockCode, klt, limit, aAdjust)
}

// macSymbolBarsPaged 项目侧手动分页拉取 MAC K 线（绕过 gotdx 库内自动分页缺陷）。
// 实测（见 kline_paging_diag_test.go TestKlinePagingSourceDiag）：MAC 服务器单请求上限 699 根
// （请求 700 只回 699），gotdx 库内分页以「本页返回数 < 请求数」判定历史到底，导致深取
// 必然在第 1 页提前终止；而 start 偏移完全有效。因此这里每页请求 700 根、按实际返回数推进
// start 偏移，按 DateTime 去重防止边界重叠，累计到 deep 根或服务器返回 0 根（历史取尽）为止。
// 持有 t.macMu 的调用方负责加锁。
func (t *TdxKLineApi) macSymbolBarsPaged(market uint8, code string, klineType uint16, deep int, adjust uint16) []proto.MACSymbolBar {
	all := make([]proto.MACSymbolBar, 0, deep)
	seen := make(map[string]struct{}, deep)
	const page = 700
	offset := uint32(0)
	for len(all) < deep {
		bars, err := t.macClient.MACSymbolBars(market, code, klineType, 1, offset, page, adjust)
		if err != nil {
			logger.SugaredLogger.Warnf("MACSymbolBars paged offset=%d error: %v", offset, err)
			break
		}
		if len(bars) == 0 {
			break
		}
		added := 0
		for _, b := range bars {
			key := b.DateTime.Format("2006-01-02 15:04:05")
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			all = append(all, b)
			added++
		}
		// 整页全部重复时停止，避免死循环
		if added == 0 {
			break
		}
		offset += uint32(len(bars))
	}
	// MAC 每页内升序（旧→新）、页间按 start 递减（新→旧）返回，直接拼接是乱序，
	// 必须整体按时间升序排序后才是正确的历史序列
	sort.Slice(all, func(i, j int) bool { return all[i].DateTime.Before(all[j].DateTime) })
	if len(all) > deep {
		// 排序后丢弃最旧的超出部分，保留最近 deep 根（与单次请求 limit 语义一致）
		all = all[len(all)-deep:]
	}
	return all
}

// getMACMainKLineDataEx A股走 MAC 主客户端，adjust 指定复权类型（默认前复权 AdjustQFQ）
func (t *TdxKLineApi) getMACMainKLineDataEx(stockCode string, klt string, limit int, adjust uint16) *[]stockdata.KLineData {
	result := &[]stockdata.KLineData{}
	if err := t.ensureMACClient(); err != nil {
		logger.SugaredLogger.Errorf("TdxKLine ensureMACClient error: %v", err)
		return result
	}
	market, code := tdxMarketFromStockCode(stockCode)

	aggSrc, aggN := tdxAggregationParams(klt)
	actualKlt := klt
	if aggSrc != "" {
		actualKlt = aggSrc
	}

	klineType := tdxKLineTypeFromKlt(actualKlt)
	if klineType < 0 {
		logger.SugaredLogger.Warnf("TdxKLine MAC: unsupported klt %s", klt)
		return result
	}

	fetchCount := uint32(limit)
	if aggN > 1 {
		fetchCount = uint32(limit * aggN)
		if fetchCount > 8000 {
			fetchCount = 8000
		}
	}

	t.macMu.Lock()
	bars := t.macSymbolBarsPaged(market, code, uint16(klineType), int(fetchCount), adjust)
	t.macMu.Unlock()

	if len(bars) == 0 {
		logger.SugaredLogger.Warnf("TdxKLine MACSymbolBars empty, reconnecting...")
		if reconnectErr := t.reconnectMAC(); reconnectErr != nil {
			logger.SugaredLogger.Errorf("TdxKLine reconnectMAC error: %v", reconnectErr)
			return result
		}
		t.macMu.Lock()
		bars = t.macSymbolBarsPaged(market, code, uint16(klineType), int(fetchCount), adjust)
		t.macMu.Unlock()
		if len(bars) == 0 {
			logger.SugaredLogger.Errorf("TdxKLine MACSymbolBars retry empty")
			return result
		}
	}

	if len(bars) == 0 {
		return result
	}

	converted := convertMACSymbolBar(bars)

	if aggN > 1 {
		converted = *AggregateKLineEveryN(&converted, aggN)
	}

	return &converted
}

// GetMACKLineDataBefore 按日期取「更早一段」K 线（图表向左拖动分页用）。
// MAC 协议本身只支持 start 偏移量、不支持日期区间，这里深取一段（8000 根上限）后按 end 日期过滤，
// 取 end（含）之前的最后 limit 根返回。A股/港美股/中证指数走同一入口。
// end 支持 8 位 YYYYMMDD、14 位 YYYYMMDDHHmmss 与 YYYY-MM-DD[ HH:mm] 等格式。
func (t *TdxKLineApi) GetMACKLineDataBefore(stockCode string, klt string, limit int, end string, adjustFlag ...string) *[]stockdata.KLineData {
	empty := &[]stockdata.KLineData{}
	cut := stockdata.KlineCutoffKey(end)
	if cut == "" {
		return empty
	}
	// 深取：日/周/月线 8000 根≈30 年，足以覆盖 A股全部历史；分钟线受 8000 根上限限制，
	// 深度有限但能连续翻若干页（比完全不能翻页好），东财可用时会作为补充源。
	const deep = 8000
	all := t.GetMACKLineData(stockCode, klt, deep, adjustFlag...)
	if all == nil || len(*all) == 0 {
		return empty
	}
	// 按时间过滤：只保留 <= cut 的根，再取最后 limit 根（即紧邻 cut 的更早一段）
	filtered := make([]stockdata.KLineData, 0, len(*all))
	for _, r := range *all {
		if stockdata.KlineCutoffKey(r.Day) <= cut {
			filtered = append(filtered, r)
		}
	}
	if len(filtered) == 0 {
		return empty
	}
	if limit > 0 && len(filtered) > limit {
		filtered = filtered[len(filtered)-limit:]
	}
	return &filtered
}

// GetKLineDataBefore 按日期取「更早一段」K 线（图表向左拖动分页用，普通通达信主站协议版）。
// 参考 gotdx 最新源码（client_unified.go 的 StockFullKLine）：StockKLine 的 start 是偏移量
// （0=最新一根，越大越旧），返回正序（旧→新）序列；主站协议单次 count 上限 800，
// 官方翻页封装每页仅 20 根太慢，这里仿其模式自写翻页循环（page=800）：
// 翻到本批最旧一根已覆盖 end（<= cut）或本页不足（历史取完）为止，累计 deep=8000 根上限，
// 转换/聚合后按 end 过滤取最后 limit 根。
// end 支持 8 位 YYYYMMDD、14 位 YYYYMMDDHHmmss 与 YYYY-MM-DD[ HH:mm] 等格式（同 GetMACKLineDataBefore）。
// 8 位日期（cut 落在 00:00）时按「日期部分 <= cut 日期部分」放宽比较：
// convertTdxKLine 的 Day 含时分（日线为 15:00），精确到分钟比较会把 end 当日的根误排除。
func (t *TdxKLineApi) GetKLineDataBefore(stockCode string, klt string, limit int, end string, adjustFlag ...string) *[]stockdata.KLineData {
	empty := &[]stockdata.KLineData{}
	cut := stockdata.KlineCutoffKey(end)
	if cut == "" {
		return empty
	}
	dateOnly := strings.HasSuffix(cut, " 00:00")

	aggSrc, aggN := tdxAggregationParams(klt)
	actualKlt := klt
	if aggSrc != "" {
		actualKlt = aggSrc
	}
	klineType := tdxKLineTypeFromKlt(actualKlt)
	if klineType < 0 {
		logger.SugaredLogger.Warnf("TdxKLine: unsupported klt %s", klt)
		return empty
	}
	adjust := tdxAdjustFromFlag(stockdata.AdjustFlagFromVariadic(adjustFlag...), types.AdjustQFQ)

	if err := t.ensureClient(); err != nil {
		logger.SugaredLogger.Errorf("TdxKLine ensureClient error: %v", err)
		return empty
	}

	const page = 800
	const deep = 8000
	market, code := tdxMarketFromStockCode(stockCode)

	fetchPage := func(start uint16) []proto.SecurityBar {
		t.mu.Lock()
		bars, err := t.client.StockKLine(uint16(klineType), market, code, start, page, 0, adjust)
		t.mu.Unlock()
		if err != nil {
			logger.SugaredLogger.Warnf("TdxKLine StockKLine(start=%d) error: %v, reconnecting...", start, err)
			if reconnectErr := t.reconnect(); reconnectErr != nil {
				logger.SugaredLogger.Errorf("TdxKLine reconnect error: %v", reconnectErr)
				return nil
			}
			t.mu.Lock()
			bars, err = t.client.StockKLine(uint16(klineType), market, code, start, page, 0, adjust)
			t.mu.Unlock()
			if err != nil {
				logger.SugaredLogger.Errorf("TdxKLine StockKLine(start=%d) retry error: %v", start, err)
				return nil
			}
		}
		return bars
	}

	// start=0 为最新一根、越大越旧，每页正序（旧→新）：更旧的新页拼在累计序列前面
	acc := make([]proto.SecurityBar, 0, deep)
	for start := uint16(0); ; start += page {
		batch := fetchPage(start)
		if batch == nil {
			return empty
		}
		if len(batch) > 0 {
			acc = append(batch, acc...)
		}
		// 本页不足一页说明历史已取完；本批最旧一根（batch[0]）已覆盖 end 则无需再往前翻
		if len(batch) < page {
			break
		}
		oldest := stockdata.KlineCutoffKey(batch[0].DateTime.Format("2006-01-02 15:04"))
		if klineKeyLE(oldest, cut, dateOnly) {
			break
		}
		if len(acc) >= deep {
			break
		}
	}
	if len(acc) == 0 {
		return empty
	}

	converted := convertTdxKLine(acc)
	if aggN > 1 {
		converted = *AggregateKLineEveryN(&converted, aggN)
	}

	// 按时间过滤：只保留 <= cut 的根，再取最后 limit 根（即紧邻 cut 的更早一段）
	filtered := filterKLineDataBefore(converted, cut, dateOnly, limit)
	if len(filtered) == 0 {
		return empty
	}
	return &filtered
}

// klineKeyLE 判断已归一化键（stockdata.KlineCutoffKey 的输出）key 是否落在 cut（含）之前。
// dateOnly（8 位日期 end，cut 归一为 00:00）时只比较日期部分：
// convertTdxKLine 的 Day 含时分（日线为 15:00），精确到分钟比较会把 end 当日的根误排除。
// key 为空串（无法解析）视为不在 cut 之前。
func klineKeyLE(key, cut string, dateOnly bool) bool {
	if key == "" {
		return false
	}
	if dateOnly {
		return key[:10] <= cut[:10]
	}
	return key <= cut
}

// filterKLineDataBefore 从正序（旧→新）的 K 线序列中保留落在 cut（含）之前的根，
// 再取最后 limit 根（即紧邻 cut 的更早一段）。limit<=0 时返回全部匹配根。
func filterKLineDataBefore(converted []stockdata.KLineData, cut string, dateOnly bool, limit int) []stockdata.KLineData {
	filtered := make([]stockdata.KLineData, 0, len(converted))
	for _, r := range converted {
		if klineKeyLE(stockdata.KlineCutoffKey(r.Day), cut, dateOnly) {
			filtered = append(filtered, r)
		}
	}
	if limit > 0 && len(filtered) > limit {
		filtered = filtered[len(filtered)-limit:]
	}
	return filtered
}

// getMACExKLineData 通过 MAC 扩展行情接口获取港美股 K 线数据
func (t *TdxKLineApi) getMACExKLineData(market uint8, code string, klt string, limit int) *[]stockdata.KLineData {
	result := &[]stockdata.KLineData{}
	if err := t.ensureMACExClient(); err != nil {
		logger.SugaredLogger.Errorf("TdxKLine ensureMACExClient error: %v", err)
		return result
	}

	aggSrc, aggN := tdxAggregationParams(klt)
	actualKlt := klt
	if aggSrc != "" {
		actualKlt = aggSrc
	}

	klineType := tdxKLineTypeFromKlt(actualKlt)
	if klineType < 0 {
		logger.SugaredLogger.Warnf("TdxKLine MAC Ex: unsupported klt %s", klt)
		return result
	}

	fetchCount := uint32(limit)
	if aggN > 1 {
		fetchCount = uint32(limit * aggN)
		if fetchCount > 8000 {
			fetchCount = 8000
		}
	}

	// 港美股通过扩展行情接口 ExKLine2 获取，不复权
	t.macExMu.Lock()
	items, err := t.macExClient.ExKLine2(market, code, uint16(klineType), 0, fetchCount, 1)
	t.macExMu.Unlock()

	if err != nil {
		logger.SugaredLogger.Warnf("TdxKLine MACEx ExKLine2 error: %v, reconnecting...", err)
		if reconnectErr := t.reconnectMACEx(); reconnectErr != nil {
			logger.SugaredLogger.Errorf("TdxKLine reconnectMACEx error: %v", reconnectErr)
			return result
		}
		t.macExMu.Lock()
		items, err = t.macExClient.ExKLine2(market, code, uint16(klineType), 0, fetchCount, 1)
		t.macExMu.Unlock()
		if err != nil {
			logger.SugaredLogger.Errorf("TdxKLine MACEx ExKLine2 retry error: %v", err)
			return result
		}
	}

	if len(items) == 0 {
		return result
	}

	converted := convertExKLineItem(items)

	if aggN > 1 {
		converted = *AggregateKLineEveryN(&converted, aggN)
	}

	return &converted
}

func convertMACSymbolBar(list []proto.MACSymbolBar) []stockdata.KLineData {
	result := make([]stockdata.KLineData, 0, len(list))
	for i, bar := range list {
		day := formatMACDateTime(bar.DateTime.Format("2006-01-02 15:04:05"))
		kd := stockdata.KLineData{
			Day:    day,
			Open:   fmt.Sprintf("%.2f", bar.Open),
			Close:  fmt.Sprintf("%.2f", bar.Close),
			High:   fmt.Sprintf("%.2f", bar.High),
			Low:    fmt.Sprintf("%.2f", bar.Low),
			Volume: fmt.Sprintf("%.0f", bar.Vol),
			Amount: fmt.Sprintf("%.2f", bar.Amount),
		}
		if i > 0 {
			prevClose := list[i-1].Close
			if prevClose > 0 {
				kd.ChangePercent = fmt.Sprintf("%.2f", (bar.Close-prevClose)/prevClose*100)
				kd.ChangeValue = fmt.Sprintf("%.2f", bar.Close-prevClose)
				kd.Amplitude = fmt.Sprintf("%.2f", (bar.High-bar.Low)/prevClose*100)
			}
		}
		// 指数等品种 FloatShares 为垃圾值，库内 Vol/(FloatShares*10000)*100 会算出天文数字换手率
		// （实测上证指数 6.7e+38%），换手率不可能超过 1000%，超出视为无效不采纳
		if bar.Turnover > 0 && bar.Turnover <= 1000 {
			kd.TurnoverRate = fmt.Sprintf("%.2f", bar.Turnover)
		}
		result = append(result, kd)
	}
	return result
}

// convertExKLineItem 将扩展行情 ExKLine2 返回的 ExKLineItem 列表转为 KLineData
// 用于港股（cat=31/48）和美股（cat=74）K 线
func convertExKLineItem(list []proto.ExKLineItem) []stockdata.KLineData {
	result := make([]stockdata.KLineData, 0, len(list))
	for i, item := range list {
		day := formatMACDateTime(item.DateTime.Format("2006-01-02 15:04:05"))
		kd := stockdata.KLineData{
			Day:    day,
			Open:   fmt.Sprintf("%.2f", item.Open),
			Close:  fmt.Sprintf("%.2f", item.Close),
			High:   fmt.Sprintf("%.2f", item.High),
			Low:    fmt.Sprintf("%.2f", item.Low),
			Volume: fmt.Sprintf("%d", item.Vol),
			Amount: fmt.Sprintf("%.2f", item.Amount),
		}
		if i > 0 {
			prevClose := list[i-1].Close
			if prevClose > 0 {
				kd.ChangePercent = fmt.Sprintf("%.2f", (item.Close-prevClose)/prevClose*100)
				kd.ChangeValue = fmt.Sprintf("%.2f", item.Close-prevClose)
				kd.Amplitude = fmt.Sprintf("%.2f", (item.High-item.Low)/prevClose*100)
			}
		}
		result = append(result, kd)
	}
	return result
}

// formatMACDateTime 将 MAC 返回的 DateTime 字符串转为统一格式
// MAC DateTime: "2006-01-02 15:04:05" 或 "2006-01-02 00:00:00"
// 分钟线需要时间: "2006-01-02 15:04"
// 日线及以上只需日期: "2006-01-02"
func formatMACDateTime(dt string) string {
	if len(dt) <= 10 {
		return dt
	}
	// 有时间部分，判断是否为 00:00:00（日线及以上）
	timePart := dt[11:]
	if timePart == "00:00:00" {
		return dt[:10]
	}
	// 分钟线：去掉秒，保留 "YYYY-MM-DD HH:MM"
	if len(dt) >= 16 {
		return dt[:16]
	}
	return dt[:10]
}

func convertTdxKLine(list []proto.SecurityBar) []stockdata.KLineData {
	result := make([]stockdata.KLineData, 0, len(list))
	for i, bar := range list {
		kd := stockdata.KLineData{
			Day:    bar.DateTime.Format("2006-01-02 15:04"),
			Open:   fmt.Sprintf("%.2f", bar.Open),
			Close:  fmt.Sprintf("%.2f", bar.Close),
			High:   fmt.Sprintf("%.2f", bar.High),
			Low:    fmt.Sprintf("%.2f", bar.Low),
			Volume: fmt.Sprintf("%.0f", bar.Vol),
			Amount: fmt.Sprintf("%.2f", bar.Amount),
		}
		if bar.RiseRate != 0 {
			kd.ChangePercent = fmt.Sprintf("%.2f", bar.RiseRate)
			kd.ChangeValue = fmt.Sprintf("%.2f", bar.RisePrice)
		} else if i > 0 {
			prevClose := list[i-1].Close
			if prevClose > 0 {
				kd.ChangePercent = fmt.Sprintf("%.2f", (bar.Close-prevClose)/prevClose*100)
				kd.ChangeValue = fmt.Sprintf("%.2f", bar.Close-prevClose)
			}
		}
		if i > 0 {
			prevClose := list[i-1].Close
			if prevClose > 0 {
				kd.Amplitude = fmt.Sprintf("%.2f", (bar.High-bar.Low)/prevClose*100)
			}
		}
		// 同 convertMACSymbolBar：过滤 FloatShares 垃圾值导致的天文数字换手率
		if bar.Turnover > 0 && bar.Turnover <= 1000 {
			kd.TurnoverRate = fmt.Sprintf("%.2f", bar.Turnover)
		}
		result = append(result, kd)
	}
	return result
}

func (t *TdxKLineApi) GetF10Data(stockCode string) *stockdata.TdxCompanyInfoBundle {
	result := &stockdata.TdxCompanyInfoBundle{}
	if err := t.ensureClient(); err != nil {
		logger.SugaredLogger.Errorf("TdxKLine ensureClient error: %v", err)
		return result
	}
	market, code := tdxMarketFromStockCode(stockCode)

	t.mu.Lock()
	bundle, err := t.client.StockF10(market, code)
	t.mu.Unlock()

	if err != nil {
		logger.SugaredLogger.Warnf("TdxKLine StockF10 error: %v, reconnecting...", err)
		if reconnectErr := t.reconnect(); reconnectErr != nil {
			logger.SugaredLogger.Errorf("TdxKLine reconnect error: %v", reconnectErr)
			return result
		}
		t.mu.Lock()
		bundle, err = t.client.StockF10(market, code)
		t.mu.Unlock()
		if err != nil {
			logger.SugaredLogger.Errorf("TdxKLine StockF10 retry error: %v", err)
			return result
		}
	}

	if bundle == nil {
		return result
	}

	result.Sections = make([]stockdata.TdxCompanyInfoSection, 0, len(bundle.Sections))
	for _, s := range bundle.Sections {
		result.Sections = append(result.Sections, stockdata.TdxCompanyInfoSection{
			Name:    s.Name,
			Content: s.Content,
		})
	}

	result.XDXR = make([]stockdata.TdxXDXRItem, 0, len(bundle.XDXR))
	for _, x := range bundle.XDXR {
		item := stockdata.TdxXDXRItem{
			Date:     x.Date.Format("2006-01-02"),
			Category: x.Category,
			Name:     x.Name,
		}
		if x.Fenhong != nil {
			v := float64(*x.Fenhong)
			item.Fenhong = &v
		}
		if x.Peigujia != nil {
			v := float64(*x.Peigujia)
			item.Peigujia = &v
		}
		if x.Songzhuangu != nil {
			v := float64(*x.Songzhuangu)
			item.Songzhuangu = &v
		}
		if x.Peigu != nil {
			v := float64(*x.Peigu)
			item.Peigu = &v
		}
		if x.Suogu != nil {
			v := float64(*x.Suogu)
			item.Suogu = &v
		}
		if x.PreFloatShares != nil {
			v := float64(*x.PreFloatShares)
			item.PreFloatShares = &v
		}
		if x.PreTotalShares != nil {
			v := float64(*x.PreTotalShares)
			item.PreTotalShares = &v
		}
		if x.PostFloatShares != nil {
			v := float64(*x.PostFloatShares)
			item.PostFloatShares = &v
		}
		if x.PostTotalShares != nil {
			v := float64(*x.PostTotalShares)
			item.PostTotalShares = &v
		}
		result.XDXR = append(result.XDXR, item)
	}

	if bundle.Finance != nil {
		f := bundle.Finance
		result.Finance = &stockdata.TdxFinanceInfo{
			Market:              f.Market,
			Code:                f.Code,
			FloatShares:         float64(f.FloatShares),
			TotalShares:         float64(f.TotalShares),
			EPS:                 float64(f.EPS),
			TotalAssets:         float64(f.TotalAssets),
			CurrentAssets:       float64(f.CurrentAssets),
			FixedAssets:         float64(f.FixedAssets),
			IntangibleAssets:    float64(f.IntangibleAssets),
			ShareholderCount:    float64(f.ShareholderCount),
			CurrentLiabilities:  float64(f.CurrentLiabilities),
			LongTermLiabilities: float64(f.LongTermLiabilities),
			CapitalReserve:      float64(f.CapitalReserve),
			TotalEquity:         float64(f.TotalEquity),
			OperatingRevenue:    float64(f.OperatingRevenue),
			OperatingCost:       float64(f.OperatingCost),
			AccountsReceivable:  float64(f.AccountsReceivable),
			OperatingProfit:     float64(f.OperatingProfit),
			InvestmentIncome:    float64(f.InvestmentIncome),
			NetCashFlow:         float64(f.NetCashFlow),
			Inventory:           float64(f.Inventory),
			TotalProfit:         float64(f.TotalProfit),
			AfterTaxProfit:      float64(f.AfterTaxProfit),
			NetProfit:           float64(f.NetProfit),
			UndistributedProfit: float64(f.UndistributedProfit),
			NetAssetsPerShare:   float64(f.NetAssetsPerShare),
		}
		if f.IPODate > 0 {
			result.Finance.IPODate = tdxDateToString(f.IPODate)
		}
		if f.UpdatedDate > 0 {
			result.Finance.UpdatedDate = tdxDateToString(f.UpdatedDate)
		}
	}

	return result
}

func (t *TdxKLineApi) GetF10CategoryList(stockCode string) *[]stockdata.TdxCompanyCategory {
	result := &[]stockdata.TdxCompanyCategory{}
	if err := t.ensureClient(); err != nil {
		logger.SugaredLogger.Errorf("TdxKLine ensureClient error: %v", err)
		return result
	}
	market, code := tdxMarketFromStockCode(stockCode)

	t.mu.Lock()
	if _, err := t.client.Connect(); err != nil {
		t.mu.Unlock()
		logger.SugaredLogger.Warnf("TdxKLine Connect error: %v", err)
		return result
	}
	categories, err := t.client.GetCompanyCategories(market, code)
	t.mu.Unlock()

	if err != nil {
		logger.SugaredLogger.Warnf("TdxKLine GetCompanyCategories error: %v", err)
		return result
	}

	if categories == nil || len(categories.Categories) == 0 {
		return result
	}

	items := make([]stockdata.TdxCompanyCategory, 0, len(categories.Categories))
	for _, c := range categories.Categories {
		items = append(items, stockdata.TdxCompanyCategory{
			Name:     c.Name,
			Filename: c.Filename,
		})
	}
	return &items
}

func (t *TdxKLineApi) GetF10CategoryContent(stockCode string, categoryName string) *stockdata.TdxCompanyInfoSection {
	result := &stockdata.TdxCompanyInfoSection{}
	if err := t.ensureClient(); err != nil {
		logger.SugaredLogger.Errorf("TdxKLine ensureClient error: %v", err)
		return result
	}
	market, code := tdxMarketFromStockCode(stockCode)

	t.mu.Lock()
	if _, err := t.client.Connect(); err != nil {
		t.mu.Unlock()
		logger.SugaredLogger.Warnf("TdxKLine Connect error: %v", err)
		return result
	}
	categories, err := t.client.GetCompanyCategories(market, code)
	t.mu.Unlock()

	if err != nil {
		logger.SugaredLogger.Warnf("TdxKLine GetCompanyCategories error: %v", err)
		return result
	}

	if categories == nil {
		return result
	}

	var target *proto.CompanyCategory
	for i := range categories.Categories {
		if categories.Categories[i].Name == categoryName {
			target = &categories.Categories[i]
			break
		}
	}
	if target == nil {
		logger.SugaredLogger.Warnf("TdxKLine category '%s' not found for %s", categoryName, stockCode)
		return result
	}

	t.mu.Lock()
	content, err := t.client.GetCompanyContent(market, code, target.Filename, target.Start, target.Length)
	t.mu.Unlock()

	if err != nil {
		logger.SugaredLogger.Warnf("TdxKLine GetCompanyContent error: %v", err)
		return result
	}

	result.Name = target.Name
	result.Content = content.Content
	return result
}

func (t *TdxKLineApi) GetFinanceInfo(stockCode string) *stockdata.TdxFinanceInfo {
	bundle := t.GetF10Data(stockCode)
	if bundle == nil || bundle.Finance == nil {
		return nil
	}
	return bundle.Finance
}

func (t *TdxKLineApi) GetXDXRInfo(stockCode string) *[]stockdata.TdxXDXRItem {
	bundle := t.GetF10Data(stockCode)
	if bundle == nil {
		return &[]stockdata.TdxXDXRItem{}
	}
	return &bundle.XDXR
}

func tdxDateToString(d uint32) string {
	if d == 0 {
		return ""
	}
	year := int(d / 10000)
	month := int((d % 10000) / 100)
	day := int(d % 100)
	if year < 1900 || month < 1 || month > 12 || day < 1 || day > 31 {
		return fmt.Sprintf("%d", d)
	}
	return fmt.Sprintf("%04d-%02d-%02d", year, month, day)
}

func init() {
	_ = time.DateTime
}

// GetMACSymbolBelongBoard 通过 MAC 行情接口获取股票所属板块信息
func (t *TdxKLineApi) GetMACSymbolBelongBoard(stockCode string) *[]stockdata.MACBelongBoardItem {
	result := &[]stockdata.MACBelongBoardItem{}
	if err := t.ensureMACClient(); err != nil {
		logger.SugaredLogger.Errorf("TdxKLine ensureMACClient error: %v", err)
		return result
	}

	market, code := tdxMarketFromStockCode(stockCode)

	t.macMu.Lock()
	items, err := t.macClient.MACSymbolBelongBoard(code, market)
	t.macMu.Unlock()

	if err != nil {
		logger.SugaredLogger.Warnf("TdxKLine MACSymbolBelongBoard error: %v, reconnecting...", err)
		if reconnectErr := t.reconnectMAC(); reconnectErr != nil {
			logger.SugaredLogger.Errorf("TdxKLine reconnectMAC error: %v", reconnectErr)
			return result
		}
		t.macMu.Lock()
		items, err = t.macClient.MACSymbolBelongBoard(code, market)
		t.macMu.Unlock()
		if err != nil {
			logger.SugaredLogger.Errorf("TdxKLine MACSymbolBelongBoard retry error: %v", err)
			return result
		}
	}

	converted := make([]stockdata.MACBelongBoardItem, 0, len(items))
	for _, item := range items {
		converted = append(converted, stockdata.MACBelongBoardItem{
			BoardType:      item.BoardType,
			BoardCode:      item.BoardCode,
			BoardName:      item.BoardName,
			Price:          item.Price,
			PreClose:       item.PreClose,
			LimitUpCount:   item.LimitUpCount,
			LimitDownCount: item.LimitDownCount,
		})
	}
	return &converted
}

// GetMACCapitalFlow 通过通达信MAC接口获取个股资金流向数据，
// 包括今日主力/散户流入流出及净流入、5日主力买卖净额与超大/大/中/小单净流入。
// 主要支持 A 股；港美股 MAC 主客户端不一定支持，失败时返回 nil。
func (t *TdxKLineApi) GetMACCapitalFlow(stockCode string) *stockdata.MACCapitalFlowData {
	if err := t.ensureMACClient(); err != nil {
		logger.SugaredLogger.Errorf("TdxKLine ensureMACClient error: %v", err)
		return nil
	}

	market, code := tdxMarketFromStockCode(stockCode)

	t.macMu.Lock()
	reply, err := t.macClient.MACCapitalFlow(market, code)
	t.macMu.Unlock()

	if err != nil {
		logger.SugaredLogger.Warnf("TdxKLine MACCapitalFlow error: %v, reconnecting...", err)
		if reconnectErr := t.reconnectMAC(); reconnectErr != nil {
			logger.SugaredLogger.Errorf("TdxKLine reconnectMAC error: %v", reconnectErr)
			return nil
		}
		t.macMu.Lock()
		reply, err = t.macClient.MACCapitalFlow(market, code)
		t.macMu.Unlock()
		if err != nil {
			logger.SugaredLogger.Errorf("TdxKLine MACCapitalFlow retry error: %v", err)
			return nil
		}
	}

	if reply == nil {
		return nil
	}
	return &stockdata.MACCapitalFlowData{
		StockCode:        stockCode,
		TodayMainIn:      reply.TodayMainIn,
		TodayMainOut:     reply.TodayMainOut,
		TodayMainNetIn:   reply.TodayMainNetIn,
		TodayRetailIn:    reply.TodayRetailIn,
		TodayRetailOut:   reply.TodayRetailOut,
		TodayRetailNetIn: reply.TodayRetailNetIn,
		FiveDayMainBuy:   reply.FiveDayMainBuy,
		FiveDayMainSell:  reply.FiveDayMainSell,
		FiveDayMainNetIn: reply.FiveDayMainNetIn,
		FiveDaySuperNet:  reply.FiveDaySuperNet,
		FiveDayLargeNet:  reply.FiveDayLargeNet,
		FiveDayMediumNet: reply.FiveDayMediumNet,
		FiveDaySmallNet:  reply.FiveDaySmallNet,
	}
}

// GetAllStockList 通过通达信标准行情接口拉取沪深京全市场股票代码+名称列表。
// 即时性高（新股上市当天即可见），不会被封 IP。仅覆盖 A 股，不含港美股。
// 返回结果按市场顺序：深圳 -> 上海 -> 北京，已用 types.IsStock 过滤掉指数/债券等非股票标的，场内 ETF 由 IsOnExchangeFund 放行。
func (t *TdxKLineApi) GetAllStockList() *[]stockdata.TdxStockBasic {
	result := &[]stockdata.TdxStockBasic{}
	if err := t.ensureClient(); err != nil {
		logger.SugaredLogger.Errorf("TdxKLine ensureClient error: %v", err)
		return result
	}

	// 沪深京三个市场，顺序与 gotdx examples/stock_all 一致
	markets := []types.Market{types.MarketSZ, types.MarketSH, types.MarketBJ}
	for _, market := range markets {
		if err := t.fetchStockListByMarket(market, result); err != nil {
			logger.SugaredLogger.Warnf("TdxKLine GetAllStockList market %s error: %v, retry once...", market.String(), err)
			// 单市场失败不影响其它市场，重连后重试一次
			if reconnectErr := t.reconnect(); reconnectErr != nil {
				logger.SugaredLogger.Errorf("TdxKLine reconnect error: %v", reconnectErr)
				continue
			}
			if retryErr := t.fetchStockListByMarket(market, result); retryErr != nil {
				logger.SugaredLogger.Errorf("TdxKLine GetAllStockList market %s retry error: %v", market.String(), retryErr)
			}
		}
	}
	return result
}

// fetchStockListByMarket 拉取单个市场的全部证券列表，过滤出股票与场内 ETF 后追加到 result
func (t *TdxKLineApi) fetchStockListByMarket(market types.Market, result *[]stockdata.TdxStockBasic) error {
	t.mu.Lock()
	items, err := t.client.StockAll(market.Uint8())
	t.mu.Unlock()
	if err != nil {
		return err
	}

	marketStr := market.String()
	for _, item := range items {
		// 用 types.IsStock 过滤指数/债券等非股票标的；场内 ETF 另由 IsOnExchangeFund 放行（要求 代码.SH/SZ/BJ 格式）
		symbol := fmt.Sprintf("%s.%s", item.Code, marketStr)
		if !types.IsStock(symbol) && !stockcode.IsOnExchangeFund(item.Code) {
			continue
		}
		*result = append(*result, stockdata.TdxStockBasic{
			StockCode:    strings.ToLower(marketStr) + item.Code,
			Code:         item.Code,
			Name:         item.Name,
			Market:       marketStr,
			PreClose:     item.PreClose,
			DecimalPoint: item.DecimalPoint,
			VolUnit:      item.VolUnit,
		})
	}
	return nil
}

// SyncStockBasicToDB 将通达信拉取的沪深京全市场股票列表同步（upsert）到 StockBasic 表。
// 以 Symbol（纯代码）为去重键：已存在则更新名称/市场，不存在则新增。
// 即时性高，适合作为 A 股基础信息的主数据源，定期调用以同步新上市/改名/退市。
func (t *TdxKLineApi) SyncStockBasicToDB() (added, updated int, err error) {
	list := t.GetAllStockList()
	if list == nil || len(*list) == 0 {
		return 0, 0, fmt.Errorf("通达信未返回股票列表数据")
	}

	for _, item := range *list {
		tsCode := fmt.Sprintf("%s.%s", item.Code, item.Market) // 如 600519.SH
		stockInfo := &stockdata.StockBasic{
			Symbol: item.Code,
			TsCode: tsCode,
			Name:   item.Name,
			Market: item.Market,
		}
		// 以 Symbol 查询是否已存在
		exist := &stockdata.StockBasic{}
		db.Dao.Model(&stockdata.StockBasic{}).Where("symbol = ?", stockInfo.Symbol).First(exist)
		if exist.ID == 0 {
			if e := db.Dao.Model(&stockdata.StockBasic{}).Create(stockInfo); e.Error != nil {
				logger.SugaredLogger.Warnf("SyncStockBasicToDB create %s error: %v", tsCode, e.Error)
				continue
			}
			added++
		} else {
			// 已存在则更新名称与市场（不覆盖 Tushare/东财已补充的行业/地区等字段）
			if e := db.Dao.Model(&stockdata.StockBasic{}).Where("symbol = ?", stockInfo.Symbol).Updates(map[string]any{
				"ts_code": tsCode,
				"name":    item.Name,
				"market":  item.Market,
			}); e.Error != nil {
				logger.SugaredLogger.Warnf("SyncStockBasicToDB update %s error: %v", tsCode, e.Error)
				continue
			}
			updated++
		}
	}

	logger.SugaredLogger.Infof("SyncStockBasicToDB 完成：新增 %d 条，更新 %d 条", added, updated)
	return added, updated, nil
}

// 扩展行情分类常量（由探测测试实测得到）
const (
	exCategoryHKMain = 31 // 香港主板
	exCategoryHKGem  = 48 // 香港创业板
	exCategoryUS     = 74 // 美国股票
)

// TdxExStockBasic 扩展行情返回的股票基础信息（港股/美股）
type TdxExStockBasic struct {
	Code     string // 代码：港股为 5 位数字（00001），美股为字母代码（AAPL）
	Name     string // 名称
	Category uint8  // 扩展行情分类
	Market   string // 市场标识：HK / US
}

// GetHKUSStockList 通过通达信扩展行情接口拉取港股+美股代码+名称列表。
// 即时性高（新股上市当天即可见），不会被封 IP。覆盖港股主板/创业板、美股。
func (t *TdxKLineApi) GetHKUSStockList() (*[]TdxExStockBasic, *[]TdxExStockBasic, error) {
	hkList := &[]TdxExStockBasic{}
	usList := &[]TdxExStockBasic{}
	if err := t.ensureMACExClient(); err != nil {
		logger.SugaredLogger.Errorf("TdxKLine ensureMACExClient error: %v", err)
		return hkList, usList, err
	}

	total, err := t.fetchExCountWithRetry()
	if err != nil {
		return hkList, usList, err
	}

	pageSize := uint16(1000)
	for start := uint32(0); start < total; start += uint32(pageSize) {
		remain := total - start
		size := pageSize
		if remain < uint32(pageSize) {
			size = uint16(remain)
		}
		items, err := t.fetchExListWithRetry(start, size)
		if err != nil {
			logger.SugaredLogger.Warnf("GetHKUSStockList ExList start=%d error: %v", start, err)
			continue
		}
		for _, item := range items {
			switch item.Category {
			case exCategoryHKMain, exCategoryHKGem:
				*hkList = append(*hkList, TdxExStockBasic{
					Code:     item.Code,
					Name:     item.Name,
					Category: item.Category,
					Market:   "HK",
				})
			case exCategoryUS:
				*usList = append(*usList, TdxExStockBasic{
					Code:     item.Code,
					Name:     item.Name,
					Category: item.Category,
					Market:   "US",
				})
			}
		}
		if len(items) == 0 {
			break
		}
	}
	return hkList, usList, nil
}

func (t *TdxKLineApi) fetchExCountWithRetry() (uint32, error) {
	t.macExMu.Lock()
	total, err := t.macExClient.ExCount()
	t.macExMu.Unlock()
	if err != nil {
		logger.SugaredLogger.Warnf("ExCount error: %v, retry...", err)
		if e := t.reconnectMACEx(); e != nil {
			return 0, e
		}
		t.macExMu.Lock()
		total, err = t.macExClient.ExCount()
		t.macExMu.Unlock()
		if err != nil {
			return 0, err
		}
	}
	return total, nil
}

func (t *TdxKLineApi) fetchExListWithRetry(start uint32, count uint16) ([]proto.ExListItem, error) {
	t.macExMu.Lock()
	items, err := t.macExClient.ExList(start, count)
	t.macExMu.Unlock()
	if err != nil {
		logger.SugaredLogger.Warnf("ExList start=%d error: %v, retry...", start, err)
		if e := t.reconnectMACEx(); e != nil {
			return nil, e
		}
		t.macExMu.Lock()
		items, err = t.macExClient.ExList(start, count)
		t.macExMu.Unlock()
		if err != nil {
			return nil, err
		}
	}
	return items, nil
}

// SyncHKUSStockBasicToDB 将通达信扩展行情拉取的港股/美股列表同步（upsert）到对应表。
// 港股写入 stock_base_info_hk（Code 格式 00001.HK），美股写入 stock_base_info_us。
// 以 Code 为去重键：已存在则更新名称，不存在则新增。
func (t *TdxKLineApi) SyncHKUSStockBasicToDB() (hkAdded, hkUpdated, usAdded, usUpdated int, err error) {
	hkList, usList, err := t.GetHKUSStockList()
	if err != nil {
		return 0, 0, 0, 0, err
	}

	// 港股：Code 补 .HK 与 DCToTsCode 风格一致
	for _, item := range *hkList {
		code := fmt.Sprintf("%05s.HK", item.Code) // 如 00001.HK
		stockInfo := &models.StockInfoHK{
			Code: code,
			Name: item.Name,
		}
		exist := &models.StockInfoHK{}
		db.Dao.Model(&models.StockInfoHK{}).Where("code = ?", code).First(exist)
		if exist.ID == 0 {
			if e := db.Dao.Model(&models.StockInfoHK{}).Create(stockInfo); e.Error != nil {
				logger.SugaredLogger.Warnf("SyncHKUSStockBasicToDB create HK %s error: %v", code, e.Error)
				continue
			}
			hkAdded++
		} else {
			if e := db.Dao.Model(&models.StockInfoHK{}).Where("code = ?", code).Updates(map[string]any{
				"name": item.Name,
			}); e.Error != nil {
				logger.SugaredLogger.Warnf("SyncHKUSStockBasicToDB update HK %s error: %v", code, e.Error)
				continue
			}
			hkUpdated++
		}
	}

	// 美股：Code 直接使用字母代码
	for _, item := range *usList {
		code := strings.TrimSpace(item.Code)
		if code == "" {
			continue
		}
		stockInfo := &models.StockInfoUS{
			Code: code,
			Name: item.Name,
		}
		exist := &models.StockInfoUS{}
		db.Dao.Model(&models.StockInfoUS{}).Where("code = ?", code).First(exist)
		if exist.ID == 0 {
			if e := db.Dao.Model(&models.StockInfoUS{}).Create(stockInfo); e.Error != nil {
				logger.SugaredLogger.Warnf("SyncHKUSStockBasicToDB create US %s error: %v", code, e.Error)
				continue
			}
			usAdded++
		} else {
			if e := db.Dao.Model(&models.StockInfoUS{}).Where("code = ?", code).Updates(map[string]any{
				"name": item.Name,
			}); e.Error != nil {
				logger.SugaredLogger.Warnf("SyncHKUSStockBasicToDB update US %s error: %v", code, e.Error)
				continue
			}
			usUpdated++
		}
	}

	logger.SugaredLogger.Infof("SyncHKUSStockBasicToDB 完成：港股新增 %d 更新 %d，美股新增 %d 更新 %d",
		hkAdded, hkUpdated, usAdded, usUpdated)
	return hkAdded, hkUpdated, usAdded, usUpdated, nil
}

// === 分时成交数据（gotdx 集成） ===
// A股走标准协议 StockTransaction / GetMinuteTimeData（gotdx.New 主客户端）
// 港美股走 MAC 协议 MACTransactions / MACTickCharts（gotdx.NewMAC 主客户端）
// 调度方式与 GetCallAuctionAuto 一致：按 tdxMarketFromStockCode 返回的 market 分流。

// GetMinuteTimeDataAuto 统一分时图调度：A股走标准协议，港美股走 MAC MACTickCharts。
func (t *TdxKLineApi) GetMinuteTimeDataAuto(stockCode string) *stockdata.TdxMinuteTimeDataBundle {
	market, _ := tdxMarketFromStockCode(stockCode)
	if market == uint8(types.MarketHK) || market == uint8(types.MarketUSA) {
		return t.GetMACMinuteTimeData(stockCode)
	}
	return t.GetStockMinuteTimeData(stockCode)
}

// GetTransactionDataAuto 统一分笔成交调度：A股走标准协议，港美股走 MAC MACTransactions。
func (t *TdxKLineApi) GetTransactionDataAuto(stockCode string, start uint32, count uint32) *[]stockdata.TdxTransactionData {
	market, _ := tdxMarketFromStockCode(stockCode)
	if market == uint8(types.MarketHK) || market == uint8(types.MarketUSA) {
		return t.GetMACTransaction(stockCode, start, count)
	}
	return t.GetStockTransaction(stockCode, start, count)
}

// GetStockMinuteTimeData 通过标准协议获取 A 股当日分时图（gotdx.GetMinuteTimeData）。
// 标准协议返回的 MinuteTimeData 不含时间字段，按 A 股交易时间轴（09:30-11:30 + 13:00-15:00）生成。
func (t *TdxKLineApi) GetStockMinuteTimeData(stockCode string) *stockdata.TdxMinuteTimeDataBundle {
	result := &stockdata.TdxMinuteTimeDataBundle{StockCode: stockCode}
	if err := t.ensureClient(); err != nil {
		logger.SugaredLogger.Errorf("TdxKLine ensureClient error: %v", err)
		return result
	}
	market, code := tdxMarketFromStockCode(stockCode)

	t.mu.Lock()
	reply, err := t.client.GetMinuteTimeData(market, code)
	t.mu.Unlock()

	if err != nil {
		logger.SugaredLogger.Warnf("TdxKLine GetMinuteTimeData error: %v, reconnecting...", err)
		if reconnectErr := t.reconnect(); reconnectErr != nil {
			logger.SugaredLogger.Errorf("TdxKLine reconnect error: %v", reconnectErr)
			return result
		}
		t.mu.Lock()
		reply, err = t.client.GetMinuteTimeData(market, code)
		t.mu.Unlock()
		if err != nil {
			logger.SugaredLogger.Errorf("TdxKLine GetMinuteTimeData retry error: %v", err)
			return result
		}
	}

	if reply == nil || len(reply.List) == 0 {
		return result
	}

	timeSlots := buildAShareMinuteTimeSlots(len(reply.List))
	result.Items = make([]stockdata.TdxMinuteTimeData, 0, len(reply.List))
	for i, item := range reply.List {
		ts := ""
		if i < len(timeSlots) {
			ts = timeSlots[i]
		}
		result.Items = append(result.Items, stockdata.TdxMinuteTimeData{
			Time:  ts,
			Price: item.Price,
			Avg:   item.Avg,
			Vol:   item.Vol,
		})
		// 第一个点作为今开
		if i == 0 {
			result.Open = item.Price
		}
		// 累计最高最低
		if item.Price > 0 {
			if result.High == 0 || item.Price > result.High {
				result.High = item.Price
			}
			if result.Low == 0 || item.Price < result.Low {
				result.Low = item.Price
			}
			result.Close = item.Price
		}
		result.Vol += uint32(item.Vol)
	}
	// 标准协议不返回昨收/日期，用当日时间填充
	result.Date = time.Now().Format("2006-01-02")
	return result
}

// buildAShareMinuteTimeSlots 生成 A 股分时时间轴（上午 09:30-11:30 = 120 分钟 + 下午 13:00-15:00 = 120 分钟）
func buildAShareMinuteTimeSlots(n int) []string {
	if n <= 0 {
		return nil
	}
	slots := make([]string, 0, n)
	// 上午 09:30 - 11:30（120 分钟，含 09:30 不含 11:30）
	for i := 0; i < 120 && len(slots) < n; i++ {
		total := 9*60 + 30 + i
		slots = append(slots, fmt.Sprintf("%02d:%02d", total/60, total%60))
	}
	// 下午 13:00 - 15:00（120 分钟，含 13:00 不含 15:00）
	for i := 0; i < 120 && len(slots) < n; i++ {
		total := 13*60 + i
		slots = append(slots, fmt.Sprintf("%02d:%02d", total/60, total%60))
	}
	return slots
}

// GetStockTransaction 通过标准协议获取 A 股当日分笔成交明细（gotdx.StockTransaction）。
// start 为起始偏移，count 为请求条数（最大 500，单次返回不超过 500 条）。
func (t *TdxKLineApi) GetStockTransaction(stockCode string, start uint32, count uint32) *[]stockdata.TdxTransactionData {
	result := &[]stockdata.TdxTransactionData{}
	if err := t.ensureClient(); err != nil {
		logger.SugaredLogger.Errorf("TdxKLine ensureClient error: %v", err)
		return result
	}
	if count <= 0 {
		count = 500
	}
	if count > 500 {
		count = 500
	}
	market, code := tdxMarketFromStockCode(stockCode)

	t.mu.Lock()
	list, err := t.client.StockTransaction(market, code, uint16(start), uint16(count))
	t.mu.Unlock()

	if err != nil {
		logger.SugaredLogger.Warnf("TdxKLine StockTransaction error: %v, reconnecting...", err)
		if reconnectErr := t.reconnect(); reconnectErr != nil {
			logger.SugaredLogger.Errorf("TdxKLine reconnect error: %v", reconnectErr)
			return result
		}
		t.mu.Lock()
		list, err = t.client.StockTransaction(market, code, uint16(start), uint16(count))
		t.mu.Unlock()
		if err != nil {
			logger.SugaredLogger.Errorf("TdxKLine StockTransaction retry error: %v", err)
			return result
		}
	}

	converted := convertTransactionData(list)
	return &converted
}

func convertTransactionData(list []proto.TransactionData) []stockdata.TdxTransactionData {
	result := make([]stockdata.TdxTransactionData, 0, len(list))
	for _, item := range list {
		result = append(result, stockdata.TdxTransactionData{
			Time:      item.Time,
			Price:     item.Price,
			Vol:       int64(item.Vol),
			Num:       item.Num,
			BuyOrSell: item.BuyOrSell,
			Action:    item.Action,
		})
	}
	return result
}

// GetMACMinuteTimeData 通过 MAC 协议获取港美股当日分时图（gotdx.MACTickCharts）。
// MACTickCharts 返回多日分时 + 当日行情概览（PreClose/Open/High/Low/Close/Vol/Amount）。
// 取 Charts 的最后一天作为当日分时数据。
func (t *TdxKLineApi) GetMACMinuteTimeData(stockCode string) *stockdata.TdxMinuteTimeDataBundle {
	result := &stockdata.TdxMinuteTimeDataBundle{StockCode: stockCode}
	if err := t.ensureMACClient(); err != nil {
		logger.SugaredLogger.Errorf("TdxKLine ensureMACClient error: %v", err)
		return result
	}
	market, code := tdxMarketFromStockCode(stockCode)

	// days=1 表示查询当日分时
	t.macMu.Lock()
	reply, err := t.macClient.MACTickCharts(market, code, 0, 1)
	t.macMu.Unlock()

	if err != nil {
		logger.SugaredLogger.Warnf("TdxKLine MACTickCharts error: %v, reconnecting...", err)
		if reconnectErr := t.reconnectMAC(); reconnectErr != nil {
			logger.SugaredLogger.Errorf("TdxKLine reconnectMAC error: %v", reconnectErr)
			return result
		}
		t.macMu.Lock()
		reply, err = t.macClient.MACTickCharts(market, code, 0, 1)
		t.macMu.Unlock()
		if err != nil {
			logger.SugaredLogger.Errorf("TdxKLine MACTickCharts retry error: %v", err)
			return result
		}
	}

	if reply == nil || len(reply.Charts) == 0 {
		return result
	}

	// 取最后一天（当日）分时
	lastDay := reply.Charts[len(reply.Charts)-1]
	result.Date = lastDay.Date
	result.PreClose = lastDay.PreClose
	result.Open = reply.Open
	result.High = reply.High
	result.Low = reply.Low
	result.Close = reply.Close
	result.Vol = reply.Vol
	result.Amount = reply.Amount

	result.Items = make([]stockdata.TdxMinuteTimeData, 0, len(lastDay.Ticks))
	for _, tick := range lastDay.Ticks {
		result.Items = append(result.Items, stockdata.TdxMinuteTimeData{
			Time:  tick.Time,
			Price: tick.Price,
			Avg:   tick.Avg,
			Vol:   int(tick.Vol),
		})
	}
	return result
}

// GetHistoryMinuteTimeDataAuto 拉取历史日期的分时图数据。
// A 股走标准协议 StockHistoryTickChart（用 buildAShareMinuteTimeSlots 生成时间轴），
// 港美股走扩展行情 ExTickChart（date>0 时返回历史分时，自带 Time 字段）。
// tradeDate 格式："2006-01-02"（如 "2026-07-17"），内部转为 YYYYMMDD 传给 gotdx。
func (t *TdxKLineApi) GetHistoryMinuteTimeDataAuto(stockCode, tradeDate string) *stockdata.TdxMinuteTimeDataBundle {
	result := &stockdata.TdxMinuteTimeDataBundle{StockCode: stockCode, Date: tradeDate}
	// 日期格式转换："2006-01-02" → "20060102"（uint32）
	parsed, err := time.ParseInLocation("2006-01-02", tradeDate, time.Local)
	if err != nil {
		logger.SugaredLogger.Errorf("TdxKLine parse tradeDate %s error: %v", tradeDate, err)
		return result
	}
	dateUint := uint32(parsed.Year()*10000 + int(parsed.Month())*100 + parsed.Day())

	// 港美股走扩展行情 ExTickChart（category+code 寻址，date>0 表示历史）
	if _, _, ok := macExMarketFromStockCode(stockCode); ok {
		return t.GetExHistoryMinuteTimeData(stockCode, dateUint, tradeDate)
	}
	// A 股走标准协议 StockHistoryTickChart（market+code 寻址）
	return t.GetStockHistoryMinuteTimeData(stockCode, dateUint, tradeDate)
}

// GetStockHistoryMinuteTimeData A 股走标准协议，调用 gotdx StockHistoryTickChart 拉取历史分时图。
// HistoryMinuteTimeData 与 MinuteTimeData 结构相同（无 Time 字段），用 buildAShareMinuteTimeSlots 生成时间轴。
func (t *TdxKLineApi) GetStockHistoryMinuteTimeData(stockCode string, dateUint uint32, tradeDate string) *stockdata.TdxMinuteTimeDataBundle {
	result := &stockdata.TdxMinuteTimeDataBundle{StockCode: stockCode, Date: tradeDate}
	if err := t.ensureClient(); err != nil {
		logger.SugaredLogger.Errorf("TdxKLine ensureClient error: %v", err)
		return result
	}
	market, code := tdxMarketFromStockCode(stockCode)

	t.mu.Lock()
	list, err := t.client.StockHistoryTickChart(dateUint, market, code)
	t.mu.Unlock()

	if err != nil {
		logger.SugaredLogger.Warnf("TdxKLine StockHistoryTickChart error: %v, reconnecting...", err)
		if reconnectErr := t.reconnect(); reconnectErr != nil {
			logger.SugaredLogger.Errorf("TdxKLine reconnect error: %v", reconnectErr)
			return result
		}
		t.mu.Lock()
		list, err = t.client.StockHistoryTickChart(dateUint, market, code)
		t.mu.Unlock()
		if err != nil {
			logger.SugaredLogger.Errorf("TdxKLine StockHistoryTickChart retry error: %v", err)
			return result
		}
	}

	if len(list) == 0 {
		return result
	}

	timeSlots := buildAShareMinuteTimeSlots(len(list))
	result.Items = make([]stockdata.TdxMinuteTimeData, 0, len(list))
	for i, item := range list {
		ts := ""
		if i < len(timeSlots) {
			ts = timeSlots[i]
		}
		result.Items = append(result.Items, stockdata.TdxMinuteTimeData{
			Time:  ts,
			Price: item.Price,
			Avg:   item.Avg,
			Vol:   item.Vol,
		})
		if i == 0 {
			result.Open = item.Price
		}
		if item.Price > 0 {
			if result.High == 0 || item.Price > result.High {
				result.High = item.Price
			}
			if result.Low == 0 || item.Price < result.Low {
				result.Low = item.Price
			}
			result.Close = item.Price
		}
		result.Vol += uint32(item.Vol)
	}
	return result
}

// GetExHistoryMinuteTimeData 港美股走扩展行情，调用 gotdx ExTickChart 拉取历史分时图。
// ExTickChartData 自带 Time 字符串字段（HH:MM:SS），无需手动生成时间轴。
// 注意：ExTickChart 返回的 Price/Avg 已是真实价格（无需除以 1000）。
func (t *TdxKLineApi) GetExHistoryMinuteTimeData(stockCode string, dateUint uint32, tradeDate string) *stockdata.TdxMinuteTimeDataBundle {
	result := &stockdata.TdxMinuteTimeDataBundle{StockCode: stockCode, Date: tradeDate}
	if err := t.ensureMACExClient(); err != nil {
		logger.SugaredLogger.Errorf("TdxKLine ensureMACExClient error: %v", err)
		return result
	}
	category, exCode, ok := macExMarketFromStockCode(stockCode)
	if !ok {
		logger.SugaredLogger.Warnf("TdxKLine GetExHistoryMinuteTimeData: not a Ex code: %s", stockCode)
		return result
	}

	t.macExMu.Lock()
	list, err := t.macExClient.ExTickChart(category, exCode, dateUint)
	t.macExMu.Unlock()

	if err != nil {
		logger.SugaredLogger.Warnf("TdxKLine ExTickChart error: %v, reconnecting...", err)
		if reconnectErr := t.reconnectMACEx(); reconnectErr != nil {
			logger.SugaredLogger.Errorf("TdxKLine reconnectMACEx error: %v", reconnectErr)
			return result
		}
		t.macExMu.Lock()
		list, err = t.macExClient.ExTickChart(category, exCode, dateUint)
		t.macExMu.Unlock()
		if err != nil {
			logger.SugaredLogger.Errorf("TdxKLine ExTickChart retry error: %v", err)
			return result
		}
	}

	if len(list) == 0 {
		return result
	}

	result.Items = make([]stockdata.TdxMinuteTimeData, 0, len(list))
	for i, item := range list {
		result.Items = append(result.Items, stockdata.TdxMinuteTimeData{
			Time:  item.Time,
			Price: item.Price,
			Avg:   item.Avg,
			Vol:   item.Vol,
		})
		if i == 0 {
			result.Open = item.Price
		}
		if item.Price > 0 {
			if result.High == 0 || item.Price > result.High {
				result.High = item.Price
			}
			if result.Low == 0 || item.Price < result.Low {
				result.Low = item.Price
			}
			result.Close = item.Price
		}
		result.Vol += uint32(item.Vol)
	}
	return result
}

// GetMACTransaction 通过 MAC 协议获取港美股当日分笔成交明细（gotdx.MACTransactions）。
// start 为起始偏移，count 为请求条数（gotdx 内部已分页，单次最多返回 count 条，最大 1000）。
func (t *TdxKLineApi) GetMACTransaction(stockCode string, start uint32, count uint32) *[]stockdata.TdxTransactionData {
	result := &[]stockdata.TdxTransactionData{}
	if err := t.ensureMACClient(); err != nil {
		logger.SugaredLogger.Errorf("TdxKLine ensureMACClient error: %v", err)
		return result
	}
	if count <= 0 {
		count = 500
	}
	if count > 1000 {
		count = 1000
	}
	market, code := tdxMarketFromStockCode(stockCode)

	t.macMu.Lock()
	list, err := t.macClient.MACTransactions(market, code, start, count)
	t.macMu.Unlock()

	if err != nil {
		logger.SugaredLogger.Warnf("TdxKLine MACTransactions error: %v, reconnecting...", err)
		if reconnectErr := t.reconnectMAC(); reconnectErr != nil {
			logger.SugaredLogger.Errorf("TdxKLine reconnectMAC error: %v", reconnectErr)
			return result
		}
		t.macMu.Lock()
		list, err = t.macClient.MACTransactions(market, code, start, count)
		t.macMu.Unlock()
		if err != nil {
			logger.SugaredLogger.Errorf("TdxKLine MACTransactions retry error: %v", err)
			return result
		}
	}

	converted := convertMACTransactionData(list)
	return &converted
}

func convertMACTransactionData(list []proto.MACTransactionItem) []stockdata.TdxTransactionData {
	result := make([]stockdata.TdxTransactionData, 0, len(list))
	for _, item := range list {
		result = append(result, stockdata.TdxTransactionData{
			Time:      item.Time,
			Price:     item.Price,
			Vol:       int64(item.Vol),
			Num:       int(item.TradeCount),
			BuyOrSell: int(item.BuyOrSell),
			Action:    macActionFromCode(int(item.BuyOrSell)),
		})
	}
	return result
}

// GetAllTransactionDataAuto 循环分页拉取当日全量分笔成交明细。
// A 股走标准协议 StockFullTransaction（gotdx 内部自动循环 count=600），
// 港美股走 MAC MACTransactions 手动循环 count=1000。
// 返回顺序统一为「从早到晚」（gotdx 原始返回为「最新→最旧」，已自动反转）。
// 默认开启数据库缓存（5 分钟 TTL），skipCache=true 时强制走 gotdx 拉取并刷新缓存。
func (t *TdxKLineApi) GetAllTransactionDataAuto(stockCode string, skipCache bool) *[]stockdata.TdxTransactionData {
	today := time.Now().Format("2006-01-02")

	// 1. 缓存命中判断（未跳过缓存时）
	if !skipCache {
		meta, err := db.GetStockTransactionCacheMeta(stockCode, today)
		if err == nil && meta != nil && !db.IsTransactionCacheExpired(meta) {
			cached, cacheErr := db.GetStockTransactionCache(stockCode, today)
			if cacheErr == nil && len(cached) > 0 {
				result := make([]stockdata.TdxTransactionData, 0, len(cached))
				for _, c := range cached {
					result = append(result, stockdata.TdxTransactionData{
						Time:      c.TradeTime,
						Price:     c.Price,
						Vol:       c.Vol,
						Num:       c.Num,
						BuyOrSell: c.BuyOrSell,
						Action:    c.Action,
					})
				}
				logger.SugaredLogger.Infof("TdxKLine transaction cache hit: %s %s, count=%d", stockCode, today, len(result))
				return &result
			}
		}
	}

	// 2. 缓存未命中或过期，从 gotdx 拉取全量
	market, _ := tdxMarketFromStockCode(stockCode)
	var fetched *[]stockdata.TdxTransactionData
	if market == uint8(types.MarketHK) || market == uint8(types.MarketUSA) {
		fetched = t.GetMACAllTransaction(stockCode)
	} else {
		fetched = t.GetStockAllTransaction(stockCode)
	}

	// 3. 异步写入缓存（不阻塞返回，失败仅记录日志）
	if fetched != nil && len(*fetched) > 0 {
		items := make([]models.StockTransactionCache, 0, len(*fetched))
		for i, item := range *fetched {
			items = append(items, models.StockTransactionCache{
				StockCode: stockCode,
				TradeDate: today,
				TradeTime: item.Time,
				Seq:       i,
				Price:     item.Price,
				Vol:       item.Vol,
				Num:       item.Num,
				BuyOrSell: item.BuyOrSell,
				Action:    item.Action,
			})
		}
		go func() {
			if err := db.SaveStockTransactionCache(stockCode, today, items); err != nil {
				logger.SugaredLogger.Warnf("TdxKLine save transaction cache error: %v", err)
			}
		}()
	}

	return fetched
}

// GetStockAllTransaction A 股走标准协议，调用 gotdx StockFullTransaction 一次性拉全量分笔成交。
func (t *TdxKLineApi) GetStockAllTransaction(stockCode string) *[]stockdata.TdxTransactionData {
	empty := &[]stockdata.TdxTransactionData{}
	if err := t.ensureClient(); err != nil {
		logger.SugaredLogger.Errorf("TdxKLine ensureClient error: %v", err)
		return empty
	}
	market, code := tdxMarketFromStockCode(stockCode)

	t.mu.Lock()
	list, err := t.client.StockFullTransaction(market, code)
	t.mu.Unlock()

	if err != nil {
		logger.SugaredLogger.Warnf("TdxKLine StockFullTransaction error: %v, reconnecting...", err)
		if reconnectErr := t.reconnect(); reconnectErr != nil {
			logger.SugaredLogger.Errorf("TdxKLine reconnect error: %v", reconnectErr)
			return empty
		}
		t.mu.Lock()
		list, err = t.client.StockFullTransaction(market, code)
		t.mu.Unlock()
		if err != nil {
			logger.SugaredLogger.Errorf("TdxKLine StockFullTransaction retry error: %v", err)
			return empty
		}
	}

	converted := convertTransactionData(list)
	// StockFullTransaction 返回顺序为「最新→最旧」，反转为「从早到晚」
	reverseTdxTransactionData(converted)
	return &converted
}

// GetMACAllTransaction 港美股走 MAC，循环分页拉取全量分笔成交。
// 单次 count=1000，start 递增直到返回少于 count。安全上限 50000 笔。
func (t *TdxKLineApi) GetMACAllTransaction(stockCode string) *[]stockdata.TdxTransactionData {
	empty := &[]stockdata.TdxTransactionData{}
	if err := t.ensureMACClient(); err != nil {
		logger.SugaredLogger.Errorf("TdxKLine ensureMACClient error: %v", err)
		return empty
	}
	market, code := tdxMarketFromStockCode(stockCode)

	const batchSize uint32 = 1000
	const maxTotal = 50000
	var all []stockdata.TdxTransactionData
	var start uint32 = 0

	for {
		t.macMu.Lock()
		list, err := t.macClient.MACTransactions(market, code, start, batchSize)
		t.macMu.Unlock()

		if err != nil {
			logger.SugaredLogger.Warnf("TdxKLine MACTransactions(start=%d) error: %v, reconnecting...", start, err)
			if reconnectErr := t.reconnectMAC(); reconnectErr != nil {
				logger.SugaredLogger.Errorf("TdxKLine reconnectMAC error: %v", reconnectErr)
				break
			}
			t.macMu.Lock()
			list, err = t.macClient.MACTransactions(market, code, start, batchSize)
			t.macMu.Unlock()
			if err != nil {
				logger.SugaredLogger.Errorf("TdxKLine MACTransactions retry error: %v", err)
				break
			}
		}

		if len(list) == 0 {
			break
		}
		all = append(all, convertMACTransactionData(list)...)
		if len(list) < int(batchSize) {
			break // 已拉完
		}
		start += batchSize
		if len(all) >= maxTotal {
			logger.SugaredLogger.Warnf("TdxKLine MACTransactions hit maxTotal %d, truncating", maxTotal)
			break
		}
	}

	// MAC 返回顺序为「最新→最旧」，反转为「从早到晚」
	reverseTdxTransactionData(all)
	return &all
}

// reverseTdxTransactionData 原地反转切片顺序。
func reverseTdxTransactionData(list []stockdata.TdxTransactionData) {
	for i, j := 0, len(list)-1; i < j; i, j = i+1, j-1 {
		list[i], list[j] = list[j], list[i]
	}
}

// actionStringToBuyOrSell 将 gotdx 返回的 Action 字符串（BUY/SELL/NEUTRAL）转为数值方向。
// 0=买 1=卖 2=中性，未知默认为中性。
func actionStringToBuyOrSell(action string) int {
	switch strings.ToUpper(strings.TrimSpace(action)) {
	case "BUY":
		return 0
	case "SELL":
		return 1
	default:
		return 2
	}
}

// GetHistoryTransactionDataAuto 拉取历史日期的全量分笔成交明细（带买卖方向）。
// A 股走标准协议 StockHistoryFullTransactionWithTrans，港美股走扩展行情 ExHistoryTransaction。
// tradeDate 格式："2006-01-02"（如 "2026-07-17"），内部转为 YYYYMMDD 传给 gotdx。
// 返回顺序统一为「从早到晚」。默认走数据库缓存（5 分钟 TTL），skipCache=true 强制刷新。
func (t *TdxKLineApi) GetHistoryTransactionDataAuto(stockCode, tradeDate string, skipCache bool) *[]stockdata.TdxTransactionData {
	empty := &[]stockdata.TdxTransactionData{}
	// 缓存命中判断
	if !skipCache {
		meta, err := db.GetStockTransactionCacheMeta(stockCode, tradeDate)
		if err == nil && meta != nil && !db.IsTransactionCacheExpired(meta) {
			cached, cacheErr := db.GetStockTransactionCache(stockCode, tradeDate)
			if cacheErr == nil && len(cached) > 0 {
				result := make([]stockdata.TdxTransactionData, 0, len(cached))
				for _, c := range cached {
					result = append(result, stockdata.TdxTransactionData{
						Time:      c.TradeTime,
						Price:     c.Price,
						Vol:       c.Vol,
						Num:       c.Num,
						BuyOrSell: c.BuyOrSell,
						Action:    c.Action,
					})
				}
				logger.SugaredLogger.Infof("TdxKLine history transaction cache hit: %s %s, count=%d", stockCode, tradeDate, len(result))
				return &result
			}
		}
	}

	// 日期格式转换："2006-01-02" → "20060102"（uint32）
	parsed, err := time.ParseInLocation("2006-01-02", tradeDate, time.Local)
	if err != nil {
		logger.SugaredLogger.Errorf("TdxKLine parse tradeDate %s error: %v", tradeDate, err)
		return empty
	}
	dateUint := uint32(parsed.Year()*10000 + int(parsed.Month())*100 + parsed.Day())

	market, _ := tdxMarketFromStockCode(stockCode)
	var fetched []stockdata.TdxTransactionData

	// 港美股走扩展行情 ExHistoryTransaction（category+code 寻址）
	if _, code, ok := macExMarketFromStockCode(stockCode); ok {
		fetched = t.GetExHistoryTransaction(stockCode, code, dateUint)
	} else {
		// A 股走标准协议 StockHistoryFullTransactionWithTrans（market+code 寻址）
		fetched = t.GetStockHistoryTransactionWithTrans(market, stockCode, dateUint)
	}

	if len(fetched) == 0 {
		return empty
	}

	// 反转为「从早到晚」
	reverseTdxTransactionData(fetched)

	// 异步写入缓存
	items := make([]models.StockTransactionCache, 0, len(fetched))
	for i, item := range fetched {
		items = append(items, models.StockTransactionCache{
			StockCode: stockCode,
			TradeDate: tradeDate,
			TradeTime: item.Time,
			Seq:       i,
			Price:     item.Price,
			Vol:       item.Vol,
			Num:       item.Num,
			BuyOrSell: item.BuyOrSell,
			Action:    item.Action,
		})
	}
	go func() {
		if err := db.SaveStockTransactionCache(stockCode, tradeDate, items); err != nil {
			logger.SugaredLogger.Warnf("TdxKLine save history transaction cache error: %v", err)
		}
	}()

	return &fetched
}

// GetStockHistoryTransactionWithTrans A 股走标准协议，调用 gotdx StockHistoryFullTransactionWithTrans 拉取历史全量分笔成交（带方向）。
func (t *TdxKLineApi) GetStockHistoryTransactionWithTrans(market uint8, stockCode string, dateUint uint32) []stockdata.TdxTransactionData {
	if err := t.ensureClient(); err != nil {
		logger.SugaredLogger.Errorf("TdxKLine ensureClient error: %v", err)
		return nil
	}
	_, code := tdxMarketFromStockCode(stockCode)

	t.mu.Lock()
	list, err := t.client.StockHistoryFullTransactionWithTrans(dateUint, market, code)
	t.mu.Unlock()

	if err != nil {
		logger.SugaredLogger.Warnf("TdxKLine StockHistoryFullTransactionWithTrans error: %v, reconnecting...", err)
		if reconnectErr := t.reconnect(); reconnectErr != nil {
			logger.SugaredLogger.Errorf("TdxKLine reconnect error: %v", reconnectErr)
			return nil
		}
		t.mu.Lock()
		list, err = t.client.StockHistoryFullTransactionWithTrans(dateUint, market, code)
		t.mu.Unlock()
		if err != nil {
			logger.SugaredLogger.Errorf("TdxKLine StockHistoryFullTransactionWithTrans retry error: %v", err)
			return nil
		}
	}

	converted := convertHistoryTransactionWithTrans(list)
	// gotdx 原始返回顺序为「最新→最旧」，统一反转为「从早到晚」以匹配时间轴
	reverseTdxTransactionData(converted)
	return converted
}

// GetExHistoryTransaction 港美股走扩展行情，调用 gotdx ExHistoryTransaction 拉取历史分笔成交。
// 注意：ExHistoryTransaction 协议内部已自动循环拉取全量，无需手动分页。
func (t *TdxKLineApi) GetExHistoryTransaction(stockCode, exCode string, dateUint uint32) []stockdata.TdxTransactionData {
	if err := t.ensureMACExClient(); err != nil {
		logger.SugaredLogger.Errorf("TdxKLine ensureMACExClient error: %v", err)
		return nil
	}
	category, _, ok := macExMarketFromStockCode(stockCode)
	if !ok {
		logger.SugaredLogger.Warnf("TdxKLine GetExHistoryTransaction: not a Ex code: %s", stockCode)
		return nil
	}

	t.macExMu.Lock()
	list, err := t.macExClient.ExHistoryTransaction(dateUint, category, exCode)
	t.macExMu.Unlock()

	if err != nil {
		logger.SugaredLogger.Warnf("TdxKLine ExHistoryTransaction error: %v, reconnecting...", err)
		if reconnectErr := t.reconnectMACEx(); reconnectErr != nil {
			logger.SugaredLogger.Errorf("TdxKLine reconnectMACEx error: %v", reconnectErr)
			return nil
		}
		t.macExMu.Lock()
		list, err = t.macExClient.ExHistoryTransaction(dateUint, category, exCode)
		t.macExMu.Unlock()
		if err != nil {
			logger.SugaredLogger.Errorf("TdxKLine ExHistoryTransaction retry error: %v", err)
			return nil
		}
	}

	converted := convertExHistoryTransaction(list)
	// gotdx 原始返回顺序为「最新→最旧」，统一反转为「从早到晚」以匹配时间轴
	reverseTdxTransactionData(converted)
	return converted
}

// convertHistoryTransactionWithTrans 转换 A 股历史分笔成交数据。
// HistoryTransactionDataWithTrans 只有 Action 字符串字段，需映射为 BuyOrSell 数值。
func convertHistoryTransactionWithTrans(list []proto.HistoryTransactionDataWithTrans) []stockdata.TdxTransactionData {
	result := make([]stockdata.TdxTransactionData, 0, len(list))
	for _, item := range list {
		timeStr := item.Time.Format("15:04:05")
		result = append(result, stockdata.TdxTransactionData{
			Time:      timeStr,
			Price:     item.Price,
			Vol:       int64(item.Vol),
			Num:       item.Num,
			BuyOrSell: actionStringToBuyOrSell(item.Action),
			Action:    item.Action,
		})
	}
	return result
}

// convertExHistoryTransaction 转换港美股扩展行情历史分笔成交数据。
// ExHistoryTransactionItem.Price 是 uint32 原始值，需除以 1000 转为实际价格（与 ExKLine2 同源单位）。
// ExHistoryTransactionItem.Time 已是 "HH:MM:SS" 格式字符串。
func convertExHistoryTransaction(list []proto.ExHistoryTransactionItem) []stockdata.TdxTransactionData {
	result := make([]stockdata.TdxTransactionData, 0, len(list))
	for _, item := range list {
		result = append(result, stockdata.TdxTransactionData{
			Time:      item.Time,
			Price:     float64(item.Price) / 1000.0,
			Vol:       int64(item.Vol),
			Num:       0, // ExHistoryTransactionItem 无 Num 字段
			BuyOrSell: actionStringToBuyOrSell(item.Action),
			Action:    item.Action,
		})
	}
	return result
}

// macActionFromCode 将 MAC 协议的买卖方向代码转为可读字符串（0=BUY, 1=SELL, 2=NEUTRAL）
func macActionFromCode(code int) string {
	switch code {
	case 0:
		return "BUY"
	case 1:
		return "SELL"
	case 2:
		return "NEUTRAL"
	default:
		return fmt.Sprintf("%d", code)
	}
}
