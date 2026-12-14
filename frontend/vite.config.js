import {defineConfig} from 'vite'
import vue from '@vitejs/plugin-vue'
import AutoImport from 'unplugin-auto-import/vite';
import Components from 'unplugin-vue-components/vite';
import { TDesignResolver } from '@tdesign-vue-next/auto-import-resolver';

// 注意：AutoImport/Components 的 TDesignResolver(chat) 必须保留——
// agent-chat.vue 模板中的 <t-chat> 系列组件依赖它按需解析导入
// https://vitejs.dev/config/
export default defineConfig({
  build: {
    // Wails 桌面端 WebView2/WKWebView/WebKitGTK 均为常青内核，无需为老浏览器做语法降级
    target: 'esnext',
    // 桌面端资源走本地文件系统，大包解析代价远低于 Web 首屏场景。
    // 第三方库已按 manualChunks 拆分，剩余业务 chunk 偏大属于预期内。
    chunkSizeWarningLimit: 6500,
    rollupOptions: {
      output: {
        // 将 echarts / naive-ui / md-editor 等大依赖拆成独立 chunk，
        // 避免它们和页面业务代码混在同一个包里；不影响组件挂载与事件监听时序。
        manualChunks(id) {
          if (!id.includes('node_modules')) return
          if (/[\\/]node_modules[\\/](echarts|zrender)[\\/]/.test(id)) return 'charts'
          if (/[\\/]node_modules[\\/]naive-ui[\\/]/.test(id)) return 'naive'
          // 注意：不要为 highlight.js / @codemirror 设置 manualChunks 规则。
          // 它们的唯一使用方（md-editor / skill-manager）都已是懒加载 chunk；
          // 强制指定 chunk 名会让 rollup 把共享的 __vitePreload / CJS 互操作辅助
          // 函数归并进去，反而使整个 chunk 被 entry 静态依赖、拖进首屏
          // （实测 highlight ~970KB、codemirror ~1.7MB）。
          // markdown-it 依赖族必须独立成 chunk：src/markdown.js（entry 静态引用）与
          // md-editor-v3 共享这些模块，若不拆分会把 mdurl 等合并进 editor chunk，
          // 使 md-editor+highlight(~3MB) 变成首屏静态依赖。
          if (/[\\/]node_modules[\\/](markdown-it|mdurl|linkify-it|uc\.micro|entities|punycode|argparse|chalk|escape-string-regexp|deepmerge)[\\/]/.test(id)) return 'markdown'
          // md-editor-v3 同理不设规则：已通过 mdEditorAsync.js 异步组件按需加载，
          // 强制 chunk 名只会把 __vitePreload 辅助函数吸进来变回首屏依赖。
        },
      },
    },
  },
  plugins: [
      vue(),
      AutoImport({
          resolvers: [TDesignResolver({
              library: 'chat'
          })],
      }),
      Components({
          resolvers: [TDesignResolver({
              library: 'chat'
          })],
      }),
  ]
})
