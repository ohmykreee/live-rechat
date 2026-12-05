# 架构与运行

## 数据流

```text
平台适配器 → source.Manager → pipeline.Engine → web.Consumer     → /ws
   (domain.Event)                  ↓           → osc.Consumer     → OSC UDP
                                  store         → webhook.Consumer → HTTP POST
                            (消息样式/历史/在场)
```

Go 入口在 `main.go`，装配代码在 `internal/app`，HTTP 路由在 `internal/server`。

## 三层

### 输入层

- `internal/source.Source` 暴露 `ID / Platform / Method / Run`。
- `source.Manager` 负责启动、停止、按指数退避重连，并把当前状态报告给配置页。
- 一个平台同时只存在一个 `Source`。哔哩哔哩通过 `Config.Method` 在 `web|official` 中选择；快手通过 `kuaishou.Config.Method` 在 `web|relay` 中选择。
- 平台适配器输出 `domain.Event`。事件中的 `SourceID` 必须对同类语义稳定：礼物 ID、身份档位、互动类型等。`Descriptor` 尽量带平台给出的可读描述。

### 中间层

`pipeline.Engine` 在单 goroutine 中顺序处理事件：

1. 输入事件先进入短时间重排窗口（`middleware.reorder_window_ms`，默认 30ms），窗口内按 `OccurredAt` 排序，同时到达时按进入顺序。
2. 所有事件（含普通弹幕）以 `(platform, kind, source_id)` 查询/创建持久化消息样式。普通弹幕使用 `chat` 键和内置样式。
3. 样式包含唯一名称、`#RRGGBB` 颜色和显示模板。礼物目录从平台接口获取并预建样式；下架礼物保留，已存在的 ID 不因刷新改变。
4. 渲染显示文字，合并金额/数量/平台信息到 `metadata`，生成 `domain.Message`。
5. 进场和身份事件通过网页消费层持有的在场跟踪器更新在场名单；带 `metadata.presence_snapshot=true` 的事件只更新在场，不产生消息。
6. 保留最近 `history_size` 条完整消息，然后把消息按顺序推给已注册的消费层。

消息样式更新后只重新加载样式缓存，不回写历史消息。

### 消费层

- `internal/consumer/web` 是网页消费层，负责过滤、历史内存、在场名单与配置、右侧醒目消息匹配、房间在线统计、WebSocket 快照和广播。在场跟踪器在 `internal/consumer/web/presence.go`，中间层通过 `pipeline.Presence` 接口调用。过滤只影响网页，不影响 OSC 和 Webhook。
- `internal/consumer/osc` 独立消费每条消息并匹配规则。发送目标 / 规则变化通过 `Apply` 热更新；停用后关闭套接字。
- `internal/consumer/webhook` 独立消费每条消息并匹配规则，把完整消息 JSON POST 到规则填写的地址，格式见 [webhook.md](webhook.md)。推送走独立队列异步发送，配置页可查看送达、失败、排队和跳过数量；队列满时丢弃新消息，失败不自动重试。地址为空或不是 http/https 时 `Apply` 拒绝更新并保留原规则。
- 规则匹配的公共字段（平台、类型、样式、金额、内容正则）在 `internal/matcher` 中实现，网页醒目区、OSC 与 Webhook 共用同一套语义。
- 在线人数/观看数通过 `domain.Event.Room` 进入中间层，只更新 `PresenceTracker` 的平台统计，不创建消息或样式。规则按配置顺序从上到下匹配，OSC 与 Webhook 命中第一条后停止。
- 消费层可单独禁用，中间层继续处理并生成历史，供重新启用后的快照使用。

## 消息样式生成

- 已知、稳定的互动/身份档位由 `pipeline.SeedBuiltins` 预置，包括哔哩哔哩舰长/提督/总督、关注、分享、点赞、进场身份和快手对应项。
- 礼物不预置。礼物 ID 第一次出现时，用平台返回值或礼物目录中的名称创建样式；无法获取描述时生成“未知礼物 + 随机串”。
- 平台、类型和稳定 ID 组成数据库唯一键；名称也唯一，冲突时加随机后缀重试。
- 颜色取调色板哈希，允许重复。用户修改的样式通过 API 写入数据库并使进程内样式缓存失效。

## 配置与路径

优先级：命令行参数 > 环境变量 > `config.toml` > 内置默认值。

- 默认配置名 `config.toml`。默认在可执行文件旁查找；不存在时再看当前目录；两者都没有则在可执行文件旁创建。
- 默认数据目录是配置目录下的 `data`；数据库默认是数据目录下的 `live-rechat.db`。
- 配置文件、数据目录、数据库路径可通过参数/环境变量覆盖。网页监听地址、端口、HTTPS、证书和可信反向代理只能在重启后生效。
- HTTPS 证书与私钥以 PEM 原文（私钥未加密）保存在 `server.tls_cert_pem` / `server.tls_key_pem`，由设置页导入，不读取外部证书文件。诊断接口使用 `Config.Redacted` 隐藏它们，Webhook 规则地址也以“已配置”替换。启动横幅只在 `server.https=true` 时列出证书中的 DNS 名称，并一律使用 https URL；绑定通配地址时再列出所有非回环接口地址（跳过回环、链路本地和组播）。
- `server.trusted_proxies` 是逗号分隔的 IP/CIDR 列表，只决定是否读取转发头。直接连接地址不在列表内时忽略所有转发头；即使在列表内，转发头也只写访问日志，不参与访问控制。读取顺序为 `CF-Connecting-IP`、`True-Client-IP`、`CloudFront-Viewer-Address`、`X-Azure-ClientIP`、`Fastly-Client-IP`、`Fly-Client-IP`、`X-Real-IP`、`X-Envoy-External-Address`、`X-ARR-Client-IP`、`X-Client-IP`、`X-Original-IP`、`X-Original-Forwarded-For`、`X-Forwarded-For`、`Forwarded`、`X-Forwarded`、`Proxy-Client-IP`、`WL-Proxy-Client-IP`、`X-Cluster-Client-IP`，取第一个有效地址并记录 `via`。
- 配置启动后会被规范化并写入 TOML；首次运行生成默认文件。
- 配置的 JSON 字段必须与 TOML 标签同步维护，前端类型在 `web/src/lib/types.ts`。

## 构建与版本

- 版本元数据在 `internal/version`，构建脚本用链接参数写入：`scripts/build.ps1` 与 `scripts/build.sh` 通过 `-X github.com/ohmykreee/live-rechat/internal/version.<字段>` 覆盖 `Version`、`Channel`、`Commit`、`BuildTime`。直接 `go build` 时保留包内默认值。
- `Channel` 由当前提交是否带版本标签决定：`git describe --tags --exact-match HEAD` 成功记为 `release`，版本号取标签去掉 `v` 前缀；失败记为 `nightly`，版本号取脚本参数 `-Version`。
- 展示文字由 `version.Display()` 统一生成：正式版为 `v0.1.0`，nightly 为 `nightly v0.1.0`。诊断接口的 `version_display` 与 `live-rechat version` 使用它；`version` 字段仍是不带前缀的版本号，Webhook 的 `User-Agent` 也用它。
- `scripts/build-ci.sh <windows|linux|macos> <amd64|arm64>` 供 CI 使用：构建前端、按标签写入版本、用 `CGO_ENABLED=0` 交叉编译、为 Windows 生成图标资源，然后暂存 `live-rechat-<平台>-<架构>`（可执行文件、`config.toml`、`README.md`、`LICENSE`）。Windows 打包为 zip，Linux/macOS 为 tar.gz。
- 六个目标（windows/linux/macos × amd64/arm64）都在 Ubuntu 上交叉编译，macOS 使用 `GOOS=darwin`。程序为纯 Go，SQLite 驱动为 `modernc.org/sqlite`，不依赖 cgo，所以 macOS 也不需要 macOS runner。
- `.github/workflows/checks.yml` 是 `build.yml` 与 `release.yml` 共用的门禁：`pnpm install --frozen-lockfile`、`pnpm check`、`pnpm build`，然后 `go vet ./...`、`go test ./...`。`build.yml` 在 push 到 `main` 或手动运行时上传六个 artifact；`release.yml` 在创建 release 时把六个压缩包附加到该 release。

## HTTP API

- `GET /api/health`
- `GET /api/state`：源状态、处理统计、网页、OSC 与 Webhook 状态。
- `GET /api/config`、`PUT /api/config`
- `GET /api/diagnostics`
- `GET /api/mappings?platform=&kind=&q=&limit=&offset=&include_demo=true`：默认从列表排除 demo 平台，显式 `include_demo=true` 供调试。
- `PATCH /api/mappings/{id}`、`DELETE /api/mappings/{id}`
- `POST /api/sources/{id}/restart`
- `POST /api/consumers/osc/test`
- `POST /api/consumers/webhook/test`：按已保存规则发送一次测试推送，返回远端是否接受。
- `POST /api/demo/event`：后端调试入口，Web 界面不暴露。
- `POST /api/browser/login`
- `POST /api/gifts/refresh`：手动刷新已开启平台的礼物目录，会重连对应平台。
- `GET /ws`：网页弹幕实时快照与增量消息。

除只读接口外，服务会拒绝跨站请求来源。默认只监听 loopback；非 loopback 监听没有认证。启用 `server.https` 后，HTTP 服务和 `/ws` 使用配置中的 PEM 证书；WebSocket 客户端根据页面协议自动使用 `wss`。

## 日志与关闭

- 日志级别为 `debug|info|warn|error`，配置键 `app.loglevel`，可在 Settings 中修改，保存后立即生效；`--loglevel` 或 `LIVE_RECHAT_LOGLEVEL` 可覆盖，`--debug` 等同 `--loglevel debug`。
- 日志输出支持仅 stdout，或每次启动创建一个 `.log` 文件（默认 `logs` 目录）。文件模式同时镜像到 stdout。
- 文件模式按总大小上限删除最早的 `.log`；当前正在写入的文件不删除。
- `--log` / `LIVE_RECHAT_LOG` 可覆盖为 `stdout` 或目录；日志目标修改需要重启。
- info 级别记录每次 HTTP 访问：方法、路径、状态、字节数、耗时、`Host`、直接连接地址 `remote_ip` 和访客地址 `client_ip`。`client_ip` 只有在直接连接地址属于 `server.trusted_proxies` 时才从常见转发头读取，并同时记录 `via`；它只用于日志。
- 收到 Ctrl+C 或 SIGTERM 后：停止源代码、关闭引擎、停止 OSC、关闭数据库，然后结束 HTTP 服务。
