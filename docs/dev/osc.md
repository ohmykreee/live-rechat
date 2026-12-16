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

## 规则匹配

每条规则可选择：

- `platforms`：平台数组；为空表示不限平台，配置页要求至少选择一项。
- `kind`：单个消息类型；为空时匹配全部类型，配置页要求选择一种。
- `content_regex`：普通弹幕必填，按内容正则触发；付费置顶可选，留空表示任意付费置顶。Go RE2 语法。
- `mapping_name`：按显示名称匹配，同名样式会一起命中；为空则不限。
- `mapping_id`：旧规则已保存的样式 ID；`mapping_name` 为空时才使用它，不会在启动时自动回填名称。
- `min_amount` / `max_amount`：金额范围，0 表示该方向不限。
- `enabled`：关闭后不匹配。

规则按数组顺序从上到下匹配，命中第一条后停止；同一条消息不会触发多条 OSC 规则。金额优先取消息顶层金额，缺失时取 `metadata.amount`。哔哩哔哩礼物金额为 `total_coin / 1000` CNY，快手礼物为 `unitPrice * count / 10` CNY，付费置顶为原价。

## 恢复

- `reset_after_ms > 0` 时，触发后发送恢复值；0 表示不恢复。
- 恢复值默认按类型为 `false`、`0` 或 `0.0`，可通过 `reset_value` 覆盖；`reset_after_ms` 为 0 时配置页禁用恢复值输入并说明不会发送。
- 每条规则有代次计数；重新触发或再次测试会让旧的恢复定时器失效，避免旧定时器覆盖新状态。
- 目标地址、规则或启用状态变化并重新应用配置时，旧目标的待处理恢复定时器也会失效，迟到的恢复值不会发往新目标。
- 手动“发送测试”与真实事件走同一条发送路径：同样按 `reset_after_ms` 发送恢复值。

## 热更新与校验

`osc.Apply` 校验并编译规则；目标地址或端口变化时重建 UDP 套接字。配置校验也会检查参数格式、值类型、金额上下界、恢复值和内容正则，避免保存一条永远无法触发的规则。规则或目标不可用时保留最近错误，配置页显示发送状态。

## 开发用模拟接收器

没有运行 VRChat 时，可以用：

```bash
node scripts/osc-mock.mjs --listen 127.0.0.1:9000
```

它只打印收到的 OSC 地址、参数和来源，`--once` 收到一条后退出，`-v` 打印原始字节。此工具仅用于开发和自动化验证，**不进入 Web 配置界面**。

## 测试

`internal/consumer/osc/osc_test.go` 使用本机 UDP 接收器验证 bool 触发与恢复、手动测试、int / float 值、金额范围和平台过滤、metadata 金额回退、非法规则和非 ASCII 参数名的转义。解码器在包内测试文件中，Node 模拟器在 `scripts/osc-mock.mjs` 中自带独立解码器。
