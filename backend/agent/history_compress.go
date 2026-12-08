package agent

import (
	"github.com/cloudwego/eino/schema"
	"go-stock/backend/agent/compact"
)

// 组内压缩的分档参数。越靠近末尾的组越新，正文保留得越多。
const (
	compressRecentWindow = 2    // 视为「近期」的组数
	compressRecentTokens = 2000 // 近期组触发压缩的正文 token 门槛
	compressRecentBytes  = 8000 // 近期组的正文上限
	compressNearTokens   = 1000 // 次近组的门槛/上限
	compressNearBytes    = 4000
	compressOldTokens    = 300 // 早期组的门槛/上限
	compressOldBytes     = 2000
	compressMinBytes     = 600 // 多轮压缩后的正文下限
	compressRebuildToken = 500 // 重建时正文超过该 token 才真正压缩
)

// compressTierFor 按「距末尾几组」和「第几轮」选档位。
// 第二轮起把非近期组压到下限（compressMinBytes），给近期组腾空间。
func compressTierFor(distanceFromEnd, round int) (threshold, maxBytes int) {
	switch {
	case distanceFromEnd < compressRecentWindow:
		return compressRecentTokens, compressRecentBytes
	case distanceFromEnd < compressRecentWindow+2:
		if round > 1 {
			return compressNearTokens, compressMinBytes
		}
		return compressNearTokens, compressNearBytes
	default:
		if round > 1 {
			return compressOldTokens, compressMinBytes
		}
		return compressOldTokens, compressOldBytes
	}
}

// compressGroups 渐进压缩各组内的工具结果正文，返回新的组切片（不修改入参）。
//
// 只在超预算时动手，压到位就停：一轮压不够再来一轮，把早期组继续压向下限。
// 只换正文、不碰结构——assistant 的 tool_calls、tool 的配对关系、结论文本都原样保留，
// 因此压缩本身不会制造非法序列，压不动时上层可以安全地改用丢整组。
func compressGroups(groups []toolGroup, budget int) []toolGroup {
	if len(groups) == 0 {
		return groups
	}
	total := 0
	for _, g := range groups {
		total += g.tokens
	}
	if total <= budget {
		return groups
	}

	n := len(groups)
	current := make([]int, n) // 各组压缩后的 token
	touched := make([]bool, n)
	for i, g := range groups {
		current[i] = g.tokens
	}

	for round := 1; total > budget; round++ {
		improved := false
		for i := 0; i < n && total > budget; i++ {
			threshold, maxBytes := compressTierFor(n-1-i, round)
			// 已经压过且不高于本轮门槛：再压也压不出东西。
			if touched[i] && current[i] <= threshold {
				continue
			}
			newTokens := compressedGroupTokens(groups[i], current[i], threshold, maxBytes)
			touched[i] = true
			if newTokens >= current[i] {
				continue
			}
			total -= current[i] - newTokens
			current[i] = newTokens
			improved = true
		}
		if !improved {
			// 压不动了（正文已到下限，或全是短消息），剩下的交给上层丢整组。
			break
		}
	}

	changed := false
	for i := range groups {
		if touched[i] && current[i] < groups[i].tokens {
			changed = true
			break
		}
	}
	if !changed {
		return groups
	}

	out := make([]toolGroup, n)
	for i, g := range groups {
		if !touched[i] || current[i] >= g.tokens {
			out[i] = g
			continue
		}
		msgs := rebuildCompressedGroup(g, current[i])
		out[i] = toolGroup{messages: msgs, tokens: estimateMessagesTokens(msgs)}
	}
	return out
}

// compressedGroupTokens 估算把组内超过 threshold 的工具正文压到 maxBytes 之后的组 token。
// 压不动（没有超限正文、或压缩后反而更长）时返回 oldTokens。
func compressedGroupTokens(g toolGroup, oldTokens, threshold, maxBytes int) int {
	newTokens := oldTokens
	for _, msg := range g.messages {
		if msg.Role != schema.Tool || estimateTokens(msg.Content) <= threshold {
			continue
		}
		currentBytes := len(msg.Content)
		if currentBytes <= maxBytes {
			continue
		}
		compressed := compact.CompressText(msg.Content, maxBytes)
		estimate := oldTokens - estimateTokens(msg.Content) + estimateTokens(compressed)
		if estimate < newTokens {
			newTokens = estimate
		}
	}
	return newTokens
}

// rebuildCompressedGroup 按目标 token 比例重建组内的工具正文，保留 [as_of= 元数据头。
// 正文太短（≤ compressRebuildToken）的组不动，避免为省几十个 token 打散结构化数据。
func rebuildCompressedGroup(g toolGroup, targetTokens int) []*schema.Message {
	result := make([]*schema.Message, len(g.messages))
	for i, msg := range g.messages {
		if msg.Role == schema.Tool {
			metaLines, body := compact.SplitMetadataPrefix(msg.Content)
			if estimateTokens(body) > compressRebuildToken {
				currentBytes := len([]byte(body))
				ratio := float64(targetTokens) / float64(g.tokens)
				targetBytes := int(float64(currentBytes) * ratio)
				if targetBytes < compressMinBytes {
					targetBytes = compressMinBytes
				}
				if targetBytes < currentBytes {
					compressed := compact.CompressText(body, targetBytes)
					cp := *msg
					cp.Content = compact.JoinMetadataAndBody(metaLines, compressed+"\n\n[以上数据已智能压缩，保留了关键指标和结论]")
					result[i] = &cp
					continue
				}
			}
		}
		result[i] = msg
	}
	return result
}
