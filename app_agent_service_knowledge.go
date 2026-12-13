package main

import (
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"go-stock/backend/agent"
)

// 知识库与长期记忆（从 app_agent_service.go 拆分，同包同名方法，函数体逐字保留）

func (s *AgentService) CreateKnowledgeBase(name, description string, aiConfigID uint, embeddingModel string) (*agent.KnowledgeBaseInfo, error) {
	return agent.NewKnowledgeBaseApi().CreateKB(name, description, aiConfigID, embeddingModel)
}

// ListAIServicesForKB 列出可用于知识库 embedding 的 AI 服务（前端下拉选择用）
func (s *AgentService) ListAIServicesForKB() ([]agent.KBAIServiceOption, error) {
	return agent.NewKnowledgeBaseApi().ListAIServicesForKB()
}

// GetLongTermMemoryAiConfigId 读取长期记忆绑定的向量服务 ID（0=自动）
func (s *AgentService) GetLongTermMemoryAiConfigId() int {
	return agent.NewKnowledgeBaseApi().GetLongTermMemoryAiConfigId()
}

// SetLongTermMemoryAiConfigId 设置长期记忆绑定的向量服务 ID
func (s *AgentService) SetLongTermMemoryAiConfigId(id int) error {
	return agent.NewKnowledgeBaseApi().SetLongTermMemoryAiConfigId(id)
}

// GetLongTermMemoryRetentionSetting 读取长期记忆保留策略设置（条数上限/保留天数，含默认值）
func (s *AgentService) GetLongTermMemoryRetentionSetting() *agent.LTMMemoryRetentionSetting {
	return agent.NewKnowledgeBaseApi().GetLongTermMemoryRetentionSetting()
}

// warmupVectorStore 后台预热向量库（startup 调用）：完成一次性迁移并加载持久化库，
// 使打开知识库/长期记忆页签及 Agent 首次检索零等待。异步执行，不阻塞启动。
func (s *AgentService) warmupVectorStore() {
	agent.WarmupVectorStores()
}

// SetLongTermMemoryRetentionSetting 设置长期记忆保留策略（任意一项 <=0 恢复默认），
// 保存后立即触发一次后台清理使新配置生效
func (s *AgentService) SetLongTermMemoryRetentionSetting(maxCount int, retentionDays int) error {
	return agent.NewKnowledgeBaseApi().SetLongTermMemoryRetentionSetting(maxCount, retentionDays)
}

// ListKnowledgeBases 列出所有知识库（按创建时间升序）
func (s *AgentService) ListKnowledgeBases() []*agent.KnowledgeBaseInfo {
	return agent.NewKnowledgeBaseApi().ListKB()
}

// GetKnowledgeBase 获取指定知识库的元信息
func (s *AgentService) GetKnowledgeBase(name string) (*agent.KnowledgeBaseInfo, error) {
	return agent.NewKnowledgeBaseApi().GetKB(name)
}

// DeleteKnowledgeBase 删除指定知识库（包括所有文档与 collection）
func (s *AgentService) DeleteKnowledgeBase(name string) error {
	return agent.NewKnowledgeBaseApi().DeleteKB(name)
}

// AddKBDocument 向指定 KB 添加一段文本（自动切片入库）
func (s *AgentService) AddKBDocument(kbName, content, source string) ([]string, error) {
	return agent.NewKnowledgeBaseApi().AddDocument(kbName, content, source)
}

// UploadKBFile 解析指定文件并入库到 KB（支持 .txt/.md）
func (s *AgentService) UploadKBFile(kbName, filePath string) ([]string, error) {
	return agent.NewKnowledgeBaseApi().UploadFile(kbName, filePath)
}

// UploadKBFiles 批量导入多个文件到 KB（异步后台处理，立即返回）
func (s *AgentService) UploadKBFiles(kbName string, filePaths []string) error {
	return agent.NewKnowledgeBaseApi().UploadFiles(kbName, filePaths)
}

// GetKBVectorizingStatus 查询指定 KB 的向量化状态
func (s *AgentService) GetKBVectorizingStatus(kbName string) (*agent.KBVectorizingStatus, error) {
	return agent.NewKnowledgeBaseApi().GetKBVectorizingStatus(kbName), nil
}

// GetAllKBVectorizingStatuses 查询所有 KB 的向量化状态（前端轮询用）
func (s *AgentService) GetAllKBVectorizingStatuses() (map[string]*agent.KBVectorizingStatus, error) {
	return agent.NewKnowledgeBaseApi().GetAllKBVectorizingStatuses(), nil
}

// SearchKnowledgeBase 在指定 KB 中检索语义相关文档
func (s *AgentService) SearchKnowledgeBase(kbName, query string, topK int) ([]agent.KnowledgeBaseSearchResult, error) {
	return agent.NewKnowledgeBaseApi().SearchKB(kbName, query, topK)
}

// ListKBDocuments 列出指定 KB 中的所有文档切片
func (s *AgentService) ListKBDocuments(kbName string) ([]agent.KnowledgeBaseDocument, error) {
	return agent.NewKnowledgeBaseApi().ListDocuments(kbName)
}

// ListKBDocumentsPaged 分页返回指定 KB 的文档列表（后台分页）
func (s *AgentService) ListKBDocumentsPaged(kbName string, page, pageSize int) (*agent.KBDocumentsPage, error) {
	return agent.NewKnowledgeBaseApi().ListDocumentsPaged(kbName, page, pageSize)
}

// DeleteKBDocument 从指定 KB 中删除单个文档
func (s *AgentService) DeleteKBDocument(kbName, docID string) error {
	return agent.NewKnowledgeBaseApi().DeleteDocument(kbName, docID)
}

// PickKBFilePath 弹出系统文件选择对话框，返回用户选择的文件绝对路径。
// 用于知识库文档上传场景：前端调用此方法获取路径后再调用 UploadKBFile。
// 用户取消选择时返回空字符串。
func (s *AgentService) PickKBFilePath() (string, error) {
	dialogOptions := runtime.OpenDialogOptions{
		Title: "选择知识库文档",
		Filters: []runtime.FileFilter{
			{DisplayName: "文本/Markdown (*.txt;*.md)", Pattern: "*.txt;*.md"},
			{DisplayName: "所有文件 (*.*)", Pattern: "*.*"},
		},
	}
	return runtime.OpenFileDialog(s.app.ctx, dialogOptions)
}

// PickKBFilePaths 弹出系统多选文件对话框，返回用户选择的文件绝对路径数组。
// 用于知识库批量导入场景：前端调用此方法获取路径数组后再调用 UploadKBFiles。
// 用户取消选择时返回空数组。
func (s *AgentService) PickKBFilePaths() ([]string, error) {
	dialogOptions := runtime.OpenDialogOptions{
		Title: "选择知识库文档（可多选）",
		Filters: []runtime.FileFilter{
			{DisplayName: "文本/Markdown (*.txt;*.md)", Pattern: "*.txt;*.md"},
			{DisplayName: "所有文件 (*.*)", Pattern: "*.*"},
		},
	}
	return runtime.OpenMultipleFilesDialog(s.app.ctx, dialogOptions)
}

// BuildKBGraph 异步构建知识库的知识图谱（LLM 抽取实体关系）
// aiConfigID>0 用指定对话服务，=0 自动取首个 chat 类型
func (s *AgentService) BuildKBGraph(kbName string, aiConfigID uint) error {
	return agent.NewKnowledgeBaseApi().BuildKBGraph(kbName, aiConfigID)
}

// GetKBGraph 读取指定 KB 的知识图谱数据（未构建时返回 nil, nil）
func (s *AgentService) GetKBGraph(kbName string) (*agent.KBGraph, error) {
	return agent.NewKnowledgeBaseApi().GetKBGraph(kbName)
}

// GetKBGraphBuildStatus 查询指定 KB 的图谱构建状态
func (s *AgentService) GetKBGraphBuildStatus(kbName string) (*agent.KBGraphBuildStatus, error) {
	return agent.NewKnowledgeBaseApi().GetKBGraphBuildStatus(kbName), nil
}

// DeleteKBGraph 删除指定 KB 的知识图谱
func (s *AgentService) DeleteKBGraph(kbName string) error {
	return agent.NewKnowledgeBaseApi().DeleteKBGraph(kbName)
}

// GetLongTermMemoryInfo 获取长期记忆向量库信息（文档数、就绪状态、绑定服务）
func (s *AgentService) GetLongTermMemoryInfo() (*agent.LTMInfo, error) {
	return agent.NewKnowledgeBaseApi().GetLongTermMemoryInfo(), nil
}

// SearchLongTermMemory 检索长期记忆（语义召回历史问答）
func (s *AgentService) SearchLongTermMemory(query string, topK int) ([]agent.MemoryRecall, error) {
	return agent.NewKnowledgeBaseApi().SearchLongTermMemory(query, topK)
}

// SearchAllKnowledge 跨所有自定义知识库 + 长期记忆统一检索
func (s *AgentService) SearchAllKnowledge(query string, topK int) ([]agent.UnifiedKnowledgeHit, error) {
	return agent.NewKnowledgeBaseApi().SearchAllKnowledge(query, topK)
}

// SubmitAgentFeedback 提交用户对 Agent 回答的反馈（👍/👎 + 可选原因）
