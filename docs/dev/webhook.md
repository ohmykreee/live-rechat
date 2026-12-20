# Webhook 推送

[← AGENTS.md](../../AGENTS.md)

`internal/consumer/webhook` 是消费层之一：消息命中规则时，把完整 `domain.Message` 以 JSON POST 到远端 HTTP 地址。它和网页弹幕、VRChat OSC、VTS、郊狼控制相互独立，可以单独开关；推送失败或远端变慢不会阻塞中间层和其他消费层。

## 配置

```toml
[consumers.webhook]
enabled = true
# 单次请求的超时时间，100–60000 毫秒，默认 5000。
timeout_ms = 5000

[[consumers.webhook.rules]]
id = "webhook-gift"
name = "高额礼物"
enabled = true
platforms = ["bilibili", "kuaishou"]
kind = "gift"
mapping_id = ""          # 旧规则兼容字段
mapping_name = ""        # 按显示名称匹配；同名样式一起命中；为空表示不限
content_regex = ""       # 只对 message / paid_top 生效
min_amount = 10          # 0 表示不限
max_amount = 0
url = "https://example.com/live-rechat"
```

- `platforms` 为空表示不限平台；`kind` 必填且必须是受支持的消息类型，为空或未知类型都会被配置校验拒绝。配置页要求至少选择一个平台和一个类型。
- `url` 必须是以 `http://` 或 `https://` 开头的完整地址，否则保存和热更新都会拒绝。
- 规则匹配字段复用 `internal/matcher`，与 VRChat OSC、网页醒目区语义一致：平台、类型、`mapping_name`（同名样式一起命中，旧规则的 `mapping_id` 仅作兼容，不会自动回填名称）、内容正则、金额范围。
- 规则按数组顺序匹配，命中第一条后停止；同一条消息只会推送一次。金额优先取消息顶层金额，缺失时取 `metadata.amount`。
- 配置页在“显示与互动 → Webhook 推送”，规则支持拖动排序、复制、编辑、删除和“发送测试”。

## 推送行为

- 每个命中事件发送一个 `POST` 请求，`Content-Type: application/json; charset=utf-8`，`Accept: application/json`。
- 附加请求头：`X-Live-Rechat-Event: message`、`X-Live-Rechat-Rule: <规则 id>`、`User-Agent: live-rechat/<版本>`。程序不校验响应体；`2xx` 视为送达，其余状态码或网络错误记为失败。
- 推送在独立队列中按消息到达顺序串行发送，不占用中间层的处理循环。队列上限 128 条；满时新消息被跳过，`dropped` 计数加一，页面显示“已跳过”。
- 不自动重试，避免接收端收到重复事件。失败次数和最近错误显示在配置页，并出现在 `GET /api/state` 的 `webhook` 与 `GET /api/diagnostics` 的 `webhook_consumer` 中。
- 开启 `middleware.persist_queue` 时，待发送队列同时写入 `persist/webhook.aof`：入队追加 `add` 记录（规则 ID、规则名称和完整推送 JSON），成功送达或正常失败后追加 `done` 记录。目标 URL 不写入队列文件，恢复时按规则 ID 从当前配置中已启用的规则解析；规则已删除或禁用的待发送项会被跳过。文件按需压缩，只重写仍未完成的项。
- 启动时重放未完成的推送。退出时被取消的发送会保留记录并在下次启动重试，因此接收端可能收到重复推送，可用消息 ID 与规则 ID 去重；正常发送失败仍不重试。
- 保存配置会立即丢弃规则已禁用或删除的待发送项，并为持久化记录写入完成标记，不增加 `dropped` 或 `failed`；已经开始的请求继续完成。
- 控制台的“清空所有消息队列”会丢弃待发送队列里尚未开始的推送；正在发送的请求继续完成，之后命中的消息照常入队。清空不会增加 `dropped` 或 `failed` 计数。
- `enabled=false` 时不发送；保存配置后热更新规则与超时，不需要重启。
- “发送测试”是同步请求，直接把错误返回给页面；它要求配置已保存且规则已启用，并使用带 `test: true` 的示例消息，不会等待真实事件。

## 推送格式

外层是同一条消息的包装，`message` 是完整的 `domain.Message`（与网页消费层收到的是同一个对象），不做裁剪或重新渲染：

```json
{
  "event": "message",
  "sent_at": "2026-12-05T03:21:07.498+08:00",
  "rule": { "id": "webhook-gift", "name": "高额礼物" },
  "message": {
    "id": "m_19b2c7e4a10_42",
    "seq": 42,
    "time": "2026-12-05T03:21:07.412+08:00",
    "platform": "bilibili",
    "source": "web",
    "kind": "gift",
    "user": {
      "id": "2048123",
      "name": "观众甲",
      "avatar": "https://i0.hdslb.com/bfs/face/example.jpg",
      "level": 21,
      "role": "guard:3",
      "role_label": "舰长"
    },
    "text": "观众甲 送出 小心心 ×1",
    "mapping": {
      "id": "map_bilibili_gift_1000",
      "platform": "bilibili",
      "kind": "gift",
      "source_key": "1000",
      "name": "哔哩哔哩 · 礼物 · 小心心",
      "color": "#7c9c86",
      "text_template": "{user} 送出 {item} ×{count}",
      "builtin": false,
      "auto_generated": false,
      "created_at": "2026-11-20T10:00:00+08:00",
      "updated_at": "2026-11-20T10:00:00+08:00"
    },
    "color": "#7c9c86",
    "amount": 15,
    "currency": "CNY",
    "count": 1,
    "metadata": {
      "gift_id": "1000",
      "gift_name": "小心心",
      "count": 1,
      "amount": 15,
      "coin_type": "gold"
    },
    "raw_source_id": "1000"
  }
}
```

字段说明：

| 字段 | 含义 |
|---|---|
| `event` | 固定为 `message`，以后新增事件类型时用于区分。 |
| `sent_at` | 程序发出推送的时间（RFC 3339，带时区）。 |
| `test` | 仅“发送测试”出现，固定为 `true`；真实事件省略该字段。 |
| `rule.id` / `rule.name` | 命中的规则。接收端应以 `rule.id` 做分发，名称可随时修改。 |
| `message.id` / `seq` | 消息序号；未恢复持久化队列时每次启动从 1 重新计数，恢复时接着已恢复消息的最大序号继续，新消息不会与恢复消息使用同一 ID。 |
| `message.time` | 消息发生时间，用于和平台侧事件对齐。 |
| `message.platform` / `source` / `kind` | 平台、来源方式（`web`、`official`、`relay`、`demo`、`test`）与统一消息类型（`message`、`paid_top`、`gift`、`interaction`、`membership`、`enter`）。 |
| `message.user` | 发送者；`role` / `role_label` 是平台身份，可能缺失。 |
| `message.content` | 平台原文（弹幕、付费留言）。礼物、进场等类型没有该字段。 |
| `message.text` | 按消息样式渲染的展示文字；只用于显示，不要用它解析语义。 |
| `message.mapping` | 生成 `text` 时使用的消息样式；样式修改后新消息会使用新值。 |
| `message.color` | 消息样式颜色，`#RRGGBB`。 |
| `message.amount` / `currency` / `count` | 金额（已折算为人民币）、货币和数量，视类型缺失。 |
| `message.metadata` | 平台专有信息，如礼物 ID、粉丝牌、原始字段；结构随平台和类型变化，缺失或新增字段都不能让接收端报错。 |
| `message.raw_source_id` | 平台侧稳定 ID（礼物 ID、身份档位、互动类型等），可用于自己维护的映射。 |

弹幕和付费置顶会带 `content`，可用它做关键词处理；其余类型按 `kind` 和 `metadata` 判断。适配器丢弃的原始大字段不会出现在 `metadata` 中。

### 测试推送示例

示例消息沿用规则中的平台与类型（缺失时按哔哩哔哩、弹幕处理），并带 `test: true`：

```json
{
  "event": "message",
  "sent_at": "2026-12-05T03:25:11.020+08:00",
  "test": true,
  "rule": { "id": "webhook-gift", "name": "高额礼物" },
  "message": {
    "id": "webhook-test",
    "seq": 0,
    "time": "2026-12-05T03:25:11.020+08:00",
    "platform": "bilibili",
    "source": "test",
    "kind": "gift",
    "user": { "id": "test", "name": "测试观众" },
    "content": "测试消息",
    "text": "测试观众：测试消息",
    "color": "#7c9c86",
    "metadata": { "test": true }
  }
}
```

### 接收示例

任何能接收 HTTP POST 的服务都可以；下面是不依赖第三方包的最小接收器：

```js
import http from 'node:http';

http.createServer((request, response) => {
  const chunks = [];
  request.on('data', (chunk) => chunks.push(chunk));
  request.on('end', () => {
    if (request.method !== 'POST') {
      response.writeHead(405).end();
      return;
    }
    const event = JSON.parse(Buffer.concat(chunks).toString('utf8'));
    console.log(event.rule.name, event.message.user.name, event.message.text);
    response.writeHead(204).end();
  });
}).listen(8787, '127.0.0.1', () => {
  console.log('监听 http://127.0.0.1:8787/hook');
});
```

在配置页把规则地址填为 `http://127.0.0.1:8787/hook`，保存后先点“发送测试”，确认收到 `test: true` 的数据，再开启推送。

## 安全与排障

- 地址里常带访问令牌，配置文件和配置页会显示原文；诊断接口与日志不会输出完整地址，错误里只保留连接失败的原因。
- 推送使用 Go 默认的 TLS 校验；接收端使用自签名证书时，需要换成受信任的证书，或在本机反向代理后使用 `http://`。
- 页面显示“无法连接 Webhook 地址”时，检查地址、端口、接收端进程和防火墙；收到非 2xx 时，页面会显示状态码。
- 远端响应慢会拖慢后续推送；队列满后新消息被跳过。此时应提高接收端响应速度，或减少命中规则的消息量。
- 不要只看 `message.text`：它随消息样式变化；需要稳定语义时使用 `kind`、`content`、`metadata` 和 `raw_source_id`。

## 测试

`internal/consumer/webhook/webhook_test.go` 使用 `httptest` 覆盖规则命中、请求头与字段、平台 / 类型 / 金额过滤、第一条命中后停止、非 2xx 失败、连接失败不泄漏令牌、测试推送和非法配置拒绝。`internal/server/server_test.go` 的 `TestWebhookTestEndpoint` 验证保存配置后测试接口能实际送达。
