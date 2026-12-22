package agent

// template_backfill.go — 历史推荐/回测记录的提示词模板归因回填。
//
// 新增 user_prompt_id 字段后，存量记录该字段为 0；部分老记录的 sys_prompt_id
// 也为 0 但保留了完整提示词快照。本文件提供幂等回填能力：
//   - 按提示词快照前缀反查模板 ID（与统计查询同款匹配逻辑）
//   - 只填空缺字段（=0），不覆盖已有归因
//   - 按模板 ID 分组批量 UPDATE，重复执行不产生额外变更

import (
	"fmt"
	"strings"
	"time"

	"go-stock/backend/db"
	"go-stock/backend/logger"
	"go-stock/backend/models"
)

// BackfillResult 回填统计结果。
type BackfillResult struct {
	RecommendTotal     int `json:"recommendTotal"`     // 扫描的推荐记录数
	RecommendSysFilled int `json:"recommendSysFilled"` // 推荐记录回填 sys_prompt_id 数
	RecommendUsrFilled int `json:"recommendUsrFilled"` // 推荐记录回填 user_prompt_id 数
	BacktestTotal      int `json:"backtestTotal"`      // 扫描的回测行数
	BacktestSysFilled  int `json:"backtestSysFilled"`  // 回测行回填 sys_prompt_id 数
	BacktestUsrFilled  int `json:"backtestUsrFilled"`  // 回测行回填 user_prompt_id 数
}

// String 返回人类可读的结果摘要。
func (r BackfillResult) String() string {
	return fmt.Sprintf("回填完成：推荐记录 %d 条（系统模板 %d + 用户模板 %d），回测行 %d 条（系统模板 %d + 用户模板 %d）",
		r.RecommendTotal, r.RecommendSysFilled, r.RecommendUsrFilled,
		r.BacktestTotal, r.BacktestSysFilled, r.BacktestUsrFilled)
}

// backfillTemplates 加载模板并按类型拆分。
func backfillTemplates() (sys, usr []models.PromptTemplate) {
	for _, t := range loadPromptTemplatesCached() {
		c := strings.TrimSpace(t.Content)
		if c == "" {
			continue
		}
		if t.Type == promptTemplateTypeSystem {
			sys = append(sys, t)
		} else if t.Type == promptTemplateTypeUser && len(c) >= minUserTemplateMatchLen {
			usr = append(usr, t)
		}
	}
	return
}

// matchBackfillID 按提示词快照前缀匹配模板 ID（与 matchTemplateIDByContent 同款语义）。
func matchBackfillID(prompt string, templates []models.PromptTemplate) int {
	s := strings.TrimSpace(prompt)
	if s == "" {
		return 0
	}
	bestID, bestLen := 0, 0
	for _, t := range templates {
		c := strings.TrimSpace(t.Content)
		if len(c) <= bestLen || !strings.HasPrefix(s, c) {
			continue
		}
		bestID, bestLen = t.ID, len(c)
	}
	return bestID
}

// scanBackfillIDs 扫描表中归因缺失的行，按模板 ID 分组收集主键。
// 返回 map[模板ID][]行ID，以及扫描到的缺失行数。
func scanBackfillIDs(table string, sysTemplates, usrTemplates []models.PromptTemplate) (sysIDs, usrIDs map[int][]uint, total int, err error) {
	sysIDs, usrIDs = map[int][]uint{}, map[int][]uint{}
	rows, err := db.Dao.Raw("SELECT id, sys_prompt_id, user_prompt_id, system_prompt, user_prompt FROM " +
		table + " WHERE sys_prompt_id = 0 OR user_prompt_id = 0").Rows()
	if err != nil {
		return nil, nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var id uint
		var sysID, usrID int
		var systemPrompt, userPrompt string
		if err := rows.Scan(&id, &sysID, &usrID, &systemPrompt, &userPrompt); err != nil {
			return nil, nil, total, err
		}
		matched := false
		if sysID == 0 {
			if tid := matchBackfillID(systemPrompt, sysTemplates); tid > 0 {
				sysIDs[tid] = append(sysIDs[tid], id)
				matched = true
			}
		}
		if usrID == 0 {
			if tid := matchBackfillID(userPrompt, usrTemplates); tid > 0 {
				usrIDs[tid] = append(usrIDs[tid], id)
				matched = true
			}
		}
		if matched {
			total++
		}
	}
	return sysIDs, usrIDs, total, rows.Err()
}

// applyGroupedBackfill 按模板 ID 分组批量更新，只填空缺字段。
func applyGroupedBackfill(table, column string, groups map[int][]uint) (int, error) {
	updated := 0
	for templateID, ids := range groups {
		for start := 0; start < len(ids); start += 400 {
			end := start + 400
			if end > len(ids) {
				end = len(ids)
			}
			placeholders := make([]string, 0, end-start)
			args := make([]any, 0, end-start+1)
			args = append(args, templateID)
			for _, id := range ids[start:end] {
				placeholders = append(placeholders, "?")
				args = append(args, id)
			}
			sql := fmt.Sprintf("UPDATE %s SET %s = ? WHERE %s = 0 AND id IN (%s)",
				table, column, column, strings.Join(placeholders, ","))
			res := db.Dao.Exec(sql, args...)
			if res.Error != nil {
				return updated, res.Error
			}
			updated += int(res.RowsAffected)
		}
	}
	return updated, nil
}

// BackfillTemplateAttribution 幂等回填历史推荐与回测记录的模板归因。
// 只填 sys_prompt_id / user_prompt_id 为 0 的字段，不覆盖已有值。
func (a *RecommendBacktestApi) BackfillTemplateAttribution() (BackfillResult, error) {
	var result BackfillResult
	if db.Dao == nil {
		return result, fmt.Errorf("数据库未初始化")
	}
	sysTemplates, usrTemplates := backfillTemplates()
	logger.SugaredLogger.Infof("开始回填模板归因：系统模板 %d 个，用户模板 %d 个", len(sysTemplates), len(usrTemplates))
	started := time.Now()

	// 1) 推荐记录
	sysIDs, usrIDs, total, err := scanBackfillIDs("ai_recommend_stocks", sysTemplates, usrTemplates)
	if err != nil {
		return result, fmt.Errorf("扫描推荐记录失败: %w", err)
	}
	result.RecommendTotal = total
	result.RecommendSysFilled, err = applyGroupedBackfill("ai_recommend_stocks", "sys_prompt_id", sysIDs)
	if err != nil {
		return result, fmt.Errorf("回填推荐记录系统模板失败: %w", err)
	}
	result.RecommendUsrFilled, err = applyGroupedBackfill("ai_recommend_stocks", "user_prompt_id", usrIDs)
	if err != nil {
		return result, fmt.Errorf("回填推荐记录用户模板失败: %w", err)
	}

	// 2) 回测行
	sysIDs, usrIDs, total, err = scanBackfillIDs("ai_recommend_backtest", sysTemplates, usrTemplates)
	if err != nil {
		return result, fmt.Errorf("扫描回测行失败: %w", err)
	}
	result.BacktestTotal = total
	result.BacktestSysFilled, err = applyGroupedBackfill("ai_recommend_backtest", "sys_prompt_id", sysIDs)
	if err != nil {
		return result, fmt.Errorf("回填回测行系统模板失败: %w", err)
	}
	result.BacktestUsrFilled, err = applyGroupedBackfill("ai_recommend_backtest", "user_prompt_id", usrIDs)
	if err != nil {
		return result, fmt.Errorf("回填回测行用户模板失败: %w", err)
	}

	logger.SugaredLogger.Infof("模板归因回填完成，耗时 %v：%s", time.Since(started), result.String())
	// 归因列影响模板维度统计：清空统计缓存（下次读取重算）
	invalidateBacktestStatsCache()
	return result, nil
}
