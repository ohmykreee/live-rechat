# VTube Studio 互动（VTS）

[← AGENTS.md](../../AGENTS.md)

`internal/consumer/vts` 把命中的直播消息发送给 VTube Studio 的公共插件 API（[官方开发文档](https://github.com/DenchiSoft/VTubeStudio)）。配置页位置是“显示与互动 → VTS 互动”，位于 VRChat 互动和郊狼控制之间。

## 连接与验证

- 默认连接 `ws://127.0.0.1:8001`，地址和端口可在配置页修改。要先在 VTube Studio 的设置中允许插件 API。
- 一个配置和消费层同一时间只绑定一个 VTube Studio 实例。验证通过后在配置中保存 `authentication_token`；已保存验证时，配置页锁定实例地址和端口，审批目标变更或切换地址会要求先“忘记验证”。
- “验证并连接”在未验证时发送 `AuthenticationTokenRequest`，由用户在 VTube Studio 的弹窗中允许；拿到令牌后立即用 `AuthenticationRequest` 验证，再保存配置并建立连接。已有验证时按钮改为“重新连接”，只使用保存的令牌重新建立连接，不会再次请求令牌。
- 首次验证的 `AuthenticationTokenRequest` 携带 `pluginIcon`，内容是 [`assets/vts-plugin-icon.png`](../../assets/vts-plugin-icon.png)（由应用图标生成的 128×128 PNG）的 Base64 编码，VTube Studio 在授权弹窗中显示它；`AuthenticationRequest` 不重复发送图标。
- “忘记验证”清除配置中的令牌并关闭当前连接，之后可以修改地址并重新验证。VTube Studio 侧撤销该插件后，令牌验证会失败并显示需要忘记验证后重连；程序不会悄悄重新申请令牌或弹出窗口。
- 连接断开后从 2 秒开始按倍率退避重连，上限 30 秒；稳定连接 30 秒后重新从 2 秒开始。连接被禁用或没有验证时不会连接。
- 消费层只保留一个活动 WebSocket；连接前先关闭旧连接。验证阶段的临时连接在返回令牌前关闭。令牌只保存在本机配置，配置 API 和诊断接口都把它替换为 `configured`，日志不输出令牌。
- 连接后订阅 `ModelLoadedEvent`；模型加载或卸载时重新读取热键和参数。也可以手动刷新；每次打开 VTS 规则编辑窗口时还会静默刷新一次，不阻塞窗口。

## 热键与参数

- 可用热键和输入参数只存在运行状态中，不写入配置，也不在配置页单独展示；它们只作为规则编辑器的下拉选项。热键列表来自 `HotkeysInCurrentModelRequest`，按当前加载的模型变化；参数列表来自 `InputParameterListRequest`，同时包含默认参数和所有插件的自定义参数。两个列表在内存中分别最多保留 1000 条；编辑器的下拉以虚拟列表渲染当前完整选项，搜索在前端过滤，不改变后端的保留上限。
- 自定义参数保存在 `consumers.vts.parameters`，每项包含名称、说明、最小值、最大值和默认值。名称按 VTube Studio 的要求限制为 4–32 位 ASCII 英文字母或数字，不能重复；说明最多 255 个字符；三个数值必须是 -1000000 到 1000000 之间的有限数，最小值不大于最大值，且默认值位于范围内。
- VTube Studio 对单个插件最多允许 100 个自定义参数，因此配置校验最多接受 100 项。保存配置或重新连接后，程序对每个已配置参数发送 `ParameterCreationRequest`；VTube Studio 对同一插件重复创建同名参数会覆盖范围，程序每次创建后重新读取参数列表。
- 创建某个参数失败不会断开连接，也不会阻止其他参数创建；页面显示最近错误。从配置页移除参数只会停止由本程序继续创建它，不会发送删除请求，已经存在于 VTube Studio 的参数和模型映射保持不变。
- 参数规则使用 `InjectParameterDataRequest`，模式为 `set`，一次只注入一个值。VTube Studio 要求约每秒重新注入一次才能保持控制；一次触发在约 1 秒后会让该参数回到之前的输入来源，适合表情或一次性动作。程序不代替用户持续占用参数；可选的定时恢复见下一节。

## 规则

- 规则匹配字段与 VRChat 互动、郊狼控制和 Webhook 共用 `internal/matcher`：平台、消息类型、样式名称（旧规则的 `mapping_id` 仅作兼容）、内容正则和金额范围。
- 每条规则选择一个动作：`hotkey` 调用 `HotkeyTriggerRequest`，保存 VTube Studio 返回的 `hotkeyID`；`parameter` 调用 `InjectParameterDataRequest`，保存参数名和注入值。两种动作都可保存 `reset_after_ms`，参数动作另保存 `reset_value`。可用热键或参数在规则编辑页的下拉框中搜索选择；已有规则引用的值如果暂时不在当前列表里，会保留并显示为不可用，用户可以从当前可用项中重新选择。
- 规则从上到下匹配，第一条命中的规则拥有消息，不再执行后面的规则；禁用、关闭功能或未连接时不会发送。内容正则只在消息类型为弹幕或付费置顶时生效，其他消息类型即使配置里留有正则也会忽略，与其他消费者一致。
- 规则命中后进入非阻塞有界发送队列（容量 32，与郊狼控制的连接发送队列一致，也对应 VTube Studio 自身 32 个待处理热键的上限），不阻塞中间层。未连接时的命中计入 `missed`；只有队列满时丢弃新动作才计入 `dropped`；动作请求返回错误计入 `failed` 并更新最近错误；成功会计入 `sent`；状态中的 `queued` 是尚未开始发送的动作数。清空消息队列或断开连接会使尚未开始发送的旧动作失效，这些动作不计数。
- 页面“发送测试”使用已保存规则直接调用与真实触发相同的请求，也遵循定时恢复设置；未保存、未启用、未连接、规则不存在或 VTS 返回错误时给出可操作的原因。

## 定时恢复

- `reset_after_ms > 0` 时，成功执行动作后经过该毫秒数再执行一次恢复：`parameter` 动作再注入一次 `reset_value`；`hotkey` 动作再次调用 `HotkeyTriggerRequest` 触发同一个 `hotkeyID`，不使用恢复值。`0` 表示不恢复。配置校验把时长限制在 0–3600000 毫秒；恢复值只用于参数动作，限制在 -1000000 到 1000000 之间，页面保存热键规则时会把恢复值归零。
- 实时触发和“发送测试”走同一条成功路径，都会安排恢复；主动作失败时不会安排恢复，也不会取消该规则已有的待执行恢复。
- 每条规则至多保留一个待执行的恢复。相同规则再次成功触发或测试会取消旧定时器，再按最新一次结果安排恢复；关闭自动恢复后的成功触发也会取消旧定时器。不同规则各自计时。
- 配置编译成功进入 `Apply` 会取消所有待执行恢复；编译失败保留原规则和定时器。`Stop`、断线、重连和切换实例同样取消待执行恢复。清空消息队列只丢弃尚未开始的发送动作，已安排的恢复和已经开始的触发所安排的恢复都会保留，与 VRChat 互动一致。已经开始的请求不会被队列清理或新配置撤回；连接关闭或消费层停止时，旧连接上的在途请求随之中断。
- 定时恢复请求不计入 `sent`、`failed` 或 `last_sent_at`；恢复失败会更新 `last_error`。普通动作及其定时恢复通过同一发送串行化，恢复不会越过已经开始的较新触发，旧定时器也不会覆盖较新状态。

## 状态与接口

- `GET /api/state` 的 `vts` 和 `GET /api/diagnostics` 的 `vts_consumer` 返回同一份状态：功能开关、是否已验证、是否已连接、连接状态（`disabled`、`unverified`、`connecting`、`connected`、`retrying`）、目标地址、规则数、可用热键和参数、模型信息、VTS 版本、计数、更新时间和最近错误。
- 页面状态栏始终显示 `sent`、`missed`、`dropped`、`queued` 和 `failed` 计数，没有发生时显示 0；`missed`、`dropped`、`failed` 大于 0 时用警示色显示。
- `POST /api/consumers/vts/connect`：未验证时等待用户批准并保存令牌，已有时立即重连；返回 `{ok, verified, config}`。等待审批最长 120 秒；用户拒绝、超时或 VTS 返回错误会返回可直接展示的原因。
- `POST /api/consumers/vts/forget`：清除验证并断开，返回 `{ok, config}`。
- `POST /api/consumers/vts/refresh`：读取当前热键和输入参数，未连接时返回错误。
- `POST /api/consumers/vts/test`：接受 `{rule_id}`，按已保存规则测试一次。
- 上述写接口和其它配置保存互斥，避免验证弹窗期间保存了另一组目标地址。`PUT` 与 `PATCH /api/config` 在已保存验证时修改实例地址或端口会被拒绝，错误提示先忘记验证。

## 测试

`internal/consumer/vts/vts_test.go` 使用本机 WebSocket 模拟 VTS，覆盖验证审批与拒绝、授权图标、重新连接、清除验证后断开、单连接切换、热键和参数规则、首条命中后停止、参数恢复与热键再次触发、参数创建与刷新、模型加载事件刷新、有界队列、断开计数和测试操作。`internal/config/vts_test.go` 覆盖默认值、脱敏和输入上限；`internal/server/vts_test.go` 覆盖状态、连接／清除接口及目标锁定。
