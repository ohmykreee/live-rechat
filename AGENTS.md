# AGENTS.md

这是 `live-rechat` 的协作说明。仓库是一个 Go CLI + 嵌入式浏览器界面的本地应用。

## 仓库形态

```text
main.go                       CLI 入口：参数、配置定位、启动、浏览器打开
scripts/                     构建、开发用 OSC 接收器、Playwright 端到端测试
internal/config/              TOML 配置、环境变量与参数优先级
internal/domain/              跨层消息契约
internal/source/              输入层与自动重连
internal/source/bilibili/     哔哩哔哩：直播间连接、官方身份码、协议解析
internal/source/kuaishou/     快手：直接连接、转发服务、礼物目录
internal/source/demo/         仅调试用演示输入
internal/pipeline/            排序、消息样式、历史
internal/store/               本地消息样式持久化
internal/consumer/web/        网页弹幕消费层、在场名单与 /ws
internal/consumer/osc/        VRChat 头像参数触发
internal/consumer/webhook/    规则命中时推送完整消息到 HTTP 地址
internal/server/              HTTP API、静态页面、内嵌界面
internal/browser/             浏览器启动与登录信息读取
web/                          Svelte 5 前端源码；web/dist 为 Vite 构建产物
assets/                       应用图标源文件、PNG/ICO 与 Windows 资源
.github/workflows/            checks、build 与 release 流程
LICENSE                       MIT 许可证
docs/dev/                     按领域拆分的开发文档
```

Go module 为 `github.com/ohmykreee/live-rechat`。

## 常用命令

```powershell
# 开发检查
go test ./...
go vet ./...
pnpm --dir web check
pnpm --dir web build

# 完整构建（前端 + Windows 可执行文件；会重置 dist/config.toml 与 dist/data）
.\scripts/build.ps1

# 浏览器测试（首次先安装 Chromium；先完成构建）
pnpm --dir web exec playwright install chromium
node scripts/e2e.mjs

# 交叉构建并打包一个发布目标（Windows zip，其余平台 tar.gz）
bash scripts/build-ci.sh linux amd64

# 运行开发用 OSC 接收器（无需构建）
node scripts/osc-mock.mjs --listen 127.0.0.1:9000
```

缺少开发工具时优先使用 vfox 安装。当前开发环境已验证 Go 1.27、Node.js 26、pnpm 12、TypeScript 6。

`.gitattributes` 将所有文本文件固定为 LF；不要提交 CRLF 文本。根目录 `dist/`、配置、数据目录、本地登录信息、构建时生成的 `*.syso` 和 `web/dist` 构建产物都由 `.gitignore` 排除；`web/dist` 只保留 `.gitkeep`，让 `go:embed` 在未构建前端时也能编译。

## 分层约束

- 输入层只负责把一个平台的消息转化为 `domain.Event`；平台判断、连接重试、登录限制属于输入层。
- 中间层负责时间排序、创建或读取消息样式、生成展示文字、维护历史；网页消费层维护在场名单。消费层不得自行判断平台原始协议。
- 消费层只消费 `domain.Message`。网页、OSC 与 Webhook 可独立开关；任一消费层出错不得阻塞其他层。
- 平台同一时间只能有一种连接方式。哔哩哔哩为 `web|official`，快手为 `web|relay`。
- 普通弹幕也有持久化内置样式；付费置顶、礼物、轻量互动、身份变化、进场与在场同样必须拥有持久化样式。
- 不内置礼物清单。礼物目录从平台公开接口获取并写入消息样式；获取失败或首次出现的礼物仍会生成稳定保存的名称。限时礼物下架后保留映射，不删除、不更换 ID。
- 每个事件必须携带可用的 `metadata`；金额、数量、平台专有信息放这里。消费层按需读取，缺失时不得报错。
- 配置写入 TOML；消息样式写入本地数据库。修改样式只影响之后的消息。
- 配置接口使用被控端现有配置结构，不另建重复结构。环境变量和命令行覆盖顺序不可反转。
- 调试演示输入与 OSC 模拟接收器只保留给后端/开发使用，不出现在 Web 配置界面。

## 前端约束

- Svelte 5 runes + TypeScript 6 + Vite + Tailwind CSS 4。
- 组件直接使用 shadcn-svelte 生成并维护的组件：Button、Card、Dialog、Input、Label、Select、Separator、Switch、Tabs、Textarea、Badge。不要手写另一套按钮或卡片视觉。
- 界面图标全部使用 `@lucide/svelte`。不要提交手绘 SVG 图标。
- 平台品牌标识使用 `simple-icons` 的 `siBilibili` / `siKuaishou`。应用图标与应用图标源文件为 `assets/icon.svg`，网页 favicon 由它复制，Windows 可执行文件使用 `assets/app.ico`。
- 使用 shadcn 的 Mira / Mist / Emerald 主题为基线，主色为克制的绿色。不要加入发光、玻璃拟态、彩色渐变卡片等额外装饰。
- 四个一级标签面向用户，不暴露架构术语：直播平台、消息样式、显示与互动、设置。
- “直播平台”内部用哔哩哔哩 / 快手小标签；“显示与互动”内部用网页弹幕 / VRChat 互动 / Webhook 推送小标签。
- 页面或卡片的主要开关（如消费层开关、HTTPS）与标题同一行，提示文字放在标题下方，不要把开关推到整行最右侧。
- 所有用户可见文字（含按钮、标题、提示、空状态、错误辅助文字和无障碍标签）必须放在 `web/src/lib/i18n/index.ts` 的 key 中。当前只有中文文案，但要保持可增加英文文件的结构。不得在组件中写中文字符串。
- 弹幕层元素类名统一使用 `lr-` 前缀并保持稳定，外部 CSS 覆写依赖这些类名；新增或改名时同步 `docs/dev/overlay-css.md`。
- 配置页不出现演示数据入口、演示消息按钮、OSC 模拟接收器命令或相关提示。
- 登录信息、代理密钥等字段使用密码输入；不要在日志中打印完整凭据。

## API 与运行

- 配置页使用本地 HTTP API；网页弹幕使用 `/ws`。默认监听 `127.0.0.1:8420`。
- 调试用 `POST /api/demo/event` 保留在后端 API 中，不暴露按钮。
- 允许非回环监听，但文档必须提示没有登录保护。
- 改监听地址或端口需要重启；其余配置保存后立即应用。
- 浏览器登录使用独立的浏览器资料目录，不得改动用户日常浏览器的登录状态。
- 对用户展示的错误必须给出下一步操作，不能只抛内部错误或状态码。

## UI 文案规范

面向终端用户的文字（侧边栏、手机端、README、错误与提示）只回答「这是什么、能做什么、怎么做、有什么限制」，不解释实现方式。

- 只写用户看得见的结果和能做的操作；不写代码路径、模块名、协议名、运行时、缓存、轮询、归一化、探测、CDP / SMTC / MPRIS / WebSocket / Node.js / Rust 等实现细节。
- 配置项可以写用户需要提供的内容（证书文件、端口、城市、音频文件），但不要解释内部如何处理。
- 提示语尽量一句话；范围与限制只在影响用户决策时出现，不在 README 里展开机制。
- 错误信息要告诉用户下一步能做什么，不要只抛内部错误名或后端状态。
- 诊断 / 系统信息页可以展示排障需要的版本、路径与平台信息；这些是诊断数据，不是功能说明。

## 文档维护

| 文件 | 负责内容 |
|---|---|
| `README.md` | 中文用户文档：功能、界面、安装摘要、使用方式、平台支持、已知限制 |
| `AGENTS.md`（本文件） | 硬规则、文档地图、仓库形态、命令、改动检查清单、文案规范 |
| `docs/dev/*.md` | 按领域拆开的开发细节；只在对应改动时阅读 |

- 文档只记录稳定的行为、契约、约束与设计原因；不要把某次修复、临时要求、TODO 或“刚改了什么”写成备注。修复过程放提交信息 / PR，需求放 issue。
- 功能行为变化同时更新 `README.md` 与相关 `docs/dev/*.md`；架构、协议、媒体、探针变化改对应开发文档。
- `docs/dev/` 面向贡献者，可以写实现细节；用户文档不要写。
- 新增 `docs/dev/` 文件时在本文件「文档地图」补一行；不要在多个文件里复制同一段说明，链接过去即可。
- 修改配置字段时必须同步：`internal/config/config.go` 的 TOML/JSON 标签、`web/src/lib/types.ts`、示例配置、相关文档和测试。

### 文档地图

| 文件 | 内容 |
|---|---|
| [docs/dev/architecture.md](docs/dev/architecture.md) | 三层数据流、包职责、配置优先级、HTTP API |
| [docs/dev/platforms.md](docs/dev/platforms.md) | 哔哩哔哩和快手连接方式、协议约束、登录与测试边界 |
| [docs/dev/frontend.md](docs/dev/frontend.md) | Svelte 配置页、shadcn 组件、主题、i18n、弹幕层 |
| [docs/dev/overlay-css.md](docs/dev/overlay-css.md) | 弹幕层 CSS 覆写、安全边界、类名与元素对应表 |
| [docs/dev/osc.md](docs/dev/osc.md) | OSC 编码、规则匹配、金额换算、开发用模拟接收器 |
| [docs/dev/webhook.md](docs/dev/webhook.md) | Webhook 配置、推送行为、JSON 格式与示例、接收端示例 |

## 改动检查清单

- [ ] `go test ./...` 通过；受影响协议有固定样例测试。
- [ ] `go vet ./...` 通过。
- [ ] `pnpm --dir web check` 无错误。
- [ ] `pnpm --dir web build` 成功；Go 构建会嵌入最新前端。
- [ ] 所有新增用户文字在 i18n 文件中，无组件内中文字符串。
- [ ] 界面新图标来自 Lucide；平台标识来自 simple-icons；应用图标来自 `assets/icon.svg`。
- [ ] 配置文件、示例配置、API 类型与文档同步。
- [ ] 未把演示数据或模拟接收器重新加入 Web 界面。
- [ ] 文本文件为 LF 行尾。
- [ ] 未提交登录信息、数据库、本地配置、构建产物或 `*.syso`；`web/dist` 只提交 `.gitkeep`。
