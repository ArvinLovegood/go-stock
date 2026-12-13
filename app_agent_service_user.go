package main

import (
	"go-stock/backend/agent"
	"go-stock/backend/models"
)

// 用户画像与智能体反馈（从 app_agent_service.go 拆分，同包同名方法，函数体逐字保留）

func (s *AgentService) SubmitAgentFeedback(fb *models.AgentFeedback) error {
	return agent.NewAgentFeedbackApi().SubmitFeedback(fb)
}

// ListAgentFeedback 分页查询反馈记录
func (s *AgentService) ListAgentFeedback(page, pageSize int) (agent.FeedbackPageData, error) {
	return agent.NewAgentFeedbackApi().ListFeedback(page, pageSize)
}

// GetAgentFeedbackStats 获取反馈聚合统计
func (s *AgentService) GetAgentFeedbackStats() (*agent.FeedbackStats, error) {
	return agent.NewAgentFeedbackApi().FeedbackStats()
}

// DeleteAgentFeedback 删除单条反馈
func (s *AgentService) DeleteAgentFeedback(id uint) error {
	return agent.NewAgentFeedbackApi().DeleteFeedback(id)
}

// ClearAgentFeedback 清空所有反馈
func (s *AgentService) ClearAgentFeedback() error {
	return agent.NewAgentFeedbackApi().ClearFeedback()
}

// GetUserProfile 读取当前用户画像（"Agent 对我的了解"页面预览）
func (s *AgentService) GetUserProfile() string {
	return agent.NewUserProfileApi().GetUserProfile()
}

func (s *AgentService) GetUserProfileUpdatedAt() string {
	return agent.NewUserProfileApi().GetUserProfileUpdatedAt()
}

func (s *AgentService) GetUserProfileSnapshot() *agent.UserProfileSnapshot {
	return agent.NewUserProfileApi().GetUserProfileSnapshot()
}

// GetUserProfileEnabled 获取用户画像是否注入 Agent
func (s *AgentService) GetUserProfileEnabled() bool {
	return agent.NewUserProfileApi().GetUserProfileEnabled()
}

// SetUserProfileEnabled 设置用户画像是否注入 Agent
func (s *AgentService) SetUserProfileEnabled(enabled bool) error {
	return agent.NewUserProfileApi().SetUserProfileEnabled(enabled)
}

// SaveUserProfile 手动覆盖用户画像
func (s *AgentService) SaveUserProfile(content string) error {
	return agent.NewUserProfileApi().SaveUserProfile(content)
}

// RelearnUserProfile 一键重新学习用户画像
func (s *AgentService) RelearnUserProfile() (string, error) {
	return agent.NewUserProfileApi().RelearnUserProfile()
}

// ClearUserProfile 清空用户画像
func (s *AgentService) ClearUserProfile() error {
	return agent.NewUserProfileApi().ClearUserProfile()
}

// GetProfileLearnAiConfigId 获取画像学习模型设置（0=自动模式）
func (s *AgentService) GetProfileLearnAiConfigId() int {
	return agent.NewUserProfileApi().GetProfileLearnAiConfigId()
}

// SetProfileLearnAiConfigId 设置画像学习模型（传 0 恢复自动模式）
func (s *AgentService) SetProfileLearnAiConfigId(aiConfigId int) error {
	return agent.NewUserProfileApi().SetProfileLearnAiConfigId(aiConfigId)
}
