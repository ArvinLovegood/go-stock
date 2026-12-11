package models

import (
	"gorm.io/gorm"
	"gorm.io/plugin/soft_delete"
)

// 资讯 AI 解读与追问记录

// NewsAIInterpretation 单条资讯的 AI 解读记录（流式开始时创建，结束后回填 Answer）。
type NewsAIInterpretation struct {
	gorm.Model
	Title       string                `json:"title"`       // 资讯标题
	Source      string                `json:"source"`      // 资讯来源（财联社电报/新浪财经等）
	DataTime    string                `json:"dataTime"`    // 资讯时间
	NewsContent string                `json:"newsContent"` // 资讯正文
	ModelName   string                `json:"modelName"`   // 解读用模型名
	AiConfigId  uint                  `json:"aiConfigId"`  // 解读用 AI 配置 ID
	Answer      string                `json:"answer"`      // 首轮解读全文（Markdown）
	IsDel       soft_delete.DeletedAt `gorm:"softDelete:flag"`
}

func (receiver NewsAIInterpretation) TableName() string {
	return "news_ai_interpretation"
}

// NewsAIFollowUp 资讯解读的追问与回答（一条一问一答，流式结束后回填 Answer）。
type NewsAIFollowUp struct {
	gorm.Model
	InterpretationId uint                  `json:"interpretationId"` // 关联 news_ai_interpretation.id
	Question         string                `json:"question"`         // 追问内容
	Answer           string                `json:"answer"`           // AI 回答（Markdown）
	ModelName        string                `json:"modelName"`        // 回答用模型名
	AiConfigId       uint                  `json:"aiConfigId"`       // 回答用 AI 配置 ID
	IsDel            soft_delete.DeletedAt `gorm:"softDelete:flag"`
}

func (receiver NewsAIFollowUp) TableName() string {
	return "news_ai_follow_up"
}
