//go:build windows
// +build windows

package main

import (
	"context"
	"fmt"
	"go-stock/backend/data"
	"go-stock/backend/db"
	"go-stock/backend/logger"
	"syscall"
	"time"
	"unsafe"

	"github.com/duke-git/lancet/v2/convertor"
	"github.com/duke-git/lancet/v2/strutil"
	"github.com/go-toast/toast"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const (
	monitorDefaultToPrimary = 1
	mdtEffectiveDpi         = 0
	logicalDpi              = 96
)

// startup is called at application startup
func (a *App) startup(ctx context.Context) {
	defer PanicHandler()

	data.ConfigureFromSettings(data.GetSettingConfig())

	runtime.EventsOn(ctx, "frontendError", func(optionalData ...interface{}) {
		logger.SugaredLogger.Errorf("Frontend error: %v\n", optionalData)
	})

	a.ctx = ctx

	InitSystray(a)

	// 设置全局 Wails 上下文，供 AI 工具修改分组/概念后向前端推送刷新事件
	data.SetAppCtx(ctx)

	a.InitCronTasks()

	preCacheTradingDays()

	// 后台预热向量库（一次性迁移 + 加载持久化库），不阻塞启动
	a.warmupVectorStore()

	runtime.EventsOn(ctx, "updateSettings", func(optionalData ...interface{}) {
		config := data.GetSettingConfig()
		if config.DarkTheme {
			runtime.WindowSetBackgroundColour(ctx, 27, 38, 54, 1)
			runtime.WindowSetDarkTheme(ctx)
		} else {
			runtime.WindowSetBackgroundColour(ctx, 255, 255, 255, 1)
			runtime.WindowSetLightTheme(ctx)
		}
		runtime.WindowReloadApp(ctx)
	})
}

// bringMainWindowToFront 前端就绪后主动把主窗口显示到前台兜底。
// Windows 会把进程首次 ShowWindow 按启动方传入的 STARTUPINFO.wShowWindow 处理：
// 若进程以隐藏方式启动（旧版重启的 HideWindow、计划任务/脚本隐藏启动等），
// Wails 自身的首次 ShowWindow 会被替换为 SW_HIDE，表现为只有托盘图标、需点击托盘才显示。
// 再次调用 WindowShow（Wails 内部执行 ShowWindow + SetForegroundWindow + SetFocus）确保可见并置前。
func bringMainWindowToFront(ctx context.Context) {
	if ctx == nil {
		return
	}
	runtime.WindowShow(ctx)
	runtime.WindowUnminimise(ctx)
	runtime.WindowShow(ctx)
}

func OnSecondInstanceLaunch(secondInstanceData options.SecondInstanceData) {
	notification := toast.Notification{
		AppID:    "go-stock",
		Title:    "go-stock",
		Message:  "程序已经在运行了",
		Icon:     "",
		Duration: "short",
		Audio:    toast.Default,
	}
	err := notification.Push()
	if err != nil {
		logger.SugaredLogger.Error(err)
	}
	time.Sleep(time.Second * 3)
}

func MonitorStockPrices(a *App) {
	// 检查是否至少有一个市场开市
	isAStockOpen := isTradingTime(time.Now())
	isHKStockOpen := IsHKTradingTime(time.Now())
	isUSStockOpen := IsUSTradingTime(time.Now())

	// 如果所有市场都不在交易时间，则提前返回
	if !isAStockOpen && !isHKStockOpen && !isUSStockOpen {
		//logger.SugaredLogger.Debugf("当前所有市场均未开市，跳过价格监控")
		return
	}

	//logger.SugaredLogger.Debugf("市场状态 - A股: %v, 港股: %v, 美股: %v", isAStockOpen, isHKStockOpen, isUSStockOpen)

	dest := &[]data.FollowedStock{}
	db.Dao.Model(&data.FollowedStock{}).Find(dest)
	total := float64(0)
	//for _, follow := range *dest {
	//	stockData := getStockInfo(follow)
	//	total += stockData.ProfitAmountToday
	//	price, _ := convertor.ToFloat(stockData.Price)
	//	if stockData.PrePrice != price {
	//		go runtime.EventsEmit(a.ctx, "stock_price", stockData)
	//	}
	//}

	stockInfos := GetStockInfos(*dest...)
	for _, stockInfo := range *stockInfos {
		if strutil.HasPrefixAny(stockInfo.Code, []string{"SZ", "SH", "sh", "sz"}) && (!isTradingTime(time.Now())) {
			continue
		}
		if strutil.HasPrefixAny(stockInfo.Code, []string{"hk", "HK"}) && (!IsHKTradingTime(time.Now())) {
			continue
		}
		if strutil.HasPrefixAny(stockInfo.Code, []string{"us", "US", "gb_"}) && (!IsUSTradingTime(time.Now())) {
			continue
		}

		total += stockInfo.ProfitAmountToday
		price, _ := convertor.ToFloat(stockInfo.Price)

		if stockInfo.PrePrice != price {
			//logger.SugaredLogger.Infof("-----------sz------------股票代码: %s, 股票名称: %s, 股票价格: %s,盘前盘后:%s", stockInfo.Code, stockInfo.Name, stockInfo.Price, stockInfo.BA)
			go runtime.EventsEmit(a.ctx, "stock_price", stockInfo)
		}

	}
	//if total != 0 {
	//	title := "go-stock " + time.Now().Format(time.DateTime) + fmt.Sprintf("  %.2f¥", total)
	//	go func() {
	//		defer PanicHandler()
	//		systray.SetTooltip(title)
	//	}()
	//}

	go runtime.EventsEmit(a.ctx, "realtime_profit", fmt.Sprintf("  %.2f", total))

	if total != 0 {
		title := "go-stock " + time.Now().Format(time.DateTime) + fmt.Sprintf("  %.2f¥", total)
		go func() {
			defer PanicHandler()
			UpdateSystrayTooltip(title)
		}()
	}
}

// beforeClose is called when the application is about to quit,
// either by clicking the window close button or calling runtime.Quit.
// Returning true will cause the application to continue, false will continue shutdown as normal.
func (a *App) beforeClose(ctx context.Context) (prevent bool) {
	defer PanicHandler()

	if a.ctx != nil {
		w, h := runtime.WindowGetSize(ctx)
		if w > 0 && h > 0 {
			cfg := data.GetSettingConfig()
			cfg.WindowWidth = w
			cfg.WindowHeight = h
			data.UpdateConfig(cfg)
		}

		dialog, err := runtime.MessageDialog(ctx, runtime.MessageDialogOptions{
			Type:         runtime.QuestionDialog,
			Title:        "go-stock",
			Message:      "确定关闭吗？",
			Buttons:      []string{"确定", "取消"},
			Icon:         icon2,
			CancelButton: "取消",
		})
		if err != nil {
			return true
		}
		logger.SugaredLogger.Debugf("dialog:%s", dialog)
		if dialog == "确定" || dialog == "Yes" {
			if a.cron != nil {
				a.cron.Stop()
			}
			return false
		}
		return true
	}
	return false
}

func getFrameless() bool {
	return true
}

// getScreenResolution 返回主屏逻辑尺寸（考虑 Windows DPI 缩放），用于自适应窗口大小。
// 返回：width, height, minWidth, minHeight。
func getScreenResolution() (int, int, int, int, error) {
	user32 := syscall.NewLazyDLL("user32.dll")
	monitorFromPoint := user32.NewProc("MonitorFromPoint")
	getMonitorInfo := user32.NewProc("GetMonitorInfoW")

	// 主屏原点
	pt := struct{ x, y int32 }{0, 0}
	hm, _, _ := monitorFromPoint.Call(uintptr(unsafe.Pointer(&pt)), monitorDefaultToPrimary)
	if hm == 0 {
		return getScreenResolutionFallback()
	}

	// MONITORINFO: cbSize, rcMonitor(RECT), rcWork(RECT), dwFlags
	// RECT: left, top, right, bottom (4 * int32)
	const miSize = 40
	mi := make([]byte, miSize)
	*(*uint32)(unsafe.Pointer(&mi[0])) = miSize
	ret, _, _ := getMonitorInfo.Call(hm, uintptr(unsafe.Pointer(&mi[0])))
	if ret == 0 {
		return getScreenResolutionFallback()
	}
	// rcMonitor: left, top, right, bottom (offset 4)
	left := *(*int32)(unsafe.Pointer(&mi[4]))
	top := *(*int32)(unsafe.Pointer(&mi[8]))
	right := *(*int32)(unsafe.Pointer(&mi[12]))
	bottom := *(*int32)(unsafe.Pointer(&mi[16]))
	physW := int(right - left)
	physH := int(bottom - top)
	if physW <= 0 || physH <= 0 {
		return getScreenResolutionFallback()
	}

	// 主屏 DPI（考虑缩放）
	shcore := syscall.NewLazyDLL("Shcore.dll")
	getDpiForMonitor := shcore.NewProc("GetDpiForMonitor")
	var dpiX, dpiY uintptr
	hr, _, _ := getDpiForMonitor.Call(hm, mdtEffectiveDpi, uintptr(unsafe.Pointer(&dpiX)), uintptr(unsafe.Pointer(&dpiY)))
	if hr != 0 || dpiX == 0 || dpiY == 0 {
		return getScreenResolutionFallback()
	}
	// 逻辑尺寸 = 物理尺寸 * 96 / DPI
	w := physW * logicalDpi / int(dpiX)
	h := physH * logicalDpi / int(dpiY)
	if w <= 0 || h <= 0 {
		return getScreenResolutionFallback()
	}
	minW := w * 2 / 5
	minH := h * 2 / 5
	return w, h, minW, minH, nil
}

// getScreenResolutionFallback 在 DPI 查询失败时使用 GetSystemMetrics 的回退逻辑（可能与缩放不一致）
func getScreenResolutionFallback() (int, int, int, int, error) {
	user32 := syscall.NewLazyDLL("user32.dll")
	getSystemMetrics := user32.NewProc("GetSystemMetrics")
	screenWidth, _, _ := getSystemMetrics.Call(0)  // SM_CXSCREEN
	screenHeight, _, _ := getSystemMetrics.Call(1) // SM_CYSCREEN
	if screenWidth == 0 || screenHeight == 0 {
		return 1000, 800, 900, 600, fmt.Errorf("getSystemMetrics failed")
	}
	w := int(screenWidth)
	h := int(screenHeight)
	minW := w * 2 / 5
	minH := h * 2 / 5
	return w, h, minW, minH, nil
}
