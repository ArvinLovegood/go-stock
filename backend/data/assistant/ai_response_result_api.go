// 本包提供提示词模板 / 技能 / AI 助手会话 / AI 响应结果 CRUD，仅依赖 db/models，不依赖 data 包，供 tools、llm、agent、app 层直接引用。
package assistant

import (
	"strings"
	"time"

	"go-stock/backend/data/code"
	"go-stock/backend/db"
	"go-stock/backend/models"

	"github.com/duke-git/lancet/v2/datetime"
	"github.com/duke-git/lancet/v2/strutil"
)

type AIResponseResultService struct{}

func NewAIResponseResultService() *AIResponseResultService {
	return &AIResponseResultService{}
}

// GetAIResponseResultList 分页查询AI响应结果
func (s *AIResponseResultService) GetAIResponseResultList(query models.AIResponseResultQuery) (*models.AIResponseResultPageData, error) {
	var list []models.AIResponseResult
	var total int64

	q := db.Dao.Model(&models.AIResponseResult{})

	// 构建查询条件
	if query.ChatId != "" {
		q.Where("chat_id LIKE ?", "%"+query.ChatId+"%")
	}
	if query.ModelName != "" {
		q.Or("model_name LIKE ?", "%"+query.ModelName+"%")
	}
	if query.StockCode != "" {
		q.Or("stock_code LIKE ?", "%"+query.StockCode+"%")
	}
	if query.Question != "" {
		q.Or("question LIKE ?", "%"+query.Question+"%")
	}
	if query.StartDate != "" && query.EndDate != "" {
		query.StartDate = strutil.ReplaceWithMap(query.StartDate, map[string]string{
			"T": " ",
			"Z": "",
		})
		query.EndDate = strutil.ReplaceWithMap(query.EndDate, map[string]string{
			"T": " ",
			"Z": "",
		})

		startDate, err := time.Parse("2006-01-02 15:04:05", query.StartDate)
		if err != nil {
			startDate, _ = time.Parse("2006-01-02", query.StartDate)
		}

		endDate, err := time.Parse("2006-01-02 15:04:05", query.EndDate)
		if err != nil {
			endDate, _ = time.Parse("2006-01-02", query.EndDate)
		}
		q = q.Where("created_at BETWEEN ? AND ?", datetime.BeginOfDay(startDate), datetime.EndOfDay(endDate))
		//q = q.Where("created_at BETWEEN ? AND ?", query.StartDate, query.EndDate)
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

	return &models.AIResponseResultPageData{
		List:       list,
		Total:      total,
		Page:       page,
		PageSize:   pageSize,
		TotalPages: totalPages,
	}, nil
}

// GetAIResponseResultListFiltered 按精确条件分页查询 AI 分析报告。
//
// 与 GetAIResponseResultList 的差异（原方法保留不动，因为桌面端搜索框依赖它的语义）：
//   - 多个筛选条件之间是 AND。原方法用 Or 拼接，适合「一个搜索框搜所有字段」，
//     但按股票代码筛选时会把模型名/问题命中的无关记录一起捞出来；
//   - startDate / endDate 可以只传其一，原方法必须成对出现才生效；
//   - stockCode 会同时匹配原始输入与归一化后的前缀格式，600519 与 sh600519 等价。
//
// 注意：ai_response_result.stock_code 在历史数据里既存股票代码（sh600519），
// 也存报告分类标签（市场分析 / 盘前策略 / 每日复盘 / 市场资讯 / agent），
// 因此这里对非代码输入按原样匹配，让调用方仍能按分类筛选。
func (s *AIResponseResultService) GetAIResponseResultListFiltered(query models.AIResponseResultQuery) (*models.AIResponseResultPageData, error) {
	var list []models.AIResponseResult
	var total int64

	q := db.Dao.Model(&models.AIResponseResult{})

	if v := strings.TrimSpace(query.ChatId); v != "" {
		q = q.Where("chat_id LIKE ?", "%"+v+"%")
	}
	if v := strings.TrimSpace(query.ModelName); v != "" {
		q = q.Where("model_name LIKE ?", "%"+v+"%")
	}
	if v := strings.TrimSpace(query.StockName); v != "" {
		q = q.Where("stock_name LIKE ?", "%"+v+"%")
	}
	if v := strings.TrimSpace(query.Question); v != "" {
		q = q.Where("question LIKE ?", "%"+v+"%")
	}
	if candidates := reportCodeCandidates(query.StockCode); len(candidates) > 0 {
		q = q.Where("stock_code IN ?", candidates)
	}

	start, hasStart := parseReportDate(query.StartDate, datetime.BeginOfDay)
	end, hasEnd := parseReportDate(query.EndDate, datetime.EndOfDay)
	switch {
	case hasStart && hasEnd:
		q = q.Where("created_at BETWEEN ? AND ?", start, end)
	case hasStart:
		q = q.Where("created_at >= ?", start)
	case hasEnd:
		q = q.Where("created_at <= ?", end)
	}

	if err := q.Count(&total).Error; err != nil {
		return nil, err
	}

	page := query.Page
	pageSize := query.PageSize
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 10
	}

	// 列表不取 content：单篇正文最长超过 1MB，全量拉进内存再序列化会拖垮调用方。
	// 需要正文走 GetAIResponseResultByID。
	if err := q.Select("id", "created_at", "updated_at", "chat_id", "model_name", "stock_code", "stock_name", "question").
		Offset((page - 1) * pageSize).Limit(pageSize).
		Order("created_at DESC").Find(&list).Error; err != nil {
		return nil, err
	}

	totalPages := int((total + int64(pageSize) - 1) / int64(pageSize))

	return &models.AIResponseResultPageData{
		List:       list,
		Total:      total,
		Page:       page,
		PageSize:   pageSize,
		TotalPages: totalPages,
	}, nil
}

// GetAIResponseResultByID 按 ID 读取单篇报告（含正文）。
func (s *AIResponseResultService) GetAIResponseResultByID(id uint) (*models.AIResponseResult, error) {
	var result models.AIResponseResult
	if err := db.Dao.First(&result, id).Error; err != nil {
		return nil, err
	}
	return &result, nil
}

// GetLatestAIResponseResultByCode 按股票代码取最近一篇报告（含正文）。
func (s *AIResponseResultService) GetLatestAIResponseResultByCode(stockCode string) (*models.AIResponseResult, error) {
	candidates := reportCodeCandidates(stockCode)
	if len(candidates) == 0 {
		return nil, nil
	}
	var result models.AIResponseResult
	err := db.Dao.Where("stock_code IN ?", candidates).Order("created_at DESC").First(&result).Error
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// reportCodeCandidates 返回 stock_code 的匹配候选：原始输入 + 归一化后的前缀格式。
//
// 归一化对非股票代码（如「市场分析」「agent」）是幂等的，因此分类标签不会产生多余候选。
func reportCodeCandidates(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	out := []string{raw}
	if v := code.NormalizeStockCode(raw); v != "" && v != raw {
		out = append(out, v)
	}
	return out
}

// parseReportDate 解析 YYYY-MM-DD 或带时间的日期串，并按需对齐到当天边界。
// 前端的日期参数可能带 ISO 的 T / Z，这里先清理再解析。
func parseReportDate(raw string, align func(time.Time) time.Time) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, false
	}
	cleaned := strutil.ReplaceWithMap(raw, map[string]string{"T": " ", "Z": ""})
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, strings.TrimSpace(cleaned)); err == nil {
			return align(t), true
		}
	}
	return time.Time{}, false
}

// DeleteAIResponseResult 根据ID删除AI响应结果
func (s *AIResponseResultService) DeleteAIResponseResult(id uint) error {
	// 使用软删除
	result := db.Dao.Where("id = ?", id).Delete(&models.AIResponseResult{})

	return result.Error
}

// BatchDeleteAIResponseResult 批量删除AI响应结果
func (s *AIResponseResultService) BatchDeleteAIResponseResult(ids []uint) error {
	// 使用软删除
	result := db.Dao.Where("id IN ?", ids).Delete(&models.AIResponseResult{})

	return result.Error
}
