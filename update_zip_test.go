package main

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// makeTestUpdateZip 生成一个包含多个文件的测试更新包，返回路径。
// entries 的 key 为条目名，value 为内容。
func makeTestUpdateZip(t *testing.T, entries map[string][]byte) string {
	t.Helper()
	zipPath := filepath.Join(t.TempDir(), "update.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatalf("create zip: %v", err)
	}
	zw := zip.NewWriter(f)
	for name, content := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("create entry %s: %v", name, err)
		}
		if _, err = w.Write(content); err != nil {
			t.Fatalf("write entry %s: %v", name, err)
		}
	}
	if err = zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	if err = f.Close(); err != nil {
		t.Fatalf("close file: %v", err)
	}
	return zipPath
}

// TestPickUpdateAssetName 验证更新包资产选择：ZIP 优先，Release 缺少 ZIP 时回退裸二进制。
func TestPickUpdateAssetName(t *testing.T) {
	zipName, rawName := platformUpdateAssets()
	if rawName == "" {
		t.Skip("当前平台不使用 ZIP 更新包")
	}
	cases := []struct {
		name  string
		asset []string
		want  string
	}{
		{"同时提供 ZIP 与裸二进制时优先 ZIP", []string{"go-stock-darwin-universal.zip", rawName, zipName}, zipName},
		{"顺序不影响选择", []string{zipName, "other.zip", rawName}, zipName},
		{"仅有裸二进制（历史版本）时回退", []string{rawName, "other"}, rawName},
		{"资产均缺失时沿用 ZIP 名交由上层拦截", []string{"other"}, zipName},
	}
	for _, c := range cases {
		if got := pickUpdateAssetName(c.asset); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestIsZipUpdateURL(t *testing.T) {
	yes := []string{
		"https://github.com/ArvinLovegood/go-stock/releases/download/v1/go-stock-windows-amd64.zip",
		"https://gh.927223.xyz/https://github.com/x/releases/download/v1/go-stock-linux-amd64.zip?download=1#x",
		"https://cdn.example.com/go-stock.ZIP",
	}
	no := []string{
		"https://github.com/x/releases/download/v1/go-stock-windows-amd64.exe",
		"https://cdn.example.com/download.zip.go-stock",
		"https://cdn.example.com/go-stock-linux-amd64?name=a.zip",
		"",
	}
	for _, u := range yes {
		if !isZipUpdateURL(u) {
			t.Errorf("isZipUpdateURL(%q) = false, want true", u)
		}
	}
	for _, u := range no {
		if isZipUpdateURL(u) {
			t.Errorf("isZipUpdateURL(%q) = true, want false", u)
		}
	}
}

// TestExtractUpdateBinary 验证从 ZIP 更新包解出主程序：
// 跳过说明小文件与 __MACOSX 元数据，取体积最大的普通文件，内容与原文件一致。
func TestExtractUpdateBinary(t *testing.T) {
	bin := bytes.Repeat([]byte("MZ-go-stock-binary-"), minUpdateBinarySize/16+1)
	zipPath := makeTestUpdateZip(t, map[string][]byte{
		"go-stock-windows-amd64.exe": bin,
		"README.txt":                 []byte("说明文件"),
		"__MACOSX/go-stock.exe":      bytes.Repeat([]byte("x"), len(bin)+1),
	})

	if !hasZipMagic(zipPath) {
		t.Fatalf("hasZipMagic(zip) = false, want true")
	}
	if hasZipMagic(filepath.Join(t.TempDir(), "not-exist.zip")) {
		t.Fatalf("hasZipMagic(missing) = true, want false")
	}
	rawPath := filepath.Join(t.TempDir(), "go-stock.exe")
	if err := os.WriteFile(rawPath, bin[:4096], 0o755); err != nil {
		t.Fatalf("write raw: %v", err)
	}
	if hasZipMagic(rawPath) {
		t.Fatalf("hasZipMagic(raw binary) = true, want false")
	}

	binPath, err := extractUpdateBinary(zipPath)
	if err != nil {
		t.Fatalf("extractUpdateBinary: %v", err)
	}
	defer os.Remove(binPath)
	got, err := os.ReadFile(binPath)
	if err != nil {
		t.Fatalf("read extracted: %v", err)
	}
	if !bytes.Equal(got, bin) {
		t.Fatalf("extracted content mismatch: len=%d, want %d", len(got), len(bin))
	}
}

// TestExtractUpdateBinaryInvalid 验证无效更新包返回错误：非 ZIP 文件、缺少可执行文件、路径穿越条目。
func TestExtractUpdateBinaryInvalid(t *testing.T) {
	dir := t.TempDir()

	rawPath := filepath.Join(dir, "raw.bin")
	if err := os.WriteFile(rawPath, []byte("not a zip"), 0o644); err != nil {
		t.Fatalf("write raw: %v", err)
	}
	if _, err := extractUpdateBinary(rawPath); err == nil {
		t.Errorf("非 ZIP 文件应返回错误")
	}

	onlyReadme := makeTestUpdateZip(t, map[string][]byte{"README.txt": []byte("说明文件")})
	if _, err := extractUpdateBinary(onlyReadme); err == nil {
		t.Errorf("仅含说明文件的更新包应返回错误")
	}

	bin := bytes.Repeat([]byte("a"), minUpdateBinarySize+1)
	traversal := makeTestUpdateZip(t, map[string][]byte{"../evil.exe": bin})
	if _, err := extractUpdateBinary(traversal); err == nil {
		t.Errorf("含路径穿越条目的更新包应返回错误")
	}

	if _, err := extractUpdateBinary(filepath.Join(dir, "missing.zip")); err == nil {
		t.Errorf("不存在的更新包应返回错误")
	}
}
