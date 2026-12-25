package futures

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"go-stock/backend/data"
	"go-stock/backend/logger"

	"github.com/gorilla/websocket"
)

// OKX 私有 WebSocket 频道（交易接口）：账户/持仓/订单变动即时推送，替代交易面板的 REST 轮询延迟。
//
// 连接地址：实盘 wss://ws.okx.com/ws/v5/private；模拟盘 wss://wspap.okx.com/ws/v5/private
// （模拟盘握手需带 x-simulated-trading: 1）。握手后先发送 login 登录（HMAC 签名
// timestamp+GET+/users/self/verify），收到 event=login 成功回执后再订阅：
//   - account（账户余额变动）
//   - positions instType=SWAP（持仓变动）
//   - orders instType=SWAP（订单状态变动）
//
// 推送只携带 env+channel 通知前端（事件 okxPrivatePush），由前端触发对应 REST 刷新，
// 避免在前端重复维护一套私有推送字段解析；推送延迟仍为毫秒级（远快于 15 秒轮询）。

const (
	okxWSPrivateLiveURL = "wss://ws.okx.com/ws/v5/private"
	okxWSPrivateSimURL  = "wss://wspap.okx.com/ws/v5/private"
	// okxWSPrivateEvent 私有频道推送通知事件名
	okxWSPrivateEvent = "okxPrivatePush"
)

// OKXPrivatePush 私有频道变动通知载荷。
type OKXPrivatePush struct {
	Env     string `json:"env"`     // sim / live
	Channel string `json:"channel"` // account / positions / orders
	InstId  string `json:"instId,omitempty"`
}

// okxWSPrivateSubs 私有频道固定订阅集。
var okxWSPrivateSubs = []map[string]string{
	{"channel": "account"},
	{"channel": "positions", "instType": "SWAP"},
	{"channel": "orders", "instType": "SWAP"},
}

// okxPrivateWS 单个环境（模拟盘/实盘）的私有 WS 连接管理。
// 前端按激活页签订阅/退订，refs 引用计数归零后断开连接。
type okxPrivateWS struct {
	simulated bool
	env       string // sim / live
	url       string

	mu       sync.Mutex
	refs     int
	conn     *websocket.Conn
	running  bool
	loggedIn bool
	lastRecv time.Time
}

var (
	okxPrivateSim  = newOKXPrivateWS(true)
	okxPrivateLive = newOKXPrivateWS(false)
)

func newOKXPrivateWS(simulated bool) *okxPrivateWS {
	m := &okxPrivateWS{
		simulated: simulated,
		env:       "live",
		url:       okxWSPrivateLiveURL,
	}
	if simulated {
		m.env = "sim"
		m.url = okxWSPrivateSimURL
	}
	return m
}

// SubscribeOKXPrivate 订阅指定环境的私有交易频道（模拟盘/实盘各自独立连接）。
func SubscribeOKXPrivate(simulated bool) {
	m := okxPrivateLive
	if simulated {
		m = okxPrivateSim
	}
	m.subscribe()
}

// UnsubscribeOKXPrivate 退订指定环境的私有交易频道（引用计数归零后断开连接）。
func UnsubscribeOKXPrivate(simulated bool) {
	m := okxPrivateLive
	if simulated {
		m = okxPrivateSim
	}
	m.unsubscribe()
}

func (m *okxPrivateWS) subscribe() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.refs++
	if !m.running {
		m.running = true
		go m.loop()
	}
}

func (m *okxPrivateWS) unsubscribe() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.refs > 0 {
		m.refs--
	}
	if m.refs == 0 && m.conn != nil {
		_ = m.conn.Close()
		m.conn = nil
		m.loggedIn = false
	}
}

// loop 连接循环：登录 → 订阅 → 读推送；断线自动重连（短命连接退避，避免无效凭证刷请求）。
func (m *okxPrivateWS) loop() {
	backoff := 2 * time.Second
	noCredLogged := false
	for {
		m.mu.Lock()
		if m.refs <= 0 {
			m.running = false
			m.mu.Unlock()
			return
		}
		m.mu.Unlock()

		cred := okxGetCredentialsForEnv(m.simulated)
		if cred == nil {
			if !noCredLogged {
				logger.SugaredLogger.Warnf("OKX 私有 WS(%s) 未配置 API 凭证，跳过连接（配置后自动重试）", m.env)
				noCredLogged = true
			}
			time.Sleep(30 * time.Second)
			continue
		}
		noCredLogged = false

		header := http.Header{}
		if m.simulated {
			header.Set("x-simulated-trading", "1")
		}
		conn, err := okxWSDialURL(m.url, header, "private-"+m.env)
		if err != nil {
			logger.SugaredLogger.Warnf("OKX 私有 WS 连接失败(%s): %v，%s 后重试", m.env, err, backoff)
			time.Sleep(backoff)
			if backoff < 10*time.Second {
				backoff *= 2
				if backoff > 10*time.Second {
					backoff = 10 * time.Second
				}
			}
			continue
		}

		connectedAt := time.Now()
		m.mu.Lock()
		if m.refs <= 0 {
			m.running = false
			m.mu.Unlock()
			_ = conn.Close()
			return
		}
		m.conn = conn
		m.loggedIn = false
		m.lastRecv = time.Now()
		ts := time.Now().UTC().Format(okxISO8601)
		sign := okxSign(cred.secretKey, ts, "GET", "/users/self/verify", "")
		loginPayload, _ := json.Marshal(map[string]any{
			"op": "login",
			"args": []map[string]string{{
				"apiKey":     cred.apiKey,
				"passphrase": cred.passphrase,
				"timestamp":  ts,
				"sign":       sign,
			}},
		})
		m.writeRawLocked(string(loginPayload))
		m.mu.Unlock()

		stopPing := make(chan struct{})
		go m.pingLoop(conn, stopPing)
		m.readLoop(conn)
		close(stopPing)
		_ = conn.Close()

		m.mu.Lock()
		if m.conn == conn {
			m.conn = nil
			m.loggedIn = false
		}
		m.mu.Unlock()

		// 连接寿命很短（认证失败/被服务端立即断开）时指数退避，最长 30 秒
		if time.Since(connectedAt) < 3*time.Second {
			backoff *= 2
			if backoff > 30*time.Second {
				backoff = 30 * time.Second
			}
		} else {
			backoff = 2 * time.Second
		}
		time.Sleep(backoff)
	}
}

// pingLoop 空闲保活：距上次收到消息超过 okxWSIdlePing 时发送文本 ping。
func (m *okxPrivateWS) pingLoop(conn *websocket.Conn, stop <-chan struct{}) {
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

// readLoop 读循环：登录回执/推送解析，错误时返回。
func (m *okxPrivateWS) readLoop(conn *websocket.Conn) {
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
		m.handleMessage(conn, []byte(msg))
	}
}

// writeRawLocked 写一条文本消息（调用方须持有 m.mu）；写失败时关闭连接触发重连。
func (m *okxPrivateWS) writeRawLocked(text string) {
	if m.conn == nil {
		return
	}
	_ = m.conn.SetWriteDeadline(time.Now().Add(okxWSWriteTimeout))
	if err := m.conn.WriteMessage(websocket.TextMessage, []byte(text)); err != nil {
		_ = m.conn.Close()
	}
}

// handleMessage 处理私有频道服务端消息。
func (m *okxPrivateWS) handleMessage(conn *websocket.Conn, raw []byte) {
	var msg struct {
		Event string `json:"event"`
		Code  string `json:"code"`
		Msg   string `json:"msg"`
		Arg   struct {
			Channel  string `json:"channel"`
			InstId   string `json:"instId"`
			InstType string `json:"instType"`
		} `json:"arg"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &msg); err != nil {
		return
	}
	switch msg.Event {
	case "login":
		if msg.Code != "0" {
			logger.SugaredLogger.Warnf("OKX 私有 WS(%s) 登录失败: code=%s msg=%s", m.env, msg.Code, msg.Msg)
			_ = conn.Close()
			return
		}
		m.mu.Lock()
		if m.conn == conn && !m.loggedIn {
			m.loggedIn = true
			subPayload, _ := json.Marshal(map[string]any{
				"op":   "subscribe",
				"args": okxWSPrivateSubs,
			})
			m.writeRawLocked(string(subPayload))
		}
		m.mu.Unlock()
		return
	case "error":
		logger.SugaredLogger.Warnf("OKX 私有 WS(%s) 错误: code=%s msg=%s", m.env, msg.Code, msg.Msg)
		m.mu.Lock()
		loggedIn := m.loggedIn
		m.mu.Unlock()
		if !loggedIn {
			// 登录阶段失败（APIKey/签名/时间戳问题）：断开并按退避重连
			_ = conn.Close()
		}
		return
	}
	// subscribe 回执等事件消息跳过；只有带 data 的推送才通知前端
	if msg.Event != "" || len(msg.Data) == 0 {
		return
	}
	data.EmitEvent(okxWSPrivateEvent, OKXPrivatePush{
		Env:     m.env,
		Channel: msg.Arg.Channel,
		InstId:  msg.Arg.InstId,
	})
}
