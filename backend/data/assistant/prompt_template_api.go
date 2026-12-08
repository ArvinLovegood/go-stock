// 本包提供提示词模板 / 技能 / AI 助手会话 / AI 响应结果 CRUD，仅依赖 db/models，不依赖 data 包，供 tools、llm、agent、app 层直接引用。
package assistant

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"go-stock/backend/db"
	"go-stock/backend/logger"
	"go-stock/backend/models"
)

// OnPromptTemplateChanged 在模板新增/更新/删除后触发，参数是受影响的模板 ID。
//
// 由上层（agent 包）注册缓存失效逻辑：agent 侧对模板内容做了 5 分钟 TTL 缓存，
// 外部（本地 API、MCP、桌面端编辑）改完模板若不失效缓存，AI 会继续用旧提示词。
// 用钩子而不是让本包依赖 agent，避免形成反向依赖。
var OnPromptTemplateChanged func(id int)

func notifyPromptTemplateChanged(id int) {
	if OnPromptTemplateChanged != nil && id > 0 {
		OnPromptTemplateChanged(id)
	}
}

type PromptTemplateApi struct {
}

func (t PromptTemplateApi) GetPromptTemplates(name string, promptType string) *[]models.PromptTemplate {
	var result []models.PromptTemplate
	if name != "" && promptType != "" {
		db.Dao.Model(&models.PromptTemplate{}).Where("name LIKE ? and type=?", "%"+name+"%", promptType).Find(&result)
	}
	if name != "" && promptType == "" {
		db.Dao.Model(&models.PromptTemplate{}).Where("name LIKE ?", "%"+name+"%").Find(&result)
	}
	if name == "" && promptType != "" {
		db.Dao.Model(&models.PromptTemplate{}).Where("type=?", promptType).Find(&result)
	}
	if name == "" && promptType == "" {
		db.Dao.Model(&models.PromptTemplate{}).Find(&result)
	}

	return &result
}

// GetPromptTemplateList 分页查询PromptTemplate记录
func (t PromptTemplateApi) GetPromptTemplateList(query *models.PromptTemplateQuery) (*models.PromptTemplatePageData, error) {
	var list []models.PromptTemplate
	var total int64

	q := db.Dao.Model(&models.PromptTemplate{})

	// 构建查询条件
	if query.Name != "" {
		q = q.Where("name LIKE ?", "%"+query.Name+"%")
	}
	if query.Type != "" {
		q = q.Where("type LIKE ?", "%"+query.Type+"%")
	}
	if query.Content != "" {
		q = q.Where("content LIKE ?", "%"+query.Content+"%")
	}

	// 计算总数
	err := q.Count(&total).Error
	if err != nil {
		return nil, err
	}

	// 设置默认分页参数
	page := query.Page
	pageSize := query.PageSize
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 10
	}

	// 执行分页查询
	offset := (page - 1) * pageSize
	err = q.Offset(offset).Limit(pageSize).Order("created_at DESC").Find(&list).Error
	if err != nil {
		return nil, err
	}

	totalPages := int((total + int64(pageSize) - 1) / int64(pageSize))

	return &models.PromptTemplatePageData{
		List:       list,
		Total:      total,
		Page:       page,
		PageSize:   pageSize,
		TotalPages: totalPages,
	}, nil
}

func (t PromptTemplateApi) AddPrompt(template models.PromptTemplate) string {
	var tmp models.PromptTemplate
	db.Dao.Model(&models.PromptTemplate{}).Where("id=?", template.ID).First(&tmp)
	if tmp.ID == 0 {
		created := &models.PromptTemplate{
			Content: template.Content,
			Name:    template.Name,
			Type:    template.Type,
			Version: 1,
		}
		err := db.Dao.Model(&models.PromptTemplate{}).Create(created).Error
		if err != nil {
			return "添加失败"
		}
		notifyPromptTemplateChanged(created.ID)
		return "添加成功"
	} else {
		// 版本号：内容变更才自增（存量记录 Version 可能为 0，视为 1 起算）。
		// 用 map 更新以避免 gorm 忽略零值（struct updates 会跳过空串/0）。
		version := tmp.Version
		if version <= 0 {
			version = 1
		}
		updates := map[string]any{"version": version}
		if template.Content != tmp.Content {
			updates["version"] = version + 1
			updates["content"] = template.Content
		}
		if template.Name != "" {
			updates["name"] = template.Name
		}
		if template.Type != "" {
			updates["type"] = template.Type
		}
		err := db.Dao.Model(&models.PromptTemplate{}).Where("id=?", template.ID).Updates(updates).Error
		if err != nil {
			return "更新失败"
		}
		notifyPromptTemplateChanged(template.ID)
		return "更新成功"
	}
}

func (t PromptTemplateApi) DelPrompt(Id uint) string {
	template := &models.PromptTemplate{}
	db.Dao.Model(template).Where("id=?", Id).Find(template)
	if template.ID > 0 {
		err := db.Dao.Model(template).Delete(template).Error
		if err != nil {
			return "删除失败"
		} else {
			notifyPromptTemplateChanged(int(template.ID))
			return "删除成功"
		}
	}
	return "模板信息不存在"
}

// GetPromptTemplateRecord 按 ID 读取完整记录，不存在时返回 nil。
// 与 GetPromptTemplateByID（只返回正文并打 Info 日志）相比，本方法用于需要
// 名称/类型/版本/时间戳的结构化场景（本地 API、MCP）。
func (t PromptTemplateApi) GetPromptTemplateRecord(id int) *models.PromptTemplate {
	if id <= 0 {
		return nil
	}
	var prompt models.PromptTemplate
	if err := db.Dao.First(&prompt, id).Error; err != nil {
		return nil
	}
	return &prompt
}

// SavePromptTemplate 新建或更新模板，返回落库后的完整记录。
//
//   - ID 为 0：新建，Version 从 1 开始，Name 必填；
//   - ID > 0：更新，只有 Content 变化才让 Version 自增；Name/Type 传空表示保持不变。
//
// 与 AddPrompt 的差异只在于返回结构化结果（含新 ID 与版本），供本地 API 使用；
// AddPrompt 的中文返回串语义保持不变。
func (t PromptTemplateApi) SavePromptTemplate(template models.PromptTemplate) (*models.PromptTemplate, error) {
	name := strings.TrimSpace(template.Name)

	if template.ID == 0 {
		if name == "" {
			return nil, fmt.Errorf("模板名称不能为空")
		}
		rec := models.PromptTemplate{
			Name:    name,
			Content: template.Content,
			Type:    strings.TrimSpace(template.Type),
			Version: 1,
		}
		if err := db.Dao.Create(&rec).Error; err != nil {
			return nil, err
		}
		notifyPromptTemplateChanged(rec.ID)
		return &rec, nil
	}

	var cur models.PromptTemplate
	if err := db.Dao.First(&cur, template.ID).Error; err != nil {
		return nil, fmt.Errorf("模板 %d 不存在或已删除", template.ID)
	}

	version := cur.Version
	if version <= 0 {
		version = 1
	}
	updates := map[string]any{}
	if template.Content != cur.Content {
		version++
		updates["content"] = template.Content
		updates["version"] = version
	}
	if name != "" && name != cur.Name {
		updates["name"] = name
	}
	if typ := strings.TrimSpace(template.Type); typ != "" && typ != cur.Type {
		updates["type"] = typ
	}
	if len(updates) > 0 {
		if err := db.Dao.Model(&models.PromptTemplate{}).Where("id = ?", template.ID).Updates(updates).Error; err != nil {
			return nil, err
		}
	}
	notifyPromptTemplateChanged(template.ID)

	var out models.PromptTemplate
	if err := db.Dao.First(&out, template.ID).Error; err != nil {
		return nil, err
	}
	return &out, nil
}

func (t PromptTemplateApi) GetPromptTemplateByID(id int) string {
	prompt := &models.PromptTemplate{}
	db.Dao.Model(&models.PromptTemplate{}).Where("id=?", id).First(prompt)
	logger.SugaredLogger.Infof("GetPromptTemplateByID:%d %s", id, prompt.Content)
	return prompt.Content
}

// GetPromptTemplateByIDWithVersion 按 ID 读取模板内容与版本号，供推荐/回测按提示词版本归因。
func (t PromptTemplateApi) GetPromptTemplateByIDWithVersion(id int) (string, int) {
	prompt := &models.PromptTemplate{}
	db.Dao.Model(&models.PromptTemplate{}).Where("id=?", id).First(prompt)
	return prompt.Content, prompt.Version
}

// ShortPromptHash 计算策略提示词的稳定短哈希（SHA-256 前 16 位十六进制）。
// 计算前对空白做归一化，避免无关空白差异把同一提示词判为不同版本；空串返回空。
func ShortPromptHash(s string) string {
	norm := strings.Join(strings.Fields(s), " ")
	if norm == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(norm))
	return hex.EncodeToString(sum[:8])
}

func NewPromptTemplateApi() *PromptTemplateApi {
	return &PromptTemplateApi{}
}
