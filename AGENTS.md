# AGENTS.md

本文件面向在本仓库工作的开发者与 agent。终端用户文档见 [`README.md`](README.md)（中文）与 [`docs/README.en.md`](docs/README.en.md)（英文）。

**先读本页的硬规则和文档地图，再按需打开 `docs/dev/` 下对应的文件。** 不要一开始通读全部文档。

## 硬规则（先记住）

1. 这是 **Go 编写的本地可执行程序**，网页界面嵌入在二进制里，不是 npm 包或浏览器扩展。发布物是 `scripts/build-ci.sh` 打包的便携目录，以及 `Dockerfile` 构建的 Linux 容器镜像；不要引入需要额外安装步骤的运行依赖，也不要把构建产物提交到仓库。
2. 生成物不进提交：`dist/`、`web/dist/`（只保留 `.gitkeep`）、`*.syso`、`*.db*`、`config.toml`、`data/`、`logs/`、`.tmp-*`、`web/node_modules/`。所有文本文件为 LF。
3. 三层边界不可跨越：输入层只把平台消息转成 `domain.Event`；中间层维护排序、样式、队列和历史，并把消息与在场数据传给消费层；消费层只消费 `domain.Message` / `domain.PresenceData` / `domain.Present`，网页弹幕消费层自行负责在场名单的保留、过期、清除和人数统计。消费层不得解析平台原始协议，输入层不得生成展示文字。
4. 一个平台同一时间只能有一种连接方式：哔哩哔哩为 `web|official`，快手为 `web|companion|relay`，AcFun 为 `anonymous|login`，YouTube 为 `official|web`，Twitch 为 `eventsub|irc`。平台判断、连接重连、登录限制都属于输入层。
5. `(platform, kind, source_id)` 是消息样式的唯一身份；普通弹幕的 `source_id` 固定为 `chat`。礼物目录里的 `source_id` 必须与礼物事件一致，刷新只新增或更新，不删除已下架礼物，也不更换已有 ID。
6. 普通弹幕、付费置顶、礼物、互动、身份变化和进场都必须有持久化样式。不内置礼物清单；礼物名称和价格从平台公开接口获取，首次出现但查不到目录时也要生成并保存稳定名称。规则命中、消费层渲染都依赖这份样式。
7. 每个事件都带 `Metadata`。金额、数量、平台专有字段放这里；消费层按需读取，缺失时不得报错。在线人数、观看数等房间信息走 `domain.Event.Room`，只更新在场统计，不创建消息或样式。
8. 配置写入 TOML，消息样式和礼物目录写入 SQLite。配置只有 `config.Config` 一份结构；不要为 API 另建重复结构。覆盖顺序固定为命令行 > 环境变量 > `config.toml` > 内置默认值。
9. 配置字段变更必须同步：`internal/config/config.go` 的 TOML/JSON 标签、`web/src/lib/types.ts`、`config.example.toml`、相关文档和测试。监听地址、端口、HTTPS / 证书、可信反向代理和日志输出方式修改后需要重启；其余配置保存后立即生效。
10. 本地 HTTP API 与 `/overlay/ws` 默认只监听 `127.0.0.1:8420`，没有登录保护。允许改为非回环监听，但文档必须说明风险；对用户展示的错误必须给出下一步操作。
11. 前端使用 Svelte 5 runes + TypeScript + Vite + Tailwind CSS 4；组件取自 shadcn-svelte，图标使用 `@lucide/svelte`，平台标识使用 `simple-icons`。不要手写另一套按钮、卡片或图标。
12. 所有用户可见文字放在 `web/src/lib/i18n` 的四种语言字典中，key 集合保持一致；不在组件里写死文案。语言选择胶囊上的语言名称是唯一例外。配置页不出现演示数据入口、演示消息按钮、OSC 模拟接收器命令或相关提示；调试接口只保留在后端。
13. 登录信息、代理令牌、证书私钥和带令牌的 Webhook 地址只保存在本机配置中；诊断接口与日志不得输出完整凭据。浏览器登录使用独立的临时资料目录，不得改动用户日常浏览器的登录状态。
14. 文档只记录稳定的行为、契约、约束和设计原因；不写修复过程、临时要求、TODO 或“刚改了什么”。能从代码或注释直接读出的细节不要重复，写会影响其他模块和后续维护的内容。
15. 后端文案与注释用英文：日志、错误、接口提示、平台状态、`version` 输出、脚本输出，以及 Go / 脚本 / 测试里的注释一律英文，日志保持精简（全小写、不加句号）。启动 banner 和 `--help` 跟随 `app.language`，文本键放在 `internal/i18n`；消息样式名和模板在创建时使用当时的界面语言，已有记录不重写；写到 `config.toml` 的注释仍是中文。前端文案放在 `web/src/lib/i18n` 的四种语言字典中。测试里的中文只作为中文直播内容样例或中文界面选择器出现，不能出现在测试名、失败信息和注释里。
16. 名称、图标和界面形象不在 MIT 许可范围内：`LICENSE` 只覆盖源代码、测试、脚本和文档。不要在 MIT 正文里追加限制，也不要删除 `TRADEMARK.md`、`assets/LICENSE`、README 许可证段落或发布物里的这份声明；调整范围时这几处一起改。

## 文档地图

| 文档 | 内容 | 什么时候读 |
|---|---|---|
| [`docs/dev/architecture.md`](docs/dev/architecture.md) | 三层数据流、包职责、配置与路径、生命周期、日志 | 改装配、配置、中间层或生命周期时 |
| [`docs/dev/build-test.md`](docs/dev/build-test.md) | 构建脚本、版本、测试、端到端测试、CI 与发布 | 改构建、测试、发版时 |
| [`docs/dev/platforms.md`](docs/dev/platforms.md) | 哔哩哔哩、快手、AcFun、YouTube、Twitch 的连接方式、协议约束、登录、礼物目录 | 改输入层或平台适配时 |
| [`docs/dev/api.md`](docs/dev/api.md) | HTTP API、WebSocket 帧、静态资源与同源规则 | 改接口、消息或弹幕层数据时 |
| [`docs/dev/frontend.md`](docs/dev/frontend.md) | Svelte 控制台、页面结构、状态、i18n、弹幕层 | 改 `web/src` 时 |
| [`docs/dev/overlay-css.md`](docs/dev/overlay-css.md) | 弹幕层 CSS 覆写、安全边界、类名契约 | 改弹幕层结构、样式或覆写功能时 |
| [`docs/dev/osc.md`](docs/dev/osc.md) | OSC 编码、规则匹配、金额换算、恢复与测试 | 改 VRChat 互动时 |
| [`docs/dev/vts.md`](docs/dev/vts.md) | VTube Studio 单实例验证、热键与参数、规则、状态与限制 | 改 VTS 互动时 |
| [`docs/dev/dglab.md`](docs/dev/dglab.md) | 郊狼控制、局域网 V4 配对、设备操作与波形 | 改郊狼控制时 |
| [`docs/dev/webhook.md`](docs/dev/webhook.md) | 推送行为、JSON 格式、接收端示例与排障 | 改 Webhook 推送时 |

用户文档：`README.md` 是中文用户文档，`docs/README.en.md` 是对应的英文文档；两者都包含下载、启动、配置、日志、平台支持与用户能感知的限制，内容需要同步。不要把开发细节或 CI 命令搬进用户文档。

## 仓库形态

| 层 | 源码 | 产物 / 运行形态 |
|---|---|---|
| 输入层 | `internal/source/`、`internal/source/bilibili/`、`internal/source/kuaishou/`、`internal/source/acfun/`、`internal/source/youtube/`、`internal/source/twitch/` | `domain.Event` 流 |
| 中间层 | `internal/pipeline/`、`internal/store/` | 消息、样式、历史 |
| 消费层 | `internal/consumer/web/`、`internal/consumer/osc/`、`internal/consumer/vts/`、`internal/consumer/dglab/`、`internal/consumer/webhook/` | `/overlay/ws` 弹幕层、OSC UDP、VTube Studio 插件 API、DG-LAB V4 控制、HTTP 推送 |
| 运行与接口 | `main.go`、`internal/app/`、`internal/server/` | 网页控制台、HTTP API、嵌入式前端 |

```text
main.go ── internal/app ── internal/server ── web/dist（go:embed）
                │
                ├─ internal/source/{bilibili,kuaishou,acfun,youtube,twitch,demo} ── domain.Event
                ├─ internal/pipeline ── internal/store（SQLite）
                └─ internal/consumer/{web,osc,vts,dglab,webhook}
```

```text
main.go                       CLI 入口：参数、配置定位、启动、浏览器打开
Dockerfile                    多阶段构建：前端 + Go 交叉编译 → distroless 镜像
scripts/                      构建、图标生成、开发用 OSC 接收器、版本号维护
internal/app/                 装配、配置应用、登录、诊断
internal/browser/             浏览器启动与登录信息读取
internal/firewall/            Windows 临时防火墙规则（WFP 动态会话）
internal/config/              TOML 配置、环境变量、参数优先级、校验与 CSS 覆写清洗
internal/domain/              跨层消息契约
internal/source/              输入层接口与自动重连
internal/source/bilibili/     哔哩哔哩：直播间连接、官方身份码、协议解析
internal/source/kuaishou/     快手：直接连接、转发服务、礼物目录
internal/source/acfun/        AcFun：直连直播间（匿名 / 登录）、礼物目录
internal/source/youtube/      YouTube：官方 Data API、网页聊天
internal/source/twitch/       Twitch：EventSub、IRC
internal/source/demo/         仅调试用演示输入
internal/pipeline/            排序、消息样式、历史
internal/store/               消息样式与礼物目录持久化
internal/queuefile/           队列追加日志：头部类型、缓冲刷盘与压缩
internal/consumer/web/        网页弹幕消费层、在场名单与 /overlay/ws
internal/consumer/osc/        VRChat 角色参数触发
internal/consumer/vts/        VTube Studio 热键与参数触发
internal/consumer/dglab/      郊狼控制：/dglab 局域网 V4 端点、设备操作与波形解析
internal/consumer/webhook/    规则命中时推送完整消息到 HTTP 地址
internal/server/              HTTP API、静态页面、内嵌界面
internal/logging/             日志级别、控制台 / 文件输出
internal/matcher/             多处规则共用的匹配语义
internal/version/             版本元数据
web/                          Svelte 5 前端源码、Vitest 单元测试与 Playwright 端到端测试；web/dist 为 Vite 构建产物
assets/                       应用图标源文件、PNG/ICO、VTS 插件图标与 Windows 资源
.github/workflows/            checks、build 与 release 流程
docs/dev/                     按领域拆分的开发文档
LICENSE                       MIT 许可证，只覆盖源代码、测试、脚本和文档
TRADEMARK.md                  品牌与形象使用声明；与 assets/LICENSE 一起界定名称和图标的使用
```

Go module 为 `github.com/ohmykreee/live-rechat`。程序为纯 Go，SQLite 使用 `modernc.org/sqlite`，不依赖 cgo，因此六个发布目标都可以在 Ubuntu 上交叉编译。

## 常用命令

```powershell
# 开发检查
go test ./...
go vet ./...
pnpm --dir web check
pnpm --dir web test
pnpm --dir web format:check
pnpm --dir web build

# 完整构建（前端 + Windows 可执行文件；会重置 dist/config.toml 与 dist/data）
.\scripts\build.ps1

# Linux / macOS 本地构建
bash scripts/build.sh

# 端到端测试（首次先安装 Chromium；先完成构建）
pnpm --dir web exec playwright install chromium
pnpm --dir web test:e2e

# 交叉构建并打包一个发布目标（Windows zip，其余平台 tar.gz）
bash scripts/build-ci.sh linux amd64

# 重新生成应用图标、VTS 插件图标与 README 图标（需要 Playwright Chromium）
node scripts/make-icon.mjs

# 运行开发用 OSC 接收器（无需构建）
node scripts/osc-mock.mjs --listen 127.0.0.1:9000
```

构建与 CI 固定使用 Go 1.26（由 `go.mod` 决定）、Node.js 26.14.0、pnpm 12.31.0。

`.gitattributes` 将所有文本文件固定为 LF；不要提交 CRLF 文本。根目录 `dist/`、配置、数据目录、本地登录信息、构建时生成的 `*.syso` 和 `web/dist` 构建产物都由 `.gitignore` 排除；`web/dist` 只保留 `.gitkeep`，让 `go:embed` 在未构建前端时也能编译。

## 改动检查清单

- [ ] `go test ./...` 通过；受影响协议有固定样例测试。
- [ ] `go vet ./...` 通过。
- [ ] `pnpm --dir web check` 无错误。
- [ ] `pnpm --dir web test` 通过。
- [ ] `pnpm --dir web format:check` 通过。
- [ ] `pnpm --dir web build` 成功；Go 构建会嵌入最新前端。
- [ ] 所有新增用户文字在 i18n 字典中，无组件内中文字符串。
- [ ] 界面新图标来自 Lucide；平台标识来自 simple-icons；应用图标来自 `assets/icon.svg`。
- [ ] 配置文件、示例配置、API 类型与文档同步。
- [ ] 未把演示数据或模拟接收器重新加入 Web 界面。
- [ ] 弹幕层类名新增或改名时同步 `docs/dev/overlay-css.md`。
- [ ] 未删除或放宽 `TRADEMARK.md`、`assets/LICENSE` 与 README 许可证段落中的品牌声明。
- [ ] 文本文件为 LF 行尾。
- [ ] 未提交登录信息、数据库、本地配置、构建产物或 `*.syso`；`web/dist` 只提交 `.gitkeep`。

## UI 文案规范

面向终端用户的文字（控制台、弹幕层、README、错误与提示）先回答「这是什么、能做什么、怎么做、有什么限制」。动笔前先弄清文案出现的位置、用户正在完成的任务，以及读完后应该做什么；不要只替换近义词，也不要解释实现方式。

### 按位置和任务写

- 页面导语说明这一页能得到什么结果、先做什么，不复述页面标题，不罗列所有功能。
- 字段标签用用户能识别的名词；辅助文字只补充标签没说的格式、默认值、范围或影响，不再解释字段本身。
- 空状态说明缺少什么，并给出最短的下一步；筛选无结果要与尚未创建区分开。
- 按钮写动作，状态写事实。删除确认要说清影响范围，以及能否恢复、重建或撤销。
- README 按用户任务组织：先说明能做什么，再给下载启动和配置步骤，最后集中写限制与恢复。步骤写操作和预期结果，不展开架构、协议或排障机制。

### 自然、清楚、信息密度高

- 使用自然、克制的日常中文，能直接说「填写」「保存」「重试」就不用「进行填写」「执行保存操作」。可以适度用「你」，但不卖萌、不喊口号、不滥用语气词。
- 以表达效果为先，篇幅只做整体约束。能短则短，但不为了少字省掉关键条件、平台差异或下一步，也不把长句压成难懂的电报体。
- 一句只承担一个重点；先结论，再条件或原因。同一说明不在标题、辅助文字和提示中重复三遍。
- 删掉不改变含义的「当前」「对应」「可以通过」等套话，但保留「仅」「最多」「可能」「按需」等会改变承诺范围的词。
- 只写用户看得见的结果和能做的操作；不写代码路径、模块名、运行时、缓存、轮询、探测、CDP、WebSocket、Node.js、Go 等实现细节。证书、端口、地址、令牌、API 密钥等需要用户提供或选择的内容可以写，但不要解释内部如何处理。

### 状态、限制与错误不夸大

- 区分「已保存」「已应用」「重启后生效」，也区分「已开始」与「已完成」。异步操作刚发起时不能写成已经成功，连接中或等待重连不能写成已连接。
- 平台能力只写实际提供的内容，不用「完整」「实时」「全部」等词掩盖缺失、限速或额外权限。原因不确定时用「可能」，不要把推测写成定论。
- 限制只在影响选择或操作时写，并尽量带上可选方案；README 可以集中列出完整限制，界面只保留当前决策需要的部分。
- 错误信息优先说明哪一步没完成，并给出用户能执行的下一步，例如检查地址、重新登录、保存后重试或改用其他连接方式；不要只抛内部错误名或后端状态。

### 全项目保持一致

- 同一功能在 i18n、README、弹窗、状态和错误中使用同一个名字，不混用「官方接口 / 官方方式」「显示文字 / 消息模板」等同义叫法。改名时同步相关文档和依赖具体文案的测试选择器。
- 保留 `{name}` 等占位符、平台与产品名、参数名、单位、数值范围和协议大小写；示例必须能直接照做。
- 标题、按钮、标签和短状态不加句号；辅助说明使用完整自然的句式。中文用全角标点，中西文之间留空格，进行中的状态统一用 `…`。
- 诊断 / 系统信息页可以展示排障需要的版本、路径与平台信息；这些是诊断数据，不是功能说明。
- 运行日志、后端错误与平台状态不适用本节：它们按硬规则 15 用英文，不随界面文案翻译。

## 文档维护

| 文件 | 负责内容 |
|---|---|
| `README.md` | 中文用户文档：功能、界面、下载与启动、文件与配置、启动参数、日志、连接与隐私、平台支持、已知限制、故障恢复 |
| `docs/README.en.md` | 英文用户文档；与 `README.md` 保持相同结构和行为描述 |
| `TRADEMARK.md` | 品牌与形象使用声明：品牌要素范围、允许与禁止的使用、对外发布修改版的要求；与 README 许可证段落和 `assets/LICENSE` 同步 |
| `AGENTS.md`（本文件） | 硬规则、文档地图、仓库形态、命令、改动检查清单、文案规范 |
| `docs/dev/*.md` | 按领域拆开的开发细节；只在对应改动时阅读 |

- 文档只记录稳定的行为、契约、约束与设计原因；不要把某次修复、临时要求、TODO 或“刚改了什么”写成备注。修复过程放提交信息 / PR，需求放 issue。
- 功能行为变化同时更新 `README.md`、`docs/README.en.md` 与相关 `docs/dev/*.md`；构建、测试或发布步骤变化改 [`docs/dev/build-test.md`](docs/dev/build-test.md)；架构、协议、配置、前端变化改对应开发文档。
- `docs/dev/` 面向贡献者，可以写实现细节；用户文档不要写。
- 新增 `docs/dev/` 文件时在本文件「文档地图」补一行；不要在多个文件里复制同一段说明，链接过去即可。
- 修改配置字段时必须同步：`internal/config/config.go` 的 TOML/JSON 标签、`web/src/lib/types.ts`、`config.example.toml`、相关文档和测试。

## 技术边界

- 哔哩哔哩官方身份码不提供在线人数，进场消息按平台限速推送；快手直连不提供全部关注和身份事件。不要为了界面完整而伪造平台没有的事件。
- 快手直连可能触发平台风控或接口变化；控制台会显示可操作提示并保持重试。转发服务能提供的消息取决于转发程序。
- AcFun 通过网页端的直播连接接入；平台调整后连接可能暂时失效，控制台会显示原因并保持重试。
- 浏览器登录依赖 Chromium 的调试接口；Firefox 及其衍生浏览器无法自动读取登录信息。登录窗口使用独立临时资料目录。
- 礼物目录只在启动或开启平台时按需自动获取；设置页的“刷新礼物列表”会向当前连接旁路请求目录并更新内存与 SQLite，不重启输入源、不中断平台连接。运行期间重连不会自动刷新目录。
- 面向用户的完整限制见 [`README.md#已知限制`](README.md#已知限制) 与 [`docs/README.en.md#known-limitations`](docs/README.en.md#known-limitations)，不要在开发文档里重复。

## 许可证

源代码 [MIT](LICENSE)；名称、图标和界面形象不随 MIT 授权，见 [TRADEMARK.md](TRADEMARK.md) 与 [assets/LICENSE](assets/LICENSE)。
