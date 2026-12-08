package agent

import (
	"context"
	"strings"

	"go-stock/backend/agent/compact"
)

func trimToolResult(ctx context.Context, content string, maxTokens int) string {
	if content == "" {
		return content
	}
	metaLines, body := compact.SplitMetadataPrefix(content)
	// 先无损压缩（Markdown 表 → CSV、JSON 去空白）。多数行情表压完即落在预算内，不必再截断。
	body = compact.Body(body)
	metaPrefix := compact.JoinMetadataAndBody(metaLines, "")
	metaTokens := estimateTokens(metaPrefix)
	bodyBudgetTokens := maxTokens - metaTokens
	if bodyBudgetTokens < 200 {
		bodyBudgetTokens = 200
	}
	if estimateTokens(body) <= bodyBudgetTokens {
		return compact.JoinMetadataAndBody(metaLines, body)
	}
	maxBodyBytes := int(float64(bodyBudgetTokens) * englishCharsPerToken * 0.8)
	if maxBodyBytes < 600 {
		maxBodyBytes = 600
	}
	// 表格/序列：按周聚合或等距抽样，保留首尾与数值，不用 LLM 摘要（摘要会丢掉价格序列）。
	fitted := compact.FitBody(body, maxBodyBytes)
	if len(fitted) <= maxBodyBytes || estimateTokens(fitted) <= bodyBudgetTokens {
		return compact.JoinMetadataAndBody(metaLines, fitted)
	}
	// 非结构化长文本才分层：
	//   - 中度超限：规则压缩；
	//   - 极度超限（> 2×预算）且不是 CSV 序列：调 LLM 摘要，失败再降级规则压缩。
	if estimateTokens(body) > 2*bodyBudgetTokens && !compact.LooksLikeTable(body) {
		if summarized := llmSummarizeToolResult(ctx, body); summarized != "" {
			return compact.JoinMetadataAndBody(metaLines, summarized)
		}
	}
	compressedBody := compact.CompressText(body, maxBodyBytes)
	if !strings.Contains(compressedBody, "已截断") && !strings.Contains(compressedBody, "省略") {
		compressedBody += "\n\n...(内容过长，已截断显示)"
	}
	return compact.JoinMetadataAndBody(metaLines, compressedBody)
}
