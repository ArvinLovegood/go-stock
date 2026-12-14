import { h, nextTick } from 'vue'
import { NAvatar } from 'naive-ui'
import {asBlob} from 'html-docx-js-typescript';
import { SaveAsMarkdown, SaveImage, SaveWordFile, ShareAnalysis } from '../../../wailsjs/go/main/SystemService'
import { Environment } from '../../../wailsjs/runtime'

// AI 分析结果导出：PNG 图片 / Markdown / Word / 复制到剪切板 / 滚动到底部 / 分享到社区
export function useAiResultExport({ data, mdPreviewRef, mdEditorRef, tipsRef, aiResultScrollRef, message, notify, icon }) {
  function saveAsImage(name, code) {
    const previewEl = mdPreviewRef.value?.$el || mdEditorRef.value?.$el
    const element = previewEl?.querySelector('.md-editor-preview-wrapper') ||
                    previewEl?.querySelector('.md-editor-preview') ||
                    document.querySelector('.md-editor-preview')
    if (!element) {
      message.error('无法找到分析结果元素')
      return
    }
    const savedStyles = []
    let el = element.parentElement
    while (el && el !== document.body) {
      const style = getComputedStyle(el)
      if (style.overflow === 'hidden' || style.overflowY === 'hidden' || style.overflowY === 'auto' || style.overflowY === 'scroll') {
        savedStyles.push({ el, overflow: el.style.overflow, overflowY: el.style.overflowY, height: el.style.height, maxHeight: el.style.maxHeight })
        el.style.overflow = 'visible'
        el.style.overflowY = 'visible'
        el.style.height = 'auto'
        el.style.maxHeight = 'none'
      }
      el = el.parentElement
    }
    const savedTargetStyle = { height: element.style.height, maxHeight: element.style.maxHeight, overflow: element.style.overflow, overflowY: element.style.overflowY }
    element.style.height = 'auto'
    element.style.maxHeight = 'none'
    element.style.overflow = 'visible'
    element.style.overflowY = 'visible'
    nextTick(async () => {
      const isDark = document.documentElement.getAttribute('theme-mode') === 'dark'
      try {
        const {default: html2canvas} = await import('html2canvas')
        const canvas = await html2canvas(element, {
          useCORS: true,
          scale: 2,
          allowTaint: true,
          logging: false,
          backgroundColor: isDark ? '#1e1e1e' : '#ffffff'
        })
        element.style.height = savedTargetStyle.height
        element.style.maxHeight = savedTargetStyle.maxHeight
        element.style.overflow = savedTargetStyle.overflow
        element.style.overflowY = savedTargetStyle.overflowY
        savedStyles.forEach(({ el, overflow, overflowY, height, maxHeight }) => {
          el.style.overflow = overflow
          el.style.overflowY = overflowY
          el.style.height = height
          el.style.maxHeight = maxHeight
        })
        const dataUrl = canvas.toDataURL('image/png')
        const base64 = dataUrl.replace(/^data:image\/png;base64,/, '')
        const result = await SaveImage(name + '[' + code + ']AI分析', base64)
        if (result && !result.includes('异常') && !result.includes('无法')) {
          message.success('已导出为 PNG 图片：' + result)
        } else {
          message.info(result || '导出取消')
        }
      } catch (e) {
        element.style.height = savedTargetStyle.height
        element.style.maxHeight = savedTargetStyle.maxHeight
        element.style.overflow = savedTargetStyle.overflow
        element.style.overflowY = savedTargetStyle.overflowY
        savedStyles.forEach(({ el, overflow, overflowY, height, maxHeight }) => {
          el.style.overflow = overflow
          el.style.overflowY = overflowY
          el.style.height = height
          el.style.maxHeight = maxHeight
        })
        message.error('导出图片失败: ' + (e?.message ?? e))
      }
    })
  }

  async function copyToClipboard() {
    try {
      await navigator.clipboard.writeText(data.airesult);
      message.success('分析结果已复制到剪切板');
    } catch (err) {
      message.error('复制失败: ' + err);
    }
  }

  function scrollToAiResultBottom() {
    nextTick(() => {
      requestAnimationFrame(() => {
        const el = aiResultScrollRef.value
        if (el) {
          el.scrollTop = el.scrollHeight
        }
      })
    })
  }

  function saveAsMarkdown() {
    SaveAsMarkdown(data.code, data.name).then(result => {
      message.success(result)
    })
  }

  function saveAsMarkdown_old() {
    const blob = new Blob([data.airesult], {type: 'text/markdown;charset=utf-8'});
    const link = document.createElement('a');
    link.href = URL.createObjectURL(blob);
    link.download = `${data.name}[${data.code}]-${data.time}ai-analysis-result.md`;
    link.click();
    URL.revokeObjectURL(link.href);
    link.remove()
  }

  function getHtml(ref) {
    if (ref.value) {
      // 获取 MdPreview 组件的根元素
      const rootElement = ref.value.$el;
      // 获取 HTML 内容
      return rootElement.innerHTML;
    } else {
      console.error('mdPreviewRef is not yet available');
      return "";
    }
  }

  // 导出文档
  async function saveAsWord() {
    // 将富文本内容拼接为一个完整的html
    const html = getHtml(mdPreviewRef)
    const tipsHtml = getHtml(tipsRef)
    const value = `
           ${html}
           <hr>
           <div style="font-size: 12px;color: red">
           ${tipsHtml}
            </div>
<br>
本报告由go-stock项目生成：
<p>
<a href="https://github.com/ArvinLovegood/go-stock">
AI赋能股票分析：自选股行情获取，成本盈亏展示，涨跌报警推送，市场整体/个股情绪分析，K线技术指标分析等。数据全部保留在本地。支持DeepSeek，OpenAI， Ollama，LMStudio，AnythingLLM，硅基流动，火山方舟，阿里云百炼等平台或模型。
</a></p>
`
    // landscape就是横着的，portrait是竖着的，默认是竖屏portrait。
    const blob = await asBlob(value, {orientation: 'portrait'})
    const {platform} = await Environment()
    switch (platform) {
      case 'windows':
        const a = document.createElement('a')
        a.href = URL.createObjectURL(blob)
        a.download = `${data.name}[${data.code}]-ai-analysis-result.docx`;
        a.click()
        // 下载后将标签移除
        URL.revokeObjectURL(a.href);
        a.remove()
        break
      default:
        const arrayBuffer = await blob.arrayBuffer()
        const uint8Array = new Uint8Array(arrayBuffer)
        const binary = uint8Array.reduce((data, byte) => data + String.fromCharCode(byte), '')
        const base64 = btoa(binary)
        await SaveWordFile(`${data.name}[${data.code}]-ai-analysis-result.docx`, base64).then(result => {
          message.success(result)
        })
    }
  }

  function share(code, name) {
    ShareAnalysis(code, name).then(msg => {
      //message.info(msg)
      notify.info({
        avatar: () =>
            h(NAvatar, {
              size: 'small',
              round: false,
              src: icon.value
            }),
        title: '分享到社区',
        duration: 1000 * 30,
        content: () => {
          return h('div', {
            style: {
              'text-align': 'left',
              'font-size': '14px',
            }
          }, {default: () => msg})
        },
      })
    })
  }

  return {
    saveAsImage,
    copyToClipboard,
    scrollToAiResultBottom,
    saveAsMarkdown,
    saveAsMarkdown_old,
    saveAsWord,
    share,
  }
}
