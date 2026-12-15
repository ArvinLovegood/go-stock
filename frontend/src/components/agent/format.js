// Agent 消息文本格式化工具（纯函数，无状态）
// 从 FloatingAgentAssistant.vue 拆出：负责 AI 输出的 markdown 清洗、
// 内嵌 JSON 深度报告提取、XSS 消毒。

import DOMPurify from 'dompurify'

// AI 输出属不可信输入：所有 MdPreview 渲染前经 DOMPurify 消毒，拦截脚本注入/onerror 等 XSS 载荷
// 通过 afterSanitizeAttributes 钩子为输出中的所有 <a>（markdown 链接 + linkify 自动链接）统一加上
// target="_blank"，配合 main.js 的全局外链点击委托在系统浏览器新窗口打开
let anchorTargetHookInstalled = false
function ensureAnchorTargetHook() {
  if (anchorTargetHookInstalled) return
  anchorTargetHookInstalled = true
  DOMPurify.addHook('afterSanitizeAttributes', (node) => {
    if (node.tagName !== 'A' || !node.hasAttribute('href')) return
    node.setAttribute('target', '_blank')
    node.setAttribute('rel', 'noopener noreferrer')
  })
}

export function sanitizeMd(html) {
  ensureAnchorTargetHook()
  return DOMPurify.sanitize(html, {
    USE_PROFILES: { html: true, svg: true, svgFilters: true },
    ADD_ATTR: ['target']
  })
}

// 工具元数据标记（后端 wrapToolResultMetadata 注入：[as_of=...] [observed_at=...]
// [source=...] [tool=...] [status=...]），仅供模型内部判断数据时效与来源。
// 模型偶尔会把这些标记抄进回答正文，渲染/导出前统一清除，避免暴露给用户。
const TOOL_META_MARKER_RE = /(?:\[(?:as_of|observed_at|source|tool|status)=[^\]\n]*\]\s*)+/g
export function stripToolMetaMarkers(text) {
  if (!text) return text
  return text.replace(TOOL_META_MARKER_RE, '')
}

// 主入口：清洗原始 markdown 文本（修行距/行内标题），并抽出内嵌 ```json``` 中的深度报告
export function formatMarkdown(content) {
  if (!content) return { content: '', jsonMarkdown: '' }

  const { content: cleaned, jsonMarkdown } = extractJsonMarkdown(stripToolMetaMarkers(content))

  let inCodeBlock = false
  const lines = cleaned.split('\n')
  const result = []

  for (let i = 0; i < lines.length; i++) {
    let line = lines[i]
    const trimmed = line.replace(/^[\t ]+/, '')

    if (trimmed.startsWith('```')) {
      inCodeBlock = !inCodeBlock
      if (!inCodeBlock) {
        result.push(trimmed)
        continue
      }
    }

    if (inCodeBlock) {
      result.push(line)
      continue
    }

    if (trimmed !== line && trimmed !== '') {
      line = trimmed
    }

    if (i > 0 && isBlockElement(trimmed)) {
      const prev = result.length > 0 ? result[result.length - 1] : ''
      if (prev !== '' && !isBlockElement(prev.replace(/^[\t ]+/, ''))) {
        result.push('')
      }
    }

    line = splitInlineHeading(line)

    result.push(line)
  }

  return {
    content: repairModelTables(result),
    jsonMarkdown
  }
}

// ===== 模型表格修复 =====
// 模型（尤其 deepseek）输出的表格常见几种 GFM 不认的形态，聊天里显示成带 | 的原始文本：
// 1. 缺表头分隔行 | --- |（按表头列数补一行）
// 2. 分隔行用全角破折号/空格分隔（— — -、- - -）→ 统一归一化
// 3. 表格行之间夹空行（模型"美化"输出）→ GFM 按普通文本渲染，需合并
// 4. 用全角竖线 ｜ 做分隔 → 归一化成半角 |

// 分隔行单元格：只允许冒号/横线/空格变体，且至少含一个横线（兼容 "----"、"- - -"、"—— ——"、":---:"）
const SEP_CELL_RE = /^\s*:?[\s\-–—－]*[-–—－][\s\-–—－]*:?\s*$/

function isSeparatorRow(trimmedLine) {
  const cells = trimmedLine.replace(/^\|/, '').replace(/\|$/, '').split('|')
  return cells.length > 0 && cells.every(c => SEP_CELL_RE.test(c))
}

// 分隔行归一化：全角破折号→半角、去掉单元格内空格，保证 "| --- |" 形态
function normalizeSeparatorRow(trimmedLine) {
  const cells = trimmedLine.replace(/^\|/, '').replace(/\|$/, '').split('|')
    .map(c => c.replace(/[\s–—－]/g, ''))
  return '| ' + cells.map(c => (c === '' || !/-/.test(c)) ? '---' : c).join(' | ') + ' |'
}

// 合并表格区块：从表头行起收集连续管道行（允许行间夹空行），输出为无空行的紧凑表格；
// 空行后的分隔行视为新表格开始（截断当前区块），避免把相邻两个表粘成一个
function repairModelTables(lines) {
  const out = []
  let inCodeBlock = false
  let i = 0
  while (i < lines.length) {
    const line = lines[i]
    const trimmed = line.replace(/^[\t ]+/, '')

    if (trimmed.startsWith('```')) inCodeBlock = !inCodeBlock
    if (inCodeBlock) {
      out.push(line)
      i++
      continue
    }

    if (!trimmed.startsWith('|')) {
      // 全角竖线归一：一行内出现 3 次以上视为表格行
      out.push((trimmed.match(/｜/g) || []).length >= 3 ? line.replace(/｜/g, '|') : line)
      i++
      continue
    }

    // 找表头后的下一个非空行（允许表头与分隔行之间夹空行）
    let j = i + 1
    while (j < lines.length && lines[j].trim() === '') j++
    const jTrim = j < lines.length ? lines[j].replace(/^[\t ]+/, '') : ''

    const headerIsSep = isSeparatorRow(trimmed)
    const hasSep = headerIsSep || (jTrim.startsWith('|') && isSeparatorRow(jTrim))

    if (!hasSep) {
      out.push(line)
      // 缺分隔行：下一行是管道行（数据行）时按表头列数补一行
      const prevOutIsPipe = out.length >= 2 && out[out.length - 2].replace(/^[\t ]+/, '').startsWith('|')
      if (jTrim.startsWith('|') && !isSeparatorRow(jTrim) && !prevOutIsPipe) {
        const cols = trimmed.replace(/^\|/, '').replace(/\|$/, '').split('|').length
        if (cols >= 2) {
          out.push('| ' + Array(cols).fill('---').join(' | ') + ' |')
        }
      }
      i++
      continue
    }

    // 收集表格区块：跳过行间空行，遇到非管道行或新表格开始结束
    const rows = []
    let sawSep = false
    let blanks = 0
    let k = i
    while (k < lines.length) {
      const t = lines[k].replace(/^[\t ]+/, '')
      if (t === '') { blanks++; k++; continue }
      if (!t.startsWith('|')) break
      // 空行后的管道行，若其后的非空行是分隔行 → 这是一个新表格的表头，当前区块到此为止
      if (rows.length > 0 && blanks > 0) {
        let m = k + 1
        while (m < lines.length && lines[m].trim() === '') m++
        const mTrim = m < lines.length ? lines[m].replace(/^[\t ]+/, '') : ''
        if (mTrim.startsWith('|') && isSeparatorRow(mTrim)) break
      }
      const tIsSep = isSeparatorRow(t)
      if (tIsSep && sawSep) break // 新表格开始
      if (tIsSep) {
        sawSep = true
        rows.push(normalizeSeparatorRow(t))
      } else {
        rows.push(t)
      }
      blanks = 0
      k++
    }
    out.push(...rows)
    // 区块结束补一行空行：否则紧跟着的下一个表格会被 markdown-it 并入本表的表体
    if (k < lines.length) out.push('')
    i = k
  }
  return out.join('\n')
}

export function hasMarkdownContent(str) {
  if (!str || typeof str !== 'string') return false
  return /(^|\n)\s*#{1,6}\s/.test(str) ||
    /(^|\n)\s*\|/.test(str) ||
    /(^|\n)\s*---/.test(str) ||
    /(^|\n)\s*[-*+]\s/.test(str) ||
    /(^|\n)\s*>\s/.test(str) ||
    /(^|\n)\s*```/.test(str)
}

export function extractMarkdownFromJson(obj) {
  if (typeof obj === 'string') return obj
  if (Array.isArray(obj)) {
    const items = obj.map(item => typeof item === 'string' ? item : JSON.stringify(item, null, 2))
    return items.join('\n\n')
  }
  if (typeof obj === 'object' && obj !== null) {
    for (const key of ['response', 'content', 'text', 'result', 'answer', 'message', 'output']) {
      if (obj[key] != null) {
        const val = obj[key]
        if (typeof val === 'string' && hasMarkdownContent(val)) return val
        if (typeof val === 'object') {
          const extracted = extractMarkdownFromJson(val)
          if (extracted) return extracted
        }
      }
    }
    const values = Object.values(obj).filter(v => typeof v === 'string' && hasMarkdownContent(v))
    if (values.length > 0) return values.join('\n\n')
    const strValues = Object.values(obj).filter(v => typeof v === 'string')
    if (strValues.length > 0) return strValues.join('\n\n')
  }
  return null
}

// 扫描正文中的 {...} JSON 块：可提取出 markdown 的移入深度报告区，其余保留为 json 代码块
export function extractJsonMarkdown(content) {
  if (!content) return { content: '', jsonMarkdown: '' }
  const cleaned = []
  const jsonParts = []
  let i = 0
  const len = content.length
  let inCodeBlock = false

  while (i < len) {
    if (content.substring(i, i + 3) === '```') {
      inCodeBlock = !inCodeBlock
      cleaned.push('```')
      i += 3
      continue
    }

    if (inCodeBlock) {
      cleaned.push(content[i])
      i++
      continue
    }

    if (content[i] === '{') {
      const end = findJsonEnd(content, i)
      if (end > i) {
        const jsonStr = content.substring(i, end + 1)
        try {
          const obj = JSON.parse(jsonStr)
          const md = extractMarkdownFromJson(obj)
          if (md) {
            jsonParts.push(md)
          } else {
            cleaned.push('\n\n```json\n' + jsonStr + '\n```\n\n')
          }
          i = end + 1
          continue
        } catch {}
      }
    }
    cleaned.push(content[i])
    i++
  }

  return {
    content: cleaned.join(''),
    jsonMarkdown: jsonParts.join('\n\n---\n\n')
  }
}

// 定位与 start 处 '{' 配对的 '}'（跳过字符串/转义，方括号需同步闭合）
export function findJsonEnd(content, start) {
  let depth = 0
  let bracketDepth = 0
  let inStr = false
  let escape = false
  for (let i = start; i < content.length; i++) {
    const ch = content[i]
    if (escape) { escape = false; continue }
    if (ch === '\\' && inStr) { escape = true; continue }
    if (ch === '"') { inStr = !inStr; continue }
    if (inStr) continue
    if (ch === '[') bracketDepth++
    else if (ch === ']') bracketDepth--
    else if (ch === '{') depth++
    else if (ch === '}') {
      depth--
      if (depth === 0 && bracketDepth === 0) return i
    }
  }
  return -1
}

// 行内出现的 "## 标题" 前补换行，避免标题被吞进段落
export function splitInlineHeading(line) {
  const match = line.match(/(#{1,6}\s+\S)/)
  if (!match) return line
  const idx = match.index
  if (idx === 0) return line
  const prefix = line.substring(0, idx)
  if (prefix.trim() === '') return line
  return prefix + '\n\n' + line.substring(idx)
}

// 判定是否为块级元素行（用于在块级元素前补空行）
export function isBlockElement(line) {
  if (!line || line.length === 0) return false
  if (line[0] === '#') return true
  if (line.startsWith('- ') || line.startsWith('* ') || line.startsWith('+ ')) return true
  if (line.startsWith('```')) return true
  if (line.startsWith('> ')) return true
  if (line.length >= 2 && line[0] >= '1' && line[0] <= '9' && line[1] === '.') return true
  if (line.startsWith('---') || line.startsWith('***') || line.startsWith('___')) return true
  if (line.startsWith('|')) return true
  return false
}
