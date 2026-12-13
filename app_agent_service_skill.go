package main

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"fmt"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"go-stock/backend/data/assistant"
	"go-stock/backend/logger"
	"go-stock/backend/models"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// 技能管理（CRUD/文件系统技能/打包导入）（从 app_agent_service.go 拆分，同包同名方法，函数体逐字保留）

func (s *AgentService) CreateSkill(skill *models.Skill) string {
	err := assistant.NewSkillApi().Create(skill)
	if err != nil {
		logger.SugaredLogger.Errorf("创建技能失败: %v", err)
		return "创建失败: " + err.Error()
	}
	return "创建成功"
}

func (s *AgentService) UpdateSkill(skill *models.Skill) string {
	err := assistant.NewSkillApi().Update(skill)
	if err != nil {
		logger.SugaredLogger.Errorf("更新技能失败: %v", err)
		return "更新失败: " + err.Error()
	}
	return "更新成功"
}

func (s *AgentService) DeleteSkill(id uint) string {
	err := assistant.NewSkillApi().Delete(id)
	if err != nil {
		logger.SugaredLogger.Errorf("删除技能失败: %v", err)
		return "删除失败: " + err.Error()
	}
	return "删除成功"
}

func (s *AgentService) GetSkillByID(id uint) *models.Skill {
	skill, err := assistant.NewSkillApi().GetByID(id)
	if err != nil {
		logger.SugaredLogger.Errorf("获取技能失败: %v", err)
		return nil
	}
	return skill
}

func (s *AgentService) GetSkillList(query *models.SkillQuery) *models.SkillPageResp {
	return assistant.NewSkillApi().List(query)
}

func (s *AgentService) EnableSkill(id uint, enable bool) string {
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

func (s *AgentService) GetAllSkills() []models.Skill {
	return assistant.NewSkillApi().GetAll()
}

// ImportSkillPackage
//
//	@Description: 导入技能包（zip 格式）到本地 skills 目录。用户可从其他网站下载 skill 包后导入。
//	@receiver a
//	@return string 导入结果消息
func (s *AgentService) ImportSkillPackage() string {
	zipPath, err := runtime.OpenFileDialog(s.app.ctx, runtime.OpenDialogOptions{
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
func (s *AgentService) ListFilesystemSkills() []FilesystemSkillInfo {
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
func (s *AgentService) DeleteFilesystemSkill(dirName string) string {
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
func (s *AgentService) DisableFilesystemSkill(dirName string) string {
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
func (s *AgentService) EnableFilesystemSkill(dirName string) string {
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
func (s *AgentService) UpdateFilesystemSkillDescription(dirName, description string) string {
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

// ListSkillFiles
//
//	@Description: 递归列出指定技能目录下的所有文件
//	@receiver a
//	@param dirName 技能目录名
//	@return []SkillFileInfo
func (s *AgentService) ListSkillFiles(dirName string) []SkillFileInfo {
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
func (s *AgentService) ReadSkillFile(dirName, filePath string) string {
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
func (s *AgentService) WriteSkillFile(dirName, filePath, content string) string {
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
func (s *AgentService) DeleteSkillFile(dirName, filePath string) string {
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
func (s *AgentService) PackSkillToBase64(dirName string) map[string]any {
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
func (s *AgentService) ImportSkillFromBase64(contentBase64 string) string {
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
