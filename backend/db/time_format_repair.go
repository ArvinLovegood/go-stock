package db

// time_format_repair.go — 自动修复旧版本产生的时间戳污染数据。
//
// 背景：modernc.org/sqlite 驱动在未指定 _time_format 时，默认把 time.Time 参数写成
// Go 的 time.Time.String() 格式，而其解析格式列表不含该格式，导致写成功、读回
// time.Time 时报 "unsupported Scan, storing driver.Value type string into type *time.Time"，
// 凡是扫描 created_at/updated_at 的查询整条失败（如 MCP 服务列表页面无数据）。
//
// 观测到的两种污染格式（均为 time.Time.String() 的产物，区别在时区名槽位）：
//   1. "2026-11-26 00:11:58.6635564 +0800 CST" —— 带常规时区名，
//      驱动 parseTimeString 可解析，不直接致障，但同样规范化；
//   2. "2026-11-29 20:01:03.856330 +0800"      —— 时区名为空时 "MST" 槽位
//      回退打印数字偏移（无冒号），驱动任何解析路径都不匹配，直接致障。
//
// 修复：sqliteDSN 已加 _time_format=sqlite 根治写入侧；本迁移在启动时把存量
// 污染值改写为 "…+08:00"（同一时刻同一时区，纯格式转换、无时间值损失），
// 改写结果匹配驱动解析格式第一项 "2006-01-02 15:04:05.999999999-07:00"。
//
// 设计要点：
//   - 幂等：无污染行时不产生任何写入，重复执行无副作用；
//   - 异步执行：全表扫描在百万行表上需数秒，不阻塞启动；
//     修复完成前的个别查询仍会报 Scan 错误，数秒后自愈；
//   - 按表逐个修复，避免长事务长时间占用写锁；
//   - 时区偏移通配任意 ±HHMM（覆盖不同机器时区的用户），不只 +0800。

import (
	"go-stock/backend/logger"
)

// timeRepairColumns 需要检查的时间列名。
var timeRepairColumns = []string{"created_at", "updated_at"}

// GLOB 模式（不匹配已修复的 "…+08:00"，因为冒号不在数字位）：
//   变体 1 结尾： <秒> <空格><符号><HHMM><空格><3位大写时区名>
//   变体 2 结尾： <秒> <空格><符号><HHMM>
const (
	legacyGlobNamed   = `*[0-9] [+-][0-9][0-9][0-9][0-9] [A-Z][A-Z][A-Z]`
	legacyGlobNumeric = `*[0-9] [+-][0-9][0-9][0-9][0-9]`
)

// RepairLegacyTimeFormatRows 启动时自动修复存量时间戳污染行（异步调用）。
// 扫描所有含 created_at / updated_at 的用户表，把两种 time.Time.String() 格式
// 污染值统一改写为 "…±HH:MM"。修复统计写入日志。
func RepairLegacyTimeFormatRows() {
	var tables []string
	if err := Dao.Raw("SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'").Scan(&tables).Error; err != nil {
		logger.SugaredLogger.Warnf("时间格式修复: 读取表清单失败: %v", err)
		return
	}

	var totalRepaired int64
	var touchedFields int
	for _, table := range tables {
		var columns []string
		if err := Dao.Raw(`SELECT name FROM pragma_table_info(?)`, table).Scan(&columns).Error; err != nil {
			continue
		}
		for _, col := range columns {
			if col != timeRepairColumns[0] && col != timeRepairColumns[1] {
				continue
			}
			// 表名/列名来自 sqlite_master 自身元数据，非用户输入，可安全拼接。
			if repaired := repairTimeColumn(table, col); repaired > 0 {
				logger.SugaredLogger.Infof("时间格式修复: %s.%s 已修复 %d 行", table, col, repaired)
				totalRepaired += repaired
				touchedFields++
			}
		}
	}
	if totalRepaired > 0 {
		logger.SugaredLogger.Infof("时间格式修复完成: 共修复 %d 行（%d 个表字段），旧版驱动默认时间格式已全部转为可解析格式",
			totalRepaired, touchedFields)
	}
}

// repairTimeColumn 修复单个表列的两种污染格式，返回修复行数。
// 先修带时区名的 10 字符后缀（" +0800 CST"），再修无时区名的 6 字符后缀（" +0800"），
// 两者的 GLOB 结尾互不重叠（变体 2 结尾必须以数字收尾），顺序无关。
func repairTimeColumn(table, col string) int64 {
	repaired := int64(0)

	// 变体 1："… +HHMM NAME"（末 10 字符）→ "…+HH:MM"
	var cnt1 int64
	if err := Dao.Raw(`SELECT count(*) FROM "` + table + `" WHERE "` + col + `" GLOB ?`,
		legacyGlobNamed).Scan(&cnt1).Error; err == nil && cnt1 > 0 {
		err := Dao.Exec(`UPDATE "` + table + `" SET "` + col + `" = ` +
			// 裁掉末 10 字符 " +HHMM NAME"，重排为 +HH:MM（substr 为 1-based）：
			// 末 10 字符布局 [L-9]=' ' [L-8]=符号 [L-7..L-6]=HH [L-5..L-4]=MM [L-3]=' ' [L-2..L]=NAME
			`substr("` + col + `", 1, length("` + col + `") - 10) || substr("` + col + `", length("` + col + `") - 8, 1) || substr("` + col + `", length("` + col + `") - 7, 2) || ':' || substr("` + col + `", length("` + col + `") - 5, 2) ` +
			`WHERE "` + col + `" GLOB ?`,
			legacyGlobNamed).Error
		if err != nil {
			logger.SugaredLogger.Warnf("时间格式修复: %s.%s 变体1(带时区名)修复失败: %v", table, col, err)
		} else {
			repaired += cnt1
		}
	}

	// 变体 2："… +HHMM"（末 6 字符）→ "…+HH:MM"
	var cnt2 int64
	if err := Dao.Raw(`SELECT count(*) FROM "` + table + `" WHERE "` + col + `" GLOB ?`,
		legacyGlobNumeric).Scan(&cnt2).Error; err == nil && cnt2 > 0 {
		err := Dao.Exec(`UPDATE "` + table + `" SET "` + col + `" = ` +
			// 裁掉末 6 字符 " +HHMM"，重排为 +HH:MM（substr 为 1-based）：
			// 末 6 字符布局 [L-5]=' ' [L-4]=符号 [L-3..L-2]=HH [L-1..L]=MM
			`substr("` + col + `", 1, length("` + col + `") - 6) || substr("` + col + `", length("` + col + `") - 4, 1) || substr("` + col + `", length("` + col + `") - 3, 2) || ':' || substr("` + col + `", length("` + col + `") - 1, 2) ` +
			`WHERE "` + col + `" GLOB ?`,
			legacyGlobNumeric).Error
		if err != nil {
			logger.SugaredLogger.Warnf("时间格式修复: %s.%s 变体2(无时区名)修复失败: %v", table, col, err)
		} else {
			repaired += cnt2
		}
	}
	return repaired
}
