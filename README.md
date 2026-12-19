<h1 align="center"><img src="./build/appicon.png" width="56" alt="" style="vertical-align: middle" />&nbsp;go-stock</h1>

<p align="center"><strong>面向个人投资研究的桌面智能分析工作台</strong></p>

<p align="center">基于 Wails、Vue 3 和大语言模型，为用户提供股票、基金、行情、K 线、资讯、AI 智能体、知识库与本地工具集成能力。</p>

<p align="center">
  <a href="https://github.com/ArvinLovegood/go-stock/releases"><img src="https://img.shields.io/github/v/release/ArvinLovegood/go-stock?style=flat-square" alt="GitHub Release" /></a>
  <a href="https://github.com/ArvinLovegood/go-stock/stargazers"><img src="https://img.shields.io/github/stars/ArvinLovegood/go-stock?style=flat-square" alt="GitHub Stars" /></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-GPLv3-blue?style=flat-square" alt="License" /></a>
  <a href="https://deepwiki.com/ArvinLovegood/go-stock"><img src="https://deepwiki.com/badge.svg" alt="Ask DeepWiki" /></a>
</p>

> ⚠️ **重要提示**：go-stock 仅用于学习、研究和个人工作流辅助，不构成投资建议。市场存在不确定性，请独立判断并谨慎决策。

## 目录

- [核心能力](#核心能力)
- [平台与兼容性](#平台与兼容性)
- [快速开始](#立即体验)
- [使用文档](#使用文档)
- [本地 REST + MCP 接入](#本地-rest--mcp-接入)
- [开发与构建](#开发与构建)
- [支持的大模型平台](#支持的大模型平台)
- [社区与支持](#社区与支持)
- [更新日志](#-更新日志)
- [许可证](#license)

[//]: # ([![star]&#40;https://gitcode.com/ArvinLovegood/go-stock/star/badge.svg&#41;]&#40;https://gitcode.com/ArvinLovegood/go-stock&#41;)

[//]: # (## 💖 赞助商 &#40;Sponsors&#41;)

[//]: # (### 🌟[Anspire开放平台]&#40;https://open.anspire.cn/?share_code=OMSTE9LW&#41;，一Key同时启用全球热门大模型和联网搜索，无需科学上网，含免费额度)

[//]: # ([![Anspire开放平台]&#40;./build/screenshot/anspire-ai.png&#41;]&#40;https://open.anspire.cn/?share_code=OMSTE9LW&#41;)

[//]: # ()
[//]: # (<table>)

[//]: # (<tr>)

[//]: # (<td width="180">)

[//]: # (<a href="https://open.anspire.cn/?share_code=OMSTE9LW">)

[//]: # (<img src="./build/screenshot/anspire-logo.png" alt="Anspire" width="150">)

[//]: # (</a>)

[//]: # (</td>)

[//]: # (<td>)

[//]: # (感谢 <a href="https://open.anspire.cn/?share_code=OMSTE9LW">Anspire开放平台</a> 赞助了本项目！安思派AI服务平台&#40;Anspire Open&#41;是面向智能体时代的领先的基础设施提供商，现已上线AI联网搜索、AI模型服务、OpenClaw部署、无忧养虾服务。新用户立赠2500点，可体验平台下的任意产品。</td>)

[//]: # (</tr>)

[//]: # (<tr>)

[//]: # (<td width="180">)

[//]: # (<a href="https://www.compshare.cn/?ytag=GPU_YY_YX_git_go-stock">)

[//]: # (<img src="./build/screenshot/uclound.png" alt="UCloud" width="150">)

[//]: # (</a>)

[//]: # (</td>)

[//]: # (<td>)

[//]: # (感谢 <a href="https://www.compshare.cn/?ytag=GPU_YY_YX_git_go-stock">优云智算</a> 赞助了本项目！优云智算是UCloud旗下AI云平台，主打包月、按次的高性价比 国模Agent Plan套餐，同时提供官转稳定海外模型。支持接入 Claude Code、Codex 及 API 调用。支持企业高并发、7*24技术支持、自助开票。通过此链接注册的用户，可得免费5元平台体验金！        )

[//]: # (</td>)

[//]: # (</tr>)

[//]: # (</table>)

### 🌟公众号
![微信公众号二维码](build/screenshot/wxgzh.jpg)

### 📈 交流群

- QQ主群：[点击链接加入群聊【go-stock交流群】：491605333(已满会定期清理，随缘入群)](http://qm.qq.com/cgi-bin/qm/qr?_wv=1027&k=0YQ8qD3exahsD4YLNhzQTWe5ssstWC89&authKey=usOMMRFtIQDC%2FYcatHYapcxQbJ7PwXPHK9OypTXWzNjAq%2FRVvQu9bj2lRgb%2BSZ3p&noverify=0&group_code=491605333)
- QQ次群：[点击链接加入群聊【go-stock交流群2】：892666282](https://qm.qq.com/q/iF6WMsm4BG)
- QQ备用群：[点击链接加入群聊【go-stock备用群】：1126703125](https://qm.qq.com/q/5rRQZW3Ahq)
- 硅基流动(siliconflow)，注册即送2000万Tokens，[注册链接](https://cloud.siliconflow.cn/i/foufCerk)


## 核心能力

| 领域 | 能力 |
| --- | --- |
| 多市场行情 | A 股、港股、美股、场内 ETF、基金与合约行情；分时、盘口、逐笔、资金流与集合竞价 |
| 技术分析 | K线、复权、通用指标、成交量分布、神奇九转、背离、波浪理论、测量与专业绘图 |
| AI 智能体 | React、PlanExecute、DeepAgents 三种模式；150+ 数据工具、技能、MCP、视觉理解与多轮记忆 |
| 研究工作流 | 知识库、长期记忆、提示词模板、研报公告、龙虎榜、游资席位、政策新闻与宏观数据 |
| 复盘与策略 | 每日复盘、盘前策略、提示词回测、推荐收益回测、MASS 扫描与多周期信号 |
| 自动化与通知 | 预警监控、定时任务、交易日志、飞书、钉钉及桌面通知 |
| 本地集成 | REST 与 MCP Streamable HTTP；回环监听、Token 鉴权、域订阅和三级权限控制 |

### 🎬 视频演示：AI 分析

https://github.com/user-attachments/assets/0c3ccf29-9c6c-4ff5-b936-f71accee8909

> GitHub 会将上面的链接渲染为内嵌视频播放器 · 更多视频见 [docs/videos/](docs/videos/) 目录。

## 平台与兼容性

- 主要开发和验证平台：Windows 10+
- 当前提供 Windows、Linux 和 macOS 发布产物
- 桌面端基于 Wails；前端基于 Vue 3、Vite、NaiveUI/TDesign
- 后端基于 Go、现代纯 Go SQLite 驱动与 Eino Agent 框架

## 使用文档

完整文档入口：

- [小白入门使用手册（零基础）](docs/小白入门使用手册.md)
- [小白设置页面使用说明](docs/小白设置页面使用说明.md)
- [快速开始指南](docs/快速开始指南.md)
- [go-stock 使用手册（完整功能）](docs/go-stock使用手册.md)
- 专题文档：[后台买卖点信号监控](docs/后台买卖点信号监控.md) | [合约行情功能说明](docs/合约行情功能说明.md) | [OKX 自动交易参数详解](docs/OKX自动交易设置参数详解.md) | [2026.10-11 新增功能说明](docs/2026.10-11新增功能说明.md) | [2026.11 新功能说明](docs/2026.11新功能介绍与使用说明.md) | [2026.12 新功能说明](docs/2026.12新功能介绍与使用说明.md) | [Agent 常驻选股工具](docs/Agent常驻选股工具使用说明.md)

## 开发与构建
项目由 **Go + Wails + Vue 3 + Vite** 构建，桌面端 Go 服务通过 Wails 暴露给前端。

| 目录 | 职责 |
| --- | --- |
| `frontend/src` | Vue 3 桌面界面、图表、AI 对话与状态管理 |
| `frontend/wailsjs` | Wails 生成的前端绑定与类型声明 |
| `backend/` | 数据采集、数据库、LLM/Agent、工具、通知与本地 REST/MCP API |
| `docs/` | 用户手册与专题说明 |
| `build/` | 应用图标、内置数据和构建产物相关资源 |

当前基线要求以 `go.mod` 与 `frontend/package.json` 为准；仓库基线为 Go 1.27、Node.js 20.19+（或更高兼容版本）、npm 和 Wails CLI。

```bash
# 安装前端依赖并启动桌面端开发模式
cd frontend
npm install
cd ..
wails dev

# 前端单独构建
cd frontend
npm run build

# 桌面应用构建（由 wails.json 使用 frontend 构建脚本）
wails build
```

Linux 平台的系统依赖与分发说明见 [Linux 构建指南](docs/BUILD_LINUX.md)。运行前端或构建时请先使用项目的 Go/Node 依赖版本；旧版工具链可能因依赖版本不兼容而失败。

## 本地 REST + MCP 接入
启动后在本机 `127.0.0.1:32168` 提供接口，同时支持 REST 与 MCP Streamable HTTP，可把 go-stock 作为连接器接入 WorkBuddy 等 MCP 客户端。仅回环访问、token 鉴权；默认暴露**与桌面端 AI 相同的整套工具**（行情/K线/资金流、龙虎榜、涨停梯队、选股器、研报公告、宏观、AI 深度分析与历史报告，共 170+ 个），agent 新增工具后自动跟进。工具按三级授权：只读默认可用，修改本地数据随「允许写入」开关生效，真实资金下单/写文件/MCP 服务管理等高危能力需 `GO_STOCK_LOCAL_API_DANGEROUS=1` 显式开启。还可选「业务域订阅」——按用途只保留需要的域（如行情+选股+AI），把其余工具从 REST 与 MCP 清单里整个摘掉，减轻客户端上下文压力。开关、地址、token、域订阅与工具权限都在「设置 → 本地接口」里管理，即时生效。
详见：[本地接口文档](docs/local-api.md)

## 立即体验
[//]: # (- 安装版：[go-stock-amd64-installer.exe]&#40;https://github.com/ArvinLovegood/go-stock/releases&#41;)
- 绿色版：[go-stock-windows-amd64.exe](https://github.com/ArvinLovegood/go-stock/releases)
- Windows 压缩版：[go-stock-windows-amd64.zip / go-stock-windows-arm64.zip](https://github.com/ArvinLovegood/go-stock/releases)，解压后运行其中的 exe。
- Linux 压缩版：[go-stock-linux-amd64.zip / go-stock-linux-arm64.zip](https://github.com/ArvinLovegood/go-stock/releases)，解压后运行（如无法执行请先 `chmod +x go-stock-linux-*`）。
- MACOS绿色版：[go-stock-darwin-universal](https://github.com/ArvinLovegood/go-stock/releases)

[//]: # (- MACOS安装版：[go-stock-darwin-universal.pkg]&#40;https://github.com/ArvinLovegood/go-stock/releases&#41;)


## 支持的大模型平台
| 模型 | 状态 | 备注                                                                                                                                                                                                                                                                |
| --- | --- |-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| [OpenAI](https://platform.openai.com/) | ✅ | 可接入任何 OpenAI 接口格式模型                                                                                                                                                                                                                                               |
| [Ollama](https://ollama.com/) | ✅ | 本地大模型运行平台                                                                                                                                                                                                                                                         |
| [LMStudio](https://lmstudio.ai/) | ✅ | 本地大模型运行平台                                                                                                                                                                                                                                                         |
| [AnythingLLM](https://anythingllm.com/) | ✅ | 本地知识库                                                                                                                                                                                                                                                             |
| [DeepSeek](https://www.deepseek.com/) | ✅ | deepseek-flash / deepseek-v4-pro（deepseek-chat、deepseek-reasoner 已于 2026.07 退役） |
| [智谱AI](https://open.bigmodel.cn/) | ✅ | GLM 系列模型（GLM-5.4 等），含 GLM Coding Plan |
| [字节豆包(火山引擎)](https://www.volcengine.com/) | ✅ | 豆包系列（Seed Evolving/2.0 等），含 Ark Plan/Coding 套餐 |
| [阿里云百炼](https://dashscope.aliyun.com/) | ✅ | 通义千问系列（Qwen3.8 等），含 Token Plan/Coding Plan |
| [Moonshot](https://platform.kimi.com/) | ✅ | 月之暗面 Kimi（K3/K3.1 Pro；K2 系列 2026.12 退役） |
| [腾讯混元](https://hunyuan.cloud.tencent.com/) | ✅ | 腾讯混元大模型，含 TokenHub Hy4 系列与 Token Plan/Coding Plan |
| [讯飞星火](https://xinghuo.xfyun.cn/) | ✅ | 星火认知大模型，含星火X系列（X2.6）与星辰MaaS |
| [MiniMax](https://platform.minimaxi.com/) | ✅ | MiniMax 大模型（M3/M3.1-Flash，api.minimax.cn），含 M Plan |
| [小米MiMo](https://www.xiaomimimo.com/) | ✅ | 小米 MiMo，含 TokenPlan 套餐                                                                                                                                                                                                                                   |
| [Google Gemini](https://ai.google.dev/gemini-api/docs) | ✅ | 原生 Gemini API 接入（Gemini 4 Argon/Hydrogen 等） |
| [ModelScope 魔搭](https://modelscope.cn/) | ✅ | API-Inference 免费额度推理 |
| [Groq](https://groq.com/) | ✅ | 超低延迟推理平台 |
| [腾讯云TokenHub](https://cloud.tencent.com/product/tokenhub) | ✅ | 一站式大模型网关（混元/DeepSeek/GLM/Kimi 等），含 Token Plan/Coding Plan |
| [大模型聚合平台](https://cloud.siliconflow.cn/i/foufCerk) | ✅ | 如：[硅基流动](https://cloud.siliconflow.cn/i/foufCerk)，[火山方舟](https://www.volcengine.com/experience/ark?utm_term=202502dsinvite&ac=DSASUQY5&rc=IJSE43PZ) |

## 社区与支持

欢迎通过 Issue 提交问题和功能建议，通过 Pull Request 参与改进。

- [提交 Bug 或功能建议](https://github.com/ArvinLovegood/go-stock/issues)
- [参与项目贡献](CONTRIBUTING.md)
- [查看安全政策](SECURITY.md)

### 支持开源计划
| 赞助计划	                           | 赞助等级	          | 权益说明                                                   |
|:--------------------------------|----------------|:-------------------------------------------------------|
| 每月 0 RMB	                       | vip0	          | 🌟 全部功能,软件自动更新(从GitHub下载),自行解决github平台网络问题。            |
| ~~每月赞助 18.8 RMB<br>每年赞助 120 RMB~~		 | ~~vip1~~	          | ~~💕 全部功能,软件自动更新(从CDN下载),更新快速便捷。AI配置指导，提示词参考等~~ ⚠️ **已停售，推荐赞助 VIP2**            |
| 每月赞助 28.8 RMB<br>每年赞助 240 RMB		 | vip2	          | 💕 VIP0全部功能,启动时自动同步最近24小时市场资讯(包括外媒简讯)，go-stock Ai助手等   |
| 每月赞助 X RMB			                   | vipX	          | 🧩 更多计划，视go-stock开源项目发展情况而定...(承接GitHub项目README广告推广💖) |

## 🧩 重大功能开发计划
| 功能说明            | 状态 | 备注                                                                                                       |
|-----------------|----|----------------------------------------------------------------------------------------------------------|
| AI 输出完整性与 K 线体验升级 | ✅ | 输出截断自动续写、流中断提示、K线名称自动补全、拼音首字母与快捷搜索（2026.10 - 2026.11） |
| 全市场与 MASS 预警扫描 | ✅ | 15 路指标组合体系 + SMI 区域信号（日K扩展满分 19 路，含 BIAS/K线形态/获利盘/多周期共振）、全市场信号扫描（板块/概念过滤）、MASS 反转预警扫描与 Excel 导出（2026.11） |
| 首页资金流向看板 | ✅ | 板块/概念资金流向并排对比、排名/趋势双视图、播放回放、成分股下钻、可折叠（2026.11） |
| 自选股筹码数据 | ✅ | 股东户数、环比、筹码集中度，月度本地缓存，卡片与表格双展示（2026.11） |
| 合约行情与 OKX 自动交易 | ✅ | 永续合约榜单与衍生指标、OKX 模拟盘/实盘信号自动下单、趋势扫描与趋势跟随自动调池（2026.10） |
| 后台买卖点信号监控 | ✅ | 股票/OKX 双池常驻监控、按票多周期、指标组合模式（score/any/all 自选路由）、板块/概念过滤、快捷指数切换、系统/飞书/钉钉/语音提醒、信号流水与收益统计（2026.09 - 2026.11） |
| AI 视觉理解（图片对话） | ✅ | 截图问股/K线图分析，上传/粘贴/URL多方式输入，多模型自动适配（2026.09） |
| 提示词模板回测 | ✅ | 历史行情重放+防未来数据机制，胜率/回撤/夏普/Jaccard稳定性等指标对比多个提示词模板（2026.09） |
| 推荐回测统计 | ✅ | AI推荐个股按持有期计算实际收益并与沪深300对比，按模型/提示词/评级多维统计（2026.09） |
| 每日复盘与盘前策略 | ✅ | 独立菜单，AI自动生成复盘报告与盘前必读，交易日定时执行+飞书/钉钉推送（2026.09） |
| 游资动向与游资席位识别 | ✅ | 龙虎榜席位明细+知名游资席位映射表（2026.08版）+游资名录维护（2026.09） |
| 部委政策新闻 | ✅ | 政策新闻聚合+部门筛选，政策工具接入AI智能体（2026.09） |
| K线六项技术指标 | ✅ | 成交量分布VPVR/神奇九转/自动背离(RSI/MACD/KDJ)/BBI/涨跌停价位线/威斯波浪（2026.08） |
| K线订单流与筹码分布 | ✅ | 逐笔口径订单流窗格（双向柱/CumDelta/买压/脉冲/吸收/失衡/背离/多空评分）+时段热力图+筹码分布（随主图范围、悬停截止、POC/ValueArea），SQLite缓存+动态大单阈值（2026.12） |
| Agent 自我进化层 | ✅ | 内置SOUL.md进化规则种子，任务后自动内省沉淀经验，开箱即用（2026.09） |
| 股指期货持仓分析（期指多空） | ✅ | IF/IH/IC/IM 多空持仓趋势+现货指数对照+期指多空 AI 数据工具（2026.08） |
| 技能广场 | ✅ | 技能分享社区：打包上传、浏览下载、VIP 技能权限、一键导入本地（2026.08） |
| MCP OAuth 授权 | ✅ | MCP 服务器 OAuth 2.1 浏览器授权，工具列表全局缓存提速（2026.08） |
| 飞书 AI 运行进度卡片 | ✅ | 占位卡片+分析步骤流式刷新+多轮记忆开关（2026.08） |
| DeepAgents 模式          | ✅  | 内置任务规划、子 Agent 委派、文件系统与 StreamingShell 集成，Agent 可读取源码运行脚本（2026.08）                                                                       |
| 技能管理（Skill）           | ✅  | 基于 eino ADK skill 中间件的渐进式提示词注入，支持导入 ZIP 技能包、在线编辑、CodeMirror 6 代码高亮（2026.08）                                                              |
| 对话摘要中间件               | ✅  | 集成 eino ADK summarization，超阈值自动摘要历史，避免上下文溢出（2026.08）                                                                                   |
| 提示词模板 API 提供给 AI 调用  | ✅  | OpenAI 工具处理器 + Eino ADK 工具包装器，Agent 可查询使用提示词模板（2026.08）                                                                                  |
| 知识库与长期记忆 | ✅ | chromem-go 向量库，私有文档库+跨会话经验召回+用户画像学习（2026.08） |
| ToolSearch 动态工具检索 | ✅ | DeepAgents 模式下 MCP 工具按需检索加载（2026.08） |
| 波浪理论绘图与测量画框 | ✅ | 5浪结构+斐波那契+测量画框+13种专业绘图工具（2026.07） |
| 集合竞价与个股资金流向 | ✅ | 通达信MAC协议，A股/港美股分流，支持港股资金流向（2026.07） |
| 每日操作计划 | ✅ | 多情景预案+盘中自动预警（2026.07） |
| 飞书应用机器人 | ✅ | 手机端AI助手，飞书卡片协议2.0（2026.07） |
| 概念标签与分组管理 | ✅ | 多标签/筛选/新建，16个AI工具管理分组与概念（2026.07） |
| Ai智能选股          | ✅  | Ai智能选股功能(市场行情-》AI总结/AI智能体功能)                                                                             |
| ETF支持 | ✅ | 场内ETF基金搜索与显示，多周期K线（2026.07）                                                                                    |
| 美股支持            | ✅  | 美股数据支持                                                                                                   |
| 港股支持            | ✅  | 港股数据支持                                                                                                   |
| 多轮对话            | ✅  | AI分析后可继续对话提问                                                                                             |
| 自定义AI分析提问模板     | ✅  | 可配置的提问模板 [v2025.2.12.7-alpha](https://github.com/ArvinLovegood/go-stock/releases/tag/v2025.2.12.7-alpha) |
| 不再强制依赖Chrome浏览器 | ✅  | 默认使用edge浏览器抓取新闻资讯                                                                                        |

## 👀 更新日志

完整更新日志已按月整理至 [docs/changelog/](docs/changelog/) 目录，每月一个文件。索引如下：

| 月份 | 主要更新 |
| --- | --- |
| [2026 年 12 月](docs/changelog/2026-12.md) | K线 AI 分析面板、AI 思考过程分离、只读公告频道、板块/概念 K 线、资金流向图 line-race 风格、启动提速、V1 赞助码强制联网校验 |
| [2026 年 11 月](docs/changelog/2026-11.md) | 15 路买卖点组合体系、SMI 区域信号、MASS 预警扫描、股东户数与筹码集中度、资金流向图双视图 |
| [2026 年 10 月](docs/changelog/2026-10.md) | 合约行情与合约 K 线、OKX 自动交易、K线拼音首字母搜索、回测同日横截面调整 |
| [2026 年 9 月](docs/changelog/2026-09.md) | 后台买卖点信号监控、提示词模板回测、Linux 支持、每日复盘与盘前策略、AI 视觉理解 |
| [2026 年 8 月](docs/changelog/2026-08.md) | DeepAgents 重大升级、技能系统与技能广场、K线六项技术指标、期指多空、知识库与长期记忆 |
| [2026 年 5 月](docs/changelog/2026-05.md) | SATS 自感知趋势指标、13 个 TV 指标集成、基金 K 线与前十大持仓 |
| [2026 年 4 月](docs/changelog/2026-04.md) | React/PlanExecute 代理模式、MCP 工具调用、节假日与异动工具 |
| [2026 年 3 月](docs/changelog/2026-03.md) | 新增 AI 助手功能 |
| [2026 年 2 月](docs/changelog/2026-02.md) | 完善 AI 推荐股票与数据查询 |
| [2026 年 1 月](docs/changelog/2026-01.md) | AI 分析报告与推荐股票历史数据 |
| [2025 年 12 月](docs/changelog/2025-12.md) | AI 思考模式与热门选股策略 |
| [2025 年 11 月](docs/changelog/2025-11.md) | 带频率权重的情感分析 |
| [2025 年 10 月](docs/changelog/2025-10.md) | AI 智能体功能开关 |
| [2025 年 9 月](docs/changelog/2025-09.md) | 机构/券商研究报告 AI 工具 |
| [2025 年 8 月](docs/changelog/2025-08.md) | AI 智能体聊天功能 |
| [2025 年 7 月](docs/changelog/2025-07.md) | 软件自动更新、macOS 支持、迷你分时图 |
| [2025 年 6 月](docs/changelog/2025-06.md) | 研报、龙虎榜、财经日历、指标选股、行业研究 |
| [2025 年 5 月](docs/changelog/2025-05.md) | 个股资金流向、盘口数据、行业排名、资金趋势 |
| [2025 年 4 月](docs/changelog/2025-04.md) | 市场行情模块、资讯 AI 分析总结、港美股 K 线优化 |
| [2025 年 3 月](docs/changelog/2025-03.md) | 基金估值净值监控、多提示词模板、AI 定时分析 |
| [2025 年 2 月](docs/changelog/2025-02.md) | 港股/美股数据支持、弹幕功能、AI 对话提问 |
| [2025 年 1 月](docs/changelog/2025-01.md) | AI 大模型分析股票功能 |

> 💡 最新动态详见 [2026 年 12 月更新日志](docs/changelog/2026-12.md)；历史重大更新（含功能截图）已并入对应月份的更新日志；文档层面的变更记录见 [CHANGELOG-2026.12.md](docs/CHANGELOG-2026.12.md)。

## 📸 功能截图
### 首页大盘情绪看板
![首页](build/screenshot/home-dashboard.png)
### 市场统计与资讯聚合
![市场统计](build/screenshot/market-news.png)
### 股票自选（卡片视图）
![自选卡片](build/screenshot/watchlist-cards.png)
### 股票自选（表格视图）
![自选表格](build/screenshot/watchlist-table.png)
### 个股资金流向
![个股资金流向](build/screenshot/stock-fund-flow.png)
### 板块/概念资金流向
![板块资金流向](build/screenshot/sector-fund-flow.png)
### K线分析
![K线分析](build/screenshot/kline-analysis.png)
### AI 智能体助手
![AI智能体助手](build/screenshot/ai-agent.png)
### 资讯 AI 解读
![资讯AI解读](build/screenshot/news-ai-analysis.png)
### 预警通知
![预警通知](build/screenshot/alert-notifications.png)

## 💕 感谢以下项目
- [NaiveUI](https://www.naiveui.com/)
- [Wails](https://wails.io/)
- [Vue](https://vuejs.org/)
- [Vite](https://vitejs.dev/)
- [Tushare](https://tushare.pro/register?reg=701944)



## ⭐ Star History
<a href="https://www.star-history.com/?repos=ArvinLovegood%2Fgo-stock&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=ArvinLovegood/go-stock&type=date&theme=dark&legend=top-left&sealed_token=v0N4_yMF24lv7OpfWCO3O1wo4Uwy0VjIsJ5qwwsIwEF4A56MdI6nHkqhEzkKymHUvmjlD78zvdwTfg2D0JMcQNt-_KyxVlg7QWPCgln7DXSB7yr2lyYp5g" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=ArvinLovegood/go-stock&type=date&legend=top-left&sealed_token=v0N4_yMF24lv7OpfWCO3O1wo4Uwy0VjIsJ5qwwsIwEF4A56MdI6nHkqhEzkKymHUvmjlD78zvdwTfg2D0JMcQNt-_KyxVlg7QWPCgln7DXSB7yr2lyYp5g" />
   <img alt="Star History Chart" src="https://api.star-history.com/chart?repos=ArvinLovegood/go-stock&type=date&legend=top-left&sealed_token=v0N4_yMF24lv7OpfWCO3O1wo4Uwy0VjIsJ5qwwsIwEF4A56MdI6nHkqhEzkKymHUvmjlD78zvdwTfg2D0JMcQNt-_KyxVlg7QWPCgln7DXSB7yr2lyYp5g" />
 </picture>
</a>

## 🤖 状态
![Alt](https://repobeats.axiom.co/api/embed/40b07d415a42c2264a18c4fe1b6f182ff1470687.svg "Repobeats analytics image")

## 🐳 关于技术支持申明
- 本软件基于开源技术构建，使用Wails、NaiveUI、Vue、AI大模型等开源项目。 技术上如有问题，可以先向对应的开源社区请求帮助。
- 开源不易，本人精力和时间有限，如需一对一技术支持，请先赞助。联系QQ(备注 技术支持)：506808970

[//]: # (<img src="./build/wx.jpg" width="301px" height="402px" alt="ArvinLovegood">)


| 技术支持方式                          | 赞助(元) | 
|:--------------------------------|:-----:|
| 加 QQ：506808970                  | 100/次 |
| 长期技术支持（不限次数，新功能优先体验等）           | 5000  |                  



## License
[GNU GPLv3](LICENSE)
