# 前端

## 技术栈与构建

- Svelte 5 runes，TypeScript 6，Vite 8，Tailwind CSS 4。
- shadcn-svelte 组件由 CLI 生成，配置文件 `web/components.json`。不要手改生成风格后再叠加一套自定义组件。
- 界面图标统一 `@lucide/svelte/icons/<name>`。
- 只有哔哩哔哩、快手平台标识使用 `simple-icons` 的品牌图形；应用图标来自 `assets/icon.svg`，由 `scripts/make-icon.mjs` 生成 PNG/ICO。
- 主题以 shadcn Mira / Mist / Emerald 预设为基线，主色使用克制的绿色。禁止发光、玻璃拟态和装饰性渐变卡片。
- 网页标题与控制台中的应用名称显示为 ReChat。
- `pnpm --dir web build` 输出到 `web/dist`；根包通过 `go:embed` 把该目录打进二进制，前端源码不进入 Go 包。
- `web/dist` 的构建产物被忽略，只提交 `.gitkeep` 作为 `go:embed` 占位；Vite 构建结束时会自动补回。发布前必须运行构建脚本，否则二进制没有可用界面。
- `web/pnpm-workspace.yaml` 固定供应链与工具链策略：`minimumReleaseAge: 7200` 只解析发布满五天的版本，`engineStrict: true` 让不匹配的 Node/pnpm 直接失败。`web/package.json` 的 `engines` 固定 Node 26.14.0 与 pnpm 12.8.1。新版本被冷静期挡住时降低依赖版本，不添加排除项。

## 页面

配置页是单页应用，路径 `/`，通过查询参数 `?tab=platforms|styles|output|settings` 深链到一级标签。

一级标签全部使用用户语言：

1. 直播平台
2. 消息样式
3. 显示与互动
4. 设置

内部小标签：

- 直播平台：哔哩哔哩 / 快手。每个平台独占一个标签内容；平台名后的圆点显示状态：灰色未启用、绿色已连接、红色已启用但未连接；圆点只读取已应用状态，未保存的配置修改不会改变它。
- 显示与互动：网页弹幕 / VRChat 互动 / Webhook 推送。每个消费层独占一个标签内容；标签名后的圆点显示开关状态：绿色开启、灰色未开启；圆点只读取已应用状态，未保存的配置修改不会改变它。
- 设置：运行设置 / 连接设置 / 浏览器 / 文件位置 / 系统诊断。连接设置包含监听地址与端口、HTTPS 证书导入和可信反向代理。

消息样式是单页：先显示消息样式列表，再显示“消息处理”设置。样式列表每页显示 20 条，使用列表下方的分页控件翻页。不要把 demo 按钮或 `osc-mock` 说明放回配置页。

网页弹幕的在场保留、在场人数和显示在场名单开关在网页弹幕设置内；在场跟踪器实现位于 `internal/consumer/web/presence.go`。

VRChat 互动和 Webhook 推送的状态条位于主开关下方、目标字段上方。Webhook 的 JSON 内容说明并入卡片描述，状态条下方不再单独放提示。规则列表底部只保留一行“保存后生效。从上到下匹配，命中第一条后停止。”提示。

## 状态与 API

- 配置文件与运行状态分别从 `/api/config`、`/api/state` 读取；保存后重新同步。
- 配置对象在 `$state` 中做深拷贝保存，`dirty` 通过 JSON 快照比较。
- 未保存状态只在顶栏显示：`dirty` 时在“打开弹幕层”和“保存”之间显示胶囊，已保存时不显示提示文字。
- 嵌套数值字段绑定组件 Input；新增组件时不得破坏数值类型（API 的反序列化会拒绝字符串数字）。
- 主题使用 `ThemeSelect.svelte`（shadcn Tabs 分段控件）。控制台主题取 `app.theme`，弹幕层主题取 `consumers.web.theme`；`auto` 跟随浏览器 `prefers-color-scheme`，改动即时预览、保存后持久化。
- VRChat OSC、Webhook 推送与网页醒目区共用 `web/src/lib/match-rule.ts` 的匹配字段校验和样式过滤；样式下拉统一使用 `MappingSelect.svelte`，搜索只在已加载的样式列表内过滤。Webhook 规则额外要求可用的 http/https 地址，编辑组件为 `WebhookRuleEditor.svelte`。
- 三个规则列表都支持拖动排序，顺序即匹配优先级；从上到下匹配，OSC 与 Webhook 命中第一条后停止。拖动使用 Svelte `animate:flip` 与 `transition:fade`，悬停位置显示虚线占位；判定覆盖整个列表，拖到列表外释放时按位置落到第一条或最后一条。
- 映射列表默认不显示 demo；后端 `include_demo=true` 只供调试。
- API 用户错误显示后端可操作的中文提示。

## 连接设置

- 监听地址、端口、HTTPS 开关、证书、私钥和可信反向代理都在“设置 → 连接设置”。
- 需要重启的项在受影响设置的标题右侧显示“重启生效”胶囊，胶囊与标题同高；有开关时胶囊紧挨标题，开关在胶囊之后。出现胶囊后，提示文字不再重复说明需要重启。
- 证书和私钥使用隐藏的 `<input type="file">` 读取 PEM 文本，写入 `config.server.tls_cert_pem` / `tls_key_pem`。界面只显示“已导入”或当前选择的文件名，不回显内容；保存时由后端校验配对。
- 可信反向代理是逗号分隔的 IP/CIDR 文本，只影响访问日志中的 `client_ip`，不得在界面文案中暗示它会限制访问。
- 运行设置依次为应用主题、礼物列表、日志。日志级别和日志输出在同一个分隔区内；日志级别保存后立即生效，日志输出、文件夹和大小上限需要重启，胶囊放在日志输出标题右侧。

## i18n

所有用户可见文字都放在 `web/src/lib/i18n/index.ts`。Svelte 组件中不得出现中文硬编码。

当前只有中文。新增文字应使用稳定的扁平 key，例如 `input.bilibili.roomId`。参数用 `{name}` 占位符，统一通过 `t(key, params)` 取用。

## 弹幕层

`/overlay` 是独立入口，通过 `/ws` 接收：

- 首次：`{type:"snapshot", config, messages, highlights, present, stats}`
- 消息：`{type:"message", message}`
- 醒目消息：`{type:"highlight", message}`
- 在场：`{type:"presence", present, stats}`
- 设置变化：`{type:"config", config, reset, highlight_reset, present, stats}`

显示要求：

- 透明背景（`html/body` 透明，不填充画布颜色）。
- 消息从下往上排列，最多保留 `max_messages`；顶部显示在场名单。
- `config.highlight_enabled` 为 true 时，弹幕层分为左右两栏：左侧仍是完整弹幕流，右侧是醒目消息区，保留最近 `highlight_history` 条匹配消息。为 false 时保持原来的单列弹幕流。
- 右侧消息由消费层按 `consumers.web.highlight.rules` 匹配，规则字段与 VRChat OSC 规则一致（平台、类型、样式、金额、内容正则），但不发送 OSC。
- 用户名称/事件标记使用消息样式颜色。
- 在场名单、动画、字号、紧凑模式由消费层配置控制。
- `stats` 是平台级在线信息，不创建消息样式：哔哩哔哩显示在线人数，快手显示观看数。`present` 是合并后的当前人员，按最近出现优先并受 `present_limit` 限制；人员颜色/名称继续使用进场消息样式。
- 两个平台都有 `stats` 时，在场栏显示两枚平台胶囊，人员列表只渲染一份。
- 左侧弹幕流和右侧醒目区在内容超出高度时使用独立滚动区域，默认跟随最新消息；仅向上滚动后暂停跟随。
- 重新连接时使用快照，不依赖旧消息。
- 弹幕层可被任意来源的页面通过 `iframe` 嵌入（响应不设置 `X-Frame-Options`）；控制台页面与接口保持 `SAMEORIGIN`。
- 弹幕层样式在 `web/src/overlay/overlay.css`，全局、未分层；元素类名固定为 `lr-` 前缀，Svelte 不会改写。主题和紧凑模式用 `:where()` 保持单类特异性，便于外部覆写。
- `consumers.web.css_override` 为空时关闭覆写；非空时弹幕层把后端清洗后的内容写入 `<style id="lr-css-override">`，停在 `head` 末尾。后端在加载配置、保存和生成 WebSocket 数据时都会清洗，规则与类名表见 [弹幕层 CSS 覆写](overlay-css.md)。

## 登录

登录入口只在需要账号的“直连直播间”方式下显示（哔哩哔哩、快手），其他连接方式不显示登录状态。状态胶囊显示“未登录”或“已登录”；已登录时右侧按钮变为“重新登录”。登录按钮触发浏览器登录接口。登录窗口每次使用数据目录下的新临时资料目录并禁用扩展；自动寻找顺序为默认浏览器、Chrome、Edge；登录时会检测浏览器的调试接口，无法启用时提示改用 Chrome 或 Edge。界面只提示“请在打开的浏览器中完成登录”，不暴露 CDP、cookie 名称或内部路径。完成后只同步新的登录字段，避免覆盖用户尚未保存的其他修改。

## 浏览器自动化测试

项目安装了 Playwright（`web/package.json`）。首次使用：

```bash
pnpm --dir web exec playwright install chromium
.\scripts\build.ps1
node scripts/e2e.mjs --screenshots
```

测试脚本会自己启动一个使用临时配置和端口的 `dist/live-rechat`，验证用户标签、可读的下拉选项、配置页不包含演示/模拟入口、后端调试事件、透明弹幕层与浏览器控制台错误；退出时清理临时数据。`--headed` 可显示浏览器，`--keep` 保留临时目录，截图写入 `.tmp-e2e/screenshots`。
