//go:build !windows
// +build !windows

package main

import (
	"context"
	"os/exec"
)

// restartAsAdmin 非 Windows 平台占位实现（与 update_helper_linux.go / update_helper_darwin.go
// 中 (a *App) RestartAsAdmin 行为一致：不支持 UAC 提权重启）
func restartAsAdmin() error {
	return nil
}

// hideRestartConsole 非 Windows 平台无控制台窗口问题，占位实现
func hideRestartConsole(cmd *exec.Cmd) {}

// bringMainWindowToFront 非 Windows 平台无 STARTUPINFO 隐藏启动问题，占位实现
func bringMainWindowToFront(ctx context.Context) {}
