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

## 页面

配置页是单页应用，路径 `/`，通过查询参数 `?tab=platforms|styles|output|settings` 深链到一级标签。

一级标签全部使用用户语言：

1. 直播平台
2. 消息样式
3. 显示与互动
4. 设置

内部小标签：

- 直播平台：哔哩哔哩 / 快手。每个平台独占一个标签内容。
- 显示与互动：网页弹幕 / VRChat 互动。每个消费层独占一个标签内容。

消息样式、设置是单页。不要把 demo 按钮或 `osc-mock` 说明放回配置页。

## 状态与 API

- 配置文件与运行状态分别从 `/api/config`、`/api/state` 读取；保存后重新同步。
- 配置对象在 `$state` 中做深拷贝保存，`dirty` 通过 JSON 快照比较。
- 嵌套数值字段绑定组件 Input；新增组件时不得破坏数值类型（API 的反序列化会拒绝字符串数字）。
- 映射列表默认不显示 demo；后端 `include_demo=true` 只供调试。
- API 用户错误显示后端可操作的中文提示。

## i18n

所有用户可见文字都放在 `web/src/lib/i18n/index.ts`。Svelte 组件中不得出现中文硬编码。

当前只有中文。新增文字应使用稳定的扁平 key，例如 `input.bilibili.roomId`。参数用 `{name}` 占位符，统一通过 `t(key, params)` 取用。

## 弹幕层

`/overlay` 是独立入口，通过 `/ws` 接收：

- 首次：`{type:"snapshot", config, messages, present}`
- 消息：`{type:"message", message}`
- 在场：`{type:"presence", present}`
- 设置变化：`{type:"config", config, reset, present}`

显示要求：

- 透明背景（`html/body` 透明，不填充画布颜色）。
- 消息从下往上排列，最多保留 `max_messages`；顶部显示在场名单。
- 用户名称/事件标记使用消息样式颜色。
- 在场名单、动画、字号、紧凑模式由消费层配置控制。
- 重新连接时使用快照，不依赖旧消息。

## 登录

登录按钮触发浏览器登录接口。界面只提示“请在打开的浏览器中完成登录”，不暴露 CDP、cookie 名称或内部路径。完成后只同步新的登录字段，避免覆盖用户尚未保存的其他修改。

## 浏览器自动化测试

项目安装了 Playwright（`web/package.json`）。首次使用：

```bash
pnpm --dir web exec playwright install chromium
.\scripts\build.ps1
node scripts/e2e.mjs --screenshots
```

测试脚本会自己启动一个使用临时配置和端口的 `dist/live-rechat`，验证用户标签、可读的下拉选项、配置页不包含演示/模拟入口、后端调试事件、透明弹幕层与浏览器控制台错误；退出时清理临时数据。`--headed` 可显示浏览器，`--keep` 保留临时目录，截图写入 `.tmp-e2e/screenshots`。
