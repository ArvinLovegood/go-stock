//go:build windows
// +build windows

package main

import (
	"errors"
	"os"
	"os/exec"
	"time"
	"unsafe"

	"go-stock/backend/logger"

	"golang.org/x/sys/windows"
)

// ApplyMacUpdate 仅 macOS 实现（.app bundle 整体替换），其他平台为编译占位
func ApplyMacUpdate(zipPath string) error {
	return errors.New("unsupported platform")
}

func IsRunningAsAdmin() bool {
	var sid *windows.SID
	err := windows.AllocateAndInitializeSid(
		&windows.SECURITY_NT_AUTHORITY,
		2,
		windows.SECURITY_BUILTIN_DOMAIN_RID,
		windows.DOMAIN_ALIAS_RID_ADMINS,
		0, 0, 0, 0, 0, 0,
		&sid,
	)
	if err != nil {
		logger.SugaredLogger.Errorf("AllocateAndInitializeSid error: %s", err.Error())
		return false
	}
	defer windows.FreeSid(sid)

	token := windows.Token(0)
	h, err := windows.GetCurrentProcess()
	if err != nil {
		return false
	}
	err = windows.OpenProcessToken(h, windows.TOKEN_QUERY, &token)
	if err != nil {
		return false
	}
	defer token.Close()

	member, err := token.IsMember(sid)
	if err != nil {
		return false
	}
	return member
}

func waitForProcessExit(pid int, timeout time.Duration) {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		// 进程已退出或无法打开，无需等待
		return
	}
	defer windows.CloseHandle(h)
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		status, err := windows.WaitForSingleObject(h, 2000)
		if err != nil || status == windows.WAIT_OBJECT_0 {
			return
		}
	}
}

// restartAsAdmin 以管理员权限重启应用（ShellExecuteW runas），
// 供 SystemService.RestartAsAdmin 在 Windows 平台委托调用
func restartAsAdmin() error {
	exePath, err := os.Executable()
	if err != nil {
		return err
	}

	shell32 := windows.NewLazyDLL("shell32.dll")
	shellExecuteW := shell32.NewProc("ShellExecuteW")

	verb, _ := windows.UTF16PtrFromString("runas")
	file, _ := windows.UTF16PtrFromString(exePath)
	params, _ := windows.UTF16PtrFromString("")
	directory, _ := windows.UTF16PtrFromString("")

	shellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(file)),
		uintptr(unsafe.Pointer(params)),
		uintptr(unsafe.Pointer(directory)),
		1,
	)

	os.Exit(0)
	return nil
}

// hideRestartConsole 隐藏重启子进程的控制台窗口（GUI 程序重启时避免闪烁）。
// 不能用 SysProcAttr.HideWindow：它会给子进程传入 STARTF_USESHOWWINDOW + SW_HIDE，
// Windows 会把子进程首次 ShowWindow 按 SW_HIDE 处理，导致重启后主窗口不显示、只剩托盘图标。
// CREATE_NO_WINDOW 只阻止控制台子系统创建控制台窗口，不影响 GUI 主窗口显示。
func hideRestartConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &windows.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
}
