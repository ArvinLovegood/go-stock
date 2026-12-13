package main

import (
	"context"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	llmapi "go-stock/backend/data/llm"
	"go-stock/backend/logger"
	"go-stock/backend/models"
	"time"
)

// MCP 服务器管理与工具查询（从 app_agent_service.go 拆分，同包同名方法，函数体逐字保留）

func (s *AgentService) CreateMCPServer(server *models.MCPServer) string {
	err := llmapi.NewMCPServerApi().Create(server)
	if err != nil {
		logger.SugaredLogger.Errorf("创建MCP服务器失败: %v", err)
		return "创建失败: " + err.Error()
	}
	return "创建成功"
}

func (s *AgentService) UpdateMCPServer(server *models.MCPServer) string {
	err := llmapi.NewMCPServerApi().Update(server)
	if err != nil {
		logger.SugaredLogger.Errorf("更新MCP服务器失败: %v", err)
		return "更新失败: " + err.Error()
	}
	return "更新成功"
}

func (s *AgentService) DeleteMCPServer(id uint) string {
	err := llmapi.NewMCPServerApi().Delete(id)
	if err != nil {
		logger.SugaredLogger.Errorf("删除MCP服务器失败: %v", err)
		return "删除失败: " + err.Error()
	}
	return "删除成功"
}

func (s *AgentService) GetMCPServerByID(id uint) *models.MCPServer {
	server, err := llmapi.NewMCPServerApi().GetByID(id)
	if err != nil {
		logger.SugaredLogger.Errorf("获取MCP服务器失败: %v", err)
		return nil
	}
	return server
}

func (s *AgentService) GetMCPServerList(query *models.MCPServerQuery) *models.MCPServerPageResp {
	return llmapi.NewMCPServerApi().List(query)
}

func (s *AgentService) EnableMCPServer(id uint, enable bool) string {
	err := llmapi.NewMCPServerApi().EnableServer(id, enable)
	if err != nil {
		logger.SugaredLogger.Errorf("启用/禁用MCP服务器失败: %v", err)
		return "操作失败: " + err.Error()
	}
	if enable {
		return "已启用"
	}
	return "已禁用"
}

func (s *AgentService) TestMCPServer(id uint) string {
	result, err := llmapi.NewMCPServerApi().TestConnection(id)
	if err != nil {
		logger.SugaredLogger.Errorf("测试MCP服务器连接失败: %v", err)
		return "测试失败: " + err.Error()
	}
	return result
}

// StartMCPOAuth 启动 MCP 服务器的 OAuth 授权流程：
// 后端完成元数据发现/客户端注册/loopback 监听，并自动打开系统浏览器。
// 授权结果通过服务器状态（status/testResult）反馈，前端刷新列表查看。
func (s *AgentService) StartMCPOAuth(id uint) string {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	authURL, err := llmapi.NewMCPServerApi().StartOAuth(ctx, id)
	if err != nil {
		logger.SugaredLogger.Errorf("启动MCP OAuth授权失败: %v", err)
		return "授权启动失败: " + err.Error()
	}

	// 拉起系统浏览器完成腾讯账号登录授权
	if s.app.ctx != nil {
		runtime.BrowserOpenURL(s.app.ctx, authURL)
	}
	return "已打开浏览器，请完成授权后回到 go-stock 点击「测试」验证连接"
}

func (s *AgentService) GetMCPToolsByServerID(serverID uint) []models.MCPServerTool {
	return llmapi.NewMCPServerApi().GetToolsByServerID(serverID)
}

func (s *AgentService) GetAllMCPTools() []models.MCPServerTool {
	return llmapi.NewMCPServerApi().GetAllTools()
}
