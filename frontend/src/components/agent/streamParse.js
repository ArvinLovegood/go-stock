// Agent 流式文本解析工具（纯函数，无状态）
// 从 FloatingAgentAssistant.vue 拆出：把 [STEP] 文本标记与模型输出文本
// 解析为结构化的任务清单/步骤数据。

/**
 * Parses a [STEP] task-list snapshot emitted by the agent.
 * @param {string} text - Raw step text from the agent stream.
 * @returns {{text: string, status: 'completed'|'in_progress'|'pending'}[]|null}
 * Returns null when the text is not a recognized checklist or contains no items.
 */
export function parseTodosSnapshot(text) {
  if (!text) return null
  const trimmed = text.replace(/^📝\s*/, '').trim()
  if (!/^任务清单更新|^任务规划|^计划[:：]/.test(trimmed)) return null
  const lines = trimmed.split('\n').map(l => l.trim()).filter(Boolean)
  const items = []
  for (const line of lines.slice(1)) {
    let m
    if ((m = line.match(/^✅\s*(.+)$/))) {
      items.push({ text: m[1].trim(), status: 'completed' })
    } else if ((m = line.match(/^🔄\s*(.+?)(?:（进行中）)?$/))) {
      items.push({ text: m[1].trim(), status: 'in_progress' })
    } else if ((m = line.match(/^⏳\s*(.+)$/))) {
      items.push({ text: m[1].trim(), status: 'pending' })
    } else if ((m = line.match(/^\d+[.、)）]\s*(.+)$/))) {
      items.push({ text: m[1].trim(), status: 'pending' })
    }
  }
  return items.length > 0 ? items : null
}

/**
 * Extracts the latest PlanExecute checklist from accumulated content.
 *
 * The model may emit multiple snapshots while one task is in progress.
 * This function keeps only the final contiguous checklist so stale items and
 * statuses from earlier snapshots do not leak into the active task list.
 * @param {string} raw - Accumulated assistant content.
 * @returns {{text: string, status: 'pending'|'in_progress'|'completed'}[]|null}
 */
export function extractPlanChecklist(raw) {
  if (!raw) return null
  const re = /^-\s*\[\d+\]\s*(.+?)\s*\[(pending|in_progress|completed)\]\s*$/
  let latest = null
  let cur = []
  for (const line of raw.split('\n')) {
    const m = line.match(re)
    if (m) {
      cur.push({ text: m[1], status: m[2] })
    } else if (cur.length > 0) {
      if (cur.length >= 2) latest = cur
      cur = []
    }
  }
  if (cur.length >= 2) latest = cur
  return latest
}

/**
 * Converts a JSON step payload into a numbered display list.
 * @param {string} text - Plain text or JSON containing a step array/object.
 * @returns {string[]} Numbered steps, or the original text in a one-item array.
 */
export function parseStepText(text) {
  if (!text) return [text]
  const trimmed = text.trim()
  if (!trimmed.startsWith('{') && !trimmed.startsWith('[')) return [text]
  try {
    const obj = JSON.parse(trimmed)
    if (Array.isArray(obj)) {
      return obj.map((item, i) => `${i + 1}. ${typeof item === 'string' ? item : JSON.stringify(item)}`)
    }
    if (typeof obj === 'object' && obj !== null) {
      const steps = obj.steps || obj.step || obj.plan || obj.items || obj.list
      if (Array.isArray(steps)) {
        return steps.map((item, i) => `${i + 1}. ${typeof item === 'string' ? item : JSON.stringify(item)}`)
      }
      const entries = Object.entries(obj)
      if (entries.length > 0) {
        return entries.map(([k, v]) => `${k}: ${typeof v === 'string' ? v : JSON.stringify(v)}`)
      }
    }
    return [text]
  } catch {
    return [text]
  }
}
