package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/duke-git/lancet/v2/convertor"
	"github.com/duke-git/lancet/v2/strutil"
	"github.com/inconshreveable/go-update"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"go-stock/backend/agent"
	"go-stock/backend/data"
	emapi "go-stock/backend/data/eastmoney"
	fundapi "go-stock/backend/data/fund"
	httpclient "go-stock/backend/data/httpclient"
	llmapi "go-stock/backend/data/llm"
	newsapi "go-stock/backend/data/news"
	"go-stock/backend/data/sponsor"
	stockapi "go-stock/backend/data/stock"
	toolkit "go-stock/backend/data/toolkit"
	"go-stock/backend/db"
	"go-stock/backend/logger"
	"go-stock/backend/machineid"
	"go-stock/backend/models"
	"go-stock/backend/util"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

// SystemService 系统域：应用生命周期、配置、版本与自动更新、赞助/VIP、文件与导出等系统级能力。
//
// 拆分自 app.go：方法体逐字保留，仅把接收者 a 换成 s、把 s.app.X 换成 s.app.X，
// 通过 App 嵌入对外暴露同一套方法名，Wails 绑定与前端调用路径不变。
type SystemService struct {
	app *App
}

// setSponsorInfo 在局部 map 上完成 JSON 解析后整体替换引用，
// 避免向共享 map 写入 key 时与并发读发生竞态。
func (s *SystemService) setSponsorInfo(raw []byte) error {
	info := make(map[string]any)
	if err := json.Unmarshal(raw, &info); err != nil {
		return err
	}
	s.app.sponsorMu.Lock()
	s.app.SponsorInfo = info
	s.app.sponsorMu.Unlock()
	return nil
}

// getSponsorInfoCopy 返回 SponsorInfo 的浅拷贝快照。
// Wails 对返回值的序列化发生在锁之外的 goroutine，必须返回拷贝而非引用。
func (s *SystemService) getSponsorInfoCopy() map[string]any {
	s.app.sponsorMu.RLock()
	defer s.app.sponsorMu.RUnlock()
	if s.app.SponsorInfo == nil {
		return map[string]any{}
	}
	info := make(map[string]any, len(s.app.SponsorInfo))
	for k, v := range s.app.SponsorInfo {
		info[k] = v
	}
	return info
}

func (s *SystemService) GetSponsorInfo() map[string]any {
	return s.app.getSponsorInfoCopy()
}

// GetEffectiveSponsorVip 从本地配置解密赞助信息并判断当前是否在 VIP 有效期内
// （与 sponsor.EffectiveSponsorVipStatus 一致）。
// 返回值同时带上未生效原因与赞助码中的时间，使「关于页显示 VIP2，功能却提示权限不足」这类
// 展示与门控不一致的问题可以直接在界面上看到原因。
func (s *SystemService) GetEffectiveSponsorVip() map[string]any {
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

func (s *SystemService) GetMachineId() string {
	return machineid.GetMachineId()
}

func (s *SystemService) CheckDeviceBinding(token string, apiBase string) map[string]any {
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

func (s *SystemService) QuitApp() {
	if s.app.ctx != nil {
		if s.app.cron != nil {
			s.app.cron.Stop()
		}
		runtime.Quit(s.app.ctx)
	}
}

func (s *SystemService) CheckSponsorCode(sponsorCode string) map[string]any {
	// 免费版：不校验赞助码，也不写库（避免把用户随手填的内容当权益来源）。
	if FreeEdition {
		return map[string]any{"code": 1, "msg": "本版本为免费版，已开放全部功能，无需填写赞助码"}
	}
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
		if errors.Is(err, sponsor.ErrSponsorCodeV1Banned) {
			return map[string]any{
				"code": 0,
				"msg":  err.Error() + "!",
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

func (s *SystemService) CheckUpdate(flag int) {
	// 手动检查（flag==1）时向前端持续反馈进度。
	// GitHub API 与代理测速在国内网络下可能耗时数十秒，若中间状态不推送，
	// 界面从点击到出结果之间会完全没有响应。
	manualCheck := flag == 1 && s.app.ctx != nil
	emitStatus := func(phase, message string) {
		if !manualCheck {
			return
		}
		runtime.EventsEmit(s.app.ctx, "updateCheckStatus", map[string]any{"phase": phase, "message": message})
	}
	emitFailed := func(stage, message string) {
		if !manualCheck {
			return
		}
		runtime.EventsEmit(s.app.ctx, "updateCheckFailed", map[string]any{
			"stage":       stage,
			"message":     message,
			"releasesUrl": "https://github.com/ArvinLovegood/go-stock/releases",
		})
	}
	emitDone := func(hasUpdate bool) {
		if !manualCheck {
			return
		}
		runtime.EventsEmit(s.app.ctx, "updateCheckDone", map[string]any{"hasUpdate": hasUpdate})
	}

	emitStatus("connecting", "正在连接更新服务器...")

	sponsorCode := strutil.Trim(s.app.GetConfig().SponsorCode)
	if sponsorCode != "" {
		raw, err := sponsor.DecodeSponsorCode(sponsorCode, BuildKey)
		if err != nil {
			logger.SugaredLogger.Errorf("赞助码校验失败: %s", err.Error())
			emitFailed("sponsor", "赞助码校验失败，无法检查更新。")
			return
		}
		if err = s.app.setSponsorInfo(raw); err != nil {
			logger.SugaredLogger.Error(err.Error())
			emitFailed("sponsor", "赞助码校验失败，无法检查更新。")
			return
		}
	}

	// 定制版本 / 二次开发私有构建（见 build_flags_extra.go 的 DisableAutoUpdate）：
	// 不检查新版本、不启用自动更新（启动检查/定时检查/手动检查均在此拦截），
	// 仅保留赞助码解密与 VIP 等级判定（VIP2 及以上仍同步资讯）
	if CustomBuild || DisableAutoUpdate {
		if _, vipLevel, ok := s.app.isVip(sponsorCode, "", &models.GitHubReleaseVersion{}); ok {
			level, _ := convertor.ToInt(vipLevel)
			s.app.VipLevel = level
			if level >= 2 {
				go s.app.syncNews()
			}
		}
		emitDone(false)
		return
	}

	updateChannel := s.app.GetConfig().UpdateChannel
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

	if _, vipLevel, ok := s.app.isVip(sponsorCode, "", releaseVersion); ok {
		level, _ := convertor.ToInt(vipLevel)
		s.app.VipLevel = level
		if level >= 2 {
			go s.app.syncNews()
		}
	}

	if releaseVersion.TagName != Version {
		emitStatus("preparing", "发现新版本 "+releaseVersion.TagName+"，正在准备更新...")

		// tag/commit 元数据仅用于构建更新说明文案，与代理测速互不依赖，
		// 并行拉取可省去两次串行 API 往返（GitHub 慢链路下效果明显）
		var tagInfo *models.Tag
		var commitInfo *models.Commit
		metaDone := make(chan struct{})
		go func() {
			defer close(metaDone)
			tag := &models.Tag{}
			tagResp, tagErr := apiClient.R().
				SetHeaders(githubApiHeaders).
				SetResult(tag).
				Get("https://api.github.com/repos/ArvinLovegood/go-stock/git/ref/tags/" + releaseVersion.TagName)
			if tagErr != nil || tagResp.StatusCode() != 200 || tag.Object.Url == "" {
				return
			}
			tagInfo = tag
			commit := &models.Commit{}
			commitResp, commitErr := apiClient.R().
				SetHeaders(githubApiHeaders).
				SetResult(commit).
				Get(tag.Object.Url)
			if commitErr == nil && commitResp.StatusCode() == 200 {
				commitInfo = commit
			}
		}()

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
			go runtime.EventsEmit(s.app.ctx, "updateDownloadFailed", map[string]any{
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
		downloadUrl, _, _ = s.app.isVip(sponsorCode, downloadUrl, releaseVersion)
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
			ranked = httpclient.RankProxies(s.app.ctx, originalDownloadUrl, 4)
			if len(ranked) > 0 {
				bestProxy, proxySpeed = ranked[0].Proxy, ranked[0].Speed
			}
		}

		// 代理测速期间 tag/commit 元数据已在后台拉取，这里汇合后再构建更新说明
		<-metaDone
		if tagInfo != nil {
			releaseVersion.Tag = *tagInfo
		}
		if commitInfo != nil {
			releaseVersion.Commit = *commitInfo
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
		go runtime.EventsEmit(s.app.ctx, "updateDownloadStart", map[string]any{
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
			go runtime.EventsEmit(s.app.ctx, "updateDownloadFailed", map[string]any{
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
		if err := s.app.downloadUpdateAdaptive(sources, tmpPath, totalSize, downloadID); err == nil {
			downloadSuccess = true
		} else {
			logger.SugaredLogger.Warnf("adaptive download failed: %s, trying sources one by one", err.Error())
			_ = os.Remove(tmpPath)
			go runtime.EventsEmit(s.app.ctx, "downloadProgress", map[string]any{
				"downloadId": downloadID,
				"status":     "retrying",
			})
		}
		if !downloadSuccess {
			for i, src := range sources {
				err := s.app.downloadUpdate(src.url, tmpPath, totalSize, downloadID, src.proxy)
				if err != nil {
					logger.SugaredLogger.Warnf("download from %s error: %s, trying next...", src.url, err.Error())
					go runtime.EventsEmit(s.app.ctx, "downloadProgress", map[string]any{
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
			go runtime.EventsEmit(s.app.ctx, "updateDownloadFailed", map[string]any{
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

		go runtime.EventsEmit(s.app.ctx, "updateDownloadComplete", map[string]any{
			"downloadId": downloadID,
			"version":    releaseVersion.TagName,
		})

		// macOS：解压 .app bundle 并整体替换（见 update_helper_darwin.go），
		// 成功后下次打开应用即为新版本，不强制重启
		if IsMacOS() {
			if err := ApplyMacUpdate(tmpPath); err != nil {
				logger.SugaredLogger.Error("macOS 更新失败: ", err.Error())
				go runtime.EventsEmit(s.app.ctx, "updateDownloadFailed", map[string]any{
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
			go runtime.EventsEmit(s.app.ctx, "updateApplied", map[string]any{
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
				go runtime.EventsEmit(s.app.ctx, "updateDownloadFailed", map[string]any{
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
			go runtime.EventsEmit(s.app.ctx, "newsPush", map[string]any{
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
				go runtime.EventsEmit(s.app.ctx, "updateNeedAdmin", map[string]any{
					"version": releaseVersion.TagName,
					"message": commitMessage,
				})
			} else {
				go runtime.EventsEmit(s.app.ctx, "updateVersion", releaseVersion)
			}
			return
		} else {
			// 更新已替换到磁盘，重启后生效；由前端弹出「是否立即重启」提示
			go runtime.EventsEmit(s.app.ctx, "updateApplied", map[string]any{
				"version": releaseVersion.TagName,
				"message": "版本更新完成，重启应用后即可使用新版本。",
			})
		}
	} else {
		emitDone(false)
		if flag == 1 {
			go runtime.EventsEmit(s.app.ctx, "newsPush", map[string]any{
				"time":    "当前版本：" + Version,
				"isRed":   true,
				"source":  "go-stock",
				"content": "当前版本无更新",
			})
		}

	}

}

// downloadUpdateAdaptive 自适应下载：
// 阶段 1 用测速最快的源单流下载——实测多数镜像单流即可跑满带宽（~5MB/s），
// 多连接只会瓜分镜像的单 IP 限速额度，反而更慢；
// 阶段 2 当 15 秒平均速度过低（源被限速）时，取消单流并切换多源分片并行下载
// （各源带宽可叠加），分片内部会自动剔除实测偏慢的源。
func (s *SystemService) downloadUpdateAdaptive(sources []downloadSource, tmpPath string, totalSize int64, downloadID string) error {
	if len(sources) == 0 {
		return fmt.Errorf("无可用下载源")
	}

	// 阶段 1：最快源单流下载 + 限速看门狗
	ctx, cancel := context.WithCancel(s.app.ctx)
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
				go runtime.EventsEmit(s.app.ctx, "downloadProgress", map[string]any{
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
	return s.app.downloadUpdateChunked(chunkSources, tmpPath, totalSize, downloadID)
}

// downloadUpdate 包装 toolkit.DownloadWithProgress，通过 Wails 事件发射下载进度。
func (s *SystemService) downloadUpdate(url string, tmpPath string, totalSize int64, downloadID string, proxy string) error {
	return toolkit.DownloadWithProgress(s.app.ctx, url, tmpPath, totalSize,
		func(downloaded, total int64, percentage, currentSpeed, avgSpeed float64) {
			go runtime.EventsEmit(s.app.ctx, "downloadProgress", map[string]any{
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
func (s *SystemService) downloadUpdateChunked(sources []toolkit.DownloadSource, tmpPath string, totalSize int64, downloadID string) error {
	return toolkit.DownloadChunked(s.app.ctx, sources, tmpPath, totalSize,
		func(downloaded, total int64, percentage, currentSpeed, avgSpeed float64) {
			go runtime.EventsEmit(s.app.ctx, "downloadProgress", map[string]any{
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

func (s *SystemService) isVip(sponsorCode string, downloadUrl string, releaseVersion *models.GitHubReleaseVersion) (string, string, bool) {
	isVip := false
	vipLevel := "0"
	sponsorCode = strutil.Trim(s.app.GetConfig().SponsorCode)
	if sponsorCode != "" {
		raw, err := sponsor.DecodeSponsorCode(sponsorCode, BuildKey)
		if err != nil {
			logger.SugaredLogger.Errorf("赞助码校验失败: %s", err.Error())
			return "", "0", false
		}
		if err = s.app.setSponsorInfo(raw); err != nil {
			logger.SugaredLogger.Error(err.Error())
			return "", "0", false
		}
		// 快照读取：解析期间 map 已被整体替换，这里取锁内拷贝，避免并发遍历/读取竞态
		sponsorInfo := s.app.getSponsorInfoCopy()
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

// RunOrderFlowDailyJob 手动触发盘后订单流采集与机会挖掘（与定时任务同一入口，幂等可重跑）。
// 返回执行摘要；供调试与「立即执行」场景使用，正常调度见 domReady 的 OrderFlowDaily 注册。
func (s *SystemService) RunOrderFlowDailyJob() string {
	return agent.RunOrderFlowDailyCollection()
}

// domReady is called after front-end resources have been loaded
func (s *SystemService) domReady(ctx context.Context) {
	defer PanicHandler()
	defer func() {
		go runtime.EventsEmit(s.app.ctx, "loadingMsg", "done")
	}()

	// 启动/重启后确保主窗口显示到前台（Windows 隐藏启动兜底，见 bringMainWindowToFront）
	bringMainWindowToFront(ctx)

	//if stocksBin != nil && len(stocksBin) > 0 {
	//	go runtime.EventsEmit(s.app.ctx, "loadingMsg", "检查A股基础信息...")
	//	go initStockData(s.app.ctx)
	//}
	//
	//if stocksBinHK != nil && len(stocksBinHK) > 0 {
	//	go runtime.EventsEmit(s.app.ctx, "loadingMsg", "检查港股基础信息...")
	//	go initStockDataHK(s.app.ctx)
	//}
	//
	//if stocksBinUS != nil && len(stocksBinUS) > 0 {
	//	go runtime.EventsEmit(s.app.ctx, "loadingMsg", "检查美股基础信息...")
	//	go initStockDataUS(s.app.ctx)
	//}
	updateBasicInfo()

	// Add your action here
	//定时更新数据
	config := data.GetSettingConfig()

	// 启动飞书应用机器人（如已启用）
	if config != nil && config.FeishuBotEnable {
		go func() {
			defer PanicHandler()
			if err := s.app.startFeishuBot(); err != nil {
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
		//	MonitorStockPrices(s.app)
		//}
		id, err := s.app.cron.AddFunc(fmt.Sprintf("@every %ds", interval), func() {
			MonitorStockPrices(s.app)
		})
		if err != nil {
			logger.SugaredLogger.Errorf("AddFunc error:%s", err.Error())
		} else {
			s.app.setCronEntry("MonitorStockPrices", id)
		}
		entryID, err := s.app.cron.AddFunc(fmt.Sprintf("@every %ds", interval+10), func() {
			//news := newsapi.NewMarketNewsApi().GetNewTelegraph(30)
			news := newsapi.NewMarketNewsApi().TelegraphList(30)
			if data.GetSettingConfig().EnablePushNews {
				go s.app.NewsPush(news)
			}
			go runtime.EventsEmit(s.app.ctx, "newTelegraph", news)
		})
		if err != nil {
			logger.SugaredLogger.Errorf("AddFunc error:%s", err.Error())
		} else {
			s.app.setCronEntry("GetNewTelegraph", entryID)
		}

		entryIDSina, err := s.app.cron.AddFunc(fmt.Sprintf("@every %ds", interval+10), func() {
			news := newsapi.NewMarketNewsApi().GetSinaNews(30)
			if data.GetSettingConfig().EnablePushNews {
				go s.app.NewsPush(news)
			}
			go runtime.EventsEmit(s.app.ctx, "newSinaNews", news)
		})
		if err != nil {
			logger.SugaredLogger.Errorf("AddFunc error:%s", err.Error())
		} else {
			s.app.setCronEntry("newSinaNews", entryIDSina)
		}

		entryIDTradingViewNews, err := s.app.cron.AddFunc(fmt.Sprintf("@every %ds", interval+10), func() {
			news := newsapi.NewMarketNewsApi().TradingViewNews()
			if data.GetSettingConfig().EnablePushNews {
				go s.app.NewsPush(news)
			}
			go runtime.EventsEmit(s.app.ctx, "tradingViewNews", news)
		})
		if err != nil {
			logger.SugaredLogger.Errorf("AddFunc error:%s", err.Error())
		} else {
			s.app.setCronEntry("tradingViewNews", entryIDTradingViewNews)
		}

		entryIDGelonghuiNews, err := s.app.cron.AddFunc(fmt.Sprintf("@every %ds", interval+10), func() {
			news := newsapi.NewMarketNewsApi().GetGelonghuiNews()
			if data.GetSettingConfig().EnablePushNews {
				go s.app.NewsPush(news)
			}
			go runtime.EventsEmit(s.app.ctx, "gelonghuiNews", news)
		})
		if err != nil {
			logger.SugaredLogger.Errorf("AddFunc error:%s", err.Error())
		} else {
			s.app.setCronEntry("gelonghuiNews", entryIDGelonghuiNews)
		}
	}()

	// 政策新闻后台定时抓取（全部门聚合，自动入库，每 5 分钟一次）
	go func() {
		scrapePolicyNews := func() {
			items := newsapi.NewPolicyNewsApi().GetAllDeptPolicyNews(100)
			logger.SugaredLogger.Infof("政策新闻后台抓取完成，共 %d 条", len(*items))
			go runtime.EventsEmit(s.app.ctx, "policyNewsUpdated", len(*items))
		}
		// 启动 1 分钟后先抓一次（避开启动高峰）
		time.Sleep(1 * time.Minute)
		scrapePolicyNews()
		idPolicyNews, err := s.app.cron.AddFunc("@every 5m", func() {
			scrapePolicyNews()
		})
		if err != nil {
			logger.SugaredLogger.Errorf("AddFunc PolicyNews error:%s", err.Error())
		} else {
			s.app.setCronEntry("PolicyNews", idPolicyNews)
		}
	}()

	//刷新基金净值信息
	go func() {
		//ticker := time.NewTicker(time.Second * time.Duration(60))
		//defer ticker.Stop()
		//for range ticker.C {
		//	MonitorFundPrices(s.app)
		//}
		if config.EnableFund {
			id, err := s.app.cron.AddFunc(fmt.Sprintf("@every %ds", 60), func() {
				MonitorFundPrices(s.app)
			})
			if err != nil {
				logger.SugaredLogger.Errorf("AddFunc error:%s", err.Error())
			} else {
				s.app.setCronEntry("MonitorFundPrices", id)
			}
		}

		// AI 推荐股票价格监控定时器
		idAiStock, err := s.app.cron.AddFunc(fmt.Sprintf("@every %ds", 60), func() {
			MonitorAiRecommendStockPrices(s.app)
		})
		if err != nil {
			logger.SugaredLogger.Errorf("AddFunc MonitorAiRecommendStockPrices error:%s", err.Error())
		} else {
			s.app.setCronEntry("MonitorAiRecommendStockPrices", idAiStock)
		}

		// 每日操作计划盘中预警监控定时器
		idPlan, err := s.app.cron.AddFunc(fmt.Sprintf("@every %ds", 60), func() {
			MonitorDailyOperationPlan(s.app)
		})
		if err != nil {
			logger.SugaredLogger.Errorf("AddFunc MonitorDailyOperationPlan error:%s", err.Error())
		} else {
			s.app.setCronEntry("MonitorDailyOperationPlan", idPlan)
		}

		// 自选股成本价监控定时器
		idCostPrice, err := s.app.cron.AddFunc(fmt.Sprintf("@every %ds", 60), func() {
			MonitorFollowedStockCostPrices(s.app)
		})
		if err != nil {
			logger.SugaredLogger.Errorf("AddFunc MonitorFollowedStockCostPrices error:%s", err.Error())
		} else {
			s.app.setCronEntry("MonitorFollowedStockCostPrices", idCostPrice)
		}

		if oldID, ok := s.app.getCronEntry("TdxUnusual"); ok {
			s.app.cron.Remove(oldID)
		}
		idUnusual, err := s.app.cron.AddFunc("@every 30s", s.app.pollTdxUnusual)
		if err != nil {
			logger.SugaredLogger.Errorf("AddFunc TdxUnusual error:%s", err.Error())
		} else {
			s.app.setCronEntry("TdxUnusual", idUnusual)
		}

		// 后台买卖点信号监控节拍：窗口最小化时前端定时器会被深度节流，故由 Go 侧按「扫描间隔」设置唤醒前端引擎（默认 60s）
		idSignalMonitor, err := s.app.cron.AddFunc(fmt.Sprintf("@every %ds", data.GetSignalScanIntervalSec()), func() {
			s.app.signalMonitorTick()
		})
		if err != nil {
			logger.SugaredLogger.Errorf("AddFunc signalMonitorTick error:%s", err.Error())
		} else {
			s.app.setCronEntry("SignalMonitorTick", idSignalMonitor)
		}

		// 盘中滚动续采：交易日 9:30–11:30、13:00–15:00 每分钟触发一次（内部执行锁互斥，
		// 上一轮未结束则跳过；扫完一轮后下一分钟自动接下一轮）。只写 intraday 临时快照、不写完成标记。
		idOrderFlowIntraday, err := s.app.cron.AddFunc(agent.OrderFlowIntradayCronSpec(), func() {
			go func() {
				if summary := agent.RunOrderFlowIntradayCollection(); summary != "" {
					logger.SugaredLogger.Infof("订单流盘中滚动采集: %s", summary)
				}
			}()
		})
		if err != nil {
			logger.SugaredLogger.Errorf("AddFunc OrderFlowIntraday error:%s", err.Error())
		} else {
			s.app.setCronEntry("OrderFlowIntraday", idOrderFlowIntraday)
		}

		// 盘后全市场订单流采集 + DuckDB 落库（交易日 15:40，幂等可重跑；按 final 完整口径
		// 刷新盘中 intraday 行并写完成标记，报告由前端实时计算）
		idOrderFlowDaily, err := s.app.cron.AddFunc(agent.OrderFlowDailyCronSpec(), func() {
			go agent.RunOrderFlowDailyCollection()
		})
		if err != nil {
			logger.SugaredLogger.Errorf("AddFunc OrderFlowDaily error:%s", err.Error())
		} else {
			s.app.setCronEntry("OrderFlowDaily", idOrderFlowDaily)
		}

	}()

	if config.EnableNews {
		//go func() {
		//	ticker := time.NewTicker(time.Second * time.Duration(60))
		//	defer ticker.Stop()
		//	for range ticker.C {
		//		telegraph := refreshTelegraphList()
		//		if telegraph != nil {
		//			go runtime.EventsEmit(s.app.ctx, "telegraph", telegraph)
		//		}
		//	}
		//
		//}()

		id, err := s.app.cron.AddFunc(fmt.Sprintf("@every %ds", 60), func() {
			telegraph := refreshTelegraphList()
			if telegraph != nil {
				go runtime.EventsEmit(s.app.ctx, "telegraph", telegraph)
			}
		})
		if err != nil {
			logger.SugaredLogger.Errorf("AddFunc error:%s", err.Error())
		} else {
			s.app.setCronEntry("refreshTelegraphList", id)
		}

		go runtime.EventsEmit(s.app.ctx, "telegraph", refreshTelegraphList())
	}
	go MonitorStockPrices(s.app)
	if config.EnableFund {
		go MonitorFundPrices(s.app)
		go fundapi.NewFundApi().AllFund()
	}
	// AI 推荐股票价格监控
	go MonitorAiRecommendStockPrices(s.app)
	// 自选股成本价监控
	go MonitorFollowedStockCostPrices(s.app)
	// 市场统计数据采集（交易日每5分钟）
	go func() {
		s.app.FetchAndSaveMarketStatistic()
		idMarketStat, err := s.app.cron.AddFunc("0 */5 9-15 * * 1-5", func() {
			s.app.FetchAndSaveMarketStatistic()
		})
		if err != nil {
			logger.SugaredLogger.Errorf("AddFunc FetchAndSaveMarketStatistic error:%s", err.Error())
		} else {
			s.app.setCronEntry("FetchAndSaveMarketStatistic", idMarketStat)
		}
	}()
	// 板块资金流向数据采集（交易日每60秒）
	go func() {
		emapi.NewBKFundFlowApi().FetchAndSave()
		idBKFundFlow, err := s.app.cron.AddFunc("@every 60s", func() {
			if s.app.IsTradingTime() {
				emapi.NewBKFundFlowApi().FetchAndSave()
			}
		})
		if err != nil {
			logger.SugaredLogger.Errorf("AddFunc BKFundFlowFetchAndSave error:%s", err.Error())
		} else {
			s.app.setCronEntry("BKFundFlowFetchAndSave", idBKFundFlow)
		}
	}()
	// 概念资金流向数据采集（交易日每60秒）
	go func() {
		emapi.NewConceptFundFlowApi().FetchAndSave()
		idConceptFundFlow, err := s.app.cron.AddFunc("@every 60s", func() {
			if s.app.IsTradingTime() {
				emapi.NewConceptFundFlowApi().FetchAndSave()
			}
		})
		if err != nil {
			logger.SugaredLogger.Errorf("AddFunc ConceptFundFlowFetchAndSave error:%s", err.Error())
		} else {
			s.app.setCronEntry("ConceptFundFlowFetchAndSave", idConceptFundFlow)
		}
	}()
	// 历史数据清理（每日凌晨2:30低峰执行一次，启动后也会补跑一次，详见 cleanHistoricalData）
	go func() {
		idHistoryClean, err := s.app.cron.AddFunc("0 30 2 * * *", func() {
			cleanHistoricalData()
		})
		if err != nil {
			logger.SugaredLogger.Errorf("AddFunc HistoricalDataCleanup error:%s", err.Error())
		} else {
			s.app.setCronEntry("HistoricalDataCleanup", idHistoryClean)
		}
	}()
	// 启动后补跑一次历史数据清理：桌面应用夜里通常没运行，只靠凌晨 cron 会导致清理长期不执行
	// （实测 concept_fund_flow 因此积累了 180 万行、跨 3 个月）。延迟 1 分钟避开启动时的加载高峰。
	go func() {
		time.Sleep(time.Minute)
		cleanHistoricalData()
	}()
	// 存量提示词快照截断（一次性数据修复，幂等）：推荐/回测表历史行冗余存储全量
	// system/user_prompt，实测合计约 1.9GB；截断到 64 字符（归因标签与模板反查仍可用，
	// 完整正文由模板 ID 追溯）。延迟 2 分钟避开启动高峰，分批执行不阻塞业务写入。
	go func() {
		time.Sleep(2 * time.Minute)
		if n, err := agent.TruncateLegacyPromptSnapshots(); err != nil {
			logger.SugaredLogger.Warnf("truncate legacy prompt snapshots: %v", err)
		} else if n > 0 {
			logger.SugaredLogger.Infof("truncate legacy prompt snapshots: %d rows", n)
		}
	}()
	// 分笔成交缓存清理（每日凌晨3点，保留最近1天）：该表高频写入，仅在启动时清理一次会导致
	// 长时间运行（不重启）时无限膨胀，进而让大表查询/清理持锁变长阻塞其他读写。
	go func() {
		idTxClean, err := s.app.cron.AddFunc("0 0 3 * * *", func() {
			if err := db.ClearExpiredStockTransactionCache(); err != nil {
				logger.SugaredLogger.Errorf("ClearExpiredStockTransactionCache error:%s", err.Error())
			} else {
				logger.SugaredLogger.Infof("stock_transaction_cache cleanup done (keep last 1 day)")
			}
		})
		if err != nil {
			logger.SugaredLogger.Errorf("AddFunc StockTransactionCacheClean error:%s", err.Error())
		} else {
			s.app.setCronEntry("StockTransactionCacheClean", idTxClean)
		}
	}()
	//检查新版本
	go func() {
		s.app.CheckUpdate(0)
		go s.app.CheckStockBaseInfo(s.app.ctx)
		go syncAllStockInfo(s.app.ctx)

		s.app.cron.AddFunc("0 0 2 * * *", func() {
			logger.SugaredLogger.Errorf("Checking for updates...")
			s.app.CheckStockBaseInfo(s.app.ctx)
		})
		s.app.cron.AddFunc("30 05 8,12,20 * * *", func() {
			logger.SugaredLogger.Errorf("Checking for updates...")
			s.app.CheckUpdate(0)
		})
		s.app.cron.AddFunc("30 05 8,12,20 * * *", func() {
			syncAllStockInfo(s.app.ctx)
		})
	}()

	//检查谷歌浏览器
	//go func() {
	//	f := checkChromeOnWindows()
	//	if !f {
	//		go runtime.EventsEmit(s.app.ctx, "warnMsg", "谷歌浏览器未安装,ai分析功能可能无法使用")
	//	}
	//}()

	//检查Edge浏览器
	//go func() {
	//	path, e := checkEdgeOnWindows()
	//	if !e {
	//		go runtime.EventsEmit(s.app.ctx, "warnMsg", "Edge浏览器未安装,ai分析功能可能无法使用")
	//	} else {
	//		logger.SugaredLogger.Infof("Edge浏览器已安装，路径为: %s", path)
	//	}
	//}()
	followList := stockapi.NewStockDataApi().GetFollowList(0)
	for _, follow := range *followList {
		if follow.Cron == nil || *follow.Cron == "" {
			continue
		}
		entryID, err := s.app.cron.AddFunc(*follow.Cron, s.app.AddCronTask(follow))
		if err != nil {
			logger.SugaredLogger.Errorf("添加自动分析任务失败:%s cron=%s entryID:%v", follow.Name, *follow.Cron, entryID)
			continue
		}
		s.app.setCronEntry(follow.StockCode, entryID)
	}
	//logger.SugaredLogger.Infof("domReady-cronEntrys:%+v", s.app.cronEntrys)

}

// shutdown is called at application termination
func (s *SystemService) shutdown(ctx context.Context) {
	defer PanicHandler()
	logger.SugaredLogger.Info("application shutdown 回调触发（正常退出）")
	// 停止飞书应用机器人长连接
	s.app.stopFeishuBotInternal()
	// 记录当前窗口大小，供下次启动时还原
	if s.app.ctx != nil {
		if w, h := runtime.WindowGetSize(s.app.ctx); w > 0 && h > 0 {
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
func (s *SystemService) Greet(stockCode string) *data.StockInfo {
	//stockInfo, _ := stockapi.NewStockDataApi().GetStockCodeRealTimeData(stockCode)

	follow := &data.FollowedStock{
		StockCode: stockCode,
	}
	db.Dao.Model(follow).Where("stock_code = ?", stockCode).Preload("Groups").Preload("Groups.GroupInfo").First(follow)
	stockInfo := getStockInfo(*follow)
	return stockInfo
}

func (s *SystemService) GetVersionInfo() *models.VersionInfo {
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

func (s *SystemService) GetUserManual() string {
	return string(userManual)
}

func (s *SystemService) UpdateConfig(settingConfig *data.SettingConfig) string {
	//s1, _ := json.Marshal(settingConfig)
	//logger.SugaredLogger.Infof("UpdateConfig:%s", s1)
	if settingConfig.RefreshInterval > 0 {
		if entryID, exists := s.app.getCronEntry("MonitorStockPrices"); exists {
			s.app.cron.Remove(entryID)
		}
		id, _ := s.app.cron.AddFunc(fmt.Sprintf("@every %ds", settingConfig.RefreshInterval), func() {
			MonitorStockPrices(s.app)
		})
		s.app.setCronEntry("MonitorStockPrices", id)
	}

	oldUnusual := data.GetSettingConfig().TdxUnusualNotify
	result := data.UpdateConfig(settingConfig)
	if result == "保存成功！" && oldUnusual != settingConfig.TdxUnusualNotify {
		s.app.tdxUnusualMonitor.reset()
	}
	return result
}

func (s *SystemService) GetConfig() *data.SettingConfig {
	return data.GetSettingConfig()
}

func (s *SystemService) ExportConfig() string {
	config := data.NewSettingsApi().Export()
	file, err := runtime.SaveFileDialog(s.app.ctx, runtime.SaveDialogOptions{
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

func (s *SystemService) ShareAnalysis(stockCode, stockName string) string {
	res := llmapi.NewDeepSeekOpenAi(s.app.ctx, 0).GetAIResponseResult(stockCode)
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
func (s *SystemService) ShareText(text, title string) string {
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

func (s *SystemService) SaveAsMarkdown(stockCode, stockName string) string {
	res := llmapi.NewDeepSeekOpenAi(s.app.ctx, 0).GetAIResponseResult(stockCode)
	if res != nil && len(res.Content) > 100 {
		analysisTime := res.CreatedAt.Format("2006-01-02_15_04_05")
		file, err := runtime.SaveFileDialog(s.app.ctx, runtime.SaveDialogOptions{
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

// SaveNewsAIMarkdown 保存资讯 AI 解读内容为 Markdown 文件（跨平台文件对话框）。
func (s *SystemService) SaveNewsAIMarkdown(title, content string) string {
	content = strings.TrimSpace(content)
	if content == "" {
		return "内容为空,无法保存。"
	}
	name := strings.TrimSpace(title)
	if name == "" {
		name = "AI解读"
	}
	// 文件名中剔除 Windows 非法字符
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`\/:*?"<>|`, r) {
			return -1
		}
		return r
	}, name)
	file, err := runtime.SaveFileDialog(s.app.ctx, runtime.SaveDialogOptions{
		Title:           "保存为Markdown",
		DefaultFilename: fmt.Sprintf("%s_AI解读_%s.md", name, time.Now().Format("2006-01-02_15_04_05")),
		Filters: []runtime.FileFilter{
			{
				DisplayName: "Markdown",
				Pattern:     "*.md;*.markdown",
			},
		},
	})
	if err != nil || file == "" {
		return "已取消保存。"
	}
	if err := os.WriteFile(file, []byte(content), 0644); err != nil {
		return "保存结果异常,无法保存。" + err.Error()
	}
	return "已保存至：" + file
}

// OpenURL
//
//	@Description:  跨平台打开默认浏览器
//	@receiver a
//	@param url
func (s *SystemService) OpenURL(url string) {
	runtime.BrowserOpenURL(s.app.ctx, url)
}

// SaveImage
//
//	@Description: 跨平台保存图片
//	@receiver a
//	@param name
//	@param base64Data
//	@return error
func (s *SystemService) SaveImage(name, base64Data string) string {
	// name 已带 .png 后缀（如聊天室图片保存）时直接使用，不再强拼 AI分析后缀
	defaultName := name + "AI分析.png"
	if strings.HasSuffix(strings.ToLower(name), ".png") {
		defaultName = name
	}
	filePath, err := runtime.SaveFileDialog(s.app.ctx, runtime.SaveDialogOptions{
		Title:           "保存图片",
		DefaultFilename: defaultName,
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

// DownloadImageAsBase64
//
//	@Description: 下载远程图片并返回 raw base64。WebView 直接 fetch 外站图床会被 CORS 拦截，
//	保存/复制剪贴板等对图片的二进制操作统一走 Go 侧下载。
//	@receiver s
//	@param url 图片外链
//	@return string raw base64（不含 data: 前缀）
//	@return error
func (s *SystemService) DownloadImageAsBase64(url string) (string, error) {
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("下载图片失败，HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 30<<20))
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(data), nil
}

// SaveWordFile
//
//	@Description: // 跨平台保存word
//	@receiver a
//	@param filename
//	@param base64Data
//	@return error
func (s *SystemService) SaveWordFile(filename string, base64Data string) string {
	filePath, err := runtime.SaveFileDialog(s.app.ctx, runtime.SaveDialogOptions{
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

// ExportTableToXLSX 弹出保存对话框，把表格数据（含二级表头）导出为 Excel（.xlsx）文件。
// 用于「指标选股」「形态选股」等前端表格导出：前端传列定义 + 行数据，后端生成 xlsx。
// 用户取消保存时返回空字符串，不报错。
func (s *SystemService) ExportTableToXLSX(defaultFileName string, table data.ExportTableData) (string, error) {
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
	filePath, err := runtime.SaveFileDialog(s.app.ctx, dialogOptions)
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

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *SystemService) GetTimezone() map[string]any {
	return map[string]any{
		"offset":   8 * 60 * 60,
		"location": "Asia/Shanghai",
	}
}

// VacuumDatabase 手动压缩数据库文件（VACUUM），回收已清理数据占用的磁盘空间。
// SQLite 的 DELETE 不归还磁盘空间，高频写入表长期清理后文件会远大于实际数据量，
// 导致查询扫描页面数、磁盘 IO 放大而拖慢其它页面。
// 注意：耗时较长且全程独占写锁，请在非交易时段执行，执行期间其它写入会排队等待。
// SendDesktopNotification 发送系统桌面通知（Windows Toast / macOS 通知中心 / Linux beeep），
// 受设置页「本地推送」开关控制。供 AI Agent 后台任务完成提醒等场景使用。
// ExportSessionMarkdown 将 AI 助手会话导出为 Markdown 文件：弹出系统保存对话框由用户选择位置后写入。
// 返回值："" 表示保存成功；"cancelled" 表示用户取消；其它文本为失败原因。
// GetBloombergMarketNews fetches Bloomberg's market news RSS on demand.
// GetLhbSeatDetail 查询个股某交易日龙虎榜买5卖5席位明细（游资/机构买卖数据）
// GetLhbDailySummary 汇总某交易日龙虎榜游资/机构动向（当日游资买了啥卖了啥）
// RefreshHotMoneySeats 从远程 URL 刷新游资席位名录（data/hot_money_seats.json）
// GetHotMoneySeats 读取游资席位名录（游资名录维护页面）
// SaveHotMoneySeats 保存游资席位名录（落盘并即时生效）
// ResetHotMoneySeats 重置游资席位名录为内置数据
// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *SystemService) VacuumDatabase() string {
	res, err := db.Vacuum()
	if err != nil {
		logger.SugaredLogger.Errorf("VacuumDatabase error: %v", err)
		return "数据库压缩失败：" + err.Error()
	}
	toMB := func(b int64) string { return fmt.Sprintf("%.1f MB", float64(b)/(1024*1024)) }
	msg := fmt.Sprintf("数据库压缩完成：%s → %s，释放 %s，耗时 %.1f 秒",
		toMB(res.BeforeBytes), toMB(res.AfterBytes), toMB(res.FreedBytes), res.DurationSec)
	logger.SugaredLogger.Infof("VacuumDatabase success: %s (file=%s)", msg, res.FilePath)
	return msg
}

// 拆分自 app_windows.go（方法体逐字保留，接收者 a 换成 s）
func (s *SystemService) HideToTray() {
	if s.app.ctx != nil {
		runtime.WindowHide(s.app.ctx)
	}
}

// 拆分自 app_windows.go（方法体逐字保留，接收者 a 换成 s）
func (s *SystemService) ShowFromTray() {
	if s.app.ctx != nil {
		runtime.WindowShow(s.app.ctx)
		runtime.WindowUnminimise(s.app.ctx)
	}
}

// 拆分自 update_helper_windows.go（方法体逐字保留，接收者 a 换成 s）。
// Windows 专有的 ShellExecuteW 实现见 update_helper_windows.go，其余平台为占位
func (s *SystemService) RestartAsAdmin() error {
	return restartAsAdmin()
}

// 拆分自 update_helper_windows.go（方法体逐字保留，接收者 a 换成 s）
// RestartApp 以当前用户权限重启应用，用于加载已替换完成的新版本。
// 通过 -wait-parent 参数让新进程等待当前进程退出后再启动（见 main.go），
// 避免新进程被 Wails SingleInstanceLock 当作第二实例而直接退出
// waitForProcessExit 等待指定进程退出（超时后返回），用于重启时等待旧实例释放单实例锁
func (s *SystemService) RestartApp() error {
	exePath, err := os.Executable()
	if err != nil {
		return err
	}
	// 停止定时任务，减少收尾期间的新写入
	if s.app.cron != nil {
		s.app.cron.Stop()
	}
	cmd := exec.Command(exePath, buildRestartArgs()...)
	// GUI 程序重启时避免闪烁控制台窗口（Windows 专有，见 update_helper_windows.go）
	hideRestartConsole(cmd)
	if err = cmd.Start(); err != nil {
		logger.SugaredLogger.Errorf("restart app error: %s", err.Error())
		return err
	}
	// os.Exit(0) 会跳过 defer：必须先合并 WAL 并关闭数据库再退出，
	// 否则新进程启动时要全量扫描恢复巨型 WAL（实测 2.1GB 卡 db.Init 62 秒无窗口）
	db.Close(20 * time.Second)
	_ = logger.SugaredLogger.Sync()
	os.Exit(0)
	return nil
}
