// 构建后处理：将 dist 内可压缩的文本资源替换为 .gz 文件，减小 go:embed 的二进制体积。
// 规则：
//  1. index.html 必须保留原始文件——wails assetHandler 启动时校验 Assets FS 中存在 index.html，
//     缺失会直接报错（pkg/assetserver/assethandler.go NewAssetHandler）。
//  2. 仅压缩文本类资源（js/css/svg/json/map 等），图片/字体本身已是压缩格式，跳过。
//  3. 压缩收益不足 10% 的文件保留原始文件（避免小文件膨胀）。
//  4. 运行时由 main.go 的 AssetServer Handler 解压返回（不使用 Content-Encoding 传输，
//     规避 WebView2/WKWebView/WebKitGTK 自定义协议对 Content-Encoding 支持不一致的问题）。
import { readFileSync, writeFileSync, readdirSync, statSync, unlinkSync } from 'node:fs'
import { join, extname } from 'node:path'
import { gzipSync } from 'node:zlib'
import { fileURLToPath } from 'node:url'

const DIST = fileURLToPath(new URL('../dist', import.meta.url))

// 需要压缩的扩展名白名单
const GZIP_EXTS = new Set(['.js', '.css', '.svg', '.json', '.map', '.txt', '.md', '.xml', '.webmanifest'])
// 始终保留原始文件的名称
const KEEP_RAW = new Set(['index.html'])

let rawTotal = 0
let gzTotal = 0
let gzCount = 0

function walk(dir) {
  for (const name of readdirSync(dir)) {
    const full = join(dir, name)
    const st = statSync(full)
    if (st.isDirectory()) {
      walk(full)
      continue
    }
    if (KEEP_RAW.has(name) || !GZIP_EXTS.has(extname(name).toLowerCase())) continue
    const raw = readFileSync(full)
    const gz = gzipSync(raw, { level: 9 })
    // 收益不足 10% 的文件不值得替换（解压有运行时成本）
    if (gz.length > raw.length * 0.9) continue
    writeFileSync(full + '.gz', gz)
    unlinkSync(full)
    rawTotal += raw.length
    gzTotal += gz.length
    gzCount++
  }
}

walk(DIST)
const fmt = (n) => (n / 1024).toFixed(1) + ' KB'
console.log(`[gzip-dist] 替换 ${gzCount} 个文件: ${fmt(rawTotal)} -> ${fmt(gzTotal)} (节省 ${fmt(rawTotal - gzTotal)})`)
