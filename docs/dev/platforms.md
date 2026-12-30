# 平台接入

[← AGENTS.md](../../AGENTS.md)

输入层负责把一个平台的消息转成 `domain.Event`。每个平台同一时间只使用一种连接方式。三层数据流见 [`architecture.md`](architecture.md)。

## 共同约束

- `source.Source` 实现 `ID / Platform / Method / Run`。连接、重连、登录、平台风控都属于输入层。
- 事件必须带稳定的 `SourceID`；礼物 ID、身份档位、互动类型等在同一平台内不能随刷新或重启变化。
- 事件只描述发生了什么，不生成展示文字；名称、颜色和模板由中间层按样式生成。
- 平台没有提供的事件不要伪造。在线人数、观看数等房间信息使用 `Event.Room`，不创建消息。
- 用户头像统一放 `domain.User.Avatar`（JSON `user.avatar`），不写入 `Metadata`；弹幕层只允许 HTTPS 图片，并通过 `/overlay/avatar` 同源代理加载，不把外部地址直接交给浏览器。
- 错误信息要告诉用户下一步能做什么，例如重新登录、检查网络、改用直播伴侣或转发服务。

## 哔哩哔哩

### 直连直播间（`method = "web"`）

1. 用 `room_init` 把短号或直播间地址转换成真实房间号。
2. 准备 `buvid3` / `buvid4`（优先用 Cookie，缺失时匿名获取），再用 WBI 签名请求 `getDanmuInfo`。WBI 密钥会轮换，不能写死。
3. 连接返回的 `wss://<host>:<wss_port>/sub`，发送 JSON 认证包，之后每 25 秒发送一次协议心跳。
4. 认证包的 `uid` 取登录 Cookie 中的 `DedeUserID`。带登录 Cookie 却发送 `uid=0` 会被服务端断开，表现为连接后一两秒开始重连。
5. 解析 `DANMU_MSG`、`SUPER_CHAT_MESSAGE*`、`SEND_GIFT`、`SEND_GIFT_V2`、`GUARD_BUY`、`INTERACT_WORD*`、`WELCOME*`、`ENTRY_EFFECT`、`LIKE_INFO_V3_CLICK`、`ONLINE_RANK_COUNT`。
6. `SEND_GIFT_V2` 的礼物字段在 `data.pb`（base64 protobuf）里，语义与 `SEND_GIFT` 的 JSON 字段相同：顶层是送礼人及其粉丝勋章，field 10 是礼物 ID、名称、数量、单价、实付总额、瓜子类型和时间戳。部分直播间只推 `SEND_GIFT_V2`，两种礼物命令都要处理；`COMBO_SEND` 只是连击的汇总状态，忽略它可避免同一笔连击重复计入。
7. 支持协议版本 2（zlib）和 3（brotli）的压缩帧；`INTERACT_WORD_V2` 的 `data.pb` 是 base64 protobuf，解码后用于进场和关注。
8. 礼物金额按金瓜子 `total_coin / 1000` 折算为 CNY；银瓜子礼物金额为 0；醒目留言按原价。大航海价格按平台返回值折算。
9. `ONLINE_RANK_COUNT` 作为平台在线人数写入房间统计，不创建消息。
10. `DM_INTERACTION` 只有 `type=103`（关注聚合）会转成事件：卡片只有人数、没有用户身份，每次卡片生成一条 `interaction` 事件，`source_id` 仍用 `follow` 复用现有样式，用户名写成「有 N 个人」，同一个 `id` 只报一次。`102`、`104`、`105`、`106` 分别是弹幕、送礼、分享、点赞的聚合，与各自的单独事件重复，忽略。

头像取自各命令自带的用户信息：`DANMU_MSG` 读 `info[0][15].user.base.face`（旧版本把该对象序列化成 JSON 字符串），`INTERACT_WORD` 读 `data.uinfo.base.face`，`INTERACT_WORD_V2` 读 `data.pb` 的 field 22（1=uid，2=base，其中 1=name、2=face，3=粉丝勋章），`ENTRY_EFFECT` 读 `data.face` 或 `data.uinfo.base.face`，`SEND_GIFT` 读 `data.face` 或 `data.sender_uinfo.base.face`，`SEND_GIFT_V2` 读 protobuf 的 field 3 或 field 15 的 base，`SUPER_CHAT_MESSAGE*` 读 `data.user_info.face`，`LIKE_INFO_V3_CLICK` 读 `data.uinfo.base.face`。平台同时返回 `http://` 和 `https://` 地址，输入层统一升级为 `https://`。`WELCOME*`、`GUARD_BUY` 和 `DM_INTERACTION` 的常见推送不含头像字段，保持为空，也不额外请求用户资料。

`-352` 通常表示风控或未登录，应提示用户更新登录信息，而不是无限重试。

### 官方身份码（`method = "official"`）

1. 把身份码和 `app_id` POST 到签名服务，取得签名头。
2. 带着签名头请求 `https://live-open.biliapi.com/v2/app/start`，拿到官方弹幕地址、认证体和 `game_id`。
3. 连接返回地址主机的 TCP `2243`，发送认证体；每 25 秒发送一次认证心跳，每分钟调用一次官方应用心跳。长链心跳写入失败会关闭连接并立即触发重连；应用心跳返回 `7003`（心跳过期或场次已关闭）时结束当前连接，由重连流程重新 `start` 获取新的 `game_id`，不复用旧场次。
4. 解析开放平台长链命令 `LIVE_OPEN_PLATFORM_DM`、`LIVE_OPEN_PLATFORM_SEND_GIFT`、`LIVE_OPEN_PLATFORM_GUARD`、`LIVE_OPEN_PLATFORM_SUPER_CHAT`、`LIVE_OPEN_PLATFORM_LIKE` 和 `LIVE_OPEN_PLATFORM_LIVE_ROOM_ENTER`。开放平台用字符串 `open_id` 标识用户，`uid` 已废弃并固定为 0。跨房弹幕 `LIVE_OPEN_PLATFORM_DM_MIRROR` 不属于本直播间，忽略。
5. 礼物金额在 `paid` 为真时按单价（`r_price`，缺失时用 `price`）乘数量除以 1000 折算为 CNY；免费礼物金额为 0。大航海取 `price / 1000`，醒目留言取 `rmb`。
6. 进场消息由平台限速推送（最低 10 QPS），在场名单据此更新。开放平台长链命令未提供在线人数、关注和分享事件。
7. `LIVE_OPEN_PLATFORM_LIVE_END` 表示主播已下播，`LIVE_OPEN_PLATFORM_INTERACTION_END` 表示当前 `game_id` 不再推送；两种情况都断开连接并等待重连。
8. 连接结束时调用 `https://live-open.biliapi.com/v2/app/end` 释放场次。同一房间同时存在的场次超过平台上限后，`/v2/app/start` 会返回错误，重连必须等待旧场次过期。

[官方文档](https://open-live.bilibili.com/document/)为 `LIVE_OPEN_PLATFORM_DM`、`LIVE_OPEN_PLATFORM_SEND_GIFT`、`LIVE_OPEN_PLATFORM_SUPER_CHAT`、`LIVE_OPEN_PLATFORM_LIKE` 和 `LIVE_OPEN_PLATFORM_LIVE_ROOM_ENTER` 提供 `uface`，`LIVE_OPEN_PLATFORM_GUARD` 的头像在 `user_info.uface`。头像直接取自推送，不额外请求用户信息，也不为文档没有头像字段的消息伪造头像。

内置 `app_id` 和签名服务。`config.toml` 的 `[sources.bilibili]` 中可以用 `app_id` 和 `sign_url` 分别覆盖这两项；配置项缺失或为空时使用内置值。改用自己在哔哩哔哩直播开放平台创建的应用时，必须同时替换 `app_id` 和能使用对应密钥的签名服务地址；只改其中一个无法通过签名。

身份码会发送到签名服务，应使用可信地址。

### 登录

`POST /api/browser/login` 打开一个使用临时资料目录的 Chromium 浏览器并禁用扩展，不读取日常浏览器的资料或插件。哔哩哔哩必须看到 `SESSDATA` 才认为登录完成，避免把匿名指纹误存为登录信息。

留空浏览器路径时依次使用系统默认浏览器、Chrome、Edge。登录依赖浏览器的调试接口，Firefox 及其衍生浏览器不可用；无法启用调试接口时要提示改用 Chromium 浏览器。Linux 会先通过 `xdg-settings` / `xdg-mime` 读取默认浏览器，再尝试 GNOME 的 `gio` 和 KDE 的 `kreadconfig`。

## 快手

### 直连直播间（`method = "web"`）

1. 从直播链接、分享短链或快手号解析 `principalId`。优先读取直播间详情接口，失败时读取页面初始状态；页面初始状态中的裸 `undefined` 会先归一化为 `null`。
2. 请求同时带 `kww`（取 Cookie 中的 `kwfv1`）和 `caver=2`；缺少 `kww` 时详情接口可能返回“未开播”。
3. 读取 `liveStreamId`、`token` 和 `websocketUrls`；缺失时尝试 websocket info 接口。`websocketinfo` 的 `result=2` 表示平台风控或登录态失效，不是普通网络错误。
4. 桌面接口没有给出完整连接信息时，尝试移动端 H5 兜底：用移动端 UA 打开分享页，从 `/fw/live/<eid>` 取 eid，再请求 `v.m.chenzhongtech.com/rest/k/live/byUser` 获取 token、stream id 和 WebSocket 地址。
5. 打开 WebSocket，发送 protobuf 编码的进入房间消息，之后每 20 秒发送心跳。
6. 外层 `SocketMessage` 字段为 1 `payloadType`、2 `compressionType`、3 `payload`；压缩支持无压缩、gzip 和 AES-CBC（协议固定密钥与 IV，来自网页客户端 bundle，不是用户密钥）。
7. `SC_FEED_PUSH(310)` 解析评论、点赞、分享、礼物和系统通知；`SC_LIVE_WATCHING_LIST(340)` 生成 `presence_snapshot=true` 的进场事件，只刷新在场名单；`325` 表示直播已结束，等待重新开播。
8. `displayWatchingCount` 作为观看数写入房间统计，不创建消息。
9. 礼物名称和价格来自 `https://v.m.chenzhongtech.com/rest/wd/live/gift/all`，进程内缓存。金额按 `unitPrice * count / 10` 折算为 CNY；未知礼物没有价格，仍会生成稳定名称。
10. 关注和部分身份事件不在公开推流里，适配器不会伪造。

快手网页接口有风控和结构变化，直连可能返回“未开播 / 操作太快 / 无可用连接”。`result=2` 通常表示当前账号或 IP 被风控；控制台会显示可操作提示，用户可重新登录、切换网络、改用直播伴侣或转发服务。

### 直播伴侣（`method = "companion"`）

适用于 Windows 上已登录并进入直播页面的快手直播伴侣。默认使用日志方式；配置项 `inject` 可切换到注入方式。两种方式都不修改伴侣安装文件。

**日志方式（`inject = false`）**

1. 日志位于 `%APPDATA%\KwaiLive\logs\`：优先读取伴侣原生的 `YYYY-MM-DD HH-MM-SS.txt`，选择最新的一个文件；找不到时回退到旧版的 `electron-frontend-*.log`。
2. 启动时定位到文件末尾，只处理连接之后新增的完整行；伴侣重启产生新文件、文件被截断时会从新文件继续。没有日志时提示先打开并登录直播伴侣，由输入层自动重试。
3. 原生日志中识别 `Parse LiveAryaBroadcastMessage msg:` 后的 JSON，读取 `comment_feeds`、`gift_feeds`、`like_feeds`、`share_feeds`、`follow_author_feed` 和 `enter_room_feed`；`[magic_effect] Parse msg:` 后的 JSON 读取 `fans_group_join_feed`（加入粉丝团走这条动作信号，不在常规 feed 推送里）；旧版前端日志仍识别 `[InteractiveMessageModule] handleCommentMsg`、`[InteractiveGiftsModule] onGift GeneralGift` 和 `[InteractiveAssistantMessageHostModule] start shifting messages from waiting list to visible list` 三类记录。
4. 评论记录直接映射为弹幕；礼物按 `merge_key` / `mergeKey` 的累计数量计算增量，并用记录 ID 去重；点赞、分享、关注、粉丝团加入和进场分别映射为对应事件。关注行的关注者在 `fans`，旧版日志放在 `user`，两种都读取；进场、点赞、分享的用户对象仍为 `user`。粉丝团加入按记录 ID 去重，`join_source` 和粉丝团亲密等级放在 `Metadata` 里。进场按 `sender_state` 里的粉丝团亲密度字段或 `fansGroup` 标签段区分：带粉丝团标记的记为 `enter:fans`，其 `Metadata` 带 `intimacy_level`；没有标记的仍为 `enter:normal`，标记缺失时按普通进场处理。日志不提供在线人数，适配器不会伪造。

**注入方式（`inject = true`）**

1. “打开直播伴侣”会附加 `--inspect=9229` 启动伴侣；如果伴侣已经在运行且没有开启该接口，必须完全退出后重新打开。
2. 输入层连接本机 `9229` 的 Node inspector，通过 Electron 主进程在直播页面渲染层订阅伴侣自己的 feed dispatcher（`SC_FEED_PUSH`），读取页面已经解码的评论、礼物、点赞、分享、关注和进场对象。feed 由伴侣原生进程接收，不经过 Chromium WebSocket，因此不能依赖 CDP `Network` 帧。
3. 按 `SCFeedPush` 的字段解析事件；礼物连击按 `mergeKey` / `merge_key` 和累计数量计算增量。加入粉丝团走动作信号，不经过这个 feed dispatcher，注入方式暂不提供该事件。
4. 注入方式依赖直播伴侣版本、页面模块结构和调试接口；接口不可用、页面重载或窗口变化时会断开并自动重试。注入方式可能被平台检测到，控制台会提示风险。日志方式仍作为默认的兼容路径。

**共同行为**

- 配置项 `executable` 留空时，依次使用 PATH、`Program Files`、`Program Files (x86)`、`LOCALAPPDATA` 下 `KwaiLive` 的最新版本；也可以填写 `kwailive.exe` 的完整路径。控制台的“打开直播伴侣”按钮会通过独立、脱离当前控制台和作业对象的启动器打开它；关闭本程序不会结束伴侣，已在运行时不会重复启动。
- 伴侣未打开、未登录或数据不可读时，控制台会显示对应错误并保持重试。

### 转发服务（`method = "relay"`）

连接用户配置的 `ws://` 或 `wss://` 地址，按 BarrageGrab 兼容 JSON 解析：

- `Type=1` 进入、`2` 关注、`3` 弹幕、`4` 点赞、`5` 礼物、`6` 分享、`9` 粉丝团 / 身份。
- 同时兼容大小写字段、字符串数字和 `User.NickName` 等常见结构；单条 JSON 和数组批次都接受。
- 认证使用 `Authorization: Bearer <token>` 与 `X-Token` 头（配置了令牌时）。
- 转发事件仍经过中间层统一样式，并由网页消费层按在场数据处理；能显示多少取决于转发程序的输出。

### 登录

快手的登录接口保留，控制台在“直连直播间”方式下显示登录状态和登录按钮；直播伴侣和转发服务不显示登录入口。登录接口使用独立临时资料目录，检测到 `passToken` 或快手网页登录 Cookie 后才保存。

## AcFun

### 共同行为

1. 两种方式（`method = "anonymous"` 与 `method = "login"`）使用同一条直播连接，只是换取房间凭证的身份不同；登录方式需要配置 Cookie。
2. 房间输入接受房间号或 `https://live.acfun.cn/live/<主播 uid>` 链接，取出的都是**主播 uid**，也就是房间接口的 `authorId`；A 站直播间没有短号跳转。

### 连接链路

1. `GET https://live.acfun.cn/` 读取 `_did` Cookie；配置的 Cookie 里已有 `_did` 时直接使用。
2. 匿名：`POST https://id.app.acfun.cn/rest/app/visitor/login`（表单 `sid=acfun.api.visitor`）返回 `userId`、`acSecurity`、`acfun.api.visitor_st`。登录：`POST https://id.app.acfun.cn/rest/web/token/get`（表单 `sid=acfun.midground.api`，带账号 Cookie）返回 `userId`、`ssecurity`、`acfun.midground.api_st`。
3. `acSecurity` / `ssecurity` 是 base64 的 16 字节 AES 密钥；`*_st` 是服务令牌，**作为字符串原样使用，不要 base64 解码**。
4. `POST https://api.kuaishouzt.com/rest/zt/live/web/startPlay`，query 带 `subBiz=mainApp&kpn=ACFUN_APP&kpf=PC_WEB&userId=&did=&<令牌参数名>=<令牌>`，表单 `authorId=<主播 uid>&pullStreamType=FLV`，`Referer` 必须是 `https://live.acfun.cn/live/<主播 uid>`。返回 `liveId`、`availableTickets`、`enterRoomAttach`。匿名与登录的令牌参数名分别是 `acfun.api.visitor_st` 与 `acfun.midground.api_st`，用错会被拒绝。
5. `result` 为 `1` 表示成功；`129004` 未开播、`129015` 账号受限、`380205` 需要付费门票、`-401` 会话不匹配。

### 帧格式

1. 前缀 12 字节：`AB CD 00 01`、header 长度、payload 长度，均为大端；随后是**不加密**的 protobuf `PacketHeader`，再是 payload。
2. payload 长度包含 16 字节 IV；加密时 `payload = IV ‖ AES-128-CBC(PKCS#7 明文)`。
3. 密钥按 `PacketHeader.encryptionMode` 选择，不能按消息名判断：`1`（service token）用 `acSecurity` / `ssecurity`，`2`（session key）用注册响应里的 `sessKey`。**`Basic.Register` 的响应仍然用模式 `1`**。
4. `PacketHeader.decodedPayloadLen` 是明文长度，可用于校验。

### 会话顺序

1. 连接 `wss://klink-newproduct-ws{3,2,1}.kwaizt.com/`（备用 `*.kuaishouzt.com`），地址不带任何参数。首帧直接发 `Basic.Register`；`Basic.Handshake` 只用于 TCP 变体。
2. 注册响应给出 16 字节 `sessKey`、`instanceId` 和由服务端分配的 `appId`，后续帧沿用。
3. 依次发送 `Basic.KeepAlive` 和 `Global.ZtLiveInteractive.CsCmd`（`ZtLiveCsCmd{cmdType="ZtLiveCsEnterRoom", ticket, liveId, payload=ZtLiveCsEnterRoom{enterRoomAttach}}`）。
4. 收到 `ZtLiveCsEnterRoomAck` 后按其中的 `heartbeatIntervalMs`（缺省 10000，限制在 2–60 秒）发送 `ZtLiveCsHeartbeat`；每第 5 次心跳额外发一次 `Basic.KeepAlive`。
5. 每条 `Push.ZtLiveInteractive.Message` 都要回一条空的同名命令，`PacketHeader.seqId` 用收到帧的序号。
6. `ZtLiveScMessage.compressionType == 2` 时 payload 是 gzip，解压后再解析 `messageType`。
7. `ZtLiveScTicketInvalid` 换下一个 ticket 并重新进房；`ZtLiveScStatusChanged` 的 `1`（已下播）和 `4`（被封禁）结束连接等待重连；`Basic.Unregister` 与错误码 `10018`、`10026` 同样结束连接。

### 事件映射

| 信号 | 事件 |
|---|---|
| `CommonActionSignalComment` | 弹幕，`source_id = chat` |
| `CommonActionSignalRichText` | 富文本弹幕，合并文字片段后同样记为 `chat` |
| `CommonActionSignalGift` | 礼物，`source_id` 为礼物 ID |
| `AcfunActionSignalThrowBanana` | 香蕉（免费礼物），复用目录里礼物 ID `1` |
| `CommonActionSignalLike` / `UserFollowAuthor` / `UserShareLive` | 点赞、关注、分享 |
| `AcfunActionSignalJoinClub` | 粉丝团 |
| `CommonActionSignalUserEnterRoom` | 进场；佩戴粉丝牌时用 `enter:fan`，否则 `enter:normal` |
| `CommonStateSignalDisplayInfo` | 房间统计，`watchingCount` 作为观看人数 |

- 礼物推送携带的是连击的**累计数量**（`batchSize × comboCount`），按 `comboKey` 只取增量，避免连击重复计入。`rank` 是千分之一 AC 币。
- 连击累计状态保存在内存表中，硬上限为 512 个 `comboKey`。每次更新后若超限，先清理 30 秒内未再次出现的条目，再淘汰最旧的非当前条目；当前 `comboKey` 始终保留。
- 用户身份只有 `ZtLiveUserIdentity.managerType`（房管）和 `badge`（JSON，含 `medalInfo.clubName` / `level`）两处；没有等级字段。
- `CommonStateSignalRecentComment` 是进房时补发的历史弹幕，重连会重复，因此不生成消息；`CommonStateSignalTopUsers` 是礼物榜，不是在场名单。
- A 站没有付费置顶一类的功能，适配器不会伪造。

### 礼物目录

- 礼物名称、价格和图标来自 `POST https://api.kuaishouzt.com/rest/zt/live/web/gift/list`，与该直播间绑定；每个连接重新获取，按礼物 ID 合并写入 SQLite。
- `giftPrice` 单位是 AC 币，按 **10 AC 币 = 1 元**折算；`payWalletType = 2` 是免费礼物（香蕉），金额为 0。
- 首次出现但目录里没有的礼物会触发一次补充获取；仍查不到时保留礼物 ID 作为 `source_id`，名称留空由样式的默认模板兜底。

### 测试边界

`go test ./internal/source/acfun/` 覆盖帧编解码、密钥选择、信号解析、礼物换算和房间地址解析，均为离线用例。真实直播间需要联网与正在开播的房间，只能手工联调。

## YouTube

### 官方方式（`method = "official"`）

1. 目标支持视频 ID、`watch?v=`、`youtu.be`、`/live/`、`/embed/` 地址，也支持 `/channel/UC...`、`/@handle`、`/user/` 和裸 `@handle`。
2. 视频目标用 `videos.list?part=snippet,liveStreamingDetails`（1 单位）读取 `activeLiveChatId` 和 `concurrentViewers`；频道目标先用 `channels.list` 的 `forHandle` 或 `forUsername` 解析频道 ID（1 单位），再用 `search.list?eventType=live` 查找当前直播（占用每日 100 次的搜索配额）。
3. 官方方式只在直播进行中返回 `activeLiveChatId`；未开播、已结束或聊天已关闭时返回可操作错误，并按 5 分钟（频道目标 15 分钟）间隔重试，避免反复查询消耗额度。
4. 用 `liveChatMessages.list?part=id,snippet,authorDetails&maxResults=200` 读取。首次请求不带 `pageToken`，之后使用返回的 `nextPageToken`；只支持 API key 读取公开聊天，会员专属聊天需要 OAuth。
5. 轮询间隔取配置值与响应 `pollingIntervalMillis` 的较大者；`403 rateLimitExceeded` 退避后继续，`403 quotaExceeded` 等待 5 分钟再返回错误。
6. 每次读取固定消耗 5 个调用单位，默认每日 10000 单位；在线人数只在解析直播信息时更新。Google 没有提供查询剩余额度的接口，界面不显示剩余额度，只显示连接时消耗的估算值。
7. 解析 `textMessageEvent`、`superChatEvent`、`superStickerEvent`、`newSponsorEvent`、`memberMilestoneChatEvent`、`membershipGiftingEvent`、`giftMembershipReceivedEvent`、`giftEvent`；`tombstone`、`userBannedEvent`、投票和仅会员模式切换不生成消息。
8. `amountMicros` 是字符串微单位，折算为货币金额；`tier`、`memberMonth` 是数字。`publishedAt` 作为事件时间。

[`authorDetails.profileImageUrl`](https://developers.google.com/youtube/v3/docs/liveChatMessages#resource) 是官方文档提供的头像字段，所有消息类型共用；输入层把 `http://` 和 `//` 地址规范为 `https://`。

### 网页方式（`method = "web"`）

1. 只接受视频 ID 或视频地址；频道地址需要改用官方方式。
2. 先用 oEmbed 的 `author_url` 取频道 ID，失败时依次读取 `/embed/<id>` 和移动版 watch 页的 `channelId`。
3. 参考 [ThemeMasterOS/ThemeMasterChat](https://github.com/ThemeMasterOS/ThemeMasterChat)：按当前时间手工编码 protobuf continuation（外层字段 119693434，内层包含视频 ID、频道 ID、时间戳和 `clientVersion`），POST 到 `youtubei/v1/live_chat/get_live_chat`，请求体 `context.client` 固定为 `WEB`；该网页端点不要求 API key，请求中不携带任何密钥。
4. 从响应的 `continuationContents.liveChatContinuation` 读取 `continuations[0]`，按 `invalidationContinuationData`、`timedContinuationData`、`reloadContinuationData`、`liveChatReplayContinuationData` 的顺序取下一个 continuation 和 `timeoutMs`；`playerSeekContinuationData`、空响应和 `responseContext.errors` 都视为结束或失败。
5. 解析 `liveChatTextMessageRenderer`、`liveChatPaidMessageRenderer`、`liveChatPaidStickerRenderer`、`liveChatLegacyPaidMessageRenderer`、`liveChatMembershipItemRenderer`；送礼和观众互动类渲染器在本项目中不生成消息。
6. 不需要登录或 Cookie，也不消耗 Data API 额度；接口和渲染器属于网页客户端内部结构，可能随时变化。

头像来自渲染器的 `authorPhoto.thumbnails`；有多张时取第二张，只有一张时取第一张，并规范为 `https://`。

## Twitch

两种方式都需要用户访问令牌，程序启动时调用 `https://id.twitch.tv/oauth2/validate` 获取账号和权限；配置了 Client ID、Client Secret 和刷新令牌时会在令牌临近过期或被拒绝时自动续期，并把新令牌写回本机配置。只验证用户令牌；应用访问令牌不能用于 EventSub WebSocket。续期后的令牌会写回 `config.toml`；配置 API 只向页面返回存在标记，保存设置时未修改的凭据不会提交，因此不会覆盖这段时间内自动续期的新令牌。只有页面填入新令牌或清除凭据时才会改变它。

### EventSub（`method = "eventsub"`）

1. 先用 Helix `GET /users?login=` 或 `?id=` 解析频道 ID，再连接固定地址 `wss://eventsub.wss.twitch.tv/ws`；`session_welcome` 给出 `session.id` 和 `keepalive_timeout_seconds`。
2. 用 `POST /helix/eventsub/subscriptions` 把订阅绑定到该 session，transport 为 `websocket`。必须使用用户访问令牌；订阅要在收到 welcome 后的 10 秒内创建。
3. 必需订阅 `channel.chat.message`（`user:read:chat`）；尽力订阅 `channel.chat.notification`、`channel.follow`（v2，`moderator:read:followers`）和 `channel.channel_points_custom_reward_redemption.add`（`channel:read:redemptions`）。缺少权限时只记录警告，不阻断聊天连接。
4. 读取 `session_keepalive` 时刷新读超时；`session_reconnect` 先连接新地址并等到 welcome，再关闭旧连接，订阅随 session 保留；`revocation` 记录警告。
5. 通知按 `subscription.type` 解析。`channel.chat.message` 的 `cheer.bits` 或 cheermote 片段大于 0 时按 Bits 礼物处理，否则按普通弹幕；`channel.chat.notification` 的 `sub`、`resub`、`sub_gift`、`community_sub_gift`、`raid`、`announcement` 映射为身份、互动或公告。按 `message_id` 去重，因为 Twitch 至少投递一次。
6. Twitch 的这两种方式都不提供在线人数；不要为了界面完整伪造。
7. `channel.chat.message` 和 `channel.chat.notification` 的推送不包含头像；头像只存在于 Helix [`GET /users`](https://dev.twitch.tv/docs/api/reference/#get-users) 的 `profile_image_url`，消息路径不逐个查询用户资料，`User.Avatar` 保持为空。

### IRC（`method = "irc"`）

1. TLS 连接 `irc.chat.twitch.tv:6697`，依次发送 `PASS oauth:<token>`、`NICK <login>`、`CAP REQ :twitch.tv/tags twitch.tv/commands`、`JOIN #<channel>`；`login` 来自令牌校验。遵守服务器主动发送的 `PING`，原样回复 `PONG`；收到 `RECONNECT` 时断开重连。
2. 按 IRCv3 解析标签：值中的 `\s`、`\:`、`\\`、`\r`、`\n` 在拆分后还原。单次读取可能包含多行，按 CRLF 分行。
3. `PRIVMSG` 带 `bits` 标签时按 Bits 礼物处理，否则按普通弹幕。`USERNOTICE` 的 `msg-id` 为 `sub`、`resub`、`subgift`、`submysterygift`、`giftpaidupgrade`、`raid`、`announcement` 时映射为对应事件；其余类型忽略。`CLEARCHAT`、`CLEARMSG`、`ROOMSTATE` 当前不生成事件。
4. 用户身份取 `user-id`、`display-name` 和 `badges` / `badge-info`；时间取 `tmi-sent-ts`。IRC 不提供头像、频道点数、关注和在线人数，也不额外查询用户资料。

## 礼物目录

- 程序不内置礼物清单。YouTube 和 Twitch 没有可读取的礼物目录，礼物名称来自消息本身。
- 哔哩哔哩直连和官方身份码会请求直播间礼物面板；快手直连会请求公开礼物接口。快手直播伴侣首次连接时同时请求在线礼物接口并读取伴侣缓存的 `%APPDATA%\KwaiLive\gift\gift_list.json`，按礼物 ID 合并（在线字段优先、本地补全）；在线请求每个输入层实例只尝试一次，失败会在重连时重试；日志中的礼物名称优先，在线请求失败时使用本地文件或 SQLite 缓存。转发模式只能使用转发内容里的礼物名称。
- 礼物目录按来源 ID 合并写入 SQLite 的 `gift_catalog`，最近一次成功获取时间写入 `gift_catalog_sync`；B 站同名但 ID 不同的礼物都会保留独立目录项，已下架礼物不删除。
- 哔哩哔哩和快手的礼物事件与目录项使用相同的 `source_id`，直接使用平台礼物 ID；拿不到 ID 时使用礼物名称。
- 启动时或开启平台时，如果从未获取、超过 24 小时或没有任何礼物样式，会自动获取；运行期间单纯重连不会自动刷新。
- 设置页的“刷新礼物列表”会强制执行一次目录获取，不重启输入源。成功的平台同时更新输入源内存目录和 SQLite；已连接时 AcFun 复用当前房间会话，没有活动会话时单独完成一次房间握手。多个平台分别刷新，一个平台失败不影响其他平台。
- 刷新只新增或更新目录项，不删除已下架的限时礼物；消息样式按 `(platform, kind, source_id)` 保持原 ID，不会因为刷新换号。

## 测试边界

`go test ./...` 覆盖协议帧、压缩、解析器、WBI 参数、YouTube continuation/渲染器、Twitch IRC/EventSub 事件和礼物目录解析等离线逻辑。真实直播间、官方身份码、快手登录、YouTube 配额与 Twitch 令牌需要可用账号或房间，只能手工联调；哔哩哔哩直连可用 `-tags bilibili_liveprobe` 的联调探针抓真实命令和事件，YouTube 网页方式可用 `-tags youtube_liveprobe` 的探针抓真实聊天和头像，见 [`build-test.md`](build-test.md)。测试和提交中不得出现账号 Cookie、身份码、签名服务凭据或私密直播间地址。
