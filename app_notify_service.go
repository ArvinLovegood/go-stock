package main

import (
	"context"
	"fmt"
	"github.com/duke-git/lancet/v2/slice"
	"github.com/duke-git/lancet/v2/strutil"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"go-stock/backend/agent"
	"go-stock/backend/data"
	"go-stock/backend/data/notify"
	stockapi "go-stock/backend/data/stock"
	"go-stock/backend/db"
	"go-stock/backend/logger"
	"go-stock/backend/models"
	"time"
)

// NotifyService 通知域：钉钉/飞书推送与机器人、预警节流与重置。
//
// 拆分自 app.go：方法体逐字保留，仅把接收者 a 换成 s、把 s.app.X 换成 s.app.X，
// 通过 App 嵌入对外暴露同一套方法名，Wails 绑定与前端调用路径不变。
type NotifyService struct {
	app *App
}

func (s *NotifyService) NewsPush(news *[]models.Telegraph) {
	if news == nil || len(*news) == 0 {
		return
	}

	// 配置只需查询一次：循环内重复查 DB 会拖慢推送
	onlyPushRed := s.app.GetConfig().EnableOnlyPushRedNews

	// 仅在过滤模式下才需要关注列表；空名需过滤掉，否则 strings.Contains(s, "")==true 会命中所有新闻
	var stockNames []string
	if onlyPushRed {
		follows := stockapi.NewStockDataApi().GetFollowList(0)
		if follows != nil {
			stockNames = slice.FilterMap(*follows, func(index int, item data.FollowedStock) (string, bool) {
				return item.Name, item.Name != ""
			})
		}
	}

	for _, telegraph := range *news {
		if onlyPushRed {
			if telegraph.IsRed || strutil.ContainsAny(telegraph.Content, stockNames) {
				go runtime.EventsEmit(s.app.ctx, "newsPush", telegraph)
			}
		} else {
			go runtime.EventsEmit(s.app.ctx, "newsPush", telegraph)
		}
		//go notify.NewAlertWindowsApi("go-stock", telegraph.Source+" "+telegraph.Time, telegraph.Content, string(icon)).SendNotification()
		//}
	}
}

// canSendAlert 检查是否可以发送预警，避免重复发送
// alertKey: 预警的唯一标识
// interval: 发送间隔
// 返回 true 表示可以发送，false 表示需要在间隔后才能发送
func (s *NotifyService) canSendAlert(alertKey string, interval time.Duration) bool {
	s.app.stockAlertMu.Lock()
	defer s.app.stockAlertMu.Unlock()

	lastSent, exists := s.app.stockAlertLastSent[alertKey]
	if !exists {
		return true
	}

	return time.Since(lastSent) >= interval
}

// updateAlertSentTime 更新预警发送时间
func (s *NotifyService) updateAlertSentTime(alertKey string) {
	s.app.stockAlertMu.Lock()
	defer s.app.stockAlertMu.Unlock()
	s.app.stockAlertLastSent[alertKey] = time.Now()
}

// getPriceAtAlertReset 获取预警重置后的价格（用于判断是否需要重新触发预警）
func (s *NotifyService) getPriceAtAlertReset(alertKey string) float64 {
	s.app.stockAlertMu.Lock()
	defer s.app.stockAlertMu.Unlock()
	return s.app.priceAtAlertReset[alertKey]
}

// updatePriceAtAlertReset 更新预警重置后的价格
func (s *NotifyService) updatePriceAtAlertReset(alertKey string, price float64) {
	s.app.stockAlertMu.Lock()
	defer s.app.stockAlertMu.Unlock()
	s.app.priceAtAlertReset[alertKey] = price
}

func (s *NotifyService) SendDingDingMessage(message string, stockCode string) string {
	ttl, _ := s.app.cache.TTL([]byte(stockCode))
	//logger.SugaredLogger.Infof("stockCode %s ttl:%d", stockCode, ttl)
	if ttl > 0 {
		return ""
	}
	err := s.app.cache.Set([]byte(stockCode), []byte("1"), 60*5)
	if err != nil {
		logger.SugaredLogger.Errorf("set cache error:%s", err.Error())
		return ""
	}
	return notify.NewDingDingAPI().SendDingDingMessage(message)
}

// SendDingDingMessageByType msgType 报警类型: 1 涨跌报警;2 股价报警 3 成本价报警
func (s *NotifyService) SendDingDingMessageByType(message string, stockCode string, msgType int) string {

	if strutil.HasPrefixAny(stockCode, []string{"SZ", "SH", "sh", "sz"}) && (!isTradingTime(time.Now())) {
		return "非A股交易时间"
	}
	if strutil.HasPrefixAny(stockCode, []string{"hk", "HK"}) && (!IsHKTradingTime(time.Now())) {
		return "非港股交易时间"
	}
	if strutil.HasPrefixAny(stockCode, []string{"us", "US", "gb_"}) && (!IsUSTradingTime(time.Now())) {
		return "非美股交易时间"
	}

	ttl, _ := s.app.cache.TTL([]byte(stockCode))
	if ttl > 0 {
		return ""
	}
	err := s.app.cache.Set([]byte(stockCode), []byte("1"), getMsgTypeTTL(msgType))
	if err != nil {
		logger.SugaredLogger.Errorf("set cache error:%s", err.Error())
		return ""
	}
	stockInfo := &data.StockInfo{}
	db.Dao.Model(stockInfo).Where("code = ?", stockCode).First(stockInfo)
	go notify.NewAlertWindowsApi("go-stock消息通知", getMsgTypeName(msgType), GenNotificationMsg(stockInfo), "").SendNotification()

	go runtime.EventsEmit(s.app.ctx, "newsPush", map[string]any{
		"time":    "📈 " + getMsgTypeName(msgType),
		"isRed":   true,
		"source":  "go-stock",
		"content": GenNotificationMsg(stockInfo),
	})

	return notify.NewDingDingAPI().SendDingDingMessage(message)
}

// TestDingDingNotice 使用设置页当前填写的钉钉机器人地址发送测试通知（不读取数据库配置）
func (s *NotifyService) TestDingDingNotice(message string, dingRobot string) string {
	return notify.NewDingDingAPI().SendDingDingMessageByRobot(message, dingRobot)
}

// TestFeishuNotice 使用设置页当前填写的飞书机器人地址与签名密钥发送测试通知（不读取数据库配置）
func (s *NotifyService) TestFeishuNotice(message string, feishuRobot string, feishuSecret string) string {
	return notify.NewFeishuAPI().SendFeishuMessageByRobot(message, feishuRobot, feishuSecret)
}

// SendFeishuMessage 发送飞书自定义机器人消息（带 5 分钟去重缓存）
func (s *NotifyService) SendFeishuMessage(message string, stockCode string) string {
	ttl, _ := s.app.cache.TTL([]byte(stockCode))
	if ttl > 0 {
		return ""
	}
	err := s.app.cache.Set([]byte(stockCode), []byte("1"), 60*5)
	if err != nil {
		logger.SugaredLogger.Errorf("set cache error:%s", err.Error())
		return ""
	}
	return notify.NewFeishuAPI().SendFeishuMessage(message)
}

// SendFeishuMessageByType msgType 报警类型: 1 涨跌报警;2 股价报警 3 成本价报警
func (s *NotifyService) SendFeishuMessageByType(message string, stockCode string, msgType int) string {
	if strutil.HasPrefixAny(stockCode, []string{"SZ", "SH", "sh", "sz"}) && (!isTradingTime(time.Now())) {
		return "非A股交易时间"
	}
	if strutil.HasPrefixAny(stockCode, []string{"hk", "HK"}) && (!IsHKTradingTime(time.Now())) {
		return "非港股交易时间"
	}
	if strutil.HasPrefixAny(stockCode, []string{"us", "US", "gb_"}) && (!IsUSTradingTime(time.Now())) {
		return "非美股交易时间"
	}

	ttl, _ := s.app.cache.TTL([]byte(stockCode))
	if ttl > 0 {
		return ""
	}
	err := s.app.cache.Set([]byte(stockCode), []byte("1"), getMsgTypeTTL(msgType))
	if err != nil {
		logger.SugaredLogger.Errorf("set cache error:%s", err.Error())
		return ""
	}
	stockInfo := &data.StockInfo{}
	db.Dao.Model(stockInfo).Where("code = ?", stockCode).First(stockInfo)
	go notify.NewAlertWindowsApi("go-stock消息通知", getMsgTypeName(msgType), GenNotificationMsg(stockInfo), "").SendNotification()

	go runtime.EventsEmit(s.app.ctx, "newsPush", map[string]any{
		"time":    "📈 " + getMsgTypeName(msgType),
		"isRed":   true,
		"source":  "go-stock",
		"content": GenNotificationMsg(stockInfo),
	})

	return notify.NewFeishuAPI().SendFeishuMessage(message)
}

// StartFeishuBot 启动飞书应用机器人（前端按钮触发）
// 与 FeishuPush 自定义机器人推送完全独立，使用长连接接收消息并由 AI 回复
func (s *NotifyService) StartFeishuBot() string {
	defer PanicHandler()
	if err := s.app.startFeishuBot(); err != nil {
		return "启动失败：" + err.Error()
	}
	return "飞书应用机器人已启动"
}

// startFeishuBot 内部启动方法，返回 error 便于 domReady 调用
func (s *NotifyService) startFeishuBot() error {
	s.app.feishuBotMu.Lock()
	defer s.app.feishuBotMu.Unlock()

	if s.app.feishuBot != nil && s.app.feishuBot.IsRunning() {
		return fmt.Errorf("飞书应用机器人已在运行中")
	}

	bot := agent.NewFeishuBot()
	if bot == nil {
		return fmt.Errorf("请先在设置中填写飞书 App ID、App Secret，并选择 AI 配置")
	}

	ctx := context.Background()
	if s.app.ctx != nil {
		ctx = s.app.ctx
	}
	s.app.feishuBot = bot

	go func() {
		defer PanicHandler()
		if err := bot.Start(ctx); err != nil {
			logger.SugaredLogger.Errorf("feishu bot start error: %v", err)
		}
	}()

	logger.SugaredLogger.Infof("feishu bot started")
	return nil
}

// StopFeishuBot 停止飞书应用机器人
func (s *NotifyService) StopFeishuBot() string {
	defer PanicHandler()
	s.app.stopFeishuBotInternal()
	return "飞书应用机器人已停止"
}

// stopFeishuBotInternal 内部停止方法（不加 Wails 锁，可被 domReady/shutdown 复用）
func (s *NotifyService) stopFeishuBotInternal() {
	s.app.feishuBotMu.Lock()
	bot := s.app.feishuBot
	s.app.feishuBot = nil
	s.app.feishuBotMu.Unlock()

	if bot != nil {
		bot.Stop()
		logger.SugaredLogger.Infof("feishu bot stopped")
	}
}

// GetFeishuBotStatus 查询飞书应用机器人运行状态
func (s *NotifyService) GetFeishuBotStatus() string {
	defer PanicHandler()
	s.app.feishuBotMu.Lock()
	defer s.app.feishuBotMu.Unlock()

	if s.app.feishuBot == nil {
		return "stopped"
	}
	if s.app.feishuBot.IsRunning() {
		return "running"
	}
	return "stopped"
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *NotifyService) SendDesktopNotification(title, content string) bool {
	return notify.NewAlertWindowsApi("go-stock", title, content, "").SendNotification()
}
