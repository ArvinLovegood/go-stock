# 本地接口（REST + MCP）

go-stock 启动时会在本机回环地址上开一个接口，同时提供两种访问方式：

| 协议 | 地址 | 用途 |
| --- | --- | --- |
| REST | `http://127.0.0.1:32168/api/v1/...` | 脚本、其他进程、调试 |
| MCP | `http://127.0.0.1:32168/mcp` | WorkBuddy 等 MCP 客户端作为连接器接入 |

两者共用同一份工具注册表，返回结构一致。

**默认只读。** 行情、板块、新闻、自选、AI 推荐，以及提示词模板与技能配置的**查询**开箱可用；
**修改**提示词模板与技能属于「改 AI 行为」，默认关闭，需要在「设置 → 本地接口」里显式开启写权限。
自选、持仓、下单、发消息等入口始终不提供。

服务的开关、写权限、token 都在设置页里管理，改完立即生效，不需要重启应用。

## 在设置页管理（推荐）

「设置」页面底部有「本地接口（REST + MCP）」区块：

| 控件 | 作用 |
| --- | --- |
| 服务状态 | 运行中 / 已停止，以及已运行时长 |
| 启用本地接口 | 开 / 关服务。关闭后端口释放，MCP 客户端立即断连 |
| 允许写入 | 是否开放提示词模板与技能的增删改。开启时会二次确认 |
| REST / MCP 地址 | 实际监听地址，可一键复制 |
| 访问 token | 默认打码，可显示、复制、重置 |
| 工具清单 | 只读、写入、高危三组，每个工具标注当前是否可用 |
| 业务域订阅 | 按业务域裁剪对外暴露的工具，支持「全部启用」与「精简订阅」两个预设 |
| 配置文件 / 状态文件 | 直接显示落盘路径，便于排查与备份 |

开关、写权限与域订阅都**即时生效**：写权限打开后，MCP 客户端的 `tools/list` 下一次请求就会出现写工具；关闭后立即消失，不需要重启应用。域订阅同理。

注意「保存设置」按钮不负责这一块——本地接口的开关是独立的即时操作。

## 业务域订阅

237 个工具全部塞进客户端上下文并不划算（一次 `tools/list` 约 122KB）。域订阅用来按用途裁剪：只留下需要的业务域，其余工具**不注册**——既不出现在 `GET /api/v1/tools`，也不出现在 MCP 的 `tools/list`，直接调用返回 `403 domain_disabled`。

| 域 key | 名称 | 内容 |
| --- | --- | --- |
| `quote` | 行情与K线 | 实时报价、K线、分时、盘口逐笔、除权、个股资金与板块归属 |
| `market` | 市场全景 | 指数、涨跌统计、涨停梯队、龙虎榜与游资、板块资金流、两融、异动与题材热度 |
| `select` | 选股与筛选 | 条件选股、指标筛选、问财自然语言选股、策略热榜 |
| `research` | 个股研究 | 财务、估值、研报、公告、股东、机构调研与经营数据 |
| `news` | 资讯与政策 | 新闻快讯、政策库、事件、投研与财经日历、宏观数据 |
| `variety` | 基金与其它品种 | 基金/ETF、期货期权、可转债、港美股、汇率 |
| `ai` | AI 分析 | AI 推荐、深度分析、历史分析报告、金融问答 |
| `knowledge` | 知识与记忆 | 知识库检索、长期记忆、用户画像 |
| `config` | 配置与自选数据 | 提示词模板、技能、自选分组、概念、交易计划、MCP 服务配置 |
| `notify` | 消息推送 | 钉钉与飞书推送 |
| `crypto` | 数字货币 | 币安/OKX 行情、账户、持仓与订单（含真实下单） |
| `system` | 系统与联网 | 时间、交易日历、节假日、联网搜索与网页抓取 |

设计上是 **opt-out**（记录关掉哪些域），不是 opt-in：配置文件 `data/local-api-config.json` 里的 `disabledDomains` 为空表示全部启用。这样 agent 以后新增域、新增工具对既有用户默认可见，不会被一份旧配置悄悄挡掉。

设置页两个预设：

- **全部启用**：`disabledDomains: []`，恢复 237 个工具的完整能力。
- **精简订阅**：只保留 `quote` / `market` / `select` / `research` / `ai` 五个域，关掉配置、推送、交易、知识与系统联网。日常看盘与选股够用，且外部程序看不到提示词模板与技能接口。

域订阅是**最后一道闸**：即使打开写权限或高危开关，被关掉的域仍然不会出现。三个开关是 AND 关系，不是互相覆盖。

查询当前订阅（返回每域的工具总数与当前可用数）：

```bash
curl -H "Authorization: Bearer $TOKEN" http://127.0.0.1:32168/api/v1/domains
```

设置页显示的 `可用数/总数` 中，可用数小于总数通常是写权限或高危开关在生效，不是域没订阅。

## 配置文件与优先级

| 文件 | 内容 | 何时更新 |
| --- | --- | --- |
| `data/local-api-config.json` | 总开关、写权限、关闭的业务域 `disabledDomains` | 设置页操作时 |
| `data/local-api.json` | 端口、token、pid、运行状态 | 每次启动、token 重置、写权限切换 |

优先级：**环境变量 > 配置文件 > 默认值**（默认：服务开启、写权限关闭）。

环境变量作为运维手段保留最高优先级：

| 环境变量 | 取值 | 说明 |
| --- | --- | --- |
| `GO_STOCK_LOCAL_API` | `off` / `0` / `false` | 强制关闭服务，设置页无法开启 |
| `GO_STOCK_LOCAL_API_ADDR` | `127.0.0.1:32168` | 改端口；host 非回环会被强制改为 127.0.0.1 |
| `GO_STOCK_LOCAL_API_WRITE` | `1` / `on` / `true` | 强制开启写权限，设置页无法关闭 |
| `GO_STOCK_LOCAL_API_DANGEROUS` | `1` / `on` / `true` | 暴露高危工具（真实资金下单、写本地文件、MCP 服务配置变更）。**没有设置页开关**，只能靠这个变量打开 |

被环境变量接管时，设置页会显示黄色提示并禁用对应开关，避免「改了没生效」。

端口被占用时会自动顺延（最多尝试 10 个），实际端口以设置页显示或 `local-api.json` 为准。改端口需要修改环境变量或配置文件后重启应用。

## 安全模型

- 只绑定回环地址。即使把 `GO_STOCK_LOCAL_API_ADDR` 配成 `0.0.0.0:32168`，也会被强制改回 `127.0.0.1`。
- 除 `/health` 外全部要求 token，支持 `Authorization: Bearer <token>` 或 `X-API-Key: <token>`。
- 校验 `Host` 必须是回环地址，防止 DNS rebinding。
- 写操作只接受 `POST /api/v1/tools/{name}`（必须带 JSON body）；`PUT` / `PATCH` / `DELETE` 一律拒绝（`DELETE /mcp` 仅用于 MCP 会话关闭）。
- 请求体上限 1 MiB，并发上限 16。单次调用默认 25 秒超时；桥接自 agent 的工具按类型放宽（常规 90 秒、AI 生成类 240 秒、高危 60 秒）。
- 工具按三级暴露：
  - **read**：只读查询与 AI 分析生成，默认可用；
  - **write**：修改本地数据（分组、概念、提示词、技能、自选、交易计划、消息推送），跟随「允许写入」开关，默认**不注册**——既不出现在 `GET /api/v1/tools`，也不出现在 MCP 的 `tools/list` 里，未开启时强行调用返回 `403 write_disabled`；
  - **danger**：真实资金下单（币安/OKX）、本地文件写入、MCP 服务配置增删改，需要 `GO_STOCK_LOCAL_API_DANGEROUS=1` 才注册，否则返回 `403 danger_disabled`。
- 业务域订阅是第三道、也是最后一道闸：`disabledDomains` 里的域整个不注册，即使写权限或高危开关打开也一样，调用返回 `403 domain_disabled`。判定顺序为 danger → write → domain（高危优先）。
- 写操作与高危操作都会往 `logs/info.log` 打一条 `[audit]` 记录（含工具名与分级），正文类参数只记长度，不记内容。

## 找到端口与 token

这些信息都可以在「设置 → 本地接口」里直接看到并复制，下面的文件说明用于脚本或排查场景。

启动后连接信息写在数据目录的 `local-api.json`（权限 0600）：

```json
{
  "app": "go-stock",
  "addr": "127.0.0.1:32168",
  "baseUrl": "http://127.0.0.1:32168",
  "mcpUrl": "http://127.0.0.1:32168/mcp",
  "token": "43 字符的 base64url 随机串",
  "version": "v2026.12.08",
  "pid": 175952,
  "startedAt": "2026-12-08T14:15:01+08:00",
  "readOnly": true,
  "writeEnabled": false
}
```

Windows 便携版路径通常是 `go-stock.exe` 同级的 `data/local-api.json`。启动日志也会打印一行：

```
本地接口已启动: http://127.0.0.1:32168（MCP: http://127.0.0.1:32168/mcp，token 文件: ...，只读工具 17 个，写工具 6 个，写入开关: false）
```

## REST 用法

先探测服务：

```bash
curl http://127.0.0.1:32168/health
```

带 token 的查询（把 `<token>` 换成 `local-api.json` 里的值）：

```bash
# 实时行情
curl -H "Authorization: Bearer <token>" \
  "http://127.0.0.1:32168/api/v1/quote?codes=600519,000001,hk00700"

# 日 K 线
curl -H "Authorization: Bearer <token>" \
  "http://127.0.0.1:32168/api/v1/kline?code=600519&period=day&limit=120"

# 自选股与持仓浮盈
curl -H "Authorization: Bearer <token>" \
  "http://127.0.0.1:32168/api/v1/followed"

# 板块资金流入榜
curl -H "Authorization: Bearer <token>" \
  "http://127.0.0.1:32168/api/v1/sector/flow?top=20&direction=inflow"

# 市场情绪
curl -H "Authorization: Bearer <token>" \
  "http://127.0.0.1:32168/api/v1/market/overview?days=5"

# 问财自然语言选股
curl -H "Authorization: Bearer <token>" \
  "http://127.0.0.1:32168/api/v1/iwencai?q=周线多头%20且%20近5日成交额大于0.8亿"

# 提示词模板列表 / 详情
curl -H "Authorization: Bearer <token>" \
  "http://127.0.0.1:32168/api/v1/prompts?type=模型系统Prompt"
curl -H "Authorization: Bearer <token>" \
  "http://127.0.0.1:32168/api/v1/prompts/12"

# 技能列表 / 详情
curl -H "Authorization: Bearer <token>" \
  "http://127.0.0.1:32168/api/v1/skills?enable=true"
curl -H "Authorization: Bearer <token>" \
  "http://127.0.0.1:32168/api/v1/skills/3"

# 历史 AI 分析报告：列表（带筛选）/ 最新一篇 / 按 ID 取全文
curl -H "Authorization: Bearer <token>" \
  "http://127.0.0.1:32168/api/v1/reports?stock_code=600519&page_size=5"
curl -H "Authorization: Bearer <token>" \
  "http://127.0.0.1:32168/api/v1/reports/latest?stock_code=600519"
curl -H "Authorization: Bearer <token>" \
  "http://127.0.0.1:32168/api/v1/reports/6586"

# 业务域订阅状态（每域工具总数与当前可用数）
curl -H "Authorization: Bearer <token>" \
  "http://127.0.0.1:32168/api/v1/domains"

# 通用调用：任意工具都可以走同一个入口
curl -X POST -H "Authorization: Bearer <token>" -H "Content-Type: application/json" \
  -d '{"codes":["600519"]}' \
  "http://127.0.0.1:32168/api/v1/tools/stock_quote"
```

PowerShell：

```powershell
$token = (Get-Content 'D:\go-stock\data\local-api.json' | ConvertFrom-Json).token
Invoke-RestMethod -Headers @{ Authorization = "Bearer $token" } `
  -Uri 'http://127.0.0.1:32168/api/v1/quote?codes=600519'
```

统一响应格式：

```json
{ "ok": true, "tool": "stock_quote", "data": { "count": 1, "items": [ ... ] } }
```

错误：

```json
{ "ok": false, "error": { "code": "bad_request", "message": "codes 不能为空" } }
```

状态码：`400` 参数错误、`401` token 错误、`403` 非本机 / Host 异常 / `write_disabled`、`404` 工具或记录不存在、`413` 请求体过大、`429` 并发过高、`502` 上游数据源失败、`504` 调用超时。

发现能力（给程序自描述用）：

- `GET /api/v1/meta`：服务信息、token 文件位置、`writeEnabled`、可用工具清单、未启用的写工具名
- `GET /api/v1/tools`：全部可用工具及 JSON Schema（每个工具带 `mutating` 标记）

## 修改提示词模板与技能

需要先在「设置 → 本地接口」里打开「允许写入」，或用 `GO_STOCK_LOCAL_API_WRITE=1` 启动。

### 提示词模板

```bash
# 新建：id 省略或为 0，version 从 1 开始
curl -X POST -H "Authorization: Bearer <token>" -H "Content-Type: application/json" \
  -d '{"name":"光模块瓶颈策略","type":"模型系统Prompt","content":"你是A股产业链研究员……"}' \
  "http://127.0.0.1:32168/api/v1/tools/prompt_template_save"

# 更新：只传要改的字段。正文不变则版本不变，正文变化则 version 自增
curl -X POST -H "Authorization: Bearer <token>" -H "Content-Type: application/json" \
  -d '{"id":12,"content":"新的正文……"}' \
  "http://127.0.0.1:32168/api/v1/tools/prompt_template_save"

# 删除
curl -X POST -H "Authorization: Bearer <token>" -H "Content-Type: application/json" \
  -d '{"id":12}' \
  "http://127.0.0.1:32168/api/v1/tools/prompt_template_delete"
```

语义要点：

- `id=0` 新建，`name` 必填；`id>0` 更新，不存在返回 404。
- 更新时**不传 `content` 表示保持原正文**，不会清空；显式传空串才会清空并把版本 +1。
- 模板改动会立即让 agent 侧的 5 分钟模板缓存失效，下一次分析就用新内容（桌面端编辑同样生效）。

### 技能

```bash
# 新建
curl -X POST -H "Authorization: Bearer <token>" -H "Content-Type: application/json" \
  -d '{"name":"光模块产业链","category":"产业链","trigger_keywords":"光模块,CPO,硅光","system_prompt":"……"}' \
  "http://127.0.0.1:32168/api/v1/tools/skill_create"

# 部分更新：只传 name，其余字段原样保留
curl -X POST -H "Authorization: Bearer <token>" -H "Content-Type: application/json" \
  -d '{"id":3,"name":"光模块与CPO"}' \
  "http://127.0.0.1:32168/api/v1/tools/skill_update"

# 启用 / 禁用
curl -X POST -H "Authorization: Bearer <token>" -H "Content-Type: application/json" \
  -d '{"id":3,"enable":false}' \
  "http://127.0.0.1:32168/api/v1/tools/skill_set_enabled"

# 删除
curl -X POST -H "Authorization: Bearer <token>" -H "Content-Type: application/json" \
  -d '{"id":3}' \
  "http://127.0.0.1:32168/api/v1/tools/skill_delete"
```

`skill_update` 是**合并更新**：只覆盖显式传入的字段，未传字段保持原值，避免调用方漏传把系统提示词清空。

## MCP 接入（WorkBuddy）

在自定义 MCP 配置里加一项（Claude-Desktop 格式）：

```json
{
  "mcpServers": {
    "go-stock": {
      "url": "http://127.0.0.1:32168/mcp",
      "headers": {
        "Authorization": "Bearer <token>"
      }
    }
  }
}
```

说明：

- 传输方式是 MCP Streamable HTTP，端点固定为 `/mcp`。
- 需要 go-stock 桌面端正在运行；应用退出后连接器不可用。
- token 在 `local-api.json` 中，重启应用不会变化（除非手动删除该文件）。
- 端口变化时只需改 URL 里的端口，token 不用换。
- 写工具是否出现取决于启动时的 `GO_STOCK_LOCAL_API_WRITE`：MCP 客户端 `tools/list` 看到的就是真实可用的集合，不会出现「列出来但调用报错」。

## 工具清单

### 行情与数据（只读，默认可用）

| 工具 | 说明 | 主要参数 |
| --- | --- | --- |
| `stock_quote` | A股/港股/美股实时行情 | `codes`（1-50 个，支持 `600519`、`sh600519`、`600519.SH`、`hk00700`、`usAAPL`） |
| `stock_kline` | K 线 | `code`、`period`（day/week/month/5m/15m/30m/60m）、`limit` |
| `stock_minute` | 当日分时 | `code` |
| `stock_search` | 代码/名称/行业搜索 | `keyword`、`limit` |
| `followed_stocks` | 自选股、成本、浮盈 | `group_id` |
| `market_overview` | 涨跌家数、涨跌停、情绪 | `days` |
| `sector_fund_flow` | 板块主力资金流排行 | `top`、`direction`（inflow/outflow） |
| `market_news` | 财联社电报快讯 | `limit` |
| `iwencai_query` | 问财自然语言选股 | `query`、`limit` |
| `ai_recommendations` | 本地 AI 推荐记录列表（**不含提示词正文**） | `keyword`、`stock_code`、`stock_name`、`bk_name`、`model_name`、`start_date`、`end_date`、`enable_alert`、`page`、`page_size` |
| `ai_recommendation_get` | 按 ID 读单条推荐的全部决策字段 | `id`、`with_prompts` |
| `ai_recommendation_prompts` | 按 ID 单独读提示词全文/预览 | `id`、`part`（system/user/both）、`max_length` |
| `ai_recommendation_stats` | 按股票聚合推荐池（桌面端「当日统计」口径） | `date`、`days` |

两点约定：

- `stock_quote` 的 `changePercent`/`changePrice`/`highRate`/`lowRate` 由接口按昨收价现算（数据层本身不落这几个值），并额外提供小写 `code` 键，方便程序取值。
- `followed_stocks` 的价格与涨跌幅读自本地缓存，随桌面端刷新；`changePercent` 为 0 可能只是尚未刷新，需要实时值请用 `stock_quote`。

#### AI 推荐记录为什么拆成四个工具

一条推荐记录同时存了 `system_prompt`（实测约 11.4k 字符）与 `user_prompt`（约 8.1k 字符）。旧版 `ai_recommendations` 直接整行返回，`limit=5` 就能产生 100KB+ 响应，超过 MCP 客户端的 token 上限后被截断落盘，等于没法用。现在按「读多少」分层：

| 想做的事 | 用哪个 | 响应规模 |
| --- | --- | --- |
| 看今天/某段时间选了哪些票、价位与评级 | `ai_recommendations` | 每条 ~0.7KB，长文本截断 160 字 |
| 看某一条的完整理由、风险、备注 | `ai_recommendation_get` | 单条 ~1KB |
| 看这条是哪个提示词版本产出的、正文是什么 | `ai_recommendation_prompts` | 可控，`part` + `max_length` 按需取 |
| 看推荐池按股票聚合后的全貌 | `ai_recommendation_stats` | 每只 ~0.3KB |

`ai_recommendations` 与 `ai_recommendation_get` 都会给 `systemPromptLength` / `userPromptLength`、`userPromptId`、`sysPromptVersion`、`promptHash`，调用方可据此判断值不值得再拉正文。兼容旧参数：`limit` 等价于 `page_size`，`stock_code` / `stock_name` 仍可用；多个筛选参数会按 `keyword → stock_code → stock_name → bk_name → model_name` 的优先级归并为一个模糊关键词（底层对代码/名称/板块/模型四列做 OR 匹配）。不带任何筛选时默认只查今天。

对应 GET 便捷端点：

```
GET /api/v1/ai/recommendations                        # 列表，支持 ?limit= / ?page_size=
GET /api/v1/ai/recommendations/stats?date=&days=      # 聚合统计
GET /api/v1/ai/recommendations/{id}?with_prompts=     # 单条详情
GET /api/v1/ai/recommendations/{id}/prompts?part=&max_length=   # 提示词
```

### 提示词模板与技能

| 工具 | 读写 | 说明 | 主要参数 |
| --- | --- | --- | --- |
| `prompt_templates_list` | 读 | 模板分页列表（返回内容摘要，不返回全文） | `name`、`type`、`content`、`page`、`page_size` |
| `prompt_template_get` | 读 | 模板详情（含完整正文与版本） | `id` |
| `prompt_template_save` | 写 | 新建或更新模板 | `id`、`name`、`content`、`type` |
| `prompt_template_delete` | 写 | 删除模板 | `id` |
| `skills_list` | 读 | 技能分页列表 | `name`、`category`、`enable`、`page`、`page_size` |
| `skill_get` | 读 | 技能详情（含系统提示词、示例） | `id` |
| `skill_create` | 写 | 新建技能 | `name`、`description`、`category`、`system_prompt`、`examples`、`trigger_keywords`、`mcp_server_ids`、`enable`、`sort_order` |
| `skill_update` | 写 | 部分更新技能 | `id` + 任意待改字段 |
| `skill_delete` | 写 | 删除技能 | `id` |
| `skill_set_enabled` | 写 | 启用 / 禁用技能 | `id`、`enable` |

写工具默认不出现，需 `GO_STOCK_LOCAL_API_WRITE=1`。

模板 `type` 目前前端使用中文取值：`模型系统Prompt`、`模型用户Prompt`；接口不做强校验，允许自定义。

### 历史 AI 分析报告

桌面端「研究中心」看到的分析记录，同一份数据也开放给第三方。

| 工具 | 说明 | 主要参数 |
| --- | --- | --- |
| `ai_reports_list` | 分页查询报告，默认只回摘要 | `stock_code`、`stock_name`、`question`、`model_name`、`chat_id`、`start_date`、`end_date`、`page`、`page_size`、`with_content` |
| `ai_report_get` | 按 ID 取全文 | `id` |
| `ai_report_latest` | 按股票代码取最近一篇全文 | `stock_code` |

便捷端点：`GET /api/v1/reports`、`GET /api/v1/reports/latest`、`GET /api/v1/reports/{id}`。

四处需要特别注意的约定：

**1. 多个筛选条件之间是「且」。** 桌面端搜索框走的是另一条查询（一个关键词同时匹配模型名/问题/股票名/代码，任一中即命中），接口层没有复用那条路径，否则按股票代码筛选会把模型名碰巧匹配的记录一起捞出来。真实数据上差别很大：某只票 + 指定模型，AND 是 0 条，OR 是 3812 条。

**2. `stock_code` 这个字段历史上有双重语义。** 除了真实代码（`sh600519`），还存了报告分类标签：`市场分析`（4471 条）、`agent`（3942 条）、`市场资讯`、`盘前策略`、`每日复盘`。因此：

- 传股票代码支持 `600519`、`sh600519`、`600519.SH`、`hk00700` 等写法，内部会归一化后匹配；
- 传分类标签按原样匹配，可以直接查「所有盘前策略」。

**3. 列表默认不返回正文。** 单篇正文平均约 9.5k 字，最长的超过 100 万字符，塞进列表会让响应失控。列表返回 `contentLength` 与 `questionPreview`，需要正文用 `ai_report_get`。`with_content=true` 可以一次带正文，但此时每页最多 20 条。

**4. 日期可以只传一端。** `start_date` 或 `end_date` 单独给就生效，对齐到当天起止；两端都给时取区间。格式 `YYYY-MM-DD` 或 `YYYY-MM-DD HH:mm:ss`。

按股票查「最新怎么看」：

```bash
curl -H "Authorization: Bearer <token>" \
  "http://127.0.0.1:32168/api/v1/reports/latest?stock_code=600438"
```

查某类报告：

```bash
curl -H "Authorization: Bearer <token>" \
  "http://127.0.0.1:32168/api/v1/reports?stock_code=盘前策略&start_date=2026-12-01&page_size=10"
```

分页跳转（只取摘要，再按需取详情）：

```bash
curl -H "Authorization: Bearer <token>" \
  "http://127.0.0.1:32168/api/v1/reports?model_name=glm&page=2&page_size=20"
curl -H "Authorization: Bearer <token>" \
  "http://127.0.0.1:32168/api/v1/reports/6586"
```

## 与桌面端 AI 同一套工具（agent 工具桥接）

除了上面这些手写接口，本地接口还会把**桌面端 AI 能调用的一整套工具**原样桥接出来。
工具源就是 agent 的静态工具快照（`agent.BuiltinToolsForBridge`），因此：

- 口径一致：桌面端 AI 能查的东西，第三方也能查；agent 以后加工具，这里自动跟上，不需要改代码；
- 命名一致：桥接工具沿用 agent 的驼峰命名（`GetStockKLine`、`QueryIwencai`、`SelectAStock`……），与手写接口的小写下划线命名（`stock_kline`）并存；
- 参数一致：参数 JSON Schema 由 agent 的工具定义直接翻译，`GET /api/v1/tools` 里能看到完整 `inputSchema`；
- 可见性一致：需要单独 API Key 的工具（问财、通达信等）只有在桌面端配好 Key 之后才会出现，与 AI 看到的清单相同。

典型覆盖面：

| 域 | 代表工具 |
| --- | --- |
| 行情与 K 线 | `GetStockKLine`、`GetStockMinuteData`、`GetStockInfo`、`GetStockCallAuction`、`GetTdxMinuteTrend` |
| 资金与筹码 | `GetStockMoneyData`、`GetStockHistoryMoneyData`、`GetBkFundFlowRank`、`GetIndustryMoneyRank`、`GetMutualTop10Deal`、`GetTdxTickData` |
| 龙虎榜与异动 | `GetLongTigerList`、`GetLhbSeatDetail`、`QueryTdxUnusualEvents`、`AnalyzeTdxUnusualMarketPulse`、`QueryTdxUnusualHotStocks` |
| 涨停与情绪 | `GetUplimitLadder`、`GetUplimitHotStocks`、`GetUplimitExplodedStocks`、`GetTopicRotation`、`HotspotDiscovery` |
| 选股器 | `SelectAStock`、`SelectHKStock`、`SelectUSStock`、`SearchStockByIndicators`、`FilterStocks`、`HotStrategyTable` |
| 基本面与研报 | `GetStockFinancialInfo`、`QueryFinance`、`QueryManagement`、`GetStockResearchReport`、`GetStockNotice`、`SearchAnnouncement` |
| 宏观与资讯 | `QueryMacro`、`GetEconomicData`、`GetWorldBankIndicator`、`SearchNews`、`GetClsCalendar`、`GetInvestCalendar` |
| AI 分析 | `AiRecommendStocks`、`GetAIAnalysisContent`、`FinancialQA`、`IndustryResearch`、`ComparableCompanyAnalysis`、`StockEarningsReview` |
| 知识库 / 记忆 | `SearchKnowledgeBase`、`SearchAllKnowledge`、`SearchLongTermMemory` |

调用方式与手写接口完全一致：

```bash
# 查 K 线（参数名沿用 agent 定义）
curl -X POST -H "Authorization: Bearer <token>" -H "Content-Type: application/json" \
  -d '{"stockCode":"sh600519","kType":"day","limit":60}' \
  "http://127.0.0.1:32168/api/v1/tools/GetStockKLine"

# 看某个工具要什么参数
curl -H "Authorization: Bearer <token>" "http://127.0.0.1:32168/api/v1/tools" \
  | jq '.data[] | select(.name=="GetStockKLine") | .inputSchema'
```

三个约定：

**1. 返回形状。** agent 工具的历史返回不统一：有的返回 JSON 字符串，有的返回 Markdown。桥接层统一处理——能解析成 JSON 就原样透出对象/数组，否则包成 `{"text": "..."}`，保证 `data` 字段始终是合法 JSON，不会被转义成一整段字符串。

**2. 超时。** agent 里不少工具直连上游数据源、不读 `context`，桥接层用独立 goroutine + `select` 强制收敛：常规 90 秒、AI 生成类（`AiRecommendStocks`、`FinancialQA`、`IndustryResearch` 等）240 秒、高危 60 秒。超时返回 `504 timeout`。

**3. AI 分析类会真的调用大模型。** `AiRecommendStocks`、`GetAIAnalysisContent`、`FinancialQA` 这类工具会用桌面端配置的模型 Key 跑一次完整分析，耗时与 token 消耗都是真实成本。给第三方开放前请确认这一点。

### 高危工具（默认不开放）

以下工具**不会**出现在默认清单里，必须 `GO_STOCK_LOCAL_API_DANGEROUS=1` 重启后才注册：

| 工具 | 后果 |
| --- | --- |
| `PlaceBinanceOrder` / `CancelBinanceOrder` / `PlaceOKXOrder` / `CancelOKXOrder` | 真实资金下单与撤单 |
| `CreateMCPServer` / `UpdateMCPServer` / `DeleteMCPServer` / `EnableMCPServer` / `TestMCPServer` | 改 MCP 服务配置，等价于引入任意命令执行 |
| `MarkdownToImage` | 把内容渲染成 PNG 写进本地磁盘 |

这类能力没有设置页开关：一次误点就可能把「账户能下单」开放给任何持有 token 的本机程序，所以只接受进程级配置（环境变量），且每次启动都要重新确认。

## 故障排查

| 现象 | 原因与处理 |
| --- | --- |
| `401 unauthorized` | token 不对；在设置页重新复制，或确认是否刚重置过 token |
| `403 forbidden` | 请求不是从本机发出，或 `Host` 不是 127.0.0.1/localhost |
| `403 write_disabled` | 写工具未启用；到设置页打开「允许写入」 |
| `403 danger_disabled` | 高危工具未开放；需要 `GO_STOCK_LOCAL_API_DANGEROUS=1` 重启 |
| `403 domain_disabled` | 该工具所属业务域被关掉；到设置页「业务域订阅」里重新勾选，或用「全部启用」预设 |
| 写工具在 `tools/list` 里看不到 | 同上，属于预期行为 |
| 桥接工具（`GetStockKLine` 等）一个都没有 | 启动时数据库未就绪或工具装配失败，看日志里「本地接口已桥接 agent 工具」这条是否有输出 |
| 找不到 `QueryIwencai`、`SelectAStock` | 对应 API Key 没配（问财 Key / 通达信），配好后重启应用才会出现 |
| `504 timeout` 出现在 AI 分析类工具 | 模型响应超过 240 秒上限，换更快的模型或改用桌面端跑 |
| 设置页开关是灰的、无法切换 | 被环境变量接管，页面会显示具体是哪个变量；移除后重启应用即可 |
| 改了模板但 AI 还用旧内容 | 确认写操作成功（返回的 `version` 是否变化）；本次改动已接缓存失效，若仍是旧内容请检查是否改的是另一个模板 ID |
| 连接被拒绝 | 桌面端没启动，或本地接口被 `GO_STOCK_LOCAL_API=off` 关闭 |
| 端口不是 32168 | 默认端口被占用，已自动顺延；以 `local-api.json` 为准 |
| `market_overview` 返回空 | 本地统计缓存还没写入，确认定时任务「异动数据保存」在运行 |
| `iwencai_query` 报密钥未配置 | 先在 go-stock 设置里填写 `IwencaiApiKey` |
| `502 upstream_error` | 上游行情/新闻源临时不可用，稍后重试 |

## 边界说明

- 「只读」指默认不提供写接口，但部分查询会触发行情缓存刷新（例如 `stock_quote` 会更新本地行情快照），这是数据缓存行为，不改变用户的自选、持仓与配置。
- 开启写能力后，持有 token 的任何本机程序都可以改提示词模板、技能、自选分组、概念与交易计划，还能向钉钉/飞书推送消息。token 文件权限是 0600，但仍建议只在自己可控的机器上开启，用完到设置页关掉即可（立即生效，无需重启）。
- 桥接工具里有真实资金下单能力（币安/OKX），它被单独放在 danger 级。除非你确实要让外部程序下单，不要开 `GO_STOCK_LOCAL_API_DANGEROUS`。
- 该接口面向本机进程间协作，不是公网 API；不要做端口转发把它暴露到外网。
