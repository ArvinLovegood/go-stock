package agent

import (
	"fmt"
	"go-stock/backend/db"
	"go-stock/backend/models"
	"time"
)

// prompt_snapshot_truncate.go — 存量提示词快照截断（一次性数据修复，幂等）。
//
// 背景：ai_recommend_stocks / ai_recommend_backtest 每行全量冗余存储
// system_prompt（约 11.4k 字符）与 user_prompt（约 8.1k 字符），生产库两表合计
// 约 1.9GB。快照仅用于归因展示（前 30 字符标签）与模板反查兜底，完整正文可由
// sys_prompt_id / user_prompt_id 引用模板表追溯，故截断到 PromptSnapshotMaxLen。
//
// 新写入已在落库前截断（auto_recommend_saver / data_tools_wrapper /
// tool_search_etf_stock）；本任务负责把存量超长行截断到位。模板反查
// （matchTemplateIDByContent）已兼容截断快照，截断后的 id=0 行仍可回填归因。
//
// 截断而非置空的原因：归因分组按快照文本聚合（promptLabel 取前 30 字符做标签），
// 置空会让所有历史记录塌缩为"(空)"一组、BestPrompt 归因失真；截断后同一模板的
// 快照前缀一致，分组保持稳定，体积同样回收约 95%。

// TruncateLegacyPromptSnapshots 分批截断两表四列的超长快照，返回处理的行数（列级累计）。
func TruncateLegacyPromptSnapshots() (int64, error) {
	var total int64
	for _, tc := range []struct{ table, column string }{
		{"ai_recommend_stocks", "system_prompt"},
		{"ai_recommend_stocks", "user_prompt"},
		{"ai_recommend_backtest", "system_prompt"},
		{"ai_recommend_backtest", "user_prompt"},
	} {
		n, err := truncateSnapshotColumn(tc.table, tc.column)
		if err != nil {
			return total, fmt.Errorf("truncate %s.%s: %w", tc.table, tc.column, err)
		}
		total += n
	}
	return total, nil
}

// truncateSnapshotColumn 单列分批 UPDATE：每批限量防止长事务持锁阻塞业务写入，
// 批间让出间隔。length/substr 对 text 按字符（UTF-8）计算，与 Go 侧
// TruncatePromptSnapshot 的 rune 截断口径一致。
func truncateSnapshotColumn(table, column string) (int64, error) {
	const batch = 5000
	var total int64
	for {
		res := db.Dao.Exec(fmt.Sprintf(
			"UPDATE %s SET %s = substr(%s, 1, %d) WHERE id IN (SELECT id FROM %s WHERE length(%s) > %d LIMIT %d)",
			table, column, column, models.PromptSnapshotMaxLen, table, column, models.PromptSnapshotMaxLen, batch))
		if res.Error != nil {
			return total, res.Error
		}
		n := res.RowsAffected
		total += n
		if n < batch {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	return total, nil
}
