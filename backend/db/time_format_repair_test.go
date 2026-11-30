package db

import (
	"path/filepath"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type repairTestRow struct {
	ID        uint   `gorm:"primarykey"`
	Name      string `gorm:"size:50"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (repairTestRow) TableName() string { return "time_repair_test" }

// 回归：RepairLegacyTimeFormatRows 能把旧驱动默认写入格式（"+0800 CST" 后缀）
// 污染的存量行改写为可解析格式，修复后 GORM 可正常扫描。
// 注：测试不走 sqliteDSN（避免 _time_format 掩盖问题），用裸 DSN 复现写入环境。
func TestRepairLegacyTimeFormatRows(t *testing.T) {
	gdb, err := gorm.Open(sqlite.New(sqlite.Config{
		DriverName: "sqlite",
		DSN:        filepath.Join(t.TempDir(), "repair.db"),
	}), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if sqlDB, err := gdb.DB(); err == nil {
		t.Cleanup(func() { _ = sqlDB.Close() })
	}
	if err := gdb.AutoMigrate(&repairTestRow{}); err != nil {
		t.Fatal(err)
	}

	// 模拟旧版污染写入：直接以旧格式字符串落库（等价于旧驱动的 time.Time 绑定行为）
	poisoned := []struct {
		Name      string
		CreatedAt string
		UpdatedAt string
	}{
		// 变体 2（致命）：时区名为空，MST 槽位回退为数字偏移，驱动完全无法解析
		{"无时区名", "2026-11-29 20:01:03.856330 +0800", "2026-11-29 21:02:04.123456 +0800"},
		// 变体 1（可解析但同样规范化）：带 Go String() 默认时区名
		{"带时区名毫秒", "2026-11-26 00:11:58.6635564 +0800 CST", "2026-11-26 09:30:00.1234567 +0800 CST"},
		{"带时区名整秒", "2026-11-26 00:11:58 +0800 CST", "2026-11-26 09:30:00 +0800 CST"},
	}
	for _, p := range poisoned {
		if err := gdb.Exec(`INSERT INTO time_repair_test (name, created_at, updated_at) VALUES (?, ?, ?)`,
			p.Name, p.CreatedAt, p.UpdatedAt).Error; err != nil {
			t.Fatal(err)
		}
	}

	// 修复前：GORM 扫描 time.Time 必然失败（变体 2 行导致整条查询失败）
	var before []repairTestRow
	if err := gdb.Find(&before).Error; err == nil {
		t.Fatalf("污染数据应当导致扫描失败，实际成功（%d 行），测试环境与生产驱动行为不一致", len(before))
	}

	old := Dao
	Dao = gdb
	t.Cleanup(func() { Dao = old })

	RepairLegacyTimeFormatRows()
	var rows []repairTestRow
	if err := gdb.Find(&rows).Error; err != nil {
		t.Fatalf("修复后扫描失败: %v", err)
	}
	if len(rows) != len(poisoned) {
		t.Fatalf("修复后应读到 %d 行，实际 %d 行", len(poisoned), len(rows))
	}
	// 按时刻精确断言（+08:00 时区语义完整保留）：名称 → 期望 UTC 时刻
	expectUTC := map[string]string{
		"无时区名":     "2026-11-29T12:01:03.85633Z",
		"带时区名毫秒":   "2026-11-25T16:11:58.6635564Z",
		"带时区名整秒":   "2026-11-25T16:11:58Z",
	}
	got := map[string]time.Time{}
	for _, r := range rows {
		got[r.Name] = r.CreatedAt.UTC()
	}
	for name, want := range expectUTC {
		wantAt, err := time.Parse(time.RFC3339Nano, want)
		if err != nil {
			t.Fatal(err)
		}
		if r, ok := got[name]; !ok {
			t.Fatalf("缺少行 %q: %+v", name, got)
		} else if !r.Equal(wantAt) {
			t.Fatalf("行 %q 时刻不符: got %v want %v", name, r, wantAt)
		}
	}
	// 幂等：再次执行不报错、行数不变
	RepairLegacyTimeFormatRows()
	var after []repairTestRow
	if err := gdb.Find(&after).Error; err != nil || len(after) != len(poisoned) {
		t.Fatalf("幂等校验失败: err=%v rows=%d", err, len(after))
	}
}
