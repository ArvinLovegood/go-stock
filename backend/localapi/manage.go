package localapi

import (
	"context"
	"fmt"
	"strings"

	"go-stock/backend/data/assistant"
	"go-stock/backend/models"
)

// 本文件实现「提示词模板」与「技能」的管理工具。
//
// 分两组返回：
//   - managementReadTools 只有查询，随服务默认启用，不改变任何状态；
//   - managementWriteTools 会写库（新建/更新/删除/启停），默认不注册，
//     必须由 GO_STOCK_LOCAL_API_WRITE=1 显式开启。
//
// 这样第三方应用可以读到 go-stock 里已有的策略模板与技能配置（做分析、做对比、做迁移），
// 但"改 AI 行为"必须是使用者的明确决定，而不是连接器带来的副作用。

// promptTypeHint 是前端实际使用的模板类型取值，仅作描述提示，不做强校验，
// 因为用户可以自定义类型名。
const promptTypeHint = "常用取值：模型系统Prompt、模型用户Prompt"

func managementReadTools() []*Tool {
	return []*Tool{
		promptTemplatesListTool(),
		promptTemplateGetTool(),
		skillsListTool(),
		skillGetTool(),
	}
}

func managementWriteTools() []*Tool {
	return []*Tool{
		promptTemplateSaveTool(),
		promptTemplateDeleteTool(),
		skillCreateTool(),
		skillUpdateTool(),
		skillDeleteTool(),
		skillSetEnabledTool(),
	}
}

// ---------------------------------------------------------------------------
// 提示词模板
// ---------------------------------------------------------------------------

func promptTemplatesListTool() *Tool {
	return &Tool{
		Name:        "prompt_templates_list",
		Title:       "提示词模板列表",
		Description: "分页查询 AI 选股/分析用的提示词模板。返回 ID、名称、类型、版本与内容摘要；需要完整正文用 prompt_template_get。",
		Schema: objectSchema(map[string]any{
			"name":      propString("按名称模糊筛选"),
			"type":      propString("按类型筛选，" + promptTypeHint),
			"content":   propString("按正文关键词模糊筛选"),
			"page":      propInt("页码，从 1 开始", 1, 1, 10000),
			"page_size": propInt("每页条数", 20, 1, 100),
		}),
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			page := argInt(args, "page", 1, 1, 10000)
			pageSize := argInt(args, "page_size", 20, 1, 100)
			res, err := assistant.NewPromptTemplateApi().GetPromptTemplateList(&models.PromptTemplateQuery{
				Page:     page,
				PageSize: pageSize,
				Name:     argString(args, "name"),
				Type:     argString(args, "type"),
				Content:  argString(args, "content"),
			})
			if err != nil {
				return nil, fmt.Errorf("查询提示词模板失败: %w", err)
			}
			items := make([]map[string]any, 0, len(res.List))
			for _, t := range res.List {
				items = append(items, map[string]any{
					"id":             t.ID,
					"name":           t.Name,
					"type":           t.Type,
					"version":        t.Version,
					"contentLength":  len(t.Content),
					"contentPreview": contentPreview(t.Content, 160),
					"updatedAt":      t.UpdatedAt,
				})
			}
			return map[string]any{
				"total":      res.Total,
				"page":       res.Page,
				"pageSize":   res.PageSize,
				"totalPages": res.TotalPages,
				"items":      items,
			}, nil
		},
	}
}

func promptTemplateGetTool() *Tool {
	return &Tool{
		Name:        "prompt_template_get",
		Title:       "读取提示词模板",
		Description: "按 ID 读取提示词模板的完整正文与版本号。",
		Schema: objectSchema(map[string]any{
			"id": propInt("模板 ID", 0, 1, 0),
		}, "id"),
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			id := argID(args, "id")
			if id <= 0 {
				return nil, badRequestf("id 必须是正整数")
			}
			t := assistant.NewPromptTemplateApi().GetPromptTemplateRecord(id)
			if t == nil {
				return nil, fmt.Errorf("%w: 模板 %d 不存在", ErrNotFound, id)
			}
			return map[string]any{
				"id":        t.ID,
				"name":      t.Name,
				"type":      t.Type,
				"version":   t.Version,
				"content":   t.Content,
				"createdAt": t.CreatedAt,
				"updatedAt": t.UpdatedAt,
			}, nil
		},
	}
}

func promptTemplateSaveTool() *Tool {
	return &Tool{
		Name:        "prompt_template_save",
		Title:       "新建或更新提示词模板",
		Description: "id=0 时新建模板（version 从 1 开始）；id>0 时更新，只有正文变化才让 version 自增。未传的字段保持不变。返回保存后的完整记录。",
		Schema: objectSchema(map[string]any{
			"id":      propInt("模板 ID；0 或不传表示新建", 0, 0, 0),
			"name":    propString("模板名称（新建时必填）"),
			"content": propString("模板正文；不传则保持原内容"),
			"type":    propString("模板类型，例如 " + promptTypeHint),
		}),
		Mutating: true,
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			id := argID(args, "id")
			api := assistant.NewPromptTemplateApi()

			tpl := models.PromptTemplate{
				ID:      id,
				Name:    argString(args, "name"),
				Content: argRawString(args, "content"),
				Type:    argString(args, "type"),
			}
			if !hasArg(args, "content") {
				// 未传正文视为“不修改”，避免把模板内容清空。
				if id > 0 {
					cur, _ := api.GetPromptTemplateByIDWithVersion(id)
					tpl.Content = cur
				}
			}

			saved, err := api.SavePromptTemplate(tpl)
			if err != nil {
				if isNotFoundErr(err) {
					return nil, fmt.Errorf("%w: %s", ErrNotFound, err.Error())
				}
				return nil, badRequestf("%s", err.Error())
			}
			return map[string]any{
				"id":        saved.ID,
				"name":      saved.Name,
				"type":      saved.Type,
				"version":   saved.Version,
				"content":   saved.Content,
				"createdAt": saved.CreatedAt,
				"updatedAt": saved.UpdatedAt,
			}, nil
		},
	}
}

func promptTemplateDeleteTool() *Tool {
	return &Tool{
		Name:        "prompt_template_delete",
		Title:       "删除提示词模板",
		Description: "按 ID 删除提示词模板。关联的回测记录不会被删除，但模板本身不可恢复。",
		Schema: objectSchema(map[string]any{
			"id": propInt("模板 ID", 0, 1, 0),
		}, "id"),
		Mutating: true,
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			id := argID(args, "id")
			if id <= 0 {
				return nil, badRequestf("id 必须是正整数")
			}
			msg := assistant.NewPromptTemplateApi().DelPrompt(uint(id))
			switch msg {
			case "删除成功":
				return map[string]any{"deleted": true, "id": id}, nil
			case "模板信息不存在":
				return nil, fmt.Errorf("%w: 模板 %d 不存在", ErrNotFound, id)
			default:
				return nil, fmt.Errorf("删除模板 %d 失败: %s", id, msg)
			}
		},
	}
}

// ---------------------------------------------------------------------------
// 技能
// ---------------------------------------------------------------------------

func skillsListTool() *Tool {
	return &Tool{
		Name:        "skills_list",
		Title:       "技能列表",
		Description: "分页查询 go-stock 的 Agent 技能配置（名称、分类、触发关键词、启用状态、绑定的 MCP 服务器）。不含系统提示词正文，需要时用 skill_get。",
		Schema: objectSchema(map[string]any{
			"name":      propString("按名称模糊筛选"),
			"category":  propString("按分类精确筛选"),
			"enable":    map[string]any{"type": "boolean", "description": "按启用状态筛选；不传表示全部"},
			"page":      propInt("页码，从 1 开始", 1, 1, 10000),
			"page_size": propInt("每页条数", 20, 1, 100),
		}),
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			page := argInt(args, "page", 1, 1, 10000)
			pageSize := argInt(args, "page_size", 20, 1, 100)
			query := &models.SkillQuery{
				Page:     page,
				PageSize: pageSize,
				Name:     argString(args, "name"),
				Category: argString(args, "category"),
			}
			if hasArg(args, "enable") {
				enable := argBool(args, "enable", true)
				query.Enable = &enable
			}
			res := assistant.NewSkillApi().List(query)
			if res == nil {
				return map[string]any{"total": 0, "items": []any{}}, nil
			}
			items := make([]map[string]any, 0, len(res.Data))
			for _, s := range res.Data {
				items = append(items, map[string]any{
					"id":              s.ID,
					"name":            s.Name,
					"description":     s.Description,
					"category":        s.Category,
					"triggerKeywords": s.TriggerKeywords,
					"mcpServerIds":    s.MCPServerIDs,
					"enable":          s.Enable,
					"sortOrder":       s.SortOrder,
					"updatedAt":       s.UpdatedAt,
				})
			}
			pages := 0
			if pageSize > 0 {
				pages = (res.Total + pageSize - 1) / pageSize
			}
			return map[string]any{
				"total":      res.Total,
				"page":       page,
				"pageSize":   pageSize,
				"totalPages": pages,
				"items":      items,
			}, nil
		},
	}
}

func skillGetTool() *Tool {
	return &Tool{
		Name:        "skill_get",
		Title:       "读取技能详情",
		Description: "按 ID 读取技能完整配置，含系统提示词、示例对话与绑定的 MCP 服务器。",
		Schema: objectSchema(map[string]any{
			"id": propInt("技能 ID", 0, 1, 0),
		}, "id"),
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			id := argID(args, "id")
			if id <= 0 {
				return nil, badRequestf("id 必须是正整数")
			}
			skill, err := assistant.NewSkillApi().GetByID(uint(id))
			if err != nil {
				return nil, fmt.Errorf("%w: 技能 %d 不存在", ErrNotFound, id)
			}
			return skillPayload(skill), nil
		},
	}
}

func skillCreateTool() *Tool {
	return &Tool{
		Name:        "skill_create",
		Title:       "新建技能",
		Description: "创建 Agent 技能。技能通过触发关键词在对话中自动注入系统提示词，可绑定 MCP 服务器。返回新建技能 ID。",
		Schema: objectSchema(map[string]any{
			"name":             propString("技能名称（必填）"),
			"description":      propString("技能描述"),
			"category":         propString("分类"),
			"system_prompt":    propString("系统提示词正文"),
			"examples":         propString("示例对话"),
			"trigger_keywords": propString("触发关键词，逗号分隔"),
			"mcp_server_ids":   propString("绑定的 MCP 服务器 ID，逗号分隔"),
			"enable":           map[string]any{"type": "boolean", "description": "是否启用，默认 true"},
			"sort_order":       propInt("排序值，越小越靠前", 0, -100000, 100000),
		}, "name"),
		Mutating: true,
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			name := argString(args, "name")
			if name == "" {
				return nil, badRequestf("name 不能为空")
			}
			skill := &models.Skill{
				Name:            name,
				Description:     argString(args, "description"),
				Category:        argString(args, "category"),
				SystemPrompt:    argRawString(args, "system_prompt"),
				Examples:        argRawString(args, "examples"),
				TriggerKeywords: argString(args, "trigger_keywords"),
				MCPServerIDs:    joinCSVArgs(args, "mcp_server_ids"),
				Enable:          argBool(args, "enable", true),
				SortOrder:       argInt(args, "sort_order", 0, -100000, 100000),
			}
			if err := assistant.NewSkillApi().Create(skill); err != nil {
				return nil, fmt.Errorf("创建技能失败: %w", err)
			}
			return skillPayload(skill), nil
		},
	}
}

func skillUpdateTool() *Tool {
	return &Tool{
		Name:        "skill_update",
		Title:       "更新技能",
		Description: "按 ID 更新技能配置。只修改显式传入的字段，未传字段保持原值；传空字符串表示清空该字段。",
		Schema: objectSchema(map[string]any{
			"id":               propInt("技能 ID", 0, 1, 0),
			"name":             propString("技能名称"),
			"description":      propString("技能描述"),
			"category":         propString("分类"),
			"system_prompt":    propString("系统提示词正文"),
			"examples":         propString("示例对话"),
			"trigger_keywords": propString("触发关键词，逗号分隔"),
			"mcp_server_ids":   propString("绑定的 MCP 服务器 ID，逗号分隔"),
			"enable":           map[string]any{"type": "boolean", "description": "是否启用"},
			"sort_order":       propInt("排序值，越小越靠前", 0, -100000, 100000),
		}, "id"),
		Mutating: true,
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			id := argID(args, "id")
			if id <= 0 {
				return nil, badRequestf("id 必须是正整数")
			}
			api := assistant.NewSkillApi()
			skill, err := api.GetByID(uint(id))
			if err != nil {
				return nil, fmt.Errorf("%w: 技能 %d 不存在", ErrNotFound, id)
			}
			// 先取原记录再逐字段覆盖：SkillApi.Update 是整行覆盖，
			// 直接用手工拼的入参会把未传字段清空。
			if hasArg(args, "name") {
				skill.Name = argString(args, "name")
			}
			if hasArg(args, "description") {
				skill.Description = argString(args, "description")
			}
			if hasArg(args, "category") {
				skill.Category = argString(args, "category")
			}
			if hasArg(args, "system_prompt") {
				skill.SystemPrompt = argRawString(args, "system_prompt")
			}
			if hasArg(args, "examples") {
				skill.Examples = argRawString(args, "examples")
			}
			if hasArg(args, "trigger_keywords") {
				skill.TriggerKeywords = argString(args, "trigger_keywords")
			}
			if hasArg(args, "mcp_server_ids") {
				skill.MCPServerIDs = joinCSVArgs(args, "mcp_server_ids")
			}
			if hasArg(args, "enable") {
				skill.Enable = argBool(args, "enable", skill.Enable)
			}
			if hasArg(args, "sort_order") {
				skill.SortOrder = argInt(args, "sort_order", skill.SortOrder, -100000, 100000)
			}
			if strings.TrimSpace(skill.Name) == "" {
				return nil, badRequestf("name 不能为空")
			}
			if err := api.Update(skill); err != nil {
				return nil, fmt.Errorf("更新技能失败: %w", err)
			}
			updated, err := api.GetByID(uint(id))
			if err != nil {
				return nil, fmt.Errorf("更新后读取技能失败: %w", err)
			}
			return skillPayload(updated), nil
		},
	}
}

func skillDeleteTool() *Tool {
	return &Tool{
		Name:        "skill_delete",
		Title:       "删除技能",
		Description: "按 ID 删除技能。删除后该技能的关键词不再触发系统提示词注入。",
		Schema: objectSchema(map[string]any{
			"id": propInt("技能 ID", 0, 1, 0),
		}, "id"),
		Mutating: true,
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			id := argID(args, "id")
			if id <= 0 {
				return nil, badRequestf("id 必须是正整数")
			}
			api := assistant.NewSkillApi()
			if _, err := api.GetByID(uint(id)); err != nil {
				return nil, fmt.Errorf("%w: 技能 %d 不存在", ErrNotFound, id)
			}
			if err := api.Delete(uint(id)); err != nil {
				return nil, fmt.Errorf("删除技能失败: %w", err)
			}
			return map[string]any{"deleted": true, "id": id}, nil
		},
	}
}

func skillSetEnabledTool() *Tool {
	return &Tool{
		Name:        "skill_set_enabled",
		Title:       "启用或禁用技能",
		Description: "切换技能启用状态。禁用只影响注入，不删除配置。",
		Schema: objectSchema(map[string]any{
			"id":     propInt("技能 ID", 0, 1, 0),
			"enable": map[string]any{"type": "boolean", "description": "true=启用，false=禁用"},
		}, "id", "enable"),
		Mutating: true,
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			id := argID(args, "id")
			if id <= 0 {
				return nil, badRequestf("id 必须是正整数")
			}
			if !hasArg(args, "enable") {
				return nil, badRequestf("enable 不能为空")
			}
			enable := argBool(args, "enable", true)
			api := assistant.NewSkillApi()
			if _, err := api.GetByID(uint(id)); err != nil {
				return nil, fmt.Errorf("%w: 技能 %d 不存在", ErrNotFound, id)
			}
			if err := api.EnableSkill(uint(id), enable); err != nil {
				return nil, fmt.Errorf("切换技能状态失败: %w", err)
			}
			return map[string]any{"id": id, "enable": enable}, nil
		},
	}
}

// ---------------------------------------------------------------------------
// 辅助
// ---------------------------------------------------------------------------

func skillPayload(skill *models.Skill) map[string]any {
	if skill == nil {
		return nil
	}
	return map[string]any{
		"id":              skill.ID,
		"name":            skill.Name,
		"description":     skill.Description,
		"category":        skill.Category,
		"systemPrompt":    skill.SystemPrompt,
		"examples":        skill.Examples,
		"triggerKeywords": skill.TriggerKeywords,
		"mcpServerIds":    skill.MCPServerIDs,
		"enable":          skill.Enable,
		"sortOrder":       skill.SortOrder,
		"createdAt":       skill.CreatedAt,
		"updatedAt":       skill.UpdatedAt,
	}
}

// joinCSVArgs 接受 "1,2,3" 或 ["1","2","3"]，统一成逗号分隔字符串。
func joinCSVArgs(args map[string]any, key string) string {
	return strings.Join(argStringSlice(args, key), ",")
}

func contentPreview(s string, limit int) string {
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	return string(runes[:limit]) + "…"
}

// isNotFoundErr 判断错误是否来自“记录不存在”（gorm.ErrRecordNotFound 的文本）。
// 这里用文本匹配以避免 localapi 直接依赖 gorm。
func isNotFoundErr(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "不存在") || strings.Contains(msg, "record not found")
}
