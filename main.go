package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"go-stock/backend/agent"
	"go-stock/backend/apppath"
	"go-stock/backend/data"
	"go-stock/backend/data/sponsor"
	"go-stock/backend/db"
	"go-stock/backend/localapi"
	log "go-stock/backend/logger"
	"go-stock/backend/machineid"
	"go-stock/backend/models"
	"io"
	"mime"
	"net/http"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	goruntime "runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/duke-git/lancet/v2/convertor"
	"github.com/duke-git/lancet/v2/slice"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/logger"
	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"go-stock/backend/data/futures"

	// 业务子包向 data 注册钩子与 AI 工具处理器（data.*Hooks），
	// 须保证被链接进程序，否则 OpenAI 直连模式下对应工具不会被注册。
	_ "go-stock/backend/data/eastmoney"
	_ "go-stock/backend/data/fund"
	_ "go-stock/backend/data/kline"
	_ "go-stock/backend/data/llm"
	markdownapi "go-stock/backend/data/markdown"
	_ "go-stock/backend/data/news"
	_ "go-stock/backend/data/signal"
	stockapi "go-stock/backend/data/stock"
	_ "go-stock/backend/data/tdx"
	_ "go-stock/backend/data/tools"
)

//go:embed frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var icon []byte

//go:embed build/app.ico
var icon2 []byte

//go:embed build/screenshot/alipay.jpg
var alipay []byte

//go:embed build/screenshot/wxpay.jpg
var wxpay []byte

//go:embed build/screenshot/wxgzh.jpg
var wxgzh []byte

// 股票基础数据 JSON 以预压缩 gzip 形式嵌入，减小二进制体积。
// 注意：修改 build/*.json 后必须重新生成对应的 .gz 文件再编译。
//
//go:embed build/stock_basic.json.gz
var stocksBinGz []byte

//go:embed build/stock_base_info_hk.json.gz
var stocksBinHKGz []byte

//go:embed build/stock_base_info_us.json.gz
var stocksBinUSGz []byte

//go:embed docs/go-stock使用手册.md
var userManual []byte

//go:generate cp -R ./data ./build/bin

var Version string
var VersionCommit string
var OFFICIAL_STATEMENT string
var BuildKey string

// mustGunzip 解码预压缩的嵌入数据（进程启动时解压一次）
func mustGunzip(b []byte) []byte {
	r, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		panic(err)
	}
	out, err := io.ReadAll(r)
	if err != nil {
		panic(err)
	}
	return out
}

var (
	stocksBin   = mustGunzip(stocksBinGz)
	stocksBinHK = mustGunzip(stocksBinHKGz)
	stocksBinUS = mustGunzip(stocksBinUSGz)
)

// ---- 前端资源 gzip 预压缩加载 ----
// frontend:build 产物经 scripts/gzip-dist.mjs 预压缩（index.html 必须保留原始文件，
// wails assetHandler 启动时校验其存在），其余文本资源仅嵌入 .gz。
// 未命中嵌入文件的请求在此尝试读取同名 .gz 并解压返回（带内存缓存）。
// 不使用 Content-Encoding 传输编码，规避 WebView2/WKWebView/WebKitGTK
// 自定义协议对 Content-Encoding 自动解压支持不一致的问题。

var gzAssetCache sync.Map

func gzipAssetHandler(w http.ResponseWriter, r *http.Request) {
	name := path.Clean("/" + r.URL.Path)
	if name == "/" || strings.HasSuffix(name, "/") {
		http.NotFound(w, r)
		return
	}
	name = strings.TrimPrefix(name, "/")
	if v, ok := gzAssetCache.Load(name); ok {
		writeGzAsset(w, name, v.([]byte))
		return
	}
	f, err := assets.Open("frontend/dist/" + name + ".gz")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer func() { _ = f.Close() }()
	zr, err := gzip.NewReader(f)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	data, err := io.ReadAll(zr)
	_ = zr.Close()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	gzAssetCache.Store(name, data)
	writeGzAsset(w, name, data)
}

func writeGzAsset(w http.ResponseWriter, name string, data []byte) {
	w.Header().Set("Content-Type", assetContentType(name))
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	_, _ = w.Write(data)
}

// assetContentType 自带常见类型映射：Windows 下 mime.TypeByExtension 会查注册表，
// 可能对 .js 等返回错误类型
func assetContentType(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".js", ".mjs":
		return "text/javascript"
	case ".css":
		return "text/css"
	case ".html":
		return "text/html"
	case ".svg":
		return "image/svg+xml"
	case ".json", ".map", ".webmanifest":
		return "application/json"
	case ".txt":
		return "text/plain"
	default:
		if t := mime.TypeByExtension(path.Ext(name)); t != "" {
			return t
		}
		return "application/octet-stream"
	}
}

func main() {
	// 尽早把 Go 运行时致命错误（任意 goroutine 的 panic、并发 map 读写、栈溢出等）
	// 的完整堆栈转储到 logs/crash.log，便于定位进程“静默消失”的根因。
	setupCrashOutput()
	// 记录退出信号（仅类 Unix；Windows GUI 程序不接收控制台信号）
	installSignalLogger()

	// 更新后「立即重启」场景：RestartApp 启动的新进程携带 -wait-parent=<旧进程PID>，
	// 此处等待旧进程完全退出（释放 Wails 单实例锁）后再继续启动，
	// 否则新进程会被 SingleInstanceLock 当作第二实例而直接退出，表现为"只关闭不重启"。
	// 旧进程退出前会做 WAL checkpoint 收尾（最长 20s），等待上限须大于该收尾时长
	if pid, ok := parentPIDFromArgs(); ok {
		waitForProcessExit(pid, 60*time.Second)
	}

	defer func() {
		if r := recover(); r != nil {
			log.SugaredLogger.Errorf("main panic: %v\nstack: %s", r, string(debug.Stack()))
			_ = log.SugaredLogger.Sync()
		}
		// wails.Run 返回即代表主流程结束：正常退出会走到这里；
		// 若进程消失却没有这条日志，则说明是崩溃或被外部结束。
		log.SugaredLogger.Infof("main 退出 pid=%d", os.Getpid())
		_ = log.SugaredLogger.Sync()
	}()

	// 数据目录不再依赖进程工作目录：macOS 双击 .app 启动时 cwd 为只读的 "/"
	checkDir(apppath.DataDir())
	machineid.Init(BuildKey)
	sponsor.SponsorDecryptKeyHex = BuildKey
	// 免费版形态（见 build_flags_extra.go）：跳过赞助码解析与有效期校验，VIP2 功能全开。
	sponsor.FreeEdition = FreeEdition
	markdownapi.SetAppIcon(icon)
	db.Init("")
	// 本地接口（REST + MCP）：把桌面端 AI 能调用的一整套工具（行情/K线/资金流/
	// 龙虎榜/选股/研报公告/宏观/AI 分析……）以 REST 与 MCP 两种形式开放给本机程序。
	// 工具源就是 agent 的静态工具快照，agent 新增工具后这里自动跟上；
	// 工具构造要读数据库里的 Key 配置，因此必须在 db.Init 之后注入。
	localapi.SetToolSource(agent.BuiltinToolsForBridge)
	// 启停与写权限可在「设置 → 本地接口」里管理，配置持久化到 local-api-config.json。
	// 只监听回环地址，启动失败只记日志，不影响桌面端主流程（设置页可重试开启）。
	if _, err := localapi.Start(Version); err != nil {
		log.SugaredLogger.Errorf("本地接口启动失败（不影响主程序，可在设置页重试）: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = localapi.Shutdown(ctx)
	}()
	// 情感分析词典同步预加载：domReady 的新闻拉取协程不等 AutoMigrate 完成就发起
	// 情感分析，若初始化仅异步执行，gse 会在空词典上 panic（发布版已实际崩溃）。
	// base.txt 词典毫秒级加载，db.Init 已同步建表，此处可安全执行；
	// 股票名称等 DB 补充由下方协程完成后再次幂等执行（重复 AddToken 为覆盖语义）。
	data.InitAnalyzeSentiment()
	go func() {
		AutoMigrate()
		data.InitAnalyzeSentiment()
	}()
	// 每笔持仓止盈止损监控守护协程（幂等；未开启开关时空转，10 秒一次仅读配置）
	// 定制版本（-tags custom）不含 OKX/合约功能，不启动该守护
	if !CustomBuild {
		futures.StartOKXTPSLMonitor()
		futures.StartBinanceTPSLMonitor()
	}

	//db.Dao.Model(&data.Group{}).Where("id = ?", 0).FirstOrCreate(&data.Group{
	//	Name: "默认分组",
	//	Sort: 0,
	//})

	log.SugaredLogger.Infof("starting... pid=%d ppid=%d startTime=%s", os.Getpid(), os.Getppid(), time.Now().Format("2006-01-02 15:04:05"))
	log.SugaredLogger.Infof("version: %s  commit: %s", Version, VersionCommit)
	//log.SugaredLogger.Infof("build key: %s", BuildKey)

	// Create an instance of the app structure
	app := NewApp()
	AppMenu := menu.NewMenu()
	if IsMacOS() {
		AppMenu.Append(menu.EditMenu())
	}
	//FileMenu := AppMenu.AddSubmenu("设置")
	//FileMenu.AddText("窗口全屏", keys.CmdOrCtrl("f"), func(callback *menu.CallbackData) {
	//	runtime.WindowFullscreen(app.ctx)
	//})
	//FileMenu.AddText("窗口还原", keys.Key("Esc"), func(callback *menu.CallbackData) {
	//	runtime.WindowUnfullscreen(app.ctx)
	//})
	//FileMenu.AddText("显示搜索框", keys.CmdOrCtrl("s"), func(callbackData *menu.CallbackData) {
	//	runtime.EventsEmit(app.ctx, "showSearch", 1)
	//})
	//FileMenu.AddText("隐藏搜索框", keys.CmdOrCtrl("d"), func(callbackData *menu.CallbackData) {
	//	runtime.EventsEmit(app.ctx, "showSearch", 0)
	//})
	//FileMenu.AddText("刷新数据", keys.CmdOrCtrl("r"), func(callbackData *menu.CallbackData) {
	//	//runtime.EventsEmit(app.ctx, "refresh", "setting-"+time.Now().Format("2006-01-02 15:04:05"))
	//	runtime.EventsEmit(app.ctx, "refreshFollowList", "refresh-"+time.Now().Format("2006-01-02 15:04:05"))
	//})
	//FileMenu.AddSeparator()

	//if goruntime.GOOS == "windows" {
	//	FileMenu.AddText("隐藏到托盘区", keys.CmdOrCtrl("z"), func(_ *menu.CallbackData) {
	//		runtime.WindowHide(app.ctx)
	//	})
	//}

	//FileMenu.AddText("退出", keys.CmdOrCtrl("q"), func(_ *menu.CallbackData) {
	//	runtime.Quit(app.ctx)
	//})
	log.SugaredLogger.Info("version: " + Version)
	log.SugaredLogger.Info("commit: " + VersionCommit)
	// 根据屏幕分辨率自适应窗口尺寸
	width, height, _, _, err := getScreenResolution()
	if err != nil {
		log.SugaredLogger.Error("get screen resolution error")
		// 获取失败时给一个合理的默认值
		width = 1412
		height = 834
	}

	config := data.GetSettingConfig()
	darkTheme := config.DarkTheme
	backgroundColour := &options.RGBA{R: 255, G: 255, B: 255, A: 1}
	if darkTheme {
		backgroundColour = &options.RGBA{R: 27, G: 38, B: 54, A: 1}
	}

	//frameless := getFrameless()

	// 计算默认窗口大小：优先使用上次保存的用户尺寸，否则自适应
	appWidth := config.WindowWidth
	appHeight := config.WindowHeight

	// 若用户尚未调整过窗口或记录为 0，则按屏幕比例给一个合适默认值
	if appWidth <= 0 || appHeight <= 0 {
		appWidth = width * 5 / 10
		appHeight = height * 5 / 10
	}
	log.SugaredLogger.Info("screen resolution: " + convertor.ToString(width) + "x" + convertor.ToString(height))
	log.SugaredLogger.Info("window size: " + convertor.ToString(appWidth) + "x" + convertor.ToString(appHeight))

	// Create application with options
	err = wails.Run(&options.App{
		Title: "go-stock：AI赋能股票分析✨ " + OFFICIAL_STATEMENT,
		// 默认窗口大小：自适应但保留明显边距
		Width:  appWidth,
		Height: appHeight,
		//MinWidth:  minWidth,
		//MinHeight: minHeight,
		// 限制最大尺寸不超过屏幕
		//MaxWidth:                 width,
		//MaxHeight:                height,
		DisableResize:            false,
		Fullscreen:               false,
		Frameless:                false,
		StartHidden:              false,
		EnableDefaultContextMenu: true,
		BackgroundColour:         backgroundColour,
		AssetServer: &assetserver.Options{
			Assets: assets,
			// 前端资源经 scripts/gzip-dist.mjs 预压缩嵌入（仅保留 index.html 原始文件），
			// 未命中嵌入文件的请求在此尝试读取同名 .gz 解压返回（见 gzipAssetHandler）
			Handler: http.HandlerFunc(gzipAssetHandler),
		},
		Menu:               AppMenu,
		Logger:             logger.NewFileLogger(filepath.Join(apppath.LogsDir(), "wails.log")),
		LogLevel:           logger.DEBUG,
		LogLevelProduction: logger.INFO,
		OnStartup:          app.startup,
		OnDomReady:         app.domReady,
		OnBeforeClose:      app.beforeClose,
		OnShutdown:         app.shutdown,
		WindowStartState:   options.Normal,
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "go-stock",
			OnSecondInstanceLaunch: func(secondInstanceData options.SecondInstanceData) {
				// 再次启动（已有实例藏在托盘区）时先把主窗口带到前台，再提示"程序已经在运行了"
				app.ShowFromTray()
				OnSecondInstanceLaunch(secondInstanceData)
			},
		},
		Bind: []interface{}{
			app,
			// 按业务领域绑定：各域服务生成独立命名空间（wailsjs/go/main/<Service>），
			// 前端可逐域迁移 import；保留 app 绑定使旧路径 window.go.main.App.* 继续可用。
			app.SystemService,
			app.StockService,
			app.MarketService,
			app.AgentService,
			app.TradeService,
			app.StrategyService,
			app.NotifyService,
			app.MonitorService,
			app.LocalAPIService,
		},
		// Windows platform specific options
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			DisableWindowIcon:    false,
			// DisableFramelessWindowDecorations: false,
			WebviewUserDataPath: "",
		},
		// Mac platform specific options
		Mac: &mac.Options{
			TitleBar: &mac.TitleBar{
				TitlebarAppearsTransparent: false,
				HideTitle:                  false,
				HideTitleBar:               false,
				FullSizeContent:            false,
				UseToolbar:                 true,
			},
			Appearance:           mac.NSAppearanceNameDarkAqua,
			WebviewIsTransparent: true,
			WindowIsTranslucent:  true,
			About: &mac.AboutInfo{
				Title:   "go-stock",
				Message: "go-stock：AI赋能股票分析✨ ",
				Icon:    icon,
			},
		},
	})

	if err != nil {
		log.SugaredLogger.Fatal(err)
	}

}

// parentPIDFromArgs 解析重启参数 -wait-parent=<pid>（由 RestartApp 在重启时注入）
func parentPIDFromArgs() (int, bool) {
	for _, arg := range os.Args[1:] {
		if pidStr, found := strings.CutPrefix(arg, "-wait-parent="); found {
			if pid, err := strconv.Atoi(pidStr); err == nil && pid > 0 {
				return pid, true
			}
		}
	}
	return 0, false
}

func updateMultipleModel() {
	oldSettings := &models.OldSettings{}
	db.Dao.Model(oldSettings).First(oldSettings)
	aiConfig := &data.AIConfig{}
	db.Dao.Model(aiConfig).First(aiConfig)
	if oldSettings.OpenAiEnable && oldSettings.OpenAiApiKey != "" && aiConfig.ID == 0 {
		aiConfig.Name = oldSettings.OpenAiModelName
		aiConfig.ApiKey = oldSettings.OpenAiApiKey
		aiConfig.BaseUrl = oldSettings.OpenAiBaseUrl
		aiConfig.ModelName = oldSettings.OpenAiModelName
		aiConfig.Temperature = oldSettings.OpenAiTemperature
		aiConfig.MaxTokens = oldSettings.OpenAiMaxTokens
		aiConfig.TimeOut = oldSettings.OpenAiApiTimeOut
		err := db.Dao.Model(aiConfig).Create(aiConfig).Error
		if err != nil {
			log.SugaredLogger.Error(err.Error())
		}
	}
}

func AutoMigrate() {
	db.Dao.AutoMigrate(&data.StockInfo{})
	db.Dao.AutoMigrate(&data.StockBasic{})
	db.Dao.AutoMigrate(&data.FollowedStock{})
	db.Dao.AutoMigrate(&data.IndexBasic{})
	db.Dao.AutoMigrate(&data.Settings{})
	db.Dao.AutoMigrate(&models.AIResponseResult{})
	db.Dao.AutoMigrate(&models.StockInfoHK{})
	db.Dao.AutoMigrate(&models.StockInfoUS{})
	db.Dao.AutoMigrate(&data.FollowedFund{})
	db.Dao.AutoMigrate(&data.FundBasic{})
	db.Dao.AutoMigrate(&models.PromptTemplate{})
	db.Dao.AutoMigrate(&data.Group{})
	db.Dao.AutoMigrate(&data.GroupStock{})
	db.Dao.AutoMigrate(&data.Concept{})
	db.Dao.AutoMigrate(&data.ConceptStock{})
	db.Dao.AutoMigrate(&models.Tags{})
	db.Dao.AutoMigrate(&models.Telegraph{})
	db.Dao.AutoMigrate(&models.TelegraphTags{})
	db.Dao.AutoMigrate(&models.LongTigerRankData{})
	db.Dao.AutoMigrate(&data.AIConfig{})
	db.Dao.AutoMigrate(&models.BKDict{})
	db.Dao.AutoMigrate(&models.WordAnalyze{})
	db.Dao.AutoMigrate(&models.SentimentResultAnalyze{})
	db.Dao.AutoMigrate(&models.AiRecommendStocks{})
	db.Dao.AutoMigrate(&models.AllStockInfo{})
	db.Dao.AutoMigrate(&models.CronTask{})
	db.Dao.AutoMigrate(&models.AiAssistantSession{})
	db.Dao.AutoMigrate(&models.GlobalStockIndex{})
	db.Dao.AutoMigrate(&data.TradingRecord{})
	db.Dao.AutoMigrate(&models.MCPServer{})
	db.Dao.AutoMigrate(&models.MCPServerTool{})
	db.Dao.AutoMigrate(&models.Skill{})
	db.Dao.AutoMigrate(&models.CustomStrategy{})
	db.Dao.AutoMigrate(&models.BKFundFlow{})
	db.Dao.AutoMigrate(&models.ConceptFundFlow{})
	db.Dao.AutoMigrate(&models.DailyOperationPlan{})
	db.Dao.AutoMigrate(&models.DailyReview{})
	db.Dao.AutoMigrate(&models.MorningStrategy{})
	db.Dao.AutoMigrate(&models.NewsAIInterpretation{})
	db.Dao.AutoMigrate(&models.NewsAIFollowUp{})
	// PromptBacktestTask / PromptBacktestPick 已由 db.Init() 内的 db.AutoMigrate() 同步迁移，
	// 此处不再重复注册。
	db.Dao.AutoMigrate(&models.SignalRecord{})

	//updateMultipleModel()

	// 初始化 global_stock_index_cache 定时任务
	initGlobalStockIndexCacheTask()
}

// initGlobalStockIndexCacheTask 检查并创建 global_stock_index_cache 定时任务
func initGlobalStockIndexCacheTask() {
	var count int64
	db.Dao.Model(&models.CronTask{}).Where("task_type = ?", "global_stock_index_cache").Count(&count)
	if count == 0 {
		task := &models.CronTask{
			Name:        "全球指数缓存",
			CronExpr:    "0 0/5 * * * *", // 每分钟执行一次
			TaskType:    "global_stock_index_cache",
			Target:      "",
			Params:      `{"crawlTimeOut": 30}`,
			Enable:      true,
			Status:      "active",
			Description: "自动缓存全球股票指数数据",
		}
		err := db.Dao.Create(task).Error
		if err != nil {
			log.SugaredLogger.Errorf("创建 global_stock_index_cache 定时任务失败：%v", err)
		} else {
			log.SugaredLogger.Info("创建 global_stock_index_cache 定时任务成功")
		}
	}

}

func initStockDataUS(ctx context.Context) {
	defer func() {
		go runtime.EventsEmit(ctx, "loadingMsg", "done")
	}()
	var v []models.StockInfoUS
	err := json.Unmarshal(stocksBinUS, &v)
	if err != nil {
		log.SugaredLogger.Error(err.Error())
		return
	}
	log.SugaredLogger.Infof("init stock data us %d", len(v))
	var total int64
	db.Dao.Model(&models.StockInfoUS{}).Count(&total)
	if total != int64(len(v)) {
		for _, item := range v {
			var count int64
			db.Dao.Model(&models.StockInfoUS{}).Where("code = ?", item.Code).Count(&count)
			if count > 0 {
				//log.SugaredLogger.Infof("stock data us %s exist", item.Code)
				continue
			}
			db.Dao.Model(&models.StockInfoUS{}).Create(&item)
		}
	}
}

func initStockDataHK(ctx context.Context) {
	defer func() {
		go runtime.EventsEmit(ctx, "loadingMsg", "done")
	}()
	var v []models.StockInfoHK
	err := json.Unmarshal(stocksBinHK, &v)
	if err != nil {
		log.SugaredLogger.Error(err.Error())
		return
	}
	log.SugaredLogger.Infof("init stock data hk %d", len(v))
	var total int64
	db.Dao.Model(&models.StockInfoHK{}).Count(&total)
	if total != int64(len(v)) {
		for _, item := range v {
			var count int64
			db.Dao.Model(&models.StockInfoHK{}).Where("code = ?", item.Code).Count(&count)
			if count > 0 {
				//log.SugaredLogger.Infof("stock data hk %s exist", item.Code)
				continue
			}
			db.Dao.Model(&models.StockInfoHK{}).Create(&item)
		}
	}

}

func updateBasicInfo() {
	config := data.GetSettingConfig()
	if config.UpdateBasicInfoOnStart {
		//更新基本信息
		go stockapi.NewStockDataApi().GetStockBaseInfo()
		go stockapi.NewStockDataApi().GetIndexBasic()
	}
}

func initStockData(ctx context.Context) {
	defer func() {
		go runtime.EventsEmit(ctx, "loadingMsg", "done")
	}()
	fields := "ts_code,symbol,name,area,industry,cnspell,market,list_date,act_name,act_ent_type,fullname,exchange,list_status,curr_type,enname,delist_date,is_hs"
	log.SugaredLogger.Info("init stock data")
	res := &data.TushareStockBasicResponse{}
	err := json.Unmarshal(stocksBin, res)
	if err != nil {
		log.SugaredLogger.Error(err.Error())
		return
	}

	for _, item := range res.Data.Items {
		stock := &data.StockBasic{}
		stockData := map[string]any{}
		for _, field := range strings.Split(fields, ",") {
			//logger.SugaredLogger.Infof("field: %s", field)
			idx := slice.IndexOf(res.Data.Fields, field)
			if idx == -1 {
				continue
			}
			stockData[field] = item[idx]
		}
		jsonData, _ := json.Marshal(stockData)
		err := json.Unmarshal(jsonData, stock)
		if err != nil {
			continue
		}
		stock.ID = 0
		var count int64
		db.Dao.Model(&data.StockBasic{}).Where("ts_code = ?", stock.TsCode).Count(&count)
		if count > 0 {
			continue
		} else {
			db.Dao.Create(stock)
		}

		//db.Dao.Model(&data.StockBasic{}).FirstOrCreate(stock, &data.StockBasic{TsCode: stock.TsCode}).Where("ts_code = ?", stock.TsCode).Updates(stock)
	}

	//for _, item := range res.Data.Items {
	//	stock := &data.StockBasic{}
	//	stock.Exchange = convertor.ToString(item[0])
	//	stock.IsHs = convertor.ToString(item[1])
	//	stock.Name = convertor.ToString(item[2])
	//	stock.Industry = convertor.ToString(item[3])
	//	stock.ListStatus = convertor.ToString(item[4])
	//	stock.ActName = convertor.ToString(item[5])
	//	stock.ID = uint(item[6].(float64))
	//	stock.CurrType = convertor.ToString(item[7])
	//	stock.Area = convertor.ToString(item[8])
	//	stock.ListDate = convertor.ToString(item[9])
	//	stock.DelistDate = convertor.ToString(item[10])
	//	stock.ActEntType = convertor.ToString(item[11])
	//	stock.TsCode = convertor.ToString(item[12])
	//	stock.Symbol = convertor.ToString(item[13])
	//	stock.Cnspell = convertor.ToString(item[14])
	//	stock.Fullname = convertor.ToString(item[20])
	//	stock.Ename = convertor.ToString(item[21])
	//
	//	var count int64
	//	db.Dao.Model(&data.StockBasic{}).Where("ts_code = ?", stock.TsCode).Count(&count)
	//	if count > 0 {
	//		continue
	//	} else {
	//		db.Dao.Create(stock)
	//	}
	//}
}

func checkDir(dir string) {
	if err := os.MkdirAll(dir, os.ModePerm); err != nil {
		log.SugaredLogger.Errorf("create dir %s failed: %v", dir, err)
	}
	if BuildKey == "" {
		// 构建密钥缺失时回退内置密钥，此时赞助码校验必然失败。
		// 这里显式告警，避免发布出一个赞助码不可用的包。
		BuildKey = sponsor.DefaultSponsorAESKeyHex
		log.SugaredLogger.Warnf("BuildKey 未注入，已回退到内置密钥，赞助码校验将失败；" +
			"正式发布请使用 -ldflags \"-X main.BuildKey=...\" 构建")
	}
}

// crashOutputFile 持有崩溃转储文件句柄，避免被 GC 回收后关闭（运行时不会重新打开它）。
var crashOutputFile *os.File

// setupCrashOutput 把 Go 运行时致命错误的完整堆栈转储写入 logs/crash.log。
// 覆盖场景：任意 goroutine 中未捕获的 panic、并发 map 读写、栈溢出、fatal error 等。
// 这类错误默认只写 stderr，GUI 程序无控制台时表现为“进程静默消失”。
func setupCrashOutput() {
	dir := apppath.LogsDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, "crash.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	crashOutputFile = f
	_ = debug.SetCrashOutput(f, debug.CrashOptions{})
}

// installSignalLogger 在收到退出信号时记录一条日志，便于区分“信号终止”与“崩溃”。
// 仅类 Unix 生效：Windows GUI 程序不接收控制台信号，重发信号的语义也不一致。
func installSignalLogger() {
	if goruntime.GOOS == "windows" {
		return
	}
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	go func() {
		sig := <-ch
		log.SugaredLogger.Errorf("收到退出信号 %v，进程即将退出 pid=%d", sig, os.Getpid())
		_ = log.SugaredLogger.Sync()
		// 恢复默认处理并重新触发，保留原有退出行为
		signal.Stop(ch)
		if p, err := os.FindProcess(os.Getpid()); err == nil {
			_ = p.Signal(sig)
		}
		os.Exit(0)
	}()
}

// PanicHandler 捕获 panic 的包装函数
func PanicHandler() {
	if r := recover(); r != nil {
		fmt.Printf("Recovered from panic: %v\n", r)
		debug.PrintStack()
	}
}
