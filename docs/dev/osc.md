# VRChat OSC

[← AGENTS.md](../../AGENTS.md)

`internal/consumer/osc` 把命中的直播事件发成 OSC UDP 消息，用来触发 VRChat 角色参数。规则在设置页“显示与互动 → VRChat 互动”编辑，保存后热更新。

## 发送内容

OSC 地址为 `<address_prefix><param>`，默认前缀 `/avatar/parameters/`。

- 配置前缀必须是以 `/` 开头的 OSC 地址；默认值以 `/` 结尾，规则编译时会补上缺少的结尾 `/`。
- 参数名可以是字母、数字、下划线、点，也可以是中文等非 ASCII 字符；不允许空格和控制字符，长度上限按字符计 64 个。
- 每条规则只发送一个参数值：
  - bool：OSC int32 `1` / `0`（VRChat 接受该形式）。
  - int：OSC int32，范围 32 位有符号整数。
  - float：OSC float32。
- 消息按 OSC 1.0 对齐：地址、类型标签和参数均为 4 字节对齐。

地址里的非 ASCII 字符按 VRChat 的写法转成 `\uXXXX` 字面量，BMP 之外的字符按 UTF-16 代理对拆成两段（`😀` → `\ud83d\ude00`）。VRChat 只匹配转义后的文本，直接发 UTF-8 原文不会命中，所以 `测试开关` 实际发送的地址是 `/avatar/parameters/\u6d4b\u8bd5\u5f00\u5173`。这是 VRChat 的实现行为，官方文档没有承诺，升级 VRChat 后需要重新验证。

## 参数列表

规则编辑器每次打开都会调用 `POST /api/consumers/osc/parameters`，由后端按自己已保存的配置决定是否向 VRChat 的 OSCQuery HTTP 服务请求当前角色的参数列表。前端不会自行决定请求条件。

- 只有已保存的 VRChat 互动开启且地址前缀规范化后为 `/avatar/parameters/` 时才请求 VRChat。禁用功能、改成其它前缀、更换目标地址或端口都会清空内存中的列表并丢弃迟到的响应；规范化与规则编译一致（补上开头的 `/` 和结尾的 `/`）。
- VRChat 每次启动会为 OSCQuery HTTP 服务选择一个随机 TCP 端口，并通过 mDNS 的 `_oscjson._tcp.local.` 服务广播。`internal/consumer/osc/discovery.go` 在 OSC 消费层内部完成发现，不提供给其它模块：先尝试配置主机的 OSC 目标端口下一个端口（默认 `9000` 对应 `9001`）和 `9001` 作为兼容直连，都失败后向 `224.0.0.251:5353` 查询 PTR 记录（最多等待 800ms），只采纳实例名包含 `VRChat` 的广告，读取 SRV 端口及目标 A/AAAA 地址，再依次用配置主机和广告地址尝试该端口。请求路径为 `/avatar/parameters`，只读取节点下的直接叶子参数，不跟随嵌套命名空间。
- 获取是 best effort：未运行、mDNS 无响应、超时、非 200、响应超过 4 MiB、JSON 非法或缺少参数节点都返回空数组。接口仍返回成功，不写入 `last_error`，不产生 info / warn 日志；失败只记 debug。
- 参数列表不写入配置，只在内存中保留最近一次获取结果，最多 1000 条。名称去除首尾空白，只接受与规则配置相同的合法参数名；VRChat 地址里的 `\uXXXX` 转义会解码为 UTF-8 名称（含代理对），重复项按解码后的名称去重，最终按忽略大小写的名称排序。节点的 `TYPE` 按 `T` / `F` → `bool`、`i` → `int`、`f` → `float` 映射为规则类型；缺失或其它类型不写入类型表，但参数名仍保留。获取失败会清空旧列表和类型表。
- `POST /api/consumers/osc/parameters` 始终返回 `{ok, parameters, parameter_types}`，`parameters` 始终是名称数组，`parameter_types` 始终是对象，只包含已知类型的参数。`GET /api/state` 的 `osc.parameters` / `osc.parameter_types` 和诊断接口的 `osc_consumer` 中同名字段是同一份内存数据，`parameters_updated_at` 是最近一次成功获取的时间，列表清空后省略。
- 前端只有拿到非空列表后才显示参数名搜索建议。点击或聚焦参数名称输入框后在下方弹出绝对定位的悬浮面板，与输入框相距 4px 且不占据文档流，会覆盖后续字段：输入为空时显示“键入开始搜索”，输入后在前端做忽略大小写的模糊匹配（前缀、子串优先，其次按顺序的子序列），同时尝试原始 UTF-8 名称和 `\uXXXX` 转义形式；按相关度和名称长度排序，最多渲染 50 条，并提示是否还有更多结果。没有匹配时提示仍可保存当前输入，不阻止保存。列表为空时不显示面板、提示或任何搜索行为。选择搜索结果时，如果后端提供了该参数的类型且与当前 `value_type` 不同，会像手动切换类型一样更新参数类型，并把触发值和恢复值重置为该类型的默认值；类型相同或没有类型信息时保持当前选择。

## 规则匹配

每条规则可选择：

- `platforms`：平台数组；为空表示不限平台，配置页要求至少选择一项。
- `kind`：单个消息类型，必填且必须是受支持的类型；为空或未知类型都会被配置校验拒绝。
- `content_regex`：普通弹幕必填，按内容正则触发；付费置顶可选，留空表示任意付费置顶。Go RE2 语法。
- `mapping_name`：按显示名称匹配，同名样式会一起命中；为空则不限。
- `mapping_id`：旧规则已保存的样式 ID；`mapping_name` 为空时才使用它，不会在启动时自动回填名称。
- `min_amount` / `max_amount`：金额范围，0 表示该方向不限。
- `enabled`：关闭后不匹配。

规则按数组顺序从上到下匹配，命中第一条后停止；同一条消息不会触发多条 OSC 规则。金额优先取消息顶层金额，缺失时取 `metadata.amount`。哔哩哔哩礼物金额为 `total_coin / 1000` CNY，快手礼物为 `unitPrice * count / 10` CNY，付费置顶为原价。

## 恢复

- `reset_after_ms > 0` 时，触发后发送恢复值；0 表示不恢复。
- 恢复值默认按类型为 `false`、`0` 或 `0.0`，可通过 `reset_value` 覆盖；`reset_after_ms` 为 0 时配置页禁用恢复值输入并说明不会发送。
- 每条规则至多保留一个待触发的恢复定时器；重新触发或再次测试会取消并替换旧定时器，避免旧定时器覆盖新状态。
- 每次配置通过校验并进入应用时（即使目标连接失败），以及消费层停止时，待处理的恢复定时器都会被取消；迟到的恢复值不会发往新目标。
- 清空消息队列不会取消已经安排的恢复定时器：OSC 消费层不参与队列清理，恢复仍会按时发送。VTS 的定时恢复（参数注入或热键再次触发）使用相同语义。
- 手动“发送测试”与真实事件走同一条发送路径：同样按 `reset_after_ms` 发送恢复值；禁用的规则不能手动测试。

## 热更新与校验

`osc.Apply` 校验并编译规则；目标地址或端口变化时重建 UDP 套接字。配置校验也会检查参数格式、值类型、金额上下界、恢复值和内容正则，避免保存一条永远无法触发的规则。规则或目标不可用时保留最近错误，配置页显示发送状态。

## 开发用模拟接收器

没有运行 VRChat 时，可以用：

```bash
node scripts/osc-mock.mjs --listen 127.0.0.1:9000
```

它只打印收到的 OSC 地址、参数和来源，`--once` 收到一条后退出，`-v` 打印原始字节。此工具仅用于开发和自动化验证，**不进入 Web 配置界面**。

## 测试

`internal/consumer/osc/osc_test.go` 使用本机 UDP 接收器验证 bool 触发与恢复、手动测试、int / float 值、金额范围和平台过滤、metadata 金额回退、非法规则和非 ASCII 参数名的转义；`internal/consumer/osc/parameters_test.go` 使用本机 HTTP 模拟 OSCQuery 验证参数列表解析、类型映射、转义解码、1000 条上限、保存配置门槛、失败时静默返回空、mDNS 发现端口的回退和迟到响应；`internal/consumer/osc/discovery_test.go` 覆盖 mDNS 的 PTR/SRV/A/AAAA 记录解析、服务过滤、排序和取消。`internal/server/osc_parameters_test.go` 覆盖参数列表接口与带类型的 `parameters` / `parameter_types` 状态字段；`web/src/lib/osc-parameters.test.ts` 覆盖前端模糊搜索与展示上限，`web/tests/e2e/osc-parameters.test.ts` 覆盖选择结果后自动更新参数类型。解码器在包内测试文件中，Node 模拟器在 `scripts/osc-mock.mjs` 中自带独立解码器。
