package main

import (
	"fmt"
	"github.com/duke-git/lancet/v2/convertor"
	"github.com/duke-git/lancet/v2/strutil"
	"github.com/robfig/cron/v3"
	"github.com/samber/lo"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"go-stock/backend/agent"
	"go-stock/backend/data"
	emapi "go-stock/backend/data/eastmoney"
	llmapi "go-stock/backend/data/llm"
	signalapi "go-stock/backend/data/signal"
	stockapi "go-stock/backend/data/stock"
	"go-stock/backend/logger"
	"go-stock/backend/models"
	"strings"
	"time"
)

// StrategyService 策略域：定时任务与 cron 调度、AI 推荐回测、提示词模板回测、每日复盘与盘前策略。
//
// 拆分自 app.go：方法体逐字保留，仅把接收者 a 换成 s、把 s.app.X 换成 s.app.X，
// 通过 App 嵌入对外暴露同一套方法名，Wails 绑定与前端调用路径不变。
type StrategyService struct {
	app *App
}

func (s *StrategyService) setCronEntry(key string, id cron.EntryID) {
	s.app.cronEntrysMu.Lock()
	s.app.cronEntrys[key] = id
	s.app.cronEntrysMu.Unlock()
}

func (s *StrategyService) getCronEntry(key string) (cron.EntryID, bool) {
	s.app.cronEntrysMu.Lock()
	id, exists := s.app.cronEntrys[key]
	s.app.cronEntrysMu.Unlock()
	return id, exists
}

func (s *StrategyService) removeCronEntry(key string) {
	s.app.cronEntrysMu.Lock()
	delete(s.app.cronEntrys, key)
	s.app.cronEntrysMu.Unlock()
}

func (s *StrategyService) AddCronTask(follow data.FollowedStock) func() {
	return func() {
		go runtime.EventsEmit(s.app.ctx, "warnMsg", "开始自动分析"+follow.Name+"_"+follow.StockCode)
		ai := llmapi.NewDeepSeekOpenAi(s.app.ctx, follow.AiConfigId)
		thinking := data.GetSettingConfig().GetAIConfigThinking(follow.AiConfigId)
		msgs := ai.NewChatStream(follow.Name, follow.StockCode, "", nil, s.app.getAiTools(), thinking)
		var res strings.Builder

		chatId := ""
		question := ""
		for msg := range msgs {
			if v, ok := msg["extraContent"].(string); ok && v != "" {
				res.WriteString(v + "\n")
			}
			if v, ok := msg["content"].(string); ok && v != "" {
				res.WriteString(v)
			}
			if v, ok := msg["chatId"].(string); ok {
				chatId = v
			}
			if v, ok := msg["question"].(string); ok {
				question = v
			}
		}

		llmapi.NewDeepSeekOpenAi(s.app.ctx, follow.AiConfigId).SaveAIResponseResult(follow.StockCode, follow.Name, res.String(), chatId, question)
		go runtime.EventsEmit(s.app.ctx, "warnMsg", "AI分析完成："+follow.Name+"_"+follow.StockCode)

	}
}

func (s *StrategyService) SetStockAICron(cronText, stockCode string) {
	stockapi.NewStockDataApi().SetStockAICron(cronText, stockCode)
	if strutil.HasPrefixAny(stockCode, []string{"gb_"}) {
		stockCode = strings.ToUpper(stockCode)
		stockCode = strings.Replace(stockCode, "gb_", "us", 1)
		stockCode = strings.Replace(stockCode, "GB_", "us", 1)
	}
	if entryID, exists := s.app.getCronEntry(stockCode); exists {
		s.app.cron.Remove(entryID)
	}
	follow := stockapi.NewStockDataApi().GetFollowedStockByStockCode(stockCode)
	id, _ := s.app.cron.AddFunc(cronText, s.app.AddCronTask(follow))
	s.app.setCronEntry(stockCode, id)

}

// InitCronTasks 在应用启动时，自动为启用状态的定时任务创建调度
func (s *StrategyService) InitCronTasks() {
	cronApi := agent.NewCronTaskApi()
	if !cronApi.ExistsByTaskType("stock_change_save") {
		task := &models.CronTask{
			Name:        "异动数据保存",
			CronExpr:    "0 */1 * * * *",
			TaskType:    "stock_change_save",
			Enable:      true,
			Status:      "active",
			Description: "每分钟自动保存A股异动数据（火箭发射、快速反弹、大笔买入、封涨停板等），交易时间外自动跳过",
		}
		err := cronApi.Create(task)
		if err != nil {
			logger.SugaredLogger.Errorf("自动创建异动数据保存任务失败：%v", err)
		} else {
			logger.SugaredLogger.Info("已自动创建异动数据保存定时任务")
		}
	}
	if !cronApi.ExistsByTaskType("daily_review") {
		task := &models.CronTask{
			Name:     "每日复盘",
			CronExpr: "0 0 18 * * 1-5", // 交易日 18:00
			TaskType: "daily_review",
			Enable:   true,
			Status:   "active",
			Params:   `{"aiConfigId":0,"sysPromptId":0,"thinking":false,"agentMode":"","includeLhb":true,"pushFeishu":false,"pushDingDing":false}`,
			Description: "收盘后自动生成当日复盘报告（市场统计+交易记录+龙虎榜），aiConfigId=0 时使用第一个AI配置；" +
				"18:00 生成时龙虎榜数据已发布，素材更完整",
		}
		err := cronApi.Create(task)
		if err != nil {
			logger.SugaredLogger.Errorf("自动创建每日复盘任务失败：%v", err)
		} else {
			logger.SugaredLogger.Info("已自动创建每日复盘定时任务")
		}
	}
	if !cronApi.ExistsByTaskType("morning_strategy") {
		task := &models.CronTask{
			Name:        "盘前策略",
			CronExpr:    "0 0 9 * * 1-5", // 交易日 09:00
			TaskType:    "morning_strategy",
			Enable:      true,
			Status:      "active",
			Params:      `{"aiConfigId":0,"sysPromptId":0,"thinking":false,"agentMode":"","pushFeishu":false,"pushDingDing":false}`,
			Description: "盘前自动生成当日策略（基于昨日复盘+隔夜外围+龙虎榜+自选股），aiConfigId=0 时使用第一个AI配置",
		}
		err := cronApi.Create(task)
		if err != nil {
			logger.SugaredLogger.Errorf("自动创建盘前策略任务失败：%v", err)
		} else {
			logger.SugaredLogger.Info("已自动创建盘前策略定时任务")
		}
	}
	if !cronApi.ExistsByTaskType("recommend_backtest") {
		// 为 3/5/10/20/30 交易日五种持有期各建一个每交易日自动执行的回测任务：
		// 时间依次错开 10 分钟——回测内部按持有期串行执行（见 backtestRunLock），
		// 同时触发时后到的那个会被跳过，错开可保证每个周期当天都能跑完。
		periods := []int{3, 5, 10, 20, 30}
		cronExprs := []string{
			"0 30 18 * * 1-5", // 3 日：18:30
			"0 40 18 * * 1-5", // 5 日：18:40
			"0 50 18 * * 1-5", // 10 日：18:50
			"0 0 19 * * 1-5",  // 20 日：19:00
			"0 10 19 * * 1-5", // 30 日：19:10
		}
		for i, days := range periods {
			name := fmt.Sprintf("推荐回测(%d日)", days)
			if cronApi.ExistsByName(name) {
				continue
			}
			task := &models.CronTask{
				Name:     name,
				CronExpr: cronExprs[i],
				TaskType: "recommend_backtest",
				Enable:   true,
				Status:   "active",
				Params:   fmt.Sprintf(`{"periodDays":%d}`, days),
				Description: fmt.Sprintf("收盘后自动核算 AI 历史推荐在推荐日之后 %d 个交易日的持有期收益及其相对沪深300 的超额收益，"+
					"写入「推荐回测统计」（页面上按持有期切换查看）；已回测记录自动跳过，重复执行不会产生重复数据", days),
			}
			err := cronApi.Create(task)
			if err != nil {
				logger.SugaredLogger.Errorf("自动创建推荐回测任务失败：%v", err)
			} else {
				logger.SugaredLogger.Infof("已自动创建推荐回测定时任务：%s", name)
			}
		}
	}
	tasks := cronApi.GetAll()
	if len(tasks) == 0 {
		return
	}
	for _, t := range tasks {
		taskCopy := t
		entryID, err := s.app.cron.AddFunc(taskCopy.CronExpr, func() {
			err := agent.NewCronTaskApi().ExecuteTask(s.app.ctx, &taskCopy)
			if err != nil {
				logger.SugaredLogger.Errorf("启动任务失败：%v %s", err, taskCopy.Name)
				return
			}
		})
		if err != nil {
			logger.SugaredLogger.Errorf("自动创建定时任务失败：%v %s", err, taskCopy.Name)
			continue
		}
		s.app.setCronEntry(convertor.ToString(taskCopy.ID)+"_"+taskCopy.Name, entryID)
	}
	s.app.catchUpRecommendBacktest(cronApi)
}

// catchUpRecommendBacktest 推荐回测启动补偿：定时任务只有在应用运行到触发时刻才会执行，
// 用户收盘后未开机就会整天漏跑。对每个超过阈值未执行的持有期任务依次后台补跑；
// 回测对"推荐 + 持有期"只核算一次（已回测记录自动跳过），故补跑不会产生重复数据。
func (s *StrategyService) catchUpRecommendBacktest(cronApi *agent.CronTaskApi) {
	var stale []models.CronTask
	for _, t := range cronApi.GetAll() {
		if t.TaskType != "recommend_backtest" {
			continue
		}
		if t.LastRunAt != nil && time.Since(*t.LastRunAt) < recommendBacktestCatchUpHours*time.Hour {
			continue
		}
		stale = append(stale, t)
	}
	if len(stale) == 0 {
		return
	}
	logger.SugaredLogger.Infof("推荐回测任务超过 %d 小时未执行（%d 个），启动后后台依次补跑", recommendBacktestCatchUpHours, len(stale))
	// 串行执行：回测内部为串行锁，并发触发会被跳过，故在一个 goroutine 中依次补跑
	go func(list []models.CronTask) {
		defer PanicHandler()
		for i := range list {
			if err := agent.NewCronTaskApi().ExecuteTask(s.app.ctx, &list[i]); err != nil {
				logger.SugaredLogger.Errorf("推荐回测启动补偿执行失败：%v %s", err, list[i].Name)
			}
		}
	}(stale)
}

// CreateCronTask
//
//	@Description: 创建定时任务
//	@receiver a
//	@param task 定时任务信息
//	@return string 操作结果
func (s *StrategyService) CreateCronTask(task *models.CronTask) string {
	err := agent.NewCronTaskApi().Create(task)
	if err != nil {
		return fmt.Sprintf("创建失败：%v", err)
	}
	taskCopy := *task
	entryID, err := s.app.cron.AddFunc(taskCopy.CronExpr, func() {
		err := agent.NewCronTaskApi().ExecuteTask(s.app.ctx, &taskCopy)
		if err != nil {
			logger.SugaredLogger.Errorf("执行任务失败：%v %s", err, taskCopy.Name)
			return
		}
	})
	s.app.setCronEntry(convertor.ToString(task.ID)+"_"+task.Name, entryID)
	if err != nil {
		return "任务创建成功,但定时失败"
	}
	return "创建成功"
}

func (s *StrategyService) UpdateCronTask(task *models.CronTask) string {
	err := agent.NewCronTaskApi().Update(task)
	if err != nil {
		return fmt.Sprintf("更新失败：%v", err)
	}
	if entryID, exists := s.app.getCronEntry(convertor.ToString(task.ID) + "_" + task.Name); exists {
		s.app.cron.Remove(entryID)
	}
	taskCopy := *task
	entryID, err := s.app.cron.AddFunc(taskCopy.CronExpr, func() {
		err := agent.NewCronTaskApi().ExecuteTask(s.app.ctx, &taskCopy)
		if err != nil {
			logger.SugaredLogger.Errorf("执行任务失败：%v %s", err, taskCopy.Name)
			return
		}
	})
	s.app.setCronEntry(convertor.ToString(task.ID)+"_"+task.Name, entryID)
	if err != nil {
		return fmt.Sprintf("更新失败：%v", err)
	}
	return "更新成功"
}

// DeleteCronTask
//
//	@Description: 删除定时任务
//	@receiver a
//	@param id 任务 ID
//	@return string 操作结果
func (s *StrategyService) DeleteCronTask(id uint) string {
	err := agent.NewCronTaskApi().Delete(id)
	task, err := agent.NewCronTaskApi().GetByID(id)
	if err == nil {
		if entryID, exists := s.app.getCronEntry(convertor.ToString(id) + "_" + task.Name); exists {
			s.app.cron.Remove(entryID)
		}
	}
	if err != nil {
		return fmt.Sprintf("删除失败：%v", err)
	}
	return "删除成功"
}

// GetCronTaskByID
//
//	@Description: 根据 ID 获取定时任务
//	@receiver a
//	@param id 任务 ID
//	@return *models.CronTask 任务信息
func (s *StrategyService) GetCronTaskByID(id uint) *models.CronTask {
	task, err := agent.NewCronTaskApi().GetByID(id)
	if err != nil {
		return nil
	}
	return task
}

// GetCronTaskList
//
//	@Description: 获取定时任务列表
//	@receiver a
//	@param query 查询条件
//	@return *models.CronTaskPageResp 分页结果
func (s *StrategyService) GetCronTaskList(query *models.CronTaskQuery) *models.CronTaskPageResp {
	return agent.NewCronTaskApi().List(query)
}

// EnableCronTask
//
//	@Description: 启用/禁用定时任务
//	@receiver a
func (s *StrategyService) EnableCronTask(id uint, enable bool) string {
	err := agent.NewCronTaskApi().EnableTask(id, enable)
	task, err := agent.NewCronTaskApi().GetByID(id)
	if err == nil {
		if entryID, exists := s.app.getCronEntry(convertor.ToString(id) + "_" + task.Name); exists {
			s.app.cron.Remove(entryID)
		}
		if enable {
			taskCopy := *task
			entryID, err := s.app.cron.AddFunc(taskCopy.CronExpr, func() {
				err := agent.NewCronTaskApi().ExecuteTask(s.app.ctx, &taskCopy)
				if err != nil {
					logger.SugaredLogger.Errorf("%s 执行任务失败：%v", taskCopy.Name, err)
					return
				}
			})
			s.app.setCronEntry(convertor.ToString(id)+"_"+task.Name, entryID)
			if err != nil {
				return "操作成功,但定时失败"
			}
		}

	}
	if err != nil {
		return fmt.Sprintf("操作失败：%v", err)
	}
	return "操作成功"
}

// ExecuteCronTaskNow
//
//	@Description: 立即执行定时任务
//	@receiver a
//	@param id 任务 ID
//	@return string 操作结果
func (s *StrategyService) ExecuteCronTaskNow(id uint) string {
	task, err := agent.NewCronTaskApi().GetByID(id)
	if err != nil {
		return fmt.Sprintf("任务不存在：%v", err)
	}

	go func() {
		err := agent.NewCronTaskApi().ExecuteTask(s.app.ctx, task)
		if err != nil {
			logger.SugaredLogger.Errorf("执行任务失败：%v %s", err, task.Name)
		}
	}()

	return "任务执行中"
}

// GetCronTaskTypes
//
//	@Description: 获取所有任务类型
//	@receiver a
//	@return []lo.Tuple2[string, string] 任务类型列表
func (s *StrategyService) GetCronTaskTypes() []lo.Tuple2[string, string] {
	return agent.NewCronTaskApi().GetTaskTypes()
}

// GenerateDailyReviewNow
//
//	@Description: 手动生成每日复盘报告（后台执行，完成后通过 dailyReviewGenerated 事件通知前端）
//	@param date 报告日期（空串=今天）
//	@param aiConfigId AI 配置 ID（0=使用第一个 AI 配置）
//	@param sysPromptId 系统提示词模板 ID（0=内置复盘提示词）
//	@param agentMode AI 分析模式（""=自动/react/plan_execute/deepagents）
func (s *StrategyService) GenerateDailyReviewNow(date string, aiConfigId int, sysPromptId int, agentMode string) string {
	go func() {
		_, err := agent.NewDailyReviewApi().GenerateDailyReview(s.app.ctx, date, agent.FirstAiConfigId(aiConfigId), sysPromptId, false, agentMode, "manual")
		if err != nil {
			logger.SugaredLogger.Errorf("手动生成复盘报告失败：%v", err)
		}
	}()
	return "复盘报告生成中，完成后将自动展示"
}

// GetDailyReviewByDate 按日期查询复盘报告
func (s *StrategyService) GetDailyReviewByDate(date string) *models.DailyReview {
	return agent.NewDailyReviewApi().GetDailyReviewByDate(date)
}

// GetLatestDailyReview 查询最近一条复盘报告
func (s *StrategyService) GetLatestDailyReview() *models.DailyReview {
	return agent.NewDailyReviewApi().GetLatestDailyReview()
}

// GetDailyReviewList 分页查询历史复盘报告
func (s *StrategyService) GetDailyReviewList(page int, pageSize int) *models.DailyReviewPageData {
	return agent.NewDailyReviewApi().GetDailyReviewList(page, pageSize)
}

// DeleteDailyReview 删除复盘报告
func (s *StrategyService) DeleteDailyReview(id uint) string {
	err := agent.NewDailyReviewApi().DeleteDailyReview(id)
	if err != nil {
		return fmt.Sprintf("删除失败：%v", err)
	}
	return "删除成功"
}

// GenerateMorningStrategyNow
//
//	@Description: 手动生成盘前策略（后台执行，完成后通过 morningStrategyGenerated 事件通知前端）
//	@param date 策略日期（空串=今天）
//	@param aiConfigId AI 配置 ID（0=使用第一个 AI 配置）
//	@param sysPromptId 系统提示词模板 ID（0=内置盘前策略提示词）
//	@param agentMode AI 分析模式（""=自动/react/plan_execute/deepagents）
func (s *StrategyService) GenerateMorningStrategyNow(date string, aiConfigId int, sysPromptId int, agentMode string) string {
	go func() {
		_, err := agent.NewMorningStrategyApi().GenerateMorningStrategy(s.app.ctx, date, agent.FirstAiConfigId(aiConfigId), sysPromptId, false, agentMode, "manual")
		if err != nil {
			logger.SugaredLogger.Errorf("手动生成盘前策略失败：%v", err)
		}
	}()
	return "盘前策略生成中，完成后将自动展示"
}

// GetMorningStrategyByDate 按日期查询盘前策略
func (s *StrategyService) GetMorningStrategyByDate(date string) *models.MorningStrategy {
	return agent.NewMorningStrategyApi().GetMorningStrategyByDate(date)
}

// GetLatestMorningStrategy 查询最近一条盘前策略
func (s *StrategyService) GetLatestMorningStrategy() *models.MorningStrategy {
	return agent.NewMorningStrategyApi().GetLatestMorningStrategy()
}

// GetMorningStrategyList 分页查询历史盘前策略
func (s *StrategyService) GetMorningStrategyList(page int, pageSize int) *models.MorningStrategyPageData {
	return agent.NewMorningStrategyApi().GetMorningStrategyList(page, pageSize)
}

// DeleteMorningStrategy 删除盘前策略
func (s *StrategyService) DeleteMorningStrategy(id uint) string {
	err := agent.NewMorningStrategyApi().DeleteMorningStrategy(id)
	if err != nil {
		return fmt.Sprintf("删除失败：%v", err)
	}
	return "删除成功"
}

// ValidateCronExpr
//
//	@Description: 验证 Cron 表达式
//	@receiver a
//	@param expr Cron 表达式
//	@return string 验证结果
func (s *StrategyService) ValidateCronExpr(expr string) string {
	err := agent.NewCronTaskApi().ValidateCronExpr(expr)
	if err != nil {
		return fmt.Sprintf("无效表达式：%v", err)
	}
	return "有效表达式"
}

// SearchCronTasks
//
//	@Description: 搜索定时任务
//	@receiver a
//	@param keyword 搜索关键词
//	@return []models.CronTask 搜索结果
func (s *StrategyService) SearchCronTasks(keyword string) []models.CronTask {
	return agent.NewCronTaskApi().SearchTasks(keyword)
}

// CalculateNextRunTime 根据 Cron 表达式计算下一次运行时间
// 参数:
//   - cron: Cron 表达式，用于定义任务调度的时间规则
//
// 返回值:
//   - string: 格式化为 "2006-01-02 15:04:05" 的下一次运行时间字符串
func (s *StrategyService) CalculateNextRunTime(cron string) string {
	nextRunTime := agent.NewCronTaskApi().CalculateNextRunTime(cron)
	return nextRunTime.Format("2006-01-02 15:04:05")
}

// CalculateNextRunTimes 根据 Cron 表达式计算未来多次运行时间
// 参数:
//   - cron: Cron 表达式
//   - count: 需要计算的次数
//
// 返回值:
//   - []string: 按时间顺序排序的运行时间列表，格式为 "2006-01-02 15:04:05"
func (s *StrategyService) CalculateNextRunTimes(cron string, count int) []string {
	times := agent.NewCronTaskApi().CalculateNextRunTimes(cron, count)
	result := make([]string, 0, len(times))
	for _, t := range times {
		result = append(result, t.Format("2006-01-02 15:04:05"))
	}
	return result
}

// RunRecommendBacktest 执行 AI 推荐效果回测
func (s *StrategyService) RunRecommendBacktest(periodDays int) (string, error) {
	return agent.NewRecommendBacktestApi().RunBacktest(periodDays)
}

// ListRecommendBacktest 分页查询回测结果（periodDays<=0 表示不限持有期）
func (s *StrategyService) ListRecommendBacktest(page, pageSize, periodDays int) (agent.BacktestPageData, error) {
	return agent.NewRecommendBacktestApi().ListBacktest(page, pageSize, periodDays)
}

// ListRecommendBacktestByPrompt 按提示词过滤分页查询回测结果（periodDays<=0 表示不限持有期）
func (s *StrategyService) ListRecommendBacktestByPrompt(page, pageSize int, prompt, promptType string, periodDays int) (agent.BacktestPageData, error) {
	return agent.NewRecommendBacktestApi().ListBacktestByPrompt(page, pageSize, prompt, promptType, periodDays)
}

// GetRecommendBacktestStats 获取回测聚合统计（periodDays<=0 表示混合全部持有期）
func (s *StrategyService) GetRecommendBacktestStats(periodDays int) (*agent.BacktestStats, error) {
	return agent.NewRecommendBacktestApi().BacktestStats(periodDays)
}

// GetPromptTemplateBacktestStats 获取按提示词模板聚合的回测统计（不含净值曲线，按评分降序）
func (s *StrategyService) GetPromptTemplateBacktestStats(periodDays int) ([]*agent.TemplateStat, error) {
	return agent.NewRecommendBacktestApi().TemplateBacktestStats(periodDays)
}

// GetPromptTemplateBacktestDetail 获取单个提示词模板的回测统计（含净值曲线）
func (s *StrategyService) GetPromptTemplateBacktestDetail(templateId, periodDays int) (*agent.TemplateStat, error) {
	return agent.NewRecommendBacktestApi().TemplateBacktestDetail(templateId, periodDays)
}

// BackfillTemplateAttribution 幂等回填历史推荐/回测记录缺失的模板归因（sys_prompt_id / user_prompt_id）
func (s *StrategyService) BackfillTemplateAttribution() (agent.BackfillResult, error) {
	return agent.NewRecommendBacktestApi().BackfillTemplateAttribution()
}

// ListRecommendBacktestByTemplate 按提示词模板 ID 过滤分页查询回测结果（periodDays<=0 表示不限持有期）
func (s *StrategyService) ListRecommendBacktestByTemplate(page, pageSize, templateId, periodDays int) (agent.BacktestPageData, error) {
	return agent.NewRecommendBacktestApi().ListBacktestByTemplate(page, pageSize, templateId, periodDays)
}

// ListRecommendBacktestBySkill 按技能 ID（目录名）过滤分页查询回测结果（periodDays<=0 表示不限持有期）
func (s *StrategyService) ListRecommendBacktestBySkill(page, pageSize int, skillId string, periodDays int) (agent.BacktestPageData, error) {
	return agent.NewRecommendBacktestApi().ListBacktestBySkill(page, pageSize, skillId, periodDays)
}

// CreatePromptBacktestTask 创建并启动提示词模板主动回测任务（异步执行，进度经 promptBacktestProgress 事件推送）
func (s *StrategyService) CreatePromptBacktestTask(params agent.PromptBacktestCreateParams) (*models.PromptBacktestTask, error) {
	return agent.NewPromptBacktestApi().CreatePromptBacktestTask(s.app.ctx, params)
}

// GetPromptBacktestTaskList 获取提示词模板回测任务列表
func (s *StrategyService) GetPromptBacktestTaskList() ([]*models.PromptBacktestTask, error) {
	return agent.NewPromptBacktestApi().GetPromptBacktestTaskList()
}

// GetPromptBacktestTaskDetail 获取回测任务详情（任务 + 各模板统计含净值曲线与 Jaccard 稳定性）
func (s *StrategyService) GetPromptBacktestTaskDetail(taskId uint) (*agent.PromptBacktestTaskDetail, error) {
	return agent.NewPromptBacktestApi().GetPromptBacktestTaskDetail(taskId)
}

// GetPromptBacktestPicks 获取回测任务选股明细分页（templateId>0 时按模板过滤）
func (s *StrategyService) GetPromptBacktestPicks(taskId uint, templateId int, page, pageSize int) (agent.PromptBacktestPickPageData, error) {
	return agent.NewPromptBacktestApi().GetPromptBacktestPicks(taskId, templateId, page, pageSize)
}

// DeletePromptBacktestTask 删除回测任务及其全部选股记录
func (s *StrategyService) DeletePromptBacktestTask(taskId uint) error {
	return agent.NewPromptBacktestApi().DeletePromptBacktestTask(taskId)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *StrategyService) GetHotStrategy() map[string]any {
	return emapi.NewSearchStockApi("").HotStrategy()
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *StrategyService) GetCustomStrategyList(query models.CustomStrategyQuery) *models.CustomStrategyPageData {
	page, err := signalapi.NewCustomStrategyApi().GetCustomStrategyList(&query)
	if err != nil {
		return &models.CustomStrategyPageData{}
	}
	return page
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *StrategyService) GetAllCustomStrategies() *[]models.CustomStrategy {
	return signalapi.NewCustomStrategyApi().GetAllCustomStrategies()
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *StrategyService) SaveCustomStrategy(strategy models.CustomStrategy) string {
	return signalapi.NewCustomStrategyApi().SaveCustomStrategy(strategy)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *StrategyService) DeleteCustomStrategy(id uint) string {
	return signalapi.NewCustomStrategyApi().DeleteCustomStrategy(id)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *StrategyService) GetDailyOperationPlanList(query models.DailyOperationPlanQuery) *models.DailyOperationPlanPageData {
	page, err := signalapi.NewDailyOperationPlanApi().GetDailyOperationPlanList(&query)
	if err != nil {
		return &models.DailyOperationPlanPageData{}
	}
	return page
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *StrategyService) GetDailyOperationPlanByID(id uint) *models.DailyOperationPlan {
	plan, err := signalapi.NewDailyOperationPlanApi().GetDailyOperationPlanByID(id)
	if err != nil {
		return &models.DailyOperationPlan{}
	}
	return plan
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *StrategyService) SaveDailyOperationPlan(plan models.DailyOperationPlan) string {
	return signalapi.NewDailyOperationPlanApi().SaveDailyOperationPlan(plan)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *StrategyService) DeleteDailyOperationPlan(id uint) string {
	return signalapi.NewDailyOperationPlanApi().DeleteDailyOperationPlan(id)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *StrategyService) UpdateDailyOperationPlanStatus(id uint, status string) string {
	if err := signalapi.NewDailyOperationPlanApi().UpdateDailyOperationPlanStatus(id, status); err != nil {
		return "更新失败:" + err.Error()
	}
	return "更新成功"
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *StrategyService) UpdateDailyOperationPlanAlert(id uint, enableAlert bool) string {
	if err := signalapi.NewDailyOperationPlanApi().UpdateDailyOperationPlanAlert(id, enableAlert); err != nil {
		return "更新失败:" + err.Error()
	}
	return "更新成功"
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *StrategyService) GetAiRecommendStocksList(query models.AiRecommendStocksQuery) *models.AiRecommendStocksPageData {
	page, err := stockapi.NewAiRecommendStocksService().GetAiRecommendStocksList(&query)
	if err != nil {
		return &models.AiRecommendStocksPageData{}
	}
	return page
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *StrategyService) GetAiRecommendStocksTodayStats(date string, days int) *models.AiRecommendStocksTodayStatsData {
	stats, err := stockapi.NewAiRecommendStocksService().GetAiRecommendStocksTodayStats(date, days)
	if err != nil {
		return &models.AiRecommendStocksTodayStatsData{}
	}
	return stats
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *StrategyService) DeleteAiRecommendStocks(id uint) string {
	err := stockapi.NewAiRecommendStocksService().DeleteAiRecommendStocks(id)
	if err != nil {
		return "删除失败"
	}
	return "删除成功"
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *StrategyService) UpdateAiRecommendStocksAlert(id uint, enableAlert bool) string {
	err := stockapi.NewAiRecommendStocksService().UpdateAiRecommendStocksAlert(id, enableAlert)
	if err != nil {
		return "更新预警状态失败"
	}
	return "更新预警状态成功"
}
