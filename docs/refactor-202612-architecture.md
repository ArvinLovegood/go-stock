# go-stock 架构演进变更总结

> 时间：2026-12（本轮会话）｜ 分支：`dev` ｜ 范围：`e372b92..b441562`（16 笔提交，已全部推送远端）

## 一、总体目标

项目长期存在巨型文件（前端最大 4631 行的 Vue 组件、后端 1600+ 行的聚合文件），且 Wails 绑定层将全部方法挂在单一 `App` 命名空间下，边界模糊。本轮演进分三条主线：

1. **巨型文件拆分**：前后端按业务域拆成可维护的小模块
2. **绑定层按域重构**：9 个域服务独立命名空间，App 直接方法归零
3. **工程卫生**：构建产物清理、gitignore 完善

---

## 二、前端巨型文件拆分

### 2.1 stock.vue（两波拆分）

| 提交 | 拆分前 | 拆分后 |
|---|---|---|
| `5509e13` + `06d7e1a` | 4631 行 | 2448 行（template/style 未动，行为不变） |

新增 `frontend/src/components/stock/` 子模块（9 个）：

| 模块 | 职责 |
|---|---|
| `useTdxTransaction.js` | gotdx 分时/成交明细弹窗全套（日期范围、单日/多日分时图、大单分档、净流入折线、实时轮询） |
| `useFeishiChart.js` | 分时图 echarts 渲染 + 10 秒轮询 |
| `useDailyKlineChart.js` | 日K candlestick + MA5/10/20/30 + 成交量副图 |
| `useHolderData.js` | 股东户数季度数据 + 月度 localStorage 缓存 |
| `useAiResultExport.js` | AI 分析结果导出（PNG/Word/Markdown/复制/分享） |
| `eastmoneyCode.js` | 东财代码格式转换纯函数 |
| `useGroupManager.js` | 分组/概念 CRUD、股票归属映射、下拉联动 |
| `useDraggableTabs.js` | 分组标签页拖拽排序 + sort 持久化 |
| `useAiAnalysis.js` | AI 流式分析调用（5 分钟超时兜底）+ 历史结果读取 |

### 2.2 kline/calc.ts（`c2a981c`）

2589 行纯计算库 → 9 行 re-export barrel + `kline/calc/` 9 个域模块（core / indicators / limit / wave / maFamily / smc / buySell / turnPoints / patterns），11 个引用方零改动，私有辅助函数未泄漏。

### 2.3 kline/useKlineIndicators.js（`bb63a01`）

1974 行 → 255 行编排器 + `useKlineIndicators/` 3 个子模块（subPaneGroupsA / subPaneGroupsB / syncMainOverlays），对外 API 不变，利用"按 key 分派"特性做语义等价分段。

---

## 三、后端巨型文件拆分

### 3.1 app_agent_service.go（`4d304bb`）

1611 行 98 函数 → 仅保留 `AgentService` 类型定义（15 行），拆为 6 个同包域文件：chat（377）/ ai_config（231）/ knowledge（171）/ user（81）/ mcp（102）/ skill（701）。Wails 绑定零变化。

### 3.2 backend/data/signal/signal_algo.go（`a1b74ad`）

1613 行 → 包级算法文档 + 3 个同包文件：basic（690，基础指标）/ score（396，扩展评分维度）/ buysell（528，14+4 路共振打分）。调用方 market_signal_scanner.go 零改动。

---

## 四、绑定层按域重构（核心演进）

### 4.1 按域绑定（`73b2fa9`）

`main.go` 的 `Bind` 在保留 `app` 的同时新增 9 个域服务绑定：

```
SystemService / StockService / MarketService / AgentService /
TradeService / StrategyService / NotifyService / MonitorService / LocalAPIService
```

各自生成独立命名空间（`wailsjs/go/main/<Service>.js` + `.d.ts`），旧路径 `window.go.main.App.*` 经嵌入 promotion 保持兼容。

### 4.2 App 直接方法下沉（`fc35626`）

159 个直接定义在 App 上的方法全部迁移到域服务（App 直接方法归零，449 个方法全部经服务命名空间暴露）：

- `app_common.go` 101 个按域细分：Market 50 / Monitor 10 / Agent 14（chat+ai_config）/ Strategy 15 / Stock 8 / System 2 / Notify 1
- OKX/Binance 真实现版（`!custom` tag）与定制版桩（新增 `app_trade_custom.go`，`custom` tag）**同步**改为 TradeService 接收者，维持 build tag 对称性
- 废弃文件删除：`app_tdx_unusual_stats.go`
- 方法体与 doc 注释逐字保留（仅接收者 `a` → `s`、`a.` → `s.app.`）

### 4.3 前端 import 迁移（`06628be` + `b441562`）

- 第一轮：94 个文件、563 个名字中 412 个迁到域命名空间
- 第二轮：剩余 151 个全部迁完
- **终态：前端已无任何 `go/main/App` 直接 import**，每个调用点明确归属业务域

---

## 五、工程卫生（`c99bf9c`、`ff95272`、`8ab159d`）

- 清理本地垃圾 ~484MB（构建产物 `go-stock`/`go-stock.exe`/`test-build.exe`、日志、误装 node_modules、tmp_gocache）——均未入库
- `README.pdf` 移入 `docs/`；删除未引用的 `wails-naive.png`
- gitignore 补充：`/.screenshots/`、`/.trae-html-share-packages/`、`README.pdf`
- 移除过时 MCP 评估测试数据

---

## 六、验证与兼容性保证

| 保证 | 说明 |
|---|---|
| 行为零变化 | 所有拆分均为同包/同 API 纯移动，方法体逐字保留；新旧绑定路径命中同一 Go 方法 |
| 双 tag 构建 | `go build ./...` 与 `go build -tags custom ./...` 全部通过，OKX/Binance 真实现/桩对称 |
| 静态检查 | `go vet` ✓、`gofmt` ✓ |
| 前端构建 | 每步拆分后 `npx vite build` 通过（约 1m15s） |
| 绑定再生成 | `wails generate module` 完成，`App.js` 未删除，旧代码可继续运行 |
| 保真校验 | 每次拆分做了逐行/逐函数保真比对（有效内容全保留，仅 import 按域重组） |

---

## 七、后续建议（第二梯队，未实施）

| 候选 | 行数 | 拆法 |
|---|---|---|
| settings.vue | 2520 | 按设置分区拆子组件 |
| OKXTradingPanel / BinanceTradingPanel | 2377 / 1720 | 抽公共 composables（WS 行情、下单表单、持仓表），顺带去重 |
| FloatingAgentAssistant.vue | 2909 | 抽消息流/会话 composables（参考 `agent/useAgentSessions.js`） |
| okx_trade_api.go 等 futures 大文件 | 1418-1539 | 同包拆 REST/WS/交易逻辑/信号 |
| `StockLightweightKlineChart.vue` | 3388 | 用户本地有改动，待其提交后再评估 |
