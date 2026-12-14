# 弹幕层 CSS 覆写

[← AGENTS.md](../../AGENTS.md)

“显示与互动 → 网页弹幕”最下方的“自定义 CSS”只影响 `/overlay`，不影响控制台和其他消费层。覆写保存在 `consumers.web.css_override`，随配置一起保存和推送。

## 预设样式

[`docs/css-presets/`](../css-presets/) 提供三份可直接粘贴到“自定义 CSS”的完整样式表。把文件全部内容粘进输入框并保存即可；清空输入框恢复内置样式。预设只是文本，不会自动加载，也不属于配置默认值。

| 文件 | 风格 | 特点 | 隐藏的组件 |
|---|---|---|---|
| [`youtube.css`](../css-presets/youtube.css) | 仿 YouTube / blivechat 文字风格 | 透明底、默认 20px 白色粗体、2px 黑色描边、后端匹配色用户名、黑色描边的圆形头像、绿色两段式礼物与醒目留言卡、绿色上舰卡；顶部在场栏为深色描边条，右侧醒目消息区复用同一套样式，右下角显示软件信息 | 事件图标、发送时间、平台名、事件身份标签、消息样式标签 |
| [`neon.css`](../css-presets/neon.css) | 霓虹 | 顶部在场栏为霓虹 HUD；底部两行横向排列：醒目消息在上、弹幕流在下；正文在上名字在下，白色字配青色辉光，青色描边的方形头像，消息间有青色分隔线，黄色醒目留言卡；软件信息在底部独立一行 | 事件图标、醒目消息区标题与空状态、发送时间、平台名、身份标签、消息样式标签 |
| [`wechat.css`](../css-presets/wechat.css) | 仿微信 | 白色气泡、灰色昵称、浅绿醒目留言气泡、气泡左侧的方形头像；顶部在场栏为白色胶囊，右侧醒目消息区复用白色气泡，右下角显示软件信息 | 事件图标、发送时间、平台名、身份标签、消息样式标签 |

三份预设都：

- 使用本机字体栈，不引用外部字体。`@import` 会被安全清洗移除，弹幕层的 CSP 也不允许加载外部样式表。
- 保留 `--lr-font-size`，设置页调整文字大小后仍然生效。
- 不依赖 `lr-theme-dark` / `lr-theme-light`，切换主题不会破坏配色。
- 不设置弹幕层背景，`/overlay` 仍然是纯透明；只有消息卡片、气泡、状态胶囊等组件自身有填充色。
- 保留在场栏、醒目消息区和软件信息栏，并分别用与消息流相同的风格适配。`neon.css` 把醒目消息放在弹幕流上面一行，软件信息放在最下面独立一行。
- 消息流头像只使用后端返回的头像地址；没有头像的消息不占位，进场和轻量互动在 `wechat.css` 中按系统提示处理，不显示头像。在场栏沿用项目提供的头像圆与首字，不额外伪造头像。

各预设的取舍：

- `youtube.css` 为透明底、白色粗体、2px 黑色描边，普通弹幕、互动和进场是文字行；头像为 24px 圆形，带 2px 黑色描边，位于文字左侧。用户名沿用 `--lr-accent`，即后端匹配后的颜色；礼物和醒目留言使用 YouTube 留言卡的两段绿色（`#00bfa5` 头部、`#00e9b6` 正文），上舰卡使用 `#0f9d58`。卡片颜色固定，不按金额分档。右侧醒目消息区复用同一套文字、头像和卡片，软件信息在右下角。
- `neon.css` 参考 neon 模板，把消息流改成底部横向排列，并用青色细线分隔每条消息。头像统一为 36px 方形，带青色描边和辉光，位于文字列左侧，并在所在消息元素内上下居中。醒目消息区放在弹幕流上面一行，同样横向排列；软件信息栏放在最下面独立一行，右对齐，不占用弹幕流宽度。新消息从右侧进入，超出画面宽度的旧消息被裁掉；没有自动滚动、跑马灯或循环。需要显示“醒目消息”标题时，删除 `.lr-highlight-head` 的 `display: none` 规则。
- `wechat.css` 用白色气泡还原微信消息，头像为 32px 圆角方形，位于气泡左侧。事件消息也是白色气泡；醒目留言使用浅绿气泡，交互与进场消息显示为居中的灰色系统提示，不显示头像。右侧醒目消息区复用白色气泡，软件信息在右下角。

隐藏组件是为了贴近参考样式，不影响消息接收。只隐藏事件图标、发送时间、平台名等次要信息；在场栏、醒目消息区和软件信息栏均已保留并按各自风格适配。预设只使用本文档列出的类名和变量；弹幕层结构或内置主题变化后，应重新检查三份文件的显示效果。

### 可读取的变量

| 变量 | 位置 | 说明 |
|---|---|---|
| `--lr-font-size` | `.lr-overlay` 行内样式 | 用户在设置页选择的文字大小，单位 px。 |
| `--lr-accent` | `.lr-chat-line`、`.lr-message-card`、`.lr-highlight-card`、`.lr-present-chip` 行内样式 | 当前消息或观众的颜色，来自消息样式。 |

这两个变量由行内样式写入，优先级高于普通 CSS 声明，因此覆写时不要重新定义同名变量；应直接覆盖 `font-size`、`color`、`background` 等属性。需要沿用消息颜色时读取变量即可：

```css
.lr-chat-text {
  color: var(--lr-accent);
  font-size: calc(var(--lr-font-size) + 2px);
}
```

## 类名

所有弹幕层元素都有 `lr-` 前缀的固定类名，同一类元素共用一个类。修饰类与区域类叠加使用。

### 根与主题

| 类名 | 元素 | 说明 |
|---|---|---|
| `lr-overlay` | `<main>` | 弹幕层根容器，透明、铺满窗口。 |
| `lr-theme-dark` / `lr-theme-light` | `<main>` | 当前主题，二选一。 |

### 在场栏

| 类名 | 元素 / 组件 | 说明 |
|---|---|---|
| `lr-present-bar` | 在场栏 `<header>` | 顶部胶囊容器。 |
| `lr-present-stats` | 平台状态容器 | 有在线人数时替代标题显示。 |
| `lr-stat-pill` | 单个平台状态胶囊 | 平台在线信息；当前只有哔哩哔哩和快手提供。 |
| `lr-stat-platform` | 状态胶囊内平台名 | |
| `lr-stat-metric` | 状态胶囊内指标名 | 在线 / 观看 / 热度。 |
| `lr-stat-value` | 状态胶囊内数值 | |
| `lr-present-title` | 在场标题 | 没有平台状态时显示。 |
| `lr-present-label` | 在场标题文字 | |
| `lr-present-scroll` | 在场人员容器 | 横向排列的胶囊。 |
| `lr-present-chip` | 单个在场人员 | 携带该人员的 `--lr-accent`。 |
| `lr-present-avatar` | 头像圆 | 没有头像图片时显示首字。 |
| `lr-present-avatar-initials` | 头像首字 | |
| `lr-present-avatar-image` | 头像图片层 | 行内 `background-image`。 |
| `lr-present-name` | 人员名称 | 使用 `--lr-accent`。 |
| `lr-present-role` | 人员身份标签 | |
| `lr-present-more` | “还有 N 人”胶囊 | 与 `lr-present-chip` 叠加。 |

### 消息头像

普通弹幕和事件卡片在发送者名称左侧显示头像。头像元素只在 `user.avatar` 非空时渲染；后端没有返回头像时整段元素不存在，消息行也不会留出空位。醒目消息区复用事件卡片的结构，因此同样带头像。

| 类名 | 元素 / 组件 | 说明 |
|---|---|---|
| `lr-avatar` | 消息头像容器 | 只在后端返回头像时出现；作为 `lr-chat-line`、`lr-message-card`、`lr-highlight-card` 的直接子元素。 |
| `lr-avatar-image` | 头像图片层 | 行内 `background-image`；外部 HTTPS 地址由 `/overlay/avatar` 同源代理，不直接引用平台 CDN。 |

内置样式中头像在所在消息行内上下居中。普通弹幕头像为 28px；事件卡片中的头像与事件图标同为 30px，付费置顶不再单独放大头像或图标；进场与轻量互动的头像和图标同为 18px。自定义 CSS 可以直接按 `.lr-chat-line > .lr-avatar`、`.lr-message-card > .lr-avatar` 等选择器调整。

### 舞台与消息流

| 类名 | 元素 / 组件 | 说明 |
|---|---|---|
| `lr-stage` | 舞台容器 | 弹幕与醒目区分栏的父级。 |
| `lr-columns` | 左右分栏 | 醒目区关闭时只有左栏。 |
| `lr-stream` | 左侧弹幕流 | |
| `lr-state-card` | “弹幕层已关闭”卡片 | 消费层关闭时显示。 |
| `lr-state-title` | 状态卡片标题 | |
| `lr-state-hint` | 状态卡片提示 | |
| `lr-empty-notice` | 空消息提示 | 没有消息时存在，与 `lr-sr-only` 叠加。 |
| `lr-sr-only` | 视觉隐藏工具类 | 元素仍保留给读屏软件，不显示在画面上。 |
| `lr-message-stack` | 弹幕滚动容器 | 超出高度时滚动。 |
| `lr-message-stack-inner` | 弹幕列表 | 从下往上排列。 |
| `lr-compact` | 紧凑模式修饰 | 与 `lr-message-stack-inner` 叠加。 |
| `lr-icon` | Lucide / 平台图标 | 所有 SVG 图标共用。 |

### 普通弹幕（`lr-chat-line`）

| 类名 | 元素 | 说明 |
|---|---|---|
| `lr-chat-line` | `<article>` | 普通弹幕行。 |
| `lr-chat-glow` | 左侧色条 | 背景使用 `--lr-accent`。 |
| `lr-chat-body` | 内容容器 | |
| `lr-chat-meta` | 名称行 | |
| `lr-chat-time` | 发送时间 | 24 小时制 `HH:mm`，使用浏览器本地时区。 |
| `lr-chat-name` | 发送者名称 | 使用 `--lr-accent`。 |
| `lr-chat-role` | 身份标签 | |
| `lr-chat-platform` | 平台名 | |
| `lr-chat-text` | 弹幕正文 | 字号使用 `--lr-font-size`。 |

### 事件卡片（礼物、醒目留言、上舰、进场等）

事件卡片与右侧醒目区共用同一套内部类。

| 类名 | 元素 | 说明 |
|---|---|---|
| `lr-message-card` | `<article>` | 弹幕流中的事件卡片。 |
| `lr-event-icon` | 事件图标容器 | 颜色使用 `--lr-accent`。 |
| `lr-message-main` | 内容容器 | |
| `lr-message-heading` | 名称行 | |
| `lr-message-time` | 发送时间 | 24 小时制 `HH:mm`，使用浏览器本地时区。 |
| `lr-user-name` | 发送者名称 | 使用 `--lr-accent`。 |
| `lr-role-tag` | 身份标签 | |
| `lr-mapping-tag` | 消息样式名 | 背景使用 `--lr-accent`。 |
| `lr-amount-tag` | 金额 | |
| `lr-message-text` | 事件文字 | 字号基于 `--lr-font-size`。 |

### 醒目消息区

| 类名 | 元素 | 说明 |
|---|---|---|
| `lr-highlight-panel` | `<aside>` | 右侧醒目区。 |
| `lr-highlight-head` | 醒目区标题栏 | |
| `lr-highlight-title` | “醒目消息”标题 | |
| `lr-highlight-count` | 醒目消息条数 | |
| `lr-highlight-empty` | 空状态 | |
| `lr-highlight-empty-label` | 空状态文字 | |
| `lr-highlight-stack` | 醒目消息滚动容器 | |
| `lr-highlight-stack-inner` | 醒目消息列表 | |
| `lr-highlight-card` | `<article>` | 单条醒目消息，内部类同事件卡片。 |

### 连接状态

| 类名 | 元素 | 说明 |
|---|---|---|
| `lr-status-pill` | 状态胶囊 | 连接中或已断开时显示。 |
| `lr-status-error` | 状态修饰 | 与 `lr-status-pill` 叠加，表示已断开。 |
| `lr-status-text` | 状态文字 | |

### 软件信息栏

地址带 `show_info` 参数时显示在页面右下角。

| 类名 | 元素 | 说明 |
|---|---|---|
| `lr-info-bar` | `<footer>` | 软件信息栏，左侧图标、右侧文字。 |
| `lr-info-icon` | 应用图标 | 读取 `/overlay/favicon.svg`。 |
| `lr-info-text` | 文字容器 | |
| `lr-info-powered` | “powered by ReChat” | |
| `lr-info-link` | GitHub 链接 | 指向项目仓库。 |

### 修饰类

| 类名 | 元素 | 说明 |
|---|---|---|
| `lr-kind-message`、`lr-kind-paid_top`、`lr-kind-gift`、`lr-kind-interaction`、`lr-kind-membership`、`lr-kind-enter` | `lr-chat-line`、`lr-message-card`、`lr-highlight-card` | 消息类型。 |
| `lr-platform-bilibili`、`lr-platform-kuaishou`、`lr-platform-youtube`、`lr-platform-twitch`、`lr-platform-demo` | 同上 | 消息来源平台。 |
| `lr-theme-dark`、`lr-theme-light` | 根容器 | 当前主题。 |
| `lr-compact` | `lr-message-stack-inner` | 紧凑排版。 |
| `lr-status-error` | `lr-status-pill` | 连接错误。 |

## 示例

```css
/* 放大弹幕正文，并让所有名字跟随消息颜色 */
.lr-chat-text {
  font-size: 22px;
}

.lr-user-name,
.lr-chat-name {
  color: var(--lr-accent);
}

/* 礼物事件用金色边框 */
.lr-message-card.lr-kind-gift {
  border-color: #f5c451;
}

/* 时间改用等宽数字并放大，弹幕流和醒目区一起生效 */
.lr-chat-time,
.lr-message-time {
  font-family: "Cascadia Code", Consolas, monospace;
  font-size: 11px;
}

/* 浅色主题下加深正文 */
.lr-theme-light .lr-chat-text {
  color: #1f2937;
}

/* 隐藏顶部在场栏 */
.lr-present-bar {
  display: none;
}
```

## 行为

- 文本为空（或只有空白）时关闭覆写；有内容时启用。
- 覆写文本写入 `<style id="lr-css-override">`，追加到 `document.head` 末尾；不会作为 HTML 解析。清空覆写时移除该元素。
- 单项上限 64 KiB。超过上限、或清洗后与原文不一致时，保存会被拒绝并提示。
- 控制台在保存前做一次快速检查；后端在加载配置、保存和生成弹幕层数据时都会重新清洗。
- 手改配置文件时，无法清洗成“恰好一个不带属性的 `<style>` 元素”的内容会被整段丢弃，界面显示为默认样式。

## 安全边界

覆写属于样式，不进入 HTML。后端用 [bluemonday](https://github.com/microcosm-cc/bluemonday) 处理：

- 把文本包进 `<style>` 重新解析和序列化；结果必须是恰好一个不带属性的 `<style>` 元素，出现额外 HTML 结构时整段丢弃。
- 样式文本里仍出现标签形状的内容（例如 `<svg …>`、`<script …>`）时同样整段丢弃。
- 移除 `@import`、`expression(`、`javascript:` / `vbscript:`、`-moz-binding`、`behavior:` 和 HTML 注释等旧式写法。
- 保存时会比较清洗结果与原文，出现上述内容即拒绝，而不是静默改写。

弹幕层在 CSP `style-src 'self' 'unsafe-inline'` 下运行，外部样式表本来就无法加载。覆写只用于改变外观，不能执行脚本。

## 样式层叠

弹幕层内置样式在 `web/src/overlay/overlay.css`，是全局、未分层的普通 CSS；元素类名固定，Svelte 不会改写。覆写样式表运行时最后追加，因此：

- 直接写 `.lr-chat-text { ... }` 这类单类选择器即可覆盖内置声明；同名类、同等特异性时后写入的覆写胜出。
- 内置主题变体和紧凑模式用 `:where()` 把特异性保持在一个类，避免 `light` 主题压过覆写。
- 需要覆盖已经使用多个类的内置规则时，写更高特异性的选择器（例如 `.lr-theme-light .lr-chat-text`），或使用 `!important`。
- 不要依赖 Tailwind 工具类或 Svelte 自动添加的作用域类，它们不是稳定接口。

## 视觉层级

内置样式按消息类型分层：付费置顶最大，礼物、会员与身份是标准事件卡片，弹幕是纯文字基线，进场与轻量互动是不带底色的单行小提示；在场栏只承担次要信息，使用最小字号。事件卡片宽度一致，分层只影响内置外观，不改变消息接收和排序。自定义 CSS 可以按 `lr-kind-*` 类名单独覆盖任意一层。进场与轻量互动默认隐藏样式名标签，需要时用 `.lr-kind-enter .lr-mapping-tag`、`.lr-kind-interaction .lr-mapping-tag` 重新显示。

## 改动检查

修改弹幕层结构或样式时：

- 新增、改名或删除 `lr-` 类名，必须同步本文档和外部覆写的兼容性。
- 需要外部覆写的属性不要依赖 Svelte 作用域类、Tailwind 工具类或易变的 DOM 层级。
- 保持类名稳定；需要新增视觉状态时优先叠加新的修饰类，不要替换已有类名。
- 更新 `web/src/overlay/overlay.css` 后确认覆写示例仍然有效。
