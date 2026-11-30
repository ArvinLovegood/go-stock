package db

import (
	"path/filepath"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type timeRoundTripRow struct {
	ID        uint      `gorm:"primarykey"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (timeRoundTripRow) TableName() string { return "time_roundtrip_test" }

// 回归：modernc 驱动默认把 time.Time 写成 time.Time.String()（"+0800 CST" 后缀），
// 其解析格式不含该格式，导致读回报
// "unsupported Scan, storing driver.Value type string into type *time.Time"。
// sqliteDSN 必须带 _time_format=sqlite，保证写入 "2006-01-02 15:04:05.999999999-07:00" 可完整回读。
func TestSqliteTimeRoundTrip(t *testing.T) {
	gdb, err := gorm.Open(sqlite.New(sqlite.Config{
		DriverName: "sqlite",
		DSN:        sqliteDSN(filepath.Join(t.TempDir(), "time_roundtrip.db")),
	}), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if sqlDB, err := gdb.DB(); err == nil {
		t.Cleanup(func() { _ = sqlDB.Close() })
	}
	if err := gdb.AutoMigrate(&timeRoundTripRow{}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Truncate(time.Microsecond)
	row := timeRoundTripRow{CreatedAt: now, UpdatedAt: now.Add(time.Minute)}
	if err := gdb.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	var got timeRoundTripRow
	if err := gdb.First(&got, row.ID).Error; err != nil {
		t.Fatalf("读回失败（time 写入格式不可解析）: %v", err)
	}
	if !got.CreatedAt.Equal(row.CreatedAt) {
		t.Fatalf("created_at 不一致: got %v want %v", got.CreatedAt, row.CreatedAt)
	}
	if !got.UpdatedAt.Equal(row.UpdatedAt) {
		t.Fatalf("updated_at 不一致: got %v want %v", got.UpdatedAt, row.UpdatedAt)
	}
}
