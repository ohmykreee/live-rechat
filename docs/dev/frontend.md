# 控制台与弹幕层

[← AGENTS.md](../../AGENTS.md)

前端源码在 `web/src`，构建产物在 `web/dist`，由 `go:embed` 嵌进二进制。接口和 WebSocket 帧见 [`api.md`](api.md)，弹幕层类名与 CSS 覆写见 [`overlay-css.md`](overlay-css.md)。

## 技术栈与目录

- Svelte 5 runes、TypeScript 6、Vite 8、Tailwind CSS 4。
- UI 组件使用 shadcn-svelte 生成并维护的 Button、Card、Checkbox、Dialog、Input、Label、Select、Separator、Switch、Tabs、Textarea、Badge；不要手写另一套按钮或卡片视觉。
- 图标统一使用 `@lucide/svelte`；哔哩哔哩、快手、YouTube、Twitch 品牌标识使用 `simple-icons`。
- 主题以 shadcn 的 Mira / Mist / Emerald 预设为基线，主色为克制的绿色；不加入发光、玻璃拟态或装饰性渐变卡片。

| 路径 | 内容 |
|---|---|
| `web/index.html` | 控制台入口 |
| `web/src/main.ts` | 控制台挂载与主题初始化 |
| `web/overlay.html` | 弹幕层入口 |
| `web/src/overlay/main.ts` | 弹幕层挂载与样式入口 |
| `web/src/App.svelte` | 单页外壳、一级标签、保存与状态轮询、登录入口、提示条与撤销 |
| `web/src/pages/OverviewTab.svelte` | 总览：平台连接、样式数量、消费者开关与赞助名单 |
| `web/src/pages/InputTab.svelte` | 直播平台：连接方式、直播间、登录 |
| `web/src/pages/MiddlewareTab.svelte` | 消息样式列表与消息处理设置 |
| `web/src/pages/ConsumersTab.svelte` | 网页弹幕、VRChat 互动、Webhook 推送 |
| `web/src/pages/SettingsTab.svelte` | 运行、连接、浏览器自动化、诊断（含文件位置与版本检查）；连接设置包含 Windows 临时防火墙入口 |
| `web/src/overlay/Overlay.svelte` | `/overlay` 弹幕层 |
| `web/src/overlay/overlay.css` | 弹幕层全局样式与稳定类名 |
| `web/src/lib/i18n/` | 四种语言的文案字典、`t()` 与当前语言状态 |
| `web/src/lib/project.ts` | 项目地址、许可证地址与赞助名单地址 |
| `web/src/lib/types.ts` | 配置与 API 类型 |
| `web/src/lib/match-rule.ts` | 三处规则共用的匹配字段校验 |
| `web/src/lib/name-sort.ts` | 赞助名单等名称的首字母排序（拉丁字母、拼音、假名混排） |
| `web/src/lib/components/BannerStack.svelte` | 页面级横幅容器：按错误、警告排序，统一图标、正文和下载链接 |
| `web/src/lib/components/LanguageSelect.svelte` | 语言单选胶囊，固定显示各语言自己的名称 |

`web/dist` 是 Vite 构建产物，只提交 `.gitkeep` 作为 `go:embed` 占位；Vite 构建结束时会自动补回。发布前必须构建前端，否则二进制没有可用界面。

`pnpm build` 依次构建两个入口：控制台使用 `vite.config.ts`，输出 `web/dist/index.html`、`web/dist/assets` 和 `web/dist/favicon.svg`；弹幕层使用 `vite.overlay.config.ts`，以 `/overlay/` 为 base 输出 `web/dist/overlay/`。弹幕层页面只加载自己的组件，不会加载配置页代码；它引用的脚本、样式和图标都在 `/overlay/assets` 与 `/overlay/favicon.svg`，WebSocket 使用 `/overlay/ws`。

## 控制台

配置页是单页应用，路径 `/`，通过 `?tab=overview|platforms|styles|output|settings` 深链到一级标签；默认打开“总览”。

五个一级标签面向用户，不暴露架构术语：

1. **总览**：系统总览与赞助名单。系统总览用一行三栏展示平台连接（名称、连接方式、状态，以及最近消息、错误和警告）、六种消息类型各自的样式数量、网页弹幕 / VRChat 互动 / Webhook 推送的开关。平台连接信息只在这里展示，直播平台页不再重复。平台状态和消费者开关使用同一种文字状态胶囊，不带图标。
2. **直播平台**：哔哩哔哩 / 快手 / YouTube / Twitch。每个平台独占一个标签内容，平台名后的圆点显示当前连接状态。
3. **消息样式**：样式列表与“消息处理”设置。设置区分为排序等待与保留条数、以及“清空消息队列”两段；后者右侧的“清空”按钮调用 `POST /api/queue/clear`，立即清空中间层队列、磁盘副本和弹幕层的历史，不需要确认，保留条数和之后收到的消息不受影响。列表每页 20 条，使用列表下方的分页控件翻页。每行带复选框；列表上方搜索和筛选控件下方的“全选”按当前搜索、平台和类型选择全部结果，不受分页限制，选中后同一行显示批量修改名称、修改颜色和删除。批量修改只改名称或颜色，保留消息模板；批量删除需要确认。两者分别调用 `PATCH /api/mappings` 和 `DELETE /api/mappings`，整批成功或失败；成功后清空选择并刷新当前页，失败时保留选择供重试。
4. **显示与互动**：网页弹幕 / VRChat 互动 / Webhook 推送。每个消费层独占一个标签内容，标签名后的圆点显示开关状态。
5. **设置**：运行设置 / 连接设置 / 浏览器自动化 / 系统诊断。系统诊断标签内先显示运行状态，再显示文件位置；进入该标签时自动刷新一次诊断信息和版本检查结果。

总览的六类样式数量取自 `/api/mappings/stats` 的 `kinds`（不含 demo），消息类型使用固定顺序并各带一个图标。总览每次打开时重新读取样式数量。赞助名单由浏览器从 `https://raw.githubusercontent.com/ohmykreee/live-rechat/main/docs/sponsor/sponsor.json` 读取，按 diamond、platinum、gold 三组从上到下显示，组内按名称首字母排序：拉丁字母取首字母，汉字用 `pinyin-pro` 按拼音归组（姓氏优先），日文假名用 `wanakana` 转罗马字，数字、符号和不支持的文种排在 Z 之后；日文汉字没有读音数据，按中文拼音归组。空组不显示，读取失败显示重试提示，三组都为空显示空状态。头像加载失败时显示名称缩写。有 `url` 的赞助者卡片在新标签页打开，卡片悬停时轻微上浮并显示外链图标。文件格式见 [`docs/sponsor/README.md`](../sponsor/README.md)。

页面顶栏包含应用名称、当前在线平台数、“打开弹幕层”、“保存”和未保存标记。配置从 `/api/config` 和 `/api/state` 读取，每 2.5 秒刷新一次状态；`dirty` 通过比较 JSON 快照得出。保存发送整份配置，成功后重新同步并显示需要重启的字段。

状态圆点只读取 `/api/state` 中已经保存并应用的状态，未保存的修改不会改变圆点。

### 版本提示

- 设置 → 系统诊断的第一张卡片显示版本检查结果。纯色圆圈内只有一个图标：绿色对钩表示已是最新版，黄色向上箭头表示有更新，黄色感叹号表示获取失败。文字依次为「已是最新版」「发现更新版本：vx.x.x」「获取失败，请稍后再试」。已是最新版或获取失败时右侧按钮为「刷新」，有更新时为「前往下载」，打开 GitHub 的 `/releases/latest`。
- 检查结果来自 `/api/state` 的 `update`；首次检查完成前显示「正在检查更新…」。卡片上的刷新调用 `POST /api/update/check`，返回后同时更新页面横幅，不必等待下一次状态轮询。
- 进入系统诊断时读取一次 `/api/diagnostics` 并重新检查版本；诊断卡片右上角的刷新只重新读取诊断信息，读取期间按钮禁用，避免重复提交。版本检查失败时弹提示条说明失败原因。
- 页面横幅放在一级标签上方，由 `BannerStack.svelte` 统一渲染，所有一级标签都能看到。调用方只提供 `tone`、图标、标题、正文和可选链接；组件负责图标颜色、边框、正文排版，以及按 `error` 在 `warning` 之前排序，同级别的横幅保持传入顺序。快手直连风控为 `error`，版本更新和重启提示为 `warning`。`risk_control` 目前只对应快手；其他平台以后需要各自的文案 key 和横幅，不能复用 `banner.kuaishouRiskControl*`。

### 提示条与撤销

- 所有提示条固定显示 5 秒，下边缘有一条同步缩短的倒计时条；颜色跟随提示语义：成功为绿色，错误为红色，信息为黄色。不再按提示类型改变显示时长。
- 样式修改、批量修改、删除和导入成功后，提示条右侧显示带图标和「撤销」文字的按钮。只有全局最近一次样式写入的提示条保留该按钮；新的样式写入成功时，旧提示条上的按钮立即移除。点击「撤销」后提示条立即关闭，不等待剩余展示时间，再调用 `POST /api/undo`。
- 三个消费端规则列表的删除和导入使用本地撤销：动作只修改当前页面里尚未保存的配置，不调用后端。每次删除或导入的提示条各自保留撤销动作，因此可以连续撤销多步；撤销后显示「已撤销，保存后生效」，需要点击顶栏保存才写入配置。规则删除逻辑和删除确认弹窗分别在 `rule-undo.ts` 与 `RuleDeleteDialog.svelte` 中共用。
- 样式撤销成功时显示「已撤销」，并通过 `mappingsRevision` 让消息样式列表和总览的样式数量重新读取；撤销失败时显示后端给出的英文原因，数据保持撤销前的状态。
- 所有提示条和撤销文案放在四种语言的 `toast.*` 字典中。样式写入的接口响应携带 `undo: {token, expires_in_ms}`；没有实际写入的空导入为 `null`。本地规则撤销不经过接口。

- 数值字段直接绑定数字 Input；新增组件时不能把数值变成字符串，API 的反序列化会拒绝。
- 其余数值输入用 `min` / `max` 标出允许范围，范围与 `config.Validate` 一致；超出范围保存会被后端拒绝，不会写入配置。
- 整数输入就在各自的输入框上处理：`step=1`，失焦时去掉小数部分。`log_max_mb` 夹回 1–1024、Webhook 超时夹回 100–60000、醒目消息保留条数夹回 1–50。OSC 规则的整数触发值/恢复值在配置里是字符串，同样在失焦时去掉小数；以秒输入的登录等待时间在失焦时按整秒写回毫秒。
- 消息样式编辑弹窗在前端校验名称（必填、不超过 100 字）、消息模板（必填、不超过 500 字）和颜色（`#RRGGBB`）：不合法时输入框标红、显示原因并禁用保存，不必等后端拒绝。
- 主播身份码、转发访问令牌等敏感字段使用密码输入；登录信息由登录流程写入，不在界面回显；证书只显示“已导入”或当前文件名，不回显私钥。证书文件由启动参数或环境变量提供时，显示文件路径并停用页面上传。
- 保存失败的提示必须来自后端可操作的错误信息；前端只补充“保存失败”等上下文。
- 连接设置的“修复连接设置”只在 `/api/state` 的 `server.firewall_fix` 为 true 时显示；表单里的监听地址是回环地址时按钮禁用而不是隐藏。点击后按钮进入等待授权状态；`firewall_local_only`、`loopback_only`、`firewall_cancelled` 和 `firewall_unsupported` 分别提示在本机操作、先改监听地址、重新允许授权或手动放行。成功提示包含实际放行的端口，并说明程序退出或系统重启后失效。

### 规则编辑

VRChat 互动、Webhook 推送和网页醒目区共用 `web/src/lib/match-rule.ts` 的匹配字段校验。三个规则弹窗共用 `RuleDialog.svelte`（启用开关、名称、底部按钮）和 `MatchRuleFields.svelte`（平台、消息类型、样式、内容正则、金额范围），字段顺序和文案只维护一份；共用字段的文案使用 `rule.*` 键，消费层自己的文案才放在对应前缀下。只有 VRChat 规则在匹配字段后加分割线，因为下面还有参数设置；Webhook 同样在分割线之后放推送地址和推送说明，其余消费层没有额外字段。样式下拉统一使用 `MappingSelect.svelte`，搜索只在已加载的样式列表内过滤。删除确认框统一使用 `RuleDeleteDialog.svelte`，删除和撤销的列表操作集中在 `rule-undo.ts`。

三个规则列表都支持拖动排序，顺序即匹配优先级；从上到下匹配，OSC 与 Webhook 命中第一条后停止。每张卡片抓握点下方显示从 1 开始的序号，点击后改为输入框，失焦或回车按输入的位置重排；小数先截断整数部分，小于 1 落到最前，超过列表长度落到最后，无法解析的输入不改变顺序。样式下拉按显示名称选择，同名样式只出现一次，规则会同时命中这些同名样式。旧规则只有 `mapping_id` 时仍按 ID 匹配，不会自动改写为名称。拖动使用 Svelte `animate:flip` 与 `transition:fade`，悬停位置显示虚线占位；拖到列表外释放时按位置落到第一条或最后一条。

规则修改需要先保存，之后才能发送测试；未保存时测试按钮不可用。Webhook 测试是同步请求，远端返回非 2xx 或连接失败会直接显示在页面上。

### 导入与导出

消息样式工具栏最右侧、三个消费端规则标题的“添加规则”左侧各有一个“导入/导出”按钮，四处共用同一个双栏弹窗：左栏导出当前列表，右栏导入文件；把 JSON 拖到弹窗任意位置也会进入导入。

- 导出在浏览器中组装：消息样式按 500 条分页读取全部记录，规则直接取当前配置。文件包含 `format`、`format_version`、`scope`、`version`、`version_display`、`channel`、`commit`、`exported_at` 和 `items`；`scope` 为 `styles`、`rule:highlight`、`rule:osc` 或 `rule:webhook`，文件名包含位置和导出时间。
- 选中文件后先在浏览器检查格式、`format_version`、`scope`、`items` 数组和 16 MB 上限；位置不一致或结构不对时直接拒绝，不进入确认。通过后显示确认弹窗，列出位置、条目数、导出时间和软件版本；版本或更新通道与当前程序不一致时显示警告。
- 样式导入调用 `POST /api/mappings/import`：按 ID 更新，ID 不存在时按来源身份匹配，仍不存在才新建；文件里没有的样式不受影响。规则导入在浏览器中为每条规则生成新的 `rule-` ID，追加到对应列表末尾，只更新当前页面配置；现有规则不改动。规则导入会连同当前尚未保存的配置修改一起保留，点击顶栏保存后才写入配置，确认弹窗会提示这一点。
- 导入成功后，样式列表重新读取当前页；规则导入更新页面状态并保留未保存标记，同时提供本地撤销。

### 登录

登录入口在哔哩哔哩和快手的“直连直播间”方式下显示，状态胶囊显示“未登录”或“已登录”，已登录时右侧按钮变为“重新登录”；YouTube 和 Twitch 不使用浏览器登录，直接填写密钥或访问令牌。快手选择“直播伴侣”时改为显示当前连接状态，右侧的“打开直播伴侣”用于启动已安装的伴侣，已在运行时不会重复启动；转发服务不显示登录或连接状态。未保存修改时“打开直播伴侣”不可用并提示先保存配置，启动参数按已保存的注入开关决定。

登录窗口每次使用数据目录下的新临时资料目录并禁用扩展，不读取日常浏览器的资料。留空浏览器路径时依次尝试默认浏览器、Chrome、Edge；登录时会检测浏览器的调试接口，无法启用时提示改用 Chromium 浏览器。界面只提示“请在打开的浏览器中完成登录”，不暴露调试接口、Cookie 名称或内部路径。完成后只同步对应平台的登录字段，避免覆盖用户尚未保存的其他修改。

### 主题与语言

控制台主题取 `app.theme`，弹幕层主题取 `consumers.web.theme`；`auto` 跟随浏览器 `prefers-color-scheme`，切换立即预览，保存后持久化。

界面语言取 `app.language`，支持 `zh-Hans`、`zh-Hant`、`ja`、`en`，在设置页“应用主题”下方用单选胶囊切换。胶囊固定显示各语言自己的名称，不随界面语言翻译。`locale.svelte.ts` 用 `$state` 保存当前语言，初始值取浏览器语言；控制台读到配置后由 `App.svelte` 覆盖，弹幕层从 `/overlay/ws` 快照或 `config` 帧的 `language` 更新。语言匹配只认明确对应的标签，简体中文、繁体中文、日文之外的系统语言一律使用英文。

所有用户可见文字（包括按钮、标题、提示、空状态、错误辅助文字和无障碍标签）必须放在 `web/src/lib/i18n/messages.<语言>.ts`。四种字典的 key 集合必须完全一致，新增 key 时同步四份；使用稳定的扁平 key（例如 `input.bilibili.roomId`），参数用 `{name}` 占位，统一通过 `t(key, params)` 取用。`index.ts` 只负责组装字典、回退和时长格式化。组件中不得出现中文字符串；`LanguageSelect.svelte` 里的语言名称是唯一例外。后端返回的错误与平台状态是英文，直接展示，不进字典。

消息样式的名称和模板由后端在创建时按当时的界面语言生成。前端不根据当前语言重写已有记录；切换语言后，旧样式保持原语言，只有之后新建的样式使用新语言。

## 弹幕层

`/overlay` 是独立构建入口（`web/overlay.html` + `web/src/overlay/main.ts`），只加载弹幕层组件，通过 `/overlay/ws` 接收快照和增量帧。帧格式见 [`api.md`](api.md#websocket)。显示要求：

- 透明背景；`html` / `body` 不填充画布颜色。
- 消息从下往上排列，最多保留 `max_messages` 条；顶部显示在场名单和平台在线信息。
- 每条消息在名称前显示 24 小时制 `HH:mm` 时间（浏览器本地时区，不含日期），弹幕流使用 `lr-chat-time`，事件卡片和醒目区使用 `lr-message-time`；两个类都可以被自定义 CSS 覆写。
- 开启醒目区时分为左右两栏：左侧保留完整弹幕流，右侧保留最近 `highlight_history` 条命中消息；关闭时保持单列。醒目区只按醒目规则匹配，不受「弹幕流筛选」的开关影响。
- 弹幕层链接可以带 `hide_highlight`、`hide_present` 和 `show_info` 三个查询参数：地址里出现该参数时，分别临时隐藏右侧醒目区、隐藏顶部在场名单、在页面右下角显示软件信息卡片。参数只在弹幕层读取，不写入配置。控制台的“弹幕层链接”下方用三个可多选的胶囊切换这些参数，只影响显示的链接和复制内容，默认都不开启。
- 左侧和右侧各自在内容超出高度时滚动，默认跟随最新消息；只有用户向上滚动后才暂停跟随。
- 用户名称、事件标记和在场人员使用消息样式颜色；在场名单、动画、字号和紧凑模式由网页弹幕配置控制。
- 网页消费层关闭时仍显示关闭提示；连接断开或重连时显示状态胶囊。弹幕层每 20 秒发一次心跳，10 秒内没有收到回复就立即重连，重连后按快照整体刷新。
- 弹幕层可以被任意来源的页面通过 iframe 嵌入（响应不设置 `X-Frame-Options`）；控制台保持 `SAMEORIGIN`。页面 CSP 由 [`api.md`](api.md#静态资源与安全头) 记录。

样式覆写保存在 `consumers.web.css_override`。为空时关闭；有内容时把后端清洗后的文本写入 `<style id="lr-css-override">`，追加到 `document.head` 末尾。弹幕层内置样式在 `web/src/overlay/overlay.css`，是全局、未分层的普通 CSS；元素类名固定为 `lr-` 前缀，Svelte 不会改写。修改类名或元素结构时同步 [`overlay-css.md`](overlay-css.md)。

## 浏览器自动化测试

项目安装了 Playwright（`web/package.json`）。先安装 Chromium 并完成一次构建（Windows 用 `.\scripts\build.ps1`，Linux / macOS 用 `bash scripts/build.sh`），然后运行：

```bash
node scripts/e2e.mjs
```

脚本会自己启动一个使用临时配置和端口的 `dist/live-rechat`，验证一级标签、可读的下拉选项、配置页不包含演示 / 模拟入口、后端调试事件、透明弹幕层与浏览器控制台错误；退出时清理临时数据。`--headed` 显示浏览器，`--keep` 保留临时目录。完整测试说明见 [`build-test.md`](build-test.md#端到端测试)。
