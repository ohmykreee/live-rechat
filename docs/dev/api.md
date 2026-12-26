# 接口与协议

[← AGENTS.md](../../AGENTS.md)

本文件覆盖本地 HTTP API、静态资源和弹幕层 WebSocket 的线格式。程序不提供远程管理接口，也没有登录保护；默认只监听 `127.0.0.1:8420`。三层与配置见 [`architecture.md`](architecture.md)。

**类型源**：前端消息类型在 `web/src/lib/types.ts`，路由在 `internal/server/server.go`，WebSocket 在 `internal/consumer/web/web.go`。改字段时优先让 TypeScript 和 Go 测试报错；本文件只记录代码表达不了的语义。

## 本地 HTTP

### 路由

| 方法 | 路径 | 处理 |
|---|---|---|
| GET | `/api/health` | 返回 `{ok, time}`，不需要认证 |
| GET | `/api/state` | 源状态、处理统计、网页 / OSC / VTS / 郊狼 / Webhook 状态、版本检查、路径与覆盖项 |
| GET | `/api/config` | `{config, runtime}`；凭据字段只返回存在标记 `configured`，未设置为空字符串 |
| PUT | `/api/config` | 用提交的整份配置替换并保存；凭据的 `configured` 标记表示保留原值 |
| PATCH | `/api/config` | 按 JSON Merge Patch 部分更新并保存；省略字段不变，凭据的 `configured` 标记表示保留原值 |
| GET | `/api/diagnostics` | 诊断信息；配置为脱敏副本；含头像缓存条数与上限 |
| POST | `/api/update/check` | 立即检查 GitHub 最新 release，返回版本检查结果 |
| GET | `/api/mappings` | 样式列表；支持 `platform`、`kind`、`q`、`limit`、`offset`、`include_demo` |
| GET | `/api/mappings/stats` | 按消息类型统计样式数量；返回 `{kinds, total}`，不含 `demo` |
| POST | `/api/queue/clear` | 立即清空中间层与各消费层的消息队列、在场名单和平台在线数，返回中间层实际清空的消息条数 |
| PATCH | `/api/mappings` | 批量修改选中样式的名称和/或颜色，单事务 |
| DELETE | `/api/mappings` | 批量删除选中样式，单事务 |
| POST | `/api/mappings/import` | 导入样式：按 ID 更新，缺失时新建，单事务 |
| POST | `/api/undo` | 撤销最近一次样式写入，需要 5 秒内签发的 token |
| PATCH | `/api/mappings/{id}` | 修改名称、颜色和消息模板 |
| DELETE | `/api/mappings/{id}` | 删除样式；之后收到同类事件会重新生成 |
| POST | `/api/sources/{id}/restart` | 重启一个输入层（`bilibili`、`kuaishou`、`acfun`、`youtube`、`twitch`、`demo`） |
| POST | `/api/sources/kuaishou/companion/open` | 启动已安装的快手直播伴侣；已运行时直接返回 |
| POST | `/api/consumers/osc/test` | 按已保存规则发送一次 OSC 测试 |
| POST | `/api/consumers/osc/parameters` | 尝试读取 VRChat 当前角色的参数列表；失败或条件不满足时返回空数组 |
| POST | `/api/consumers/vts/connect` | 验证并连接 VTube Studio；已有验证时重新连接 |
| POST | `/api/consumers/vts/forget` | 忘记 VTube Studio 验证并断开连接 |
| POST | `/api/consumers/vts/refresh` | 重新读取当前模型的热键和输入参数 |
| POST | `/api/consumers/vts/test` | 按已保存规则触发一次 VTS 热键或注入参数 |
| GET | `/api/consumers/dglab/pairing` | 郊狼配对 ID 与可用局域网地址 |
| POST | `/api/consumers/dglab/refresh` | 强制探测应用连接并请求最新设备列表 |
| POST | `/api/consumers/dglab/test` | 按已保存规则触发一次郊狼操作 |
| POST | `/api/consumers/dglab/waveform/preview` | 解析 `.pulse` 文本并返回预览样本 |
| POST | `/api/consumers/webhook/test` | 按已保存规则同步发送一次 Webhook 测试 |
| POST | `/api/demo/event` | 注入一条后端演示事件；Web 界面不暴露 |
| POST | `/api/browser/login` | 打开登录浏览器并等待凭证 |
| POST | `/api/gifts/refresh` | 强制刷新已开启平台的礼物目录，不重连输入源 |
| POST | `/api/server/firewall/fix` | 临时放行当前网页端口；仅 Windows，需要管理员授权 |
| GET | `/overlay/ws` | 弹幕层 WebSocket |
| GET | `/dglab` | DG-LAB 4 应用的 V4 配对与控制端点 |
| GET | `/overlay`, `/overlay/`, `/overlay/assets/*`, `/overlay/favicon.svg` | 弹幕层静态资源 |
| GET | `/`, `/assets/*`, `/favicon.svg` | 控制台静态资源 |

`POST /api/sources/kuaishou/companion/open` 返回 `{ok, executable, started}`；直播伴侣已经在运行时 `started=false`，没有开启注入方式却要求注入时返回可操作错误。

`GET /api/mappings` 默认排除 `demo` 平台；显式传 `include_demo=true` 或 `platform=demo` 时才返回。`limit` 默认 100，合法范围为 1–500；超出范围时回到默认值。`GET /api/mappings/stats` 总是不含 `demo`，`total` 为各类型数量之和。

`PATCH /api/mappings` 接受 `{ids, name?, color?}`；`name` 与 `color` 至少提供一个，只改给出的字段，消息模板保持不变，`ids` 按去重后的顺序处理。`DELETE /api/mappings` 接受 `{ids}`。两个接口都在一个事务里完成；任一样式不存在时整批回滚并返回 400。成功时分别返回 `{ok, updated, undo}` 与 `{ok, deleted, undo}`，计数为实际传入的去重 ID 数。

`POST /api/mappings/import` 接受 `{mappings: [...]}`，用于导入界面导出的样式列表。每项按 `id` 匹配后更新名称、颜色和消息模板；ID 不存在时按 `(platform, kind, source_key)` 匹配，仍不存在则用文件里的 ID 新建。已有样式不会被删除；更新已有记录时保留其 ID、内置/自动标记和创建时间。整个列表在一个事务里完成，成功返回 `{ok, created, updated, undo}`。

`POST /api/queue/clear` 不需要请求体，成功返回 `{ok, cleared}`，`cleared` 是中间层队列里被移除的条数。中间层同时清空磁盘队列并通知消费层清空各自的队列：网页消费层清空历史（含醒目区）、在场名单和平台在线信息，并向已连接的弹幕层推送空的 `presence` 帧；Webhook 丢弃尚未开始发送的队列消息；VTS 丢弃尚未发出的动作，连接保持不变；郊狼丢弃尚未写给应用的设备操作帧。正在发送的请求、已下发的设备任务和已经安排的定时恢复（OSC 与 VTS）不会被撤回，协议帧和应用连接保持不变。保留条数设置和之后收到的消息不变。清空不会写数据库，也不会重新触发消费层。

`PATCH /api/mappings/{id}` 成功返回 `{ok, mapping, undo}`；`DELETE /api/mappings/{id}` 返回 `{ok, undo}`。`undo` 为 `{token, expires_in_ms}`，token 只对全局最近一次样式写入有效；空导入没有实际写入时 `undo` 为 `null`。写入本身已经提交，撤销窗口从提交后开始计算；程序重启或崩溃后旧 token 不再可用，但写入的数据保留。

`POST /api/undo` 接受 `{token}`。成功时按写入类型恢复前像并返回 `{ok, operation, restored, deleted}`；`restored` 是恢复的行数，`deleted` 是撤销导入时删除的新建行数。token 不是当前槽返回 409 `undo_superseded`；窗口已过返回 410 `undo_expired`；没有可撤销的槽返回 410 `undo_unavailable`；如果恢复会覆盖写入之后产生的数据，返回 409 `undo_conflict`，数据库保持原样。撤销本身不会登记为新的可撤销操作。自动创建的样式和礼物目录同步不参与撤销。

`PUT` 与 `PATCH /api/config` 同配置文件加载共用 `config.Config.Validate`。网页醒目区、VRChat OSC、VTube Studio、DG-LAB 和 Webhook 的规则列表各自最多 500 条；保存后的列表超过 500 条，返回 400 `invalid_config`，原配置保持不变。规则数量由后端校验，前端不校验；超过上限的配置文件会被拒绝加载。

`GET /api/config` 的 `config.schema_version` 是只读字段；`PUT` 或 `PATCH /api/config` 中提交的值与后端当前值不一致时返回 400 `invalid_config`，原配置和配置文件保持不变。`server.tls_cert_file` 和 `server.tls_key_file` 不进入配置 API，提交这两个字段会按未知字段返回 400；通过启动参数或环境变量提供的证书文件仍会保留。

`GET /api/config`、`PUT` / `PATCH /api/config` 的响应以及 VTS 连接和忘记验证接口响应中的 `config`，不返回这些凭据的原值：哔哩哔哩、快手和 AcFun 的登录 Cookie、哔哩哔哩身份码、快手转发令牌、YouTube API 密钥、Twitch Client Secret / Access Token / Refresh Token、`server.tls_cert_pem`、`server.tls_key_pem` 和 `consumers.vts.authentication_token`。非空值替换为 `configured`，空值保持空字符串。Webhook 规则地址不属于这套配置响应的隐藏范围，诊断接口仍会隐藏它。上述凭据字段在 `PUT` / `PATCH` 中收到 `configured` 表示保留当前已保存值，收到空字符串表示清除，收到其他值表示替换，因此读取到的脱敏配置可以安全回传。

`PATCH /api/config` 以最新配置为底按 JSON Merge Patch 合并：对象递归合并，数组和标量整体替换，`null` 删除对象成员，省略字段保持不变。合并、校验和保存都在配置锁内完成，未提交字段不会被并发保存覆盖。删除整个规则或参数列表时保存为空列表，缺少的网页筛选项按默认值处理；字段名区分大小写，未知字段以及未知的平台或消息类型筛选项会被拒绝。前端比较读取快照和当前草稿，只发送改变的字段；未改动的凭据标记不会出现在请求中，对象键顺序变化不算修改。

### 请求与响应

- 带请求体的写接口使用 JSON。`PUT` 与 `PATCH /api/config` 上限 2 MiB；单条样式编辑 64 KiB，批量样式接口 256 KiB，样式导入 16 MiB；测试、登录和演示接口 16 KiB，撤销接口 4 KiB。配置、样式、撤销、测试和登录接口会拒绝未知字段；保存配置不会接受旧页面拼出的多余字段。
- 写接口检查 `Origin`：存在且与 `Host` 不同源时返回 403；没有 `Origin` 的请求放行。这是给非浏览器调用方的兼容口，不是完整的 CSRF 防护。
- JSON 响应为 `{...}`；失败响应为 `{error: {code, message}}`，`message` 用英文，且必须能指导用户下一步操作。
- API 和 `/overlay/ws` 响应带 `Cache-Control: no-store`。
- `PUT` 与 `PATCH /api/config` 返回 `{ok, restart_required, config}`。`restart_required` 非空时界面显示重启提示；配置仍然已保存。`config` 是本次保存并应用的配置快照，其中凭据只保留存在标记；并发保存时不会返回另一次保存的值。
- `PUT` 与 `PATCH /api/config` 的 JSON 类型错误会指出具体字段和收到的值（如 `config field consumers.webhook.timeout_ms has the wrong type: expected int, got number 100.5`），并同时写入日志；配置校验失败返回后端给出的英文原因。
- `POST /api/browser/login` 是同步接口，默认最多等待 120 秒；成功、超时、取消或失败后返回，程序会关闭本次启动的登录窗口并清理临时资料。成功时只更新对应平台的登录字段，不覆盖页面中其他未保存修改。
- `POST /api/gifts/refresh` 在没有已开启且支持礼物目录的平台时返回 400；否则同步尝试刷新各平台，返回 `{ok, platforms, failures}`。`platforms` 是刷新成功的平台，`failures` 的每项包含 `{platform, message}`，`ok` 仅在全部成功时为 `true`；一个平台失败不影响其他平台。刷新不会中断当前平台连接。
- `GET /api/state` 的 `update` 是程序启动时后台检查 GitHub 最新 release 的结果，首次检查完成前为 `null`。`POST /api/update/check` 同步重新检查，返回相同的结构；检查失败也返回 200，用 `state: "failed"` 和英文 `error` 表示。
- `GET /api/state` 返回当前构建的 `version`、`version_display`、`channel` 和 `commit`；`channel` 为 `release` 或 `nightly`；其他构建按原值返回。界面用它判断导入文件是否来自同一版本与更新通道。
- 版本检查结果的字段：`state` 为 `up_to_date`、`available` 或 `failed`；`current` 是当前版本，`latest` 是远端版本（都不带 `v` 前缀）；`release_url` 固定指向 `/releases/latest`；`checked_at` 是检查时间。比较只使用版本号，不区分 release 与 nightly：release `v1.1.0` 与 nightly `v1.1.0` 视为同一版本；本地版本相同或更高时都算已是最新，只有远端版本更高才返回 `available`。
- 版本检查由后端请求 `https://api.github.com`，前端不直接访问，因此不需要修改页面 CSP。
- `POST /api/server/firewall/fix` 使用监听器实际绑定的端口，而不是页面上尚未保存的端口。只接受本机发起的请求；远程调用返回 `firewall_local_only`，避免局域网设备让主机弹出授权窗口。只监听回环地址时返回 `loopback_only`，不会弹出授权；仅 Windows amd64 / arm64 返回 `{ok, port}`，其他系统返回 `firewall_unsupported`。用户取消授权返回 `firewall_cancelled`。规则在持有 WFP 动态会话的提权助手退出时自动删除，所以主进程退出或系统重启后不再放行。`GET /api/state` 的 `server.firewall_fix` 表示当前系统是否支持这个操作；界面据此显示按钮，监听地址为回环地址时只禁用按钮。
- `POST /api/demo/event` 接受可选的 `{index}`，用于固定演示事件。仅用于后端调试，配置页不显示入口。

`GET /api/consumers/dglab/pairing` 返回 `{target_id, urls, loopback, https}`。`urls` 是当前监听端口上可用的配对地址，非回环监听时只取后端已知的地址：开启 HTTPS 时先列证书域名，再列配置的监听 IPv4 地址或 IPv4 网卡地址，不读取请求的 `Host`；只监听本机时返回回环地址并把 `loopback` 置为 `true`。该接口不写入日志或诊断，配对 ID 只在内存中生成。协议与行为见 [`dglab.md`](dglab.md)。

`POST /api/consumers/dglab/test` 接受 `{rule_id}`，同步返回是否已下发。功能未开启、配置未保存、没有已连接设备或规则不存在时返回 400 和可操作的英文原因。

`POST /api/consumers/dglab/waveform/preview` 接受 `{text}` 或 `{waveform}`：`text` 用与规则编译相同的 `internal/consumer/dglab` 的解析器，`waveform` 用内置预设的实际帧；两者返回 `{speed, sections, rest_ms, duration_ms, rendered_ms, frames, truncated, samples}`。`samples` 是 25 ms 样本，包含 `time_ms`、`amplitude`、`period_ms`、`section`；`section` 为 0 表示休息段，`rendered_ms` 最多 60000。自定义 `.pulse` 的 `rendered_ms` 是实际文件长度（含休息段）；内置预设短于 2 秒时会重复到至少 2 秒，`duration_ms` 仍表示预设周期。解析失败返回 400 和 `dglab_waveform_invalid`，`message` 指出具体小节或字段；未知内置波形返回 `dglab_waveform_unknown`。该接口不要求郊狼控制已开启。

### VRChat 互动

- `GET /api/state` 的 `osc` 与诊断接口的 `osc_consumer` 使用同一个状态结构：`enabled`、`target`、`rules`、`parameters`、`parameter_types`、`parameters_updated_at`、`sent`、`last_sent_at` 和 `last_error`。`parameters` 始终是字符串数组，只在内存中保存，最多 1000 条；没有成功获取过或已清空时为空数组。`parameter_types` 是名称到 `bool` / `int` / `float` 的对象，只包含 OSCQuery 返回了已知 `TYPE` 的参数，始终是对象。
- `POST /api/consumers/osc/parameters` 不需要请求体，始终返回 200 `{ok: true, parameters, parameter_types}`。只有已保存配置中的 VRChat 互动开启且规范化地址前缀为 `/avatar/parameters/` 时才会向 VRChat 的 OSCQuery 请求参数；未开启、其它前缀、VRChat 未运行、超时或响应无效时返回空数组和空对象。失败不设置 `last_error`，也不产生 info / warn 日志。列表解析、类型映射、上限和前端搜索语义见 [`osc.md`](osc.md)。

### VTube Studio 互动

- `GET /api/state` 的 `vts` 与诊断接口的 `vts_consumer` 使用同一个状态结构：`enabled`、`verified`、`connected`、`connection`（`disabled` / `unverified` / `connecting` / `connected` / `retrying`）、`target`、`rules`、`hotkeys`、`parameters`、模型信息、`vtube_studio_version`、`sent` / `missed` / `dropped` / `failed` / `queued`、更新时间和 `last_error`。`hotkeys` 每项包含 `hotkey_id`、`name`、`type`、`description`、`file?`；`parameters` 每项包含 `name`、`added_by`、`value`、`min`、`max`、`default_value`、`custom`。列表始终是数组，断开连接时变空。
- `POST /api/consumers/vts/connect` 不需要请求体，返回 `{ok, verified, config}`。功能未开启时返回 400 `vts_connect_failed`。未保存验证时，接口同步等待用户在 VTube Studio 中允许插件弹窗（最多 120 秒），验证通过后把令牌和目标地址保存到配置并开始连接；这段等待期间其它配置保存会等待，避免目标地址被并发修改。已有验证时立即请求重新连接，不重新申请令牌，也不弹出授权窗口。
- `POST /api/consumers/vts/forget` 不需要请求体，返回 `{ok, config}`；清除验证令牌、关闭当前连接并释放实例地址，之后才能连接另一个实例。
- `PUT` 与 `PATCH /api/config` 在已有验证令牌且新配置仍保留令牌时，如果修改了 `consumers.vts.host` 或 `consumers.vts.port`，返回 400 和提示先忘记验证的错误。令牌只保存在本机配置，配置 API 和诊断副本把 `authentication_token` 替换为 `configured`，日志和状态不返回令牌。
- `POST /api/consumers/vts/refresh` 让当前连接重新读取当前模型的热键和输入参数；未开启或未连接时返回 400 `vts_refresh_failed` 及可操作原因。
- `POST /api/consumers/vts/test` 接受 `{rule_id}`，同步按已保存规则触发一次热键或参数注入；功能未开启、未保存、未连接、规则不存在或 VTube Studio 返回错误时返回 400 `vts_test_failed`。协议、参数上限与规则语义见 [`vts.md`](vts.md)。

### 静态资源与安全头

- 控制台和弹幕层来自嵌入的 `web/dist`。根路径返回控制台入口 `index.html`；`/overlay` 与 `/overlay/` 返回弹幕层入口 `overlay/overlay.html`；`/assets/` 和 `/favicon.svg` 读取控制台构建产物；`/overlay/assets/` 和 `/overlay/favicon.svg` 读取弹幕层构建产物。
- 弹幕层加载的脚本、样式、图标和 WebSocket 都在 `/overlay/` 下，不会请求 `/overlay/` 之外的路径（包括控制台的 `/assets`）；按路径划分反向代理权限时只放行这个前缀即可。
- 静态页面不设置 `Cache-Control: no-store`；两个入口 HTML 都使用 `no-cache`，避免升级后仍打开旧入口。
- 所有响应带 `X-Content-Type-Options: nosniff`。控制台与 API 使用 `Referrer-Policy: same-origin`；弹幕层使用 `no-referrer`，头像代理在服务端请求外部图片时也不发送 `Referer`，避免哔哩哔哩等图片站把 `localhost` 来源当作盗链拒绝。控制台带 `X-Frame-Options: SAMEORIGIN`，弹幕层不加该头，允许被第三方页面 iframe 嵌入。
- 页面 CSP：`default-src 'self'`；图片允许 `https:` 和 `data:`；样式允许 `'unsafe-inline'`；脚本只允许 `'self'`；连接允许 `ws:` / `wss:`、`https://sponsor.kre3.net` 和 `https://raw.githubusercontent.com`（总览页读取赞助数据）；字体允许 `'self'` 和 `data:`。
- `GET /overlay/avatar?url=...` 是弹幕层专用的同源头像代理：只接受 HTTPS、443 端口、公共主机名和 `image/*`，单张上限 2 MiB，响应缓存一天。服务端另有最多 256 条、32 MiB、24 小时过期的 LRU 内存缓存，相同 URL 在缓存有效期内不会重复请求平台；条目或字节数超限时淘汰最久未使用的一条。同时向外部平台发起的头像获取受 `server.avatar_concurrency` 限制（默认 8，取值 1–64）：命中缓存不占名额，超出并发的请求等待已有获取释放名额，等待期间请求取消就直接结束。该值只在启动时读取，修改后需要重启。OBS 等自带 `img-src` 白名单的浏览器只允许同源和 `data:` 图片，直接加载平台 CDN 会被拦截，所以弹幕层不直接使用外部头像地址。
- 默认只监听回环地址。改为 `0.0.0.0` 或 `::` 后没有认证；HTTPS 只保护传输，不改变访问控制。

## WebSocket

`GET /overlay/ws` 只服务于网页弹幕层，不承载配置操作。握手规则：

- 如果请求带 `Origin`，必须与 `Host` 同源；没有 `Origin` 时放行。
- 没有令牌或登录要求；访问控制仅依赖监听地址和网络边界。
- 读上限 1 KiB；客户端只发送心跳，服务端忽略其他内容。
- 已连接的弹幕层客户端数达到 `consumers.web.ws_client_limit`（默认 32，取值 1–1024）时，新握手在升级前返回 503；客户端断开后名额释放。该值只在启动时读取，修改后需要重启。
- 服务端每 25 秒发 WebSocket ping；70 秒没有 pong、心跳或数据则关闭连接。
- 弹幕层每 20 秒发一次心跳；10 秒内没有收到任何帧就关闭连接并立即重连，重连后按快照刷新。
- 每个连接有 64 条待发送队列。队列满时直接断开该客户端，不能拖慢中间层或其他客户端。

### 服务端 → 弹幕层

连接成功后先发一条完整快照：

```json
{ "type": "snapshot", "config": {}, "messages": [], "highlights": [], "present": [], "stats": [] }
```

后续帧：

| type | 内容 |
|---|---|
| `message` | `{type, message}`：一条新消息 |
| `highlight` | `{type, message}`：命中醒目规则的消息；只有未被过滤的消息才会同时以 `message` 出现 |
| `presence` | `{type, present, stats}`：在场名单与平台在线信息 |
| `config` | `{type, config, reset, highlight_reset, present?, stats?}`：设置变化 |
| `pong` | `{type: "pong"}`：对弹幕层心跳的回复 |

`config` 的字段：

| 字段 | 说明 |
|---|---|
| `enabled` | 网页消费层开关 |
| `language` | 当前界面语言：`zh-Hans` / `zh-Hant` / `ja` / `en` |
| `theme` | `auto` / `light` / `dark` |
| `show_present` | 是否显示在场栏 |
| `font_size` | 弹幕文字大小（px） |
| `animation` | 是否启用消息进入动画 |
| `compact` | 紧凑排版 |
| `max_messages` | 弹幕流保留的最大条数，不能大于 `middleware.history_size` |
| `highlight_enabled` | 右侧醒目区是否开启；没有启用规则时也为 false |
| `highlight_history` | 醒目区保留条数 |
| `css_override` | 已清洗的 CSS 文本；空字符串表示关闭覆写 |

`reset: true` 表示弹幕历史被清空（网页消费层重新启用、过滤条件变化或队列被清空）；`highlight_reset: true` 表示醒目区历史被清空（网页消费层重新启用、醒目开关或规则变化，或队列被清空）。收到 `config` 后弹幕层整体替换设置，并按这两个标记清空对应列表；`present` / `stats` 缺失时保持原值。

### 弹幕层 → 服务端

| type | 内容 |
|---|---|
| `ping` | `{type: "ping"}`：心跳，服务端以 `pong` 回复 |

心跳只用来判断连接是否可用：服务端收到后刷新读超时并回复 `pong`，不产生消息、不回放快照。

### 语义

- 消息按中间层顺序推送；网页消费层的 `max_messages` 只保留最近的消息，不提供分页或历史回放。重新连接时只依赖快照，不重放已断开期间的消息。
- 快照里的消息可能来自网页消费层自己的可见历史日志（开启 `middleware.persist_queue` 时）：日志只保存消息引用，启动时由网页消费层解析中间层已恢复的消息并重新应用过滤与上限；恢复不会重新推送给 OSC、VTS、郊狼或 Webhook。醒目消息来自独立的完整消息日志，不受可见历史的 `max_messages` 裁剪影响。
- 醒目消息由网页消费层按 `consumers.web.highlight.rules` 匹配，和 OSC 规则使用同一套字段；匹配不经过 `consumers.web.filters`，命中后进入右侧列表，左侧弹幕流仍按过滤条件决定是否显示。
- 网页消费层关闭时仍可连接并收到 `config`（`enabled: false`），但不推送新消息和在场变化；弹幕层显示关闭提示。
- 网页消费层停止时关闭所有已连接的弹幕层 WebSocket 并等待连接读写循环退出；停止后的新连接在升级前返回 503。
- 过滤条件只决定左侧弹幕流显示哪些消息，不影响醒目区、OSC、VTS、郊狼和 Webhook。
- `presence` 中的平台统计按哔哩哔哩、快手、AcFun 顺序排列；在场人员按最近出现时间倒序，相同时间按名称排序，受 `present_limit` 限制。`present_limit` 只限制显示快照，不是内部保留上限：网页消费层最多保留 100,000 个未过期人员条目，达到上限时先清理过期项，再按最近出现时间批量淘汰 10,000 个最旧条目。快照只维护前 `present_limit` 项并排序，不复制、排序全部内部记录。`present` 是跨平台合并后的人员列表。在场名单的保留、过期、清空和人数统计由网页消费层负责，中间层只转发在场数据。
- 服务端不做消息压缩和分片扩展；新增帧仍应保持单条 JSON，避免依赖浏览器的特殊能力。

### 郊狼端点

`GET /dglab?tid=<配对 ID>` 是 DG-LAB 4 应用的 V4 控制端点，和网页控制台共用监听端口。配对 ID 不匹配或功能关闭时在升级前返回 404。应用连接后由程序发送 `hello`、`controller_attached`，再按 `device.op` 下发设备和波形操作；帧格式与设备操作细节见 [`dglab.md`](dglab.md)。

- 这个端点不使用 `Origin` 校验：应用是原生客户端，配对 ID 是一次性能力凭证。
- 读上限 1 MiB，消息为 JSON 文本帧；程序每 30 秒发送 `heartbeat`，并每 10 秒发送 WebSocket ping，连续 3 次没有 pong 就关闭连接。应用退出没有单独的协议帧，连接关闭和 ping/pong 是判断离线的依据。
- 每个应用连接有 32 条待发送队列；队列满时丢弃本次操作并写入 `last_error`。
- 端点只在功能开启时接受连接；关闭功能会断开已配对的应用。

## 改动清单

改接口或帧时同时检查：

1. `internal/server/server.go` / `api.go`（路由、错误、限制）
2. `internal/consumer/web/web.go`（连接、广播、快照、帧）
3. `web/src/lib/types.ts`（前端类型）
4. `web/src/overlay/Overlay.svelte`（消费帧）
5. 本文件与相关测试（`internal/server/server_test.go`、`internal/consumer/web/web_test.go`；郊狼端点同时看 `internal/consumer/dglab`）
