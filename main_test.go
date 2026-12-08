package main

import (
	"os"
	"path/filepath"
	"testing"

	"go-stock/backend/db"
)

// TestMain 为根包（package main）测试提供隔离的运行环境。
//
// 背景：根包测试曾依赖各用例内自行调用 db.Init("./data/stock.db")，
// 一是会把用例数据写进用户真实库，二是漏调用的用例（如 TestIsUSTradingTime）
// 会在 db.Dao 为 nil 时直接 panic，导致 `go test .` 整体不可用。
//
// 现在统一在 TestMain 里把数据库指向临时目录：
//   - 用例不再需要（也不应该）自己初始化数据库；
//   - 每次运行都是干净库，AutoMigrate 由 db.Init 完成。
//
// 注意：根包测试中不少是用人工调试用的联网/需要 GUI 的探针，
// 它们在 testing.Short() 下会自行跳过，CI 统一以 `go test -short` 运行。
func TestMain(m *testing.M) {
	tmpDir, err := os.MkdirTemp("", "go-stock-test-")
	if err != nil {
		panic("create test temp dir: " + err.Error())
	}
	db.Init(filepath.Join(tmpDir, "stock.db"))

	code := m.Run()

	_ = os.RemoveAll(tmpDir)
	os.Exit(code)
}
