package main

// AgentService 智能体域：AI 对话与模型配置、知识库/长期记忆/用户画像、技能与 MCP、助手会话与提示词模板。
//
// 拆分自 app.go：方法体逐字保留，仅把接收者 a 换成 s、把 s.app.X 换成 s.app.X，
// 通过 App 嵌入对外暴露同一套方法名，Wails 绑定与前端调用路径不变。
// 各域方法实现按文件拆分：chat（对话/新闻解读）、ai_config（模型配置/提示词/会话）、
// knowledge（知识库/长期记忆）、user（用户画像/反馈）、mcp（MCP 管理）、skill（技能管理）。

import (
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

type AgentService struct {
	app *App
}

// PickImageFileAsDataUrl 弹出系统文件选择对话框选择图片，返回 data URL（base64 内联）。
// 用于弹幕聊天室头像上传等场景：WebView 内 <input type="file"> 无法唤起系统选择器，
// 必须走 Wails 原生对话框；前端拿到 data URL 后再经图床上传接口转存。
// 用户取消选择时返回空字符串。
func (s *AgentService) PickImageFileAsDataUrl() (string, error) {
	path, err := wailsRuntime.OpenFileDialog(s.app.ctx, wailsRuntime.OpenDialogOptions{
		Title: "选择头像图片",
		Filters: []wailsRuntime.FileFilter{
			{DisplayName: "图片 (*.png;*.jpg;*.jpeg;*.gif;*.webp)", Pattern: "*.png;*.jpg;*.jpeg;*.gif;*.webp"},
			{DisplayName: "所有文件 (*.*)", Pattern: "*.*"},
		},
	})
	if err != nil {
		return "", err
	}
	if path == "" {
		return "", nil // 用户取消
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("读取图片失败: %w", err)
	}
	const maxImageSize = 8 * 1024 * 1024
	if len(raw) > maxImageSize {
		return "", fmt.Errorf("图片超过 8MB，请换一张")
	}
	ext := strings.ToLower(filepath.Ext(path))
	mime := map[string]string{
		".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg",
		".gif": "image/gif", ".webp": "image/webp",
	}[ext]
	if mime == "" {
		mime = "image/png"
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(raw), nil
}

var dogeStickerItemRe = regexp.MustCompile(`<a href="https://www\.dogetu\.com/view/\d+\.html" title="([^"]*)"[^>]*>\s*<img src="(https?://[^"]+)"`)

// FetchDogeStickers 抓取 dogetu.com 表情站指定页的热门表情包（标题+图片直链）。
// WebView 内直接请求该站会被 CORS 拦截，必须由 Go 后端代理；用于弹幕聊天室贴纸面板的滚动分页加载。
func (s *AgentService) FetchDogeStickers(page int) ([]map[string]string, error) {
	if page < 1 {
		page = 1
	}
	url := "https://www.dogetu.com/biaoqing.html"
	if page > 1 {
		url = fmt.Sprintf("%s?page=%d", url, page)
	}
	return s.fetchDogePage(url)
}

// SearchDogeStickers 按关键词搜索 dogetu.com 表情包（标题+图片直链），支持分页。
func (s *AgentService) SearchDogeStickers(keyword string, page int) ([]map[string]string, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil, fmt.Errorf("搜索关键词不能为空")
	}
	if page < 1 {
		page = 1
	}
	url := fmt.Sprintf("https://www.dogetu.com/search.html?keyword=%s", url.QueryEscape(keyword))
	if page > 1 {
		url = fmt.Sprintf("%s&page=%d", url, page)
	}
	return s.fetchDogePage(url)
}

// fetchDogePage 请求 dogetu 页面并解析表情条目（pic-list 结构：a[title] > img[src]）。
func (s *AgentService) fetchDogePage(url string) ([]map[string]string, error) {
	client := &http.Client{Timeout: 15 * time.Second}
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) go-stock")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求表情站失败: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("表情站返回状态码 %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if err != nil {
		return nil, fmt.Errorf("读取表情站响应失败: %w", err)
	}
	var items []map[string]string
	for _, m := range dogeStickerItemRe.FindAllStringSubmatch(string(raw), -1) {
		title := strings.TrimSpace(m[1])
		img := strings.TrimSpace(m[2])
		if img == "" {
			continue
		}
		items = append(items, map[string]string{"title": title, "url": img})
	}
	return items, nil
}
