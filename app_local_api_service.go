package main

import (
	"go-stock/backend/localapi"
)

// LocalAPIService 本地接口域：设置页展示与管理对外提供的 REST + MCP 接口。
//
// 与其它 service 一致，只做参数收口与转发，状态与生命周期由 backend/localapi 的
// 包级管理器持有，这样定时任务、设置页与启动流程看到的是同一份状态。
type LocalAPIService struct {
	app *App
}

// GetLocalAPIStatus 返回本地接口的完整状态：是否运行、地址、token、工具清单与权限。
func (s *LocalAPIService) GetLocalAPIStatus() localapi.Status {
	return localapi.CurrentStatus()
}

// SetLocalAPIEnabled 启停本地接口。配置会持久化到 local-api-config.json，重启后保持。
func (s *LocalAPIService) SetLocalAPIEnabled(enable bool) error {
	return localapi.SetEnabled(enable)
}

// SetLocalAPIWriteEnabled 切换写权限（提示词模板与技能的增删改），运行期立即生效。
func (s *LocalAPIService) SetLocalAPIWriteEnabled(enable bool) error {
	return localapi.SetWriteEnabled(enable)
}

// SetLocalAPIDomains 设置被关闭的业务域（opt-out：传空列表即全部启用）。
// 运行期立即生效，REST 与 MCP 的工具表同时收缩或恢复。
func (s *LocalAPIService) SetLocalAPIDomains(disabled []string) error {
	return localapi.SetDisabledDomains(disabled)
}

// RegenerateLocalAPIToken 重置访问 token，旧 token 立即失效，已接入的客户端需重新配置。
func (s *LocalAPIService) RegenerateLocalAPIToken() (string, error) {
	return localapi.RegenerateToken()
}
