# 构建、测试与发布

[← AGENTS.md](../../AGENTS.md)

构建脚本在 `scripts/`，CI 在 `.github/workflows/`。生成物都在本机或 CI 产生，不提交。

## 工具链

| 工具 | 版本 | 用途 |
|---|---|---|
| Go | `go.mod` 中的版本（1.26）或更新 | 编译程序、运行 Go 测试 |
| Node.js | 26.14.0 | 构建前端、运行单元测试与端到端测试 |
| pnpm | 12.31.0 | 安装前端依赖、执行前端脚本 |
| Prettier | 与 `web` 依赖匹配 | 格式化前端源码与测试 |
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
4. 构建 `dist/live-rechat.exe`，复制 `config.example.toml` 为 `dist/config.toml`，复制 `README.md`、`LICENSE` 与 `TRADEMARK.md`。英文用户文档 `docs/README.en.md` 只留在仓库，不复制到发布目录。
5. 重置 `dist/data`，并删除 `dist` 下的旧数据库文件。

### Linux / macOS

```bash
bash scripts/build.sh          # 构建前端 + 本机可执行文件
SKIP_WEB=1 bash scripts/build.sh
```

输出为 `dist/live-rechat`。两个本地脚本都会在每次构建时重置 `dist/config.toml` 和 `dist/data`；不要把需要保留的配置或数据放在 `dist/`。

### 版本

- 当前提交带版本标签（`git describe --tags --exact-match HEAD` 成功）时为正式版，版本号取标签去掉 `v` 前缀。
- 没有标签时为 nightly，版本号取脚本参数（默认 `1.1.1`）。
- `version.Display()` 输出 `v1.1.1` 或 `nightly v1.1.1`；`live-rechat version` 和诊断接口使用它。
- `release.yml` 在 tag 推送和 draft 发布时都会检查所有定义版本的项目文件：`internal/version/version.go`、`web/package.json`、`Dockerfile`、`scripts/build-ci.sh`、`scripts/build.sh`、`scripts/build.ps1`。任何一个与 tag 去掉 `v` 后的值不同就终止；文档中的版本引用不参与检查。

## 发布构建

`scripts/build-ci.sh <windows|linux|macos> <amd64|arm64>` 供 CI 使用，也可在本机交叉构建：

```bash
bash scripts/build-ci.sh linux amd64
```

- 构建前端（`SKIP_WEB=1` 时要求 `web/dist` 已存在）。
- 为 Windows 生成对应架构的图标资源。
- 使用 `CGO_ENABLED=0` 交叉编译，产品为纯 Go，不依赖 cgo。
- 暂存到 `dist/live-rechat-<平台>-<架构>/`：可执行文件、`config.toml`、中文用户文档 `README.md`、`LICENSE`、`TRADEMARK.md`；英文用户文档不打包。
- Windows 打包为 `.zip`，Linux / macOS 打包为 `.tar.gz`。
- 压缩包名在暂存目录名后附加后缀：当前提交带版本标签时为标签本身（如 `-v1.1.1`），否则为 UTC 构建时间（如 `-20251205T234837Z`）。暂存目录名不变。

六个目标（Windows / Linux / macOS × amd64 / arm64）都在 Ubuntu 上构建，macOS 使用 `GOOS=darwin`，不需要 macOS runner。构建脚本只允许清理本次目标对应的暂存目录。

### Docker 镜像

`Dockerfile` 是多阶段构建，只产出 Linux amd64 / arm64：

- `web`：`node:26.14.0-trixie-slim`，用 `npm install -g pnpm@12.31.0` 安装锁定版本，执行 `pnpm install --frozen-lockfile` 与 `pnpm build`。
- `build`：`golang:1.26-trixie`，把 `web/dist` 复制进源码，用 `CGO_ENABLED=0` 交叉编译到 `$TARGETARCH`；版本信息由 `VERSION`、`CHANNEL`、`COMMIT`、`BUILT` 四个 build arg 写入。
- 最终阶段：`gcr.io/distroless/static-debian13:nonroot`，应用文件只有静态二进制、`LICENSE` 与 `TRADEMARK.md`，另加归 UID 65532 所有的 `/config` 与 `/data`。

前两个阶段固定在 `$BUILDPLATFORM`，在构建机架构上编译，amd64 与 arm64 共用同一份工具链，不经过模拟。

```bash
# 本机验证一个架构；--load 不能加载多架构镜像
docker buildx build --platform linux/amd64 \
  --build-arg VERSION=1.1.1 --build-arg CHANNEL=nightly \
  -t live-rechat:local --load .
```

镜像用环境变量适配容器：`LIVE_RECHAT_CONFIG=/config/config.toml`、`LIVE_RECHAT_DATA_DIR=/data`、`LIVE_RECHAT_HOST=0.0.0.0`、`LIVE_RECHAT_LOG=stdout`，并暴露 `8420`。`/config` 与 `/data` 在镜像里已归 UID/GID `65532`；使用绑定目录而不是命名卷时，宿主机目录也要交给这个用户。distroless 没有 shell、包管理器和浏览器，因此容器里不能使用网页登录，快手直播伴侣也不可用。

## 测试

### Go

```powershell
go test ./...
go test -race ./...
go vet ./...
```

测试按包分布：平台协议帧、压缩、WBI 参数、事件解析在平台包；排序、样式在 `internal/pipeline`，在场名单的保留、过期、清除和人数在 `internal/consumer/web`；OSC 编解码与规则、VTS 验证与规则、Webhook 推送、HTTP API、TLS、代理解析、CSS 清洗在各自包中。新增协议支持时优先加入固定的原始样例测试，不要把真实账号信息写进测试。

常规测试和发布构建不要求 cgo；`go test -race ./...` 只在本地检测共享状态并发问题时需要 `CGO_ENABLED=1` 和一个 C 编译器（Windows 可用 MinGW-w64 GCC，Linux 需要 `gcc` 和 libc 头文件），不影响发布物为纯 Go 二进制。

### 哔哩哔哩直连联调探针

`internal/source/bilibili/live_probe_test.go` 带 `bilibili_liveprobe` 构建标签：`go test ./...`、`go vet ./...` 和正式构建都不会编译它，只有显式加标签才可用。它需要一个真实直播间和登录 Cookie，只读消息，不发弹幕也不送礼。

```powershell
$env:BILI_CONFIG = "D:\StreamingTools\ReChat\config.toml"   # 读取 sources.bilibili.room_id 和 cookie
$env:BILI_DURATION = "90s"                                  # 默认 90s
go test -tags bilibili_liveprobe ./internal/source/bilibili -run TestLiveProbeEvents -v
```

- `TestLiveProbeEvents` 走正式输入层（`Source.Run`），打印每条 `domain.Event`，用来确认某个命令是否真的被解析成事件。
- `TestLiveProbeRaw` 把每个 `op=5` 命令帧写成 NDJSON（默认 `.tmp-bili-raw.ndjson`，可用 `BILI_OUT` 指定），每行是 `{"cmd":"...","body":"<base64>"}`；`body` 是原始 JSON 或 protobuf，可以离线解码，适合核对新命令的字段。

`BILI_ROOM` 和 `BILI_COOKIE` 可以直接覆盖配置里的值。Cookie 只从环境变量或配置文件读取，不写进测试文件，也不打印。

### YouTube 直连联调探针

`internal/source/youtube/live_probe_test.go` 带 `youtube_liveprobe` 构建标签，常规测试与正式构建都不会编译它。它走网页方式（`Source.Run`），打印每条 `domain.Event` 及其头像，用来确认真实的聊天渲染器是否被解析。

```powershell
$env:YT_VIDEO = "<正在直播的视频 ID>"
$env:YT_DURATION = "30s"        # 默认 45s
go test -tags youtube_liveprobe ./internal/source/youtube -run TestLiveProbeWeb -v
```

- 只需要视频 ID 或视频地址，不需要 API 密钥或 Cookie；只读取消息，不发送内容。
- 直播必须开启聊天；已结束、聊天关闭或仅会员可读时会返回结束或失败提示。

### AcFun 直连联调探针

`internal/source/acfun/live_probe_test.go` 带 `acfun_liveprobe` 构建标签，常规测试与正式构建都不会编译它。它走正式输入层（`Source.Run`），统计一段时间内实际收到的事件家族，并列出没有出现的事件类型，用来确认某个信号是否真的能解析成事件。

```powershell
$env:ACFUN_ROOM = "40740702"      # 留空时自动选择当前在线人数最多的直播间
$env:ACFUN_PROBE_MINUTES = "30"   # 默认 30 分钟；出现全部事件类型时提前结束
$env:ACFUN_PROBE_METHOD = "anonymous"
go test -tags acfun_liveprobe ./internal/source/acfun -run TestLiveProbe -v -timeout 40m
```

- 需要网络和正在开播的房间；匿名方式不需要账号，`login` 方式从 `ACFUN_COOKIE` 读取 Cookie。
- 日志级别固定为 debug，每个收到的信号都会写一行 `acfun signal`；据此可以区分“平台没推”和“解析没认出来”。
- 只读取消息，不发弹幕也不送礼。

### 前端

```powershell
pnpm --dir web test
pnpm --dir web check
pnpm --dir web format:check
pnpm --dir web build
```

`test` 用 Vitest 在 Node 环境运行 `web/src/**/*.test.ts` 中的前端单元测试；`check` 运行 `svelte-check`；`format:check` 用 Prettier 和 `prettier-plugin-svelte` 检查格式（使用默认选项，`pnpm --dir web format` 写入）；`build` 依次构建控制台和弹幕层，输出到 `web/dist` 与 `web/dist/overlay`。Go 构建会嵌入该目录；未构建前端时，`web/dist/.gitkeep` 让 `go:embed` 仍能编译，但程序没有可用界面。

### 端到端测试

端到端测试由 Vitest 运行、Playwright 驱动 Chromium。首次先安装 Chromium，并完成一次构建：

```powershell
pnpm --dir web exec playwright install chromium
.\scripts\build.ps1
pnpm --dir web test:e2e
```

`web/tests/e2e/` 按主题分文件存放测试，共用 `harness.ts` 启动 `dist/live-rechat` 的临时实例，使用临时配置、数据目录和端口。测试文件和对应的界面范围：

- `overview.test.ts`：五个一级标签、总览、六类样式数量、系统状态、赞助等级与排序、空等级隐藏、支持链接（爱发电、Ko-fi、Patreon）合并、顺序与隐藏、爱心悬停彩带重力与移出延续、彩带不改变页面布局、平台页和消息样式筛选；
- `rules.test.ts`：VRChat 互动与 Webhook 规则弹窗的校验、样式搜索、规则复制与提示条层级；
- `vts-panel.test.ts`：VTS 连接区布局、规则校验、自定义参数的添加、删除与本地撤销；
- `vts-refresh.test.ts`：VTS 打开规则编辑器时的刷新、手动刷新与编辑器刷新并存、验证期间保留未保存草稿；
- `overlay.test.ts`：透明弹幕层、同源资源与 WebSocket、CSS 覆写、醒目区、链接参数、清空队列；
- `web-consumer.test.ts`：网页弹幕链接参数胶囊与自定义 CSS 校验；
- `settings.test.ts`：设置分栏与界面语言即时切换；
- `dglab.test.ts`：郊狼控制状态栏的已触发与已跳过计数（使用模拟状态）。

这些测试还会检查：

- 配置页不出现演示数据、模拟接收器或架构术语；
- 后端演示事件能进入弹幕层，透明背景、CSS 覆写、醒目区和滚动区域正常；弹幕层的同源请求与连接都在 `/overlay/` 下；
- 浏览器控制台没有错误；
- 退出时清理临时目录。

环境变量 `E2E_HEADED=1` 显示浏览器，`E2E_KEEP=1` 保留临时目录，`E2E_SCREENSHOTS=1` 把截图写入 `.tmp-e2e/screenshots/`。

### 图标

```powershell
node scripts/make-icon.mjs
```

从 `assets/icon.svg` 生成 `assets/icon.png`、`assets/app.ico`、VTube Studio 授权弹窗使用的 128×128 `assets/vts-plugin-icon.png` 和 README 顶部的 `assets/icon-readme.webp`。`icon-readme.webp` 是白底圆角、圆角外透明的展示图；`assets/icon.png` 被 `.gitignore` 排除，只作为预览；应用图标源文件是 SVG，Windows 构建使用 ICO。

## CI

`.github/workflows/checks.yml` 是可复用的检查门禁：

- Ubuntu，Go 版本取自 `go.mod`，Node.js `26.14.0`，pnpm `12.31.0`；
- `pnpm install --frozen-lockfile`、`pnpm check`、`pnpm format:check`、`pnpm test`、`pnpm build`；
- `go vet ./...`、`go test -covermode=atomic -coverprofile=coverage.out ./...`；
- 安装 `gcc` 与 `libc6-dev` 后运行 `go test -race -count=1 ./...`；常规测试失败时仍会执行竞态检查；
- 把 `coverage.out` 以 `golang` 格式上传到 Coveralls。

覆盖率用 `coverallsapp/github-action` 上传，仓库在 coveralls.io 首次收到报告时自动创建；鉴权用 `github.token`（workflow 自动注入，可复用时也是调用方的 token），不需要额外 secret。这份报告只用于趋势，`fail-on-error: false`，Coveralls 不可用时门禁仍只看测试结果。前端单元测试不收集也不上传覆盖率，Coveralls 只接收 Go 的 `coverage.out`。标签推送跳过上传：同一次提交在进入 `main` 时已经报过，否则会多出一个以标签命名的分支。

`build.yml` 在推送到 `main` 或手动运行时执行 `checks`，再为六个目标各构建一个压缩包并上传 artifact。两个工作流都使用 `fetch-depth: 0`，否则标签信息缺失，正式版会被误判为 nightly。

`release.yml` 在推送 `v*.*.*` 标签时运行：先由 `version` 任务检查 tag 与所有项目版本定义一致，再执行 `checks`，之后由 `portable` 矩阵构建并 attest 每个压缩包，最后由 `draft` 任务创建 **draft release**，附上六个压缩包和包含各包 attestation 链接的正文。正文预留 changelog 占位、到上一个标签的 Full Changelog 链接；在 GitHub 上手动发布 draft 时再由 Release Immutability 锁定该版本。`portable` 任务需要 `id-token: write` 与 `attestations: write`，attestation 保存在 GitHub 的 attestation 存储中，可用 `gh attestation verify <压缩包> --repo ohmykreee/live-rechat` 校验。

draft 的作者是仓库自己的 GitHub App `kre3-helper`（Client ID `Iv23liktMcC3OKJP80EW`，这个值是公开的，直接写在 workflow 里），不是 `github-actions[bot]`。`draft` 任务先由 `actions/create-github-app-token` 以 Client ID 换一个限定本仓库、`contents: write` 的 installation token，再交给 `softprops/action-gh-release`，任务结束即吊销；因此该任务自身只需要 `contents: read`。私有 key 只存在于仓库 secret `RELEASE_APP_PRIVATE_KEY`，App 需要 Repository permissions → Contents: Read and write，并安装在本仓库。attestation 仍由 workflow 的 OIDC 身份签发，不随 App 改变，App 只影响 release 的作者。

`release.yml` 还监听 `release: published`：`version` 任务先再次校验同一 tag，`image` 任务随后才构建 `linux/amd64` 与 `linux/arm64` 镜像并推到 `ghcr.io/<仓库>`，标签为 release 的版本标签和 `latest`（两个标签指向同一个 manifest list）。这样 `latest` 不会在 draft 阶段提前移动。推送使用 `GITHUB_TOKEN`，任务权限为 `packages: write`。首次推送创建的容器包默认私有；要让匿名用户拉取，需要在包的设置里改为 public。

## 生成物

| 产物 | 来源 |
|---|---|
| `dist/live-rechat[.exe]` | 本地构建 |
| `dist/live-rechat-<平台>-<架构>/` 与 `dist/live-rechat-<平台>-<架构>-<标签或时间戳>.zip` / `.tar.gz` | `scripts/build-ci.sh` |
| `ghcr.io/ohmykreee/live-rechat:<版本标签>`、`:latest` | `release.yml` 的 `image` 任务 |
| `rsrc_windows_<架构>.syso` | Windows 构建时的图标资源 |
| `web/dist/` | `pnpm --dir web build` |

上述内容以及 `web/node_modules/`、`.tmp-*`、数据库和日志都不提交。`web/dist` 只提交 `.gitkeep`。

## 提交前

```powershell
go test ./...
go vet ./...
pnpm --dir web test
pnpm --dir web check
pnpm --dir web format:check
pnpm --dir web build
```

改前端后再跑一次端到端测试；改 Windows 图标或构建脚本时至少完成一次完整构建。提交里不要带 `dist/`、`web/dist/`、`*.syso`、数据库或本地配置。
