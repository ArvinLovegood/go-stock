import {defineConfig} from 'vite'
import vue from '@vitejs/plugin-vue'
import AutoImport from 'unplugin-auto-import/vite';
import Components from 'unplugin-vue-components/vite';
import { TDesignResolver } from '@tdesign-vue-next/auto-import-resolver';

// https://vitejs.dev/config/
export default defineConfig({
  build: {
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
          if (/[\\/]node_modules[\\/]highlight\.js[\\/]/.test(id)) return 'highlight'
          if (/[\\/]node_modules[\\/](@codemirror|@lezer|md-editor-v3)[\\/]/.test(id)) return 'editor'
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
