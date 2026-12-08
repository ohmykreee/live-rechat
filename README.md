<p align="center">
  <img src="https://raw.githubusercontent.com/ohmykreee/live-rechat/main/assets/icon-readme.webp" alt="ReChat" width="112" height="112">
</p>

<h1 align="center">live-rechat</h1>

<div align="center">
  <p><strong>直播互动汇总与重分发</strong></p>
  <p><em>ReChat · local live interaction aggregation for bilibili, Kuaishou, YouTube and Twitch</em></p>

  <p>
    <a href="https://github.com/ohmykreee/live-rechat/actions/workflows/build.yml"><img src="https://github.com/ohmykreee/live-rechat/actions/workflows/build.yml/badge.svg" alt="Build"></a>
    <a href="https://github.com/ohmykreee/live-rechat/releases"><img src="https://img.shields.io/github/v/release/ohmykreee/live-rechat?style=flat&color=34D399" alt="Release"></a>
    <img src="https://img.shields.io/badge/Go-1.26%2B-00ADD8?style=flat&logo=go&logoColor=white" alt="Go 1.26+">
    <img src="https://img.shields.io/badge/platform-Windows%20%7C%20Linux%20%7C%20macOS-34D399?style=flat" alt="Windows / Linux / macOS">
    <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-blue.svg?style=flat" alt="MIT 许可证"></a>
  </p>

  <p>
    <a href="https://github.com/ohmykreee/live-rechat/blob/main/docs/README.en.md">English</a>
  </p>
</div>

---

ReChat 用于**多平台直播互动的汇总与重分发**：把哔哩哔哩、快手、YouTube 和 Twitch 的消息收在一起，再送到 OBS、VRChat 或你的服务。

程序在本机运行，设置也保存在本机。双击启动后，按窗口里的地址打开控制台即可使用。

## 主要功能：多平台汇总与重分发

ReChat 先接收不同平台的直播互动，统一消息样式和匹配规则，再把同一条消息送到需要的地方。

| 多平台汇总 | 统一处理 | 重分发 |
|---|---|---|
| 哔哩哔哩、快手、YouTube、Twitch | 消息类型、名称、颜色、模板与规则 | 网页弹幕、VRChat、Webhook |

可汇总弹幕、礼物、点赞、会员、进场和在场信息，实际内容取决于平台与连接方式。三种重分发方式互不影响，可以同时开启。

### 统一消息样式与规则

- 弹幕、付费置顶、礼物打赏、轻量互动、会员与身份、进场与在场都有独立样式。名称可以重复；规则按名称匹配时，同名样式会一起命中。
- 样式列表可以逐条勾选，也可以一键全选当前搜索和筛选结果；选中后可批量修改名称、颜色或删除，删除前会再次确认。
- 消息样式和三处规则都可以单独导出为 JSON，也能导入同一位置导出的文件；导入不会删除现有条目，样式按编号更新或新增，规则先加入当前页面、保存后生效。文件版本或更新通道与当前程序不一致时会先提示。
- 程序会按需获取礼物列表，自动补全名称和颜色。同名但编号不同的礼物分别保留；限时礼物下架后，也不会删除样式或更换编号。
- 修改只影响之后收到的消息。历史消息在重启后清空，样式会保留。

三种输出的规则共用金额判断：哔哩哔哩金瓜子和快手快币会折算为元，付费置顶按原价，YouTube Super Chat 使用平台返回的货币数值；Twitch Bits 不折算金额。填 0 表示不限。

### 三种重分发方式

**网页弹幕：放进 OBS 或网页**

- 透明背景，消息从下往上排列，顶部显示在场观众和平台在线信息。把弹幕层地址用于 OBS 浏览器源，或嵌入网页 iframe。
- 弹幕层的页面、脚本和连接地址都在 `/overlay/` 下；用反向代理按路径分配权限时，放行这个路径即可。
- 可调整主题、消息上限、文字大小、在场名单、动画和紧凑排版；内容超出高度后，默认跟随最新消息。
- 连接断开或长时间没有响应时自动重连，重连后按当前设置和最新消息重新显示。
- 左侧弹幕流可按平台和类型筛选；右侧醒目区可留下匹配规则的最近消息，不受左侧筛选影响。
- 可用自定义 CSS 调整外观，只影响弹幕层；类名以 `lr-` 开头。编写方式见 [弹幕层 CSS 覆写](https://github.com/ohmykreee/live-rechat/blob/main/docs/dev/overlay-css.md)。

**VRChat 互动：让直播消息触发角色参数**

- 按平台、消息类型、样式、金额和弹幕内容正则筛选消息。
- 触发值支持开关、整数和小数，可设置多少毫秒后恢复。规则可拖动排序，也可点序号调整位置；命中第一条后停止。
- 保存后可发送测试，确认 VRChat 能收到；

**Webhook：把消息推送到你的服务**

- 消息匹配后，把完整消息以 JSON POST 到指定地址；接收端返回 2xx 即算送达。
- 可设置请求超时。失败不会自动重试，待推送过多时会跳过新消息；页面会显示失败、排队和跳过数量。
- 保存后可发送带 `test: true` 的测试数据。接收格式与接入示例见 [Webhook 推送](https://github.com/ohmykreee/live-rechat/blob/main/docs/dev/webhook.md)。

## 下载与启动

1. 从 [GitHub Releases](https://github.com/ohmykreee/live-rechat/releases) 下载并解压对应系统的包：Windows 用 `.zip`，Linux 和 macOS 用 `.tar.gz`。`amd64` 适用于 Intel 或 AMD 处理器，`arm64` 适用于 ARM 处理器。
2. 运行 `live-rechat`（Windows 为 `live-rechat.exe`）。窗口会显示控制台地址，默认是 `http://127.0.0.1:8420`；加 `--open` 启动会自动打开浏览器。
3. 在“直播平台”开启需要的平台，填好连接信息，点右上角“保存”。
4. 点“打开弹幕层”，把地址用于 OBS 浏览器源，或直接在浏览器打开。

预编译版本不用安装 Go、Node.js 或其他运行时。请把程序放在有写入权限的目录，否则无法保存配置和数据库。

启动失败时，窗口会停留在错误信息上，按回车退出（仅终端运行）。如果窗口一闪而过，请改从终端启动，看清完整错误。

### 从源码构建

需要 Go 1.26 及以上、Node.js 26.14.0 和 pnpm 12.8.1。

```powershell
.\scripts\build.ps1
```

Linux / macOS 运行 `bash scripts/build.sh`。结果在 `dist/`；每次构建都会重置 `dist/config.toml` 和 `dist/data`。提交带版本标签时构建正式版，版本号取标签（如 `v1.0.2`）；没有标签时构建 nightly，显示为 `nightly v1.0.2`。详见 [构建、测试与发布](https://github.com/ohmykreee/live-rechat/blob/main/docs/dev/build-test.md)。

### 用 Docker 运行

发布版本也会推送到 GitHub Container Registry，提供 `linux/amd64` 和 `linux/arm64` 镜像：

```bash
docker run -d --name live-rechat \
  -p 127.0.0.1:8420:8420 \
  -v live-rechat-config:/config \
  -v live-rechat-data:/data \
  ghcr.io/ohmykreee/live-rechat:latest
```

打开 `http://127.0.0.1:8420`。把 `latest` 换成版本标签（如 `v1.0.2`）可以固定版本。

镜像以非 root 用户运行，配置保存在 `/config`，数据库保存在 `/data`；两个卷都要挂载，只挂 `/data` 时配置会在容器重建后丢失。升级时先 `docker rm -f live-rechat`，再拉取新镜像并用同一条命令重新启动，两个卷会保留配置和数据库。镜像默认监听 `0.0.0.0`、日志输出到标准输出，可用环境变量或追加参数覆盖，例如 `-e LIVE_RECHAT_PORT=9000`。第一次启动会在 `/config` 卷里生成默认配置（v1.0.2 及以前版本把 `config.toml` 放在 `/data`，升级时先把该文件移到 `/config` 卷，否则会生成新的默认配置）。

要让局域网设备访问，把端口映射改成 `-p 8420:8420`，并确认所在网络可信；控制台和弹幕层没有登录保护。容器内没有浏览器，页面上的“登录”不可用；需要登录的平台请改用官方身份码、转发服务等不需要浏览器的连接方式。快手直播伴侣仅支持 Windows，容器中不可用。OSC 和 Webhook 要访问宿主机上的程序时，把目标地址改成 `host.docker.internal`；Linux 上启动容器时再加 `--add-host=host.docker.internal:host-gateway`。

## 连接平台

每个平台只选一种连接方式，不用时可关闭。平台名后的圆点显示已保存并应用的状态：绿色已连接，红色已开启但未连接，灰色未开启。

### 哔哩哔哩

- **直连直播间**：填直播间号或链接，可接收弹幕、付费置顶、礼物、互动和进场消息，并显示在场与在线信息。
- **官方身份码**：填主播身份码，通过官方开放平台连接。可接收弹幕、付费置顶、礼物、互动和进场消息，但没有在线人数。身份码会发给你填写的签名服务，请只用可信地址。
- 需要登录时，在“直连直播间”下方点“登录”，在打开的专用窗口里完成登录。完成后按钮会变成“重新登录”。

### 快手

- **直播伴侣**：点“打开直播伴侣”，登录并进入直播页面，保持窗口打开。可读取弹幕、礼物、点赞、关注和进场消息，只包含连接后新增的互动。默认读取伴侣中显示的消息；开启“使用注入方式”后，要完全退出并重开伴侣。礼物名称和价格会尽量自动补全。仅支持 Windows；路径留空会自动查找，也可填写 `kwailive.exe` 的完整路径。
- **转发服务**：接收其他弹幕工具转来的消息，填写 `ws://` 或 `wss://` 地址；需要验证时再填访问令牌。支持 BarrageGrab 兼容格式，可用内容取决于转发程序。
- **直连直播间**：填直播间链接、分享短链或快手号，可接收弹幕、礼物、点赞和分享，并显示在场与观看信息。常用连接不可用时，会自动尝试备用方式。
- 直连遇到访问限制时，可以重新登录或切换网络；如果提示平台风控，也可改用直播伴侣或转发服务。

### YouTube

两种方式都可显示弹幕、Super Chat、Super Sticker、会员和会员里程碑；官方方式还能显示观看人数。

- **官方方式**：填视频地址和 API 密钥，密钥在 Google Cloud 中为 YouTube Data API v3 创建。也可填频道地址或 `@名称`，让程序查找正在直播的视频；频道查找会消耗更多每日搜索额度。读取越频繁，额度消耗越快，可在“读取间隔”中调整。
- **网页方式**：填当前直播的视频地址，不用 API 密钥，也不占调用额度。YouTube 网页调整后，这种方式可能失效。
- Google 不提供剩余额度查询。额度用完后，要等太平洋时间零点重置或提高额度。

### Twitch

- **EventSub**：填频道、应用 Client ID 和用户访问令牌。可接收弹幕、公告、订阅、赠送订阅、Bits、关注、突袭和频道点数兑换。令牌需要 `user:read:chat` 权限，其他事件还需对应权限，缺少时会在连接状态中提示。
- **IRC**：填频道和用户访问令牌，至少需要 `chat:read` 权限。可接收弹幕、公告、订阅、赠送订阅、突袭和 Bits，没有关注、频道点数和在线人数。
- 填写 Client Secret 和刷新令牌后，访问令牌过期可自动续期；令牌只保存在本机配置中。

平台没有提供的消息不会强行补齐。各方式的限制见下文。

## 配置与文件

| 文件 | 默认位置 |
|---|---|
| 配置 | 程序目录下 `config.toml` |
| 数据 | 程序目录下 `data/` |
| 数据库 | 数据目录下 `live-rechat.db` |
| 日志 | 程序目录下 `logs/` |

程序先找同目录的 `config.toml`，没有则找当前目录；两者都没有，就在程序旁创建。实际路径以设置页为准。

配置项拼错或带有旧版本遗留字段时，程序会列出键名并退出。删除或改正后重新启动即可。

监听地址、端口、HTTPS、证书、可信反向代理和日志输出方式需要重启；其余设置保存后立即应用。需要重启的项目会标有“重启生效”。

### 常用设置

- 主题可选自动、浅色或深色；自动会跟随浏览器。
- 界面语言可选简体中文、繁体中文、日文或英文，在“设置 → 运行设置”的主题下方切换。配置文件已写入语言时直接使用；首次启动未写入时按系统语言选择，没有对应语言时使用英文；改变后界面立即切换，启动 banner 和 `--help` 在下次启动时使用新语言。
- 消息样式保留创建时的语言：切换语言只影响之后新建的样式，已有样式的名称和模板不会改写。
- 礼物列表在启动和开启平台时按需更新，目录超过 24 小时会重新获取；手动刷新会重连已开启且支持礼物目录的平台。
- 日志级别保存后立即生效；输出方式、日志文件夹和大小上限需要重启。
- 在“浏览器自动化”里可指定登录程序和等待时间；路径留空时，会依次尝试默认浏览器、Chrome、Edge。
- “系统诊断”页可查看运行状态、实际路径和排障信息。

### 让局域网设备访问

在“设置 → 连接设置”把监听地址改为 `0.0.0.0`，保存并重启。窗口会列出可访问的局域网地址。

非回环监听没有登录保护：同一网络里的任何人都能打开控制台、弹幕层和配置接口。请只在可信网络中开启，不用时改回 `127.0.0.1`。

Windows 首次弹出防火墙询问时，要允许程序接收连接。若误选拒绝，或换过端口后其他设备仍然连不上，在“设置 → 连接设置”点“修复连接设置”：它会请求管理员授权，临时放行当前端口，程序退出或系统重启后自动失效。这个按钮只在 Windows 上提供，其他系统或只监听本机时请在系统防火墙中手动放行。

### 启用 HTTPS

有两种方式：

- 在“设置 → 连接设置”导入 PEM 格式、未加密的证书和私钥，开启 HTTPS，保存并重启。证书内容会保存在本机 `config.toml`，不用另外放置证书文件。
- 已有证书文件时，用 `--https --tls-cert <证书> --tls-key <私钥>` 启动；也可设置 `LIVE_RECHAT_HTTPS=true`、`LIVE_RECHAT_TLS_CERT` 和 `LIVE_RECHAT_TLS_KEY`。程序直接读取文件，不把证书内容写进配置。

开启后，控制台和弹幕层都改用 `https://` 地址，OBS 或 iframe 也要同步更换。自签名证书需由浏览器或 OBS 单独信任，否则会提示连接不安全。

## 启动参数

| 参数 | 用途 |
|---|---|
| `--config <路径>` | 指定配置文件 |
| `--data-dir <目录>` | 指定数据目录 |
| `--db <路径>` | 指定数据库文件 |
| `--host <地址>` | 网页监听地址 |
| `--port <端口>` | 网页端口 |
| `--https` | 启用 HTTPS |
| `--tls-cert <路径>` | HTTPS 证书文件（PEM） |
| `--tls-key <路径>` | HTTPS 私钥文件（PEM） |
| `--loglevel <级别>` | 日志级别：`debug`、`info`、`warn`、`error` |
| `--debug` | 输出调试日志，等同 `--loglevel debug` |
| `--open` | 启动后打开控制台；默认不打开 |
| `--log <stdout\|目录>` | 只输出到控制台，或写入指定文件夹 |
| `--log-max-mb <MB>` | 日志文件总大小上限 |
| `--browser <路径>` | 登录用浏览器 |
| `--version` | 显示版本 |
| `version` | 显示版本 |

环境变量：

| 环境变量 | 用途 |
|---|---|
| `LIVE_RECHAT_CONFIG` | 配置文件 |
| `LIVE_RECHAT_DATA_DIR` | 数据目录 |
| `LIVE_RECHAT_DB_PATH` | 数据库文件 |
| `LIVE_RECHAT_HOST` | 网页监听地址 |
| `LIVE_RECHAT_PORT` | 网页端口 |
| `LIVE_RECHAT_HTTPS` | `true` 时启用 HTTPS |
| `LIVE_RECHAT_TLS_CERT` | HTTPS 证书文件 |
| `LIVE_RECHAT_TLS_KEY` | HTTPS 私钥文件 |
| `LIVE_RECHAT_LOGLEVEL` | 日志级别 |
| `LIVE_RECHAT_DEBUG` | `true` 时输出调试日志 |
| `LIVE_RECHAT_LOG` | `stdout` 或日志文件夹 |
| `LIVE_RECHAT_LOG_MAX_MB` | 日志总大小上限（MB） |
| `LIVE_RECHAT_BROWSER` | 登录用浏览器路径 |

同时设置时，命令行参数优先于环境变量，环境变量优先于配置文件。

## 日志

默认把每次启动的日志写入 `logs/`，同时显示在控制台。文件名包含启动时间，后缀为 `.log`；总大小超过上限后，会删除最早的日志。日志、错误提示和连接状态使用英文；启动 banner 和 `--help` 跟随界面语言。

```powershell
# 只输出到控制台，不生成日志文件
live-rechat --log stdout

# 写到指定文件夹，并把总大小限制为 50 MB
live-rechat --log D:\ReChat\logs --log-max-mb 50
```

访问日志会记录请求方法、路径、状态、耗时、直接连接地址和访客地址。只有直接连接地址属于可信反向代理时，才会从转发头读取访客地址；它只用于日志，不影响访问权限。

## 连接与隐私

- 默认只监听本机，不要求登录。改为 `0.0.0.0` 后，局域网设备也能打开控制台和弹幕层，同样不会要求登录。
- 登录信息、HTTPS 证书与私钥、Webhook 地址（可能带令牌）保存在本机配置中；由启动参数或环境变量指定的证书文件不会复制进配置。请不要在多人共用或不可信的电脑上使用，并保管好配置和证书文件。
- 登录使用独立临时窗口，不读取日常浏览器的资料和扩展。路径留空时依次尝试默认浏览器、Chrome、Edge；Firefox 及其衍生浏览器无法自动读取登录信息。
- 可信反向代理只影响日志里的访客地址，不限制连接，也不提供访问控制。
- 程序不收集遥测。连接平台和获取礼物列表会访问对应平台；检查新版本会访问 GitHub Releases；官方身份码会发给你填写的签名服务；Webhook 只把匹配消息发到规则地址。

## 已知限制

- 快手直连可能因平台风控或网页调整暂时不可用。可以重新登录、切换网络，或改用直播伴侣、转发服务。
- 快手直播伴侣只读取连接后新增的互动；伴侣未打开、未登录或数据不可读时不会有消息。注入方式依赖伴侣版本，也可能被平台检测；更新后连不上时，可关闭注入再试。
- 哔哩哔哩官方身份码没有在线人数，进场消息受平台限速；身份码会发给你填写的签名服务。
- YouTube 官方方式每次读取消耗 5 个调用单位，默认每天 10000 个，长时间直播可能用完；Google 不提供剩余额度查询。API 密钥只能读取公开聊天，会员专属聊天暂不支持。网页方式不用密钥，但依赖 YouTube 网页端；频道未开播时没有消息，也不提供在线人数。
- Twitch 的两种方式都需要用户访问令牌；EventSub 的部分事件还要额外权限，缺少时不会显示对应内容。两种方式都不提供在线人数，IRC 还没有频道点数和关注。
- 历史消息会在重启后清空；消息样式和礼物列表保存在本地数据库。
- 样式的撤销只在最近一次样式写入后的 5 秒内可用；程序退出或崩溃后，已保存的写入仍然保留，但不能再撤销。
- 网页弹幕关闭后仍能打开页面，但不会有新消息；自定义 CSS 只改变外观，标签、脚本或 `@import` 等内容会被拒绝。
- Webhook 失败不会重试；接收端响应过慢、待推送过多时，新消息会被跳过。
- 版本检查依赖 GitHub。无法访问 GitHub 或仓库还没有发布版本时，设置页显示获取失败，不影响使用和其他功能。

## 更新与故障恢复

程序启动时会检查 GitHub Releases 上的最新版本。发现更新时，控制台顶部会显示黄色提示和下载链接；设置 → 系统诊断里也能看到检查结果并手动刷新。

更新时先退出程序，用新版本替换可执行文件，保留 `config.toml`、`data/` 和 `logs/`。卸载时退出程序并删除程序目录即可；程序不写注册表、系统服务或其他用户目录。

| 遇到的情况 | 可以这样处理 |
|---|---|
| 提示数据库结构与当前版本不一致 | 数据库由其他版本创建。退出程序，删除数据目录下的 `live-rechat.db`，再重启 |
| 提示端口被占用 | 关闭占用端口的程序，或换一个端口；也可用 `--port <端口>` 启动 |
| 浏览器打不开控制台 | 确认程序仍在运行，使用窗口里的完整地址；改过监听地址时，先重启再试 |
| 局域网设备连接超时 | 检查监听地址、端口和防火墙入站规则，并确认设备与电脑在同一网络 |
| 登录窗口没出现或读不到登录信息 | 指定 Chrome 或 Edge 的路径，再点登录并完成操作；Firefox 及其衍生浏览器不支持 |
| 快手直连提示风控或未开播 | 重新登录、切换网络，或改用直播伴侣、转发服务；主播未开播时会自动重试 |
| 快手直播伴侣没有消息 | 确认已登录并进入直播页面，保持窗口打开；重新点击“打开直播伴侣”，等待连接状态变为“已连接” |
| 哔哩哔哩官方身份码连接失败 | 确认身份码有效、直播已开始，并检查签名服务能否访问 |
| YouTube 提示额度用尽 | 等太平洋时间零点后重试、在 Google Cloud 提高额度，或改用网页方式 |
| YouTube 频道没有消息 | 确认频道正在直播，或改填当前直播的视频地址；网页方式只支持视频地址 |
| Twitch 提示缺少权限 | 重新生成访问令牌，勾选 `user:read:chat` 及需要的订阅、Bits、关注或频道点数权限 |
| Twitch 令牌过期 | 填写 Client Secret 和刷新令牌以自动续期，或重新填写访问令牌 |
| HTTPS 无法启用 | 确认证书与私钥都是 PEM 格式、未加密且互相匹配，并同时提供；使用文件时检查路径和读取权限 |
| OBS 中弹幕层空白 | 确认网页弹幕已开启，地址使用当前协议（HTTP 或 HTTPS），并检查浏览器源能否访问 |
| Webhook 收不到推送 | 先发送测试，检查地址、端口、接收进程和防火墙；接收端需在超时前返回 2xx |

反馈问题时，请附上设置页的系统诊断和相关日志片段；不要提交完整登录信息、证书私钥或带令牌的 Webhook 地址。

## 致谢

- [copyliu/bililive_dm](https://github.com/copyliu/bililive_dm)：官方身份码接入参考，以及默认应用编号与签名服务来源。
- [BanqiJane/Bilibili_Danmuji](https://github.com/BanqiJane/Bilibili_Danmuji)：哔哩哔哩网页弹幕接入参考。
- [wushuaihua520/BarrageGrab](https://github.com/wushuaihua520/BarrageGrab)：快手消息转发格式参考。
- [ThemeMasterOS/ThemeMasterChat](https://github.com/ThemeMasterOS/ThemeMasterChat)：YouTube 网页聊天接入参考。

## 许可证

[MIT](LICENSE)。
