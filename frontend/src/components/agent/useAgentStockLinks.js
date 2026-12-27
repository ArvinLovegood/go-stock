import { nextTick, ref, watch } from 'vue'
import { GetFollowList } from '../../../wailsjs/go/main/StockService'
import { useKlineModalFit } from '../kline/useKlineModalFit'
import { resolveStockName, loadAllStockNameMap } from '../kline/stockName'

export function useAgentStockLinks({ message, followListRaw }) {
function onMdHtmlChanged(rootEl) {
  nextTick(() => {
    // 限定在触发本次渲染的消息组内处理，避免流式期间反复全量扫描历史消息导致卡顿
    const scope = rootEl && typeof rootEl.querySelectorAll === 'function' ? rootEl : null
    const codeBlocks = scope
      ? scope.querySelectorAll('.md-editor-code-block')
      : document.querySelectorAll('.msg-markdown .md-editor-code-block')
    codeBlocks.forEach(block => {
      if (block.querySelector('.code-collapse-btn')) return
      const codeEl = block.querySelector('code')
      if (!codeEl) return
      const lang = (codeEl.className || '').toLowerCase()
      const isJson = lang.includes('json') || lang.includes('language-json')
      const text = codeEl.textContent || ''
      const lineCount = text.split('\n').length
      if (!isJson && lineCount <= 8) return

      block.classList.add('code-collapsed')
      const btn = document.createElement('span')
      btn.className = 'code-collapse-btn'
      btn.textContent = '展开'
      btn.addEventListener('click', (e) => {
        e.stopPropagation()
        const collapsed = block.classList.toggle('code-collapsed')
        btn.textContent = collapsed ? '展开' : '收起'
      })
      block.appendChild(btn)
    })
    linkifyStocksInPreview(scope)
  })
}

// ===== 股票代码/名称识别与可点击链接 =====
const klineModalShow = ref(false)
const klineCode = ref('')
const klineName = ref('')
/** 自选股票 名称 → 内部代码 映射，用于 AI 输出中识别股票名称 */
const followListNameMap = ref(new Map())
/** 全量股票 名称 → 代码 映射（本地股票库：A股/指数/港股/美股），AI 输出中的任意已知股票名称都可点击 */
const allStockNameMap = ref(new Map())
/** 代码 → 名称反向映射：把 nameForCode 的 O(N) 线性扫描降为 O(1)，自选优先 */
const followCodeToName = new Map()
const allCodeToName = new Map()
/** 名称匹配器缓存：进程内全量名称集合格式固定，仅当两个名称映射大小变化时重建 */
let nameMatcherCache = null

// K 线弹窗尺寸与图表高度自适应：与全站其他 K 线弹窗统一
const klineWrapRef = ref(null)
function onKlineWrap(el) {
  klineWrapRef.value = el
}
const { chartHeight: klineChartHeight, attach: attachKlineFit, detach: detachKlineFit } = useKlineModalFit(klineWrapRef)
watch(klineModalShow, (v) => {
  if (v) {
    attachKlineFit()
    return
  }
  detachKlineFit()
})

// 匹配股票代码：带显式前缀/后缀的代码（高置信度）+ 6位 A 股代码（首位 6/0/3/8/9）
// 注意：\d{6}\.(?:SH|SZ|BJ) 必须排在 [60389]\d{5} 之前，否则会先匹配纯数字部分
// i 标志：大小写形式都能命中（000721.SZ / 000721.sz / SZ000721 等），下游 toEastMoneyCode 统一归一化
const STOCK_CODE_REGEX = /\b(?:(?:sh|sz|bj)\d{6}|\d{6}\.(?:SH|SZ|BJ)|hk\d{4,5}|\d{4,5}\.HK|gb_[a-zA-Z]{1,6}|[A-Z]{1,6}\.US|\d{4,6}\.CSI|100\.[A-Z]+|[60389]\d{5})\b/gi

/** 将各类股票代码归一化为东方财富格式（如 600519.SH / 00700.HK / AAPL.US），与 stock.vue 一致 */
function toEastMoneyCode(code) {
  if (!code) return ''
  const c = String(code).trim()
  if (/\.(SH|SZ|BJ|HK|US|SS|CSI)$/i.test(c)) return c.toUpperCase()
  if (/^100\.[A-Za-z]+$/.test(c)) return c.toUpperCase()
  const lower = c.toLowerCase()
  if (lower.startsWith('sh')) return lower.slice(2) + '.SH'
  if (lower.startsWith('sz')) return lower.slice(2) + '.SZ'
  if (lower.startsWith('bj')) return lower.slice(2) + '.BJ'
  if (lower.startsWith('hk')) return lower.slice(2).toUpperCase() + '.HK'
  if (lower.startsWith('us')) return lower.slice(2).toUpperCase() + '.US'
  if (lower.startsWith('gb_')) return lower.slice(3).toUpperCase() + '.US'
  if (/^\d+$/.test(c)) {
    const d = c[0]
    if (d === '6') return c + '.SH'
    if (d === '0' || d === '3') return c + '.SZ'
    if (d === '8' || d === '9') return c + '.BJ'
    return c + '.SZ'
  }
  if (/^[a-zA-Z]+$/.test(c)) return c.toUpperCase() + '.US'
  return ''
}

/** 从正则匹配的字符串中提取用于 toEastMoneyCode 的输入 */
function parseStockCodeMatch(matched) {
  return matched.trim()
}

/** 根据代码反查股票名称（自选列表优先，其次全量股票库）：反向 Map O(1) 查找 */
function nameForCode(code) {
  return followCodeToName.get(code) || allCodeToName.get(code) || ''
}

/** 名称 → 代码：自选列表优先，其次全量股票库 */
function codeForName(name) {
  return followListNameMap.value.get(name) || allStockNameMap.value.get(name) || ''
}

/** 加载全量股票名称映射，完成后对已渲染消息补做股票名称链接 */
async function loadAllStockNames() {
  try {
    const map = await loadAllStockNameMap()
    if (map.size && map.size !== allStockNameMap.value.size) {
      allStockNameMap.value = map
      // 同步构建代码→名称反向映射（自选优先，此处不覆盖已存在的项）
      for (const [name, code] of map) {
        if (code && !allCodeToName.has(code)) allCodeToName.set(code, name)
      }
      nameMatcherCache = null
      scheduleGlobalLinkify()
    }
  } catch (_) {
    // 静默失败：识别降级为仅自选列表 + 代码规则
  }
}

// 一次性全量回填（自选/全量名称映射加载完成后）走防抖，避免启动/切会话时多触发叠加。
// 幂等：仅在名称映射签名真正变化后才全文档重扫；相同签名（重复调度）直接跳过。
let globalLinkifyTimer = null
let lastLinkifySig = ''
function scheduleGlobalLinkify() {
  const sig = `${followListNameMap.value.size}:${allStockNameMap.value.size}`
  if (sig === lastLinkifySig) return
  if (globalLinkifyTimer) clearTimeout(globalLinkifyTimer)
  globalLinkifyTimer = setTimeout(() => {
    globalLinkifyTimer = null
    lastLinkifySig = sig
    linkifyStocksInPreview(null)
  }, 300)
}

/** 构建名称匹配器：按首字符分桶，桶内按长度降序（最长优先）。
 *  相比「每个字符位置 substr 出 2~maxLen 各长度再查 Set」（每位置数十次临时字符串分配），
 *  首字符分桶后每位置只需一次 Map 查桶 + 桶内少量名称的 startsWith，
 *  中文股票名首字符高度分散（每桶通常几个），大幅减少大会话全文档扫描的 CPU 开销。 */
function buildNameMatcher(maps) {
  const byFirst = new Map()
  for (const map of maps) {
    for (const name of map.keys()) {
      if (name && name.length >= 2) {
        const first = name[0]
        let bucket = byFirst.get(first)
        if (!bucket) { bucket = []; byFirst.set(first, bucket) }
        bucket.push(name)
      }
    }
  }
  if (!byFirst.size) return null
  for (const bucket of byFirst.values()) bucket.sort((a, b) => b.length - a.length)
  return { byFirst }
}

/** 获取缓存的名称匹配器：映射大小未变化时直接复用，避免流式渲染期间反复重建 */
function getNameMatcher() {
  const followSize = followListNameMap.value.size
  const allSize = allStockNameMap.value.size
  if (nameMatcherCache && nameMatcherCache.followSize === followSize && nameMatcherCache.allSize === allSize) {
    return nameMatcherCache.matcher
  }
  const matcher = buildNameMatcher([followListNameMap.value, allStockNameMap.value])
  nameMatcherCache = { followSize, allSize, matcher }
  return matcher
}

/**
 * 从 text 的 from 位置起做最长优先名称匹配，命中返回 {name, length}，否则 null。
 * 纯英文/数字名称（如 AAPL、TCL）要求前后不是字母数字，避免误命中英文单词片段
 */
function findNameAt(matcher, text, from) {
  const bucket = matcher.byFirst.get(text[from])
  if (!bucket) return null
  for (const name of bucket) {
    if (!text.startsWith(name, from)) continue
    const l = name.length
    if (/^[A-Za-z0-9]+$/.test(name)) {
      const prev = from > 0 ? text[from - 1] : ''
      const next = from + l < text.length ? text[from + l] : ''
      if (/[A-Za-z0-9]/.test(prev) || /[A-Za-z0-9]/.test(next)) continue
    }
    return { name, length: l }
  }
  return null
}

/** 加载自选列表，构建 名称 → 代码 映射，用于识别 AI 输出中的股票名称；同时保留原始列表供 @引用 展开 */
async function loadFollowListForLinks() {
  try {
    const list = await GetFollowList(0)
    followListRaw.value = Array.isArray(list) ? list : []
    const map = new Map()
    ;(list || []).forEach(item => {
      const name = item.Name || item.StockName || item.stockName || ''
      const code = item.StockCode || item.stockCode || ''
      if (name && code && name.length >= 2) {
        map.set(name, code)
      }
    })
    followListNameMap.value = map
    // 同步构建代码→名称反向映射（自选优先，先写入）
    for (const [name, code] of map) {
      if (code && !followCodeToName.has(code)) followCodeToName.set(code, name)
    }
    nameMatcherCache = null
    // 全量股票名称映射（本地股票库）加载完成后补做一次链接；两者先后到达各自触发
    loadAllStockNames()
    // 自选列表加载完成后，对已渲染的消息补做一次股票名称链接（防抖全量回填）
    scheduleGlobalLinkify()
  } catch (_) {
    // 静默失败
  }
}

/** 打开多周期 K 线模态框；名称缺省时从本地股票库反查补全（弹窗标题展示用） */
async function openStockKline(rawCode, name) {
  const em = toEastMoneyCode(rawCode)
  if (!em) {
    message.warning('当前代码暂不支持K线图')
    return
  }
  klineCode.value = em
  klineName.value = name || (await resolveStockName(em))
  klineModalShow.value = true
}

/** 扫描 MdPreview 渲染后的文本节点，将股票代码/名称替换为可点击 <a> 标签。
 * 传入 scopeRoot（消息组根元素）时仅扫描该组——流式渲染高频触发的路径；
 * 不传时全量扫描当前会话渲染出的所有消息（仅用于一次性回填，调用方需防抖） */
function linkifyStocksInPreview(scopeRoot) {
  const previews = scopeRoot && typeof scopeRoot.querySelectorAll === 'function'
    ? scopeRoot.querySelectorAll('.msg-markdown .md-editor-preview')
    : document.querySelectorAll('.msg-markdown .md-editor-preview')
  if (!previews.length) return

  // 名称匹配器：自选列表优先，其次全量股票库（A股/指数/港股/美股），最长优先匹配
  const nameMatcher = getNameMatcher()

  previews.forEach(preview => {
    const walker = document.createTreeWalker(
      preview,
      NodeFilter.SHOW_TEXT,
      {
        acceptNode(node) {
          if (!node.nodeValue || !node.nodeValue.trim()) {
            return NodeFilter.FILTER_REJECT
          }
          let el = node.parentNode
          while (el && el !== preview) {
            const tag = el.tagName ? el.tagName.toLowerCase() : ''
            // 跳过链接、代码块、pre 内的文本
            if (tag === 'a' || tag === 'code' || tag === 'pre' || tag === 'script' || tag === 'style') {
              return NodeFilter.FILTER_REJECT
            }
            // 跳过已注入的 stock-link 内部文本
            if (el.classList && el.classList.contains('stock-link')) {
              return NodeFilter.FILTER_REJECT
            }
            el = el.parentNode
          }
          return NodeFilter.FILTER_ACCEPT
        }
      }
    )

    const textNodes = []
    while (walker.nextNode()) {
      textNodes.push(walker.currentNode)
    }

    for (const textNode of textNodes) {
      linkifyTextNode(textNode, nameMatcher)
    }

    // 处理 md-editor-v3 linkify 自动生成的 <a> 链接（如 600114.SH 被识别为域名）
    // 这些链接的 textContent 就是股票代码，href 为 http://代码 或代码本身
    const autoLinks = preview.querySelectorAll('a:not(.stock-link)')
    autoLinks.forEach(a => {
      const text = (a.textContent || '').trim()
      if (!text) return
      STOCK_CODE_REGEX.lastIndex = 0
      const match = STOCK_CODE_REGEX.exec(text)
      if (!match || match[0] !== text) return
      // 仅处理 linkify 自动链接（href 为代码本身或 http://代码），保留用户真实 markdown 链接
      // 注意：linkify-it 生成 href 时会把域名转成小写（000721.SZ → http://000721.sz），
      // 必须大小写不敏感比较，否则 .SZ/.SH 形式的代码链接会被当成真实外链漏掉
      const href = (a.getAttribute('href') || '').replace(/\/+$/, '').toLowerCase()
      const code = parseStockCodeMatch(text)
      const textLower = text.toLowerCase()
      const isAutoLink = href === textLower || href === 'http://' + textLower || href === 'https://' + textLower
      if (!isAutoLink) return
      const name = nameForCode(code)
      a.classList.add('stock-link')
      a.dataset.code = code
      if (name) a.dataset.name = name
      a.removeAttribute('href')
      a.title = '点击查看 ' + text + ' K线图'
      a.addEventListener('click', (e) => {
        e.preventDefault()
        e.stopPropagation()
        openStockKline(code, name)
      })
    })
  })
}

/** 将单个文本节点中的股票代码/名称替换为 <a> 标签 */
function linkifyTextNode(textNode, nameMatcher) {
  const text = textNode.nodeValue
  if (!text) return

  const matches = []

  STOCK_CODE_REGEX.lastIndex = 0
  let m
  while ((m = STOCK_CODE_REGEX.exec(text)) !== null) {
    const matched = m[0]
    const code = parseStockCodeMatch(matched)
    matches.push({
      index: m.index,
      length: matched.length,
      text: matched,
      code,
      name: nameForCode(code)
    })
  }

  if (nameMatcher) {
    for (let i = 0; i < text.length - 1;) {
      const hit = findNameAt(nameMatcher, text, i)
      if (hit) {
        const code = codeForName(hit.name)
        if (code) {
          matches.push({
            index: i,
            length: hit.length,
            text: hit.name,
            code,
            name: hit.name
          })
          i += hit.length
          continue
        }
      }
      i++
    }
  }

  if (matches.length === 0) return

  // 按位置排序，去除重叠（保留先出现的）
  matches.sort((a, b) => a.index - b.index)
  const filtered = []
  let lastEnd = -1
  for (const match of matches) {
    if (match.index >= lastEnd) {
      filtered.push(match)
      lastEnd = match.index + match.length
    }
  }

  // 用 DocumentFragment 替换原文本节点：保留纯文本 + 插入 <a> 链接
  const fragment = document.createDocumentFragment()
  let lastIdx = 0
  for (const match of filtered) {
    if (match.index > lastIdx) {
      fragment.appendChild(document.createTextNode(text.slice(lastIdx, match.index)))
    }
    const a = document.createElement('a')
    a.className = 'stock-link'
    a.textContent = match.text
    a.dataset.code = match.code
    if (match.name) a.dataset.name = match.name
    a.title = '点击查看 ' + match.text + ' K线图'
    a.addEventListener('click', (e) => {
      e.preventDefault()
      e.stopPropagation()
      openStockKline(match.code, match.name)
    })
    fragment.appendChild(a)
    lastIdx = match.index + match.length
  }
  if (lastIdx < text.length) {
    fragment.appendChild(document.createTextNode(text.slice(lastIdx)))
  }

  textNode.parentNode.replaceChild(fragment, textNode)
}

  return {
    klineModalShow,
    klineCode,
    klineName,
    klineWrapRef,
    onKlineWrap,
    klineChartHeight,
    STOCK_CODE_REGEX,
    parseStockCodeMatch,
    nameForCode,
    onMdHtmlChanged,
    scheduleGlobalLinkify,
    loadFollowListForLinks,
    openStockKline,
  }
}
