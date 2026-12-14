# 郊狼控制（DG-LAB 4 局域网）

[← AGENTS.md](../../AGENTS.md)

`internal/consumer/dglab` 是消费层：消息命中规则后，通过 DG-LAB 4 应用的 Socket 控制协议临时提高通道强度并播放波形。程序内置了 V4 控制端和配对端点，手机与电脑在同一个局域网内直连，不使用官方中继，也不额外监听端口。协议参考 [DGLAB KIT](https://github.com/dungeonlab-open/dglab-kit) 的 V4 说明。

当前版本只控制郊狼（`COYOTE_020` / `COYOTE_030`）。其他 DG-LAB 设备连接后仍会出现在「已连接的设备」里并标注不支持，但不会出现在规则编辑器中，也不会被规则选中。

配置页位置是“显示与互动 → 郊狼控制”，位于 VRChat 互动和 Webhook 推送之间。

## 配对与网络

- 配对端点为 `GET /dglab?tid=<配对 ID>`，和网页控制台共用同一个 HTTP(S) 监听端口。
- 配对 ID 在每次进程启动时随机生成（16 字节十六进制），只保存在内存里。重新生成后旧二维码立即失效，程序重启后需要重新扫码。
- 默认只监听 `127.0.0.1`，手机无法访问。需要把 `server.host` 改为 `0.0.0.0` 并重启，再从局域网地址打开控制台。
- 控制台开启 HTTPS 时配对链接使用 `wss://`；手机必须信任当前证书，否则连接失败。临时关闭 HTTPS 也可以完成配对。
- 配对接口只校验配对 ID，没有其他认证。不要把这个路径暴露到公网，也不要把二维码发给不受信任的人。
- 多个应用连接可以同时接入，设备按“应用连接 + `slotId`”区分；规则里的 `device_slots` 只保存 `slotId`，同一时间使用一台手机时没有歧义。

## 配置

```toml
[consumers.dglab]
enabled = true
# 最终输出强度上限（基础强度 + 临时强度，1–200）。
max_intensity = 100
# 三个自定义波形槽位，依次对应规则里的 custom1、custom2、custom3。
# 内容是 APP 导出的 .pulse 原文；留空表示未设置。
custom_waveforms = ["", "", ""]

[[consumers.dglab.rules]]
id = "dglab-gift"
name = "高额礼物"
enabled = true
platforms = ["bilibili", "kuaishou"]
kind = "gift"
mapping_name = ""
content_regex = ""
min_amount = 10
max_amount = 0
# 每条规则可以指定多台设备：填应用里的 slotId 数组，留空时使用第一台已连接的郊狼。
device_slots = []
# A 或 B。
channel = "A"
# 临时强度（0–200）；0 表示只播放波形。
intensity = 20
# 持续时间（100–60000 毫秒）。
duration_ms = 3000
# 内置波形或 custom1-custom3；留空只调整强度。
waveform = "breathe"
```

- 规则匹配字段复用 `internal/matcher`，与 VRChat 互动、Webhook 语义一致：平台、类型、`mapping_name`（同名样式一起命中，旧规则的 `mapping_id` 仅作兼容）、内容正则、金额范围。
- 规则只接受郊狼设备。其他设备（例如 `OVC_1` 负鼠）会显示在已连接设备列表里并带「不支持」标记，但规则编辑器不列出它们；即使旧配置里保存了这些 `slotId`，触发时也会跳过。
- 规则按数组顺序匹配，命中第一条后停止；同一条消息只会触发一次。规则仍然用应用上报的 `slotId` 选择设备；两个应用上报相同 `slotId` 时无法在规则里区分，按同一目标处理。
- 每条规则独立选择设备、通道、波形、临时强度和持续时间，因此不同规则可以触发不同的郊狼，或同一台郊狼的不同通道；`device_slots` 可以填多台设备，一次触发会同时下发到所有已连接的目标。规则指定的设备全部未连接时，这条规则不执行并计入 `missed`，不会改用其他设备；`device_slots` 为空时使用第一台已连接的郊狼。部分设备未连接时，只跳过未连接的那几台。
- `max_intensity` 限制的是最终输出强度：按应用上报的当前基础强度计算可用的临时增量，选取多台设备时以其中最高的基础强度为准，保证都不过限；基础强度已经达到上限时只播放波形、不增加强度。应用自身的舒适上限和绝对上限仍然生效。
- `waveform` 取内置值 `steady`、`breathe`、`tide`、`pulse`、`tap`、`heartbeat`、`bubble`、`rhythm`、`wave`、`climb`，或 `custom1`、`custom2`、`custom3`；为空时不发送波形。规则至少要设置波形或强度之一。
- 引用自定义波形的规则必须对应槽位已有内容；清除槽位时，页面会同时把引用它的规则改为不播放波形。保存时后端会重新校验，手工改配置留下空引用会直接报错。
- 保存后热更新，不需要重启；配对 ID 和已连接的应用不受影响。

## V4 协议实现

程序同时扮演控制端和 V4 中继，因此不需要额外的服务端。

应用连接流程：

```text
APP → ws://<电脑地址>:<端口>/dglab?tid=<配对 ID>
程序 → {"type":"hello","clientId":"<本次应用连接 ID>"}
程序 → {"type":"controller_attached","clientId":"<配对 ID>"}
程序 → {"type":"message","clientId":"<应用连接 ID>","data":{"t":"req","reqId":"lr-devices","m":"devices.get"}}
```

- 配对 ID 不匹配时在升级前返回 `404 controller_not_found`；功能关闭时同样拒绝连接。
- 应用通过 `devices.snapshot`、`devices.patch`、`slots.patch` 上报设备与状态，程序按 `slotId` 合并增量。`devices.get` 的响应也按同样的设备列表处理。
- 应用发送的 `{"type":"ping"}` 会收到 `{"type":"pong","ts":…}`；程序每 30 秒发送一次 `{"type":"heartbeat"}`。
- 应用退出没有单独的协议帧。程序像官方 V4 服务端一样每 10 秒发送 WebSocket ping，连续 3 次没有 pong 就关闭连接；应用进程被杀或网络中断、没有正常关闭连接时，状态会在约 30–40 秒内变成未连接。
- 程序下发的设备操作外层是 `message`，内层是 `req` / `device.op`：

```json
{
  "type": "message",
  "clientId": "<应用连接 ID>",
  "data": {
    "t": "req",
    "reqId": "lr-12",
    "m": "device.op",
    "data": {
      "s": "slot-a",
      "t": 4,
      "c": 0,
      "p": 1,
      "d": 3000,
      "v": 20
    }
  }
}
```

- `t: 4`（`SetTempIntensity`）临时提高通道强度，任务结束时应用会自动把临时强度归零，程序不需要自己发恢复指令；应用里手动设置的基础强度不受影响。
- `t: 0`（`AppendPulseData`）下发波形帧，`d` 是持续时间，`v` 是十六进制帧数组。
- `c` 为 `0` 表示 A 通道、`1` 表示 B 通道；优先级使用应用的默认值 `1`。
- `device.op` 的响应用于表示任务结束，程序不等待它，也不据此更新状态。

## 波形

- 波形分内置预设和三个自定义槽位。自定义槽位的 `.pulse` 原文保存在 `consumers.dglab.custom_waveforms`，规则只保存 `custom1`、`custom2`、`custom3`。配置页的「可用波形」卡片还提供一个「内置波形」预览入口，只预览预设，不写入规则。
- 每个波形帧覆盖 100 毫秒，由 8 个字节组成：4 个脉冲频率值（10–240）和 4 个脉冲强度值（0–100）。
- 频率按官方 V3 换算：电脉冲频率 10 Hz 对应 100 ms，再压缩为发送值；周期压缩函数只在包内使用。
- 内置预设按官方波形的频率/幅值特征重新生成，不复制 APP 或 dglab-kit 的原始帧数据：
  - `steady` 树荫：100% 幅值、10 Hz 恒定；
  - `breathe` 呼吸：0.6 秒渐强、0.2 秒保持、0.4 秒停止；
  - `tide` 潮汐：两段幅值波，周期从 10 ms 拉到 42 ms；
  - `pulse` 脉冲：满幅，周期从 10 ms 扫到 400 ms；
  - `tap` 变速敲击：三短一停的重复节奏，接一段长脉冲；
  - `heartbeat` 心跳节奏：长拍、停顿、短促双拍；
  - `bubble` 气泡：45 ms 周期的通断；
  - `rhythm` 律动：两段三级台阶，接五个不同周期的满幅脉冲；
  - `wave` 电波：周期 10→50 ms 后按 10 Hz 通断；
  - `climb` 攀登：频率和幅值同时上升。
  - 这些是近似包络，不保证与 APP 逐帧相同；实际体感以硬件为准。
- 自定义波形由 `internal/dglabwave` 解析和渲染，按官方 `.pulse` 语义实现：
  - 全局头 `<休息>,<速度>,<平衡>=`；休息单位 0.1 秒，速度只接受 1/2/4，平衡值只校验为数字。旧导出省略头部时按休息 0、速度 1 处理。
  - 最多 10 个小节，每小节 2–10000 个形状点，单个文件不超过 128 KB；总长上限 1 小时（含最长 600 秒的休息段）。
  - 四种频率模式都支持：1 固定、2 节内渐变、3 元内渐变、4 元间渐变。
  - 小节时长使用官方滑块表：0.1–5 秒按 0.1 秒递增，之后是 5.2/5.4/…/7.8、8/8.5/9/9.5、10–19、20/23.4/26.6/30/33.4/36.6、40/45/50/55、60/70/80/90、100/120/140/160/180、200/250/300 秒；不是全程线性 0.1 秒。
  - 休息段追加在最后一个小节之后，按 25 ms 零幅值子帧渲染。
  - 每个形状点占 `100 / 倍率` 毫秒，再按 25 毫秒拆成 V3 子帧；不足一帧补零。小节按 `ceil(时长 / 形状点总时长)` 重复，至少播放一遍。
  - 形状点强度按 0–100 处理并四舍五入；类型 0/1 只做合法性校验；频率按 0–83 映射到 10–1000 毫秒，再四舍五入压缩成 10–240 的发送值。
  - 渲染上限 60 秒：规则最长 60000 毫秒，超过 60 秒的波形只播放开头 60 秒，预览也只返回前 60 秒。
  - 上传时前端先用 `web/src/lib/dglab-pulse.ts` 做同样的校验，并调用预览接口让后端确认；配置加载和保存时 `internal/dglabwave` 再校验一次，错误信息会指出槽位或小节。
- 规则编译阶段把自定义槽位解析成帧并缓存，触发时按规则持续时间循环或截断，与内置预设计算方式一致。
- 规则持续时间决定帧数，预设循环填充；最大 60000 毫秒即 600 帧，一帧请求体保持在十几 KB，可用一次 `device.op` 发完。
- 预览弹窗由自定义槽位的「预览」按钮打开。前端调用 `POST /api/consumers/dglab/waveform/preview`，后端用同一解析器返回 25 ms 样本、周期、幅值、小节和渲染长度；弹窗只负责播放和显示，不重新解析波形。样本幅值是脉冲触发时的强度，周期长于 25 ms 时后续样本只更新频率、不单独触发脉冲；预览按周期调度得出每个 25 ms 样本的有效幅值，柱状图和状态栏的幅值都读取这个结果。
- 强度值与频率值在生成时钳制在协议范围内，测试会检查每一帧的长度和取值范围。
- `.pulse` 没有官方格式文档，解析规则是按社区实现和 APP 导出样本归纳的；实际强度、频率和体感以硬件与应用表现为准，页面提示也这样说明。

## 状态与接口

- `GET /api/state` 的 `dglab` 字段：`enabled`、`rules`、`paired`、`devices`、`sent`、`missed`、`last_sent_at`、`last_error`。`devices` 的每一项包含 `slot_id`、`name`、`type`、`client_seq`、`device_index`、`battery`、`intensity_a`、`intensity_b`、`connected`、`supported`；`client_seq` 按应用接入顺序从 1 开始，`device_index` 是同一应用内的设备序号，页面据此显示“设备名 序号 · 应用 N”。`supported` 为 `false` 的设备仍会列出并标注「不支持」，但规则不会选中它。
- `GET /api/diagnostics` 的 `dglab_consumer` 是同一份状态。
- `GET /api/consumers/dglab/pairing` 返回 `target_id`、`urls`、`loopback`、`https`。非回环监听时，地址只使用后端已知的地址：开启 HTTPS 时先列证书中的域名，再列配置的监听 IPv4 地址（监听通配地址时列出所有 IPv4 网卡地址）；不读取请求的 `Host` 或浏览器访问域名。只监听本机时返回回环地址并把 `loopback` 标为 `true`，页面据此提示修改监听地址。
- `POST /api/consumers/dglab/refresh` 强制刷新连接状态：先向每个应用连接发 ping，关闭没有 pong 的客户端，再向存活的应用请求 `devices.get`，并等待最多 400 毫秒让新设备状态到达；返回 `{ok, clients}`。「已连接的设备」右上角的「刷新设备」调用它，随后重新读取 `/api/state`。
- `POST /api/consumers/dglab/test` 接收 `{"rule_id":"…"}`，按已保存的规则触发一次。测试要求功能已开启、配置已保存且手机已连接；失败时把可直接处理的原因返回给页面。
- `POST /api/consumers/dglab/waveform/preview` 接收 `{"text":"…"}` 或 `{"waveform":"tide"}`：前者用与规则编译相同的 `internal/dglabwave` 解析器，后者用内置预设的实际帧；两者返回 `{speed,sections,rest_ms,duration_ms,rendered_ms,frames,truncated,samples}`。`samples` 是 25 ms 样本，包含 `time_ms`、`amplitude`、`period_ms`、`section`（0 表示休息段）；`rendered_ms` 最多 60000。自定义 `.pulse` 的 `rendered_ms` 是实际文件长度（含休息段）；内置预设短于 2 秒时会重复到至少 2 秒，`duration_ms` 仍表示预设周期。解析失败返回 400 和 `dglab_waveform_invalid`；未知内置波形返回 `dglab_waveform_unknown`。错误原因可直接展示。
- 没有可用设备时，命中事件计入 `missed` 而不是逐条写日志；发送失败时写入 `last_error`。

## 安全

- 规则触发后的最终输出强度受 `max_intensity` 限制（基础强度 + 临时强度），应用端还会再套一层舒适上限；持续时间上限 60 秒，结束后应用自动归零。
- 没有“全停”按钮。清空所有消息队列只丢弃尚未写给应用的设备操作，不会撤销应用正在执行的任务；需要立即停止时，在应用里把通道强度调到 0、暂停设备或关闭应用连接。断开连接时应用会取消未完成的任务。
- 程序不记录配对 ID 和二维码内容，诊断接口也不输出它们；它们只在页面和内存里存在。
- 二维码内容指向 DG-LAB 官方配对页并携带当前局域网链接；程序本身不连接官方服务，手机扫码时可能访问该页面。

## 测试

`internal/consumer/dglab/dglab_test.go` 用 `httptest` 和 gorilla WebSocket 模拟应用连接，覆盖 greet 帧、设备上报、增量状态、两条 `device.op` 的字段与顺序、第一条规则命中后停止、最终输出强度上限（基础强度计入、多设备按最高基础值计算、达到上限不再加成）、指定设备与 B 通道、多设备同时触发、指定设备缺失时不回退、强制刷新（请求 devices.get、移除不响应 ping 的客户端）、断开清理和非法配置拒绝。`waves_test.go` 校验帧长度、频率/强度范围、内置预设与配置列表一致、频率压缩取整和自定义槽位渲染。`internal/dglabwave/waveform_test.go` 覆盖官方时长表、`.pulse` 元数据、旧版无头导出、小节、形状点、四种频率模式、休息段、倍率、频率映射、内置帧预览、60 秒渲染上限和各类越界拒绝。`internal/server/server_test.go` 覆盖配对接口、未知配对 ID 的拒绝、状态字段和波形预览接口。
