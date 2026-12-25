package futures

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"go-stock/backend/data"
	"go-stock/backend/logger"

	"github.com/gorilla/websocket"
)

// OKX 公共 WebSocket 行情推送。
//
// 两类频道的服务地址不同（OKX 文档）：
//   - tickers 行情频道：/ws/v5/public（最快 100ms 推送一次，成交/买一卖一变动时触发）
//   - candle* K 线频道：/ws/v5/business（最快 1s 推送一次）
//
// 连接策略与 REST 一致：设置里配置了「合约代理」（Settings.BinanceProxy）时代理优先、
// 失败兜底直连；未配置时直连。断线自动重连并重新订阅全部活跃频道；空闲 20s 发送文本
// "ping" 保活（OKX 要求 30s 内必须有订阅推送或心跳，否则服务端主动断开）。
// 收到推送后经 data.EmitEvent 以 Wails 事件 okxMarketPush 下发前端。

const (
	okxWSPublicURL   = "wss://ws.okx.com/ws/v5/public"
	okxWSBusinessURL = "wss://ws.okx.com/ws/v5/business"
	// okxWSHandshakeTimeout 握手超时
	okxWSHandshakeTimeout = 8 * time.Second
	// okxWSReadWait 读超时：空闲时心跳 ping 会在 20s 内触发并收到 pong，超过该时间无任何数据视为断线
	okxWSReadWait = 45 * time.Second
	// okxWSIdlePing 距上次收到消息超过该时长则发送 ping 保活
	okxWSIdlePing = 20 * time.Second
	// okxWSPingTick 心跳检查间隔
	okxWSPingTick = 5 * time.Second
	// okxWSWriteTimeout 单次写超时，防止连接卡死时长时间持锁
	okxWSWriteTimeout = 5 * time.Second
	// okxWSEventName 下发给前端的 Wails 事件名
	okxWSEventName = "okxMarketPush"
)

// OKXMarketPush WebSocket 行情推送载荷（Wails 事件 okxMarketPush）。
// Candle / Ticker 按频道二选一。
type OKXMarketPush struct {
	Channel string     `json:"channel"`
	InstId  string     `json:"instId"`
	Candle  *OKXCandle `json:"candle,omitempty"`
	Ticker  *OKXTicker `json:"ticker,omitempty"`
}

// okxWSSub 订阅项（OKX subscribe/unsubscribe 的 args 元素）。
type okxWSSub struct {
	Channel string `json:"channel"`
	InstId  string `json:"instId"`
}

// okxWSManager 单个 WS 端点（public 或 business）的连接与订阅管理。
// 订阅按 channel|instId 引用计数：多个前端组件订阅同一频道只发一次 subscribe，
// 全部退订后自动断开连接。
type okxWSManager struct {
	url  string
	name string

	mu       sync.Mutex
	subs     map[string]int      // channel|instId -> 订阅引用计数
	active   map[string]okxWSSub // channel|instId -> 活跃订阅
	conn     *websocket.Conn     // 当前连接（未连接为 nil）
	running  bool                // 连接循环是否在运行
	lastRecv time.Time           // 最近一次收到服务端消息的时间（保活用）
}

func newOKXWSManager(name, wsURL string) *okxWSManager {
	return &okxWSManager{
		url:    wsURL,
		name:   name,
		subs:   map[string]int{},
		active: map[string]okxWSSub{},
	}
}

var (
	okxWSPublic   = newOKXWSManager("public", okxWSPublicURL)
	okxWSBusiness = newOKXWSManager("business", okxWSBusinessURL)
)

// okxWSValidChannel 校验支持的公共行情频道（仅本项目用到的行情类频道）。
func okxWSValidChannel(channel string) bool {
	if channel == "tickers" {
		return true
	}
	switch channel {
	case "candle1m", "candle3m", "candle5m", "candle15m", "candle30m",
		"candle1H", "candle2H", "candle4H", "candle6H", "candle12H",
		"candle1D", "candle2D", "candle3D", "candle5D", "candle1W", "candle1M", "candle3M":
		return true
	}
	return false
}

// okxWSManagerForChannel 按频道路由到对应端点：K 线走 business，行情走 public。
func okxWSManagerForChannel(channel string) *okxWSManager {
	if channel == "tickers" {
		return okxWSPublic
	}
	return okxWSBusiness
}

// SubscribeOKXMarket 订阅 OKX 公共行情频道（channel 如 candle1m / candle1H / tickers）。
// instId 如 BTC-USDT-SWAP；重复订阅同一频道做引用计数。
func SubscribeOKXMarket(channel, instId string) {
	channel = strings.TrimSpace(channel)
	instId = strings.ToUpper(strings.TrimSpace(instId))
	if !okxWSValidChannel(channel) || instId == "" {
		return
	}
	okxWSManagerForChannel(channel).subscribe(channel, instId)
}

// UnsubscribeOKXMarket 取消订阅（引用计数减到 0 时向 OKX 发送 unsubscribe）。
func UnsubscribeOKXMarket(channel, instId string) {
	channel = strings.TrimSpace(channel)
	instId = strings.ToUpper(strings.TrimSpace(instId))
	if instId == "" {
		return
	}
	if !okxWSValidChannel(channel) {
		return
	}
	okxWSManagerForChannel(channel).unsubscribe(channel, instId)
}

func (m *okxWSManager) subscribe(channel, instId string) {
	key := channel + "|" + instId
	m.mu.Lock()
	defer m.mu.Unlock()
	m.subs[key]++
	if m.subs[key] > 1 {
		return
	}
	m.active[key] = okxWSSub{Channel: channel, InstId: instId}
	if m.conn != nil {
		m.writeOpLocked("subscribe", []okxWSSub{{Channel: channel, InstId: instId}})
	}
	if !m.running {
		m.running = true
		go m.loop()
	}
}

func (m *okxWSManager) unsubscribe(channel, instId string) {
	key := channel + "|" + instId
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.subs[key] <= 0 {
		return
	}
	m.subs[key]--
	if m.subs[key] > 0 {
		return
	}
	delete(m.subs, key)
	delete(m.active, key)
	if m.conn != nil {
		m.writeOpLocked("unsubscribe", []okxWSSub{{Channel: channel, InstId: instId}})
		if len(m.active) == 0 {
			// 没有订阅时主动断开，避免占用连接（连接循环会自行退出）
			_ = m.conn.Close()
			m.conn = nil
		}
	}
}

// loop 连接循环：有活跃订阅时保持连接并自动重连，无订阅时退出。
func (m *okxWSManager) loop() {
	backoff := time.Second
	for {
		m.mu.Lock()
		if len(m.active) == 0 {
			m.running = false
			m.mu.Unlock()
			return
		}
		m.mu.Unlock()

		conn, err := m.dial()
		if err != nil {
			logger.SugaredLogger.Warnf("OKX WS 连接失败(%s): %v，%s 后重试", m.name, err, backoff)
			m.mu.Lock()
			// 等待期间可能已全部退订，提前退出
			if len(m.active) == 0 {
				m.running = false
				m.mu.Unlock()
				return
			}
			m.mu.Unlock()
			time.Sleep(backoff)
			if backoff < 10*time.Second {
				backoff *= 2
				if backoff > 10*time.Second {
					backoff = 10 * time.Second
				}
			}
			continue
		}
		backoff = time.Second

		m.mu.Lock()
		if len(m.active) == 0 {
			m.running = false
			m.mu.Unlock()
			_ = conn.Close()
			return
		}
		m.conn = conn
		m.lastRecv = time.Now()
		args := make([]okxWSSub, 0, len(m.active))
		for _, s := range m.active {
			args = append(args, s)
		}
		m.writeOpLocked("subscribe", args)
		m.mu.Unlock()

		stopPing := make(chan struct{})
		go m.pingLoop(conn, stopPing)
		m.readLoop(conn)
		close(stopPing)
		_ = conn.Close()

		m.mu.Lock()
		if m.conn == conn {
			m.conn = nil
		}
		m.mu.Unlock()

		// 断线后稍作停顿再重连，避免服务端立即断开时忙等
		time.Sleep(time.Second)
	}
}

// dial 建立 WS 连接：配置了合约代理时代理优先、失败兜底直连；未配置则直连。
func (m *okxWSManager) dial() (*websocket.Conn, error) {
	return okxWSDialURL(m.url, nil, m.name)
}

// okxWSDialURL 通用 WS 建连：配置了合约代理时代理优先、失败兜底直连；未配置则直连。
// header 用于模拟盘私有频道所需的 x-simulated-trading 等握手头。
func okxWSDialURL(wsURL string, header http.Header, label string) (*websocket.Conn, error) {
	proxyURL := okxWSProxyURL()
	var lastErr error
	try := func(proxy *url.URL) (*websocket.Conn, error) {
		d := *websocket.DefaultDialer
		d.HandshakeTimeout = okxWSHandshakeTimeout
		d.Proxy = nil // 直连不吃环境变量代理，与 REST 通道策略保持一致
		if proxy != nil {
			d.Proxy = http.ProxyURL(proxy)
		}
		conn, _, err := d.Dial(wsURL, header)
		return conn, err
	}
	if proxyURL != nil {
		conn, err := try(proxyURL)
		if err == nil {
			return conn, nil
		}
		lastErr = err
		logger.SugaredLogger.Warnf("OKX WS 代理通道失败(%s)，兜底直连: %v", label, err)
	}
	conn, err := try(nil)
	if err == nil {
		return conn, nil
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, err
}

// okxWSProxyURL 读取设置里的「合约代理」（与 REST 共用 BinanceProxy）。
func okxWSProxyURL() *url.URL {
	cfg := data.GetSettingConfig()
	if cfg == nil || cfg.Settings == nil {
		return nil
	}
	raw := strings.TrimSpace(cfg.Settings.BinanceProxy)
	if raw == "" {
		return nil
	}
	pu, err := url.Parse(raw)
	if err != nil || pu.Scheme == "" || pu.Host == "" {
		return nil
	}
	// websocket.Dialer 只识别 http/https 代理；socks5 代理无法用于 WS 通道，直接忽略走直连
	if pu.Scheme != "http" && pu.Scheme != "https" {
		return nil
	}
	return pu
}

// pingLoop 空闲保活：距上次收到消息超过 okxWSIdlePing 时发送文本 ping。
func (m *okxWSManager) pingLoop(conn *websocket.Conn, stop <-chan struct{}) {
	t := time.NewTicker(okxWSPingTick)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			m.mu.Lock()
			if m.conn != conn {
				m.mu.Unlock()
				return
			}
			if time.Since(m.lastRecv) >= okxWSIdlePing {
				m.writeRawLocked("ping")
			}
			m.mu.Unlock()
		}
	}
}

// readLoop 读循环：解析推送并下发，连接断开/读超时返回。
func (m *okxWSManager) readLoop(conn *websocket.Conn) {
	for {
		_ = conn.SetReadDeadline(time.Now().Add(okxWSReadWait))
		_, raw, err := conn.ReadMessage()
		if err != nil {
			return
		}
		m.mu.Lock()
		m.lastRecv = time.Now()
		m.mu.Unlock()
		msg := strings.TrimSpace(string(raw))
		if msg == "" || msg == "pong" {
			continue
		}
		m.handleMessage([]byte(msg))
	}
}

// writeOpLocked 发送订阅/退订指令（调用方须持有 m.mu）。
func (m *okxWSManager) writeOpLocked(op string, args []okxWSSub) {
	if m.conn == nil || len(args) == 0 {
		return
	}
	// OKX 单条请求 args 长度有限制，按 50 个分片发送
	for start := 0; start < len(args); start += 50 {
		end := start + 50
		if end > len(args) {
			end = len(args)
		}
		payload, err := json.Marshal(map[string]any{
			"op":   op,
			"args": args[start:end],
		})
		if err != nil {
			continue
		}
		m.writeRawLocked(string(payload))
	}
}

// writeRawLocked 写一条文本消息（调用方须持有 m.mu）；写失败时关闭连接触发重连。
func (m *okxWSManager) writeRawLocked(text string) {
	if m.conn == nil {
		return
	}
	_ = m.conn.SetWriteDeadline(time.Now().Add(okxWSWriteTimeout))
	if err := m.conn.WriteMessage(websocket.TextMessage, []byte(text)); err != nil {
		_ = m.conn.Close()
	}
}

// handleMessage 处理一条 OKX WS 服务端消息。
func (m *okxWSManager) handleMessage(raw []byte) {
	var msg struct {
		Event string          `json:"event"`
		Code  string          `json:"code"`
		Msg   string          `json:"msg"`
		Arg   okxWSSub        `json:"arg"`
		Data  json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &msg); err != nil {
		return
	}
	if msg.Event == "error" {
		logger.SugaredLogger.Warnf("OKX WS 推送错误(%s): channel=%s instId=%s code=%s msg=%s",
			m.name, msg.Arg.Channel, msg.Arg.InstId, msg.Code, msg.Msg)
		return
	}
	// subscribe/unsubscribe 回执与 notice 等事件消息不含 data，直接跳过
	if msg.Event != "" || len(msg.Data) == 0 {
		return
	}
	channel := msg.Arg.Channel
	switch {
	case channel == "tickers":
		var list []OKXTicker
		if err := json.Unmarshal(msg.Data, &list); err != nil {
			return
		}
		for i := range list {
			t := list[i]
			if t.InstId == "" {
				t.InstId = msg.Arg.InstId
			}
			data.EmitEvent(okxWSEventName, OKXMarketPush{
				Channel: channel,
				InstId:  t.InstId,
				Ticker:  &t,
			})
		}
	case strings.HasPrefix(channel, "candle"):
		var rows [][]string
		if err := json.Unmarshal(msg.Data, &rows); err != nil {
			return
		}
		for _, r := range rows {
			if len(r) < 6 {
				continue
			}
			c := OKXCandle{
				Ts:      int64(okxCellFloat(r[0])),
				Open:    okxCellFloat(r[1]),
				High:    okxCellFloat(r[2]),
				Low:     okxCellFloat(r[3]),
				Close:   okxCellFloat(r[4]),
				Vol:     okxCellFloat(r[5]),
				VolCcy:  0,
				Confirm: len(r) > 8 && okxCellFloat(r[8]) == 1,
			}
			if len(r) > 6 {
				c.VolCcy = okxCellFloat(r[6])
			}
			data.EmitEvent(okxWSEventName, OKXMarketPush{
				Channel: channel,
				InstId:  msg.Arg.InstId,
				Candle:  &c,
			})
		}
	}
}
