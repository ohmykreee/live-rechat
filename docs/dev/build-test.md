# 构建、测试与发布

[← AGENTS.md](../../AGENTS.md)

构建脚本在 `scripts/`，CI 在 `.github/workflows/`。生成物都在本机或 CI 产生，不提交。

## 工具链

| 工具 | 版本 | 用途 |
|---|---|---|
| Go | `go.mod` 中的版本（1.26）或更新 | 编译程序、运行 Go 测试 |
| Node.js | 26.14.0 | 构建前端、运行端到端测试 |
| pnpm | 12.8.1 | 安装前端依赖、执行前端脚本 |
| Playwright Chromium | 与 `web` 依赖匹配 | 端到端测试、生成应用图标 |

`web/package.json` 的 `engines` 固定 Node.js 与 pnpm 版本；`web/pnpm-workspace.yaml` 还设置了 `engineStrict` 和 `minimumReleaseAge`。版本不匹配时应升级工具，不要放宽这些策略。

## 本地构建

### Windows

```powershell
.\scripts\build.ps1                 # 构建前端 + Windows 可执行文件
.\scripts\build.ps1 -SkipWeb        # 复用已有的 web/dist
.\scripts\build.ps1 -Version 0.2.0  # 指定 nightly 版本号
```

脚本会：

1. 用 `go tool rsrc` 从 `assets/app.ico` 生成 `rsrc_windows_amd64.syso` 和 `rsrc_windows_arm64.syso`。
2. 在 `web/` 中执行 `pnpm install --frozen-lockfile` 和 `pnpm build`（除非 `-SkipWeb`）。
3. 读取当前提交与版本标签，生成 `internal/version` 的链接参数。
4. 构建 `dist/live-rechat.exe`，复制 `config.example.toml` 为 `dist/config.toml`，复制 `README.md` 与 `LICENSE`。
5. 重置 `dist/data`，并删除 `dist` 下的旧数据库文件。

### Linux / macOS

```bash
bash scripts/build.sh          # 构建前端 + 本机可执行文件
SKIP_WEB=1 bash scripts/build.sh
```

输出为 `dist/live-rechat`。两个本地脚本都会在每次构建时重置 `dist/config.toml` 和 `dist/data`；不要把需要保留的配置或数据放在 `dist/`。

### 版本

- 当前提交带版本标签（`git describe --tags --exact-match HEAD` 成功）时为正式版，版本号取标签去掉 `v` 前缀。
- 没有标签时为 nightly，版本号取脚本参数（默认 `0.1.0`）。
- `version.Display()` 输出 `v0.1.0` 或 `nightly v0.1.0`；`live-rechat version` 和诊断接口使用它。

## 发布构建

`scripts/build-ci.sh <windows|linux|macos> <amd64|arm64>` 供 CI 使用，也可在本机交叉构建：

```bash
bash scripts/build-ci.sh linux amd64
```

- 构建前端（`SKIP_WEB=1` 时要求 `web/dist` 已存在）。
- 为 Windows 生成对应架构的图标资源。
- 使用 `CGO_ENABLED=0` 交叉编译，产品为纯 Go，不依赖 cgo。
- 暂存到 `dist/live-rechat-<平台>-<架构>/`：可执行文件、`config.toml`、`README.md`、`LICENSE`。
- Windows 打包为 `.zip`，Linux / macOS 打包为 `.tar.gz`。
- 压缩包名在暂存目录名后附加后缀：当前提交带版本标签时为标签本身（如 `-v1.0.0`），否则为 UTC 构建时间（如 `-20251205T234837Z`）。暂存目录名不变。

六个目标（Windows / Linux / macOS × amd64 / arm64）都在 Ubuntu 上构建，macOS 使用 `GOOS=darwin`，不需要 macOS runner。构建脚本只允许清理本次目标对应的暂存目录。

## 测试

### Go

```powershell
go test ./...
go vet ./...
```

测试按包分布：平台协议帧、压缩、WBI 参数、事件解析在平台包；排序、样式、在场在 `internal/pipeline` 和 `internal/consumer/web`；OSC 编解码与规则、Webhook 推送、HTTP API、TLS、代理解析、CSS 清洗在各自包中。新增协议支持时优先加入固定的原始样例测试，不要把真实账号信息写进测试。

### 前端

```powershell
pnpm --dir web check
pnpm --dir web build
```

`check` 运行 `svelte-check`，`build` 运行 Vite 并输出到 `web/dist`。Go 构建会嵌入该目录；未构建前端时，`web/dist/.gitkeep` 让 `go:embed` 仍能编译，但程序没有可用界面。

### 端到端测试

首次先安装 Chromium，并完成一次构建：

```powershell
pnpm --dir web exec playwright install chromium
.\scripts\build.ps1
node scripts/e2e.mjs
```

脚本会启动 `dist/live-rechat` 的临时实例，使用临时配置、数据目录和端口，检查：

- 四个一级标签可用，筛选项有可读名称；
- 配置页不出现演示数据、模拟接收器或架构术语；
- 后端演示事件能进入弹幕层，透明背景、CSS 覆写、醒目区和滚动区域正常；
- 浏览器控制台没有错误；
- 退出时清理临时目录。

`--headed` 显示浏览器，`--keep` 保留临时目录。

### 图标

```powershell
node scripts/make-icon.mjs
```

从 `assets/icon.svg` 生成 `assets/icon.png`、`assets/app.ico` 和 README 顶部的 `assets/icon-readme.webp`。`icon-readme.webp` 是白底圆角、圆角外透明的展示图；`assets/icon.png` 被 `.gitignore` 排除，只作为预览；应用图标源文件是 SVG，Windows 构建使用 ICO。

## CI

`.github/workflows/checks.yml` 是可复用的检查门禁：

- Ubuntu，Go 版本取自 `go.mod`，Node.js `26.14.0`，pnpm `12.8.1`；
- `pnpm install --frozen-lockfile`、`pnpm check`、`pnpm build`；
- `go vet ./...`、`go test ./...`。

`build.yml` 在推送到 `main` 或手动运行时执行 `checks`，再为六个目标各构建一个压缩包并上传 artifact。`release.yml` 在创建 release 或手动运行时执行相同的门禁和构建，并在 release 事件中把六个压缩包附加到该 release。两个工作流都使用 `fetch-depth: 0`，否则标签信息缺失，正式版会被误判为 nightly。

## 生成物

| 产物 | 来源 |
|---|---|
| `dist/live-rechat[.exe]` | 本地构建 |
| `dist/live-rechat-<平台>-<架构>/` 与 `dist/live-rechat-<平台>-<架构>-<标签或时间戳>.zip` / `.tar.gz` | `scripts/build-ci.sh` |
| `rsrc_windows_<架构>.syso` | Windows 构建时的图标资源 |
| `web/dist/` | `pnpm --dir web build` |

上述内容以及 `web/node_modules/`、`.tmp-*`、数据库和日志都不提交。`web/dist` 只提交 `.gitkeep`。

## 提交前

```powershell
go test ./...
go vet ./...
pnpm --dir web check
pnpm --dir web build
```

改前端后再跑一次端到端测试；改 Windows 图标或构建脚本时至少完成一次完整构建。提交里不要带 `dist/`、`web/dist/`、`*.syso`、数据库或本地配置。
