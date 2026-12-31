# 架构与运行

[← AGENTS.md](../../AGENTS.md)

程序是一个进程：`main.go` 装配三层，`internal/server` 暴露控制台、HTTP API 与 `/overlay/ws`，前端构建产物通过 `go:embed` 嵌在二进制里。接口与帧格式见 [`api.md`](api.md)，构建与测试见 [`build-test.md`](build-test.md)。

## 数据流

```text
source.Manager
  ├─ bilibili（web | official）  ─┐
  ├─ kuaishou（web | companion | relay） ─┤
  ├─ youtube（official | web）   ─┼─→ pipeline.Engine ─→ store（mappings / gift catalog）
  ├─ twitch（eventsub | irc）    ─┤          │
  └─ demo（仅调试）               ─┘          │
                                            ├─ web.Consumer     → /overlay/ws → /overlay
                                            ├─ osc.Consumer     → OSC UDP
                                            ├─ vts.Consumer     → VTube Studio 插件 API
                                            ├─ dglab.Consumer   → /dglab（DG-LAB 4）
                                            └─ webhook.Consumer → HTTP POST
```

`internal/app.App` 是装配点：打开数据库、初始化消费层、创建中间层和输入层管理器，然后由 `main.go` 启动 HTTP 服务。中间层只认 `domain.Event`，消费层只认 `domain.Message`、`domain.PresenceData` 和 `domain.Present`。

## 包职责

| 包 | 职责 |
|---|---|
| `internal/app` | 装配、应用配置、刷新礼物目录、浏览器登录、诊断 |
| `internal/config` | TOML 读取与保存、环境变量与命令行覆盖、路径解析、默认值、校验、CSS 覆写清洗 |
| `internal/domain` | `Event`、`Message`、`Mapping`、`Present`、`RoomStats`、显示模板渲染 |
| `internal/source` | `Source` 接口、按配置启停、断线重连与状态 |
| `internal/source/bilibili` | 哔哩哔哩直连与官方身份码、协议解析、礼物目录 |
| `internal/source/kuaishou` | 快手直连、直播伴侣、转发服务、礼物目录 |
| `internal/source/acfun` | AcFun 直连（匿名 / 登录）、礼物目录 |
| `internal/source/youtube` | YouTube 官方 Data API 与网页聊天、continuation 编码 |
| `internal/source/twitch` | Twitch EventSub、IRC、令牌校验与续期 |
| `internal/source/demo` | 仅用于开发和端到端测试的演示输入 |
| `internal/pipeline` | 排序、样式解析、渲染、已匹配消息队列与磁盘队列、消费层分发 |
| `internal/store` | SQLite：样式与礼物目录持久化 |
| `internal/queuefile` | 队列追加日志：头部类型校验、缓冲刷盘、重写与压缩 |
| `internal/consumer/web` | 网页弹幕历史、过滤、醒目消息、在场名单与平台统计（保留、过期、清除与人数）、WebSocket |
| `internal/consumer/osc` | 规则匹配与 OSC UDP 发送 |
| `internal/consumer/vts` | 单实例 VTube Studio 验证与连接、热键/参数读取与创建、规则匹配 |
| `internal/consumer/dglab` | 规则匹配、DG-LAB 4 局域网端点、设备操作、波形解析与内置波形 |
| `internal/consumer/webhook` | 规则匹配、异步 HTTP 推送与状态 |
| `internal/server` | 路由、同源检查、静态资源、HTTPS、访问日志 |
| `internal/browser` | 启动 Chromium 系浏览器并通过调试接口读取登录信息 |
| `internal/firewall` | Windows 临时防火墙规则：提权助手持有 WFP 动态会话，助手退出即删除规则 |
| `internal/logging` | 日志级别、控制台 / 文件输出与清理 |
| `internal/matcher` | 网页醒目区、OSC、VTS、郊狼、Webhook 共用的匹配语义 |
| `internal/version` | 版本、渠道、提交与构建时间 |
| `internal/update` | 读取 GitHub 最新 release、版本比较与检查结果 |

## 输入层

- `source.Source` 暴露 `ID / Platform / Method / Run`。一个实例只实现一种连接方式；平台同一时间只能有一个实例。
- `source.Manager` 按配置指纹判断是否重启。连接失败从 2 秒开始指数退避，上限 30 秒；稳定运行超过 30 秒后重新从 2 秒开始。状态为 `connecting / online / retrying / error / stopped`，`disabled` 由 `App` 根据开关补出。
- 输入层负责平台判断、连接、鉴权、心跳、协议解析和重试。它只产出 `domain.Event`，不生成展示文字，也不写数据库。
- `Event.SourceID` 必须是同一语义的稳定值：礼物 ID、身份档位、互动类型、进场身份等。`Descriptor` 是平台给出的可读描述，只在首次创建样式时使用；缺失时由中间层生成名称。
- `Event.Metadata` 保存金额、数量、原始字段等平台信息。消费层按需读取，缺失时不能报错。
- 房间在线人数、观看数等非消息信息放在 `Event.Room`。它不创建样式或消息，只更新在场统计。
- 平台没有提供的事件不要伪造。官方身份码不提供在线人数，快手直连可能没有关注或身份事件，YouTube 和 Twitch 的聊天方式都不提供在线人数。
- 需要令牌的平台在输入层校验有效期；更新后的令牌通过 `source.CredentialWriter` 写回本机配置，不重启输入层。
- 每个运行时回调绑定创建它的输入实例；实例被替换、重启或取消后，旧实例的迟到回调（事件、状态、警告、凭据、礼物目录）会被忽略，不会修改新实例。

平台协议约束见 [`platforms.md`](platforms.md)。

## 中间层

`pipeline.Engine` 在单 goroutine 中按顺序处理事件：

1. 输入事件先进入重排窗口（`middleware.reorder_window_ms`，默认 30 ms），窗口内按 `OccurredAt` 排序；时间相同时按到达顺序。
2. 所有可见事件以 `(platform, kind, source_id)` 查询持久化样式。普通弹幕的 `source_id` 为 `chat`；缺失时创建新样式。
3. 创建样式时使用事件描述或默认模板生成名称、颜色和展示文字；礼物目录会预先创建礼物样式。
4. 渲染展示文字，合并金额、数量与平台信息到 `metadata`，生成 `domain.Message`。
5. 中间层把每个事件的在场数据（平台、类型、用户和已解析样式）作为 `domain.PresenceData` 转发给实现 `pipeline.PresenceSink` 的消费层，不保存在场状态。带 `metadata.presence_snapshot=true` 的事件只转发在场数据，不产生消息。网页消费层自行判断进场、刷新、过期、清除和在场人数。
6. 把消息加入最近 `history_size` 条的队列，然后按顺序分发给所有消费层。队列用于诊断、网页消费层的可见历史和控制台的“清空所有消息队列”按钮；开启磁盘队列时每条消息同时写入 `persist/queue.aof`。

样式和礼物目录的写入在 `internal/store`。样式更新后只让进程内缓存失效，不回写历史消息。礼物目录在启动或开启支持目录的平台时按需获取，创建缺失的礼物样式；手动刷新通过输入源的旁路请求更新目录，不重启连接；已下架的礼物不从样式表删除。

样式解析在 `internal/pipeline` 中经过一个容量 4096 的 SLRU 缓存，分为 protected / probation 两段：命中会更新段内顺序并累计使用；未命中才调用 `EnsureMapping` 查询数据库，结果先进入 probation，再次使用才晋升 protected；容量满时从 probation 尾部淘汰，避免一次性的冷 mapping 爆发把常用样式挤出。缓存只做有界惰性加载，不在启动时全量读取 `mappings`。`Engine.Start` 在开始处理事件前按 `mapping_usage` 中的使用次数和最近使用时间预载最多 4096 条热 mapping，其余仍按事件惰性加载。热预载面向进程启动，且假定缓存为空：它不负责把已有缓存重新分段，也不实现运行中的重复预热。新建或刚迁移的数据库还没有 usage 记录，首次启动时预载为空，之后进程启动才能利用上一次运行刷入的热数据。后来变热的 mapping 先通过实际访问进入缓存，下一次进程启动才进入预载集合。同一进程内停止后再次调用 `Start` 时，已有 protected 条目会让预载后的 protected 超过配额、挤占全部 probation，新 mapping 可能在下一次使用前被淘汰；这种运行中的重新预载不受支持。

使用统计先保存在内存，引擎每分钟以及停止时批量写入 `mapping_usage`；写入失败会保留该批等待下次重试，正常停止会先刷入，进程异常退出最多丢失约一分钟的使用统计。失效发生时尚未写完的批次里，被失效 ID 的旧统计会在重试时丢弃，新产生的统计仍保留，恢复后的待写批次仍受上限约束。写入只更新仍存在的 mapping，已删除 ID 的迟到批次不会转移给之后复用该 ID 的导入 mapping。样式修改、批量修改、导入、删除和撤销只让变更涉及的 mapping ID 失效并保留其他缓存；礼物目录同步只新增或复用已有样式，不清空整个缓存。

用户对样式的修改、批量修改、删除和导入由 `App` 的撤销管理器统一执行。写入不延迟：数据库事务提交后才登记内存中的唯一撤销槽和一个随机 token，窗口固定为 5 秒。槽保存同一事务内读出的前像/后像；新的样式写入提交会立即替换旧槽，旧 token 因此只能得到 `undo_superseded`。撤销在单个事务中按后像做逐行匹配，任何一行不匹配就整笔回滚并返回冲突；删除恢复遇到已被事件重新创建的同一来源、或导入恢复遇到已被改动的行时也放弃撤销，不覆盖较新的数据。自动创建样式和礼物目录同步不进入撤销槽：它们没有提示条，撤销会破坏后续消息渲染，或与平台刷新、重连竞争。删除 mapping 会一并删除其 usage 记录，撤销删除时两者一起恢复；撤销导入新建的 mapping 时也会清理其 usage。撤销槽只在内存中，进程崩溃或被 kill 时已提交的写入保留，只丢失撤销入口；撤销事务本身由 SQLite 原子提交或回滚。

数据库结构由 `internal/store` 独占维护。`meta` 表记录数据库自己的 `schema_version`（与配置文件里的 `schema_version` 无关，两者各自维护）、`created_at`、`last_opened_at` 和 `last_opened_version`。当前版本为 2：版本 1 没有 `mapping_usage` 表；启动时遇到版本 1 或没有版本记录的旧文件，会先按版本 1 的完整表结构校验，再在一个事务里补齐版本 2 的结构（`mapping_usage` 与热查询索引）、校验所有受管表和命名索引、把版本号更新为 2，任何一步失败都会回滚。版本 2 的文件逐表比对当前建表语句，并要求命名索引定义一致，缺失的索引在打开时由幂等建表语句补建；未知版本、显式空版本、无法识别的旧结构、表或索引定义不一致时直接拒绝启动，并提示删除该数据库文件，避免旧结构被半读半写。

中间层的队列与网页消费层的可见历史不是同一份：`history_size` 决定中间层队列的长度；弹幕层实际显示条数由 `consumers.web.max_messages` 决定，且不能大于 `history_size`，配置加载和保存时都会校验。网页消费层保存一份经过 `consumers.web.filters` 过滤的可见历史，在消费层启用、过滤条件变化或队列被清空时重置。开启持久化后，网页消费层只在自己的日志里保存可见历史的消息引用，启动时自行解析引用并应用当前的显示过滤与数量上限；中间层恢复队列时不会向网页消费层灌入历史。

清空所有消息队列时，中间层清空内存队列和磁盘队列，再对实现 `pipeline.QueueClearer` 的消费层调用 `QueueCleared`。网页消费层清空历史、醒目区、在场名单和平台统计并广播重置帧；Webhook 丢弃尚未开始发送的队列消息；VTS 丢弃尚未发出的动作，保留连接；郊狼让尚未写出的设备操作帧失效，保留协议帧和应用连接。已经在发送的 HTTP 请求、已经下发给应用的设备任务以及 OSC、VTS 已安排的定时恢复不会撤回。清空与事件分发互斥：清空等待在途事件的消息与在场回调完成后再清除消费层，返回后不会有清空前的回调继续写入消费层或队列。

### 磁盘队列

默认关闭。开启方式同样按固定顺序生效：启动参数 `--persist-queue` > 环境变量 `LIVE_RECHAT_PERSIST_QUEUE` > `[middleware] persist_queue = true`（修改后需要重启）。控制台没有开关，但保存设置时会把当前生效的值写回配置文件，与其他非路径字段一致。`persist_queue_fsync_ms` 只能在配置文件里修改。

开启后程序在数据库所在文件夹的 `persist/` 下维护四类独立日志：

- `queue.aof` 保存中间层已匹配消息队列，按到达顺序记录完整 `domain.Message`，保留条数与 `history_size` 相同。启动时读回最后 `history_size` 条，只填回中间层队列，不重新分发给消费层，因此不会因重启再次触发 OSC 或郊狼；Webhook 只恢复并继续发送自己尚未完成的待发送项。恢复后消息序号接着已恢复记录的最大序号继续，新消息不会与恢复消息共用 ID。
- `web.aof` 保存网页消费层的可见历史引用，每条记录只有消息 ID，不重复写消息体。启动时网页消费层自行读取引用，经装配层提供的已恢复消息检索函数解析为消息，再应用当前的 `consumers.web.filters` 与 `max_messages`；无法解析的引用会被忽略。消息体仍只在中间层的日志中出现一次。
- `web-highlights.aof` 保存网页消费层的醒目消息历史，记录完整 `domain.Message`，保留条数由 `consumers.web.highlight.history` 决定。醒目消息不受可见历史的 `max_messages` 限制，消息很多时可见历史可能已经把原消息裁掉，所以醒目日志不写引用，启动时直接恢复完整消息；规则或开关变化导致醒目区重置时一并清空，历史条数缩小时裁剪并重写日志。
- `webhook.aof` 保存 Webhook 待发送队列的操作日志：入队记录（`add`）包含规则 ID、规则名称和完整推送 JSON，交付结束后追加完成记录（`done`）；启动时重放得到仍未完成的项，并按当前配置里同 ID 且已启用的规则解析目标地址，规则已删除或禁用的项跳过。目标 URL 及其中的令牌不写入队列文件。文件按需重写，只保留仍未完成的项。正在发送的请求被退出取消时保留入队记录，下次启动会重试；正常失败不重试。

四个文件的头部使用 v2 格式，各自携带队列类型（`middleware`、`web`、`web-highlights`、`webhook`）；头部属于其他队列的文件不会被解析，也不会被覆盖。旧版中间件 `# live-rechat queue v1` 头部仍可读取，重写时迁移为 v2 头部。

写入方式参考 Redis AOF，目的是减少 IO 次数和写入量：

- 只追加，不原地更新。每条记录是一次顺序写，不产生 SQLite 那样的页更新、WAL 检查点和随机写；Webhook 用 `add`/`done` 记录和按需压缩避免每次发送都重写整个文件。
- 内存缓冲 + 后台批量写。各队列只把编码后的记录放进缓冲，后台每 100 ms 合并成一次 `write`，系统调用次数从「每条消息一次」降到「每批一次」。
- `fsync` 按 `persist_queue_fsync_ms` 节流，默认 1000 ms，0 交给系统决定。正常退出时先完成待处理的日志重写（例如保留条数缩小后的裁剪），再强制同步并关闭日志，所以关停不丢数据，已裁剪的记录也不会在下次启动恢复；进程崩溃最多丢约 1 秒的记录。
- 文件增长到当前有效队列内容的 4 倍、且超过 4 MiB 时重写：新内容写到临时文件，同步后用 rename 覆盖，重写期间持有该队列的锁，保证新文件恰好对应内存队列。一次重写对应数倍追加量，额外写入压力与文件体积都有上限。
- 首行记录格式版本与队列类型；读取遇到半行或损坏记录时丢弃该记录及其后的内容，并在启动时重写文件。坏文件只影响对应队列的恢复条数，不会阻止启动；头部类型不匹配会让该队列的持久化不可用并保留原文件。
- 控制台的“清空所有消息队列”按钮同时丢弃各队列的缓冲、重写四个日志文件并通知消费层清空内存队列；网页消费层自行清空历史、在场名单和平台统计，Webhook 和郊狼丢弃各自的待发送队列，VTS 丢弃尚未发出的动作，不取消已安排的定时恢复，不留下会在下次启动复原的旧消息。

## 消费层

- 五个消费层由 `Engine.AddSink` 注册，可以独立开关。单个消费层 panic 会被捕获，不得阻断其他消费层或中间层。
- **网页**：维护自己的消息历史、醒目消息历史、在场名单和平台统计；在场名单的保留时间、定期过期、清空和人数统计都由网页消费层内部处理，中间层只转发 `domain.PresenceData`。在场名单内部最多保留 100,000 个未过期人员条目；达到上限时先清理过期项，再按最近出现时间批量淘汰 10,000 个最旧条目，新进入者仍会保留。`consumers.web.present_limit` 只控制显示快照的条数，不是内部保留上限。快照使用以 `present_limit` 为容量上限的 top-N 堆，只保留最近的显示项，不再复制并排序全部内部条目。按 `consumers.web.filters` 过滤左侧弹幕流，醒目区按规则独立匹配、不受过滤条件影响。过滤只影响网页，不影响 OSC、VTS、郊狼和 Webhook。连接、广播、慢客户端处理与帧格式见 [`api.md`](api.md)。
- **OSC**：每条消息按规则顺序匹配，命中第一条后停止；发送一个 OSC 参数，必要时按规则恢复。细节见 [`osc.md`](osc.md)。
- **VTS**：每条消息按规则顺序匹配，命中第一条后停止；通过有界动作队列向一个已验证的 VTube Studio 实例触发当前模型的热键，或向输入参数注入一次数值，并可按规则定时恢复（参数动作注入恢复值，热键动作再次触发同一个热键）。细节见 [`vts.md`](vts.md)。
- **郊狼**：每条消息按规则顺序匹配，命中第一条后停止；命中后通过 `/dglab` 向 DG-LAB 4 应用下发临时强度和波形帧，应用在任务结束时自动归零。细节见 [`dglab.md`](dglab.md)。
- **Webhook**：每条消息按规则顺序匹配，命中第一条后停止；完整消息进入独立队列异步 POST，队列满时丢弃新消息，不自动重试。细节见 [`webhook.md`](webhook.md)。
- 网页醒目区、OSC、VTS、郊狼、Webhook 共用 `internal/matcher` 的匹配字段：平台、消息类型、样式 ID、内容正则、金额范围。空平台或空类型表示不限；内容正则只对普通弹幕和付费置顶生效；金额优先取消息顶层金额，缺失时取 `metadata.amount`。

## 生命周期

`main.go`：

1. 先处理 `version` / `--version`。
2. 解析命令行，调用 `config.Load`：定位配置、读取或创建默认配置、应用环境变量和命令行覆盖、规范化、校验。
3. 初始化日志，创建 `app.App`：打开 SQLite、写入内置样式、创建五个消费层、引擎和输入层管理器；开启磁盘队列时，在启动引擎前分别恢复中间层队列、网页可见历史引用和 Webhook 待发送队列，网页引用使用已恢复的中间层消息解析。
4. 创建 HTTP 服务并监听。启用 HTTPS 时从内嵌 PEM 或启动参数 / 环境变量指定的证书文件加载证书；TLS 失败直接返回可操作的启动错误。
5. 启动引擎与输入层；打印控制台地址、配置、数据库和日志位置；可选打开浏览器。控制台地址第一行是 `--open` 使用的地址：HTTPS 证书里有域名时用域名，否则用监听地址；本机与局域网地址随后列出，重复的地址只留一次。启动后同时在后台检查 GitHub 最新 release，检查不阻塞启动；结果写入 `/api/state` 的 `update`，控制台轮询后显示横幅。
6. 收到 Ctrl+C / SIGTERM 后先关闭 HTTP，再停止输入层、引擎与消费层，最后关闭数据库。
7. Windows 上点击“修复连接设置”时才会启动一个提权助手；助手持有 WFP 动态会话并等待主进程退出。主进程结束时助手关闭会话，动态子层和过滤器由 Windows 自动删除。

`App.UpdateConfig` 校验并写入 TOML，然后应用不需要重启的部分。同一组配置锁内的 `App.PatchConfig` 以最新配置为底合并 JSON 补丁，再走相同的校验、保存和应用流程，避免未提交字段覆盖并发保存。返回的 `restart_required` 包含监听地址、端口、HTTPS / 证书、可信反向代理、日志输出相关字段，仅配置文件可改的 `server.avatar_concurrency` 和 `consumers.web.ws_client_limit`，以及 `storage.data_dir` 和 `storage.database_path`。其余配置立即应用：输入层按新指纹重启，消费层热更新，日志级别立即生效。`schema_version` 由程序维护，保存配置时拒绝与当前值不一致的提交；启动参数或环境变量指定的 TLS 文件路径也不会被配置保存清除。

## 配置与路径

优先级：命令行参数 > 环境变量 > `config.toml` > 内置默认值。

- 默认配置名 `config.toml`。先找可执行文件旁；不存在时找当前目录；都没有时在可执行文件旁创建。
- 默认数据目录是配置目录下的 `data`；数据库默认是数据目录下的 `live-rechat.db`。解析优先级：`--data-dir` / `LIVE_RECHAT_DATA_DIR` > `[storage] data_dir` > 默认数据目录；`--db` / `LIVE_RECHAT_DB_PATH` > `[storage] database_path` > 数据目录下的 `live-rechat.db`。`data_dir` 的相对路径按配置目录解析，`database_path` 的相对路径按数据目录解析。
- 队列持久化文件固定在数据库所在文件夹下的 `persist/`，只在开启 `middleware.persist_queue` 时创建；它不随 `data_dir` 单独配置。
- 解析结果只保存在 `Runtime.DataDir` / `Runtime.DatabasePath`。`[storage]` 的两个字段只保留用户写在文件里的内容（默认空），程序和设置页保存都不会把绝对路径或参数、环境变量的值写回 `config.toml`。通过配置 API 修改这两个字段会保存到文件并返回重启提示，当前运行的数据目录和数据库不变。参数和环境变量只对当次运行生效。
- 配置文件使用临时文件 + rename 原子写入，权限为 `0600`。首次启动生成默认文件。
- `app.language` 保存界面语言：`zh-Hans`、`zh-Hant`、`ja`、`en`。文件里的语言优先；为空时，启动时按系统语言初始化并写回，没有明确对应语言的系统区域使用英文。语言影响控制台、弹幕层、启动 banner、`--help` 和之后新建的消息样式；日志、错误和接口状态仍是英文。已有消息样式保留创建时的语言，切换语言不会重写。
- 后端语言文案全部放在 `internal/i18n/i18n.go`，以扁平 key 组织；新增文案时四种语言一起补齐，缺少 key 由测试发现。
- 配置文件出现程序不认识的配置项时启动失败并列出键名，不静默忽略；读取不会改写用户文件。
- 配置文件的 `schema_version` 由程序单独维护，当前为 1，与数据库版本互不读取。加载时缺少该字段按版本 1 处理；小于 1、高于当前版本、类型错误或没有对应迁移的版本都直接拒绝启动，且不改写原文件。旧版本按版本号执行迁移，只有迁移成功并通过校验后才写回新版本。未来进行破坏性字段变更时，先增加迁移再提高版本号。
- `config.Config` 是配置、API 和 TOML 的唯一结构，JSON 标签与 TOML 标签同时维护；前端类型在 `web/src/lib/types.ts`。不要为接口另建结构。控制台通过 `PATCH /api/config` 只提交改动字段，`configPatch` 依据读取快照生成补丁；凭据在响应中只以存在标记返回，具体字段和合并语义见 [`api.md`](api.md)。提交的 `schema_version` 不一致时拒绝保存；`server.tls_cert_file` 和 `server.tls_key_file` 不进入配置 API。
- `server.avatar_concurrency`（默认 8，取值 1–64）和 `consumers.web.ws_client_limit`（默认 32，取值 1–1024）是仅配置文件的资源上限：控制台没有输入项，也没有环境变量或启动参数；修改后需要重启，通过 PATCH 保存其他设置时后端保留它们的当前值。头像并发获取和弹幕层 WebSocket 的行为见 [`api.md`](api.md)，郊狼的内部硬上限见 [`dglab.md`](dglab.md)。
- HTTPS 证书与私钥默认以 PEM 原文保存在 `server.tls_cert_pem` / `server.tls_key_pem`，由设置页导入。启动参数 `--tls-cert` / `--tls-key` 或环境变量 `LIVE_RECHAT_TLS_CERT` / `LIVE_RECHAT_TLS_KEY` 可以改为读取证书文件；对应的 `ServerConfig.TLSCertFile` / `TLSKeyFile` 只存在于运行时（TOML 和 JSON 标签均为 `-`），文件优先于内嵌 PEM，且路径不会被写入 `config.toml`。配置 API 不能修改或清除这两个启动覆盖，保存其他设置时保留它们的运行值；设置页通过 `Runtime.Overrides` 判断当前是否使用外部证书文件。`Config.TLSMaterial` 统一返回最终证书内容，启动时校验配对；配置 API 响应使用 `Config.MaskSecrets` 隐藏返回浏览器的凭据和证书材料，诊断接口使用 `Config.Redacted` 另外隐藏 Webhook 地址。保存请求中的凭据存在标记由 `Config.PreserveMaskedSecrets` 换回当前保存值。
- `server.trusted_proxies` 是逗号分隔的 IP / CIDR 列表，只决定是否从转发头解析访客地址；该地址只用于访问日志，不参与访问控制。直接连接地址不在列表中时忽略所有转发头。修改该字段需要重启，HTTP 服务在监听时构建解析器。
- 配置校验错误要能告诉用户改什么；修改字段时必须同步 `config.example.toml`、前端类型、文档和测试。

## 日志

- 使用 `log/slog` 文本格式。级别为 `debug / info / warn / error`，保存在 `app.loglevel`；修改后立即生效。
- 日志消息、错误、平台状态与 `version` 输出用英文；日志保持精简（全小写、不加句号，细节放字段）。启动 banner 和 `--help` 帮助文本跟随 `app.language`，文本键在 `internal/i18n`；接口返回给界面的错误与状态仍是英文，界面自身文案来自前端 `web/src/lib/i18n`。新增日志、错误和注释都按英文写，别把界面文案搬进后端；测试里的中文只作为中文直播内容样例或中文界面选择器出现，不写进测试名、失败信息和注释。
- 文件模式每次启动创建一个 `live-rechat-<时间>.log`，同时镜像到控制台；超过 `app.log_max_mb` 时删除最早的 `.log`，当前文件不删除。`stdout` 模式不生成文件。
- 日志输出方式、目录和大小上限修改后需要重启。
- `info` 级别记录每次 HTTP 访问：方法、路径、状态、字节数、耗时、`Host`、直接连接地址、访客地址；只有直接连接地址命中可信代理时才读取转发头并记录 `via`。
- 日志不得打印完整登录信息、代理令牌、证书私钥或带令牌的 Webhook 地址。

## 版本

`internal/version` 保存 `Version`、`Channel`、`Commit`、`BuildTime`。构建脚本通过 `-ldflags -X` 写入；`version.Display()` 输出 `v1.1.1` 或 `nightly v1.1.1`。带版本标签的提交构建为 release，否则为 nightly。构建与发布流程见 [`build-test.md`](build-test.md)。

`internal/update` 请求 GitHub 的 `/repos/ohmykreee/live-rechat/releases/latest`，读取 `tag_name` 并与 `internal/version.Version` 比较。未认证的 GitHub API 每个出口地址每小时只有 60 次配额，用满后返回 `403`（有时 `429`）；这时改用 `github.com/<repo>/releases/latest` 的跳转目标读出版本号，该地址不计入 API 配额，所以只发一次不读响应体的 `HEAD` 请求并阻止跟随跳转，从 `Location` 的 `/releases/tag/<tag>` 取 tag。两条路径都失败才算 `failed`。比较只使用版本号，忽略 `Channel`：nightly `v1.1.1` 与 release `v1.1.1` 相同，只有远端版本更高才算有更新；本地版本更高算已是最新，远端读取失败单独记为 `failed` 并在界面显示获取失败。启动检查和手动检查的结果只保存在内存里，不写配置或数据库。

## 相关文档

- 改平台连接：[`platforms.md`](platforms.md)
- 改接口或弹幕层数据：[`api.md`](api.md)
- 改控制台或弹幕层：[`frontend.md`](frontend.md)
- 改构建、测试、发布：[`build-test.md`](build-test.md)
