# 文档更新变更日志（2026.12）

## 2026.12.27 文档更新与运营平台同步（v2026.12.27.2-release）

- **涉及文件**：
  - [README.md](../README.md)（2026 年 12 月更新摘要行补充交易面板自动算量、FVG 指标、OKX 实时推送与信号监控增强；重大功能开发计划新增「交易面板与 K 线指标增强」）
  - [docs/changelog/2026-12.md](./changelog/2026-12.md)（顶部新增 2026.12.24 - 2026.12.27 版本条目）
  - [docs/2026.12新功能介绍与使用说明.md](./2026.12新功能介绍与使用说明.md)（适用版本 → `v2026.12.27.2-release`、日期 → 2026-12-27；总览新增 K线指标与交易面板功能区；重写第七章 7.1-7.5；新增第十一章 K 线指标与交易体验增强、升级须知顺延为第十二章并补充 5 条说明）
  - [docs/go-stock使用手册.md](./go-stock使用手册.md)（更新日期 → 2026.12.27；托盘菜单文案；4.15 信号监控检测参数/信号流水/全市场扫描；5.7 新增 FVG 与 12 项指标；8.3 回测 T+1 口径；17.12 追加 12 月下旬更新摘要）
  - [docs/合约行情功能说明.md](./合约行情功能说明.md)（新增「交易面板（OKX / 币安，模拟盘与实盘）」章节）
- **覆盖的代码变更**（`v2026.12.24` 至 `v2026.12.27.1-release`）：
  - **交易面板**：最新价快捷市价买入/卖出/填入限价、按余额与杠杆自动计算数量/张数、OKX 现货支持与 `SWAP+SPOT` 委托合并、币安历史委托缓存、OKX 历史平仓收益率杠杆口径、面板 FVG 区域叠加
  - **FVG 与 K 线指标**：`fvgZonePrimitive.js`；主 K 线新增 FVG、自动 Fib、%B、NATR、Hull 转折、缺口、Fisher、分时/锚定 VWAP、量均线、换手、开盘区间、资金费率、持仓量；指标口径核查修复与单元测试
  - **OKX 实时推送**：公共/私有 WebSocket 接入与 REST 兜底；`okx_derivatives_api.go` 资金费率历史与持仓量历史
  - **信号监控**：`signal_algo_buysell.go` 路由模式（score/any/all）与未收盘 K 线剔除；`signal_record_api.go` 环境/监控池筛选与合并清空；`extraSignalFamilies.js` 可选提醒族
  - **其他**：提示词回测 T+1 开盘买入；订单流面板跟随最新交易日；轮询恢复；Wails v3 风格原生托盘；启动前台窗口修复；提示词广场默认域名切换 `go-stock.vip`；前后端组件拆分
- **图文教程完善（快速开始 / 小白入门）**：
  - 从正在运行的 go-stock 程序截取 9 张界面截图（`build/screenshot/quickstart-*.png`）：首页、设置-基础设置、设置-AI 配置、AI 模型服务配置、研究中心-提示词广场、AI 助手抽屉、股票自选、市场行情、K 线分析；基础设置截图裁剪掉数据源/账号等敏感区域
  - [docs/快速开始指南.md](./快速开始指南.md) 重写并配 9 图：按实际界面补充「设置弹出菜单 → 基础设置 / AI 模型服务」路径、AI 模型服务配置页字段、「前往管理」入口、AI 助手底部控件与快捷按钮、延伸常用页面说明
  - [docs/小白入门使用手册.md](./小白入门使用手册.md) 配 8 图并对齐当前界面：更新底部导航（含 K 线分析/订单流日报/合约行情/基金自选/复盘策略/设置子菜单/隐藏/退出）、股票自选表格与「+ 关注」添加流程、AI 模型配置路径与 AI 助手右侧入口
- **运营平台文档同步（齐全性完善）**：
  - 通过管理端接口 `PUT https://go-stock.vip/api/admin/docs/{id}` 同步全部 20 篇已有文档（更新 2026.09/2026.08/OKX 自动交易/买卖点信号监控/知识库与长期记忆/设置页面/AI 对话/MCP/macOS 指南等过期内容，并保留 `macOS 运行指南` 中正确的 `data/`、`./` 路径表述，修正本地文档误改的相对路径；`后台买卖点信号监控.md` 同步补充币安池、可选提醒族、信号流水环境/监控池筛选与全市场扫描剔除未收盘 K 线）
  - 新增 6 篇缺失文档：`id=23` 本地接口（REST + MCP）、`id=24` AI 推荐股票预警功能说明、`id=25` 5 分钟 / 15 分钟 K 线自动交易回测报告、`id=26` go-stock 帮助问答手册（补充 2026.12 新功能 FAQ 并更新至 2026.12.27）、`id=27` Agent 常驻选股工具使用说明、`id=28` 交易日志与每日操作计划 — AI 实战指南
  - 统一规范：按「更新日志 / 功能说明 / 使用指南」三大分类与 sort 排序整理 26 篇文档；补齐全部文档描述（description）；将站内相对 `.md` 链接转换为 `/docs/{id}`，`合约行情功能说明` 的 3 张截图上传至运营平台图床并重写为可访问 URL；`合约行情功能说明` 图片/链接校验通过

---

## 2026.12.23 订单流日报与 v2026.12.23.1-release 文档更新

- **涉及文件**：
  - [README.md](../README.md)（更新 2026 年 12 月更新摘要；重大功能开发计划表新增「订单流日报与机会挖掘」）
  - [docs/changelog/2026-12.md](./changelog/2026-12.md)（顶部新增 2026.12.23 版本条目）
  - [docs/2026.12新功能介绍与使用说明.md](./2026.12新功能介绍与使用说明.md)（更新适用版本/日期；总览表新增订单流日报功能区；新增「订单流日报（VIP2 专属）」章节并顺延升级须知编号）
  - [build-prod.bat](../build-prod.bat)（默认版本号更新为 `v2026.12.23.1-release`）
- **覆盖的代码变更**（工作区未提交改动）：
  - **订单流日报**：`app_orderflow_service.go`、`backend/agent/orderflow_daily_job.go`、`backend/models/models_orderflow_market.go`、`backend/db/orderflow_duck.go`、`backend/db/orderflow_shared.go`、`backend/data/tdx/tdx_orderflow.go`、`tdx_minute.go`、`tdx_client.go`、`frontend/src/components/OrderFlowDailyPanel.vue`、`frontend/src/router/router.js`、`app_system_service.go` 定时任务注册、相关 wailsjs 绑定
  - **Agent 工具与 AI 能力**：`backend/agent/tools/*`（订单流日报/个股订单流、市场与资讯扩展、Bitget 合约工具、工具分组）、`backend/data/tdx/tdx_orderflow_agent_tool.go`、`tdx_agent_tools_v2.go`、`backend/data/tools/*`、`backend/agent/agent_self_evolution.go`、`user_profile_learner.go`、`long_term_memory.go`、`template_backtest.go` 等
  - **VIP 菜单权限**：`frontend/src/App.vue`、`frontend/src/components/settings.vue`（订单流日报菜单仅 VIP2 及以上有效赞助可见）
- **核对依据**：git 工作区实际 diff、`docs/changelog/2026-12.md` 与 `docs/2026.12新功能介绍与使用说明.md` 结构

---

## 2026.12.17 README 瘦身：更新日志按月拆分

- README 更新日志区块（约 350 行）整体拆分至 [docs/changelog/](./changelog/) 目录，按月一个文件（2025.01 - 2026.12 共 23 个月度文件），README 原位替换为月度索引表；README 从约 660 行减至约 338 行
- 月度文件内容与原 README 条目一致，内部 `docs/` 相对链接已改为 `../` 指向 docs 目录
- 「🦄 重大更新」区块从 README 移除，5 条记录（含截图）并入对应月份的更新日志（2026-03 / 2025-11 / 2025-04 / 新建 2025-01），截图相对路径改为 `../../` 指向仓库根目录
- 「📸 功能截图」区块替换为 10 张新截图（首页看板、市场统计资讯、自选卡片/表格、个股/板块资金流向、K线分析、AI 智能体助手、资讯 AI 解读、预警通知），存于 `build/screenshot/`（home-dashboard / market-news / watchlist-cards / watchlist-table / stock-fund-flow / sector-fund-flow / kline-analysis / ai-agent / news-ai-analysis / alert-notifications.png）

---

## 2026.12.17 文档补齐：K线AI分析、思考过程分离、公告频道、板块K线等

- **涉及文件**：
  - [README.md](../README.md)（`👀 更新日志` 顶部新增「2026.12.14 - 2026.12.17」条目；`使用文档` 补充 2026.12 功能文档链接）
  - [docs/2026.12新功能介绍与使用说明.md](./2026.12新功能介绍与使用说明.md)（重写：新增 K线 AI 分析、AI 思考过程分离展示、项目公告频道章节；弹幕聊天室章节改写为只读公告频道；币安章节补串行队列修复；行情章节补板块 K 线与 line-race 资金流向图；体验章节补 K线弹窗高度修复、弹出层置顶、圣诞特效）
- **覆盖的代码变更**：
  - 已提交：`1d3cbfe` 弹幕聊天室转只读公告频道、`5ec3e2c` 系统公告样式、`079b758` 公告面板自动滚动、`dd90a1d` CI 稳定版自动推送公告、`039d2ac` 板块/概念 Tag 涨跌幅+板块 K 线、`aa9b419` 资金流向图 line-race 风格、`4218f88` 股票代码自动链接增强、`677defa` 公告链接系统浏览器打开、`4bb0c26` 圣诞特效增强、`972386b` K线弹窗高度自适应修复，以及 v2026.12.10.2 自动交易修复（串行队列）
  - 未提交（工作区）：`app_agent_service_chat.go` K线AI 分析流（`AskAIAnalysisStream`/`AbortKlineAI`，事件 `klineAIStream`，多任务并行）；`frontend/src/components/kline/aiAnalysisStore.js`（新增，K线AI 全局会话 store）；`StockLightweightKlineChart.vue` AI 分析抽屉与数据快照提示词；`market.vue`/`newsList.vue`/`stock.vue` 思考过程分离展示；`App.vue` 弹出层 z-index 置顶
- **核对依据**：git log 提交说明与工作区实际 diff

---

## v2026.12.10.2-release 自动交易发布修复

- OKX 止盈止损监控平仓不再受手动交易开关误拦，已有持仓可在止盈止损触发时继续执行 reduce-only 市价平仓。
- OKX 与币安信号自动交易调度改为串行队列，调度繁忙时排队保留，不再丢弃待处理信号。
- 保留模拟盘优先、实盘独立开关和对应环境密钥隔离；实盘下单仍须显式开启实盘自动交易。

> 本轮对应版本 `v2026.12.06.1-release`，覆盖两部分改动：①提示词模板回测支持「模型用户Prompt」归因与历史数据回填；②启动速度根因修复（GORM 大表反复重建）。
>
> **涉及文件**：
> - [README.md](../README.md)（`👀 更新日志` 顶部新增条目）
> - [docs/2026.12新功能介绍与使用说明.md](./2026.12新功能介绍与使用说明.md)（新建）
> - [docs/CHANGELOG-2026.12.md](./CHANGELOG-2026.12.md)（本文件，新建）
> - [build-prod.bat](../build-prod.bat)（版本号 → `v2026.12.06.1-release`）
>
> **核对依据**：工作区未提交改动 `backend/models/models.go`、`backend/agent/*`、`app.go`、`main.go`、`frontend/src/components/promptTemplateList.vue` 及 `frontend/wailsjs/go/*` 的实际 diff。

---

## 〇、v2026.12.06.2-release 前端修复与构建优化

- **更新通知 Markdown 渲染**：`frontend/src/markdown.js`（新增）用 markdown-it + DOMPurify 把 Release Body 渲染为标题/列表/链接的安全 HTML；App.vue 下载进度通知、about.vue / stock.vue 的「发现新版本」「需要管理员权限」通知均改为 Markdown 渲染，避免原始 `#`、`-` 标记直接显示；`frontend/src/style.css` 补充 `.release-notes-markdown` 样式以兼容明暗主题。`package.json` 新增直接依赖 `markdown-it@^15.0.2`。
- **菜单点击无响应修复**：路由懒加载导致 App.vue 通过 `EventsEmit(changeTab / changeMarketTab / changeFundTab / changeResearchTab)` 切换内部页签时，目标页面尚未挂载、`EventsOn` 未注册而静默丢事件。`frontend/src/router/router.js` 中 stock / market / fund / research 四个页面恢复静态导入并加注释说明；其余页面保留按需加载。
- **构建优化**：`vite.config.js` 新增 `manualChunks`（charts / naive / editor / highlight 分块）与 `chunkSizeWarningLimit`，主包从约 7.9MB 降至约 2.4MB，构建无告警。
- **风险与注意**：若后续要把这四个页面改回懒加载，必须先改造事件传递机制（如路由 store 或 route.query 恢复页签），否则会重现菜单无响应。

## 一、功能改动：提示词模板回测支持用户模板归因

### 1.1 数据模型（`backend/models/models.go`）

- `AiRecommendStocks`、`AiRecommendBacktest` 新增 `UserPromptId`（`user_prompt_id`，`int`，`index`，`default:0`），由 GORM AutoMigrate 自动加列
  - `0` = 非模板/自定义提问；非 0 = 对应「模型用户Prompt」模板 ID

### 1.2 归因写入链路

| 文件 | 改动 |
|------|------|
| `backend/agent/tools/data_tools_wrapper.go` | `AgentMeta` 新增 `UserPromptId`；`injectRecommendMeta` 把该值写入推荐记录快照 |
| `backend/agent/agent_api.go` | `ChatWithContext` 用 `matchUserPromptTemplateID(question)` 按提问内容前缀反查用户模板 ID，注入 `AgentMeta`（覆盖定时任务等无前端参数的路径） |
| `backend/agent/auto_recommend_saver.go` | 自动保存推荐记录时写入 `rec.UserPromptId = meta.UserPromptId` |
| `backend/agent/recommend_backtest.go` | 回测写库时快照 `UserPromptId`（缺失时按 `user_prompt` 前缀兜底）；去重键加入用户模板维度 |

### 1.3 归因统计与匹配（`backend/agent/template_backtest.go`）

- 把原来的「系统提示词前缀反查」抽象为通用的 `matchTemplateIDByContent(prompt, promptType, minLen)`，按模板类型区分系统/用户模板
  - 系统模板：`模型系统Prompt`，最小匹配长度 1
  - 用户模板：`模型用户Prompt`，最小匹配长度 8（避免短模板与日常提问撞前缀）
  - 用户模板允许被技能激活块前置：模板内容出现在空白边界后也可命中
  - 多模板命中时取内容最长者（最精确）
- `computeTemplateStats` 允许一行回测记录同时归入系统模板与用户模板，两类独立统计、互不覆盖
- 新增 `promptTemplateByID` 带缓存查询

### 1.4 历史数据回填（新增 `backend/agent/template_backfill.go`）

- 新增幂等回填能力：按提示词快照前缀反查模板 ID，只填空缺字段（=0），不覆盖已有归因；按模板 ID 分组批量 `UPDATE`，重复执行无额外变更
- `BackfillResult` 返回推荐记录/回测行的系统、用户模板回填条数
- `app.go` 暴露 `BackfillTemplateAttribution()`；`frontend/wailsjs/go/main/App.*` 已同步生成绑定

### 1.5 前端（`frontend/src/components/promptTemplateList.vue`）

- 回测弹窗新增「回填历史模板归因」按钮：确认后调用后端回填，展示推荐/回测两类模板的回填条数
- 回填完成后引导「补跑历史回测缺口」：依次对 3/5/10/20/30 日持有期调用 `RunRecommendBacktest`，已有记录自动跳过（每期最多 5 分钟）
- 回测弹窗现已同时支持系统模板与用户模板（修复用户模板点「回测」弹窗 0 行的问题）

### 1.6 测试（新增 `backend/agent/template_backtest_user_prompt_test.go`）

- 内存 SQLite（modernc 驱动，注册名 `sqlite`）覆盖：系统/用户模板独立归因、一行同时归入两类模板、去重键含用户模板维度

---

## 二、性能改动：启动速度根因修复

### 2.1 现象与定位

- 现象：双击程序约 1 分钟后界面才出现
- 定位：临时 benchmark 实测 `db.Init()` 独占约 2 分钟，其余启动步骤（gorm.Open 约 30ms、其余表 AutoMigrate 合计 <20ms）均正常；日志中 `SetAppIcon`(main.go:119) 到 `starting...`(main.go:136) 间隔约 2 分钟

### 2.2 根因

- `AiRecommendBacktest`（约 1.3G / 89717 行，含完整 prompt 快照）与 `AiRecommendStocks`（约 360M / 19437 行）的 string 字段带 `gorm:"size:N"` 标签
- SQLite 的 text 列本身不限长度，modernc 驱动对存量表报告 `columnType.Length() = 9223372036854775807`（int64 最大值），与 `field.Size` 不符 → GORM 的 `MigrateColumn` 判定 `alterColumn = true` → 每次 AutoMigrate 反复 `DROP/CREATE` 整表并重建索引，且永远修不好（重建后 DDL 仍是 text）
- 排除过：类型大小写、default 引号、nullable、comment 均非原因；空库无此问题（新表元数据 length 为 0）

### 2.3 修复

- `backend/models/models.go`
  - 删除 `AiRecommendBacktest` 全部 string 字段的 `size` 标签，并在结构体上方加注释警示
  - 删除 `AiRecommendStocks` 的 `ConfigName` / `PromptHash` / `SkillId` 三个字段的 `size` 标签，并加注释警示
- `main.go` 的 `AutoMigrate()`：删除重复的 `data.FollowedStock{}` 注册，以及跨包重复的 `PromptBacktestTask` / `PromptBacktestPick`（已由 `db.Init()` 同步迁移），加注释说明
- 排查结论：全项目 27 个模型共 127 处 size/元数据冲突，逐表 AutoMigrate 实测后确认仅上述两张大表受影响；其余均为小表（重建代价可忽略），不做无谓改动

### 2.4 验证数据

| 项目 | 修复前 | 修复后 |
|------|--------|--------|
| `db.Init()` | 约 2 分钟 | 约 170ms（约 640 倍） |
| `AiRecommendBacktest` AutoMigrate | 约 1m42s | 约 8ms |
| `AiRecommendStocks` AutoMigrate | 约 29s | 约 18ms |
| `go vet ./backend/... ./` / `go build` | — | 通过 |
| `PRAGMA integrity_check` | — | `ok`（推荐表 19437 行、回测表 89717 行完整） |

---

## 三、数据库维护记录（运行目录）

- 清理历史备份文件 12 个（约 21.7G），已移入回收站（可还原）；主库未改动
- 执行 `PRAGMA wal_checkpoint(TRUNCATE)` 合并约 2G 残留 WAL，`integrity_check = ok`
- 修复前备份：`D:/go-stock/data/stock.db.bak_before_typecase_20261206_120420`（6G）
