# VRChat OSC

## 发送内容

OSC 地址：`<address_prefix><param>`，默认前缀 `/avatar/parameters/`。

只发送一个参数值：

- bool：OSC int32 1/0（VRChat 接受该形式）
- int：OSC int32
- float：OSC float32

所有包按 OSC 1.0 对齐（地址、类型标签、参数均为 4 字节对齐）。

## 规则匹配

每条规则可选择：

- `platforms`：平台数组；至少一项，选中全部平台表示不限平台。
- `kind`：单个消息类型。
- `content_regex`：普通弹幕必填，按内容正则触发；付费置顶可选，留空表示任意付费置顶。正则使用 Go RE2 语法。
- `mapping_id`：指定消息样式 ID，为空则不限。
- `min_amount` / `max_amount`：金额范围，0 表示该方向不限。
- `enabled`：关闭后不匹配。

金额优先取消息顶层金额，缺失时取 metadata 的 `amount`。哔哩哔哩礼物金额为 `total_coin / 1000` CNY，快手礼物为 `unitPrice * count / 10` CNY，付费置顶为原价。

## 恢复

`reset_after_ms > 0` 时，触发后发送恢复值。恢复值默认按类型为 `false`、`0` 或 `0.0`，可通过 `reset_value` 覆盖。每条规则有代次计数，重新触发会让旧的恢复定时器失效。

手动“发送测试”与真实事件走同一条发送路径：同样按 `reset_after_ms` 发送恢复值，连续点击只保留最后一次的恢复定时器。

## 热更新

`osc.Apply` 校验并编译规则；目标地址或端口变化时重建 UDP 套接字。配置校验也会同步检查参数格式、值类型、金额上下界、恢复值和内容正则，避免保存一条永远无法触发的规则。

## 开发用模拟接收器

没有运行 VRChat 时，可以用：

```bash
node scripts/osc-mock.mjs --listen 127.0.0.1:9000
```

它只打印收到的 OSC 地址和参数，`-once` 收到一条后退出，`-v` 打印原始包。此工具仅用于开发和自动化验证，**不进入 Web 配置界面**。

## 测试

`internal/consumer/osc/osc_test.go` 使用本机 UDP 接收器验证：

- bool 触发与恢复；
- 手动测试发送同样按规则恢复；
- int / float 值；
- 金额范围和平台过滤；
- metadata 金额回退；
- 非法规则。

Go 测试使用 `internal/consumer/osc/decode_test.go` 里的包内解码器；Node 模拟器在 `scripts/osc-mock.mjs` 中自带一个独立解码器。
