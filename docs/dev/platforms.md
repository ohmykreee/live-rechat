# 平台接入说明

## 哔哩哔哩

### 直连直播间（`method = "web"`）

1. 用 `room_init` 把短号转换为真实房间号；允许直接输入数字或直播间地址。
2. 获取匿名指纹（`buvid3/buvid4`），然后用 WBI 签名访问 `getDanmuInfo`。WBI 的 `wts` 和 `w_rid` 由 `internal/source/bilibili/wbi.go` 生成。
3. 连接返回的 `wss://<host>:<wss_port>/sub`，发送 JSON 认证包，开启 25 秒协议心跳，读循环处理压缩帧。认证包的 `uid` 必须取登录 Cookie 里的 `DedeUserID`；带着登录 Cookie 却发送 `uid=0` 会被服务端立即断开（close 1006），表现为“已连接”后一两秒就重连。
4. 解析部分覆盖：`DANMU_MSG`、`SUPER_CHAT_MESSAGE*`、`SEND_GIFT`、`GUARD_BUY`、`INTERACT_WORD*`、`WELCOME*`、`ENTRY_EFFECT`、`LIKE_INFO_V3_CLICK`、`ONLINE_RANK_COUNT`。
5. 礼物金额按金瓜子 `total_coin / 1000` 折算为 CNY；醒目留言使用原价 CNY；官方礼物金额只在平台提供时写入 metadata。
6. `ONLINE_RANK_COUNT` 作为平台在线人数写入房间统计，不创建消息。
7. `INTERACT_WORD_V2` 的 `data.pb` 是 base64 protobuf；解码 uid、用户名、`msg_type` 和粉丝牌后生成进场/关注/分享事件，用于在场名单。
6. 支持 `PROTOCOL_VERSION 2`（zlib）和 `3`（brotli）压缩包；固定协议测试在 `protocol_test.go` 等测试中覆盖。

WBI 签名依赖 `nav` 返回的当前密钥，密钥会轮换；不能写死。`-352` 通常表示风控/未登录，应提示用户更新登录信息，而不是无限重试。

### 官方身份码（`method = "official"`）

流程参考 `copyliu/bililive_dm`：

1. 将身份码和 app_id 发送到配置的签名服务，拿到签名头。默认的 `app_id = 1651388990835` 与签名服务地址来自该参考项目的 `BOpen.cs`，不是本项目在开放平台注册的应用；签名服务持有与该编号配套的密钥。若要改用自己在哔哩哔哩直播开放平台创建的应用，需要同时替换 `app_id` 和能使用对应密钥的签名服务地址，只改其一无法通过签名。
2. 向 `https://live-open.biliapi.com/v2/app/start` 请求官方 WebSocket 信息。
3. 使用返回的地址主机 + TCP 2243 连接，发送 `websocket_info.auth_body`，30 秒心跳，每分钟调用官方应用心跳。
4. 事件解析复用网页解析器。

限制：

- 官方通道通常不提供进场/在场事件。
- 默认签名服务是第三方；用户的身份码会发送到该服务。文档必须提醒使用可信服务。
- 需要主播账号或可用的身份码才能联调，当前仅完成实现与单元测试，未做真实身份码验收。

### 登录

`POST /api/browser/login` 每次打开新的临时资料目录的 Chrome/Edge，并禁用扩展；不会读取用户日常浏览器的资料或插件。哔哩哔哩必须看到 `SESSDATA` 才认为登录完成，避免把匿名指纹误存为登录信息。留空浏览器路径时依次使用系统默认浏览器、Chrome、Edge；登录时检测浏览器是否启用 CDP，无法启用时视为不支持。Linux 先通过 `xdg-settings` / `xdg-mime` 读取默认浏览器，未命中时再尝试 GNOME 的 `gio` 和 KDE 的 `kreadconfig`，其他桌面环境暂不保证。

## 快手

### 直连直播间（`method = "web"`）

1. 解析直播链接/短链/快手号，获取 `principalId`。优先读取直播间详情公开接口，失败时读取页面初始状态；页面初始状态里的裸 `undefined` 会先归一化为 `null`，否则 Go 的 JSON 解码会直接失败。
2. 请求同时带上 `kww`（取 Cookie 里的 `kwfv1`）和 `caver=2`；缺少 `kww` 时直播间详情会表现成 `result=2`/“未开播”。
3. 读取 `liveStreamId`、`token` 和 `websocketUrls`；缺失时尝试 websocket info 接口。`websocketinfo` 返回 `result=2` 表示平台风控或登录态失效，不是普通网络错误；控制台会显示可操作的提示，并保持重试。
4. 桌面接口没有给出完整连接信息时，自动尝试移动端 H5 兜底：用移动端 UA 打开直播间分享页，从 `/fw/live/<eid>` 取 eid，再请求 `v.m.chenzhongtech.com/rest/k/live/byUser` 获取 `token`、`liveStreamId` 和 `webSocketAddresses`。兜底成功就继续直连，失败则保留原始错误或风控提示。
5. 打开 WebSocket，发送 protobuf 编码的进入房间消息，20 秒心跳。
6. 外层 `SocketMessage` 字段：1 payloadType、2 compressionType、3 payload。支持无压缩、gzip、AES（协议固定密钥与 IV，来自网页客户端 bundle）。
7. `SC_FEED_PUSH(310)` 解析评论、点赞、分享、礼物、系统通知；`SC_LIVE_WATCHING_LIST(340)` 生成 `presence_snapshot=true` 的进场事件，仅刷新在场名单。
8. `displayWatchingCount` 作为平台观看数写入房间统计，不创建消息。
9. 礼物名称来自 `https://v.m.chenzhongtech.com/rest/wd/live/gift/all`，进程内缓存。金额按 `unitPrice * count / 10` 折算为 CNY。
10. 关注和部分身份事件不在公开推流里，适配器不会伪造。

现实限制：快手网页接口有风控和结构变化，直连直播间可能返回“未开播/操作太快/无可用连接”。`websocketinfo` 的 `result=2` 通常表示当前账号或 IP 被风控；控制台会在“直播平台”页显示提示，重新登录、切换网络或使用转发服务。真实直播间验收需要用户提供可用账号/房间，当前协议层有离线样例测试。

### 转发服务（`method = "relay"`）

连接用户配置的 `ws://` 或 `wss://` 地址，按 BarrageGrab 兼容 JSON 解析：

- `Type=1` 进入、`2` 关注、`3` 弹幕、`4` 点赞、`5` 礼物、`6` 分享、`9` 粉丝团/身份。
- 同时兼容大小写字段、字符串数字、`User.NickName` 等常见结构。
- 认证可通过 `Authorization: Bearer <token>` 与 `X-Token` 头。
- 输入事件仍经过中间层统一样式和在场处理。

### 登录

快手的登录读取同样走独立浏览器资料目录；检测到 `passToken` 或快手网页登录 cookie 后才保存。快手直连本身在多数情况下可匿名读取，登录信息主要用于出现访问限制时。

## 礼物列表

- 程序不内置礼物目录。
- 哔哩哔哩网页和官方身份码会请求直播间礼物面板；快手直连直播间会请求公开礼物接口。转发模式只能使用转发内容里的礼物名称。
- 礼物列表写入 SQLite 的 `gift_catalog`，最近一次成功获取时间写入 `gift_catalog_sync`。
- 启动时如果从未获取、超过 24 小时，或没有任何礼物样式，才会自动获取；运行期间重连不会自动刷新。
- 设置页的“刷新礼物列表”会重新连接已开启且支持礼物列表的平台，强制执行一次获取。
- 刷新只新增或更新目录项，不删除已下架的限时礼物；消息样式按 `(platform, kind, source_id)` 保持原 ID，不会因为刷新换号。

## 测试边界

- 已有：协议帧、压缩、解析器、WBI 参数、OSC、排序/样式/在场、HTTP API 的离线测试。
- 哔哩哔哩网页模式已用公开房间验证认证和连接；未验证真实直播事件流。
- 官方身份码、快手直连直播间的真实房间、快手登录 cookie 需要真实账号/房间后集中验收。
- 所有测试不得把账号 Cookie、身份码或私密直播间地址提交到仓库。
