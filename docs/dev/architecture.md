# 架构与运行

## 数据流

```text
平台适配器 → source.Manager → pipeline.Engine → web.Consumer
   (domain.Event)                  ↓                    ↓
                                  store           /ws 或 OSC UDP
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
5. 进场和身份事件更新在场名单；带 `metadata.presence_snapshot=true` 的事件只更新在场，不产生消息。
6. 保留最近 `history_size` 条完整消息，然后把消息按顺序推给已注册的消费层。

消息样式更新后只重新加载样式缓存，不回写历史消息。

### 消费层

- `internal/consumer/web` 是网页消费层，负责过滤、历史内存、右侧醒目消息匹配、房间在线统计、WebSocket 快照和广播。过滤只影响网页，不影响 OSC。
- `internal/consumer/osc` 独立消费每条消息并匹配规则。发送目标 / 规则变化通过 `Apply` 热更新；停用后关闭套接字。
- 规则匹配的公共字段（平台、类型、样式、金额、内容正则）在 `internal/matcher` 中实现，网页醒目区与 OSC 共用同一套语义。
- 在线人数/观看数通过 `domain.Event.Room` 进入中间层，只更新 `PresenceTracker` 的平台统计，不创建消息或样式。规则按配置顺序从上到下匹配，OSC 命中第一条后停止。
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
- 配置文件、数据目录、数据库路径可通过参数/环境变量覆盖。网页监听地址和端口只能在重启后生效。
- 配置启动后会被规范化并写入 TOML；首次运行生成默认文件。
- 配置的 JSON 字段必须与 TOML 标签同步维护，前端类型在 `web/src/lib/types.ts`。

## HTTP API

- `GET /api/health`
- `GET /api/state`：源状态、处理统计、网页与 OSC 状态。
- `GET /api/config`、`PUT /api/config`
- `GET /api/diagnostics`
- `GET /api/mappings?platform=&kind=&q=&limit=&offset=&include_demo=true`：默认从列表排除 demo 平台，显式 `include_demo=true` 供调试。
- `PATCH /api/mappings/{id}`、`DELETE /api/mappings/{id}`
- `POST /api/sources/{id}/restart`
- `POST /api/consumers/osc/test`
- `POST /api/demo/event`：后端调试入口，Web 界面不暴露。
- `POST /api/browser/login`
- `POST /api/gifts/refresh`：手动刷新已开启平台的礼物目录，会重连对应平台。
- `GET /ws`：网页弹幕实时快照与增量消息。

除只读接口外，服务会拒绝跨站请求来源。默认只监听 loopback；非 loopback 监听没有认证。

## 日志与关闭

- 日志级别运行时可从 Settings 修改。
- 日志输出支持仅 stdout，或每次启动创建一个 `.log` 文件（默认 `logs` 目录）。文件模式同时镜像到 stdout。
- 文件模式按总大小上限删除最早的 `.log`；当前正在写入的文件不删除。
- `--log` / `LIVE_RECHAT_LOG` 可覆盖为 `stdout` 或目录；日志目标修改需要重启。
- 收到 Ctrl+C 或 SIGTERM 后：停止源代码、关闭引擎、停止 OSC、关闭数据库，然后结束 HTTP 服务。
