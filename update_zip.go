package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"
)

// Windows / Linux 更新包资产选择与 ZIP 处理：
// 优先下载 ZIP 压缩包（Go 二进制压缩比约 3:1，下载体积降至约 1/3，节省流量并加快更新），
// 下载完成后在本地解出可执行文件，再走原有的 update.Apply 替换流程；
// Release 未提供 ZIP（历史版本）时自动回退裸二进制资产，行为与旧版一致。

// minUpdateBinarySize 解压出的主程序最小体积，低于该值视为更新包内容无效
// （例如包内只有说明文件），与单流下载的体积校验阈值保持一致。
const minUpdateBinarySize = 1024 * 500

// platformUpdateAssets 返回当前平台（Windows/Linux）的 ZIP 与裸二进制资产名；其他平台返回空。
func platformUpdateAssets() (zipName, rawName string) {
	switch {
	case IsWindows():
		if IsArm64() {
			return "go-stock-windows-arm64.zip", "go-stock-windows-arm64.exe"
		}
		return "go-stock-windows-amd64.zip", "go-stock-windows-amd64.exe"
	case IsLinux():
		if IsArm64() {
			return "go-stock-linux-arm64.zip", "go-stock-linux-arm64"
		}
		return "go-stock-linux-amd64.zip", "go-stock-linux-amd64"
	}
	return "", ""
}

// pickUpdateAssetName 从 Release 资产名列表中选择当前平台（Windows/Linux）的更新包：
// ZIP 优先，Release 未提供 ZIP 时回退裸二进制；其他平台返回空。
// CheckUpdate 与 isVip 必须共用同一选择结果，保证各下载源指向同一个文件。
func pickUpdateAssetName(assetNames []string) string {
	zipName, rawName := platformUpdateAssets()
	if rawName == "" {
		return ""
	}
	hasZip, hasRaw := false, false
	for _, name := range assetNames {
		switch name {
		case zipName:
			hasZip = true
		case rawName:
			hasRaw = true
		}
	}
	switch {
	case hasZip:
		return zipName
	case hasRaw:
		return rawName
	}
	// 两者都不存在（资产缺失）：沿用 ZIP 名，由上层的「未找到安装包」逻辑拦截并引导手动下载
	return zipName
}

// isZipUpdateURL 判断下载地址是否指向 ZIP 更新包（忽略查询串与片段，路径以 .zip 结尾）。
func isZipUpdateURL(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	return strings.HasSuffix(strings.ToLower(u.Path), ".zip")
}

// hasZipMagic 按文件内容判断是否为 ZIP（本地文件头魔数 PK\x03\x04）。
// 比 URL 后缀可靠：镜像加速与赞助码自定义 CDN 都可能改写路径。
func hasZipMagic(filePath string) bool {
	f, err := os.Open(filePath)
	if err != nil {
		return false
	}
	defer f.Close()
	var buf [4]byte
	if _, err = io.ReadFull(f, buf[:]); err != nil {
		return false
	}
	return bytes.Equal(buf[:], []byte("PK\x03\x04"))
}

// extractUpdateBinary 从 ZIP 更新包中解出主程序到临时文件，返回临时文件路径（调用方负责删除）。
// 取包内体积最大的普通文件作为主程序：便携版 ZIP 仅含一个可执行文件，
// 这样可兼容包内附带 README 等说明文件的情况，也不依赖条目名（PowerShell Compress-Archive
// 写入的条目名使用反斜杠分隔符）。
func extractUpdateBinary(zipPath string) (string, error) {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return "", fmt.Errorf("打开更新包失败: %w", err)
	}
	defer r.Close()

	var target *zip.File
	var maxSize uint64
	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			continue
		}
		// 跳过路径不合法的条目与 macOS 打包附带的元数据目录
		if strings.Contains(f.Name, "..") || strings.HasPrefix(strings.TrimPrefix(f.Name, "./"), "__MACOSX") {
			continue
		}
		if f.UncompressedSize64 > maxSize {
			target, maxSize = f, f.UncompressedSize64
		}
	}
	if target == nil || maxSize < minUpdateBinarySize {
		return "", errors.New("更新包中未找到有效的可执行文件")
	}

	rc, err := target.Open()
	if err != nil {
		return "", fmt.Errorf("读取更新包失败: %w", err)
	}
	defer rc.Close()

	out, err := os.CreateTemp("", "go-stock-update-bin-*.tmp")
	if err != nil {
		return "", fmt.Errorf("创建临时文件失败: %w", err)
	}
	if _, err = io.Copy(out, rc); err != nil {
		out.Close()
		os.Remove(out.Name())
		return "", fmt.Errorf("解压更新包失败: %w", err)
	}
	if err = out.Close(); err != nil {
		os.Remove(out.Name())
		return "", fmt.Errorf("写入临时文件失败: %w", err)
	}
	return out.Name(), nil
}
