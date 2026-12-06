// 更新通知里的 Release Notes 来自 GitHub，是 Markdown 文本。
// 统一在这里解析成 HTML 并经 DOMPurify 消毒，避免通知里直接显示 #、- 等原始标记。
import { h } from 'vue'
import MarkdownIt from 'markdown-it'
import { sanitizeMd } from './components/agent/format.js'

const md = new MarkdownIt({
  html: false,      // Release 正文不允许携带原始 HTML，杜绝脚本注入
  linkify: true,    // 裸链接自动转成可点击链接
  breaks: false,
})

/**
 * 把 Markdown 文本渲染成可放入 naive-ui notification / dialog content 的 VNode。
 * @param {string} markdown Markdown 原文
 * @param {object} style 额外的容器样式（可覆盖默认限高、颜色等）
 */
export function renderMarkdown(markdown, style = {}) {
  if (!markdown) return h('div')
  const html = sanitizeMd(md.render(String(markdown)))
  return h('div', {
    class: 'release-notes-markdown',
    style: {
      'text-align': 'left',
      'font-size': '12px',
      'line-height': 1.55,
      'max-height': '180px',
      'overflow': 'auto',
      'word-break': 'break-word',
      ...style,
    },
    innerHTML: html,
  })
}
