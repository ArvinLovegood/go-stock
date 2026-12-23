package tdx

import (
	"strings"
	"sync"
	"time"

	gotdx "github.com/bensema/gotdx"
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

// NewTdxKLineApiWorker 为全市场采集 worker 创建独立的客户端实例：
// 单例内部的 mu 会把所有网络请求串行化（并发 4 实际退化为 1），
// 每个 worker 独立连接才能真正并发拉取，显著缩短全市场补采耗时。
func NewTdxKLineApiWorker() *TdxKLineApi {
	return &TdxKLineApi{}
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
