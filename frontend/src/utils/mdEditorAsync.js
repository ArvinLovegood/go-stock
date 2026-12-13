import { defineAsyncComponent } from 'vue'

// md-editor-v3 体积较大（含 highlight.js 约 3MB），静态页面直接 import 会拖慢首屏加载。
// 统一封装为异步组件：首次渲染时才加载 chunk 与样式；模板用法与同步导入完全一致，
// 仅需把 import 换成本文件导出的 AsyncMdPreview / AsyncMdEditor。
async function loadMdEditor() {
  await Promise.all([
    import('md-editor-v3/lib/preview.css'),
    import('md-editor-v3/lib/style.css'),
  ])
  return await import('md-editor-v3')
}

export const AsyncMdPreview = defineAsyncComponent(async () => {
  const mod = await loadMdEditor()
  return mod.MdPreview
})

export const AsyncMdEditor = defineAsyncComponent(async () => {
  const mod = await loadMdEditor()
  return mod.MdEditor
})

// @vavt/v3-extension 的 ExportPDF 依赖 md-editor-v3 内部组件，静态导入会把
// editor/highlight chunk 拖成首屏依赖，同样按需加载
export const AsyncExportPDF = defineAsyncComponent(async () => {
  await Promise.all([
    import('md-editor-v3/lib/preview.css'),
    import('md-editor-v3/lib/style.css'),
    import('@vavt/v3-extension/lib/asset/ExportPDF.css'),
  ])
  const { ExportPDF } = await import('@vavt/v3-extension')
  return ExportPDF
})
