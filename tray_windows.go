//go:build windows
// +build windows

package main

import (
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	goruntime "runtime"
	"sync"
	"syscall"
	"unsafe"

	"go-stock/backend/logger"

	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// 系统托盘实现参考 Wails v3 的 Windows 托盘方案（pkg/application/systemtray_windows.go）：
// 独立消息窗口 + Shell_NotifyIcon(NOTIFYICON_VERSION_4) + 原生 Win32 弹出菜单。
// 相比 getlantern/systray，消息窗口与菜单由托盘自身线程创建和泵送消息，
// 右键菜单通过 SetForegroundWindow + TrackPopupMenuEx + PostMessage(WM_NULL) 弹出，
// 避免隐藏到托盘后菜单无法弹出的问题。

const (
	trayWindowClass = "GoStockTrayWindow"

	trayWmUser           = 0x0400
	trayWmTrayMessage    = trayWmUser + 1
	trayWmContextMenu    = 0x007B
	trayWmCommand        = 0x0111
	trayWmClose          = 0x0010
	trayWmDestroy        = 0x0002
	trayWmNull           = 0x0000
	trayWmMouseLButtonUp = 0x0202
	trayWmLButtonDblClk  = 0x0203
	trayWmRButtonUp      = 0x0205
	trayWmRButtonDblClk  = 0x0206
	trayNinSelect        = trayWmUser + 0
	trayNinKeySelect     = trayWmUser + 1

	trayNimAdd        = 0x00000000
	trayNimModify     = 0x00000001
	trayNimDelete     = 0x00000002
	trayNimSetVersion = 0x00000004

	trayNifMessage = 0x00000001
	trayNifIcon    = 0x00000002
	trayNifTip     = 0x00000004
	trayNifShowTip = 0x00000080

	trayNotifyIconVersion4 = 4

	trayTpmLeftAlign   = 0x0000
	trayTpmRightAlign  = 0x0008
	trayTpmBottomAlign = 0x0020

	trayMfString    = 0x0000
	trayMfSeparator = 0x0800

	trayMenuIDShow = 1
	trayMenuIDQuit = 2

	trayImageIcon      = 1
	trayLrLoadFromFile = 0x00000010
	trayLrDefaultSize  = 0x00000040

	trayMonitorDefaultToNearest = 2
)

var (
	trayUser32   = syscall.NewLazyDLL("user32.dll")
	trayShell32  = syscall.NewLazyDLL("shell32.dll")
	trayKernel32 = syscall.NewLazyDLL("kernel32.dll")

	trayProcRegisterClassEx        = trayUser32.NewProc("RegisterClassExW")
	trayProcCreateWindowEx         = trayUser32.NewProc("CreateWindowExW")
	trayProcDefWindowProc          = trayUser32.NewProc("DefWindowProcW")
	trayProcDestroyWindow          = trayUser32.NewProc("DestroyWindow")
	trayProcPostMessage            = trayUser32.NewProc("PostMessageW")
	trayProcPostQuitMessage        = trayUser32.NewProc("PostQuitMessage")
	trayProcGetMessage             = trayUser32.NewProc("GetMessageW")
	trayProcTranslateMessage       = trayUser32.NewProc("TranslateMessage")
	trayProcDispatchMessage        = trayUser32.NewProc("DispatchMessageW")
	trayProcRegisterWindowMessage  = trayUser32.NewProc("RegisterWindowMessageW")
	trayProcCreatePopupMenu        = trayUser32.NewProc("CreatePopupMenu")
	trayProcAppendMenu             = trayUser32.NewProc("AppendMenuW")
	trayProcTrackPopupMenuEx       = trayUser32.NewProc("TrackPopupMenuEx")
	trayProcDestroyMenu            = trayUser32.NewProc("DestroyMenu")
	trayProcSetForegroundWindow    = trayUser32.NewProc("SetForegroundWindow")
	trayProcGetCursorPos           = trayUser32.NewProc("GetCursorPos")
	trayProcMonitorFromWindow      = trayUser32.NewProc("MonitorFromWindow")
	trayProcGetMonitorInfo         = trayUser32.NewProc("GetMonitorInfoW")
	trayProcLoadImage              = trayUser32.NewProc("LoadImageW")
	trayProcDestroyIcon            = trayUser32.NewProc("DestroyIcon")
	trayProcShellNotifyIcon        = trayShell32.NewProc("Shell_NotifyIconW")
	trayProcShellNotifyIconGetRect = trayShell32.NewProc("Shell_NotifyIconGetRect")
	trayProcGetModuleHandle        = trayKernel32.NewProc("GetModuleHandleW")
)

type trayGuid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

type trayRect struct {
	Left, Top, Right, Bottom int32
}

type trayPoint struct {
	X, Y int32
}

type trayMonitorInfo struct {
	CbSize    uint32
	RcMonitor trayRect
	RcWork    trayRect
	DwFlags   uint32
}

type trayWndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

// trayNotifyIconData 对应 Win32 NOTIFYICONDATAW
type trayNotifyIconData struct {
	CbSize           uint32
	HWnd             uintptr
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            uintptr
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         trayGuid
	HBalloonIcon     uintptr
}

// trayNotifyIconIdentifier 对应 Win32 NOTIFYICONIDENTIFIER
type trayNotifyIconIdentifier struct {
	CbSize   uint32
	HWnd     uintptr
	UID      uint32
	GuidItem trayGuid
}

type trayMsg struct {
	HWnd     uintptr
	Message  uint32
	WParam   uintptr
	LParam   uintptr
	Time     uint32
	Pt       trayPoint
	LPrivate uint32
}

type windowsTray struct {
	app  *App
	hwnd uintptr
	uid  uint32

	mu      sync.Mutex
	hicon   uintptr
	menu    uintptr
	tooltip string

	taskbarCreatedMsg uint32
}

var (
	trayStateMu sync.RWMutex
	appTray     *windowsTray
)

// InitSystray 初始化 Windows 系统托盘（消息窗口与消息循环独占一个锁定线程）。
func InitSystray(a *App) {
	go func() {
		defer PanicHandler()
		goruntime.LockOSThread()
		defer goruntime.UnlockOSThread()

		t := &windowsTray{
			app:     a,
			uid:     1,
			tooltip: "go-stock：AI赋能股票分析",
		}
		if err := t.createWindow(); err != nil {
			logger.SugaredLogger.Warnf("初始化系统托盘失败: %v", err)
			return
		}

		trayStateMu.Lock()
		appTray = t
		trayStateMu.Unlock()

		t.createMenu()
		if err := t.addIcon(); err != nil {
			logger.SugaredLogger.Warnf("添加系统托盘图标失败: %v", err)
		}

		t.messageLoop()
	}()
}

// UpdateSystrayTooltip 更新托盘图标悬浮提示
func UpdateSystrayTooltip(text string) {
	trayStateMu.RLock()
	t := appTray
	trayStateMu.RUnlock()
	if t == nil {
		return
	}
	t.setTooltip(text)
}

func (t *windowsTray) createWindow() error {
	hInstance, _, _ := trayProcGetModuleHandle.Call(0)
	if hInstance == 0 {
		return errors.New("GetModuleHandle 失败")
	}

	className, err := syscall.UTF16PtrFromString(trayWindowClass)
	if err != nil {
		return err
	}

	wc := trayWndClassEx{
		Size:      uint32(unsafe.Sizeof(trayWndClassEx{})),
		WndProc:   syscall.NewCallback(trayWndProc),
		Instance:  hInstance,
		ClassName: className,
	}
	if ret, _, lastErr := trayProcRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc))); ret == 0 {
		const errClassAlreadyExists = 1410
		if errno, ok := lastErr.(syscall.Errno); !ok || uintptr(errno) != errClassAlreadyExists {
			return fmt.Errorf("RegisterClassEx 失败: %v", lastErr)
		}
	}

	// 使用隐藏的顶层窗口（而非 message-only），以便接收 Explorer 重启时的 TaskbarCreated 广播
	hwnd, _, lastErr := trayProcCreateWindowEx.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		0,
		0,
		0, 0, 0, 0,
		0,
		0,
		hInstance,
		0,
	)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowEx 失败: %v", lastErr)
	}
	t.hwnd = hwnd

	taskbarCreated, _ := syscall.UTF16PtrFromString("TaskbarCreated")
	if r, _, _ := trayProcRegisterWindowMessage.Call(uintptr(unsafe.Pointer(taskbarCreated))); r != 0 {
		t.taskbarCreatedMsg = uint32(r)
	}
	return nil
}

func (t *windowsTray) createMenu() {
	hmenu, _, _ := trayProcCreatePopupMenu.Call()
	if hmenu == 0 {
		return
	}
	showText, _ := syscall.UTF16PtrFromString("显示窗口")
	quitText, _ := syscall.UTF16PtrFromString("退出")
	trayProcAppendMenu.Call(hmenu, trayMfString, trayMenuIDShow, uintptr(unsafe.Pointer(showText)))
	trayProcAppendMenu.Call(hmenu, trayMfSeparator, 0, 0)
	trayProcAppendMenu.Call(hmenu, trayMfString, trayMenuIDQuit, uintptr(unsafe.Pointer(quitText)))

	t.mu.Lock()
	t.menu = hmenu
	t.mu.Unlock()
}

func (t *windowsTray) destroyMenu() {
	t.mu.Lock()
	menu := t.menu
	t.menu = 0
	t.mu.Unlock()
	if menu != 0 {
		trayProcDestroyMenu.Call(menu)
	}
}

func (t *windowsTray) newNotifyIconData() trayNotifyIconData {
	nid := trayNotifyIconData{
		HWnd: t.hwnd,
		UID:  t.uid,
	}
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	return nid
}

func (t *windowsTray) addIcon() error {
	icon, err := trayLoadIcon(icon2)
	if err != nil {
		return err
	}

	t.mu.Lock()
	oldIcon := t.hicon
	t.hicon = icon
	tt := t.tooltip
	t.mu.Unlock()
	if oldIcon != 0 {
		trayProcDestroyIcon.Call(oldIcon)
	}

	nid := t.newNotifyIconData()
	nid.UFlags = trayNifMessage | trayNifIcon | trayNifTip | trayNifShowTip
	nid.UCallbackMessage = trayWmTrayMessage
	nid.HIcon = icon
	trayCopyTip(&nid, tt)

	if !trayShellNotifyIcon(trayNimAdd, &nid) {
		return fmt.Errorf("Shell_NotifyIcon(NIM_ADD) 失败: %v", syscall.GetLastError())
	}

	ver := t.newNotifyIconData()
	ver.UVersion = trayNotifyIconVersion4
	if !trayShellNotifyIcon(trayNimSetVersion, &ver) {
		logger.SugaredLogger.Warnf("Shell_NotifyIcon(NIM_SETVERSION) 失败: %v", syscall.GetLastError())
	}
	return nil
}

func (t *windowsTray) removeIcon() {
	if t.hwnd == 0 {
		return
	}
	nid := t.newNotifyIconData()
	trayShellNotifyIcon(trayNimDelete, &nid)
}

func (t *windowsTray) setTooltip(text string) {
	t.mu.Lock()
	t.tooltip = text
	icon := t.hicon
	t.mu.Unlock()
	if t.hwnd == 0 || icon == 0 {
		return
	}
	nid := t.newNotifyIconData()
	nid.UFlags = trayNifTip | trayNifShowTip
	trayCopyTip(&nid, text)
	trayShellNotifyIcon(trayNimModify, &nid)
}

func (t *windowsTray) showMainWindow() {
	if t.app == nil || t.app.ctx == nil {
		return
	}
	ctx := t.app.ctx
	go func() {
		wailsRuntime.WindowShow(ctx)
		wailsRuntime.WindowUnminimise(ctx)
		wailsRuntime.WindowShow(ctx)
	}()
}

func (t *windowsTray) openMenu() {
	t.mu.Lock()
	menu := t.menu
	t.mu.Unlock()
	if t.hwnd == 0 || menu == 0 {
		return
	}

	x, y := t.menuAnchor()
	flags := uintptr(trayTpmLeftAlign | trayTpmBottomAlign)

	// 靠近屏幕右侧时改为右对齐，避免菜单超出工作区
	var mi trayMonitorInfo
	mi.CbSize = uint32(unsafe.Sizeof(mi))
	hmon, _, _ := trayProcMonitorFromWindow.Call(t.hwnd, trayMonitorDefaultToNearest)
	if hmon != 0 {
		if ok, _, _ := trayProcGetMonitorInfo.Call(hmon, uintptr(unsafe.Pointer(&mi))); ok != 0 {
			if x > int(mi.RcWork.Right)-200 {
				flags = uintptr(trayTpmRightAlign | trayTpmBottomAlign)
				x = int(mi.RcWork.Right) - 10
			}
		}
	}

	trayProcSetForegroundWindow.Call(t.hwnd)
	trayProcTrackPopupMenuEx.Call(menu, flags, uintptr(uint32(x)), uintptr(uint32(y)), t.hwnd, 0)
	// 与 Wails v3 一致：菜单关闭后投递空消息，确保菜单正确收起
	trayProcPostMessage.Call(t.hwnd, trayWmNull, 0, 0)
}

// menuAnchor 返回托盘图标位置，优先使用 Shell_NotifyIconGetRect，失败时回退到鼠标位置
func (t *windowsTray) menuAnchor() (int, int) {
	identifier := trayNotifyIconIdentifier{
		HWnd: t.hwnd,
		UID:  t.uid,
	}
	identifier.CbSize = uint32(unsafe.Sizeof(identifier))
	var r trayRect
	hr, _, _ := trayProcShellNotifyIconGetRect.Call(uintptr(unsafe.Pointer(&identifier)), uintptr(unsafe.Pointer(&r)))
	if hr == 0 {
		return int(r.Left), int(r.Top)
	}

	var pt trayPoint
	if ok, _, _ := trayProcGetCursorPos.Call(uintptr(unsafe.Pointer(&pt))); ok != 0 {
		return int(pt.X), int(pt.Y)
	}
	return 0, 0
}

func (t *windowsTray) quit() {
	t.removeIcon()
	if t.hwnd != 0 {
		trayProcPostMessage.Call(t.hwnd, trayWmClose, 0, 0)
	}
	if t.app != nil && t.app.ctx != nil {
		wailsRuntime.Quit(t.app.ctx)
	} else {
		os.Exit(0)
	}
}

func (t *windowsTray) messageLoop() {
	var msg trayMsg
	for {
		ret, _, _ := trayProcGetMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) == 0 || int32(ret) == -1 {
			return
		}
		trayProcTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		trayProcDispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func trayWndProc(hwnd uintptr, msg uint32, wparam, lparam uintptr) uintptr {
	trayStateMu.RLock()
	t := appTray
	trayStateMu.RUnlock()
	if t == nil || t.hwnd != hwnd {
		ret, _, _ := trayProcDefWindowProc.Call(hwnd, uintptr(msg), wparam, lparam)
		return ret
	}
	return t.wndProc(hwnd, msg, wparam, lparam)
}

func (t *windowsTray) wndProc(hwnd uintptr, msg uint32, wparam, lparam uintptr) uintptr {
	switch {
	case msg == trayWmTrayMessage:
		event := uint32(lparam & 0xFFFF)
		switch event {
		case trayWmMouseLButtonUp, trayWmLButtonDblClk, trayNinSelect, trayNinKeySelect:
			// 左键单击/双击托盘图标：直接恢复主窗口
			t.showMainWindow()
		case trayWmContextMenu, trayWmRButtonUp, trayWmRButtonDblClk:
			// 右键：弹出托盘菜单
			t.openMenu()
		}
		return 0
	case msg == trayWmCommand:
		switch int(wparam & 0xFFFF) {
		case trayMenuIDShow:
			t.showMainWindow()
		case trayMenuIDQuit:
			t.quit()
		}
		return 0
	case t.taskbarCreatedMsg != 0 && msg == t.taskbarCreatedMsg:
		// Explorer 重启后托盘图标会丢失，需要重新添加
		_ = t.addIcon()
		return 0
	case msg == trayWmClose:
		t.destroyMenu()
		trayProcDestroyWindow.Call(hwnd)
		return 0
	case msg == trayWmDestroy:
		t.mu.Lock()
		icon := t.hicon
		t.hicon = 0
		t.mu.Unlock()
		if icon != 0 {
			trayProcDestroyIcon.Call(icon)
		}
		trayProcPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := trayProcDefWindowProc.Call(hwnd, uintptr(msg), wparam, lparam)
	return ret
}

// trayLoadIcon 将 ICO 字节写入临时文件后通过 LoadImage 加载为图标句柄
func trayLoadIcon(data []byte) (uintptr, error) {
	if len(data) == 0 {
		return 0, errors.New("托盘图标数据为空")
	}
	sum := md5.Sum(data)
	iconPath := filepath.Join(os.TempDir(), "go_stock_tray_"+hex.EncodeToString(sum[:])+".ico")
	if _, err := os.Stat(iconPath); os.IsNotExist(err) {
		if err = os.WriteFile(iconPath, data, 0644); err != nil {
			return 0, err
		}
	}
	pathPtr, err := syscall.UTF16PtrFromString(iconPath)
	if err != nil {
		return 0, err
	}
	h, _, lastErr := trayProcLoadImage.Call(
		0,
		uintptr(unsafe.Pointer(pathPtr)),
		trayImageIcon,
		0,
		0,
		trayLrLoadFromFile|trayLrDefaultSize,
	)
	if h == 0 {
		return 0, fmt.Errorf("LoadImage 失败: %v", lastErr)
	}
	return h, nil
}

func trayCopyTip(nid *trayNotifyIconData, tip string) {
	units, err := syscall.UTF16FromString(tip)
	if err != nil {
		return
	}
	if len(units) > len(nid.SzTip) {
		units = units[:len(nid.SzTip)]
		units[len(units)-1] = 0
	}
	copy(nid.SzTip[:], units)
}

func trayShellNotifyIcon(cmd uintptr, nid *trayNotifyIconData) bool {
	ret, _, _ := trayProcShellNotifyIcon.Call(cmd, uintptr(unsafe.Pointer(nid)))
	return ret != 0
}
