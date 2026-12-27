import MarkdownIt from 'markdown-it'
import DOMPurify from 'dompurify'

// 裸图片链接：标准图片扩展名 URL、scdn.io 免费图床、doubaocdn 表情包直链（无扩展名但确定是图片）
const BARE_IMG_RE = /(?<!\()(https?:\/\/[^\s"<>]+?\.(?:png|jpe?g|gif|webp)(?:\?[^\s]*)?|https?:\/\/img\.scdn\.io[^\s"<>]+|https?:\/\/aka\.doubaocdn\.com\/s\/[A-Za-z0-9]+)/gi
const mdRenderer = new MarkdownIt({ html: false, linkify: true, breaks: true })

/** 对 sanitize 后的 HTML 高亮 @提及：仅替换文本节点（避开标签/属性），插入受控的 mention span。
    支持含空格的昵称：多词昵称按最长优先整串匹配 @昵称，单 token 走正则并跳过已占用区间 */
function highlightMentions(html, names) {
  if (!names.size || !String(html).includes('@')) return html
  const doc = new DOMParser().parseFromString(html, 'text/html')
  const walker = doc.createTreeWalker(doc.body, NodeFilter.SHOW_TEXT)
  const nodes = []
  while (walker.nextNode()) nodes.push(walker.currentNode)
  const atRe = /@([\w\u4e00-\u9fa5][\w\u4e00-\u9fa5-]{0,31})/g
  for (const node of nodes) {
    const text = node.textContent
    if (!text.includes('@')) continue
    // 收集命中已知用户的区间：先多词昵称（长名优先防前缀截断），再单 token
    const ranges = []
    const multi = [...names].filter((n) => n.includes(' ')).sort((a, b) => b.length - a.length)
    for (const name of multi) {
      const needle = '@' + name
      let idx = 0
      while ((idx = text.indexOf(needle, idx)) !== -1) {
        ranges.push([idx, idx + needle.length])
        idx += needle.length
      }
    }
    let m
    atRe.lastIndex = 0
    while ((m = atRe.exec(text))) {
      const start = m.index
      const end = start + m[0].length
      if (ranges.some(([s, e]) => start < e && end > s)) continue
      if (names.has(m[1])) ranges.push([start, end])
    }
    if (!ranges.length) continue
    ranges.sort((a, b) => a[0] - b[0])
    const frag = doc.createDocumentFragment()
    let last = 0
    for (const [start, end] of ranges) {
      if (start < last) continue
      frag.appendChild(doc.createTextNode(text.slice(last, start)))
      const span = doc.createElement('span')
      span.className = 'danmu-mention'
      span.textContent = text.slice(start, end)
      frag.appendChild(span)
      last = end
    }
    frag.appendChild(doc.createTextNode(text.slice(last)))
    node.replaceWith(frag)
  }
  return doc.body.innerHTML
}

export function createDanmuMarkdown(getMentionNames) {
  // 引用前缀行内的机器标记：[msg:<id>]（渲染前从原文剥离，渲染后记到首个 blockquote 的 data-quote-id）
  function renderDanmuMarkdown(text) {
    let raw = String(text || '')
    let quoteId = ''
    const lines = raw.split('\n')
    for (let i = 0; i < lines.length; i++) {
      if (/^\s*>\s*引用 /.test(lines[i]) && /\[msg:([^\]\s]+)\]\s*$/.test(lines[i])) {
        quoteId = lines[i].match(/\[msg:([^\]\s]+)\]/)[1]
        lines[i] = lines[i].replace(/\s*\[msg:[^\]\s]+\]\s*$/, '')
        break
      }
    }
    if (quoteId) raw = lines.join('\n')
    // 裸图片链接（未写 markdown 图片语法）转换为图片，排除已在链接/图片括号内的 URL 防止二次包裹
    const withImgs = raw.replace(BARE_IMG_RE, (m) => `![](${m})`)
    let html = highlightMentions(DOMPurify.sanitize(mdRenderer.render(withImgs)), getMentionNames())
    if (quoteId) {
      // 引用前缀永远是消息的第一个元素 → 首个 blockquote 即引用块
      const doc = new DOMParser().parseFromString(html, 'text/html')
      const bq = doc.querySelector('blockquote')
      if (bq) {
        bq.dataset.quoteId = quoteId
        html = doc.body.innerHTML
      }
    }
    return html
  }
  return { renderDanmuMarkdown }
}
