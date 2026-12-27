package main

import (
	"context"
	"encoding/json"
	llmapi "go-stock/backend/data/llm"
	stockapi "go-stock/backend/data/stock"
	"go-stock/backend/db"
	"go-stock/backend/logger"
	"go-stock/backend/models"
	"go-stock/backend/util"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/duke-git/lancet/v2/convertor"
	"github.com/go-resty/resty/v2"
)

// 根包测试约定：
//   - 数据库由 main_test.go 的 TestMain 统一初始化到临时目录，用例内不要再调用 db.Init；
//   - 联网探针 / 需要 GUI 的探针一律加 testing.Short() 守卫，CI 用 `go test -short` 保证结果确定；
//   - 本地需要跑这些探针时用 `go test -run TestXxx .`（不加 -short）即可。

// skipIfShort 统一标记「不适合放进 CI 闸门」的调试型用例。
func skipIfShort(t *testing.T, reason string) {
	t.Helper()
	if testing.Short() {
		t.Skip("跳过调试型用例（-short）: " + reason)
	}
}

// @Author spark
// @Date 2025/2/24 9:35
// @Desc
// -----------------------------------------------------------------------------------
func TestIsHKTradingTime(t *testing.T) {
	skipIfShort(t, "isHKTradingDay 会请求东方财富 K 线接口判断港股节假日")
	f := IsHKTradingTime(time.Now())
	t.Log(f)
}

func TestIsUSTradingTime(t *testing.T) {
	skipIfShort(t, "checkUSHolidayAPI 依赖 fincalapi.com 外部接口")

	date := time.Now()
	hour, minute, _ := date.Clock()
	logger.SugaredLogger.Infof("当前时间: %d:%d", hour, minute)

	t.Log(IsUSTradingTime(time.Now()))
}

func TestCheckStockBaseInfo(t *testing.T) {
	skipIfShort(t, "CheckStockBaseInfo 需联网拉取股票基础信息")
	NewApp().CheckStockBaseInfo(context.Background())
}

func TestJson(t *testing.T) {
	skipIfShort(t, "调试用序列化验证，无断言")
	jsonStr := "{\n\t\t\"id\" : 3334,\n\t\t\"created_at\" : \"2025-02-28 16:49:31.8342514+08:00\",\n\t\t\"updated_at\" : \"2025-02-28 16:49:31.8342514+08:00\",\n\t\t\"deleted_at\" : null,\n\t\t\"code\" : \"PUK.US\",\n\t\t\"name\" : \"英国保诚集团\",\n\t\t\"full_name\" : \"\",\n\t\t\"e_name\" : \"\",\n\t\t\"exchange\" : \"NASDAQ\",\n\t\t\"type\" : \"stock\",\n\t\t\"is_del\" : 0,\n\t\t\"bk_name\" : null,\n\t\t\"bk_code\" : null\n\t}"

	v := &models.StockInfoUS{}
	json.Unmarshal([]byte(jsonStr), v)
	logger.SugaredLogger.Infof("v:%+v", v)

	// 写入 TestMain 提供的临时库，不再触碰用户真实 stock.db
	db.Dao.Model(v).Updates(v)
}

func TestUpdateCheck(t *testing.T) {
	skipIfShort(t, "请求 GitHub Releases API")

	releaseVersion := &models.GitHubReleaseVersion{}
	_, err := resty.New().R().
		SetResult(releaseVersion).
		SetHeader("Accept", "application/vnd.github+json").
		SetHeader("X-GitHub-Api-Version", "2022-11-28").
		Get("https://api.github.com/repos/ArvinLovegood/go-stock/releases/latest")
	//  https://api.github.com/repos/OWNER/REPO/releases/latest
	if err != nil {
		logger.SugaredLogger.Errorf("get github release version error:%s", err.Error())
		return
	}
	logger.SugaredLogger.Infof("releaseVersion:%+v", releaseVersion)
}

func TestGetScreenResolution(t *testing.T) {
	skipIfShort(t, "需要真实桌面环境，CI 无 GUI")

	x, y, w, h, err := getScreenResolution()
	if err != nil {
		logger.SugaredLogger.Errorf("get screen resolution error:%s", err.Error())
		return
	}
	logger.SugaredLogger.Infof("x:%d,y:%d,w:%d,h:%d", x, y, w, h)

}

func TestCheckUpdate(t *testing.T) {
	skipIfShort(t, "CheckUpdate 需联网请求 GitHub / 赞助信息接口")
	NewApp().CheckUpdate(1)
}

func TestGetAiRecommendStocksList(t *testing.T) {
	str := "{\"startDate\": \"2026-03-20 00:00:00\", \"endDate\": \"2026-03-27 23:59:59\", \"page\": 1, \"pageSize\": 5000}"
	query := &models.AiRecommendStocksQuery{}
	json.Unmarshal([]byte(str), query)

	pageData, err := stockapi.NewAiRecommendStocksService().GetAiRecommendStocksList(query)
	// 出错或返回 nil 时先兜底再取字段，否则 pageData.List 会空指针 panic
	if err != nil || pageData == nil {
		logger.SugaredLogger.Warnf("GetAiRecommendStocksList 返回异常: err=%v", err)
		pageData = &models.AiRecommendStocksPageData{}
	}
	logger.SugaredLogger.Infof("pageData:%+v", pageData.List)
	var dataExport []models.AiRecommendStocksMdExport
	for _, v := range pageData.List {
		dataExport = append(dataExport, v.ToMdExportStruct())
	}
	content := util.MarkdownTableWithTitle("近期AI分析/推荐股票明细列表", dataExport)
	logger.SugaredLogger.Infof("content:%s", content)
}

func TestSummaryStockNews(t *testing.T) {
	skipIfShort(t, "需要真实大模型配置与联网调用")

	question := "分析今日的市场行情走势是否和券商的观点一致"
	app := NewApp()
	msgs := llmapi.NewDeepSeekOpenAi(app.ctx, 0).NewSummaryStockNewsStreamWithTools(question, nil, app.AiTools, true, nil, nil)

	content := &strings.Builder{}
	for msg := range msgs {
		logger.SugaredLogger.Infof("msg:%+v", msg)
		content.WriteString(msg["content"].(string))
	}
	logger.SugaredLogger.Infof("content:%s", content.String())
}

func TestCalculateNextRunTime(t *testing.T) {
	t.Log(NewApp().CalculateNextRunTime("0 0 0 * * ?"))
}

func TestFetchAiModels(t *testing.T) {
	skipIfShort(t, "需联网请求模型列表接口")

	app := NewApp()
	models := app.FetchAiModels("https://ark.cn-beijing.volces.com/api/v3", "", "", false, "")
	t.Log(models)

}
func TestGetLatestTradingDay(t *testing.T) {
	skipIfShort(t, "GetLatestTradingDay 需联网获取交易日历")

	app := NewApp()
	date := app.GetLatestTradingDay()
	t.Log(date)
}

// TestSponsorInfoRace 复现 crash.log 的竞态场景：
// cron 定时任务（CheckUpdate）并发写 SponsorInfo，同时多个前端页面通过
// Wails 绑定 GetSponsorInfo 并发读。修复前为无锁并发读写，触发
// runtime "concurrent map writes" fatal；修复后应通过 -race 检测。
// 运行：go test -race -run TestSponsorInfoRace -count=1 .
func TestSponsorInfoRace(t *testing.T) {
	// 必须走 NewApp：服务通过 app 反向引用访问共享状态，零值 App 不可用
	app := NewApp()
	raw := []byte(`{"vipLevel":2,"expireDate":"2027-12-31","winDownUrl":"https://example.com/go-stock.exe","macDownUrl":"https://example.com/go-stock.zip","linuxDownUrl":"https://example.com/go-stock"}`)

	var wg sync.WaitGroup
	done := make(chan struct{})

	// 写入方：模拟 cron 触发 CheckUpdate -> setSponsorInfo（整体替换引用）
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 10000; i++ {
			if err := app.setSponsorInfo(raw); err != nil {
				t.Errorf("setSponsorInfo error: %v", err)
				return
			}
		}
		close(done)
	}()

	// 读取方：模拟 4 个前端页面并发调用 GetSponsorInfo（Wails 序列化发生在锁外）
	for w := 0; w < 4; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-done:
					return
				default:
					info := app.GetSponsorInfo()
					_ = convertor.ToString(info["vipLevel"])
					_ = info["winDownUrl"]
				}
			}
		}()
	}

	wg.Wait()
}
