package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"go-stock/backend/agent"
	"go-stock/backend/agent/tools"
	"go-stock/backend/data"
	"go-stock/backend/data/assistant"
	stockcode "go-stock/backend/data/code"
	emapi "go-stock/backend/data/eastmoney"
	fundapi "go-stock/backend/data/fund"
	futures "go-stock/backend/data/futures"
	httpclient "go-stock/backend/data/httpclient"
	klineapi "go-stock/backend/data/kline"
	llmapi "go-stock/backend/data/llm"
	markdownapi "go-stock/backend/data/markdown"
	newsapi "go-stock/backend/data/news"
	"go-stock/backend/data/notify"
	signalapi "go-stock/backend/data/signal"
	"go-stock/backend/data/sponsor"
	stockapi "go-stock/backend/data/stock"
	tdxapi "go-stock/backend/data/tdx"
	toolkit "go-stock/backend/data/toolkit"
	toolsapi "go-stock/backend/data/tools"
	"go-stock/backend/db"
	"go-stock/backend/logger"
	"go-stock/backend/machineid"
	"go-stock/backend/models"
	"go-stock/backend/util"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	// 内嵌 IANA 时区数据库，避免发行版二进制因找不到 GOROOT/lib/time/zoneinfo.zip
	// 导致 time.LoadLocation("Asia/Shanghai") 失败（loc 为 nil 时 Time.In 会 panic）
	_ "time/tzdata"

	"github.com/inconshreveable/go-update"
	"github.com/samber/lo"
	"github.com/stretchr/testify/assert/yaml"
	"golang.org/x/exp/slices"

	"github.com/coocood/freecache"
	"github.com/duke-git/lancet/v2/convertor"
	"github.com/duke-git/lancet/v2/mathutil"
	"github.com/duke-git/lancet/v2/slice"
	"github.com/duke-git/lancet/v2/strutil"
	"github.com/robfig/cron/v3"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// App struct
type App struct {
	ctx          context.Context
	cache        *freecache.Cache
	cron         *cron.Cron
	cronEntrys   map[string]cron.EntryID
	cronEntrysMu sync.Mutex
	AiTools      []toolkit.Tool
	toolsOnce    sync.Once
	// SponsorInfo 会被定时任务（CheckUpdate）写入、Wails 绑定（GetSponsorInfo）与 isVip 并发读取，
	// 必须 sponsorMu 保护，否则触发 runtime "concurrent map writes" fatal 直接闪退
	SponsorInfo map[string]any
	sponsorMu   sync.RWMutex
	VipLevel    int64
	summaryMu   sync.Mutex
	// summarySessions 按 eventName 隔离的进行中总结会话（市场总结、悬浮助手等各用各的事件名，
	// 互不误杀：某一入口的新请求或手动中断只取消自己事件名下的会话）
	summarySessions    map[string]*summarySession
	agentMu            sync.Mutex
	agentSessions      map[string]*agentRunSession
	stockAlertMu       sync.Mutex
	stockAlertLastSent map[string]time.Time
	priceAtAlertReset  map[string]float64
	tdxUnusualMonitor  tdxUnusualMonitor
	feishuBotMu        sync.Mutex
	feishuBot          *agent.FeishuBot
}

// NewApp creates a new App application struct
func NewApp() *App {
	cacheSize := 512 * 1024
	cache := freecache.NewCache(cacheSize)
	c := cron.New(cron.WithSeconds(), cron.WithChain(cron.Recover(cron.DefaultLogger)))
	c.Start()
	return &App{
		cache:              cache,
		cron:               c,
		cronEntrys:         make(map[string]cron.EntryID),
		agentSessions:      make(map[string]*agentRunSession),
		summarySessions:    make(map[string]*summarySession),
		stockAlertLastSent: make(map[string]time.Time),
		priceAtAlertReset:  make(map[string]float64),
	}
}

func (a *App) getAiTools() []toolkit.Tool {
	a.toolsOnce.Do(func() {
		a.AiTools = toolsapi.Tools(a.AiTools)
	})
	return a.AiTools
}

func (a *App) setCronEntry(key string, id cron.EntryID) {
	a.cronEntrysMu.Lock()
	a.cronEntrys[key] = id
	a.cronEntrysMu.Unlock()
}

func (a *App) getCronEntry(key string) (cron.EntryID, bool) {
	a.cronEntrysMu.Lock()
	id, exists := a.cronEntrys[key]
	a.cronEntrysMu.Unlock()
	return id, exists
}

func (a *App) removeCronEntry(key string) {
	a.cronEntrysMu.Lock()
	delete(a.cronEntrys, key)
	a.cronEntrysMu.Unlock()
}

// setSponsorInfo 在局部 map 上完成 JSON 解析后整体替换引用，
// 避免向共享 map 写入 key 时与并发读发生竞态。
func (a *App) setSponsorInfo(raw []byte) error {
	info := make(map[string]any)
	if err := json.Unmarshal(raw, &info); err != nil {
		return err
	}
	a.sponsorMu.Lock()
	a.SponsorInfo = info
	a.sponsorMu.Unlock()
	return nil
}

// getSponsorInfoCopy 返回 SponsorInfo 的浅拷贝快照。
// Wails 对返回值的序列化发生在锁之外的 goroutine，必须返回拷贝而非引用。
func (a *App) getSponsorInfoCopy() map[string]any {
	a.sponsorMu.RLock()
	defer a.sponsorMu.RUnlock()
	if a.SponsorInfo == nil {
		return map[string]any{}
	}
	info := make(map[string]any, len(a.SponsorInfo))
	for k, v := range a.SponsorInfo {
		info[k] = v
	}
	return info
}

func (a *App) GetSponsorInfo() map[string]any {
	return a.getSponsorInfoCopy()
}

// GetEffectiveSponsorVip 从本地配置解密赞助信息并判断当前是否在 VIP 有效期内
// （与 ai-assistant-web / sponsor.EffectiveSponsorVipStatus 一致）。
// 返回值同时带上未生效原因与赞助码中的时间，使「关于页显示 VIP2，功能却提示权限不足」这类
// 展示与门控不一致的问题可以直接在界面上看到原因。
func (a *App) GetEffectiveSponsorVip() map[string]any {
	status := sponsor.EffectiveSponsorVipStatus()
	return map[string]any{
		"vipLevel":  status.Level,
		"active":    status.Active,
		"reason":    status.Reason,
		"user":      status.User,
		"startTime": status.StartTime,
		"endTime":   status.EndTime,
		"authTime":  status.AuthTime,
	}
}

func (a *App) GetMachineId() string {
	return machineid.GetMachineId()
}

func (a *App) CheckDeviceBinding(token string, apiBase string) map[string]any {
	uuid := machineid.GetMachineId()
	result := map[string]any{
		"bound":       false,
		"deviceCount": 0,
		"maxDevices":  5,
	}

	if token == "" || apiBase == "" {
		return result
	}

	url := fmt.Sprintf("%s/user/device-check?uuid=%s", apiBase, uuid)
	resp, err := httpclient.SharedHTTPClient.R().
		SetHeader("Authorization", "Bearer "+token).
		Get(url)
	if err != nil {
		return result
	}

	var respData struct {
		Code int `json:"code"`
		Data struct {
			Bound       bool `json:"bound"`
			DeviceCount int  `json:"deviceCount"`
			MaxDevices  int  `json:"maxDevices"`
		} `json:"data"`
	}
	if err := json.Unmarshal(resp.Body(), &respData); err != nil {
		return result
	}
	if respData.Code != 0 {
		return result
	}

	result["bound"] = respData.Data.Bound
	result["deviceCount"] = respData.Data.DeviceCount
	result["maxDevices"] = respData.Data.MaxDevices
	return result
}

// promptPlazaTryTimeout 单次广场请求超时：主地址无响应时尽快回退备用地址，
// 避免沿用全局 300s 超时导致界面长时间无响应。
const promptPlazaTryTimeout = 15 * time.Second

// PromptPlazaRequest 以 Go 后端代理的方式请求提示词广场 API，
// 规避 macOS WKWebView 的 App Transport Security 对明文 HTTP 的限制，
// 前端不应直接 fetch 远程广场接口。
// 主地址网络层不可用（超时/连接失败）时自动回退备用地址重试，见 data.PromptPlazaApiBases。
// method: GET/POST/PUT/DELETE
// apiBase: 广场 API 根地址，如 https://go-stock.sparkmemory.top/api；为空时按默认主地址处理
// path: 接口路径，如 /auth/register
// query: URL 查询参数，可为 nil；nil 值与空字符串会被跳过，与前端原 fetch 行为一致
// body: 请求体 JSON 字符串，可为空
// token: 鉴权 token，可为空
// 返回响应体解析后的 map（含 code/message/data），网络或解析失败时 code != 0。
func (a *App) PromptPlazaRequest(method, apiBase, path string, query map[string]any, body, token string) map[string]any {
	result := map[string]any{"code": -1, "message": "", "data": nil}
	params := make(map[string]string, len(query))
	for k, v := range query {
		if v == nil {
			continue
		}
		s := fmt.Sprintf("%v", v)
		if s == "" {
			continue
		}
		params[k] = s
	}

	bases := data.PromptPlazaApiBases(apiBase)
	client := httpclient.CreateHTTPClientWithTimeout(promptPlazaTryTimeout)
	var lastErr error
	for i, base := range bases {
		url := strings.TrimRight(base, "/") + path
		req := client.R().SetHeader("Content-Type", "application/json")
		if token != "" {
			req = req.SetHeader("Authorization", "Bearer "+token)
		}
		if len(params) > 0 {
			req = req.SetQueryParams(params)
		}
		if body != "" {
			req = req.SetBody(body)
		}

		resp, err := req.Execute(strings.ToUpper(method), url)
		if err != nil {
			// 网络层失败（超时/连接失败）：主地址不可用时回退备用地址重试
			lastErr = err
			if i+1 < len(bases) {
				logger.SugaredLogger.Warnf("广场请求失败，回退备用地址重试：%s | err=%v", url, err)
			}
			continue
		}

		var respData map[string]any
		if err := json.Unmarshal(resp.Body(), &respData); err != nil {
			result["message"] = "响应解析失败: " + err.Error()
			return result
		}
		if respData == nil {
			respData = map[string]any{}
		}
		if _, ok := respData["code"]; !ok {
			respData["code"] = -1
		}
		return respData
	}

	if lastErr != nil {
		result["message"] = lastErr.Error()
	}
	return result
}

func (a *App) QuitApp() {
	if a.ctx != nil {
		if a.cron != nil {
			a.cron.Stop()
		}
		runtime.Quit(a.ctx)
	}
}
func (a *App) CheckSponsorCode(sponsorCode string) map[string]any {
	// 归一化后再持久化：粘贴常带入换行/零宽字符，存库时必须先洗掉，
	// 否则每次读取都要重新清洗，展示端与校验端还可能看到不同的值。
	sponsorCode = sponsor.NormalizeSponsorCode(sponsorCode)
	if sponsorCode == "" {
		return map[string]any{"code": 0, "msg": "赞助码不能为空,请输入正确的赞助码!"}
	}
	raw, err := sponsor.DecodeSponsorCode(sponsorCode, BuildKey)
	if err != nil || len(raw) == 0 {
		logger.SugaredLogger.Errorf("赞助码校验失败: %v", err)
		// 区分"复制带入不可见字符"与"码本身无效"：前者用户重新完整复制即可解决，
		// 后者需要联系发码方；不给区分的话用户只能反复重试同一个码。
		if errors.Is(err, sponsor.ErrSponsorCodeFormat) {
			return map[string]any{
				"code": 0,
				"msg":  "赞助码格式不正确（可能复制时带入了换行或不可见字符），请重新完整复制后重试!",
			}
		}
		return map[string]any{
			"code": 0,
			"msg":  "赞助码错误，请输入正确的赞助码!",
		}
	}

	// 校验通过后，将赞助码持久化到 Settings 中
	config := data.GetSettingConfig()
	// 只在赞助码变更时写库，避免无谓更新
	if config.SponsorCode != sponsorCode {
		config.SponsorCode = sponsorCode
		data.UpdateConfig(config)
	}

	return map[string]any{
		"code": 1,
		"msg":  "赞助码校验成功，感谢您的支持!",
	}
}

func (a *App) CheckUpdate(flag int) {
	// 手动检查（flag==1）时向前端持续反馈进度。
	// GitHub API 与代理测速在国内网络下可能耗时数十秒，若中间状态不推送，
	// 界面从点击到出结果之间会完全没有响应。
	manualCheck := flag == 1 && a.ctx != nil
	emitStatus := func(phase, message string) {
		if !manualCheck {
			return
		}
		runtime.EventsEmit(a.ctx, "updateCheckStatus", map[string]any{"phase": phase, "message": message})
	}
	emitFailed := func(stage, message string) {
		if !manualCheck {
			return
		}
		runtime.EventsEmit(a.ctx, "updateCheckFailed", map[string]any{
			"stage":       stage,
			"message":     message,
			"releasesUrl": "https://github.com/ArvinLovegood/go-stock/releases",
		})
	}
	emitDone := func(hasUpdate bool) {
		if !manualCheck {
			return
		}
		runtime.EventsEmit(a.ctx, "updateCheckDone", map[string]any{"hasUpdate": hasUpdate})
	}

	emitStatus("connecting", "正在连接更新服务器...")

	sponsorCode := strutil.Trim(a.GetConfig().SponsorCode)
	if sponsorCode != "" {
		raw, err := sponsor.DecodeSponsorCode(sponsorCode, BuildKey)
		if err != nil {
			logger.SugaredLogger.Errorf("赞助码校验失败: %s", err.Error())
			emitFailed("sponsor", "赞助码校验失败，无法检查更新。")
			return
		}
		if err = a.setSponsorInfo(raw); err != nil {
			logger.SugaredLogger.Error(err.Error())
			emitFailed("sponsor", "赞助码校验失败，无法检查更新。")
			return
		}
	}

	// 定制版本：不检查新版本、不启用自动更新（启动检查/定时检查/手动检查均在此拦截），
	// 仅保留赞助码解密与 VIP 等级判定（VIP2 及以上仍同步资讯）
	if CustomBuild {
		if _, vipLevel, ok := a.isVip(sponsorCode, "", &models.GitHubReleaseVersion{}); ok {
			level, _ := convertor.ToInt(vipLevel)
			a.VipLevel = level
			if level >= 2 {
				go a.syncNews()
			}
		}
		emitDone(false)
		return
	}

	updateChannel := a.GetConfig().UpdateChannel
	if updateChannel == "" {
		updateChannel = "release"
	}

	githubApiHeaders := map[string]string{
		"Accept":               "application/vnd.github+json",
		"X-GitHub-Api-Version": "2022-11-28",
	}

	// 共享客户端超时 300s：GitHub 不可达时手动检查会长时间挂起，必须尽快失败并给出提示
	apiClient := httpclient.CreateHTTPClientWithTimeout(20 * time.Second)

	releaseVersion := &models.GitHubReleaseVersion{}
	if updateChannel == "release" {
		resp, err := apiClient.R().
			SetHeaders(githubApiHeaders).
			SetResult(releaseVersion).
			Get("https://api.github.com/repos/ArvinLovegood/go-stock/releases/latest")
		if err != nil {
			logger.SugaredLogger.Errorf("get github release version error:%s", err.Error())
			emitFailed("metadata", "无法连接更新服务器，请检查网络后重试。")
			return
		}
		if resp.StatusCode() != 200 {
			logger.SugaredLogger.Errorf("get github release version failed, status:%d", resp.StatusCode())
			emitFailed("metadata", fmt.Sprintf("更新服务器返回异常状态(%d)，请稍后重试。", resp.StatusCode()))
			return
		}
	} else {
		var releases []models.GitHubReleaseVersion
		resp, err := apiClient.R().
			SetHeaders(githubApiHeaders).
			SetResult(&releases).
			Get("https://api.github.com/repos/ArvinLovegood/go-stock/releases")
		if err != nil {
			logger.SugaredLogger.Errorf("get github releases error:%s", err.Error())
			emitFailed("metadata", "无法连接更新服务器，请检查网络后重试。")
			return
		}
		if resp.StatusCode() != 200 {
			logger.SugaredLogger.Errorf("get github releases failed, status:%d", resp.StatusCode())
			emitFailed("metadata", fmt.Sprintf("更新服务器返回异常状态(%d)，请稍后重试。", resp.StatusCode()))
			return
		}
		if len(releases) == 0 {
			logger.SugaredLogger.Errorf("no releases found")
			emitFailed("metadata", "未获取到任何发布版本，请稍后重试。")
			return
		}
		if updateChannel == "pre" {
			for _, r := range releases {
				if !r.Draft {
					releaseVersion = &r
					break
				}
			}
			if releaseVersion.TagName == "" {
				releaseVersion = &releases[0]
			}
		} else {
			releaseVersion = &releases[0]
		}
	}

	if _, vipLevel, ok := a.isVip(sponsorCode, "", releaseVersion); ok {
		level, _ := convertor.ToInt(vipLevel)
		a.VipLevel = level
		if level >= 2 {
			go a.syncNews()
		}
	}

	if releaseVersion.TagName != Version {
		emitStatus("preparing", "发现新版本 "+releaseVersion.TagName+"，正在准备更新...")

		tag := &models.Tag{}
		tagResp, tagErr := apiClient.R().
			SetHeaders(githubApiHeaders).
			SetResult(tag).
			Get("https://api.github.com/repos/ArvinLovegood/go-stock/git/ref/tags/" + releaseVersion.TagName)
		if tagErr == nil && tagResp.StatusCode() == 200 && tag.Object.Url != "" {
			releaseVersion.Tag = *tag
			commit := &models.Commit{}
			commitResp, commitErr := apiClient.R().
				SetHeaders(githubApiHeaders).
				SetResult(commit).
				Get(tag.Object.Url)
			if commitErr == nil && commitResp.StatusCode() == 200 {
				releaseVersion.Commit = *commit
			}
		}

		// 优先展示 Release 说明（Body），仅当其为空时才回退到 tag 指向的提交信息，
		// 否则版本提交（如 "release: vX.Y.Z"）会覆盖真正的更新内容。
		// 提交信息为无意义的版本号提交（如 "release: v2026.11.27.2"）时同样视为空，
		// 避免通知里只显示一个版本号而没有更新内容。
		commitMessage := strings.TrimSpace(releaseVersion.Body)
		if commitMessage == "" && releaseVersion.Commit.Message != "" {
			msg := strings.TrimSpace(releaseVersion.Commit.Message)
			if !isTrivialReleaseCommit(msg, releaseVersion.TagName) {
				commitMessage = msg
			}
		}
		if commitMessage == "" {
			// Body 与提交信息均无有效内容时给出引导文案，避免通知里除进度条外一片空白
			commitMessage = "本次更新详情请前往 GitHub 发布页查看。"
		}

		downloadUrl := ""
		assetName := ""
		if IsMacOS() {
			// macOS 下载 .app bundle 完整包（含 Info.plist/资源/签名），整体替换生效；
			// 裸二进制替换会破坏代码签名且在 App Translocation/DMG 场景必然失败
			assetName = "go-stock-darwin-universal.zip"
		} else {
			// Windows/Linux 优先下载 ZIP 压缩包（体积约为裸二进制的 1/3，节省流量、加快更新），
			// 下载后本地解压出可执行文件再替换；Release 未提供 ZIP 时回退裸二进制
			assetNames := make([]string, 0, len(releaseVersion.Assets))
			for _, asset := range releaseVersion.Assets {
				assetNames = append(assetNames, asset.Name)
			}
			assetName = pickUpdateAssetName(assetNames)
		}

		assetFound := false
		for _, asset := range releaseVersion.Assets {
			if asset.Name == assetName {
				downloadUrl = asset.BrowserDownloadUrl
				assetFound = true
				break
			}
		}

		if downloadUrl == "" {
			downloadUrl = fmt.Sprintf("https://github.com/ArvinLovegood/go-stock/releases/download/%s/%s", releaseVersion.TagName, assetName)
		}

		// 当前平台的安装包未包含在该 Release 中（如历史版本未发布 Linux 资产）时，
		// 所有下载源必然 404，直接失败并引导手动下载，避免无谓的测速与重试。
		// 赞助码用户可能配置了自定义 CDN 地址（winDownUrl 等），不在此拦截。
		if !assetFound && sponsorCode == "" {
			logger.SugaredLogger.Errorf("release %s 中未找到当前平台的安装包: %s", releaseVersion.TagName, assetName)
			emitDone(true)
			go runtime.EventsEmit(a.ctx, "updateDownloadFailed", map[string]any{
				"downloadId": fmt.Sprintf("update-%d", time.Now().UnixNano()),
				"version":    releaseVersion.TagName,
				"error":      "该版本未发布当前平台的安装包，请前往发布页手动下载。",
				"manualLinks": map[string]any{
					"mirror":   "https://gh.927223.xyz/" + downloadUrl,
					"original": downloadUrl,
				},
			})
			return
		}

		originalDownloadUrl := downloadUrl
		downloadUrl, _, _ = a.isVip(sponsorCode, downloadUrl, releaseVersion)
		mirrorDownloadUrl := "https://gh.927223.xyz/" + originalDownloadUrl
		replaceTip := "下载后请替换当前程序文件即可完成更新。"
		if strings.HasSuffix(assetName, ".zip") {
			replaceTip = "下载后请解压，并用其中的程序文件替换当前程序即可完成更新。"
		}
		manualDownloadTip := fmt.Sprintf("\n手动下载链接(加速镜像): %s\n手动下载链接(原始地址): %s\n%s", mirrorDownloadUrl, originalDownloadUrl, replaceTip)

		var totalSize int64
		for _, asset := range releaseVersion.Assets {
			if asset.Name == assetName {
				totalSize = int64(asset.Size)
				break
			}
		}

		useProxy := httpclient.IsGitHubURL(originalDownloadUrl)
		var bestProxy string
		var proxySpeed float64
		var ranked []httpclient.ProxySpeed
		if useProxy {
			emitStatus("speedtest", "正在测速选择最快的下载通道，可能需要几秒钟...")
			// 取速度 TopN 的镜像作为分片下载源（分片调度会剔除实测偏慢的源）
			ranked = httpclient.RankProxies(a.ctx, originalDownloadUrl, 4)
			if len(ranked) > 0 {
				bestProxy, proxySpeed = ranked[0].Proxy, ranked[0].Speed
			}
		}

		var sources []downloadSource
		if useProxy {
			for _, r := range ranked {
				if r.Proxy == "" {
					continue
				}
				sources = append(sources, downloadSource{
					url:   httpclient.ProxyDownloadURL(originalDownloadUrl, r.Proxy),
					proxy: r.Proxy, speed: r.Speed, isZip: isZipUpdateURL(originalDownloadUrl),
				})
			}
		}
		sources = append(sources, downloadSource{url: downloadUrl, isZip: isZipUpdateURL(downloadUrl)})
		if downloadUrl != originalDownloadUrl {
			sources = append(sources, downloadSource{url: originalDownloadUrl, proxy: "直连", isZip: isZipUpdateURL(originalDownloadUrl)})
		}
		sources = append(sources, downloadSource{url: mirrorDownloadUrl, proxy: "gh.927223.xyz", isZip: isZipUpdateURL(mirrorDownloadUrl)})

		emitDone(true)

		downloadID := fmt.Sprintf("update-%d", time.Now().UnixNano())
		go runtime.EventsEmit(a.ctx, "updateDownloadStart", map[string]any{
			"downloadId": downloadID,
			"version":    releaseVersion.TagName,
			"total":      totalSize,
			"proxy":      bestProxy,
			"proxySpeed": proxySpeed,
			"message":    commitMessage,
			"useProxy":   useProxy,
		})

		tmpFile, err := os.CreateTemp("", "go-stock-update-*.tmp")
		if err != nil {
			logger.SugaredLogger.Errorf("create temp file error: %s", err.Error())
			go runtime.EventsEmit(a.ctx, "updateDownloadFailed", map[string]any{
				"downloadId": downloadID,
				"version":    releaseVersion.TagName,
				"error":      "无法创建临时文件: " + err.Error(),
				"manualLinks": map[string]any{
					"mirror":   mirrorDownloadUrl,
					"original": originalDownloadUrl,
				},
			})
			return
		}
		tmpPath := tmpFile.Name()
		tmpFile.Close()
		defer os.Remove(tmpPath)

		var downloadSuccess bool
		// 自适应下载：先用测速最快的源单流下载（单流对多数镜像已能跑满带宽），
		// 源被限速导致速度过低时自动切换多源分片并行下载；仍失败再逐源单流重试
		if err := a.downloadUpdateAdaptive(sources, tmpPath, totalSize, downloadID); err == nil {
			downloadSuccess = true
		} else {
			logger.SugaredLogger.Warnf("adaptive download failed: %s, trying sources one by one", err.Error())
			_ = os.Remove(tmpPath)
			go runtime.EventsEmit(a.ctx, "downloadProgress", map[string]any{
				"downloadId": downloadID,
				"status":     "retrying",
			})
		}
		if !downloadSuccess {
			for i, src := range sources {
				err := a.downloadUpdate(src.url, tmpPath, totalSize, downloadID, src.proxy)
				if err != nil {
					logger.SugaredLogger.Warnf("download from %s error: %s, trying next...", src.url, err.Error())
					go runtime.EventsEmit(a.ctx, "downloadProgress", map[string]any{
						"downloadId":    downloadID,
						"status":        "retrying",
						"attempt":       i + 1,
						"totalAttempts": len(sources),
						"proxy":         src.proxy,
					})
					continue
				}
				fileInfo, statErr := os.Stat(tmpPath)
				if statErr != nil || fileInfo.Size() < 1024*500 {
					logger.SugaredLogger.Warnf("download from %s file size invalid, trying next...", src.url)
					continue
				}
				downloadSuccess = true
				break
			}
		}

		if !downloadSuccess {
			go runtime.EventsEmit(a.ctx, "updateDownloadFailed", map[string]any{
				"downloadId": downloadID,
				"version":    releaseVersion.TagName,
				"error":      "所有下载源均失败",
				"manualLinks": map[string]any{
					"mirror":   mirrorDownloadUrl,
					"original": originalDownloadUrl,
				},
			})
			return
		}

		go runtime.EventsEmit(a.ctx, "updateDownloadComplete", map[string]any{
			"downloadId": downloadID,
			"version":    releaseVersion.TagName,
		})

		// macOS：解压 .app bundle 并整体替换（见 update_helper_darwin.go），
		// 成功后下次打开应用即为新版本，不强制重启
		if IsMacOS() {
			if err := ApplyMacUpdate(tmpPath); err != nil {
				logger.SugaredLogger.Error("macOS 更新失败: ", err.Error())
				go runtime.EventsEmit(a.ctx, "updateDownloadFailed", map[string]any{
					"downloadId": downloadID,
					"version":    releaseVersion.TagName,
					"error":      err.Error(),
					"manualLinks": map[string]any{
						"mirror":   mirrorDownloadUrl,
						"original": originalDownloadUrl,
					},
				})
				return
			}
			// 更新就绪，由前端弹出「是否立即重启」提示
			go runtime.EventsEmit(a.ctx, "updateApplied", map[string]any{
				"version": releaseVersion.TagName,
				"message": "版本更新完成，重启应用后即可使用新版本。",
			})
			return
		}

		// ZIP 更新包（按文件内容魔数判断，不依赖 URL 后缀）：解出其中的可执行文件再替换
		payloadPath := tmpPath
		if hasZipMagic(tmpPath) {
			binPath, extractErr := extractUpdateBinary(tmpPath)
			if extractErr != nil {
				logger.SugaredLogger.Errorf("更新包解压失败: %s", extractErr.Error())
				go runtime.EventsEmit(a.ctx, "updateDownloadFailed", map[string]any{
					"downloadId": downloadID,
					"version":    releaseVersion.TagName,
					"error":      "更新包解压失败：" + extractErr.Error(),
					"manualLinks": map[string]any{
						"mirror":   mirrorDownloadUrl,
						"original": originalDownloadUrl,
					},
				})
				return
			}
			defer os.Remove(binPath)
			payloadPath = binPath
		}

		body, err := os.ReadFile(payloadPath)
		if err != nil {
			logger.SugaredLogger.Errorf("read downloaded file error: %s", err.Error())
			go runtime.EventsEmit(a.ctx, "newsPush", map[string]any{
				"time":    "新版本：" + releaseVersion.TagName,
				"isRed":   true,
				"source":  "go-stock",
				"content": commitMessage + "\n新版本下载失败(无法读取临时文件)。" + manualDownloadTip,
			})
			return
		}

		err = update.Apply(bytes.NewReader(body), update.Options{})
		if err != nil {
			logger.SugaredLogger.Error("更新失败: ", err.Error())
			if !IsRunningAsAdmin() {
				go runtime.EventsEmit(a.ctx, "updateNeedAdmin", map[string]any{
					"version": releaseVersion.TagName,
					"message": commitMessage,
				})
			} else {
				go runtime.EventsEmit(a.ctx, "updateVersion", releaseVersion)
			}
			return
		} else {
			// 更新已替换到磁盘，重启后生效；由前端弹出「是否立即重启」提示
			go runtime.EventsEmit(a.ctx, "updateApplied", map[string]any{
				"version": releaseVersion.TagName,
				"message": "版本更新完成，重启应用后即可使用新版本。",
			})
		}
	} else {
		emitDone(false)
		if flag == 1 {
			go runtime.EventsEmit(a.ctx, "newsPush", map[string]any{
				"time":    "当前版本：" + Version,
				"isRed":   true,
				"source":  "go-stock",
				"content": "当前版本无更新",
			})
		}

	}

}

// isTrivialReleaseCommit 判断提交信息是否为无意义的版本发布提交（如 "release: v2026.11.27.2"）。
// 这类提交不包含任何更新内容，通知展示时应跳过，避免更新提醒里只出现一个版本号。
func isTrivialReleaseCommit(message, tagName string) bool {
	msg := strings.ToLower(strings.TrimSpace(message))
	// 提交信息与 tag 名一致视为版本提交
	if msg == strings.ToLower(strings.TrimSpace(tagName)) {
		return true
	}
	// 形如 "release: vX.Y.Z" / "release vX.Y.Z" / "发布 vX.Y.Z" 的提交，
	// 前缀后仅剩纯版本号才算无意义提交，"release: 修复 xx 问题" 应正常展示
	releasePrefixes := []string{"release:", "release ", "发布", "版本发布", "bump version", "bump to"}
	for _, prefix := range releasePrefixes {
		if strings.HasPrefix(msg, prefix) {
			return isVersionOnly(strings.TrimSpace(strings.TrimPrefix(msg, prefix)))
		}
	}
	return false
}

// isVersionOnly 判断字符串是否为纯版本号（可选 v 前缀 + 数字点分串，如 "v2026.11.27.2"）
func isVersionOnly(s string) bool {
	s = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(s), "v"))
	if s == "" {
		return true
	}
	for _, r := range s {
		if (r < '0' || r > '9') && r != '.' {
			return false
		}
	}
	return true
}

// buildRestartArgs 构造重启命令参数：注入 -wait-parent=<当前进程PID>，
// 新进程在 main 启动阶段等待当前进程完全退出（释放单实例锁）后再启动；
// 同时剔除历史残留的 -wait-parent 参数，避免重启链中等待陈旧 PID
func buildRestartArgs() []string {
	args := []string{"-wait-parent=" + strconv.Itoa(os.Getpid())}
	for _, arg := range os.Args[1:] {
		if strings.HasPrefix(arg, "-wait-parent=") {
			continue
		}
		args = append(args, arg)
	}
	return args
}

// downloadSource 更新下载的一个候选源（同一文件的镜像地址）。
type downloadSource struct {
	url, proxy string
	speed      float64 // 测速提示（bytes/s），仅分片下载使用
	isZip      bool    // 该源是否指向 ZIP 压缩包（与裸二进制源不可混合分片下载）
}

// adaptiveSwitchBytes 单流看门狗阈值：15 秒内下载量低于该值（平均 ~546KB/s）
// 判定当前源被限速，切换多源分片并行下载。
const adaptiveSwitchBytes = 8 * 1024 * 1024

// downloadUpdateAdaptive 自适应下载：
// 阶段 1 用测速最快的源单流下载——实测多数镜像单流即可跑满带宽（~5MB/s），
// 多连接只会瓜分镜像的单 IP 限速额度，反而更慢；
// 阶段 2 当 15 秒平均速度过低（源被限速）时，取消单流并切换多源分片并行下载
// （各源带宽可叠加），分片内部会自动剔除实测偏慢的源。
func (a *App) downloadUpdateAdaptive(sources []downloadSource, tmpPath string, totalSize int64, downloadID string) error {
	if len(sources) == 0 {
		return fmt.Errorf("无可用下载源")
	}

	// 阶段 1：最快源单流下载 + 限速看门狗
	ctx, cancel := context.WithCancel(a.ctx)
	defer cancel()
	var downloaded atomic.Int64
	var watchdogFired atomic.Bool
	proxyLabel := sources[0].proxy
	if proxyLabel == "" {
		proxyLabel = "直连"
	}
	done := make(chan error, 1)
	go func() {
		done <- toolkit.DownloadWithProgress(ctx, sources[0].url, tmpPath, totalSize,
			func(d, total int64, percentage, currentSpeed, avgSpeed float64) {
				downloaded.Store(d)
				go runtime.EventsEmit(a.ctx, "downloadProgress", map[string]any{
					"downloadId": downloadID,
					"downloaded": d,
					"total":      total,
					"percentage": percentage,
					"speed":      currentSpeed,
					"avgSpeed":   avgSpeed,
					"proxy":      proxyLabel,
					"status":     "downloading",
				})
			})
	}()
	time.AfterFunc(15*time.Second, func() {
		if downloaded.Load() < adaptiveSwitchBytes {
			watchdogFired.Store(true)
			logger.SugaredLogger.Infof("单流下载 15s 仅 %d bytes（源限速），切换多源分片并行下载", downloaded.Load())
			cancel()
		}
	})
	if err := <-done; err == nil {
		if totalSize > 0 {
			if fi, statErr := os.Stat(tmpPath); statErr != nil || fi.Size() != totalSize {
				return fmt.Errorf("单流下载文件大小不符: %d/%d", fiSizeOf(fi), totalSize)
			}
		}
		return nil
	} else if !watchdogFired.Load() {
		return err // 单流真实失败，交由上层逐源重试
	}

	// 阶段 2：多源分片并行下载（重新覆盖临时文件）。
	// 仅聚合与首选源同格式的源：赞助码自定义 CDN 可能仍指向裸二进制，
	// 与 Release 的 ZIP 字节内容不同，混合分片会拼出损坏文件；异构源留给上层逐源单流重试
	chunkSources := make([]toolkit.DownloadSource, 0, len(sources))
	for _, src := range sources {
		if src.isZip != sources[0].isZip {
			continue
		}
		chunkSources = append(chunkSources, toolkit.DownloadSource{URL: src.url, Proxy: src.proxy, Speed: src.speed})
	}
	return a.downloadUpdateChunked(chunkSources, tmpPath, totalSize, downloadID)
}

func fiSizeOf(fi os.FileInfo) int64 {
	if fi == nil {
		return -1
	}
	return fi.Size()
}

// downloadUpdate 包装 toolkit.DownloadWithProgress，通过 Wails 事件发射下载进度。
func (a *App) downloadUpdate(url string, tmpPath string, totalSize int64, downloadID string, proxy string) error {
	return toolkit.DownloadWithProgress(a.ctx, url, tmpPath, totalSize,
		func(downloaded, total int64, percentage, currentSpeed, avgSpeed float64) {
			go runtime.EventsEmit(a.ctx, "downloadProgress", map[string]any{
				"downloadId": downloadID,
				"downloaded": downloaded,
				"total":      total,
				"percentage": percentage,
				"speed":      currentSpeed,
				"avgSpeed":   avgSpeed,
				"proxy":      proxy,
				"status":     "downloading",
			})
		})
}

// downloadUpdateChunked 包装 toolkit.DownloadChunked，通过 Wails 事件发射分片下载进度。
// 进度事件协议与单流一致（前端无需改动），proxy 字段展示「多源分片」标签。
func (a *App) downloadUpdateChunked(sources []toolkit.DownloadSource, tmpPath string, totalSize int64, downloadID string) error {
	return toolkit.DownloadChunked(a.ctx, sources, tmpPath, totalSize,
		func(downloaded, total int64, percentage, currentSpeed, avgSpeed float64) {
			go runtime.EventsEmit(a.ctx, "downloadProgress", map[string]any{
				"downloadId": downloadID,
				"downloaded": downloaded,
				"total":      total,
				"percentage": percentage,
				"speed":      currentSpeed,
				"avgSpeed":   avgSpeed,
				"proxy":      "多源分片",
				"status":     "downloading",
			})
		})
}

func (a *App) isVip(sponsorCode string, downloadUrl string, releaseVersion *models.GitHubReleaseVersion) (string, string, bool) {
	isVip := false
	vipLevel := "0"
	sponsorCode = strutil.Trim(a.GetConfig().SponsorCode)
	if sponsorCode != "" {
		raw, err := sponsor.DecodeSponsorCode(sponsorCode, BuildKey)
		if err != nil {
			logger.SugaredLogger.Errorf("赞助码校验失败: %s", err.Error())
			return "", "0", false
		}
		if err = a.setSponsorInfo(raw); err != nil {
			logger.SugaredLogger.Error(err.Error())
			return "", "0", false
		}
		// 快照读取：解析期间 map 已被整体替换，这里取锁内拷贝，避免并发遍历/读取竞态
		sponsorInfo := a.getSponsorInfoCopy()
		// 赞助码 JSON 字段类型不保证（如 vipLevel 可能为数字），统一用 convertor.ToString 安全转换，
		// 禁止 .(string) 硬断言（interface conversion panic 会导致整个进程闪退）
		vipLevel = convertor.ToString(sponsorInfo["vipLevel"])
		// 有效期判定与展示端（EffectiveSponsorVipStatus）共用同一份规则：
		// 这里曾用同一个 err 承接三次 time.ParseInLocation，任一字段解析失败都会被后一次的 nil 覆盖，
		// 导致「关于页按原始字段展示为 VIP2，功能门控却判为无效」的两套结论。
		status := sponsor.EvaluateSponsorVipInfo(sponsorInfo)
		isVip = status.Active
		if !isVip {
			logger.SugaredLogger.Warnf("赞助码权益未生效: level=%s reason=%s", vipLevel, status.Reason)
		}

		if IsWindows() || IsLinux() {
			// 资产选择与 CheckUpdate 保持一致：优先 ZIP 压缩包，Release 未提供时回退裸二进制
			assetNames := make([]string, 0, len(releaseVersion.Assets))
			for _, asset := range releaseVersion.Assets {
				assetNames = append(assetNames, asset.Name)
			}
			platformAssetName := pickUpdateAssetName(assetNames)
			customURLKey := "winDownUrl"
			if IsLinux() {
				customURLKey = "linuxDownUrl"
			}
			switch {
			case isVip:
				githubAssetUrl := fmt.Sprintf("https://github.com/ArvinLovegood/go-stock/releases/download/%s/%s", releaseVersion.TagName, platformAssetName)
				if custom := convertor.ToString(sponsorInfo[customURLKey]); custom != "" {
					// 自定义 CDN 地址由发码方维护，可能指向裸二进制，由下载侧按文件内容识别格式
					downloadUrl = custom
				} else {
					downloadUrl = "https://gh.927223.xyz/" + githubAssetUrl
				}
			default:
				downloadUrl = fmt.Sprintf("https://github.com/ArvinLovegood/go-stock/releases/download/%s/%s", releaseVersion.TagName, platformAssetName)
			}
		}
		if IsMacOS() {
			// 必须使用 .app bundle 的 zip 包（见 update_helper_darwin.go），
			// 裸二进制 URL 会导致 ApplyMacUpdate 解压失败
			if isVip {
				if sponsorInfo["macDownUrl"] == nil {
					downloadUrl = fmt.Sprintf("https://gh.927223.xyz/https://github.com/ArvinLovegood/go-stock/releases/download/%s/go-stock-darwin-universal.zip", releaseVersion.TagName)
				} else {
					downloadUrl = convertor.ToString(sponsorInfo["macDownUrl"])
				}
			} else {
				downloadUrl = fmt.Sprintf("https://github.com/ArvinLovegood/go-stock/releases/download/%s/go-stock-darwin-universal.zip", releaseVersion.TagName)
			}
		}
	}

	return downloadUrl, vipLevel, isVip
}

func (a *App) syncNews() {
	defer PanicHandler()
	client := httpclient.SharedHTTPClient
	url := fmt.Sprintf("http://go-stock.sparkmemory.top:16666/FinancialNews/json?since=%d", time.Now().Add(-24*time.Hour).Unix())
	//logger.SugaredLogger.Infof("syncNews:%s", url)
	resp, err := client.R().SetDoNotParseResponse(true).Get(url)
	body := resp.RawBody()
	defer body.Close()
	if err != nil {
		logger.SugaredLogger.Errorf("syncNews error:%s", err.Error())
	}
	scanner := bufio.NewScanner(body)
	for scanner.Scan() {
		//line := scanner.Text()
		//logger.SugaredLogger.Infof("Received data: %s", line)
		news := &models.NtfyNews{}
		err := json.Unmarshal(scanner.Bytes(), news)
		if err != nil {
			return
		}
		dataTime := time.UnixMilli(int64(news.Time * 1000))

		if slice.ContainAny(news.Tags, []string{"外媒资讯", "财联社电报", "新浪财经", "外媒简讯", "外媒"}) {
			isRed := false
			if slice.Contain(news.Tags, "rotating_light") {
				isRed = true
			}
			telegraph := &models.Telegraph{
				Title:           news.Title,
				Content:         news.Message,
				DataTime:        &dataTime,
				IsRed:           isRed,
				Time:            dataTime.Format("15:04:05"),
				Source:          GetSource(news.Tags),
				SentimentResult: signalapi.AnalyzeSentiment(news.Message).Description,
			}
			cnt := int64(0)
			if telegraph.Title == "" {
				db.Dao.Model(telegraph).Where("content=?", telegraph.Content).Count(&cnt)
			} else {
				db.Dao.Model(telegraph).Where("title=?", telegraph.Title).Count(&cnt)
			}
			if cnt == 0 {
				db.Dao.Model(telegraph).Create(&telegraph)
				//计算时间差如果<5分钟则推送
				if time.Now().Sub(dataTime) < 5*time.Minute {
					a.NewsPush(&[]models.Telegraph{*telegraph})
				}
				tags := slice.Filter(news.Tags, func(index int, item string) bool {
					return !(item == "rotating_light" || item == "loudspeaker")
				})
				for _, subject := range tags {
					tag := &models.Tags{
						Name: subject,
						Type: "subject",
					}
					db.Dao.Model(tag).Where("name=? and type=?", subject, "subject").FirstOrCreate(&tag)
					db.Dao.Model(models.TelegraphTags{}).Where("telegraph_id=? and tag_id=?", telegraph.ID, tag.ID).FirstOrCreate(&models.TelegraphTags{
						TelegraphId: telegraph.ID,
						TagId:       tag.ID,
					})
				}
			}
		}
	}
}

func GetSource(tags []string) string {
	if slice.ContainAny(tags, []string{"外媒简讯", "外媒资讯", "外媒"}) {
		return "外媒"
	}
	if slices.Contains(tags, "财联社电报") {
		return "财联社电报"
	}
	if slices.Contains(tags, "新浪财经") {
		return "新浪财经"
	}
	return ""
}

// domReady is called after front-end resources have been loaded
func (a *App) domReady(ctx context.Context) {
	defer PanicHandler()
	defer func() {
		go runtime.EventsEmit(a.ctx, "loadingMsg", "done")
	}()

	//if stocksBin != nil && len(stocksBin) > 0 {
	//	go runtime.EventsEmit(a.ctx, "loadingMsg", "检查A股基础信息...")
	//	go initStockData(a.ctx)
	//}
	//
	//if stocksBinHK != nil && len(stocksBinHK) > 0 {
	//	go runtime.EventsEmit(a.ctx, "loadingMsg", "检查港股基础信息...")
	//	go initStockDataHK(a.ctx)
	//}
	//
	//if stocksBinUS != nil && len(stocksBinUS) > 0 {
	//	go runtime.EventsEmit(a.ctx, "loadingMsg", "检查美股基础信息...")
	//	go initStockDataUS(a.ctx)
	//}
	updateBasicInfo()

	// Add your action here
	//定时更新数据
	config := data.GetSettingConfig()

	// 启动飞书应用机器人（如已启用）
	if config != nil && config.FeishuBotEnable {
		go func() {
			defer PanicHandler()
			if err := a.startFeishuBot(); err != nil {
				logger.SugaredLogger.Errorf("auto start feishu bot failed: %v", err)
			}
		}()
	}

	go func() {
		go newsapi.NewMarketNewsApi().TelegraphList(30)
		go newsapi.NewMarketNewsApi().GetSinaNews(30)
		go newsapi.NewMarketNewsApi().TradingViewNews()
		go newsapi.NewMarketNewsApi().GetGelonghuiNews()

		interval := config.RefreshInterval
		if interval <= 0 {
			interval = 1
		}
		//ticker := time.NewTicker(time.Second * time.Duration(interval))
		//defer ticker.Stop()
		//for range ticker.C {
		//	MonitorStockPrices(a)
		//}
		id, err := a.cron.AddFunc(fmt.Sprintf("@every %ds", interval), func() {
			MonitorStockPrices(a)
		})
		if err != nil {
			logger.SugaredLogger.Errorf("AddFunc error:%s", err.Error())
		} else {
			a.setCronEntry("MonitorStockPrices", id)
		}
		entryID, err := a.cron.AddFunc(fmt.Sprintf("@every %ds", interval+10), func() {
			//news := newsapi.NewMarketNewsApi().GetNewTelegraph(30)
			news := newsapi.NewMarketNewsApi().TelegraphList(30)
			if data.GetSettingConfig().EnablePushNews {
				go a.NewsPush(news)
			}
			go runtime.EventsEmit(a.ctx, "newTelegraph", news)
		})
		if err != nil {
			logger.SugaredLogger.Errorf("AddFunc error:%s", err.Error())
		} else {
			a.setCronEntry("GetNewTelegraph", entryID)
		}

		entryIDSina, err := a.cron.AddFunc(fmt.Sprintf("@every %ds", interval+10), func() {
			news := newsapi.NewMarketNewsApi().GetSinaNews(30)
			if data.GetSettingConfig().EnablePushNews {
				go a.NewsPush(news)
			}
			go runtime.EventsEmit(a.ctx, "newSinaNews", news)
		})
		if err != nil {
			logger.SugaredLogger.Errorf("AddFunc error:%s", err.Error())
		} else {
			a.setCronEntry("newSinaNews", entryIDSina)
		}

		entryIDTradingViewNews, err := a.cron.AddFunc(fmt.Sprintf("@every %ds", interval+10), func() {
			news := newsapi.NewMarketNewsApi().TradingViewNews()
			if data.GetSettingConfig().EnablePushNews {
				go a.NewsPush(news)
			}
			go runtime.EventsEmit(a.ctx, "tradingViewNews", news)
		})
		if err != nil {
			logger.SugaredLogger.Errorf("AddFunc error:%s", err.Error())
		} else {
			a.setCronEntry("tradingViewNews", entryIDTradingViewNews)
		}

		entryIDGelonghuiNews, err := a.cron.AddFunc(fmt.Sprintf("@every %ds", interval+10), func() {
			news := newsapi.NewMarketNewsApi().GetGelonghuiNews()
			if data.GetSettingConfig().EnablePushNews {
				go a.NewsPush(news)
			}
			go runtime.EventsEmit(a.ctx, "gelonghuiNews", news)
		})
		if err != nil {
			logger.SugaredLogger.Errorf("AddFunc error:%s", err.Error())
		} else {
			a.setCronEntry("gelonghuiNews", entryIDGelonghuiNews)
		}
	}()

	// 政策新闻后台定时抓取（全部门聚合，自动入库，每 5 分钟一次）
	go func() {
		scrapePolicyNews := func() {
			items := newsapi.NewPolicyNewsApi().GetAllDeptPolicyNews(100)
			logger.SugaredLogger.Infof("政策新闻后台抓取完成，共 %d 条", len(*items))
			go runtime.EventsEmit(a.ctx, "policyNewsUpdated", len(*items))
		}
		// 启动 1 分钟后先抓一次（避开启动高峰）
		time.Sleep(1 * time.Minute)
		scrapePolicyNews()
		idPolicyNews, err := a.cron.AddFunc("@every 5m", func() {
			scrapePolicyNews()
		})
		if err != nil {
			logger.SugaredLogger.Errorf("AddFunc PolicyNews error:%s", err.Error())
		} else {
			a.setCronEntry("PolicyNews", idPolicyNews)
		}
	}()

	//刷新基金净值信息
	go func() {
		//ticker := time.NewTicker(time.Second * time.Duration(60))
		//defer ticker.Stop()
		//for range ticker.C {
		//	MonitorFundPrices(a)
		//}
		if config.EnableFund {
			id, err := a.cron.AddFunc(fmt.Sprintf("@every %ds", 60), func() {
				MonitorFundPrices(a)
			})
			if err != nil {
				logger.SugaredLogger.Errorf("AddFunc error:%s", err.Error())
			} else {
				a.setCronEntry("MonitorFundPrices", id)
			}
		}

		// AI 推荐股票价格监控定时器
		idAiStock, err := a.cron.AddFunc(fmt.Sprintf("@every %ds", 60), func() {
			MonitorAiRecommendStockPrices(a)
		})
		if err != nil {
			logger.SugaredLogger.Errorf("AddFunc MonitorAiRecommendStockPrices error:%s", err.Error())
		} else {
			a.setCronEntry("MonitorAiRecommendStockPrices", idAiStock)
		}

		// 每日操作计划盘中预警监控定时器
		idPlan, err := a.cron.AddFunc(fmt.Sprintf("@every %ds", 60), func() {
			MonitorDailyOperationPlan(a)
		})
		if err != nil {
			logger.SugaredLogger.Errorf("AddFunc MonitorDailyOperationPlan error:%s", err.Error())
		} else {
			a.setCronEntry("MonitorDailyOperationPlan", idPlan)
		}

		// 自选股成本价监控定时器
		idCostPrice, err := a.cron.AddFunc(fmt.Sprintf("@every %ds", 60), func() {
			MonitorFollowedStockCostPrices(a)
		})
		if err != nil {
			logger.SugaredLogger.Errorf("AddFunc MonitorFollowedStockCostPrices error:%s", err.Error())
		} else {
			a.setCronEntry("MonitorFollowedStockCostPrices", idCostPrice)
		}

		if oldID, ok := a.getCronEntry("TdxUnusual"); ok {
			a.cron.Remove(oldID)
		}
		idUnusual, err := a.cron.AddFunc("@every 30s", a.pollTdxUnusual)
		if err != nil {
			logger.SugaredLogger.Errorf("AddFunc TdxUnusual error:%s", err.Error())
		} else {
			a.setCronEntry("TdxUnusual", idUnusual)
		}

		// 后台买卖点信号监控节拍：窗口最小化时前端定时器会被深度节流，故由 Go 侧按「扫描间隔」设置唤醒前端引擎（默认 60s）
		idSignalMonitor, err := a.cron.AddFunc(fmt.Sprintf("@every %ds", data.GetSignalScanIntervalSec()), func() {
			a.signalMonitorTick()
		})
		if err != nil {
			logger.SugaredLogger.Errorf("AddFunc signalMonitorTick error:%s", err.Error())
		} else {
			a.setCronEntry("SignalMonitorTick", idSignalMonitor)
		}

	}()

	if config.EnableNews {
		//go func() {
		//	ticker := time.NewTicker(time.Second * time.Duration(60))
		//	defer ticker.Stop()
		//	for range ticker.C {
		//		telegraph := refreshTelegraphList()
		//		if telegraph != nil {
		//			go runtime.EventsEmit(a.ctx, "telegraph", telegraph)
		//		}
		//	}
		//
		//}()

		id, err := a.cron.AddFunc(fmt.Sprintf("@every %ds", 60), func() {
			telegraph := refreshTelegraphList()
			if telegraph != nil {
				go runtime.EventsEmit(a.ctx, "telegraph", telegraph)
			}
		})
		if err != nil {
			logger.SugaredLogger.Errorf("AddFunc error:%s", err.Error())
		} else {
			a.setCronEntry("refreshTelegraphList", id)
		}

		go runtime.EventsEmit(a.ctx, "telegraph", refreshTelegraphList())
	}
	go MonitorStockPrices(a)
	if config.EnableFund {
		go MonitorFundPrices(a)
		go fundapi.NewFundApi().AllFund()
	}
	// AI 推荐股票价格监控
	go MonitorAiRecommendStockPrices(a)
	// 自选股成本价监控
	go MonitorFollowedStockCostPrices(a)
	// 市场统计数据采集（交易日每5分钟）
	go func() {
		a.FetchAndSaveMarketStatistic()
		idMarketStat, err := a.cron.AddFunc("0 */5 9-15 * * 1-5", func() {
			a.FetchAndSaveMarketStatistic()
		})
		if err != nil {
			logger.SugaredLogger.Errorf("AddFunc FetchAndSaveMarketStatistic error:%s", err.Error())
		} else {
			a.setCronEntry("FetchAndSaveMarketStatistic", idMarketStat)
		}
	}()
	// 板块资金流向数据采集（交易日每60秒）
	go func() {
		emapi.NewBKFundFlowApi().FetchAndSave()
		idBKFundFlow, err := a.cron.AddFunc("@every 60s", func() {
			if a.IsTradingTime() {
				emapi.NewBKFundFlowApi().FetchAndSave()
			}
		})
		if err != nil {
			logger.SugaredLogger.Errorf("AddFunc BKFundFlowFetchAndSave error:%s", err.Error())
		} else {
			a.setCronEntry("BKFundFlowFetchAndSave", idBKFundFlow)
		}
	}()
	// 概念资金流向数据采集（交易日每60秒）
	go func() {
		emapi.NewConceptFundFlowApi().FetchAndSave()
		idConceptFundFlow, err := a.cron.AddFunc("@every 60s", func() {
			if a.IsTradingTime() {
				emapi.NewConceptFundFlowApi().FetchAndSave()
			}
		})
		if err != nil {
			logger.SugaredLogger.Errorf("AddFunc ConceptFundFlowFetchAndSave error:%s", err.Error())
		} else {
			a.setCronEntry("ConceptFundFlowFetchAndSave", idConceptFundFlow)
		}
	}()
	// 历史数据清理（每日凌晨2:30低峰执行一次，启动后也会补跑一次，详见 cleanHistoricalData）
	go func() {
		idHistoryClean, err := a.cron.AddFunc("0 30 2 * * *", func() {
			cleanHistoricalData()
		})
		if err != nil {
			logger.SugaredLogger.Errorf("AddFunc HistoricalDataCleanup error:%s", err.Error())
		} else {
			a.setCronEntry("HistoricalDataCleanup", idHistoryClean)
		}
	}()
	// 启动后补跑一次历史数据清理：桌面应用夜里通常没运行，只靠凌晨 cron 会导致清理长期不执行
	// （实测 concept_fund_flow 因此积累了 180 万行、跨 3 个月）。延迟 1 分钟避开启动时的加载高峰。
	go func() {
		time.Sleep(time.Minute)
		cleanHistoricalData()
	}()
	// 分笔成交缓存清理（每日凌晨3点，保留最近1天）：该表高频写入，仅在启动时清理一次会导致
	// 长时间运行（不重启）时无限膨胀，进而让大表查询/清理持锁变长阻塞其他读写。
	go func() {
		idTxClean, err := a.cron.AddFunc("0 0 3 * * *", func() {
			if err := db.ClearExpiredStockTransactionCache(); err != nil {
				logger.SugaredLogger.Errorf("ClearExpiredStockTransactionCache error:%s", err.Error())
			} else {
				logger.SugaredLogger.Infof("stock_transaction_cache cleanup done (keep last 1 day)")
			}
		})
		if err != nil {
			logger.SugaredLogger.Errorf("AddFunc StockTransactionCacheClean error:%s", err.Error())
		} else {
			a.setCronEntry("StockTransactionCacheClean", idTxClean)
		}
	}()
	//检查新版本
	go func() {
		a.CheckUpdate(0)
		go a.CheckStockBaseInfo(a.ctx)
		go syncAllStockInfo(a.ctx)

		a.cron.AddFunc("0 0 2 * * *", func() {
			logger.SugaredLogger.Errorf("Checking for updates...")
			a.CheckStockBaseInfo(a.ctx)
		})
		a.cron.AddFunc("30 05 8,12,20 * * *", func() {
			logger.SugaredLogger.Errorf("Checking for updates...")
			a.CheckUpdate(0)
		})
		a.cron.AddFunc("30 05 8,12,20 * * *", func() {
			syncAllStockInfo(a.ctx)
		})
	}()

	//检查谷歌浏览器
	//go func() {
	//	f := checkChromeOnWindows()
	//	if !f {
	//		go runtime.EventsEmit(a.ctx, "warnMsg", "谷歌浏览器未安装,ai分析功能可能无法使用")
	//	}
	//}()

	//检查Edge浏览器
	//go func() {
	//	path, e := checkEdgeOnWindows()
	//	if !e {
	//		go runtime.EventsEmit(a.ctx, "warnMsg", "Edge浏览器未安装,ai分析功能可能无法使用")
	//	} else {
	//		logger.SugaredLogger.Infof("Edge浏览器已安装，路径为: %s", path)
	//	}
	//}()
	followList := stockapi.NewStockDataApi().GetFollowList(0)
	for _, follow := range *followList {
		if follow.Cron == nil || *follow.Cron == "" {
			continue
		}
		entryID, err := a.cron.AddFunc(*follow.Cron, a.AddCronTask(follow))
		if err != nil {
			logger.SugaredLogger.Errorf("添加自动分析任务失败:%s cron=%s entryID:%v", follow.Name, *follow.Cron, entryID)
			continue
		}
		a.setCronEntry(follow.StockCode, entryID)
	}
	//logger.SugaredLogger.Infof("domReady-cronEntrys:%+v", a.cronEntrys)

}

// cleanHistoricalData 清理历史价值低、只增不减的表：资金流向快照（保留3天）、
// 快讯与标签、政策新闻、词频/情感分析结果（保留30天）。
// 这些表由高频采集任务写入，页面与工具只用到最近若干天。
//
// 清理只挂在凌晨 cron 上并不可靠：桌面应用夜里通常没有运行，cron 就不会执行，
// 表会一直膨胀（实测 concept_fund_flow 积累了 180 万行、跨 3 个月）。
// 因此启动后也会补跑一次，与凌晨低峰清理形成双保险。
func cleanHistoricalData() {
	defer PanicHandler()
	bk := emapi.NewBKFundFlowApi().CleanOldData(3)
	concept := emapi.NewConceptFundFlowApi().CleanOldData(3)
	telegraph, links := newsapi.NewMarketNewsApi().CleanOldTelegraph(30)
	policy := newsapi.NewPolicyNewsApi().CleanOldPolicyNews(30)
	words, sentiments := signalapi.CleanOldSentimentAnalyzes(30)
	logger.SugaredLogger.Infof(
		"历史数据清理完成：bk_fund_flow=%d, concept_fund_flow=%d, telegraph=%d(标签%d), policy_news=%d, word_analyzes=%d, sentiment_result_analyzes=%d",
		bk, concept, telegraph, links, policy, words, sentiments)
}

func syncAllStockInfo(ctx context.Context) {
	defer PanicHandler()
	defer func() {
		go runtime.EventsEmit(ctx, "loadingMsg", "done")
	}()
	db.Dao.Unscoped().Model(&models.AllStockInfo{}).Where("1=1").Delete(&models.AllStockInfo{})
	for page := 1; page < 3; page++ {
		res := stockapi.NewStockDataApi().GetAllStocks(page, 3000, "", models.TechnicalIndicators{})
		var datas []models.AllStockInfo
		for _, data := range (*res).Result.Data {
			datas = append(datas, data.ToAllStockInfo())
		}
		err := db.Dao.CreateInBatches(&datas, 1000).Error
		if err != nil {
			logger.SugaredLogger.Errorf("db.Dao.CreateInBatches error:%s", err.Error())
		}
	}
}
func (a *App) CheckStockBaseInfo(ctx context.Context) {
	defer PanicHandler()
	defer func() {
		go runtime.EventsEmit(ctx, "loadingMsg", "done")
	}()
	stockBasics := &[]data.StockBasic{}
	httpclient.SharedHTTPClient.R().
		SetHeader("user", "go-stock").
		SetResult(stockBasics).
		Get("http://8.134.249.145:18080/go-stock/stock_basic.json")

	db.Dao.Unscoped().Model(&data.StockBasic{}).Where("1=1").Delete(&data.StockBasic{})
	err := db.Dao.CreateInBatches(stockBasics, 400).Error
	if err != nil {
		logger.SugaredLogger.Errorf("保存StockBasic股票基础信息失败:%s", err.Error())
	}
	// 全量覆盖完成后，用通达信即时数据对 A 股做增量校准（新股上市当天即可见）
	go a.syncStockBasicFromTdx()

	//count := int64(0)
	//db.Dao.Model(&data.StockBasic{}).Count(&count)
	//if count == int64(len(*stockBasics)) {
	//	return
	//}
	//for _, stock := range *stockBasics {
	//	stockInfo := &data.StockBasic{
	//		TsCode: stock.TsCode,
	//		Name:   stock.Name,
	//		Symbol: stock.Symbol,
	//		BKCode: stock.BKCode,
	//		BKName: stock.BKName,
	//	}
	//	db.Dao.Model(&data.StockBasic{}).Where("ts_code = ?", stock.TsCode).First(stockInfo)
	//	if stockInfo.ID == 0 {
	//		db.Dao.Model(&data.StockBasic{}).Create(stockInfo)
	//	} else {
	//		db.Dao.Model(&data.StockBasic{}).Where("ts_code = ?", stock.TsCode).Updates(stockInfo)
	//	}
	//}

	stockHKBasics := &[]models.StockInfoHK{}
	httpclient.SharedHTTPClient.R().
		SetHeader("user", "go-stock").
		SetResult(stockHKBasics).
		Get("http://8.134.249.145:18080/go-stock/stock_base_info_hk.json")

	db.Dao.Unscoped().Model(&models.StockInfoHK{}).Where("1=1").Delete(&models.StockInfoHK{})
	err = db.Dao.CreateInBatches(stockHKBasics, 400).Error
	if err != nil {
		logger.SugaredLogger.Errorf("保存StockInfoHK股票基础信息失败:%s", err.Error())
	}

	//for _, stock := range *stockHKBasics {
	//	stockInfo := &models.StockInfoHK{
	//		Code:   stock.Code,
	//		Name:   stock.Name,
	//		BKName: stock.BKName,
	//		BKCode: stock.BKCode,
	//	}
	//	db.Dao.Model(&models.StockInfoHK{}).Where("code = ?", stock.Code).First(stockInfo)
	//	if stockInfo.ID == 0 {
	//		db.Dao.Model(&models.StockInfoHK{}).Create(stockInfo)
	//	} else {
	//		db.Dao.Model(&models.StockInfoHK{}).Where("code = ?", stock.Code).Updates(stockInfo)
	//	}
	//}
	stockUSBasics := &[]models.StockInfoUS{}
	httpclient.SharedHTTPClient.R().
		SetHeader("user", "go-stock").
		SetResult(stockUSBasics).
		Get("http://8.134.249.145:18080/go-stock/stock_base_info_us.json")

	db.Dao.Unscoped().Model(&models.StockInfoUS{}).Where("1=1").Delete(&models.StockInfoUS{})
	err = db.Dao.CreateInBatches(stockUSBasics, 400).Error
	if err != nil {
		logger.SugaredLogger.Errorf("保存StockInfoUS股票基础信息失败:%s", err.Error())
	}
	// 港股/美股全量覆盖完成后，用通达信扩展行情即时数据做增量校准
	go a.syncHKUSStockBasicFromTdx()
	//for _, stock := range *stockUSBasics {
	//	stockInfo := &models.StockInfoUS{
	//		Code:   stock.Code,
	//		Name:   stock.Name,
	//		BKName: stock.BKName,
	//		BKCode: stock.BKCode,
	//	}
	//	db.Dao.Model(&models.StockInfoUS{}).Where("code = ?", stock.Code).First(stockInfo)
	//	if stockInfo.ID == 0 {
	//		db.Dao.Model(&models.StockInfoUS{}).Create(stockInfo)
	//	} else {
	//		db.Dao.Model(&models.StockInfoUS{}).Where("code = ?", stock.Code).Updates(stockInfo)
	//	}
	//}

}

// syncStockBasicFromTdx 用通达信即时数据对 A 股基础信息做增量校准。
// 在 CheckStockBaseInfo 全量覆盖之后调用：通达信本地证券列表新股上市当天即可见，
// 以 upsert 方式补充全量 JSON 未及时覆盖的新上市/改名/退市股票。
func (a *App) syncStockBasicFromTdx() {
	defer PanicHandler()
	added, updated, err := tdxapi.NewTdxKLineApi().SyncStockBasicToDB()
	if err != nil {
		logger.SugaredLogger.Warnf("通达信同步股票基础信息失败:%s", err.Error())
		return
	}
	logger.SugaredLogger.Infof("通达信同步股票基础信息完成：新增 %d 条，更新 %d 条", added, updated)
}

// syncHKUSStockBasicFromTdx 用通达信扩展行情即时数据对港股/美股基础信息做增量校准。
func (a *App) syncHKUSStockBasicFromTdx() {
	defer PanicHandler()
	hkAdded, hkUpdated, usAdded, usUpdated, err := tdxapi.NewTdxKLineApi().SyncHKUSStockBasicToDB()
	if err != nil {
		logger.SugaredLogger.Warnf("通达信同步港美股基础信息失败:%s", err.Error())
		return
	}
	logger.SugaredLogger.Infof("通达信同步港美股基础信息完成：港股新增 %d 更新 %d，美股新增 %d 更新 %d",
		hkAdded, hkUpdated, usAdded, usUpdated)
}
func (a *App) NewsPush(news *[]models.Telegraph) {
	if news == nil || len(*news) == 0 {
		return
	}

	// 配置只需查询一次：循环内重复查 DB 会拖慢推送
	onlyPushRed := a.GetConfig().EnableOnlyPushRedNews

	// 仅在过滤模式下才需要关注列表；空名需过滤掉，否则 strings.Contains(s, "")==true 会命中所有新闻
	var stockNames []string
	if onlyPushRed {
		follows := stockapi.NewStockDataApi().GetFollowList(0)
		if follows != nil {
			stockNames = slice.FilterMap(*follows, func(index int, item data.FollowedStock) (string, bool) {
				return item.Name, item.Name != ""
			})
		}
	}

	for _, telegraph := range *news {
		if onlyPushRed {
			if telegraph.IsRed || strutil.ContainsAny(telegraph.Content, stockNames) {
				go runtime.EventsEmit(a.ctx, "newsPush", telegraph)
			}
		} else {
			go runtime.EventsEmit(a.ctx, "newsPush", telegraph)
		}
		//go notify.NewAlertWindowsApi("go-stock", telegraph.Source+" "+telegraph.Time, telegraph.Content, string(icon)).SendNotification()
		//}
	}
}

func (a *App) AddCronTask(follow data.FollowedStock) func() {
	return func() {
		go runtime.EventsEmit(a.ctx, "warnMsg", "开始自动分析"+follow.Name+"_"+follow.StockCode)
		ai := llmapi.NewDeepSeekOpenAi(a.ctx, follow.AiConfigId)
		thinking := data.GetSettingConfig().GetAIConfigThinking(follow.AiConfigId)
		msgs := ai.NewChatStream(follow.Name, follow.StockCode, "", nil, a.getAiTools(), thinking)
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

		llmapi.NewDeepSeekOpenAi(a.ctx, follow.AiConfigId).SaveAIResponseResult(follow.StockCode, follow.Name, res.String(), chatId, question)
		go runtime.EventsEmit(a.ctx, "warnMsg", "AI分析完成："+follow.Name+"_"+follow.StockCode)

	}
}

func refreshTelegraphList() *[]string {
	clsURL := "https://www.cls.cn/api/cache?app=CailianpressWeb&name=telegraph&os=web&sv=8.7.9"
	response, err := httpclient.SharedHTTPClient.R().
		SetHeader("Referer", "https://www.cls.cn/").
		SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36 Edg/120.0.0.0").
		Get(clsURL)
	if err != nil {
		return &[]string{}
	}
	res := map[string]any{}
	if err := json.Unmarshal(response.Body(), &res); err != nil {
		return &[]string{}
	}
	var telegraph []string
	if v, _ := convertor.ToInt(res["errno"]); v == 0 {
		if res["data"] == nil {
			return &[]string{}
		}
		dataMap, ok := res["data"].(map[string]any)
		if !ok {
			return &[]string{}
		}
		rollData, ok := dataMap["roll_data"].([]any)
		if !ok {
			return &[]string{}
		}
		for _, v := range rollData {
			news, ok := v.(map[string]any)
			if !ok {
				continue
			}
			content, _ := news["content"].(string)
			if content != "" {
				telegraph = append(telegraph, content)
			}
		}
	}
	return &telegraph
}

// isTradingDay 判断是否是交易日
var tradingDayCache = freecache.NewCache(64 * 1024)

func isTradingDay(date time.Time) bool {
	weekday := date.Weekday()
	dateStr := date.Format("2006-01-02")

	cacheKey := []byte(dateStr)
	if cached, err := tradingDayCache.Get(cacheKey); err == nil {
		return string(cached) == "1"
	}

	if weekday == time.Saturday || weekday == time.Sunday {
		_ = tradingDayCache.Set(cacheKey, []byte("0"), 86400)
		return false
	}

	isHoliday, apiOk := checkHolidayAPI(dateStr)
	if apiOk {
		if isHoliday {
			_ = tradingDayCache.Set(cacheKey, []byte("0"), 86400)
			return false
		}
		_ = tradingDayCache.Set(cacheKey, []byte("1"), 86400)
		return true
	}

	_ = tradingDayCache.Set(cacheKey, []byte("1"), 600)
	return true
}

func checkHolidayAPI(date string) (isHoliday bool, apiOk bool) {
	type holidayResp struct {
		Code    int `json:"code"`
		Holiday struct {
			Holiday bool   `json:"holiday"`
			Name    string `json:"name"`
		} `json:"holiday"`
	}
	var result holidayResp
	resp, err := httpclient.SharedHTTPClient.R().SetResult(&result).Get(fmt.Sprintf("https://timor.tech/api/holiday/info/%s", date))
	if err != nil || resp.StatusCode() != 200 {
		return false, false
	}
	if result.Code == 0 && result.Holiday.Holiday {
		return true, true
	}
	return false, true
}

func preCacheTradingDays() {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		loc = ShanghaiTimezone
	}
	now := time.Now().In(loc)
	go func() {
		for i := -7; i <= 7; i++ {
			d := now.AddDate(0, 0, i)
			isTradingDay(d)
		}
	}()
	go func() {
		for i := -7; i <= 7; i++ {
			d := now.AddDate(0, 0, i)
			isHKTradingDay(d)
		}
	}()
	go func() {
		est, _ := time.LoadLocation("America/New_York")
		for i := -7; i <= 7; i++ {
			d := now.AddDate(0, 0, i)
			if est != nil {
				d = d.In(est)
			}
			isUSTradingDay(d)
		}
	}()
}

// isTradingTime 判断是否是交易时间
func isTradingTime(date time.Time) bool {
	if !isTradingDay(date) {
		return false
	}

	hour, minute, _ := date.Clock()

	// 判断是否在9:15到11:30之间
	if (hour == 9 && minute >= 15) || (hour == 10) || (hour == 11 && minute <= 30) {
		return true
	}

	// 判断是否在13:00到15:00之间
	if (hour == 13) || (hour == 14) || (hour == 15 && minute <= 0) {
		return true
	}

	return false
}

// IsHKTradingTime 判断当前时间是否在港股交易时间内
func IsHKTradingTime(date time.Time) bool {
	if !isHKTradingDay(date) {
		return false
	}

	hour, minute, _ := date.Clock()

	if (hour == 9 && minute >= 0) || (hour == 9 && minute <= 30) {
		return true
	}

	if (hour == 9 && minute > 30) || (hour >= 10 && hour < 12) || (hour == 12 && minute == 0) {
		return true
	}

	if (hour == 13 && minute >= 0) || (hour >= 14 && hour < 16) || (hour == 16 && minute == 0) {
		return true
	}

	if (hour == 16 && minute >= 0) || (hour == 16 && minute <= 10) {
		return true
	}
	return false
}

func isHKTradingDay(date time.Time) bool {
	weekday := date.Weekday()
	dateStr := date.Format("2006-01-02")

	cacheKey := []byte("hk:" + dateStr)
	if cached, err := tradingDayCache.Get(cacheKey); err == nil {
		return string(cached) == "1"
	}

	if weekday == time.Saturday || weekday == time.Sunday {
		_ = tradingDayCache.Set(cacheKey, []byte("0"), 86400)
		return false
	}

	isHoliday, apiOk := checkHKHolidayAPI(dateStr)
	if apiOk {
		if isHoliday {
			_ = tradingDayCache.Set(cacheKey, []byte("0"), 86400)
			return false
		}
		_ = tradingDayCache.Set(cacheKey, []byte("1"), 86400)
		return true
	}

	_ = tradingDayCache.Set(cacheKey, []byte("1"), 600)
	return true
}

func checkHKHolidayAPI(date string) (isHoliday bool, apiOk bool) {
	type klineResp struct {
		Data struct {
			Klines []string `json:"klines"`
		} `json:"data"`
	}
	var result klineResp
	dateClean := strings.ReplaceAll(date, "-", "")
	apiURL := fmt.Sprintf("https://push2his.eastmoney.com/api/qt/stock/kline/get?secid=100.HSI&fields1=f1&fields2=f51&klt=101&fqt=0&beg=%s&end=%s", dateClean, dateClean)
	resp, err := httpclient.SharedHTTPClient.R().SetResult(&result).Get(apiURL)
	if err != nil || resp.StatusCode() != 200 {
		return false, false
	}
	if result.Data.Klines != nil && len(result.Data.Klines) > 0 {
		return false, true
	}
	return true, true
}

// IsUSTradingTime 判断当前时间是否在美股交易时间内
func IsUSTradingTime(date time.Time) bool {
	est, err := time.LoadLocation("America/New_York")
	var estTime time.Time
	if err != nil {
		estTime = date.Add(time.Hour * -12)
	} else {
		estTime = date.In(est)
	}

	if !isUSTradingDay(estTime) {
		return false
	}

	hour, minute, _ := estTime.Clock()

	if (hour == 4) || (hour == 5) || (hour == 6) || (hour == 7) || (hour == 8) || (hour == 9 && minute < 30) {
		return true
	}

	if (hour == 9 && minute >= 30) || (hour >= 10 && hour < 16) || (hour == 16 && minute == 0) {
		return true
	}

	if (hour == 16 && minute > 0) || (hour >= 17 && hour < 20) || (hour == 20 && minute == 0) {
		return true
	}

	return false
}

func isUSTradingDay(estTime time.Time) bool {
	weekday := estTime.Weekday()
	dateStr := estTime.Format("2006-01-02")

	cacheKey := []byte("us:" + dateStr)
	if cached, err := tradingDayCache.Get(cacheKey); err == nil {
		return string(cached) == "1"
	}

	if weekday == time.Saturday || weekday == time.Sunday {
		_ = tradingDayCache.Set(cacheKey, []byte("0"), 86400)
		return false
	}

	isHoliday, apiOk := checkUSHolidayAPI(dateStr)
	if apiOk {
		if isHoliday {
			_ = tradingDayCache.Set(cacheKey, []byte("0"), 86400)
			return false
		}
		_ = tradingDayCache.Set(cacheKey, []byte("1"), 86400)
		return true
	}

	_ = tradingDayCache.Set(cacheKey, []byte("1"), 600)
	return true
}

func checkUSHolidayAPI(date string) (isHoliday bool, apiOk bool) {
	type usHolidayResp struct {
		IsHoliday    bool   `json:"is_holiday"`
		IsEarlyClose bool   `json:"is_early_close"`
		IsWeekend    bool   `json:"is_weekend"`
		Status       string `json:"status"`
	}
	var result usHolidayResp
	apiURL := fmt.Sprintf("https://fincalapi.com/v1/day_status?calendar=NYSE&date=%s", date)
	resp, err := httpclient.SharedHTTPClient.R().SetResult(&result).Get(apiURL)
	if err != nil || resp.StatusCode() != 200 {
		return false, false
	}
	return result.IsHoliday, true
}
func MonitorFundPrices(a *App) {
	// 检查 A 股是否开市（基金交易时间与 A 股一致）
	if !isTradingTime(time.Now()) {
		logger.SugaredLogger.Debugf("当前 A 股未开市，跳过基金价格监控")
		return
	}

	logger.SugaredLogger.Debugf("A 股市场已开市，开始基金价格监控")

	dest := &[]data.FollowedFund{}
	db.Dao.Model(&data.FollowedFund{}).Find(dest)
	for _, follow := range *dest {
		_, err := fundapi.NewFundApi().CrawlFundBasic(follow.Code)
		if err != nil {
			logger.SugaredLogger.Errorf("获取基金基本信息失败，基金代码：%s，错误信息：%s", follow.Code, err.Error())
			continue
		}
		fundapi.NewFundApi().CrawlFundNetEstimatedUnit(follow.Code)
		fundapi.NewFundApi().CrawlFundNetUnitValue(follow.Code)
	}
}

// MonitorAiRecommendStockPrices 监控 AI 推荐股票的价格，当股价达到预警线时发送通知
func MonitorAiRecommendStockPrices(a *App) {
	isAStockOpen := isTradingTime(time.Now())
	isHKStockOpen := IsHKTradingTime(time.Now())
	isUSStockOpen := IsUSTradingTime(time.Now())

	if !isAStockOpen && !isHKStockOpen && !isUSStockOpen {
		logger.SugaredLogger.Debugf("当前所有市场均未开市，跳过 AI 推荐股票价格监控")
		return
	}

	var aiRecommendStocks []models.AiRecommendStocks
	db.Dao.Model(&models.AiRecommendStocks{}).Where("enable_alert = ?", true).Find(&aiRecommendStocks)

	if len(aiRecommendStocks) == 0 {
		return
	}

	stockCodes := make([]string, 0)
	stockCodeMap := make(map[string]*models.AiRecommendStocks)
	for i := range aiRecommendStocks {
		stock := &aiRecommendStocks[i]
		if stockapi.IsSoftDeletedFollowedStock(stock.StockCode) {
			continue
		}
		stopLossPrice, _ := convertor.ToFloat(stock.RecommendStopLossPrice)
		if stock.RecommendBuyPriceMin <= 0 && stock.RecommendStopProfitPriceMin <= 0 && stopLossPrice <= 0 {
			continue
		}
		stockCodes = append(stockCodes, tools.GetStockCode(stock.StockCode))
		stockCodeMap[tools.GetStockCode(stock.StockCode)] = stock
	}

	if len(stockCodes) == 0 {
		logger.SugaredLogger.Debugf("没有设置预警价格的 AI 推荐股票，跳过价格监控")
		return
	}

	stockData, err := stockapi.NewStockDataApi().GetStockCodeRealTimeData(stockCodes...)
	if err != nil || stockData == nil || len(*stockData) == 0 {
		logger.SugaredLogger.Errorf("获取 AI 推荐股票实时数据失败: %v", err)
		return
	}

	for _, stockInfo := range *stockData {
		aiStock, ok := stockCodeMap[tools.GetStockCode(stockInfo.Code)]
		if !ok {
			continue
		}

		currentPrice, _ := convertor.ToFloat(stockInfo.Price)
		if currentPrice <= 0 {
			continue
		}

		baseAlertKey := fmt.Sprintf("%s:%s", aiStock.StockCode, aiStock.DataTime.Format("20060102"))

		buyAlertKey := baseAlertKey + ":BUY"
		if aiStock.RecommendBuyPriceMin > 0 && currentPrice <= aiStock.RecommendBuyPriceMin {
			priceSinceLastBuyAlert := a.getPriceAtAlertReset(buyAlertKey)
			if priceSinceLastBuyAlert == 0 || priceSinceLastBuyAlert > aiStock.RecommendBuyPriceMin {
				title := fmt.Sprintf("【买入预警】%s", aiStock.StockName)
				content := fmt.Sprintf("## %s\n\n- **股票代码**: %s\n- **当前价格**: %.2f\n- **建议买入价**: %.2f - %.2f\n- **推荐时间**: %s",
					aiStock.StockName, aiStock.StockCode, currentPrice, aiStock.RecommendBuyPriceMin, aiStock.RecommendBuyPriceMax,
					aiStock.DataTime.Format("2006-01-02 15:04:05"))
				plainContent := fmt.Sprintf("%s(%s)\n当前价格: %.2f\n建议买入价: %.2f-%.2f",
					aiStock.StockName, aiStock.StockCode, currentPrice, aiStock.RecommendBuyPriceMin, aiStock.RecommendBuyPriceMax)
				if a.canSendAlert(buyAlertKey, 5*time.Minute) {
					go notify.NewAlertWindowsApi("go-stock价格预警", title, content, "").SendNotification()
					go notify.NewDingDingAPI().SendToDingDing(title, content)
					go notify.NewFeishuAPI().SendToFeishu(title, content)
					go runtime.EventsEmit(a.ctx, "newsPush", map[string]any{
						"time":    title,
						"isRed":   true,
						"source":  "go-stock",
						"content": plainContent,
					})
					a.updateAlertSentTime(buyAlertKey)
					a.updatePriceAtAlertReset(buyAlertKey, currentPrice)
				}
			} else {
				a.updatePriceAtAlertReset(buyAlertKey, currentPrice)
			}
		} else {
			priceSinceLastBuyAlert := a.getPriceAtAlertReset(buyAlertKey)
			if currentPrice > aiStock.RecommendBuyPriceMin && (priceSinceLastBuyAlert == 0 || currentPrice > priceSinceLastBuyAlert) {
				a.updatePriceAtAlertReset(buyAlertKey, currentPrice)
			}
		}

		profitAlertKey := baseAlertKey + ":PROFIT"
		if aiStock.RecommendStopProfitPriceMin > 0 && currentPrice >= aiStock.RecommendStopProfitPriceMin {
			priceSinceLastProfitAlert := a.getPriceAtAlertReset(profitAlertKey)
			if priceSinceLastProfitAlert == 0 || priceSinceLastProfitAlert < aiStock.RecommendStopProfitPriceMin {
				title := fmt.Sprintf("【止盈预警】%s", aiStock.StockName)
				content := fmt.Sprintf("## %s\n\n- **股票代码**: %s\n- **当前价格**: %.2f\n- **建议止盈价**: %.2f - %.2f\n- **推荐时间**: %s",
					aiStock.StockName, aiStock.StockCode, currentPrice, aiStock.RecommendStopProfitPriceMin, aiStock.RecommendStopProfitPriceMax,
					aiStock.DataTime.Format("2006-01-02 15:04:05"))
				plainContent := fmt.Sprintf("%s(%s)\n当前价格: %.2f\n建议止盈价: %.2f-%.2f",
					aiStock.StockName, aiStock.StockCode, currentPrice, aiStock.RecommendStopProfitPriceMin, aiStock.RecommendStopProfitPriceMax)
				if a.canSendAlert(profitAlertKey, 5*time.Minute) {
					go notify.NewAlertWindowsApi("go-stock价格预警", title, content, "").SendNotification()
					go notify.NewDingDingAPI().SendToDingDing(title, content)
					go notify.NewFeishuAPI().SendToFeishu(title, content)
					go runtime.EventsEmit(a.ctx, "newsPush", map[string]any{
						"time":    title,
						"isRed":   true,
						"source":  "go-stock",
						"content": plainContent,
					})
					a.updateAlertSentTime(profitAlertKey)
					a.updatePriceAtAlertReset(profitAlertKey, currentPrice)
				}
			} else {
				a.updatePriceAtAlertReset(profitAlertKey, currentPrice)
			}
		} else {
			priceSinceLastProfitAlert := a.getPriceAtAlertReset(profitAlertKey)
			if currentPrice < aiStock.RecommendStopProfitPriceMin && (priceSinceLastProfitAlert == 0 || currentPrice < priceSinceLastProfitAlert) {
				a.updatePriceAtAlertReset(profitAlertKey, currentPrice)
			}
		}

		stopLossAlertKey := baseAlertKey + ":LOSS"
		stopLossPrice, _ := convertor.ToFloat(aiStock.RecommendStopLossPrice)
		if stopLossPrice > 0 && currentPrice <= stopLossPrice {
			priceSinceLastLossAlert := a.getPriceAtAlertReset(stopLossAlertKey)
			if priceSinceLastLossAlert == 0 || priceSinceLastLossAlert > stopLossPrice {
				title := fmt.Sprintf("【止损预警】%s", aiStock.StockName)
				content := fmt.Sprintf("## %s\n\n- **股票代码**: %s\n- **当前价格**: %.2f\n- **建议止损价**: %s\n- **推荐时间**: %s",
					aiStock.StockName, aiStock.StockCode, currentPrice, aiStock.RecommendStopLossPrice,
					aiStock.DataTime.Format("2006-01-02 15:04:05"))
				plainContent := fmt.Sprintf("%s(%s)\n当前价格: %.2f\n建议止损价: %s",
					aiStock.StockName, aiStock.StockCode, currentPrice, aiStock.RecommendStopLossPrice)
				if a.canSendAlert(stopLossAlertKey, 5*time.Minute) {
					go notify.NewAlertWindowsApi("go-stock价格预警", title, content, "").SendNotification()
					go notify.NewDingDingAPI().SendToDingDing(title, content)
					go notify.NewFeishuAPI().SendToFeishu(title, content)
					go runtime.EventsEmit(a.ctx, "newsPush", map[string]any{
						"time":    title,
						"isRed":   true,
						"source":  "go-stock",
						"content": plainContent,
					})
					a.updateAlertSentTime(stopLossAlertKey)
					a.updatePriceAtAlertReset(stopLossAlertKey, currentPrice)
				}
			} else {
				a.updatePriceAtAlertReset(stopLossAlertKey, currentPrice)
			}
		} else {
			priceSinceLastLossAlert := a.getPriceAtAlertReset(stopLossAlertKey)
			if currentPrice > stopLossPrice && (priceSinceLastLossAlert == 0 || currentPrice > priceSinceLastLossAlert) {
				a.updatePriceAtAlertReset(stopLossAlertKey, currentPrice)
			}
		}
	}
}

// MonitorFollowedStockCostPrices 监控自选股的持仓成本价，当股价低于成本价时发送预警
func MonitorFollowedStockCostPrices(a *App) {
	isAStockOpen := isTradingTime(time.Now())
	isHKStockOpen := IsHKTradingTime(time.Now())
	isUSStockOpen := IsUSTradingTime(time.Now())

	if !isAStockOpen && !isHKStockOpen && !isUSStockOpen {
		logger.SugaredLogger.Debugf("当前所有市场均未开市，跳过自选股成本价监控")
		return
	}

	var followedStocks []data.FollowedStock
	db.Dao.Model(&data.FollowedStock{}).Where("cost_price > 0 AND is_del = 0").Find(&followedStocks)

	if len(followedStocks) == 0 {
		return
	}

	stockCodes := make([]string, 0)
	stockMap := make(map[string]*data.FollowedStock)
	for i := range followedStocks {
		stock := &followedStocks[i]
		stockCodes = append(stockCodes, tools.GetStockCode(stock.StockCode))
		stockMap[tools.GetStockCode(stock.StockCode)] = stock
	}

	stockData, err := stockapi.NewStockDataApi().GetStockCodeRealTimeData(stockCodes...)
	if err != nil || stockData == nil || len(*stockData) == 0 {
		logger.SugaredLogger.Errorf("获取自选股实时数据失败: %v", err)
		return
	}

	for _, stockInfo := range *stockData {
		followedStock, ok := stockMap[tools.GetStockCode(stockInfo.Code)]
		if !ok {
			continue
		}

		currentPrice, _ := convertor.ToFloat(stockInfo.Price)
		if currentPrice <= 0 {
			continue
		}

		costPrice := followedStock.CostPrice
		if costPrice <= 0 {
			continue
		}

		alertKey := fmt.Sprintf("COST:%s:%s", followedStock.StockCode, followedStock.Time.Format("20060102"))

		if currentPrice < costPrice {
			priceSinceLastAlert := a.getPriceAtAlertReset(alertKey)
			if priceSinceLastAlert == 0 || priceSinceLastAlert >= costPrice {
				dropPercent := ((costPrice - currentPrice) / costPrice) * 100
				title := fmt.Sprintf("【成本价预警】%s", followedStock.Name)
				content := fmt.Sprintf("## %s\n\n- **股票代码**: %s\n- **当前价格**: %.2f\n- **持仓成本价**: %.2f\n- **亏损比例**: %.2f%%\n- **关注时间**: %s",
					followedStock.Name, followedStock.StockCode, currentPrice, costPrice, dropPercent,
					followedStock.Time.Format("2006-01-02 15:04:05"))
				plainContent := fmt.Sprintf("%s(%s)\n当前价格: %.2f\n成本价: %.2f\n亏损: %.2f%%",
					followedStock.Name, followedStock.StockCode, currentPrice, costPrice, dropPercent)
				if a.canSendAlert(alertKey, 5*time.Minute) {
					go notify.NewAlertWindowsApi("go-stock价格预警", title, content, "").SendNotification()
					go notify.NewDingDingAPI().SendToDingDing(title, content)
					go notify.NewFeishuAPI().SendToFeishu(title, content)
					go runtime.EventsEmit(a.ctx, "newsPush", map[string]any{
						"time":    title,
						"isRed":   true,
						"source":  "go-stock",
						"content": plainContent,
					})
					a.updateAlertSentTime(alertKey)
					a.updatePriceAtAlertReset(alertKey, currentPrice)
				}
			} else {
				a.updatePriceAtAlertReset(alertKey, currentPrice)
			}
		} else {
			priceSinceLastAlert := a.getPriceAtAlertReset(alertKey)
			if currentPrice >= costPrice && (priceSinceLastAlert == 0 || currentPrice < priceSinceLastAlert) {
				a.updatePriceAtAlertReset(alertKey, currentPrice)
			}
		}
	}
}

// canSendAlert 检查是否可以发送预警，避免重复发送
// alertKey: 预警的唯一标识
// interval: 发送间隔
// 返回 true 表示可以发送，false 表示需要在间隔后才能发送
func (a *App) canSendAlert(alertKey string, interval time.Duration) bool {
	a.stockAlertMu.Lock()
	defer a.stockAlertMu.Unlock()

	lastSent, exists := a.stockAlertLastSent[alertKey]
	if !exists {
		return true
	}

	return time.Since(lastSent) >= interval
}

// updateAlertSentTime 更新预警发送时间
func (a *App) updateAlertSentTime(alertKey string) {
	a.stockAlertMu.Lock()
	defer a.stockAlertMu.Unlock()
	a.stockAlertLastSent[alertKey] = time.Now()
}

// getPriceAtAlertReset 获取预警重置后的价格（用于判断是否需要重新触发预警）
func (a *App) getPriceAtAlertReset(alertKey string) float64 {
	a.stockAlertMu.Lock()
	defer a.stockAlertMu.Unlock()
	return a.priceAtAlertReset[alertKey]
}

// updatePriceAtAlertReset 更新预警重置后的价格
func (a *App) updatePriceAtAlertReset(alertKey string, price float64) {
	a.stockAlertMu.Lock()
	defer a.stockAlertMu.Unlock()
	a.priceAtAlertReset[alertKey] = price
}

func GetStockInfos(follows ...data.FollowedStock) *[]data.StockInfo {
	stockInfos := make([]data.StockInfo, 0)
	stockCodes := make([]string, 0)
	for _, follow := range follows {
		if strutil.HasPrefixAny(follow.StockCode, []string{"SZ", "SH", "sh", "sz"}) && (!isTradingTime(time.Now())) {
			continue
		}
		if strutil.HasPrefixAny(follow.StockCode, []string{"hk", "HK"}) && (!IsHKTradingTime(time.Now())) {
			continue
		}
		if strutil.HasPrefixAny(follow.StockCode, []string{"us", "US", "gb_"}) && (!IsUSTradingTime(time.Now())) {
			continue
		}
		stockCodes = append(stockCodes, follow.StockCode)
	}
	stockData, err := stockapi.NewStockDataApi().GetStockCodeRealTimeData(stockCodes...)
	if err != nil || stockData == nil {
		return &stockInfos
	}
	for _, info := range *stockData {
		v, ok := slice.FindBy(follows, func(idx int, follow data.FollowedStock) bool {
			if strutil.HasPrefixAny(follow.StockCode, []string{"US", "us"}) {
				return strings.ToLower(strings.Replace(follow.StockCode, "us", "gb_", 1)) == info.Code
			}

			return follow.StockCode == info.Code
		})
		if ok {
			addStockFollowData(v, &info)
			stockInfos = append(stockInfos, info)
		}
	}
	return &stockInfos
}
func getStockInfo(follow data.FollowedStock) *data.StockInfo {
	stockCode := follow.StockCode
	stockDatas, err := stockapi.NewStockDataApi().GetStockCodeRealTimeData(stockCode)
	if err != nil || stockDatas == nil || len(*stockDatas) == 0 {
		return &data.StockInfo{}
	}
	stockData := (*stockDatas)[0]
	addStockFollowData(follow, &stockData)
	return &stockData
}

func addStockFollowData(follow data.FollowedStock, stockData *data.StockInfo) {
	stockData.PrePrice = follow.Price //上次当前价格
	stockData.Sort = follow.Sort
	stockData.CostPrice = follow.CostPrice //成本价
	stockData.CostVolume = follow.Volume   //成本量
	stockData.AlarmChangePercent = follow.AlarmChangePercent
	stockData.AlarmPrice = follow.AlarmPrice
	stockData.Groups = follow.Groups

	//当前价格
	price, _ := convertor.ToFloat(stockData.Price)
	//当前价格为0 时 使用卖一价格作为当前价格
	if price == 0 {
		price, _ = convertor.ToFloat(stockData.A1P)
	}
	//当前价格依然为0 时 使用买一报价作为当前价格
	if price == 0 {
		price, _ = convertor.ToFloat(stockData.B1P)
	}

	//昨日收盘价
	preClosePrice, _ := convertor.ToFloat(stockData.PreClose)

	//当前价格依然为0 时 使用昨日收盘价为当前价格
	if price == 0 {
		price = preClosePrice
	}

	//今日最高价
	highPrice, _ := convertor.ToFloat(stockData.High)
	if highPrice == 0 {
		highPrice, _ = convertor.ToFloat(stockData.Open)
	}

	//今日最低价
	lowPrice, _ := convertor.ToFloat(stockData.Low)
	if lowPrice == 0 {
		lowPrice, _ = convertor.ToFloat(stockData.Open)
	}
	//开盘价
	//openPrice, _ := convertor.ToFloat(stockData.Open)

	if price > 0 && preClosePrice > 0 {
		stockData.ChangePrice = mathutil.RoundToFloat(price-preClosePrice, 2)
		stockData.ChangePercent = mathutil.RoundToFloat(mathutil.Div(price-preClosePrice, preClosePrice)*100, 3)
	}
	if highPrice > 0 && preClosePrice > 0 {
		stockData.HighRate = mathutil.RoundToFloat(mathutil.Div(highPrice-preClosePrice, preClosePrice)*100, 3)
	}
	if lowPrice > 0 && preClosePrice > 0 {
		stockData.LowRate = mathutil.RoundToFloat(mathutil.Div(lowPrice-preClosePrice, preClosePrice)*100, 3)
	}
	if follow.CostPrice > 0 && follow.Volume > 0 {
		if price > 0 {
			stockData.Profit = mathutil.RoundToFloat(mathutil.Div(price-follow.CostPrice, follow.CostPrice)*100, 3)
			stockData.ProfitAmount = mathutil.RoundToFloat((price-follow.CostPrice)*float64(follow.Volume), 2)
			stockData.ProfitAmountToday = mathutil.RoundToFloat((price-preClosePrice)*float64(follow.Volume), 2)
		} else {
			//未开盘时当前价格为昨日收盘价
			stockData.Profit = mathutil.RoundToFloat(mathutil.Div(preClosePrice-follow.CostPrice, follow.CostPrice)*100, 3)
			stockData.ProfitAmount = mathutil.RoundToFloat((preClosePrice-follow.CostPrice)*float64(follow.Volume), 2)
			// 未开盘时，今日盈亏为 0
			stockData.ProfitAmountToday = 0
		}

	}

	//logger.SugaredLogger.Debugf("stockData:%+v", stockData)
	if follow.Price != price && price > 0 {
		go db.Dao.Model(follow).Where("stock_code = ?", follow.StockCode).Updates(map[string]interface{}{
			"price": price,
		})
	}
}

// shutdown is called at application termination
func (a *App) shutdown(ctx context.Context) {
	defer PanicHandler()
	logger.SugaredLogger.Info("application shutdown 回调触发（正常退出）")
	// 停止飞书应用机器人长连接
	a.stopFeishuBotInternal()
	// 记录当前窗口大小，供下次启动时还原
	if a.ctx != nil {
		if w, h := runtime.WindowGetSize(a.ctx); w > 0 && h > 0 {
			cfg := data.GetSettingConfig()
			cfg.WindowWidth = w
			cfg.WindowHeight = h
			data.UpdateConfig(cfg)
			//logger.SugaredLogger.Infof("save window size: %dx%d", w, h)
		}
	}
	// 优雅关闭数据库：合并 WAL 并释放连接，避免下次启动时扫描恢复脏 WAL 而变慢
	db.Close(15 * time.Second)
	_ = logger.SugaredLogger.Sync()
	//logger.SugaredLogger.Infof("application shutdown Version:%s", Version)
}

// Greet returns a greeting for the given name
func (a *App) Greet(stockCode string) *data.StockInfo {
	//stockInfo, _ := stockapi.NewStockDataApi().GetStockCodeRealTimeData(stockCode)

	follow := &data.FollowedStock{
		StockCode: stockCode,
	}
	db.Dao.Model(follow).Where("stock_code = ?", stockCode).Preload("Groups").Preload("Groups.GroupInfo").First(follow)
	stockInfo := getStockInfo(*follow)
	return stockInfo
}

// GetFollowStockInfos batches the realtime quote request for the currently selected follow group.
// The quote service accepts multiple symbols per request, avoiding one Wails call and one HTTP
// round trip for every followed stock during page load or group switching.
func (a *App) GetFollowStockInfos(groupId int) *[]data.StockInfo {
	empty := make([]data.StockInfo, 0)
	follows := stockapi.NewStockDataApi().GetFollowList(groupId)
	if follows == nil || len(*follows) == 0 {
		return &empty
	}

	const batchSize = 100
	quoteByCode := make(map[string]data.StockInfo, len(*follows))
	api := stockapi.NewStockDataApi()
	for start := 0; start < len(*follows); start += batchSize {
		end := min(start+batchSize, len(*follows))
		codes := make([]string, 0, end-start)
		for _, follow := range (*follows)[start:end] {
			codes = append(codes, follow.StockCode)
		}
		quotes, err := api.GetStockCodeRealTimeData(codes...)
		if err != nil || quotes == nil {
			logger.SugaredLogger.Warnf("batch follow quotes failed: %v", err)
			continue
		}
		for _, quote := range *quotes {
			quoteByCode[canonicalFollowStockCode(quote.Code)] = quote
		}
	}

	// Keep the database sort order stable for the frontend even when quote providers
	// return the mixed-market symbols in a different order.
	infos := make([]data.StockInfo, 0, len(quoteByCode))
	for _, follow := range *follows {
		quote, ok := quoteByCode[canonicalFollowStockCode(follow.StockCode)]
		if !ok {
			continue
		}
		addStockFollowData(follow, &quote)
		infos = append(infos, quote)
	}
	return &infos
}

func canonicalFollowStockCode(code string) string {
	code = strings.ToLower(strings.TrimSpace(code))
	if strings.HasPrefix(code, "us") {
		return "gb_" + code[2:]
	}
	return code
}

// StockRealtimeQuote 轻量实时行情：只带列表展示所需的最新价、昨收与当日涨跌幅。
type StockRealtimeQuote struct {
	Code          string  `json:"code"`
	Price         float64 `json:"price"`
	PreClose      float64 `json:"preClose"`
	ChangePercent float64 `json:"changePercent"`
}

// GetStocksRealtimeQuotes 批量取标的最新行情（自动去重；查不到的代码不出现在结果里）。
// 供「股票推荐记录-买卖点信号」等前端列表展示最新价与当日涨跌幅使用。
func (a *App) GetStocksRealtimeQuotes(stockCodes []string) []StockRealtimeQuote {
	quotes := make([]StockRealtimeQuote, 0)
	if len(stockCodes) == 0 {
		return quotes
	}
	// 去重保序，避免同一代码在列表里重复请求
	seen := make(map[string]bool, len(stockCodes))
	codes := make([]string, 0, len(stockCodes))
	for _, c := range stockCodes {
		c = strings.TrimSpace(c)
		if c == "" || seen[c] {
			continue
		}
		seen[c] = true
		codes = append(codes, c)
	}
	infos, err := stockapi.NewStockDataApi().GetStockCodeRealTimeData(codes...)
	if err != nil || infos == nil {
		return quotes
	}
	for _, info := range *infos {
		price, _ := convertor.ToFloat(info.Price)
		// 停牌/无成交时回退卖一/买一报价
		if price == 0 {
			price, _ = convertor.ToFloat(info.A1P)
		}
		if price == 0 {
			price, _ = convertor.ToFloat(info.B1P)
		}
		if price <= 0 {
			continue
		}
		preClose, _ := convertor.ToFloat(info.PreClose)
		changePercent := 0.0
		if preClose > 0 {
			changePercent = mathutil.RoundToFloat(mathutil.Div(price-preClose, preClose)*100, 3)
		}
		quotes = append(quotes, StockRealtimeQuote{
			Code:          info.Code,
			Price:         mathutil.RoundToFloat(price, 3),
			PreClose:      preClose,
			ChangePercent: changePercent,
		})
	}
	return quotes
}

// StartMarketSignalScan 启动全市场买卖点扫描（通达信数据源）。
// 扫描范围由 req.Markets 指定（SH/SZ/BJ 任意组合，空=全部），逐只拉 K 线并用
// Go 版买卖点算法（与前端 calc.ts 同口径）打分，命中与进度经事件推送：
//   - marketSignalScanProgress：进度快照（已节流 300ms）
//   - marketSignalScanHit：单条命中信号
func (a *App) StartMarketSignalScan(req data.MarketSignalScanRequest) error {
	return signalapi.StartMarketSignalScan(req, signalapi.MarketSignalScanCallbacks{
		OnProgress: func(p data.MarketSignalScanProgress) {
			if a.ctx != nil {
				runtime.EventsEmit(a.ctx, "marketSignalScanProgress", p)
			}
		},
		OnHit: func(h signalapi.MarketSignalHit) {
			if a.ctx != nil {
				runtime.EventsEmit(a.ctx, "marketSignalScanHit", h)
			}
		},
	})
}

// StopMarketSignalScan 停止全市场买卖点扫描（异步生效）
func (a *App) StopMarketSignalScan() {
	signalapi.StopMarketSignalScan()
}

// GetMarketSignalScanStatus 查询全市场买卖点扫描进度快照
func (a *App) GetMarketSignalScanStatus() data.MarketSignalScanProgress {
	return signalapi.GetMarketSignalScanStatus()
}

// StartMassZoneScan 启动全市场 MASS 反转预警扫描（通达信数据源，日K）。
// 筛出当前处于 Mass Index 反转预警窗口且处于多头/上升趋势的标的，事件推送：
//   - massZoneScanProgress：进度快照（Go 侧 300ms 节流）
//   - massZoneScanHit：单条命中
func (a *App) StartMassZoneScan(req data.MassZoneScanRequest) error {
	return signalapi.StartMassZoneScan(req, signalapi.MassZoneScanCallbacks{
		OnProgress: func(p data.MassZoneScanProgress) {
			if a.ctx != nil {
				runtime.EventsEmit(a.ctx, "massZoneScanProgress", p)
			}
		},
		OnHit: func(h signalapi.MassZoneHit) {
			if a.ctx != nil {
				runtime.EventsEmit(a.ctx, "massZoneScanHit", h)
			}
		},
	})
}

// StopMassZoneScan 停止全市场 MASS 预警扫描（异步生效）
func (a *App) StopMassZoneScan() {
	signalapi.StopMassZoneScan()
}

// GetMassZoneScanStatus 查询全市场 MASS 预警扫描进度快照
func (a *App) GetMassZoneScanStatus() data.MassZoneScanProgress {
	return signalapi.GetMassZoneScanStatus()
}

// StartMassBacktest 启动 MASS 反转策略全市场回测（通达信数据源，日K）。
// 「凸起首日收盘买入」为固定入场，9 种卖出策略并行模拟，事件推送：
//   - massBacktestProgress：进度快照（Go 侧 300ms 节流）
//   - massBacktestEvent：单条入场事件（含各卖出策略收益率/持有天数）
//   - massBacktestResult：回测结束后的全部 策略×趋势分桶 统计
func (a *App) StartMassBacktest(req data.MassBacktestRequest) error {
	return signalapi.StartMassBacktest(req, signalapi.MassBacktestCallbacks{
		OnProgress: func(p data.MassBacktestProgress) {
			if a.ctx != nil {
				runtime.EventsEmit(a.ctx, "massBacktestProgress", p)
			}
		},
		OnEvent: func(e signalapi.MassBacktestEvent) {
			if a.ctx != nil {
				runtime.EventsEmit(a.ctx, "massBacktestEvent", e)
			}
		},
		OnResult: func(r signalapi.MassBacktestResult) {
			if a.ctx != nil {
				runtime.EventsEmit(a.ctx, "massBacktestResult", r)
			}
		},
	})
}

// StopMassBacktest 停止 MASS 策略回测（异步生效）
func (a *App) StopMassBacktest() {
	signalapi.StopMassBacktest()
}

// GetMassBacktestStatus 查询 MASS 策略回测进度快照
func (a *App) GetMassBacktestStatus() data.MassBacktestProgress {
	return signalapi.GetMassBacktestStatus()
}

func (a *App) Follow(stockCode string) string {
	return stockapi.NewStockDataApi().Follow(stockCode)
}

func (a *App) UnFollow(stockCode string) string {
	return stockapi.NewStockDataApi().UnFollow(stockCode)
}

func (a *App) GetFollowList(groupId int) *[]data.FollowedStock {
	return stockapi.NewStockDataApi().GetFollowList(groupId)
}

func (a *App) GetStockList(key string) []data.StockBasic {
	return stockapi.NewStockDataApi().GetStockList(key)
}

func (a *App) SetCostPriceAndVolume(stockCode string, price float64, volume int64) string {
	return stockapi.NewStockDataApi().SetCostPriceAndVolume(price, volume, stockCode)
}

func (a *App) SetTradingPrice(stockCode string, entryPrice, takeProfitPrice, stopLossPrice, costPrice float64) string {
	return stockapi.NewStockDataApi().SetTradingPrice(entryPrice, takeProfitPrice, stopLossPrice, costPrice, stockCode)
}

func (a *App) SetAlarmChangePercent(val, alarmPrice float64, stockCode string) string {
	return stockapi.NewStockDataApi().SetAlarmChangePercent(val, alarmPrice, stockCode)
}
func (a *App) SetStockSort(sort int64, stockCode string) {
	stockapi.NewStockDataApi().SetStockSort(sort, stockCode)
}
func (a *App) SendDingDingMessage(message string, stockCode string) string {
	ttl, _ := a.cache.TTL([]byte(stockCode))
	//logger.SugaredLogger.Infof("stockCode %s ttl:%d", stockCode, ttl)
	if ttl > 0 {
		return ""
	}
	err := a.cache.Set([]byte(stockCode), []byte("1"), 60*5)
	if err != nil {
		logger.SugaredLogger.Errorf("set cache error:%s", err.Error())
		return ""
	}
	return notify.NewDingDingAPI().SendDingDingMessage(message)
}

// SendDingDingMessageByType msgType 报警类型: 1 涨跌报警;2 股价报警 3 成本价报警
func (a *App) SendDingDingMessageByType(message string, stockCode string, msgType int) string {

	if strutil.HasPrefixAny(stockCode, []string{"SZ", "SH", "sh", "sz"}) && (!isTradingTime(time.Now())) {
		return "非A股交易时间"
	}
	if strutil.HasPrefixAny(stockCode, []string{"hk", "HK"}) && (!IsHKTradingTime(time.Now())) {
		return "非港股交易时间"
	}
	if strutil.HasPrefixAny(stockCode, []string{"us", "US", "gb_"}) && (!IsUSTradingTime(time.Now())) {
		return "非美股交易时间"
	}

	ttl, _ := a.cache.TTL([]byte(stockCode))
	if ttl > 0 {
		return ""
	}
	err := a.cache.Set([]byte(stockCode), []byte("1"), getMsgTypeTTL(msgType))
	if err != nil {
		logger.SugaredLogger.Errorf("set cache error:%s", err.Error())
		return ""
	}
	stockInfo := &data.StockInfo{}
	db.Dao.Model(stockInfo).Where("code = ?", stockCode).First(stockInfo)
	go notify.NewAlertWindowsApi("go-stock消息通知", getMsgTypeName(msgType), GenNotificationMsg(stockInfo), "").SendNotification()

	go runtime.EventsEmit(a.ctx, "newsPush", map[string]any{
		"time":    "📈 " + getMsgTypeName(msgType),
		"isRed":   true,
		"source":  "go-stock",
		"content": GenNotificationMsg(stockInfo),
	})

	return notify.NewDingDingAPI().SendDingDingMessage(message)
}

// TestDingDingNotice 使用设置页当前填写的钉钉机器人地址发送测试通知（不读取数据库配置）
func (a *App) TestDingDingNotice(message string, dingRobot string) string {
	return notify.NewDingDingAPI().SendDingDingMessageByRobot(message, dingRobot)
}

// TestFeishuNotice 使用设置页当前填写的飞书机器人地址与签名密钥发送测试通知（不读取数据库配置）
func (a *App) TestFeishuNotice(message string, feishuRobot string, feishuSecret string) string {
	return notify.NewFeishuAPI().SendFeishuMessageByRobot(message, feishuRobot, feishuSecret)
}

// SendFeishuMessage 发送飞书自定义机器人消息（带 5 分钟去重缓存）
func (a *App) SendFeishuMessage(message string, stockCode string) string {
	ttl, _ := a.cache.TTL([]byte(stockCode))
	if ttl > 0 {
		return ""
	}
	err := a.cache.Set([]byte(stockCode), []byte("1"), 60*5)
	if err != nil {
		logger.SugaredLogger.Errorf("set cache error:%s", err.Error())
		return ""
	}
	return notify.NewFeishuAPI().SendFeishuMessage(message)
}

// SendFeishuMessageByType msgType 报警类型: 1 涨跌报警;2 股价报警 3 成本价报警
func (a *App) SendFeishuMessageByType(message string, stockCode string, msgType int) string {
	if strutil.HasPrefixAny(stockCode, []string{"SZ", "SH", "sh", "sz"}) && (!isTradingTime(time.Now())) {
		return "非A股交易时间"
	}
	if strutil.HasPrefixAny(stockCode, []string{"hk", "HK"}) && (!IsHKTradingTime(time.Now())) {
		return "非港股交易时间"
	}
	if strutil.HasPrefixAny(stockCode, []string{"us", "US", "gb_"}) && (!IsUSTradingTime(time.Now())) {
		return "非美股交易时间"
	}

	ttl, _ := a.cache.TTL([]byte(stockCode))
	if ttl > 0 {
		return ""
	}
	err := a.cache.Set([]byte(stockCode), []byte("1"), getMsgTypeTTL(msgType))
	if err != nil {
		logger.SugaredLogger.Errorf("set cache error:%s", err.Error())
		return ""
	}
	stockInfo := &data.StockInfo{}
	db.Dao.Model(stockInfo).Where("code = ?", stockCode).First(stockInfo)
	go notify.NewAlertWindowsApi("go-stock消息通知", getMsgTypeName(msgType), GenNotificationMsg(stockInfo), "").SendNotification()

	go runtime.EventsEmit(a.ctx, "newsPush", map[string]any{
		"time":    "📈 " + getMsgTypeName(msgType),
		"isRed":   true,
		"source":  "go-stock",
		"content": GenNotificationMsg(stockInfo),
	})

	return notify.NewFeishuAPI().SendFeishuMessage(message)
}

// StartFeishuBot 启动飞书应用机器人（前端按钮触发）
// 与 FeishuPush 自定义机器人推送完全独立，使用长连接接收消息并由 AI 回复
func (a *App) StartFeishuBot() string {
	defer PanicHandler()
	if err := a.startFeishuBot(); err != nil {
		return "启动失败：" + err.Error()
	}
	return "飞书应用机器人已启动"
}

// startFeishuBot 内部启动方法，返回 error 便于 domReady 调用
func (a *App) startFeishuBot() error {
	a.feishuBotMu.Lock()
	defer a.feishuBotMu.Unlock()

	if a.feishuBot != nil && a.feishuBot.IsRunning() {
		return fmt.Errorf("飞书应用机器人已在运行中")
	}

	bot := agent.NewFeishuBot()
	if bot == nil {
		return fmt.Errorf("请先在设置中填写飞书 App ID、App Secret，并选择 AI 配置")
	}

	ctx := context.Background()
	if a.ctx != nil {
		ctx = a.ctx
	}
	a.feishuBot = bot

	go func() {
		defer PanicHandler()
		if err := bot.Start(ctx); err != nil {
			logger.SugaredLogger.Errorf("feishu bot start error: %v", err)
		}
	}()

	logger.SugaredLogger.Infof("feishu bot started")
	return nil
}

// StopFeishuBot 停止飞书应用机器人
func (a *App) StopFeishuBot() string {
	defer PanicHandler()
	a.stopFeishuBotInternal()
	return "飞书应用机器人已停止"
}

// stopFeishuBotInternal 内部停止方法（不加 Wails 锁，可被 domReady/shutdown 复用）
func (a *App) stopFeishuBotInternal() {
	a.feishuBotMu.Lock()
	bot := a.feishuBot
	a.feishuBot = nil
	a.feishuBotMu.Unlock()

	if bot != nil {
		bot.Stop()
		logger.SugaredLogger.Infof("feishu bot stopped")
	}
}

// GetFeishuBotStatus 查询飞书应用机器人运行状态
func (a *App) GetFeishuBotStatus() string {
	defer PanicHandler()
	a.feishuBotMu.Lock()
	defer a.feishuBotMu.Unlock()

	if a.feishuBot == nil {
		return "stopped"
	}
	if a.feishuBot.IsRunning() {
		return "running"
	}
	return "stopped"
}

func (a *App) NewChatStream(stock, stockCode, question string, aiConfigId int, sysPromptId *int, enableTools bool, think bool) {
	defer func() {
		if err := recover(); err != nil {
			logger.SugaredLogger.Errorf("NewChatStream panic: %v", err)
			runtime.EventsEmit(a.ctx, "newChatStream", map[string]any{
				"code":    0,
				"content": fmt.Sprintf("AI分析异常: %v", err),
			})
			runtime.EventsEmit(a.ctx, "newChatStream", "DONE")
		}
	}()
	var msgs <-chan map[string]any
	if enableTools {
		msgs = llmapi.NewDeepSeekOpenAi(a.ctx, aiConfigId).NewChatStream(stock, stockCode, question, sysPromptId, a.getAiTools(), think)
	} else {
		msgs = llmapi.NewDeepSeekOpenAi(a.ctx, aiConfigId).NewChatStream(stock, stockCode, question, sysPromptId, []toolkit.Tool{}, think)
	}
	for msg := range msgs {
		runtime.EventsEmit(a.ctx, "newChatStream", msg)
	}
	runtime.EventsEmit(a.ctx, "newChatStream", "DONE")
}

func (a *App) SaveAIResponseResult(stockCode, stockName, result, chatId, question string, aiConfigId int) {
	llmapi.NewDeepSeekOpenAi(a.ctx, aiConfigId).SaveAIResponseResult(stockCode, stockName, result, chatId, question)
}
func (a *App) GetAIResponseResult(stock string) *models.AIResponseResult {
	return llmapi.NewDeepSeekOpenAi(a.ctx, 0).GetAIResponseResult(stock)
}

func (a *App) GetVersionInfo() *models.VersionInfo {
	return &models.VersionInfo{
		Version:           Version,
		Icon:              GetImageBase(icon),
		Alipay:            GetImageBase(alipay),
		Wxpay:             GetImageBase(wxpay),
		Wxgzh:             GetImageBase(wxgzh),
		Content:           VersionCommit,
		OfficialStatement: OFFICIAL_STATEMENT,
		CustomBuild:       CustomBuild,
	}
}

func (a *App) GetUserManual() string {
	return string(userManual)
}

//// checkChromeOnWindows 在 Windows 系统上检查谷歌浏览器是否安装
//func checkChromeOnWindows() bool {
//	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\chrome.exe`, registry.QUERY_VALUE)
//	if err != nil {
//		// 尝试在 WOW6432Node 中查找（适用于 64 位系统上的 32 位程序）
//		key, err = registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\App Paths\chrome.exe`, registry.QUERY_VALUE)
//		if err != nil {
//			return false
//		}
//		defer key.Close()
//	}
//	defer key.Close()
//	_, _, err = key.GetValue("Path", nil)
//	return err == nil
//}
//
//// checkEdgeOnWindows 在 Windows 系统上检查Edge浏览器是否安装，并返回安装路径
//func checkEdgeOnWindows() (string, bool) {
//	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\msedge.exe`, registry.QUERY_VALUE)
//	if err != nil {
//		// 尝试在 WOW6432Node 中查找（适用于 64 位系统上的 32 位程序）
//		key, err = registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\App Paths\msedge.exe`, registry.QUERY_VALUE)
//		if err != nil {
//			return "", false
//		}
//		defer key.Close()
//	}
//	defer key.Close()
//	path, _, err := key.GetStringValue("Path")
//	if err != nil {
//		return "", false
//	}
//	return path, true
//}

func GetImageBase(bytes []byte) string {
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(bytes)
}

func GenNotificationMsg(stockInfo *data.StockInfo) string {
	Price, err := convertor.ToFloat(stockInfo.Price)
	if err != nil {
		Price = 0
	}
	PreClose, err := convertor.ToFloat(stockInfo.PreClose)
	if err != nil {
		PreClose = 0
	}
	var RF float64
	if PreClose > 0 {
		RF = mathutil.RoundToFloat(((Price-PreClose)/PreClose)*100, 2)
	}

	return "[" + stockInfo.Name + "] " + stockInfo.Price + " " + convertor.ToString(RF) + "% " + stockInfo.Date + " " + stockInfo.Time
}

// msgType : 1 涨跌报警(5分钟);2 股价报警(30分钟) 3 成本价报警(30分钟) 4 止盈报警(5分钟) 5 止损报警(5分钟)
func getMsgTypeTTL(msgType int) int {
	switch msgType {
	case 1:
		return 60 * 5
	case 2:
		return 60 * 30
	case 3:
		return 60 * 30
	case 4:
		return 60 * 5
	case 5:
		return 60 * 5
	default:
		return 60 * 5
	}
}

func getMsgTypeName(msgType int) string {
	switch msgType {
	case 1:
		return "涨跌报警"
	case 2:
		return "股价报警"
	case 3:
		return "成本价报警"
	case 4:
		return "止盈报警"
	case 5:
		return "止损报警"
	default:
		return "未知类型"
	}
}

func onExit(a *App) {
	// 清理操作
	//logger.SugaredLogger.Infof("systray onExit")
	//systray.Quit()
	//runtime.Quit(a.ctx)
}

func (a *App) UpdateConfig(settingConfig *data.SettingConfig) string {
	//s1, _ := json.Marshal(settingConfig)
	//logger.SugaredLogger.Infof("UpdateConfig:%s", s1)
	if settingConfig.RefreshInterval > 0 {
		if entryID, exists := a.getCronEntry("MonitorStockPrices"); exists {
			a.cron.Remove(entryID)
		}
		id, _ := a.cron.AddFunc(fmt.Sprintf("@every %ds", settingConfig.RefreshInterval), func() {
			MonitorStockPrices(a)
		})
		a.setCronEntry("MonitorStockPrices", id)
	}

	oldUnusual := data.GetSettingConfig().TdxUnusualNotify
	result := data.UpdateConfig(settingConfig)
	if result == "保存成功！" && oldUnusual != settingConfig.TdxUnusualNotify {
		a.tdxUnusualMonitor.reset()
	}
	return result
}

func (a *App) GetConfig() *data.SettingConfig {
	return data.GetSettingConfig()
}

func (a *App) ExportConfig() string {
	config := data.NewSettingsApi().Export()
	file, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:                "导出配置文件",
		CanCreateDirectories: true,
		DefaultFilename:      "config.json",
	})
	if err != nil {
		logger.SugaredLogger.Errorf("导出配置文件失败:%s", err.Error())
		return err.Error()
	}
	err = os.WriteFile(file, []byte(config), os.ModePerm)
	if err != nil {
		logger.SugaredLogger.Errorf("导出配置文件失败:%s", err.Error())
		return err.Error()
	}
	return "导出成功:" + file
}

// shareUploadTryTimeout 单次分享上传超时：与广场请求一致，主地址无响应时尽快回退备用地址。
const shareUploadTryTimeout = 15 * time.Second

// shareUploadURLs 返回分析报告分享上传的候选地址（主地址优先，备用地址兜底）：
// 广场服务地址为固定配置（定制版不可修改），官网与广场服务同进程部署，/upload 挂在 /api 前缀下。
func shareUploadURLs() []string {
	base := strings.TrimSpace(data.GetSettingConfig().PromptPlazaApiBase)
	urls := make([]string, 0, 2)
	for _, b := range data.PromptPlazaApiBases(base) {
		urls = append(urls, strings.TrimSuffix(b, "/")+"/upload")
	}
	return urls
}

// postShareUpload 依次尝试主/备用广场地址上传分享内容，网络层失败时自动回退备用地址。
// 返回服务端响应文本；全部失败时返回最后一次错误。
func postShareUpload(form map[string]string) (string, error) {
	client := httpclient.CreateHTTPClientWithTimeout(shareUploadTryTimeout)
	var lastErr error
	for _, url := range shareUploadURLs() {
		resp, err := client.R().SetHeader("ua-x", "go-stock").SetFormData(form).Post(url)
		if err != nil {
			lastErr = err
			logger.SugaredLogger.Warnf("分享上传失败，尝试下一个地址：%s | err=%v", url, err)
			continue
		}
		return resp.String(), nil
	}
	return "", lastErr
}

func (a *App) ShareAnalysis(stockCode, stockName string) string {
	res := llmapi.NewDeepSeekOpenAi(a.ctx, 0).GetAIResponseResult(stockCode)
	if res != nil && len(res.Content) > 100 {
		analysisTime := res.CreatedAt.Format("2006/01/02")
		//logger.SugaredLogger.Infof("%s analysisTime:%s", res.CreatedAt, analysisTime)
		response, err := postShareUpload(map[string]string{
			"text":         res.Content,
			"stockCode":    stockCode,
			"stockName":    stockName,
			"analysisTime": analysisTime,
		})
		if err != nil {
			return err.Error()
		}
		return response
	} else {
		return "分析结果异常"
	}
}

// ShareText 直接把文本分享到社区（用于 AI 助手等非 AIResponseResult 场景）。
// 标题解析优先级：
//  1. 从 text 中提取（--- 包裹的 # 标题 → 首个 # 标题 → 首行有效文本，跳过对话开头语）
//  2. 提取失败时用 title（调用方传入的用户提问）作标题
//  3. 仍为空则回退为 "AI助手"
func (a *App) ShareText(text, title string) string {
	text = strings.TrimSpace(text)
	title = strings.TrimSpace(title)
	if text == "" {
		return "内容为空"
	}
	// 1. 优先从正文提取标题
	if extracted := util.ExtractTitleFromContent(text); extracted != "" {
		title = extracted
		logger.SugaredLogger.Infof("ShareText 标题提取成功(正文提取): title=%q | 原文片段=%q", title, snippetForLog(text))
	} else if title != "" {
		// 2. 提取失败，用调用方传入的提问作标题（折叠换行/截断）
		title = sanitizeQuestionTitle(title)
		logger.SugaredLogger.Infof("ShareText 标题兜底(用户提问): title=%q | 原文片段=%q", title, snippetForLog(text))
	} else {
		// 3. 都没有则回退
		title = "AI助手"
		logger.SugaredLogger.Infof("ShareText 标题提取失败，回退为 AI助手 | 原文片段=%q", snippetForLog(text))
	}
	analysisTime := time.Now().Format("2006/01/02")
	response, err := postShareUpload(map[string]string{
		"text":         text,
		"stockCode":    title,
		"stockName":    title,
		"analysisTime": analysisTime,
	})
	if err != nil {
		return err.Error()
	}
	return response
}

// snippetForLog 返回用于日志打印的正文片段：截断到 maxSnippetRunes 个字符，换行转义为字面量 \n。
func snippetForLog(s string) string {
	const maxSnippetRunes = 200
	r := []rune(s)
	if len(r) > maxSnippetRunes {
		r = r[:maxSnippetRunes]
	}
	return strings.ReplaceAll(string(r), "\n", `\n`)
}

// sanitizeQuestionTitle 把用户提问清理为可作标题的单行文本：
// 剥离开头 Markdown 标题符 # 与强调符，换行/制表符折叠为空格，压缩连续空白，截断到 maxLen 字符。
func sanitizeQuestionTitle(s string) string {
	s = strings.TrimSpace(s)
	// 剥离开头的 Markdown 标题符号 #
	for strings.HasPrefix(s, "#") {
		s = strings.TrimSpace(strings.TrimPrefix(s, "#"))
	}
	// 剥离首尾强调/代码修饰符
	s = strings.Trim(s, "*`~_")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\t", " ")
	for strings.Contains(s, "  ") {
		s = strings.ReplaceAll(s, "  ", " ")
	}
	s = strings.TrimSpace(s)
	const maxLen = 60
	r := []rune(s)
	if len(r) <= maxLen {
		return s
	}
	return string(r[:maxLen]) + "…"
}

func (a *App) GetfundList(key string) []data.FundBasic {
	return fundapi.NewFundApi().GetFundList(key)
}
func (a *App) GetFollowedFund() []data.FollowedFund {
	return fundapi.NewFundApi().GetFollowedFund()
}
func (a *App) FollowFund(fundCode string) string {
	return fundapi.NewFundApi().FollowFund(fundCode)
}
func (a *App) UnFollowFund(fundCode string) string {
	return fundapi.NewFundApi().UnFollowFund(fundCode)
}
func (a *App) GetFundKLine(fundCode string, klt string, limit int) *data.KLineSourceResult {
	return fundapi.NewFundKLineApi().GetFundKLineWithFallback(fundCode, klt, limit)
}
func (a *App) GetFundHistoryNetValue(fundCode string, pageSize int, startDate string, endDate string) []data.FundHistoryNetValue {
	res, _ := fundapi.NewFundApi().GetFundHistoryNetValue(fundCode, 1, pageSize, startDate, endDate)
	if res == nil {
		return []data.FundHistoryNetValue{}
	}
	return res
}
func (a *App) GetFundTop10Holdings(fundCode string) []data.FundHoldingStock {
	res, err := fundapi.NewFundApi().GetFundTop10Holdings(fundCode)
	if err != nil || res == nil {
		return []data.FundHoldingStock{}
	}
	return res
}
func (a *App) GetFundRanking(marketType, fundType, sortField, sortOrder string, pageIndex, pageSize int) *data.FundRankingResult {
	res, err := fundapi.NewFundApi().GetFundRanking(marketType, fundType, sortField, sortOrder, pageIndex, pageSize)
	if err != nil || res == nil {
		return &data.FundRankingResult{}
	}
	return res
}
func (a *App) SearchFundCodes(keyword string) []data.FundSearchItem {
	return fundapi.NewFundApi().SearchFundCodes(keyword)
}
func (a *App) GetFollowedFundPaged(pageIndex, pageSize int, keyword string) *data.FollowedFundPagedResult {
	return fundapi.NewFundApi().GetFollowedFundPaged(pageIndex, pageSize, keyword)
}
func (a *App) SaveAsMarkdown(stockCode, stockName string) string {
	res := llmapi.NewDeepSeekOpenAi(a.ctx, 0).GetAIResponseResult(stockCode)
	if res != nil && len(res.Content) > 100 {
		analysisTime := res.CreatedAt.Format("2006-01-02_15_04_05")
		file, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
			Title:           "保存为Markdown",
			DefaultFilename: fmt.Sprintf("%s[%s]AI分析结果_%s.md", stockName, stockCode, analysisTime),
			Filters: []runtime.FileFilter{
				{
					DisplayName: "Markdown",
					Pattern:     "*.md;*.markdown",
				},
			},
		})
		if err != nil {
			return err.Error()
		}
		err = os.WriteFile(file, []byte(res.Content), 0644)
		return "已保存至：" + file
	}
	return "分析结果异常,无法保存。"
}

func (a *App) GetPromptTemplates(name, promptType string) *[]models.PromptTemplate {
	return assistant.NewPromptTemplateApi().GetPromptTemplates(name, promptType)
}
func (a *App) AddPrompt(prompt models.Prompt) string {
	promptTemplate := models.PromptTemplate{
		ID:      prompt.ID,
		Content: prompt.Content,
		Name:    prompt.Name,
		Type:    prompt.Type,
	}
	return assistant.NewPromptTemplateApi().AddPrompt(promptTemplate)
}
func (a *App) DelPrompt(id uint) string {
	return assistant.NewPromptTemplateApi().DelPrompt(id)
}
func (a *App) SetStockAICron(cronText, stockCode string) {
	stockapi.NewStockDataApi().SetStockAICron(cronText, stockCode)
	if strutil.HasPrefixAny(stockCode, []string{"gb_"}) {
		stockCode = strings.ToUpper(stockCode)
		stockCode = strings.Replace(stockCode, "gb_", "us", 1)
		stockCode = strings.Replace(stockCode, "GB_", "us", 1)
	}
	if entryID, exists := a.getCronEntry(stockCode); exists {
		a.cron.Remove(entryID)
	}
	follow := stockapi.NewStockDataApi().GetFollowedStockByStockCode(stockCode)
	id, _ := a.cron.AddFunc(cronText, a.AddCronTask(follow))
	a.setCronEntry(stockCode, id)

}
func (a *App) AddGroup(group data.Group) string {
	ok := stockapi.NewStockGroupApi(db.Dao).AddGroup(group)
	if ok {
		return "添加成功"
	} else {
		return "添加失败"
	}
}
func (a *App) GetGroupList() []data.Group {
	return stockapi.NewStockGroupApi(db.Dao).GetGroupList()
}

func (a *App) UpdateGroupSort(id int, newSort int) bool {
	return stockapi.NewStockGroupApi(db.Dao).UpdateGroupSort(id, newSort)
}

// UpdateGroup 修改分组名称
func (a *App) UpdateGroup(id int, name string) string {
	ok := stockapi.NewStockGroupApi(db.Dao).UpdateGroup(id, name)
	if ok {
		return "修改成功"
	}
	return "修改失败"
}

func (a *App) InitializeGroupSort() bool {
	return stockapi.NewStockGroupApi(db.Dao).InitializeGroupSort()
}

func (a *App) GetGroupStockList(groupId int) []data.GroupStock {
	return stockapi.NewStockGroupApi(db.Dao).GetGroupStockByGroupId(groupId)
}

// GetAllGroupStocks 返回全部分组-股票归属记录（含分组信息），供前端「全部」标签页表格渲染分组列。
func (a *App) GetAllGroupStocks() []data.GroupStock {
	return stockapi.NewStockGroupApi(db.Dao).GetAllGroupStocks()
}

func (a *App) AddStockGroup(groupId int, stockCode string) string {
	ok := stockapi.NewStockGroupApi(db.Dao).AddStockGroup(groupId, stockCode)
	if ok {
		return "添加成功"
	} else {
		return "添加失败"
	}
}

func (a *App) RemoveStockGroup(code, name string, groupId int) string {
	ok := stockapi.NewStockGroupApi(db.Dao).RemoveStockGroup(code, name, groupId)
	if ok {
		return "移除成功"
	} else {
		return "移除失败"
	}
}

func (a *App) RemoveGroup(groupId int) string {
	ok := stockapi.NewStockGroupApi(db.Dao).RemoveGroup(groupId)
	if ok {
		return "移除成功"
	} else {
		return "移除失败"
	}
}

func (a *App) AddConcept(concept data.Concept) string {
	ok := stockapi.NewStockConceptApi(db.Dao).AddConcept(concept)
	if ok {
		return "添加成功"
	} else {
		return "添加失败"
	}
}

func (a *App) GetConceptList() []data.Concept {
	return stockapi.NewStockConceptApi(db.Dao).GetConceptList()
}

// UpdateConcept 修改概念名称
func (a *App) UpdateConcept(id int, name string) string {
	ok := stockapi.NewStockConceptApi(db.Dao).UpdateConcept(id, name)
	if ok {
		return "修改成功"
	}
	return "修改失败"
}

func (a *App) RemoveConcept(conceptId int) string {
	ok := stockapi.NewStockConceptApi(db.Dao).RemoveConcept(conceptId)
	if ok {
		return "移除成功"
	} else {
		return "移除失败"
	}
}

func (a *App) AddStockConcept(conceptId int, stockCode string) string {
	ok := stockapi.NewStockConceptApi(db.Dao).AddStockConcept(conceptId, stockCode)
	if ok {
		return "添加成功"
	} else {
		return "添加失败"
	}
}

func (a *App) RemoveStockConcept(code, name string, conceptId int) string {
	ok := stockapi.NewStockConceptApi(db.Dao).RemoveStockConcept(code, name, conceptId)
	if ok {
		return "移除成功"
	} else {
		return "移除失败"
	}
}

// GetAllStockConcepts 返回全部概念-股票归属记录（含概念信息），供前端「全部」标签页表格渲染概念列。
func (a *App) GetAllStockConcepts() []data.ConceptStock {
	return stockapi.NewStockConceptApi(db.Dao).GetAllStockConcepts()
}

func (a *App) GetStockConceptsByStockCode(stockCode string) []data.ConceptStock {
	return stockapi.NewStockConceptApi(db.Dao).GetStockConceptsByStockCode(stockCode)
}

// GetStockHolderNumData 获取股票最新一期股东户数、较上期变化及筹码集中度数据（仅A股，港股/美股返回空）
func (a *App) GetStockHolderNumData(stockCode string) *models.StockHolderNumRespResult {
	if stockcode.IsHKStockCode(stockCode) || stockcode.IsUSStockCode(stockCode) {
		return nil
	}
	res := stockapi.NewStockDataApi().GetStockHolderNum(stockCode)
	if res == nil || len(res.Result.Data) == 0 {
		return nil
	}
	return &res.Result.Data[0]
}

func (a *App) GetStockKLine(stockCode, stockName string, days int64) *[]data.KLineData {
	// 港股优先使用 gotdx (通达信 ExKLine2) 获取日K线，失败再降级到腾讯接口
	if stockcode.IsHKStockCode(stockCode) {
		tdxData := tdxapi.NewTdxKLineApi().GetMACKLineData(stockCode, "101", int(days))
		if tdxData != nil && len(*tdxData) > 0 {
			return tdxData
		}
	}
	return stockapi.NewStockDataApi().GetHK_KLineData(stockCode, "day", days)
}

func (a *App) GetStockMinutePriceLineData(stockCode, stockName string) map[string]any {
	res := make(map[string]any, 4)
	priceData, date := stockapi.NewStockDataApi().GetStockMinutePriceData(stockCode)
	res["priceData"] = priceData
	res["date"] = date
	res["stockName"] = stockName
	res["stockCode"] = stockCode
	return res
}

// GetTdxMinuteTimeData 通过 gotdx 获取当日分时图数据（A股走标准协议，港美股走 MAC MACTickCharts）。
// 返回分时点列表（时间/价格/均价/成交量）+ 当日行情概览（昨收/今开/最高/最低/收盘/总量/总额）。
func (a *App) GetTdxMinuteTimeData(stockCode string) *data.TdxMinuteTimeDataBundle {
	return tdxapi.NewTdxKLineApi().GetMinuteTimeDataAuto(stockCode)
}

// GetHistoryTdxMinuteTimeData 通过 gotdx 获取历史日期的分时图数据。
// A 股走标准协议 StockHistoryTickChart（用 buildAShareMinuteTimeSlots 生成时间轴），
// 港美股走扩展行情 ExTickChart（date>0 时返回历史分时，自带 Time 字段）。
// tradeDate 格式 "YYYY-MM-DD"（如 "2026-07-17"）。
func (a *App) GetHistoryTdxMinuteTimeData(stockCode, tradeDate string) *data.TdxMinuteTimeDataBundle {
	return tdxapi.NewTdxKLineApi().GetHistoryMinuteTimeDataAuto(stockCode, tradeDate)
}

// GetTdxTransactionData 通过 gotdx 获取当日分笔成交明细（A股走标准协议，港美股走 MAC MACTransactions）。
// start 为起始偏移，count 为请求条数（A股最大 500，港美股最大 1000）。
func (a *App) GetTdxTransactionData(stockCode string, start uint32, count uint32) *[]data.TdxTransactionData {
	return tdxapi.NewTdxKLineApi().GetTransactionDataAuto(stockCode, start, count)
}

// GetAllTdxTransactionData 通过 gotdx 循环分页拉取当日全量分笔成交明细。
// A 股走 StockFullTransaction（内部循环 count=600），港美股走 MAC 循环 count=1000。
// 返回顺序为「从早到晚」，安全上限 50000 笔。
// 默认走数据库缓存（5 分钟 TTL），命中缓存直接返回不请求 gotdx。
func (a *App) GetAllTdxTransactionData(stockCode string) *[]data.TdxTransactionData {
	return tdxapi.NewTdxKLineApi().GetAllTransactionDataAuto(stockCode, false)
}

// RefreshAllTdxTransactionData 强制刷新：跳过缓存直接走 gotdx 拉取全量，并刷新缓存。
// 供前端「刷新」按钮使用，确保拿到最新数据。
func (a *App) RefreshAllTdxTransactionData(stockCode string) *[]data.TdxTransactionData {
	return tdxapi.NewTdxKLineApi().GetAllTransactionDataAuto(stockCode, true)
}

// GetHistoryTdxTransactionData 通过 gotdx 获取历史日期的全量分笔成交明细（带买卖方向）。
// A 股走 StockHistoryFullTransactionWithTrans，港美股走 ExHistoryTransaction。
// tradeDate 格式 "YYYY-MM-DD"（如 "2026-07-17"）。默认走缓存，5 分钟 TTL。
func (a *App) GetHistoryTdxTransactionData(stockCode, tradeDate string) *[]data.TdxTransactionData {
	return tdxapi.NewTdxKLineApi().GetHistoryTransactionDataAuto(stockCode, tradeDate, false)
}

// RefreshHistoryTdxTransactionData 强制刷新历史分笔成交：跳过缓存直接走 gotdx 拉取，并刷新缓存。
func (a *App) RefreshHistoryTdxTransactionData(stockCode, tradeDate string) *[]data.TdxTransactionData {
	return tdxapi.NewTdxKLineApi().GetHistoryTransactionDataAuto(stockCode, tradeDate, true)
}

func (a *App) GetStockCommonKLine(stockCode, stockName string, days int64) *[]data.KLineData {
	return stockapi.NewStockDataApi().GetCommonKLineData(stockCode, "day", days)
}

// GetStockEastMoneyKLine 东方财富多周期 K 线（分钟：1/5/10/60/120；日 101、周 102、半年 105、年 106）。
// klt 与东方财富接口一致；10 分钟由 1 分钟数据聚合。limit 为根数上限（最大 5000）。
func (a *App) GetStockEastMoneyKLine(stockCode, stockName string, klt string, limit int) *[]data.KLineData {
	return a.GetStockEastMoneyKLinePage(stockCode, stockName, klt, limit, "")
}

// GetStockEastMoneyKLinePage 分页拉取 K 线：end 为东财 end 参数（YYYYMMDD 或 YYYYMMDDHHmmss），空字符串表示取最新一段（同 GetStockEastMoneyKLine）。
func (a *App) GetStockEastMoneyKLinePage(stockCode, stockName string, klt string, limit int, end string) *[]data.KLineData {
	if limit <= 0 {
		limit = 500
	}
	if limit > 5000 {
		limit = 5000
	}
	klt = strings.TrimSpace(klt)
	if klt == "" {
		klt = "1"
	}
	api := klineapi.NewEastMoneyKLineApi(data.GetSettingConfig())
	end = strings.TrimSpace(end)
	//if klt == "10" {
	//	fetchN := limit * 10
	//	if fetchN > 5000 {
	//		fetchN = 5000
	//	}
	//	raw := api.GetKLineDataBefore(stockCode, "1", "", fetchN, end)
	//	return data.AggregateKLineEveryN(raw, 10)
	//}
	return api.GetKLineDataBefore(stockCode, klt, "", limit, end)
}

// GetStockKLineWithFallback 多数据源自动切换 K 线：优先东方财富，不可用时自动切换新浪财经。
// 返回 KLineSourceResult，包含 data（K 线数组）和 source（实际使用的数据源标识：eastmoney / sina）。
// adjustFlag 控制复权类型："qfq"前复权、"hfq"后复权、"none"/"0"不复权、""沿用各数据源默认行为。
func (a *App) GetStockKLineWithFallback(stockCode, stockName string, klt string, limit int, adjustFlag string) *data.KLineSourceResult {
	if limit <= 0 {
		limit = 500
	}
	if limit > 5000 {
		limit = 5000
	}
	klt = strings.TrimSpace(klt)
	if klt == "" {
		klt = "101"
	}
	return klineapi.FetchKLineWithFallback(stockCode, stockName, klt, limit, "", adjustFlag)
}

// GetStockKLinePageWithFallback 多数据源自动切换 K 线（分页取更早历史）。
// end 非空表示向前翻页：MAC（按 end 过滤）、东方财富、币安/Bitget/OKX 支持日期游标，其余源自动跳过。
// adjustFlag 控制复权类型："qfq"前复权、"hfq"后复权、"none"/"0"不复权、""沿用各数据源默认行为。
func (a *App) GetStockKLinePageWithFallback(stockCode, stockName string, klt string, limit int, end string, adjustFlag string) *data.KLineSourceResult {
	if limit <= 0 {
		limit = 500
	}
	if limit > 5000 {
		limit = 5000
	}
	klt = strings.TrimSpace(klt)
	if klt == "" {
		klt = "101"
	}
	return klineapi.FetchKLineWithFallback(stockCode, stockName, klt, limit, end, adjustFlag)
}

// ===== 币安 USDT-M 永续合约 =====

// GetBinanceFuturesSymbols 获取全部币安 USDT-M 永续合约基础信息（品种列表）。
func (a *App) GetBinanceFuturesSymbols() []data.BinanceSymbolInfo {
	return futures.BinanceSymbolList()
}

// GetBinanceFuturesTicker 获取永续合约 24h 行情；symbols 为英文逗号分隔的合约标识，为空时返回全部。
func (a *App) GetBinanceFuturesTicker(symbols string) []data.BinanceTicker24h {
	api := futures.NewBinanceFuturesApi()
	list := strings.TrimSpace(symbols)
	if list == "" {
		return api.GetAllTickers()
	}
	out := make([]data.BinanceTicker24h, 0)
	for _, s := range strings.Split(list, ",") {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if t := api.GetTicker24h(s); t != nil {
			out = append(out, *t)
		}
	}
	return out
}

// GetBinanceFuturesPremium 获取全部合约的标记价与当期资金费率（榜单排序用）。
func (a *App) GetBinanceFuturesPremium() []data.BinancePremiumIndex {
	return futures.NewBinanceFuturesApi().GetAllPremiumIndex()
}

// GetBinanceFuturesDerivatives 获取单个合约的永续衍生指标（资金费率/未平仓量/多空比 + 历史序列）。
func (a *App) GetBinanceFuturesDerivatives(symbol, period string, limit int) *data.BinanceDerivativesBundle {
	return futures.NewBinanceFuturesApi().GetDerivatives(symbol, period, limit)
}

// GetBinanceFundingRateHistory 获取资金费率历史。
func (a *App) GetBinanceFundingRateHistory(symbol string, limit int) []data.BinanceFundingRate {
	return futures.NewBinanceFuturesApi().GetFundingRateHistory(symbol, limit)
}

// GetBinanceOpenInterestHist 获取未平仓量历史序列。
func (a *App) GetBinanceOpenInterestHist(symbol, period string, limit int) []data.BinanceOpenInterestHist {
	return futures.NewBinanceFuturesApi().GetOpenInterestHist(symbol, period, limit)
}

// GetBinanceLongShortRatio 获取多空比历史；ratioType 取 global（全局账户比）/ topPosition（大户持仓比）/ taker（主动买卖比）。
func (a *App) GetBinanceLongShortRatio(symbol, period, ratioType string, limit int) []data.BinanceLongShortRatio {
	api := futures.NewBinanceFuturesApi()
	switch ratioType {
	case "topPosition", "top":
		return api.GetTopLongShortPositionRatio(symbol, period, limit)
	case "taker":
		return api.GetTakerLongShortRatio(symbol, period, limit)
	default:
		return api.GetLongShortAccountRatio(symbol, period, limit)
	}
}

// GetExchangeAnnouncements 获取交易所公告资讯（币安 CMS + OKX v5 公告聚合）。
// source: all/binance/okx；catalog: 币安为分类ID（如 48 新币上线），OKX 为 annType（如 announcements-new-listings），空为全部；page 从 1 开始。
func (a *App) GetExchangeAnnouncements(source, catalog string, page int) []data.ExchangeAnnouncement {
	return futures.FetchExchangeAnnouncements(source, catalog, page)
}

// GetBitgetFuturesSymbols 获取全部 Bitget 美股永续合约基础信息（已过滤为非股票 RWA 之外的品种）。
func (a *App) GetBitgetFuturesSymbols() []data.BitgetSymbolInfo {
	return futures.BitgetSymbolList()
}

// GetBitgetFuturesTicker 获取美股永续合约 24h 行情；symbols 为英文逗号分隔的合约标识，为空时返回全部。
func (a *App) GetBitgetFuturesTicker(symbols string) []data.BitgetTicker {
	api := futures.NewBitgetFuturesApi()
	list := strings.TrimSpace(symbols)
	if list == "" {
		return api.GetAllTickers()
	}
	out := make([]data.BitgetTicker, 0)
	for _, s := range strings.Split(list, ",") {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if t := api.GetTicker(s); t != nil {
			out = append(out, *t)
		}
	}
	return out
}

// GetBitgetFuturesDerivatives 获取单个美股永续合约的衍生指标（资金费率/标记价基差/当前未平仓量）。
// 注意：Bitget 美股永续不提供多空持仓比，且无 OI 历史端点，故只有当前值。
func (a *App) GetBitgetFuturesDerivatives(symbol string) *data.BitgetDerivativesBundle {
	return futures.NewBitgetFuturesApi().GetDerivatives(symbol)
}

// GetBitgetFundingRateHistory 获取美股永续合约资金费率历史（按时间升序）。
func (a *App) GetBitgetFundingRateHistory(symbol string, limit int) []data.BitgetFundingRate {
	return futures.NewBitgetFuturesApi().GetFundingRateHistory(symbol, limit)
}

// GetFuturesPositionTrend 获取股指期货（IF/IH/IC/IM）前20会员多空单持仓趋势，
// 用于与大盘指数K线走势对照分析。variety 支持 IF/if/IF主力/沪深300 等写法；
// contract 为空时自动定位主力合约；days 为最近交易日数量（默认 60，上限 500）。
// 主源为东方财富数据中心（含现货指数收盘价与基差），失败自动降级中金所官网 CSV。
func (a *App) GetFuturesPositionTrend(variety string, contract string, days int) *data.FuturesPositionResp {
	return stockapi.NewFuturesPositionApi().GetFuturesPositionTrend(variety, contract, days)
}

// GetFuturesMemberRank 获取股指期货某交易日前20会员持仓明细龙虎榜（中金所官网）。
// variety 支持 IF/IH/IC/IM；tradeDate 格式 YYYY-MM-DD，为空取最近一个交易日。
func (a *App) GetFuturesMemberRank(variety string, tradeDate string) []data.FuturesMemberRank {
	return stockapi.NewFuturesPositionApi().GetFuturesMemberRank(variety, tradeDate)
}

// GetChipDistribution 获取/计算股票筹码分布（筹码图）数据（用于前端绘图）。
// days：近多少个交易日；bins：分箱数量；adjustFlag：""/qfq/hfq
func (a *App) GetChipDistribution(stockCode string, days int, bins int, adjustFlag string) (*data.ChipDistributionResult, error) {
	stockCode = strings.TrimSpace(stockCode)
	if stockCode == "" {
		return nil, fmt.Errorf("stockCode 不能为空")
	}
	if days <= 0 {
		days = 120
	}
	if bins <= 0 {
		bins = 80
	}
	adjustFlag = strings.TrimSpace(strings.ToLower(adjustFlag))
	if adjustFlag != "" && adjustFlag != "qfq" && adjustFlag != "hfq" {
		adjustFlag = "qfq"
	}

	api := klineapi.NewEastMoneyKLineApi(data.GetSettingConfig())
	if !api.ValidateStockCode(stockCode) {
		return nil, fmt.Errorf("股票代码无效：%s", stockCode)
	}

	var kLines *[]data.KLineData

	if adjustFlag != "" {
		kLines = api.GetKLineData(stockCode, "101", adjustFlag, days)
	} else {
		result := klineapi.FetchKLineWithFallback(stockCode, "", "101", days, "")
		if result != nil && result.Data != nil {
			kLines = result.Data
		}
	}

	if kLines == nil || len(*kLines) == 0 {
		return nil, fmt.Errorf("未获取到K线数据")
	}
	calculator := signalapi.NewChipDistributionCalculator()
	return calculator.Calculate(stockCode, *kLines, bins)
}

// GetTdxCallAuction 通过通达信协议获取集合竞价数据。
// stockCode 格式如 600519.SH、000001.SZ、430047.BJ；start 为起始位置（0=最新）；count 为请求数量（最大 500）。
func (a *App) GetTdxCallAuction(stockCode string, start uint32, count uint32) *[]data.TdxCallAuctionData {
	if count <= 0 {
		count = 500
	}
	api := tdxapi.NewTdxKLineApi()
	return api.GetCallAuction(stockCode, start, count)
}

func (a *App) GetTdxCompanyInfo(stockCode string) *data.TdxCompanyInfoBundle {
	api := tdxapi.NewTdxKLineApi()
	return api.GetF10Data(stockCode)
}

func (a *App) GetTdxFinanceInfo(stockCode string) *data.TdxFinanceInfo {
	api := tdxapi.NewTdxKLineApi()
	return api.GetFinanceInfo(stockCode)
}

func (a *App) GetTdxXDXRInfo(stockCode string) *[]data.TdxXDXRItem {
	api := tdxapi.NewTdxKLineApi()
	return api.GetXDXRInfo(stockCode)
}

func (a *App) GetTdxCompanyCategoryList(stockCode string) *[]data.TdxCompanyCategory {
	api := tdxapi.NewTdxKLineApi()
	return api.GetF10CategoryList(stockCode)
}

func (a *App) GetTdxCompanyCategoryContent(stockCode string, categoryName string) *data.TdxCompanyInfoSection {
	api := tdxapi.NewTdxKLineApi()
	return api.GetF10CategoryContent(stockCode, categoryName)
}

// GetTdxSymbolBelongBoard 通过通达信 MAC 接口获取股票所属板块信息
func (a *App) GetTdxSymbolBelongBoard(stockCode string) *[]data.MACBelongBoardItem {
	api := tdxapi.NewTdxKLineApi()
	return api.GetMACSymbolBelongBoard(stockCode)
}

func (a *App) GetTelegraphList(source string) *[]*models.Telegraph {
	telegraphs := newsapi.NewMarketNewsApi().GetTelegraphList(source)
	return telegraphs
}

// 快讯抓取节流：市场快讯页每 10 秒刷新一次，若每次刷新都重新抓取三个数据源，
// 会形成约 54 次/分钟的网络请求与大量写库操作（去重 COUNT + 插入 + 标签 FirstOrCreate），
// 在 SQLite 单写者模型下直接拖慢页面自身查询。这里限制最短抓取间隔，
// 期间页面刷新只重新读库返回；抓取本身由后台 cron（app.go 中的新闻推送任务）继续保证。
const telegraphRefetchInterval = 60 * time.Second

var (
	telegraphRefetchMu   sync.Mutex
	telegraphRefetchTime time.Time
)

// telegraphShouldRefetch 判断距上次抓取是否已超过最小间隔，并记录本次抓取时间
func telegraphShouldRefetch() bool {
	telegraphRefetchMu.Lock()
	defer telegraphRefetchMu.Unlock()
	if !telegraphRefetchTime.IsZero() && time.Since(telegraphRefetchTime) < telegraphRefetchInterval {
		return false
	}
	telegraphRefetchTime = time.Now()
	return true
}

func (a *App) ReFleshTelegraphList(source string) *[]*models.Telegraph {
	if telegraphShouldRefetch() {
		go newsapi.NewMarketNewsApi().TelegraphList(30)
		go newsapi.NewMarketNewsApi().GetSinaNews(30)
		go newsapi.NewMarketNewsApi().TradingViewNews()
		go newsapi.NewMarketNewsApi().GetGelonghuiNews()
	}
	telegraphs := newsapi.NewMarketNewsApi().GetTelegraphList(source)
	return telegraphs
}

func (a *App) GlobalStockIndexes() map[string]any {
	return newsapi.NewMarketNewsApi().GlobalStockIndexes(30)
}

// GetGovDepartments 获取国务院各部门网站列表（来自中国政府网部门网站列表页）
func (a *App) GetGovDepartments() *[]newsapi.GovDepartment {
	return newsapi.NewPolicyNewsApi().GetGovDepartments()
}

// GetPolicyNews 获取指定部门发布的最新政策新闻
func (a *App) GetPolicyNews(department string, limit int) *[]newsapi.PolicyNewsItem {
	return newsapi.NewPolicyNewsApi().GetPolicyNews(department, limit)
}

// GetKeyDeptPolicyNews 聚合重点部门最新政策新闻
func (a *App) GetKeyDeptPolicyNews(limit int) *[]newsapi.PolicyNewsItem {
	return newsapi.NewPolicyNewsApi().GetKeyDeptPolicyNews(limit)
}

// GetAllDeptPolicyNews 聚合全部部门最新政策新闻（默认视图）
func (a *App) GetAllDeptPolicyNews(limit int) *[]newsapi.PolicyNewsItem {
	return newsapi.NewPolicyNewsApi().GetAllDeptPolicyNews(limit)
}

// GetStoredPolicyNews 从数据库读取已持久化的政策新闻（department/keyword 可空，日期倒序分页）
func (a *App) GetStoredPolicyNews(department, keyword string, page, pageSize int) *[]newsapi.PolicyNewsItem {
	return newsapi.NewPolicyNewsApi().GetStoredPolicyNews(department, keyword, page, pageSize)
}

// GetKeyDepartments 获取重点部门列表（用户自定义优先，未自定义时返回默认列表）
func (a *App) GetKeyDepartments() *[]string {
	return newsapi.NewPolicyNewsApi().GetKeyDepartments()
}

// SaveKeyDepartments 保存用户自定义重点部门列表（空列表=恢复默认）
func (a *App) SaveKeyDepartments(departments []string) string {
	return newsapi.NewPolicyNewsApi().SaveKeyDepartments(departments)
}

// GlobalStockIndexesReadable 将全球指数 JSON 转为 AI 易读 Markdown 文本。
func (a *App) GlobalStockIndexesReadable() string {
	return newsapi.NewMarketNewsApi().GlobalStockIndexesReadable(30)
}

// summarySession 标识一次进行中的 SummaryStockNews 流式会话。
// 使用可比较的指针类型，便于会话结束时判断自己是否仍是当前会话，
// 避免误清后来新会话的取消句柄。
type summarySession struct {
	cancel context.CancelFunc
}

// agentRunSession 标识一次进行中的 AI Agent 流式会话（按 sessionId 隔离）。
// 使用可比较的指针类型，便于会话结束时判断自己是否仍是该 sessionId 的当前会话，
// 避免误清后来新会话的取消句柄。
type agentRunSession struct {
	cancel context.CancelFunc
}

func (a *App) SummaryStockNews(question string, aiConfigId int, sysPromptId *int, enableTools bool, think bool, eventName string, historyJSON string, imagesJSON string) {
	// 允许前端自定义事件名，避免不同页面之间的事件冲突
	if strings.TrimSpace(eventName) == "" {
		eventName = "summaryStockNews"
	}

	ctx, cancel := context.WithCancel(a.ctx)

	// 保存当前会话（按 eventName 隔离），用于前端中断；同一入口的新会话开始时取消旧会话
	session := &summarySession{cancel: cancel}
	a.summaryMu.Lock()
	if prev := a.summarySessions[eventName]; prev != nil {
		prev.cancel()
	}
	a.summarySessions[eventName] = session
	a.summaryMu.Unlock()
	// 仅当自己仍是该事件名的当前会话时才清空，防止误清新会话的取消句柄
	clearSession := func() {
		a.summaryMu.Lock()
		if a.summarySessions[eventName] == session {
			delete(a.summarySessions, eventName)
		}
		a.summaryMu.Unlock()
	}

	// 解析对话历史（AI 助手记忆）：空字符串或解析失败则无历史
	// 注意：历史消息中的图片不重发（base64 体积大，多轮重发会迅速撑爆请求体），
	// 仅当前提问携带的图片（imagesJSON）会作为 image_url 内容块发送。
	var history []map[string]interface{}
	if strings.TrimSpace(historyJSON) != "" {
		var list []models.AiAssistantMessage
		if err := json.Unmarshal([]byte(historyJSON), &list); err == nil && len(list) > 0 {
			history = make([]map[string]interface{}, 0, len(list))
			for _, m := range list {
				item := map[string]interface{}{"role": m.Role, "content": m.Content}
				if m.Role == "assistant" && m.Reasoning != "" {
					item["reasoning_content"] = m.Reasoning
				}
				history = append(history, item)
			}
		}
	}

	// 解析当前提问携带的图片（base64 data URL 或 http(s) 图片链接，仅视觉模型生效）
	var images []string
	if strings.TrimSpace(imagesJSON) != "" {
		_ = json.Unmarshal([]byte(imagesJSON), &images)
	}

	aiClient := llmapi.NewDeepSeekOpenAi(ctx, aiConfigId)
	var msgs <-chan map[string]any
	if enableTools {
		// 临时屏蔽响应较慢的工具（见 data.tempDisabledToolNames），避免拖长 AI 总结等待时间
		msgs = aiClient.NewSummaryStockNewsStreamWithTools(question, sysPromptId, toolsapi.FilterTempDisabledTools(a.getAiTools()), think, history, images)
	} else {
		msgs = aiClient.NewSummaryStockNewsStream(question, sysPromptId, think, history, images)
	}

	// 无输出看门狗：数据抓取、工具调用或流式输出长时间没有任何消息时强制结束，
	// 保证前端一定能收到结束事件，避免界面一直停留在“AI分析中”
	requestTimeout := time.Duration(aiClient.GetTimeout()) * time.Second
	if requestTimeout <= 0 {
		requestTimeout = 300 * time.Second
	}
	stallTimeout := requestTimeout + 120*time.Second
	timer := time.NewTimer(stallTimeout)
	defer timer.Stop()

	// 流式增量合并：模型每秒可能推送数十个 token，逐条 EventsEmit 会产生大量 IPC 调用，
	// 前端每收到一条消息就要把整篇 markdown 重新解析一次。这里把连续同字段的增量合并，
	// 每 streamFlushInterval 统一发送一次，内容顺序与逐条发送时完全一致。
	const streamFlushInterval = 100 * time.Millisecond

	// streamDelta 判断消息是否为可合并的纯文本增量，是则返回字段名与增量文本
	streamDelta := func(msg any) (string, string, bool) {
		m, ok := msg.(map[string]any)
		if !ok {
			return "", "", false
		}
		if code, ok := m["code"].(int); !ok || code != 1 {
			return "", "", false
		}
		if extra, _ := m["extraContent"].(string); extra != "" {
			return "", "", false
		}
		field, text := "", ""
		if c, _ := m["content"].(string); c != "" {
			field, text = "content", c
		}
		if r, _ := m["reasoning_content"].(string); r != "" {
			if field != "" {
				return "", "", false // 同时携带两种内容，不合并，按原样发送
			}
			field, text = "reasoning_content", r
		}
		if field == "" {
			return "", "", false
		}
		return field, text, true
	}

	flushTimer := time.NewTimer(streamFlushInterval)
	if !flushTimer.Stop() {
		<-flushTimer.C
	}
	defer flushTimer.Stop()
	flushTimerRunning := false
	startFlushTimer := func() {
		if flushTimerRunning {
			return
		}
		flushTimer.Reset(streamFlushInterval)
		flushTimerRunning = true
	}
	stopFlushTimer := func() {
		if !flushTimerRunning {
			return
		}
		if !flushTimer.Stop() {
			select {
			case <-flushTimer.C:
			default:
			}
		}
		flushTimerRunning = false
	}

	var (
		pendingMsg   map[string]any
		pendingField string
		pendingText  strings.Builder
	)
	// flushStream 把缓冲区里已合并的增量发给前端；无缓冲内容时不做任何事
	flushStream := func() {
		stopFlushTimer()
		if pendingMsg == nil {
			return
		}
		pendingMsg[pendingField] = pendingText.String()
		runtime.EventsEmit(a.ctx, eventName, pendingMsg)
		pendingMsg = nil
		pendingField = ""
		pendingText.Reset()
	}

	for {
		select {
		case msg, ok := <-msgs:
			// 当前会话已被新的请求或手动中断取代：丢弃残余消息（避免污染新会话的输出），
			// 发送 CANCELLED 而非 DONE，避免前端把刚开始的新分析误标为“分析完成”
			if ctx.Err() != nil {
				if ok {
					go func() {
						for range msgs {
						}
					}()
				}
				clearSession()
				runtime.EventsEmit(a.ctx, eventName, "CANCELLED")
				return
			}
			if !ok {
				// 流正常结束：先把缓冲区里剩余的内容发出，再通知结束
				flushStream()
				clearSession()
				runtime.EventsEmit(a.ctx, eventName, "DONE")
				return
			}
			timer.Reset(stallTimeout)
			if field, text, isDelta := streamDelta(msg); isDelta {
				if field != pendingField {
					flushStream()
					pendingField = field
				}
				pendingMsg = msg
				pendingText.WriteString(text)
				startFlushTimer()
			} else {
				// 非增量消息（工具调用日志、错误等）：先落地缓冲区，保证前端拼接顺序不变
				flushStream()
				runtime.EventsEmit(a.ctx, eventName, msg)
			}
		case <-flushTimer.C:
			flushTimerRunning = false
			flushStream()
		case <-timer.C:
			// 长时间无输出，强制结束，防止前端永远停在“AI分析中”
			logger.SugaredLogger.Errorf("SummaryStockNews no message for %s, force finishing", stallTimeout)
			flushStream()
			cancel()
			go func() {
				for range msgs {
				}
			}()
			runtime.EventsEmit(a.ctx, eventName, map[string]any{
				"code":     0,
				"question": question,
				"content":  "\n\n---\n**AI 分析超时或长时间无响应，已强制结束。**请重试，或检查网络/代理/模型服务配置。",
			})
			clearSession()
			runtime.EventsEmit(a.ctx, eventName, "DONE")
			return
		case <-ctx.Done():
			// 被新请求或前端手动中断取代，静默结束
			go func() {
				for range msgs {
				}
			}()
			clearSession()
			runtime.EventsEmit(a.ctx, eventName, "CANCELLED")
			return
		}
	}
}
func (a *App) GetIndustryRank(sort string, cnt int) []any {
	res := newsapi.NewMarketNewsApi().GetIndustryRank(sort, cnt)
	return res["data"].([]any)
}
func (a *App) GetIndustryMoneyRankSina(fenlei, sort string) []map[string]any {
	res := newsapi.NewMarketNewsApi().GetIndustryMoneyRankSina(fenlei, sort)
	return res
}
func (a *App) GetMoneyRankSina(sort string) []map[string]any {
	res := newsapi.NewMarketNewsApi().GetMoneyRankSina(sort)
	return res
}

func (a *App) GetStockMoneyTrendByDay(stockCode string, days int) []map[string]any {
	res := newsapi.NewMarketNewsApi().GetStockMoneyTrendByDay(stockCode, days)
	slice.Reverse(res)
	return res
}

// OpenURL
//
//	@Description:  跨平台打开默认浏览器
//	@receiver a
//	@param url
func (a *App) OpenURL(url string) {
	runtime.BrowserOpenURL(a.ctx, url)
}

// SaveImage
//
//	@Description: 跨平台保存图片
//	@receiver a
//	@param name
//	@param base64Data
//	@return error
func (a *App) SaveImage(name, base64Data string) string {
	filePath, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "保存图片",
		DefaultFilename: name + "AI分析.png",
		Filters: []runtime.FileFilter{
			{
				DisplayName: "PNG 图片",
				Pattern:     "*.png",
			},
		},
	})
	if err != nil || filePath == "" {
		return "文件路径,无法保存。"
	}

	base64Data = strings.ReplaceAll(base64Data, " ", "+")
	base64Data = strings.ReplaceAll(base64Data, "\n", "")
	base64Data = strings.ReplaceAll(base64Data, "\r", "")
	if idx := strings.Index(base64Data, ";base64,"); idx != -1 {
		base64Data = base64Data[idx+8:]
	} else if idx := strings.Index(base64Data, "base64,"); idx != -1 {
		base64Data = base64Data[idx+7:]
	} else if strings.HasPrefix(base64Data, "data:") {
		if commaIdx := strings.Index(base64Data, ","); commaIdx != -1 {
			base64Data = base64Data[commaIdx+1:]
		}
	}
	decodeString, err := base64.StdEncoding.DecodeString(base64Data)
	if err != nil {
		decodeString, err = base64.RawStdEncoding.DecodeString(base64Data)
	}
	if err != nil {
		return "文件内容异常,无法保存。" + err.Error()
	}

	err = os.WriteFile(filepath.Clean(filePath), decodeString, os.ModePerm)
	if err != nil {
		return "保存结果异常,无法保存。"
	}
	return filePath
}

// SaveWordFile
//
//	@Description: // 跨平台保存word
//	@receiver a
//	@param filename
//	@param base64Data
//	@return error
func (a *App) SaveWordFile(filename string, base64Data string) string {
	filePath, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "保存 Word 文件",
		DefaultFilename: filename,
		Filters: []runtime.FileFilter{
			{DisplayName: "Word 文件", Pattern: "*.docx"},
		},
	})
	if err != nil || filePath == "" {
		return "文件路径,无法保存。"
	}

	base64Data = strings.ReplaceAll(base64Data, " ", "+")
	base64Data = strings.ReplaceAll(base64Data, "\n", "")
	base64Data = strings.ReplaceAll(base64Data, "\r", "")
	if idx := strings.Index(base64Data, ";base64,"); idx != -1 {
		base64Data = base64Data[idx+8:]
	} else if idx := strings.Index(base64Data, "base64,"); idx != -1 {
		base64Data = base64Data[idx+7:]
	} else if strings.HasPrefix(base64Data, "data:") {
		if commaIdx := strings.Index(base64Data, ","); commaIdx != -1 {
			base64Data = base64Data[commaIdx+1:]
		}
	}
	decodeString, err := base64.StdEncoding.DecodeString(base64Data)
	if err != nil {
		decodeString, err = base64.RawStdEncoding.DecodeString(base64Data)
	}
	if err != nil {
		return "文件内容异常,无法保存。" + err.Error()
	}
	err = os.WriteFile(filepath.Clean(filePath), decodeString, 0777)
	if err != nil {
		return "保存结果异常,无法保存。"
	}
	return filePath
}

// GetAiConfigs
//
//	@Description: // 获取 AiConfig 列表
//	@receiver a
//	@return error
func (a *App) GetAiConfigs() []*data.AIConfig {
	return data.GetSettingConfig().AiConfigs
}

// UpdateAiConfigs 仅更新 AI 模型服务配置，供独立的 AI 模型服务管理页面调用
func (a *App) UpdateAiConfigs(aiConfigs []*data.AIConfig) string {
	return data.UpdateAiConfigsOnly(aiConfigs)
}

// GetAiAssistantSession 获取 AI 助手会话消息列表，sessionId 为空时获取最新的
func (a *App) GetAiAssistantSession(sessionId string) (*models.AiAssistantSessionResp, error) {
	return assistant.GetAiAssistantSession(sessionId)
}

// UploadImageToImageBed 将 base64 图片上传到免费图床（img.scdn.io），返回外链 URL。
// AI 助手视觉对话默认走外链 URL 模式：本地图先托管到图床转成 URL 再发送。
func (a *App) UploadImageToImageBed(base64Data string, filename string) (string, error) {
	return markdownapi.UploadImageToImageBed(base64Data, filename)
}

// SaveAiAssistantSession 保存 AI 助手会话消息到数据库
func (a *App) SaveAiAssistantSession(sessionId string, messages []models.AiAssistantMessage) error {
	return assistant.SaveAiAssistantSession(sessionId, messages)
}

// ListAiAssistantSessions 获取 AI 助手会话的元信息（sessionId/标题/更新时间/置顶），置顶优先、其余按更新时间倒序。
// keyword 非空时为搜索模式（匹配会话标题与内容），否则仅返回最近 limit 条。
func (a *App) ListAiAssistantSessions(keyword string, limit int) []models.AiAssistantSessionMeta {
	list, err := assistant.ListAiAssistantSessions(keyword, limit)
	if err != nil {
		logger.SugaredLogger.Errorf("ListAiAssistantSessions failed: %v", err)
		return []models.AiAssistantSessionMeta{}
	}
	return list
}

// RenameAiAssistantSession 设置会话自定义标题；标题为空时清除自定义，回退为正文派生标题
func (a *App) RenameAiAssistantSession(sessionId string, title string) error {
	return assistant.RenameAiAssistantSession(sessionId, title)
}

// SetAiAssistantSessionPinned 设置会话置顶标记，置顶会话在列表中排在最前
func (a *App) SetAiAssistantSessionPinned(sessionId string, pinned bool) error {
	return assistant.SetAiAssistantSessionPinned(sessionId, pinned)
}

// DeleteAiAssistantSession 删除指定 AI 助手会话（含其对话记忆）：
// 先中断该会话正在进行的 Agent 运行，避免删除后后台仍在写入。
func (a *App) DeleteAiAssistantSession(sessionId string) error {
	a.AbortChatWithAgentBySession(sessionId)
	return assistant.DeleteAiAssistantSession(sessionId)
}

// FetchAiModels
//
//	@Description: 根据接口地址与 apiKey 自动获取支持的模型列表（OpenAI/DeepSeek 兼容 /models 接口）
//	@receiver a
//	@param baseUrl 接口地址（如 https://api.deepseek.com）
//	@param apiKey  鉴权令牌
//	@param extraHeaders 自定义 HTTP Header（JSON 格式字符串，可为空）
//	@return []string 模型 ID 列表
func (a *App) FetchAiModels(baseUrl, apiKey, extraHeaders string) []string {
	baseUrl = strutil.Trim(baseUrl)
	apiKey = strutil.Trim(apiKey)
	if baseUrl == "" || apiKey == "" {
		return []string{}
	}

	type modelItem struct {
		ID string `json:"id"`
	}
	var respData struct {
		Data []modelItem `json:"data"`
	}

	client := httpclient.SharedHTTPClient
	client.SetBaseURL(baseUrl)

	req := client.R().
		SetHeader("Authorization", "Bearer "+apiKey).
		SetHeader("Content-Type", "application/json").
		SetResult(&respData)
	if extra := llmapi.BuildExtraHeaders(extraHeaders, ""); len(extra) > 0 {
		req = req.SetHeaders(extra)
	}
	resp, err := req.Get("/models")
	if err != nil {
		logger.SugaredLogger.Errorf("FetchAiModels error: %v", err)
		return []string{}
	}
	if resp.IsError() {
		logger.SugaredLogger.Errorf("FetchAiModels http error: %s", resp.Status())
		return []string{}
	}

	modelsList := make([]string, 0, len(respData.Data))
	for _, m := range respData.Data {
		if strings.TrimSpace(m.ID) != "" {
			modelsList = append(modelsList, m.ID)
		}
	}
	return modelsList
}

type AiModelInfo struct {
	ModelName     string `json:"modelName"`
	MaxTokens     int    `json:"maxTokens"`     // 输出上限（max_tokens API 参数）
	ContextWindow int    `json:"contextWindow"` // 上下文窗口（输入+输出总容量）
	Source        string `json:"source"`
}

func (a *App) FetchAiModelInfo(baseUrl, apiKey, modelName, extraHeaders string) *AiModelInfo {
	baseUrl = strutil.Trim(baseUrl)
	modelName = strutil.Trim(modelName)
	if baseUrl == "" || modelName == "" {
		return nil
	}

	info := &AiModelInfo{
		ModelName:     modelName,
		MaxTokens:     0,
		ContextWindow: 0,
		Source:        "",
	}

	if apiKey != "" {
		type modelDetail struct {
			ID             string `json:"id"`
			MaxContextLen  int    `json:"max_context_length"`
			ContextLength  int    `json:"context_length"`
			MaxOutputTok   int    `json:"max_output_tokens"`
			MaxTokensField int    `json:"max_tokens"`
		}
		var detail modelDetail

		client := httpclient.SharedHTTPClient
		client.SetBaseURL(baseUrl)

		req := client.R().
			SetHeader("Authorization", "Bearer "+apiKey).
			SetHeader("Content-Type", "application/json").
			SetResult(&detail)
		if extra := llmapi.BuildExtraHeaders(extraHeaders, ""); len(extra) > 0 {
			req = req.SetHeaders(extra)
		}
		resp, err := req.Get("/models/" + modelName)

		if err == nil && !resp.IsError() && detail.ID != "" {
			// 上下文窗口：优先 max_context_length，其次 context_length
			if detail.MaxContextLen > 0 {
				info.ContextWindow = detail.MaxContextLen
				info.Source = "api"
			} else if detail.ContextLength > 0 {
				info.ContextWindow = detail.ContextLength
				info.Source = "api"
			}
			// 输出上限：优先 max_output_tokens，其次 max_tokens
			if detail.MaxOutputTok > 0 {
				info.MaxTokens = detail.MaxOutputTok
				info.Source = "api"
			} else if detail.MaxTokensField > 0 {
				info.MaxTokens = detail.MaxTokensField
				info.Source = "api"
			}
		}
	}

	// 兜底：从内置模型表补全未获取到的字段
	if info.ContextWindow == 0 {
		if cw := agent.GetBuiltinModelContextWindow(modelName); cw > 0 {
			info.ContextWindow = cw
			if info.Source == "" {
				info.Source = "builtin"
			}
		}
	}
	if info.MaxTokens == 0 {
		if mo := agent.GetBuiltinModelMaxOutput(modelName); mo > 0 {
			info.MaxTokens = mo
			if info.Source == "" {
				info.Source = "builtin"
			}
		}
	}

	return info
}

// InitCronTasks 在应用启动时，自动为启用状态的定时任务创建调度
func (a *App) InitCronTasks() {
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
		entryID, err := a.cron.AddFunc(taskCopy.CronExpr, func() {
			err := agent.NewCronTaskApi().ExecuteTask(a.ctx, &taskCopy)
			if err != nil {
				logger.SugaredLogger.Errorf("启动任务失败：%v %s", err, taskCopy.Name)
				return
			}
		})
		if err != nil {
			logger.SugaredLogger.Errorf("自动创建定时任务失败：%v %s", err, taskCopy.Name)
			continue
		}
		a.setCronEntry(convertor.ToString(taskCopy.ID)+"_"+taskCopy.Name, entryID)
	}
	a.catchUpRecommendBacktest(cronApi)
}

// recommendBacktestCatchUpHours 推荐回测启动补偿阈值：距上次回测超过该时长则开机补跑一次。
// 取 20 小时（<24 小时）既保证"每天至少执行一次"，又避免同一天多次启动重复执行。
const recommendBacktestCatchUpHours = 20

// catchUpRecommendBacktest 推荐回测启动补偿：定时任务只有在应用运行到触发时刻才会执行，
// 用户收盘后未开机就会整天漏跑。对每个超过阈值未执行的持有期任务依次后台补跑；
// 回测对"推荐 + 持有期"只核算一次（已回测记录自动跳过），故补跑不会产生重复数据。
func (a *App) catchUpRecommendBacktest(cronApi *agent.CronTaskApi) {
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
			if err := agent.NewCronTaskApi().ExecuteTask(a.ctx, &list[i]); err != nil {
				logger.SugaredLogger.Errorf("推荐回测启动补偿执行失败：%v %s", err, list[i].Name)
			}
		}
	}(stale)
}

// AbortSummaryStockNews 取消全部正在进行的 SummaryStockNews 流式回答，保持"全停"语义
func (a *App) AbortSummaryStockNews() {
	a.summaryMu.Lock()
	defer a.summaryMu.Unlock()
	for name, session := range a.summarySessions {
		session.cancel()
		delete(a.summarySessions, name)
	}
}

// AbortSummaryStockNewsByEvent 仅取消指定事件名（页面入口）正在进行的总结会话，
// 多入口并行时互不影响（如市场总结的中断按钮不影响悬浮助手的回答）。
func (a *App) AbortSummaryStockNewsByEvent(eventName string) {
	if strings.TrimSpace(eventName) == "" {
		eventName = "summaryStockNews"
	}
	a.summaryMu.Lock()
	defer a.summaryMu.Unlock()
	if session := a.summarySessions[eventName]; session != nil {
		session.cancel()
		delete(a.summarySessions, eventName)
	}
}

// CreateCronTask
//
//	@Description: 创建定时任务
//	@receiver a
//	@param task 定时任务信息
//	@return string 操作结果
func (a *App) CreateCronTask(task *models.CronTask) string {
	err := agent.NewCronTaskApi().Create(task)
	if err != nil {
		return fmt.Sprintf("创建失败：%v", err)
	}
	taskCopy := *task
	entryID, err := a.cron.AddFunc(taskCopy.CronExpr, func() {
		err := agent.NewCronTaskApi().ExecuteTask(a.ctx, &taskCopy)
		if err != nil {
			logger.SugaredLogger.Errorf("执行任务失败：%v %s", err, taskCopy.Name)
			return
		}
	})
	a.setCronEntry(convertor.ToString(task.ID)+"_"+task.Name, entryID)
	if err != nil {
		return "任务创建成功,但定时失败"
	}
	return "创建成功"
}

func (a *App) UpdateCronTask(task *models.CronTask) string {
	err := agent.NewCronTaskApi().Update(task)
	if err != nil {
		return fmt.Sprintf("更新失败：%v", err)
	}
	if entryID, exists := a.getCronEntry(convertor.ToString(task.ID) + "_" + task.Name); exists {
		a.cron.Remove(entryID)
	}
	taskCopy := *task
	entryID, err := a.cron.AddFunc(taskCopy.CronExpr, func() {
		err := agent.NewCronTaskApi().ExecuteTask(a.ctx, &taskCopy)
		if err != nil {
			logger.SugaredLogger.Errorf("执行任务失败：%v %s", err, taskCopy.Name)
			return
		}
	})
	a.setCronEntry(convertor.ToString(task.ID)+"_"+task.Name, entryID)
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
func (a *App) DeleteCronTask(id uint) string {
	err := agent.NewCronTaskApi().Delete(id)
	task, err := agent.NewCronTaskApi().GetByID(id)
	if err == nil {
		if entryID, exists := a.getCronEntry(convertor.ToString(id) + "_" + task.Name); exists {
			a.cron.Remove(entryID)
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
func (a *App) GetCronTaskByID(id uint) *models.CronTask {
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
func (a *App) GetCronTaskList(query *models.CronTaskQuery) *models.CronTaskPageResp {
	return agent.NewCronTaskApi().List(query)
}

// EnableCronTask
//
//	@Description: 启用/禁用定时任务
//	@receiver a
func (a *App) EnableCronTask(id uint, enable bool) string {
	err := agent.NewCronTaskApi().EnableTask(id, enable)
	task, err := agent.NewCronTaskApi().GetByID(id)
	if err == nil {
		if entryID, exists := a.getCronEntry(convertor.ToString(id) + "_" + task.Name); exists {
			a.cron.Remove(entryID)
		}
		if enable {
			taskCopy := *task
			entryID, err := a.cron.AddFunc(taskCopy.CronExpr, func() {
				err := agent.NewCronTaskApi().ExecuteTask(a.ctx, &taskCopy)
				if err != nil {
					logger.SugaredLogger.Errorf("%s 执行任务失败：%v", taskCopy.Name, err)
					return
				}
			})
			a.setCronEntry(convertor.ToString(id)+"_"+task.Name, entryID)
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
func (a *App) ExecuteCronTaskNow(id uint) string {
	task, err := agent.NewCronTaskApi().GetByID(id)
	if err != nil {
		return fmt.Sprintf("任务不存在：%v", err)
	}

	go func() {
		err := agent.NewCronTaskApi().ExecuteTask(a.ctx, task)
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
func (a *App) GetCronTaskTypes() []lo.Tuple2[string, string] {
	return agent.NewCronTaskApi().GetTaskTypes()
}

// ---------------- 每日复盘 / 盘前策略 ----------------

// GenerateDailyReviewNow
//
//	@Description: 手动生成每日复盘报告（后台执行，完成后通过 dailyReviewGenerated 事件通知前端）
//	@param date 报告日期（空串=今天）
//	@param aiConfigId AI 配置 ID（0=使用第一个 AI 配置）
//	@param sysPromptId 系统提示词模板 ID（0=内置复盘提示词）
//	@param agentMode AI 分析模式（""=自动/react/plan_execute/deepagents）
func (a *App) GenerateDailyReviewNow(date string, aiConfigId int, sysPromptId int, agentMode string) string {
	go func() {
		_, err := agent.NewDailyReviewApi().GenerateDailyReview(a.ctx, date, agent.FirstAiConfigId(aiConfigId), sysPromptId, false, agentMode, "manual")
		if err != nil {
			logger.SugaredLogger.Errorf("手动生成复盘报告失败：%v", err)
		}
	}()
	return "复盘报告生成中，完成后将自动展示"
}

// GetDailyReviewByDate 按日期查询复盘报告
func (a *App) GetDailyReviewByDate(date string) *models.DailyReview {
	return agent.NewDailyReviewApi().GetDailyReviewByDate(date)
}

// GetLatestDailyReview 查询最近一条复盘报告
func (a *App) GetLatestDailyReview() *models.DailyReview {
	return agent.NewDailyReviewApi().GetLatestDailyReview()
}

// GetDailyReviewList 分页查询历史复盘报告
func (a *App) GetDailyReviewList(page int, pageSize int) *models.DailyReviewPageData {
	return agent.NewDailyReviewApi().GetDailyReviewList(page, pageSize)
}

// DeleteDailyReview 删除复盘报告
func (a *App) DeleteDailyReview(id uint) string {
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
func (a *App) GenerateMorningStrategyNow(date string, aiConfigId int, sysPromptId int, agentMode string) string {
	go func() {
		_, err := agent.NewMorningStrategyApi().GenerateMorningStrategy(a.ctx, date, agent.FirstAiConfigId(aiConfigId), sysPromptId, false, agentMode, "manual")
		if err != nil {
			logger.SugaredLogger.Errorf("手动生成盘前策略失败：%v", err)
		}
	}()
	return "盘前策略生成中，完成后将自动展示"
}

// GetMorningStrategyByDate 按日期查询盘前策略
func (a *App) GetMorningStrategyByDate(date string) *models.MorningStrategy {
	return agent.NewMorningStrategyApi().GetMorningStrategyByDate(date)
}

// GetLatestMorningStrategy 查询最近一条盘前策略
func (a *App) GetLatestMorningStrategy() *models.MorningStrategy {
	return agent.NewMorningStrategyApi().GetLatestMorningStrategy()
}

// GetMorningStrategyList 分页查询历史盘前策略
func (a *App) GetMorningStrategyList(page int, pageSize int) *models.MorningStrategyPageData {
	return agent.NewMorningStrategyApi().GetMorningStrategyList(page, pageSize)
}

// DeleteMorningStrategy 删除盘前策略
func (a *App) DeleteMorningStrategy(id uint) string {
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
func (a *App) ValidateCronExpr(expr string) string {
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
func (a *App) SearchCronTasks(keyword string) []models.CronTask {
	return agent.NewCronTaskApi().SearchTasks(keyword)
}

// CalculateNextRunTime 根据 Cron 表达式计算下一次运行时间
// 参数:
//   - cron: Cron 表达式，用于定义任务调度的时间规则
//
// 返回值:
//   - string: 格式化为 "2006-01-02 15:04:05" 的下一次运行时间字符串
func (a *App) CalculateNextRunTime(cron string) string {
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
func (a *App) CalculateNextRunTimes(cron string, count int) []string {
	times := agent.NewCronTaskApi().CalculateNextRunTimes(cron, count)
	result := make([]string, 0, len(times))
	for _, t := range times {
		result = append(result, t.Format("2006-01-02 15:04:05"))
	}
	return result
}

// AddTradingRecord 添加交易记录
// 参数:
//   - record: 交易记录结构体
//
// 返回值:
//   - uint: 新添加的交易记录ID
//   - error: 错误信息
func (a *App) AddTradingRecord(record data.TradingRecord) (uint, error) {
	return stockapi.NewStockDataApi().AddTradingRecord(record)
}

// GetTradingRecordList 获取交易记录列表（分页与筛选，返回结构与 AI 推荐列表一致）
func (a *App) GetTradingRecordList(query data.TradingRecordListQuery) *data.TradingRecordPageData {
	page, err := stockapi.NewStockDataApi().GetTradingRecordList(query)
	if err != nil {
		return &data.TradingRecordPageData{}
	}
	return page
}

// GetTradingRecordById 根据ID获取单个交易记录
// 参数:
//   - id: 交易记录ID
//
// 返回值:
//   - *data.TradingRecord: 交易记录指针
//   - error: 错误信息
func (a *App) GetTradingRecordById(id uint) (*data.TradingRecord, error) {
	return stockapi.NewStockDataApi().GetTradingRecordById(id)
}

// GetTradingRecordStatistics 获取交易记录统计数据
// 统计始终基于全部历史记录，确保总盈亏与当日盈亏真实准确，不受列表筛选条件影响
//
// 返回值:
//   - *data.TradingRecordStatistics: 统计数据指针
func (a *App) GetTradingRecordStatistics() *data.TradingRecordStatistics {
	stats, err := stockapi.NewStockDataApi().GetTradingRecordStatistics()
	if err != nil {
		return &data.TradingRecordStatistics{}
	}
	return stats
}

// UpdateTradingRecord 更新交易记录
// 参数:
//   - record: 交易记录结构体
//
// 返回值:
//   - error: 错误信息
func (a *App) UpdateTradingRecord(record data.TradingRecord) error {
	return stockapi.NewStockDataApi().UpdateTradingRecord(record)
}

// DeleteTradingRecord 删除交易记录
// 参数:
//   - id: 交易记录ID
//
// 返回值:
//   - error: 错误信息
func (a *App) DeleteTradingRecord(id uint) error {
	return stockapi.NewStockDataApi().DeleteTradingRecord(id)
}

// ImportTradingRecordsFromExcel 弹出文件选择框选择券商导出的成交记录文件并批量导入交易日志。
// 支持 GBK/UTF-8 编码的 Tab 分隔文本（扩展名可为 .xls/.xlsx/.txt/.csv）。
// 用户取消选择时返回 nil, nil。
//
// 返回值:
//   - *data.TradingRecordImportResult: 导入结果汇总
//   - error: 错误信息
func (a *App) ImportTradingRecordsFromExcel() (*data.TradingRecordImportResult, error) {
	dialogOptions := runtime.OpenDialogOptions{
		Title: "选择券商导出的成交记录文件",
		Filters: []runtime.FileFilter{
			{DisplayName: "Excel/文本 (*.xls;*.xlsx;*.txt;*.csv)", Pattern: "*.xls;*.xlsx;*.txt;*.csv"},
			{DisplayName: "所有文件 (*.*)", Pattern: "*.*"},
		},
	}
	filePath, err := runtime.OpenFileDialog(a.ctx, dialogOptions)
	if err != nil {
		return nil, err
	}
	if filePath == "" {
		// 用户取消选择
		return nil, nil
	}
	return stockapi.NewStockDataApi().ImportTradingRecords(filePath)
}

// ExportTradingRecordTemplate 弹出保存对话框，将交易记录导入模板保存为 Excel（.xlsx）文件。
// 用户取消保存时返回空字符串，不报错。
func (a *App) ExportTradingRecordTemplate() (string, error) {
	dialogOptions := runtime.SaveDialogOptions{
		Title:           "保存交易记录导入模板",
		DefaultFilename: "交易记录导入模板.xlsx",
		Filters: []runtime.FileFilter{
			{DisplayName: "Excel (*.xlsx)", Pattern: "*.xlsx"},
		},
	}
	filePath, err := runtime.SaveFileDialog(a.ctx, dialogOptions)
	if err != nil {
		return "", err
	}
	if filePath == "" {
		// 用户取消保存
		return "", nil
	}
	xlsxData, err := stockapi.NewStockDataApi().TradingRecordTemplateXLSX()
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filePath, xlsxData, 0644); err != nil {
		return "", err
	}
	return filePath, nil
}

// ExportTableToXLSX 弹出保存对话框，把表格数据（含二级表头）导出为 Excel（.xlsx）文件。
// 用于「指标选股」「形态选股」等前端表格导出：前端传列定义 + 行数据，后端生成 xlsx。
// 用户取消保存时返回空字符串，不报错。
func (a *App) ExportTableToXLSX(defaultFileName string, table data.ExportTableData) (string, error) {
	if defaultFileName == "" {
		defaultFileName = "导出数据.xlsx"
	}
	dialogOptions := runtime.SaveDialogOptions{
		Title:           "导出为 Excel",
		DefaultFilename: defaultFileName,
		Filters: []runtime.FileFilter{
			{DisplayName: "Excel (*.xlsx)", Pattern: "*.xlsx"},
		},
	}
	filePath, err := runtime.SaveFileDialog(a.ctx, dialogOptions)
	if err != nil {
		return "", err
	}
	if filePath == "" {
		// 用户取消保存
		return "", nil
	}
	xlsxData, err := data.BuildTableXLSX(table)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filePath, xlsxData, 0644); err != nil {
		return "", err
	}
	return filePath, nil
}

// CheckFrequentTrading 检查是否频繁交易
// 参数:
//   - stockCode: 股票代码
//
// 返回值:
//   - map[string]any: 包含 canTrade (bool) 和 msg (string)
func (a *App) CheckFrequentTrading(stockCode string) map[string]any {
	canTrade, msg := stockapi.NewStockDataApi().CheckFrequentTrading(stockCode)
	return map[string]any{
		"canTrade": canTrade,
		"msg":      msg,
	}
}

func (a *App) FetchAndSaveMarketStatistic() {
	if !isTradingTime(time.Now()) {
		logger.SugaredLogger.Debugf("当前非交易时间，跳过市场统计数据采集")
		return
	}
	err := emapi.NewMarketStatisticApi().FetchAndSave()
	if err != nil {
		logger.SugaredLogger.Errorf("获取市场统计数据失败: %v", err)
	}
}

func (a *App) GetTodayMarketStatistic() []models.MarketStatistic {
	return emapi.NewMarketStatisticApi().GetTodayData()
}

func (a *App) GetMarketStatisticByDate(date string) []models.MarketStatistic {
	return emapi.NewMarketStatisticApi().GetByDate(date)
}

func (a *App) GetRecentDaysMarketStatistic(days int) []models.MarketStatistic {
	return emapi.NewMarketStatisticApi().GetRecentDaysData(days)
}

// GetIndexTline 获取指数分时数据（财联社）
// date 格式: "2026-07-22" 或 "20260722"，空字符串取当日
func (a *App) GetIndexTline(date string) *data.IndexTlineResult {
	res, err := newsapi.NewClsMarketApi().GetIndexTline(date)
	if err != nil {
		logger.SugaredLogger.Errorf("GetIndexTline error: %v", err)
		return nil
	}
	return res
}

// GetSectorAnchors 获取板块异动时间点（财联社）
// date 格式: "2026-07-22" 或 "20260722"，空字符串取当日
func (a *App) GetSectorAnchors(date string) []data.SectorAnchor {
	res, err := newsapi.NewClsMarketApi().GetSectorAnchors(date)
	if err != nil {
		logger.SugaredLogger.Errorf("GetSectorAnchors error: %v", err)
		return nil
	}
	return res
}

func (a *App) GetMarketEmotion() *data.MarketEmotion {
	res, err := newsapi.NewClsMarketApi().GetMarketEmotion()
	if err != nil {
		logger.SugaredLogger.Errorf("GetMarketEmotion error: %v", err)
		return nil
	}
	return res
}

func (a *App) GetIndexQuotes() []data.IndexQuoteItem {
	res, err := newsapi.NewClsMarketApi().GetIndexQuotes()
	if err != nil {
		logger.SugaredLogger.Errorf("GetIndexQuotes error: %v", err)
		return nil
	}
	return res
}

// GetGlobalIndexTrend 获取海外指数/韩股当日实时分时走势
// 主源：东方财富 trends2（内置 3 次重试）；东财失败且为韩股个股时自动切换 Naver 分时兜底
// （Naver fchart 不支持 KOSPI 指数分时，KOSPI 仅东财源）
func (a *App) GetGlobalIndexTrend(stockCode string) *data.GlobalIndexTrendResult {
	res := klineapi.NewEastMoneyKLineApi(data.GetSettingConfig()).GetGlobalIndexTrend(stockCode)
	if res == nil || len(res.Items) == 0 {
		if naver := stockapi.GetKoreaMinuteTrend(stockCode); naver != nil && len(naver.Items) > 0 {
			return naver
		}
	}
	return res
}

// GetKoreaDayKLine 获取韩股日K（Naver fchart，支持 KOSPI 指数与韩股个股，全历史）
// stockCode 形如 "100.KS11"（韩国KOSPI）、"177.005930"（三星电子）、"177.000660"（SK海力士）
func (a *App) GetKoreaDayKLine(stockCode string, days int) *[]data.KLineData {
	return stockapi.GetKoreaDayKLine(stockCode, days)
}

// ==================== 自定义知识库向量管理 ====================
//
// 以下方法委托给 agent.KnowledgeBaseApi，前端通过 Wails IPC 调用。
// 业务逻辑在 backend/agent/knowledge_base.go 与 knowledge_base_api.go 中实现。

// CreateKnowledgeBase 创建知识库
func (a *App) CreateKnowledgeBase(name, description string, aiConfigID uint, embeddingModel string) (*agent.KnowledgeBaseInfo, error) {
	return agent.NewKnowledgeBaseApi().CreateKB(name, description, aiConfigID, embeddingModel)
}

// ListAIServicesForKB 列出可用于知识库 embedding 的 AI 服务（前端下拉选择用）
func (a *App) ListAIServicesForKB() ([]agent.KBAIServiceOption, error) {
	return agent.NewKnowledgeBaseApi().ListAIServicesForKB()
}

// GetLongTermMemoryAiConfigId 读取长期记忆绑定的向量服务 ID（0=自动）
func (a *App) GetLongTermMemoryAiConfigId() int {
	return agent.NewKnowledgeBaseApi().GetLongTermMemoryAiConfigId()
}

// SetLongTermMemoryAiConfigId 设置长期记忆绑定的向量服务 ID
func (a *App) SetLongTermMemoryAiConfigId(id int) error {
	return agent.NewKnowledgeBaseApi().SetLongTermMemoryAiConfigId(id)
}

// GetLongTermMemoryRetentionSetting 读取长期记忆保留策略设置（条数上限/保留天数，含默认值）
func (a *App) GetLongTermMemoryRetentionSetting() *agent.LTMMemoryRetentionSetting {
	return agent.NewKnowledgeBaseApi().GetLongTermMemoryRetentionSetting()
}

// warmupVectorStore 后台预热向量库（startup 调用）：完成一次性迁移并加载持久化库，
// 使打开知识库/长期记忆页签及 Agent 首次检索零等待。异步执行，不阻塞启动。
func (a *App) warmupVectorStore() {
	agent.WarmupVectorStores()
}

// SetLongTermMemoryRetentionSetting 设置长期记忆保留策略（任意一项 <=0 恢复默认），
// 保存后立即触发一次后台清理使新配置生效
func (a *App) SetLongTermMemoryRetentionSetting(maxCount int, retentionDays int) error {
	return agent.NewKnowledgeBaseApi().SetLongTermMemoryRetentionSetting(maxCount, retentionDays)
}

// ListKnowledgeBases 列出所有知识库（按创建时间升序）
func (a *App) ListKnowledgeBases() []*agent.KnowledgeBaseInfo {
	return agent.NewKnowledgeBaseApi().ListKB()
}

// GetKnowledgeBase 获取指定知识库的元信息
func (a *App) GetKnowledgeBase(name string) (*agent.KnowledgeBaseInfo, error) {
	return agent.NewKnowledgeBaseApi().GetKB(name)
}

// DeleteKnowledgeBase 删除指定知识库（包括所有文档与 collection）
func (a *App) DeleteKnowledgeBase(name string) error {
	return agent.NewKnowledgeBaseApi().DeleteKB(name)
}

// AddKBDocument 向指定 KB 添加一段文本（自动切片入库）
func (a *App) AddKBDocument(kbName, content, source string) ([]string, error) {
	return agent.NewKnowledgeBaseApi().AddDocument(kbName, content, source)
}

// UploadKBFile 解析指定文件并入库到 KB（支持 .txt/.md）
func (a *App) UploadKBFile(kbName, filePath string) ([]string, error) {
	return agent.NewKnowledgeBaseApi().UploadFile(kbName, filePath)
}

// UploadKBFiles 批量导入多个文件到 KB（异步后台处理，立即返回）
func (a *App) UploadKBFiles(kbName string, filePaths []string) error {
	return agent.NewKnowledgeBaseApi().UploadFiles(kbName, filePaths)
}

// GetKBVectorizingStatus 查询指定 KB 的向量化状态
func (a *App) GetKBVectorizingStatus(kbName string) (*agent.KBVectorizingStatus, error) {
	return agent.NewKnowledgeBaseApi().GetKBVectorizingStatus(kbName), nil
}

// GetAllKBVectorizingStatuses 查询所有 KB 的向量化状态（前端轮询用）
func (a *App) GetAllKBVectorizingStatuses() (map[string]*agent.KBVectorizingStatus, error) {
	return agent.NewKnowledgeBaseApi().GetAllKBVectorizingStatuses(), nil
}

// SearchKnowledgeBase 在指定 KB 中检索语义相关文档
func (a *App) SearchKnowledgeBase(kbName, query string, topK int) ([]agent.KnowledgeBaseSearchResult, error) {
	return agent.NewKnowledgeBaseApi().SearchKB(kbName, query, topK)
}

// ListKBDocuments 列出指定 KB 中的所有文档切片
func (a *App) ListKBDocuments(kbName string) ([]agent.KnowledgeBaseDocument, error) {
	return agent.NewKnowledgeBaseApi().ListDocuments(kbName)
}

// ListKBDocumentsPaged 分页返回指定 KB 的文档列表（后台分页）
func (a *App) ListKBDocumentsPaged(kbName string, page, pageSize int) (*agent.KBDocumentsPage, error) {
	return agent.NewKnowledgeBaseApi().ListDocumentsPaged(kbName, page, pageSize)
}

// DeleteKBDocument 从指定 KB 中删除单个文档
func (a *App) DeleteKBDocument(kbName, docID string) error {
	return agent.NewKnowledgeBaseApi().DeleteDocument(kbName, docID)
}

// PickKBFilePath 弹出系统文件选择对话框，返回用户选择的文件绝对路径。
// 用于知识库文档上传场景：前端调用此方法获取路径后再调用 UploadKBFile。
// 用户取消选择时返回空字符串。
func (a *App) PickKBFilePath() (string, error) {
	dialogOptions := runtime.OpenDialogOptions{
		Title: "选择知识库文档",
		Filters: []runtime.FileFilter{
			{DisplayName: "文本/Markdown (*.txt;*.md)", Pattern: "*.txt;*.md"},
			{DisplayName: "所有文件 (*.*)", Pattern: "*.*"},
		},
	}
	return runtime.OpenFileDialog(a.ctx, dialogOptions)
}

// PickKBFilePaths 弹出系统多选文件对话框，返回用户选择的文件绝对路径数组。
// 用于知识库批量导入场景：前端调用此方法获取路径数组后再调用 UploadKBFiles。
// 用户取消选择时返回空数组。
func (a *App) PickKBFilePaths() ([]string, error) {
	dialogOptions := runtime.OpenDialogOptions{
		Title: "选择知识库文档（可多选）",
		Filters: []runtime.FileFilter{
			{DisplayName: "文本/Markdown (*.txt;*.md)", Pattern: "*.txt;*.md"},
			{DisplayName: "所有文件 (*.*)", Pattern: "*.*"},
		},
	}
	return runtime.OpenMultipleFilesDialog(a.ctx, dialogOptions)
}

// ============ 知识图谱 ============

// BuildKBGraph 异步构建知识库的知识图谱（LLM 抽取实体关系）
// aiConfigID>0 用指定对话服务，=0 自动取首个 chat 类型
func (a *App) BuildKBGraph(kbName string, aiConfigID uint) error {
	return agent.NewKnowledgeBaseApi().BuildKBGraph(kbName, aiConfigID)
}

// GetKBGraph 读取指定 KB 的知识图谱数据（未构建时返回 nil, nil）
func (a *App) GetKBGraph(kbName string) (*agent.KBGraph, error) {
	return agent.NewKnowledgeBaseApi().GetKBGraph(kbName)
}

// GetKBGraphBuildStatus 查询指定 KB 的图谱构建状态
func (a *App) GetKBGraphBuildStatus(kbName string) (*agent.KBGraphBuildStatus, error) {
	return agent.NewKnowledgeBaseApi().GetKBGraphBuildStatus(kbName), nil
}

// DeleteKBGraph 删除指定 KB 的知识图谱
func (a *App) DeleteKBGraph(kbName string) error {
	return agent.NewKnowledgeBaseApi().DeleteKBGraph(kbName)
}

// GetLongTermMemoryInfo 获取长期记忆向量库信息（文档数、就绪状态、绑定服务）
func (a *App) GetLongTermMemoryInfo() (*agent.LTMInfo, error) {
	return agent.NewKnowledgeBaseApi().GetLongTermMemoryInfo(), nil
}

// SearchLongTermMemory 检索长期记忆（语义召回历史问答）
func (a *App) SearchLongTermMemory(query string, topK int) ([]agent.MemoryRecall, error) {
	return agent.NewKnowledgeBaseApi().SearchLongTermMemory(query, topK)
}

// SearchAllKnowledge 跨所有自定义知识库 + 长期记忆统一检索
func (a *App) SearchAllKnowledge(query string, topK int) ([]agent.UnifiedKnowledgeHit, error) {
	return agent.NewKnowledgeBaseApi().SearchAllKnowledge(query, topK)
}

// SubmitAgentFeedback 提交用户对 Agent 回答的反馈（👍/👎 + 可选原因）
func (a *App) SubmitAgentFeedback(fb *models.AgentFeedback) error {
	return agent.NewAgentFeedbackApi().SubmitFeedback(fb)
}

// ListAgentFeedback 分页查询反馈记录
func (a *App) ListAgentFeedback(page, pageSize int) (agent.FeedbackPageData, error) {
	return agent.NewAgentFeedbackApi().ListFeedback(page, pageSize)
}

// GetAgentFeedbackStats 获取反馈聚合统计
func (a *App) GetAgentFeedbackStats() (*agent.FeedbackStats, error) {
	return agent.NewAgentFeedbackApi().FeedbackStats()
}

// DeleteAgentFeedback 删除单条反馈
func (a *App) DeleteAgentFeedback(id uint) error {
	return agent.NewAgentFeedbackApi().DeleteFeedback(id)
}

// ClearAgentFeedback 清空所有反馈
func (a *App) ClearAgentFeedback() error {
	return agent.NewAgentFeedbackApi().ClearFeedback()
}

// GetUserProfile 读取当前用户画像（"Agent 对我的了解"页面预览）
func (a *App) GetUserProfile() string {
	return agent.NewUserProfileApi().GetUserProfile()
}

func (a *App) GetUserProfileUpdatedAt() string {
	return agent.NewUserProfileApi().GetUserProfileUpdatedAt()
}

func (a *App) GetUserProfileSnapshot() *agent.UserProfileSnapshot {
	return agent.NewUserProfileApi().GetUserProfileSnapshot()
}

// GetUserProfileEnabled 获取用户画像是否注入 Agent
func (a *App) GetUserProfileEnabled() bool {
	return agent.NewUserProfileApi().GetUserProfileEnabled()
}

// SetUserProfileEnabled 设置用户画像是否注入 Agent
func (a *App) SetUserProfileEnabled(enabled bool) error {
	return agent.NewUserProfileApi().SetUserProfileEnabled(enabled)
}

// SaveUserProfile 手动覆盖用户画像
func (a *App) SaveUserProfile(content string) error {
	return agent.NewUserProfileApi().SaveUserProfile(content)
}

// RelearnUserProfile 一键重新学习用户画像
func (a *App) RelearnUserProfile() (string, error) {
	return agent.NewUserProfileApi().RelearnUserProfile()
}

// ClearUserProfile 清空用户画像
func (a *App) ClearUserProfile() error {
	return agent.NewUserProfileApi().ClearUserProfile()
}

// GetProfileLearnAiConfigId 获取画像学习模型设置（0=自动模式）
func (a *App) GetProfileLearnAiConfigId() int {
	return agent.NewUserProfileApi().GetProfileLearnAiConfigId()
}

// SetProfileLearnAiConfigId 设置画像学习模型（传 0 恢复自动模式）
func (a *App) SetProfileLearnAiConfigId(aiConfigId int) error {
	return agent.NewUserProfileApi().SetProfileLearnAiConfigId(aiConfigId)
}

// RunRecommendBacktest 执行 AI 推荐效果回测
func (a *App) RunRecommendBacktest(periodDays int) (string, error) {
	return agent.NewRecommendBacktestApi().RunBacktest(periodDays)
}

// ListRecommendBacktest 分页查询回测结果（periodDays<=0 表示不限持有期）
func (a *App) ListRecommendBacktest(page, pageSize, periodDays int) (agent.BacktestPageData, error) {
	return agent.NewRecommendBacktestApi().ListBacktest(page, pageSize, periodDays)
}

// ListRecommendBacktestByPrompt 按提示词过滤分页查询回测结果（periodDays<=0 表示不限持有期）
func (a *App) ListRecommendBacktestByPrompt(page, pageSize int, prompt, promptType string, periodDays int) (agent.BacktestPageData, error) {
	return agent.NewRecommendBacktestApi().ListBacktestByPrompt(page, pageSize, prompt, promptType, periodDays)
}

// GetRecommendBacktestStats 获取回测聚合统计（periodDays<=0 表示混合全部持有期）
func (a *App) GetRecommendBacktestStats(periodDays int) (*agent.BacktestStats, error) {
	return agent.NewRecommendBacktestApi().BacktestStats(periodDays)
}

// GetPromptTemplateBacktestStats 获取按提示词模板聚合的回测统计（不含净值曲线，按评分降序）
func (a *App) GetPromptTemplateBacktestStats(periodDays int) ([]*agent.TemplateStat, error) {
	return agent.NewRecommendBacktestApi().TemplateBacktestStats(periodDays)
}

// GetPromptTemplateBacktestDetail 获取单个提示词模板的回测统计（含净值曲线）
func (a *App) GetPromptTemplateBacktestDetail(templateId, periodDays int) (*agent.TemplateStat, error) {
	return agent.NewRecommendBacktestApi().TemplateBacktestDetail(templateId, periodDays)
}

// BackfillTemplateAttribution 幂等回填历史推荐/回测记录缺失的模板归因（sys_prompt_id / user_prompt_id）
func (a *App) BackfillTemplateAttribution() (agent.BackfillResult, error) {
	return agent.NewRecommendBacktestApi().BackfillTemplateAttribution()
}

// ListRecommendBacktestByTemplate 按提示词模板 ID 过滤分页查询回测结果（periodDays<=0 表示不限持有期）
func (a *App) ListRecommendBacktestByTemplate(page, pageSize, templateId, periodDays int) (agent.BacktestPageData, error) {
	return agent.NewRecommendBacktestApi().ListBacktestByTemplate(page, pageSize, templateId, periodDays)
}

// ListRecommendBacktestBySkill 按技能 ID（目录名）过滤分页查询回测结果（periodDays<=0 表示不限持有期）
func (a *App) ListRecommendBacktestBySkill(page, pageSize int, skillId string, periodDays int) (agent.BacktestPageData, error) {
	return agent.NewRecommendBacktestApi().ListBacktestBySkill(page, pageSize, skillId, periodDays)
}

// CreatePromptBacktestTask 创建并启动提示词模板主动回测任务（异步执行，进度经 promptBacktestProgress 事件推送）
func (a *App) CreatePromptBacktestTask(params agent.PromptBacktestCreateParams) (*models.PromptBacktestTask, error) {
	return agent.NewPromptBacktestApi().CreatePromptBacktestTask(a.ctx, params)
}

// GetPromptBacktestTaskList 获取提示词模板回测任务列表
func (a *App) GetPromptBacktestTaskList() ([]*models.PromptBacktestTask, error) {
	return agent.NewPromptBacktestApi().GetPromptBacktestTaskList()
}

// GetPromptBacktestTaskDetail 获取回测任务详情（任务 + 各模板统计含净值曲线与 Jaccard 稳定性）
func (a *App) GetPromptBacktestTaskDetail(taskId uint) (*agent.PromptBacktestTaskDetail, error) {
	return agent.NewPromptBacktestApi().GetPromptBacktestTaskDetail(taskId)
}

// GetPromptBacktestPicks 获取回测任务选股明细分页（templateId>0 时按模板过滤）
func (a *App) GetPromptBacktestPicks(taskId uint, templateId int, page, pageSize int) (agent.PromptBacktestPickPageData, error) {
	return agent.NewPromptBacktestApi().GetPromptBacktestPicks(taskId, templateId, page, pageSize)
}

// DeletePromptBacktestTask 删除回测任务及其全部选股记录
func (a *App) DeletePromptBacktestTask(taskId uint) error {
	return agent.NewPromptBacktestApi().DeletePromptBacktestTask(taskId)
}

func (a *App) CreateMCPServer(server *models.MCPServer) string {
	err := llmapi.NewMCPServerApi().Create(server)
	if err != nil {
		logger.SugaredLogger.Errorf("创建MCP服务器失败: %v", err)
		return "创建失败: " + err.Error()
	}
	return "创建成功"
}

func (a *App) UpdateMCPServer(server *models.MCPServer) string {
	err := llmapi.NewMCPServerApi().Update(server)
	if err != nil {
		logger.SugaredLogger.Errorf("更新MCP服务器失败: %v", err)
		return "更新失败: " + err.Error()
	}
	return "更新成功"
}

func (a *App) DeleteMCPServer(id uint) string {
	err := llmapi.NewMCPServerApi().Delete(id)
	if err != nil {
		logger.SugaredLogger.Errorf("删除MCP服务器失败: %v", err)
		return "删除失败: " + err.Error()
	}
	return "删除成功"
}

func (a *App) GetMCPServerByID(id uint) *models.MCPServer {
	server, err := llmapi.NewMCPServerApi().GetByID(id)
	if err != nil {
		logger.SugaredLogger.Errorf("获取MCP服务器失败: %v", err)
		return nil
	}
	return server
}

func (a *App) GetMCPServerList(query *models.MCPServerQuery) *models.MCPServerPageResp {
	return llmapi.NewMCPServerApi().List(query)
}

func (a *App) EnableMCPServer(id uint, enable bool) string {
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

func (a *App) TestMCPServer(id uint) string {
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
func (a *App) StartMCPOAuth(id uint) string {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	authURL, err := llmapi.NewMCPServerApi().StartOAuth(ctx, id)
	if err != nil {
		logger.SugaredLogger.Errorf("启动MCP OAuth授权失败: %v", err)
		return "授权启动失败: " + err.Error()
	}

	// 拉起系统浏览器完成腾讯账号登录授权
	if a.ctx != nil {
		runtime.BrowserOpenURL(a.ctx, authURL)
	}
	return "已打开浏览器，请完成授权后回到 go-stock 点击「测试」验证连接"
}

func (a *App) CreateSkill(skill *models.Skill) string {
	err := assistant.NewSkillApi().Create(skill)
	if err != nil {
		logger.SugaredLogger.Errorf("创建技能失败: %v", err)
		return "创建失败: " + err.Error()
	}
	return "创建成功"
}

func (a *App) UpdateSkill(skill *models.Skill) string {
	err := assistant.NewSkillApi().Update(skill)
	if err != nil {
		logger.SugaredLogger.Errorf("更新技能失败: %v", err)
		return "更新失败: " + err.Error()
	}
	return "更新成功"
}

func (a *App) DeleteSkill(id uint) string {
	err := assistant.NewSkillApi().Delete(id)
	if err != nil {
		logger.SugaredLogger.Errorf("删除技能失败: %v", err)
		return "删除失败: " + err.Error()
	}
	return "删除成功"
}

func (a *App) GetSkillByID(id uint) *models.Skill {
	skill, err := assistant.NewSkillApi().GetByID(id)
	if err != nil {
		logger.SugaredLogger.Errorf("获取技能失败: %v", err)
		return nil
	}
	return skill
}

func (a *App) GetSkillList(query *models.SkillQuery) *models.SkillPageResp {
	return assistant.NewSkillApi().List(query)
}

func (a *App) EnableSkill(id uint, enable bool) string {
	err := assistant.NewSkillApi().EnableSkill(id, enable)
	if err != nil {
		logger.SugaredLogger.Errorf("启用/禁用技能失败: %v", err)
		return "操作失败: " + err.Error()
	}
	if enable {
		return "已启用"
	}
	return "已禁用"
}

func (a *App) GetAllSkills() []models.Skill {
	return assistant.NewSkillApi().GetAll()
}

// FilesystemSkillInfo 文件系统技能信息（从 SKILL.md 解析）
type FilesystemSkillInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	DirName     string `json:"dirName"`
	// Disabled 技能处于停用状态（SKILL.md 已重命名为 SKILL.md.disabled）：
	// 不出现在 Agent 可用技能列表中，无法被自动路由或显式选择，仅技能管理页面可见。
	Disabled bool `json:"disabled"`
}

// 文件系统技能的清单文件名。停用机制基于重命名：
// 启用态为 skillMdFileName；停用时重命名为 skillMdDisabledName，
// DeepAgents 技能扫描（glob */SKILL.md）与显式选择加载（读取 SKILL.md）均不会命中停用技能，
// 而 Agent 每次对话重建，因此停用/启用在下一次对话即实时生效。
const (
	skillMdFileName     = "SKILL.md"
	skillMdDisabledName = "SKILL.md.disabled"
)

// skillsDir 返回文件系统技能目录路径（与 agent.RootDir 保持一致）。
//
// 统一走 agent.RootDir：Windows/Linux 即程序所在目录（与旧行为一致，老用户零变化），
// macOS 双击 .app 时为应用支持目录，技能不再随 .app 覆盖安装被清除。
func skillsDir() string {
	return filepath.Join(agent.RootDir(), "skills")
}

// ImportSkillPackage
//
//	@Description: 导入技能包（zip 格式）到本地 skills 目录。用户可从其他网站下载 skill 包后导入。
//	@receiver a
//	@return string 导入结果消息
func (a *App) ImportSkillPackage() string {
	zipPath, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "选择技能包（ZIP）",
		Filters: []runtime.FileFilter{
			{DisplayName: "ZIP 压缩包", Pattern: "*.zip"},
		},
	})
	if err != nil || zipPath == "" {
		return "未选择文件"
	}

	// 读取 zip 文件
	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		return "打开 ZIP 文件失败: " + err.Error()
	}
	defer reader.Close()

	// 验证包含 SKILL.md，并确定技能目录名
	var skillDirName string
	hasSkillMd := false
	for _, f := range reader.File {
		// 防止 zip slip 路径穿越
		if strings.Contains(f.Name, "..") {
			return "压缩包包含非法路径: " + f.Name
		}
		base := filepath.Base(f.Name)
		if base == "SKILL.md" && !f.FileInfo().IsDir() {
			hasSkillMd = true
			// 如果 SKILL.md 在子目录中，用该子目录名作为技能名
			dir := filepath.Dir(f.Name)
			if dir == "." || dir == "" {
				// SKILL.md 在根目录，用 zip 文件名作为技能名
				skillDirName = strings.TrimSuffix(filepath.Base(zipPath), ".zip")
			} else {
				// 取第一级目录名
				skillDirName = strings.SplitN(filepath.ToSlash(dir), "/", 2)[0]
			}
			break
		}
	}
	if !hasSkillMd {
		return "压缩包中未找到 SKILL.md 文件，不是有效的技能包"
	}

	// 清理技能目录名（去除非法字符）
	skillDirName = sanitizeSkillDirName(skillDirName)
	if skillDirName == "" {
		skillDirName = "imported-skill"
	}

	targetDir := filepath.Join(skillsDir(), skillDirName)

	// 如果目录已存在，先删除（覆盖导入）
	if _, err := os.Stat(targetDir); err == nil {
		os.RemoveAll(targetDir)
	}
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return "创建技能目录失败: " + err.Error()
	}

	// 解压所有文件
	const maxFileSize = 10 * 1024 * 1024 // 单文件 10MB 上限
	var totalSize int64
	const maxTotalSize = 100 * 1024 * 1024 // 总计 100MB 上限
	for _, f := range reader.File {
		// zip 顶层目录名与技能目录名一致时剥离前缀，避免嵌套结构包解压后双层嵌套
		name := filepath.ToSlash(f.Name)
		prefix := skillDirName + "/"
		if strings.HasPrefix(name, prefix) {
			name = strings.TrimPrefix(name, prefix)
		}
		if name == "" {
			continue
		}

		if f.FileInfo().IsDir() {
			fullPath := filepath.Join(targetDir, name)
			os.MkdirAll(fullPath, 0o755)
			continue
		}

		// 限制文件大小
		if f.UncompressedSize64 > maxFileSize {
			os.RemoveAll(targetDir)
			return "文件过大（超过10MB）: " + f.Name
		}
		totalSize += int64(f.UncompressedSize64)
		if totalSize > maxTotalSize {
			os.RemoveAll(targetDir)
			return "压缩包总大小超过 100MB 限制"
		}

		rc, err := f.Open()
		if err != nil {
			os.RemoveAll(targetDir)
			return "解压失败: " + err.Error()
		}

		fullPath := filepath.Join(targetDir, name)
		// 确保父目录存在
		os.MkdirAll(filepath.Dir(fullPath), 0o755)

		outFile, err := os.Create(fullPath)
		if err != nil {
			rc.Close()
			os.RemoveAll(targetDir)
			return "创建文件失败: " + err.Error()
		}

		_, err = io.Copy(outFile, rc)
		rc.Close()
		outFile.Close()
		if err != nil {
			os.RemoveAll(targetDir)
			return "写入文件失败: " + err.Error()
		}
	}

	logger.SugaredLogger.Infof("技能包导入成功: %s -> %s", skillDirName, targetDir)
	return "技能 '" + skillDirName + "' 导入成功"
}

// ListFilesystemSkills
//
//	@Description: 列出本地 skills 目录下的所有文件系统技能
//	@receiver a
//	@return []FilesystemSkillInfo
func (a *App) ListFilesystemSkills() []FilesystemSkillInfo {
	dir := skillsDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []FilesystemSkillInfo{}
	}

	var result []FilesystemSkillInfo
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		// 优先读取启用态的 SKILL.md；不存在时读取停用态的 SKILL.md.disabled。
		// 停用的技能仍返回（带 disabled 标志）供技能管理页面展示与重新启用，
		// 前端 Agent 聊天侧（斜杠技能菜单）需按 disabled 过滤。
		var data []byte
		disabled := false
		enabledPath := filepath.Join(dir, entry.Name(), skillMdFileName)
		if _, statErr := os.Stat(enabledPath); statErr == nil {
			data, _ = os.ReadFile(enabledPath)
		} else {
			disabledPath := filepath.Join(dir, entry.Name(), skillMdDisabledName)
			if _, statErr := os.Stat(disabledPath); statErr == nil {
				data, _ = os.ReadFile(disabledPath)
				disabled = true
			} else {
				continue
			}
		}
		if len(data) == 0 {
			continue
		}
		info := parseSkillFrontmatter(string(data))
		info.DirName = entry.Name()
		info.Disabled = disabled
		result = append(result, info)
	}
	return result
}

// DeleteFilesystemSkill
//
//	@Description: 删除本地 skills 目录下的指定技能
//	@receiver a
//	@param dirName 技能目录名
//	@return string
func (a *App) DeleteFilesystemSkill(dirName string) string {
	dirName = sanitizeSkillDirName(dirName)
	if dirName == "" {
		return "无效的技能目录名"
	}
	target := filepath.Join(skillsDir(), dirName)
	if _, err := os.Stat(target); err != nil {
		return "技能目录不存在: " + dirName
	}
	if err := os.RemoveAll(target); err != nil {
		return "删除失败: " + err.Error()
	}
	return "技能 '" + dirName + "' 已删除"
}

// DisableFilesystemSkill
//
//	@Description: 停用文件系统技能（将 SKILL.md 重命名为 SKILL.md.disabled）。
//	停用后技能不再出现在 Agent 可用技能列表（DeepAgents 自动路由、/ 斜杠显式选择均不可见），
//	下次对话即实时生效（Agent 每次对话重建，技能列表每次重新扫描）。
//	@receiver a
//	@param dirName 技能目录名
//	@return string
func (a *App) DisableFilesystemSkill(dirName string) string {
	dirName = sanitizeSkillDirName(dirName)
	if dirName == "" {
		return "无效的技能目录名"
	}
	enabledPath := filepath.Join(skillsDir(), dirName, skillMdFileName)
	if _, err := os.Stat(enabledPath); err != nil {
		return "技能不存在或已处于停用状态: " + dirName
	}
	disabledPath := filepath.Join(skillsDir(), dirName, skillMdDisabledName)
	if _, err := os.Stat(disabledPath); err == nil {
		return "技能已处于停用状态: " + dirName
	}
	if err := os.Rename(enabledPath, disabledPath); err != nil {
		return "停用失败: " + err.Error()
	}
	logger.SugaredLogger.Infof("技能已停用: %s", dirName)
	return "技能 '" + dirName + "' 已停用"
}

// EnableFilesystemSkill
//
//	@Description: 启用文件系统技能（将 SKILL.md.disabled 恢复为 SKILL.md），下次对话即生效。
//	@receiver a
//	@param dirName 技能目录名
//	@return string
func (a *App) EnableFilesystemSkill(dirName string) string {
	dirName = sanitizeSkillDirName(dirName)
	if dirName == "" {
		return "无效的技能目录名"
	}
	disabledPath := filepath.Join(skillsDir(), dirName, skillMdDisabledName)
	if _, err := os.Stat(disabledPath); err != nil {
		return "技能不存在或已处于启用状态: " + dirName
	}
	enabledPath := filepath.Join(skillsDir(), dirName, skillMdFileName)
	if _, err := os.Stat(enabledPath); err == nil {
		return "技能已处于启用状态: " + dirName
	}
	if err := os.Rename(disabledPath, enabledPath); err != nil {
		return "启用失败: " + err.Error()
	}
	logger.SugaredLogger.Infof("技能已启用: %s", dirName)
	return "技能 '" + dirName + "' 已启用"
}

// UpdateFilesystemSkillDescription
//
//	@Description: 单独修改技能描述（仅改写 SKILL.md frontmatter 的 description 字段，
//	其余 frontmatter 字段与正文逐字节保持不变）。停用技能直接改写其 SKILL.md.disabled。
//	描述是 Agent 自动路由技能的核心依据，修改后下次对话即生效。
//	@receiver a
//	@param dirName 技能目录名
//	@param description 新描述
//	@return string
func (a *App) UpdateFilesystemSkillDescription(dirName, description string) string {
	dirName = sanitizeSkillDirName(dirName)
	if dirName == "" {
		return "无效的技能目录名"
	}
	dir := skillsDir()
	filePath := filepath.Join(dir, dirName, skillMdFileName)
	if _, err := os.Stat(filePath); err != nil {
		filePath = filepath.Join(dir, dirName, skillMdDisabledName)
		if _, err := os.Stat(filePath); err != nil {
			return "技能不存在: " + dirName
		}
	}
	data, err := os.ReadFile(filePath)
	if err != nil {
		return "读取技能文件失败: " + err.Error()
	}
	updated, err := replaceFrontmatterDescription(string(data), description, dirName)
	if err != nil {
		return "修改失败: " + err.Error()
	}
	if err := os.WriteFile(filePath, []byte(updated), 0644); err != nil {
		return "写入技能文件失败: " + err.Error()
	}
	logger.SugaredLogger.Infof("技能描述已更新: %s", dirName)
	return "描述已更新"
}

// replaceFrontmatterDescription 替换 SKILL.md frontmatter 中的 description 字段。
// 采用行级处理而非 YAML 反序列化回写，保证 frontmatter 其他字段与文件正文的格式完全不被改动。
// 支持：单行值（含引号包裹）、块标量（| / |- / > / >- 及其后续缩进行）；无 frontmatter 时补建。
func replaceFrontmatterDescription(content, description, fallbackName string) (string, error) {
	newDescLine := "description: " + yamlDoubleQuote(description)

	// 统一按 \n 处理；原文件为 CRLF 时最终恢复，避免整文件换行符被改动
	usedCRLF := strings.Contains(content, "\r\n")
	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")

	// 无 frontmatter（首行不是 ---）：补建，name 取目录名
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		out := "---\nname: " + fallbackName + "\n" + newDescLine + "\n---\n\n" + normalized
		if usedCRLF {
			out = strings.ReplaceAll(out, "\n", "\r\n")
		}
		return out, nil
	}

	// 定位闭合 ---；未闭合视为无 frontmatter
	endIdx := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			endIdx = i
			break
		}
	}
	if endIdx == -1 {
		return "", errors.New("SKILL.md frontmatter 未闭合（缺少结束 ---）")
	}

	// 在 frontmatter 内定位 description 行（顶层键，无缩进）
	descIdx := -1
	for i := 1; i < endIdx; i++ {
		if strings.HasPrefix(lines[i], "description:") {
			descIdx = i
			break
		}
	}

	if descIdx >= 0 {
		// 块标量值（| / |- / > / >- 等）：连同后续缩进行一并移除
		indicator := strings.TrimSpace(strings.TrimPrefix(lines[descIdx], "description:"))
		if indicator == "|" || indicator == "|-" || indicator == "|+" ||
			indicator == ">" || indicator == ">-" || indicator == ">+" {
			last := descIdx
			for i := descIdx + 1; i < endIdx; i++ {
				if lines[i] == "" || strings.HasPrefix(lines[i], " ") || strings.HasPrefix(lines[i], "\t") {
					last = i
				} else {
					break
				}
			}
			lines = append(lines[:descIdx], append([]string{newDescLine}, lines[last+1:]...)...)
		} else {
			lines[descIdx] = newDescLine
		}
	} else {
		// 无 description 字段：插入到 name 行之后，否则插到 frontmatter 首行
		insertAt := 1
		for i := 1; i < endIdx; i++ {
			if strings.HasPrefix(lines[i], "name:") {
				insertAt = i + 1
				break
			}
		}
		lines = append(lines[:insertAt], append([]string{newDescLine}, lines[insertAt:]...)...)
	}

	out := strings.Join(lines, "\n")
	if usedCRLF {
		out = strings.ReplaceAll(out, "\n", "\r\n")
	}
	return out, nil
}

// yamlDoubleQuote 将字符串编码为 YAML 双引号标量（转义反斜杠、双引号与控制字符），
// 使描述中任意字符（含冒号、# 号、换行）都无需担心破坏 frontmatter 结构。
func yamlDoubleQuote(s string) string {
	return "\"" + strings.NewReplacer(
		`\`, `\\`,
		`"`, `\"`,
		"\n", `\n`,
		"\r", `\r`,
		"\t", `\t`,
	).Replace(s) + "\""
}

// SkillFileInfo 技能目录中的文件信息
type SkillFileInfo struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	IsDir   bool   `json:"isDir"`
	Size    int64  `json:"size"`
	ModTime string `json:"modTime"`
}

// ListSkillFiles
//
//	@Description: 递归列出指定技能目录下的所有文件
//	@receiver a
//	@param dirName 技能目录名
//	@return []SkillFileInfo
func (a *App) ListSkillFiles(dirName string) []SkillFileInfo {
	dirName = sanitizeSkillDirName(dirName)
	if dirName == "" {
		return []SkillFileInfo{}
	}
	skillPath := filepath.Join(skillsDir(), dirName)
	if _, err := os.Stat(skillPath); err != nil {
		return []SkillFileInfo{}
	}

	var result []SkillFileInfo
	relBase := filepath.Join(skillsDir(), dirName)
	_ = filepath.Walk(skillPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		relPath, _ := filepath.Rel(relBase, path)
		relPath = filepath.ToSlash(relPath)
		if relPath == "." {
			return nil
		}
		result = append(result, SkillFileInfo{
			Name:    info.Name(),
			Path:    relPath,
			IsDir:   info.IsDir(),
			Size:    info.Size(),
			ModTime: info.ModTime().Format("2006-01-02 15:04:05"),
		})
		return nil
	})
	return result
}

// ReadSkillFile
//
//	@Description: 读取技能目录中指定文件的内容
//	@receiver a
//	@param dirName 技能目录名
//	@param filePath 文件相对路径
//	@return string 文件内容（读取失败返回空字符串）
func (a *App) ReadSkillFile(dirName, filePath string) string {
	dirName = sanitizeSkillDirName(dirName)
	if dirName == "" {
		return ""
	}
	filePath = strings.ReplaceAll(filePath, "..", "")
	filePath = strings.ReplaceAll(filePath, "\\", "/")
	fullPath := filepath.Join(skillsDir(), dirName, filePath)
	fullPath = filepath.Clean(fullPath)
	// 校验路径仍在技能目录内
	skillBase := filepath.Join(skillsDir(), dirName)
	if !strings.HasPrefix(fullPath, skillBase+string(filepath.Separator)) && fullPath != skillBase {
		return ""
	}
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return ""
	}
	return string(data)
}

// WriteSkillFile
//
//	@Description: 写入技能目录中指定文件的内容
//	@receiver a
//	@param dirName 技能目录名
//	@param filePath 文件相对路径
//	@param content 文件内容
//	@return string 操作结果
func (a *App) WriteSkillFile(dirName, filePath, content string) string {
	dirName = sanitizeSkillDirName(dirName)
	if dirName == "" {
		return "无效的技能目录名"
	}
	filePath = strings.ReplaceAll(filePath, "..", "")
	filePath = strings.ReplaceAll(filePath, "\\", "/")
	fullPath := filepath.Join(skillsDir(), dirName, filePath)
	fullPath = filepath.Clean(fullPath)
	// 校验路径仍在技能目录内
	skillBase := filepath.Join(skillsDir(), dirName)
	if !strings.HasPrefix(fullPath, skillBase+string(filepath.Separator)) && fullPath != skillBase {
		return "非法文件路径"
	}
	// 确保父目录存在
	os.MkdirAll(filepath.Dir(fullPath), 0o755)
	if err := os.WriteFile(fullPath, []byte(content), 0o644); err != nil {
		return "写入失败: " + err.Error()
	}
	return "保存成功"
}

// DeleteSkillFile
//
//	@Description: 删除技能目录中指定文件
//	@receiver a
//	@param dirName 技能目录名
//	@param filePath 文件相对路径
//	@return string 操作结果
func (a *App) DeleteSkillFile(dirName, filePath string) string {
	dirName = sanitizeSkillDirName(dirName)
	if dirName == "" {
		return "无效的技能目录名"
	}
	filePath = strings.ReplaceAll(filePath, "..", "")
	filePath = strings.ReplaceAll(filePath, "\\", "/")
	fullPath := filepath.Join(skillsDir(), dirName, filePath)
	fullPath = filepath.Clean(fullPath)
	skillBase := filepath.Join(skillsDir(), dirName)
	if !strings.HasPrefix(fullPath, skillBase+string(filepath.Separator)) && fullPath != skillBase {
		return "非法文件路径"
	}
	if err := os.RemoveAll(fullPath); err != nil {
		return "删除失败: " + err.Error()
	}
	return "删除成功"
}

// PackSkillToBase64
//
//	@Description: 将本地 skills 目录下的指定技能打包为 zip 并 base64 编码，用于分享到技能广场。
//	@receiver a
//	@param dirName 技能目录名
//	@return map[string]any {code, msg, data:{dirName, name, description, content, fileCount, packageSize}}
func (a *App) PackSkillToBase64(dirName string) map[string]any {
	result := map[string]any{"code": -1, "msg": "", "data": nil}
	dirName = sanitizeSkillDirName(dirName)
	if dirName == "" {
		result["msg"] = "无效的技能目录名"
		return result
	}
	skillPath := filepath.Join(skillsDir(), dirName)
	if _, err := os.Stat(skillPath); err != nil {
		result["msg"] = "技能目录不存在: " + dirName
		return result
	}
	skillMdPath := filepath.Join(skillPath, "SKILL.md")
	if _, err := os.Stat(skillMdPath); err != nil {
		result["msg"] = "技能目录中缺少 SKILL.md，不是有效的技能"
		return result
	}

	// 收集技能目录下所有文件（zip 内使用 / 分隔的相对路径，顶层为技能目录名，便于对方导入）
	type fileItem struct {
		relPath string
		absPath string
	}
	var files []fileItem
	var totalSize int64
	err := filepath.Walk(skillPath, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		totalSize += info.Size()
		rel, _ := filepath.Rel(skillPath, path)
		files = append(files, fileItem{relPath: filepath.ToSlash(rel), absPath: path})
		return nil
	})
	if err != nil {
		result["msg"] = "遍历技能目录失败: " + err.Error()
		return result
	}
	const maxShareTotal = 2 * 1024 * 1024 // 与服务端技能包 2MB 限制保持一致
	if totalSize > maxShareTotal {
		result["msg"] = fmt.Sprintf("技能总大小 %.1fMB 超过分享上限 2MB", float64(totalSize)/1024/1024)
		return result
	}

	// 内存打包 zip
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range files {
		header := &zip.FileHeader{Name: dirName + "/" + f.relPath, Method: zip.Deflate}
		w, err := zw.CreateHeader(header)
		if err != nil {
			result["msg"] = "打包失败: " + err.Error()
			return result
		}
		src, err := os.Open(f.absPath)
		if err != nil {
			result["msg"] = "读取文件失败: " + err.Error()
			return result
		}
		_, err = io.Copy(w, src)
		src.Close()
		if err != nil {
			result["msg"] = "写入压缩包失败: " + err.Error()
			return result
		}
	}
	if err := zw.Close(); err != nil {
		result["msg"] = "完成压缩包失败: " + err.Error()
		return result
	}

	// 解析 SKILL.md 元数据，供前端预填分享表单
	info := FilesystemSkillInfo{DirName: dirName}
	if data, err := os.ReadFile(skillMdPath); err == nil {
		info = parseSkillFrontmatter(string(data))
		info.DirName = dirName
	}

	result["code"] = 0
	result["msg"] = "打包成功"
	result["data"] = map[string]any{
		"dirName":     dirName,
		"name":        info.Name,
		"description": info.Description,
		"content":     base64.StdEncoding.EncodeToString(buf.Bytes()),
		"fileCount":   len(files),
		"packageSize": int64(buf.Len()),
	}
	return result
}

// ImportSkillFromBase64
//
//	@Description: 从技能广场下载的 base64 技能包导入本地 skills 目录（内存 zip 解压，校验规则与导入 zip 文件一致）。
//	@receiver a
//	@param contentBase64 技能包 zip 的 base64 内容
//	@return string 导入结果消息
func (a *App) ImportSkillFromBase64(contentBase64 string) string {
	raw, err := base64.StdEncoding.DecodeString(contentBase64)
	if err != nil {
		return "技能包解码失败: " + err.Error()
	}
	if len(raw) == 0 {
		return "技能包内容为空"
	}

	reader, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return "技能包不是有效的 ZIP 文件: " + err.Error()
	}

	// 验证包含 SKILL.md，并确定技能目录名（与 ImportSkillPackage 规则一致）
	var skillDirName string
	hasSkillMd := false
	for _, f := range reader.File {
		if strings.Contains(f.Name, "..") {
			return "压缩包包含非法路径: " + f.Name
		}
		base := filepath.Base(f.Name)
		if base == "SKILL.md" && !f.FileInfo().IsDir() {
			hasSkillMd = true
			dir := filepath.Dir(f.Name)
			if dir == "." || dir == "" {
				skillDirName = "imported-skill"
			} else {
				skillDirName = strings.SplitN(filepath.ToSlash(dir), "/", 2)[0]
			}
			break
		}
	}
	if !hasSkillMd {
		return "技能包中未找到 SKILL.md 文件，不是有效的技能包"
	}

	skillDirName = sanitizeSkillDirName(skillDirName)
	if skillDirName == "" {
		skillDirName = "imported-skill"
	}

	targetDir := filepath.Join(skillsDir(), skillDirName)
	if _, err := os.Stat(targetDir); err == nil {
		os.RemoveAll(targetDir)
	}
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return "创建技能目录失败: " + err.Error()
	}

	const maxFileSize = 10 * 1024 * 1024
	var totalSize int64
	const maxTotalSize = 100 * 1024 * 1024
	for _, f := range reader.File {
		// zip 顶层目录名与技能目录名一致时剥离前缀，避免解压后双层嵌套
		name := filepath.ToSlash(f.Name)
		prefix := skillDirName + "/"
		if strings.HasPrefix(name, prefix) {
			name = strings.TrimPrefix(name, prefix)
		}
		if name == "" {
			continue
		}

		if f.FileInfo().IsDir() {
			fullPath := filepath.Join(targetDir, name)
			os.MkdirAll(fullPath, 0o755)
			continue
		}

		if f.UncompressedSize64 > maxFileSize {
			os.RemoveAll(targetDir)
			return "文件过大（超过10MB）: " + f.Name
		}
		totalSize += int64(f.UncompressedSize64)
		if totalSize > maxTotalSize {
			os.RemoveAll(targetDir)
			return "压缩包总大小超过 100MB 限制"
		}

		rc, err := f.Open()
		if err != nil {
			os.RemoveAll(targetDir)
			return "解压失败: " + err.Error()
		}

		fullPath := filepath.Join(targetDir, name)
		os.MkdirAll(filepath.Dir(fullPath), 0o755)

		outFile, err := os.Create(fullPath)
		if err != nil {
			rc.Close()
			os.RemoveAll(targetDir)
			return "创建文件失败: " + err.Error()
		}

		// 限制实际解压字节数（zip 头声明大小可被伪造，不能仅信任 UncompressedSize64）
		written, err := io.Copy(outFile, io.LimitReader(rc, maxFileSize+1))
		rc.Close()
		outFile.Close()
		if err != nil {
			os.RemoveAll(targetDir)
			return "写入文件失败: " + err.Error()
		}
		if written > maxFileSize {
			os.RemoveAll(targetDir)
			return "文件过大（超过10MB）: " + f.Name
		}
	}

	logger.SugaredLogger.Infof("技能广场技能导入成功: %s -> %s", skillDirName, targetDir)
	return "技能 '" + skillDirName + "' 导入成功"
}

// parseSkillFrontmatter 从 SKILL.md 内容中解析 frontmatter 元数据
func parseSkillFrontmatter(content string) FilesystemSkillInfo {
	info := FilesystemSkillInfo{}
	const delimiter = "---"
	content = strings.TrimSpace(content)
	if !strings.HasPrefix(content, delimiter) {
		return info
	}
	rest := content[len(delimiter):]
	endIdx := strings.Index(rest, "\n"+delimiter)
	if endIdx == -1 {
		return info
	}
	frontmatter := strings.TrimSpace(rest[:endIdx])

	// 解析 YAML frontmatter
	var fm struct {
		Name        string `yaml:"name"`
		Description string `yaml:"description"`
	}
	if err := yaml.Unmarshal([]byte(frontmatter), &fm); err == nil {
		info.Name = fm.Name
		info.Description = fm.Description
	}
	return info
}

// buildSkillContext 读取多个文件系统技能（逗号分隔目录名，支持多选），
// 合并构建系统提示词与用户消息激活块。单个技能读取失败时记录警告并跳过，不影响其他技能加载。
//
// 激活设计（提高技能实际生效成功率，尤其 DeepAgents 模式）：
//   - 系统提示词返回值：技能全文 + 激活纪律（强制主 Agent 应用方法论并在委派时传播技能要求）
//   - 问题块返回值：随用户消息提交。用户消息是唯一能经 task 委派描述传播到子 Agent 的通道
//     （子 Agent 不继承系统提示词），激活要求必须随问题文本下发才能触达子 Agent。
func buildSkillContext(dirNames string) (sysPrompt string, questionBlock string) {
	var sb strings.Builder
	var skillNames []string
	loaded := 0
	for _, name := range strings.Split(dirNames, ",") {
		name = sanitizeSkillDirName(name)
		if name == "" {
			continue
		}
		section, skillName, ok := buildSingleSkillSection(name)
		if !ok {
			logger.SugaredLogger.Warnf("技能 %s 加载失败（SKILL.md 读取失败或为空），已跳过", name)
			continue
		}
		if loaded == 0 {
			sb.WriteString("## 你具备以下专业技能：\n")
		}
		sb.WriteString(section)
		if skillName == "" {
			skillName = name
		}
		skillNames = append(skillNames, skillName)
		loaded++
	}
	if loaded == 0 {
		return "", ""
	}
	sb.WriteString(buildSkillDiscipline(skillNames))
	return sb.String(), buildSkillQuestionBlock(skillNames)
}

// buildSkillDiscipline 生成注入系统提示词的技能激活纪律。
// 技能全文注入系统提示词只代表主 Agent"具备"该知识，模型仍可能用通用泛泛分析替代；
// 纪律将"应用方法论"与"委派传播"变为强制要求。措辞对 Agent 模式自适应：
// 委派条款仅在环境提供 task 委派能力（DeepAgents）时被模型采用，React/PlanExecute 无 task 工具时自动忽略。
func buildSkillDiscipline(skillNames []string) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("\n## 技能激活纪律（用户显式选择，必须遵守）\n用户在本次会话中显式选择了技能：%s。技能内容不是参考资料，而是本次分析的强制执行标准：\n\n", strings.Join(skillNames, "、")))
	sb.WriteString("1. 【立即应用】从第一条分析开始就必须使用上述技能的方法论、术语体系和输出框架，禁止用通用泛泛分析替代。\n")
	sb.WriteString("2. 【委派传播】若你具备 task 委派能力（DeepAgents 模式），委派任何子任务时，description 必须原样包含所需技能名称，并明确要求子 Agent 先调用 skill 工具加载该技能、严格按其方法论执行。禁止委派不带技能要求的分析任务。\n")
	sb.WriteString("3. 【输出自查】最终输出前自查：结论是否呈现技能方法论的特征步骤（该技能定义的分析框架、清单、评级体系等）。若未体现，必须重新按技能流程执行后再输出。\n")
	return sb.String()
}

// buildSkillQuestionBlock 生成注入用户消息（问题文本前）的技能激活块。
// 用户消息会随 task 委派描述被主 Agent 提炼传播给子 Agent，是触达子 Agent 的关键通道；
// 块中技能名称必须与 skill 工具 <name> 参数一致（均取自 SKILL.md frontmatter name）。
func buildSkillQuestionBlock(skillNames []string) string {
	var sb strings.Builder
	sb.WriteString("<selected_skills>\n")
	sb.WriteString("用户已显式选择以下技能，本次分析必须使用（不是可选参考）：\n")
	for i, name := range skillNames {
		sb.WriteString(fmt.Sprintf("%d. %s\n", i+1, name))
	}
	sb.WriteString("\n执行纪律：\n")
	sb.WriteString("- 全程严格遵循技能的方法论与输出格式，最终结论必须体现技能的分析框架\n")
	sb.WriteString("- 若委派子任务（task 工具可用时），任务描述必须原样包含技能名称，并要求子 Agent 先调用 skill 工具加载该技能后再执行\n")
	sb.WriteString("</selected_skills>\n\n")
	return sb.String()
}

// buildSingleSkillSection 读取单个技能的 SKILL.md，剥离 frontmatter 后返回该技能的提示词片段与 frontmatter 名称。
// 与技能管理页面（ListFilesystemSkills）数据源一致，确保 / 斜杠指令选择的就是用户在技能管理中看到的技能。
// 名称用于激活纪律与 skill 工具参数匹配（skill 工具按 frontmatter name 精确匹配）。
func buildSingleSkillSection(dirName string) (section string, skillName string, ok bool) {
	skillMdPath := filepath.Join(skillsDir(), dirName, "SKILL.md")
	data, err := os.ReadFile(skillMdPath)
	if err != nil {
		return "", "", false
	}
	content := strings.TrimSpace(string(data))
	if content == "" {
		return "", "", false
	}
	info := parseSkillFrontmatter(content)
	// 剥离 frontmatter（--- ... ---），取正文指令
	const delimiter = "---"
	if strings.HasPrefix(content, delimiter) {
		rest := content[len(delimiter):]
		endIdx := strings.Index(rest, "\n"+delimiter)
		if endIdx != -1 {
			body := strings.TrimSpace(rest[endIdx+len(delimiter)+2:])
			var sb strings.Builder
			if info.Name != "" {
				sb.WriteString(fmt.Sprintf("\n### %s\n", info.Name))
			}
			if info.Description != "" {
				sb.WriteString(info.Description + "\n")
			}
			if body != "" {
				sb.WriteString(body + "\n")
			}
			return sb.String(), info.Name, true
		}
	}
	// 无 frontmatter 时直接返回内容
	return content, info.Name, true
}

// sanitizeSkillDirName 清理技能目录名，只保留安全字符
func sanitizeSkillDirName(name string) string {
	name = strings.TrimSpace(name)
	name = strings.ReplaceAll(name, "..", "")
	name = strings.ReplaceAll(name, "/", "")
	name = strings.ReplaceAll(name, "\\", "")
	name = strings.ReplaceAll(name, ":", "")
	name = strings.ReplaceAll(name, ";", "")
	name = strings.ReplaceAll(name, "|", "")
	name = strings.ReplaceAll(name, "?", "")
	name = strings.ReplaceAll(name, "*", "")
	name = strings.ReplaceAll(name, "\"", "")
	name = strings.ReplaceAll(name, "<", "")
	name = strings.ReplaceAll(name, ">", "")
	return strings.TrimSpace(name)
}

func (a *App) GetMCPToolsByServerID(serverID uint) []models.MCPServerTool {
	return llmapi.NewMCPServerApi().GetToolsByServerID(serverID)
}

func (a *App) GetAllMCPTools() []models.MCPServerTool {
	return llmapi.NewMCPServerApi().GetAllTools()
}
