package tools

// array_items_schema_test.go — Issue #154 回归守护：
// 确保所有内置工具中声明为 array 的参数都带有 items（ElemInfo）。
// OpenAI / GPT-5.4 等严格 JSON Schema 校验的模型会拒绝「type: array 但缺 items」的 schema，
// 报 400 "array schema missing items"。此前 GetStockKLine 等 6 处参数漏写 ElemInfo，
// 本测试在构造层拦截，避免再次发生。

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"go-stock/backend/data"
	"go-stock/backend/db"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	_ "modernc.org/sqlite"
)

// setupArrayItemsTestDB 用内存库替换全局 db.Dao，供 GetAllDataTools 内部读取设置使用。
func setupArrayItemsTestDB(t *testing.T) {
	t.Helper()
	gdb, err := gorm.Open(sqlite.New(sqlite.Config{
		DriverName: "sqlite",
		DSN:        fmt.Sprintf("file:array_items_schema_%s?mode=memory&cache=shared", t.Name()),
	}), &gorm.Config{})
	if err != nil {
		t.Fatalf("打开内存库失败: %v", err)
	}
	if err := gdb.AutoMigrate(&data.Settings{}, &data.AIConfig{}); err != nil {
		t.Fatalf("建表失败: %v", err)
	}
	oldDao := db.Dao
	db.Dao = gdb
	t.Cleanup(func() { db.Dao = oldDao })
}

// schemaNode 是 JSON Schema 的最小结构化表示，只关心 type 与 items。
type schemaNode struct {
	Type       string                 `json:"type"`
	Items      *schemaNode            `json:"items"`
	Properties map[string]*schemaNode `json:"properties"`
}

// checkArrayHasItems 递归检查 schema 树，收集所有缺 items 的 array 路径。
func checkArrayHasItems(node *schemaNode, path string, bad *[]string) {
	if node == nil {
		return
	}
	types := strings.FieldsFunc(node.Type, func(r rune) bool { return r == ',' || r == '|' || r == ' ' })
	isArray := false
	for _, ty := range types {
		if strings.Trim(ty, "\"") == "array" {
			isArray = true
			break
		}
	}
	if isArray && node.Items == nil {
		*bad = append(*bad, path)
	}
	if node.Items != nil {
		checkArrayHasItems(node.Items, path+"[items]", bad)
	}
	for name, child := range node.Properties {
		checkArrayHasItems(child, path+"."+name, bad)
	}
}

func TestArrayToolParamsIncludeItemsSchema(t *testing.T) {
	setupArrayItemsTestDB(t)

	tools := GetAllDataTools()
	if len(tools) == 0 {
		t.Fatal("GetAllDataTools 返回空列表")
	}

	checkedArrays := 0
	var bad []string
	for _, tl := range tools {
		info, err := tl.Info(context.Background())
		if err != nil || info == nil || info.ParamsOneOf == nil {
			continue
		}
		sc, err := info.ParamsOneOf.ToJSONSchema()
		if err != nil || sc == nil {
			continue
		}
		raw, err := json.Marshal(sc)
		if err != nil {
			continue
		}
		var root schemaNode
		if err := json.Unmarshal(raw, &root); err != nil {
			continue
		}
		for name, prop := range root.Properties {
			if prop != nil && strings.Contains(prop.Type, "array") {
				checkedArrays++
			}
			checkArrayHasItems(prop, info.Name+"."+name, &bad)
		}
	}

	if len(bad) > 0 {
		t.Errorf("以下 array 参数缺少 items（GPT-5.4 严格校验会报 400）:\n  %s", strings.Join(bad, "\n  "))
	}
	t.Logf("已检查 %d 个工具，其中 %d 个顶层 array 参数均带 items", len(tools), checkedArrays)
}
