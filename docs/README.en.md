<p align="center">
  <img src="https://raw.githubusercontent.com/ohmykreee/live-rechat/main/assets/icon-readme.webp" alt="ReChat" width="112" height="112">
</p>

<h1 align="center">live-rechat</h1>

<div align="center">
  <p><strong>Live interaction aggregation and redistribution</strong></p>
  <p><em>ReChat · local live interaction aggregation for Bilibili, Kuaishou, AcFun, YouTube and Twitch</em></p>

  <p>
    <a href="https://github.com/ohmykreee/live-rechat/actions/workflows/build.yml"><img src="https://github.com/ohmykreee/live-rechat/actions/workflows/build.yml/badge.svg" alt="Build"></a>
    <a href="https://github.com/ohmykreee/live-rechat/releases"><img src="https://img.shields.io/github/v/release/ohmykreee/live-rechat?style=flat&color=34D399" alt="Release"></a>
    <img src="https://img.shields.io/badge/Go-1.26%2B-00ADD8?style=flat&logo=go&logoColor=white" alt="Go 1.26+">
    <a href="../LICENSE"><img src="https://img.shields.io/badge/License-MIT-blue.svg?style=flat" alt="MIT license"></a>
    <a href='https://coveralls.io/github/ohmykreee/live-rechat?branch=main'><img src='https://coveralls.io/repos/github/ohmykreee/live-rechat/badge.svg?branch=main' alt='Coverage Status' /></a>
  </p>
</div>

---

ReChat is for **aggregating and redistributing live interactions across platforms**: it gathers messages from Bilibili, Kuaishou, AcFun, YouTube and Twitch, then delivers them to OBS, VRChat, VTube Studio, a Coyote device, or your own service.

The program runs on your computer, and its settings stay there too. After you double-click to start it, open the console at the address shown in the window.

## Main features: aggregation and redistribution across platforms

ReChat first receives live interactions from different platforms, unifies their message styles and matching rules, then sends the same message wherever it is needed.

| Aggregation | Unified processing | Redistribution |
|---|---|---|
| Bilibili, Kuaishou, AcFun, YouTube, Twitch | Message types, names, colors, templates and rules | Web overlay, VRChat, VTube Studio, Coyote, Webhook |

It can aggregate comments, gifts, likes, memberships, entries and presence information; what you actually get depends on the platform and the connection method. The five redistribution methods are independent and can be enabled at the same time.

### Unified message styles and rules

- Comments, paid pins, gift donations, light interactions, memberships and identity, entries and presence each have their own style. Names can be duplicated; when a rule matches by name, all styles with that name match.
- The style list supports per-row selection and a one-click select-all for the current search and filters. Selected styles can be renamed, recolored, or deleted together; deletion asks for confirmation first.
- Message styles and each of the five rule lists can be exported separately as JSON and imported from a file exported in the same place. Importing never deletes existing items: styles are updated by ID or added, and rules are added to the current page and take effect after you save. A version or update-channel mismatch is shown before importing.
- The program fetches the gift list as needed and fills in names and colors automatically. Gifts with the same name but different IDs are kept separately; when a limited-time gift is delisted, its style is not deleted and its ID is not changed.
- Edits only affect messages received afterwards. History is cleared on restart; styles are kept.

Rules for all five outputs share the same amount handling: Bilibili gold seeds, Kuaishou Kuaibi coins and AcFun AC coins are converted to yuan, paid pins use their original price, and YouTube Super Chat uses the currency amount returned by the platform; Twitch Bits are not converted to money. Enter 0 for no limit.

### Five ways to redistribute

**Web overlay: put it in OBS or on a web page**

- Transparent background with messages stacked from bottom to top, and present viewers plus platform online information shown at the top. Use the overlay address in an OBS browser source, or embed it in a web page iframe.
- The overlay page, its files and its connection all live under `/overlay/`; if a reverse proxy assigns permissions by path, allow only this path.
- You can adjust the theme, message limit, text size, presence list, animations and compact layout; when the content exceeds the height, it follows the latest messages by default.
- If the connection drops or stops responding for a long time, it reconnects automatically and then redraws with the current settings and the latest messages.
- The comment stream on the left can be filtered by platform and type; the highlight area on the right keeps recent messages that match rules, independent of the left-side filter.
- Below the overlay link you can toggle “Hide highlighted area”, “Hide present list” and “Show software info”; this changes only the link and what gets copied. None of these are saved.
- Custom CSS can change the appearance of the overlay only; class names start with `lr-`. See [Overlay CSS overrides](https://github.com/ohmykreee/live-rechat/blob/main/docs/dev/overlay-css.md).

**VRChat interactions: let live messages trigger avatar parameters**

- Filter messages by platform, message type, style, amount, and a regular expression the comment text must match.
- Trigger values can be on/off, integers or decimals, with an optional delay in milliseconds before the value reverts. Rules can be reordered by dragging or by clicking the index number; matching stops at the first hit.
- After saving, you can send a test to confirm that VRChat receives it.

**VTube Studio interaction: let live messages trigger VTube Studio hotkeys or parameters**

- First allow plugin API access in VTube Studio. Open "Show and interact → VTS interaction"; the default target is `127.0.0.1:8001`. Change the address or port if needed, enable the feature, save, and click "Verify and connect". The first verification asks you to approve the plugin in a VTube Studio prompt, which shows this application's icon.
- Only one VTube Studio instance can be verified and connected at a time. To connect another instance, click "Forget verification" first, then change the address and verify again. Verification is stored only in the local configuration.
- In the rule editor you can search and choose from the current model's hotkeys or input parameters; opening the rule editor refreshes them automatically, they also refresh after a model change, and you can click "Refresh hotkeys and parameters" in the rules area. You can also add up to 100 custom parameters: names use 4–32 ASCII letters or digits, values range from -1000000 to 1000000, and descriptions are at most 255 characters. After you save, the program sends the parameters to VTube Studio to be created or updated. Removing an entry does not delete a parameter already created in VTube Studio.
- Each rule either triggers a hotkey or injects one value into an input parameter. Both actions can set an auto reset delay in milliseconds, like VRChat interaction; new rules default to 1000 ms. When the delay elapses, a hotkey rule triggers the same hotkey again, while a parameter rule injects a separate reset value (0 by default). A delay of 0 means no reset. Rules are evaluated from top to bottom and stop at the first match.
- VTube Studio keeps an injected value for about one second and then returns the parameter to its other input source unless another value is injected. Timed recovery injects the reset value again or triggers the same hotkey again after the chosen delay. You can send a test after saving, and tests follow the auto reset setting too. Hotkeys and parameters come from the active connection, so you may need to choose again when disconnected or after a model change.
- The page status bar shows the triggered, skipped while disconnected, dropped because the queue was full, queued, and failed counts; non-zero skipped, dropped, and failed counts are highlighted in the warning color.

**Coyote control: let live messages control a Coyote device**

- Install the DG-LAB 4 app on your phone, change the console listen address to `0.0.0.0`, restart, then open "Show and interact → Coyote control".
- The page generates a pairing QR code and link; in the app, open Socket control and scan it. The phone and computer must be on the same network.
- Filter by platform, message type, style, amount and comment text. Each rule chooses one or more Coyote devices, a channel and a waveform; a match briefly raises that channel's intensity and can play built-in waveforms such as Shade, Breathing, Tide, Pulse, Tempo tap, Heartbeat, Bubble, Rhythm, Air Waves or Climb. The "Available waveforms" card also accepts three custom `.pulse` waveforms (Custom 1–3), and rules only list slots that are set; built-in waveforms can be previewed separately.
- Other DG-LAB devices stay visible in the connected-device list with an "unsupported" note, but rules cannot use them.
- A custom waveform may have up to 10 sections and 2–10000 shape points per section, with all four frequency modes and 1x/2x/4x speed; a trigger runs for at most 60 seconds. Each custom slot and the built-in waveform entry has a Preview button showing the waveform, playback and the current amplitude, frequency, section and frame; the dialog opens paused and playback starts when you press Play; built-in waveforms can be switched inside the dialog; actual intensity, frequency and sensation depend on the hardware and the app.
- Set the temporary intensity, duration and a global intensity limit. The limit covers the final output (base intensity plus a temporary boost), and the app resets the temporary intensity to zero when the duration ends. Rules can be reordered by dragging and stop at the first match.
- When the app exits or the network drops, the connection usually disappears within about 30 seconds; click "Refresh devices" next to the title to detect and clear a stale connection immediately.
- The status bar shows paired app connections, triggered count, and skipped count; matches are counted as skipped when no device is available or an operation cannot be delivered.
- After saving, you can send a test. The pairing link changes when the program restarts, so scan again after a restart.
- When running in Docker, the pairing address comes from the container's own network address; the phone may not reach it on the default bridge network, so use a network mode where that address is reachable.

**Webhook: push messages to your own service**

- When a message matches, the full message is POSTed as JSON to the address you specify; a 2xx response from the receiver counts as delivered.
- You can set a request timeout. Failures are not retried automatically, and new messages are skipped when too many are pending; the page shows the failed, queued and skipped counts.
- After saving, you can send test data with `test: true`. See [Webhook push](https://github.com/ohmykreee/live-rechat/blob/main/docs/dev/webhook.md) for the payload format and examples.

## Download and start

1. Download the package for your system from [GitHub Releases](https://github.com/ohmykreee/live-rechat/releases) and extract it: `.zip` for Windows, `.tar.gz` for Linux and macOS. `amd64` is for Intel or AMD processors, `arm64` for ARM processors.
2. Run `live-rechat` (`live-rechat.exe` on Windows). The window shows the console address, `http://127.0.0.1:8420` by default; start with `--open` to open the browser automatically.
3. On the "Platforms" page, enable the platforms you need, fill in the connection details, and click "Save" in the top right.
4. Click "Open overlay" and use the address as an OBS browser source, or open it directly in a browser.

The prebuilt release needs no Go, Node.js or other runtime. Put the program in a directory you can write to; otherwise settings and the database cannot be saved.

If startup fails, the window stays on the error message; press Enter to exit (terminal runs only). If the window flashes and closes, start the program from a terminal to read the full error.

### Build from source

Requires Go 1.26 or later, Node.js 26.14.0 and pnpm 12.31.0.

```powershell
.\scripts\build.ps1
```

On Linux / macOS run `bash scripts/build.sh`. The result is in `dist/`; every build resets `dist/config.toml` and `dist/data`. Pushing a commit with a version tag builds a release whose version comes from the tag (for example `v1.1.0`); without a tag the build is a nightly shown as `nightly v1.1.0`. See [Build, test and release](https://github.com/ohmykreee/live-rechat/blob/main/docs/dev/build-test.md).

### Run with Docker

Releases are also pushed to GitHub Container Registry as `linux/amd64` and `linux/arm64` images:

```bash
docker run -d --name live-rechat \
  -p 127.0.0.1:8420:8420 \
  -v live-rechat-config:/config \
  -v live-rechat-data:/data \
  ghcr.io/ohmykreee/live-rechat:latest
```

Open `http://127.0.0.1:8420`. Replace `latest` with a version tag (for example `v1.1.0`) to pin the version.

The image runs as a non-root user and keeps settings in `/config` and the database in `/data`; mount both volumes, because a container without `/config` loses its settings when recreated. To upgrade, run `docker rm -f live-rechat` first, then pull the new image and start it with the same command — both volumes keep your settings and database. The image listens on `0.0.0.0` and logs to standard output by default; override either with environment variables or extra arguments, for example `-e LIVE_RECHAT_PORT=9000`. The first start creates a default configuration in the `/config` volume (1.0.2 and earlier kept `config.toml` in `/data`; move that file to the `/config` volume before upgrading, or a new default configuration is created).

To let devices on your LAN connect, change the port mapping to `-p 8420:8420` and make sure the network is trusted; the console and overlay have no login protection. The container has no browser, so "Log in" on the page is unavailable; for platforms that need a login, use a connection method that needs no browser, such as the official identity code or the relay service. Kuaishou Live Companion is Windows-only and not available in the container. If OSC or Webhook needs to reach a program on the host, point the target address at `host.docker.internal`; on Linux, also add `--add-host=host.docker.internal:host-gateway` when starting the container.

## Connect platforms

Choose one connection method per platform; turn a platform off when you do not need it. The dot after the platform name shows the saved and applied state: green connected, red enabled but not connected, gray not enabled.

### Bilibili

- **Direct room connection**: enter the room ID or link to receive comments, paid pins, gifts, interactions and entry messages, and show presence and online information.
- **Official identity code**: enter the streamer identity code to connect through the official open platform. Receives comments, paid pins, gifts, interactions and entry messages, but no viewer count. The identity code is sent to the signing service you enter, so use only an address you trust.
- When a login is needed, click "Log in" under "Direct room connection" and finish signing in in the dedicated window that opens. The window closes automatically when login finishes, times out or fails; after success the button changes to "Log in again".

### Kuaishou

- **Live Companion**: click "Open Live Companion", sign in and go to the live page, and keep the window open. Reads comment, gift, like, follow, fan club and entry messages, limited to interactions that happen after it connects. By default it reads the messages shown in the companion; with "Use injection" enabled, fully quit and reopen the companion. Gift names and prices are filled in automatically where possible. Windows only; leave the path empty to find it automatically, or enter the full path to `kwailive.exe`.
- **Relay service**: receives messages forwarded by other comment tools; enter a `ws://` or `wss://` address, and an access token if the service requires authentication. Supports the BarrageGrab-compatible format; what you get depends on the forwarding program.
- **Direct room connection**: enter the live room link, share link or Kuaishou ID to receive comments, gifts, likes and shares, and show presence and viewer information. When the usual connection is unavailable, it tries a fallback method automatically.
- If the direct connection runs into access restrictions, log in again or switch networks; if the platform reports risk control, you can also switch to Live Companion or the relay service.

### AcFun

Both methods connect straight to the room and receive chat, gifts, interactions, fan-club joins and entries, plus the viewer count.

- **Anonymous**: no account needed. Enter a room link or a room number.
- **Logged in**: click "Log in", finish signing in to AcFun in the window that opens, then connect. Everything else matches the anonymous method.
- AcFun has no paid pin. Large gifts and entries arrive at the platform's own pace.

### YouTube

Both methods show comments, Super Chat, Super Sticker, memberships and membership milestones; the official method also shows the viewer count.

- **Official method**: enter the video address and an API key; create the key for YouTube Data API v3 in Google Cloud. You can also enter a channel address or `@name` and let the program find the live video; channel lookup uses more of the daily search quota. The more often it reads, the faster the quota is used; adjust it under "Poll interval".
- **Web method**: enter the address of the current live video. No API key and no quota usage. YouTube web changes may break this method.
- Google does not provide a remaining-quota query. When the quota runs out, wait for the reset at midnight Pacific Time or raise the quota.

### Twitch

- **EventSub**: enter the channel, the application Client ID and a user access token. Receives comments, announcements, subscriptions, gifted subscriptions, Bits, follows, raids and channel point redemptions. The token needs the `user:read:chat` scope, and other events need their own scopes; missing scopes are reported in the connection status.
- **IRC**: enter the channel and a user access token, which needs at least the `chat:read` scope. Receives comments, announcements, subscriptions, gifted subscriptions, raids and Bits, but no follows, channel points or viewer count.
- If you enter the Client Secret and refresh token, the access token renews automatically when it expires; tokens are stored only in the local configuration.

The program does not fabricate messages a platform does not provide. Limits for each method are listed below.

## Settings and files

| File | Default location |
|---|---|
| Settings | `config.toml` in the program folder |
| Data | `data/` in the program folder |
| Database | `live-rechat.db` in the data folder |
| Message queue | `persist/` next to the database, created when persistence is on |
| Logs | `logs/` in the program folder |

The program looks for `config.toml` next to the executable, then in the current directory; if neither exists, it creates one next to the executable. The Settings page shows the actual paths.

If a configuration key is misspelled, left over from an older version, or a number is out of range, the program lists the problems and exits. Remove or fix them and restart.

Changing the listen address, port, HTTPS, certificate, trusted reverse proxy or log output requires a restart; all other settings apply as soon as you save. Items that need a restart are marked "Restart required".

### Common settings

- Theme: Auto, Light or Dark; Auto follows the browser.
- Interface language: the console and overlay are available in Simplified Chinese, Traditional Chinese, Japanese or English; switch under "Settings → Runtime settings", below "App theme". A language already written in the configuration file is used as-is; otherwise the first start follows the system language and falls back to English when the system language is not supported; the interface switches immediately, and the startup banner and `--help` use the new language from the next start.
- Message styles keep the language they were created in: changing the language affects only styles created afterwards, and the names and templates of existing styles are not rewritten.
- The gift list updates as needed at startup and when a platform is enabled; a catalog older than 24 hours is fetched again. A manual refresh updates enabled platforms that provide a gift catalog.
- The log level applies as soon as you save; the output mode, log folder and size limit need a restart.
- Under "Browser automation" you can choose the browser used to sign in and the wait time; when the path is empty, the default browser, Chrome and Edge are tried in order.
- The "System diagnostics" page shows runtime status, actual paths and troubleshooting information.

### Message queue persistence

The overlay fills its history from the recent messages kept in memory. With persistence on, the program keeps the middleware messages, the overlay's visible-history references, highlighted messages and pending webhook deliveries separately under `persist/` next to the database, so after a crash or restart the overlay still shows recent messages and highlights while pending webhook pushes continue.

There is no switch for this on the Settings page. Either option enables it:

- Add `persist_queue = true` under `[middleware]` in `config.toml`, save and restart.
- Start with `--persist-queue`, or set `LIVE_RECHAT_PERSIST_QUEUE=true`. Precedence is the same as for other settings: command line > environment > configuration file.

Each log keeps only its own queue: the middleware queue follows "Messages to keep", the overlay history follows its display filter and message limit, highlights follow the highlight history limit, and the webhook log keeps only unfinished deliveries; none grows without bound. `persist_queue_fsync_ms` caps how long a record may stay unflushed, 1000 ms by default; a larger value writes less often but can lose more on a crash, and 0 leaves the schedule to the operating system. A normal exit flushes the logs and keeps pending deliveries; a crash loses at most about one second of records. Restored messages are only displayed and never trigger VRChat interactions, VTS interactions, Coyote control or webhook pushes again. Restored pending webhook deliveries are sent again; receivers can deduplicate with the message ID and rule ID.

The "Clear all message queues" button under "Message styles → Message handling" clears both the memory and the disk copy right away, empties the overlay, drops pending webhook pushes, VTS triggers and Coyote operations, and clears the online list and platform viewer counts at the top. Requests already in flight are not interrupted, and scheduled recoveries still run on time. It asks for no confirmation, and new messages keep arriving.

### Let LAN devices connect

Under "Settings → Connection settings", change the listen address to `0.0.0.0`, save and restart. The window then lists the LAN addresses you can use.

Coyote pairing needs the phone to reach this port too. The pairing QR code uses addresses the program detects itself (the listened IPv4 address, or certificate domains when HTTPS is on). Behind a reverse proxy, make sure the generated address is directly reachable from the phone.

A non-loopback listener has no login protection: anyone on the same network can open the console, the overlay and the configuration API. Enable it only on a trusted network, and switch back to `127.0.0.1` when you are done.

The first time Windows asks about the firewall, allow the program to accept connections. If you accidentally deny it, or other devices still cannot connect after a port change, click "Fix connection settings" under "Settings → Connection settings": it requests administrator approval to temporarily allow the current port, and the rule expires when the program exits or the system restarts. This button is available only on Windows; on other systems, or when listening only on this machine, allow the port in the system firewall yourself.

### Enable HTTPS

There are two ways:

- Under "Settings → Connection settings", import an unencrypted PEM certificate and private key, enable HTTPS, save and restart. The certificate contents are stored in the local `config.toml`, so you do not need separate certificate files.
- If you already have certificate files, start with `--https --tls-cert <certificate> --tls-key <private key>`; you can also set `LIVE_RECHAT_HTTPS=true`, `LIVE_RECHAT_TLS_CERT` and `LIVE_RECHAT_TLS_KEY`. The program reads the files directly and does not write the certificate contents into the configuration.

Once enabled, the console and overlay use `https://` addresses, so update OBS or the iframe as well. Self-signed certificates must be trusted separately by the browser or OBS; otherwise you get an insecure connection warning.

Coyote pairing links also become `wss://`, so the phone must trust the current certificate. Self-signed certificates usually need to be installed and trusted on the phone first, or you can turn HTTPS off temporarily while pairing.

## Startup options

| Option | Purpose |
|---|---|
| `--config <path>` | Use the given configuration file |
| `--data-dir <directory>` | Use the given data directory |
| `--db <path>` | Use the given database file |
| `--host <address>` | Web listen address |
| `--port <port>` | Web port |
| `--https` | Enable HTTPS |
| `--tls-cert <path>` | HTTPS certificate file (PEM) |
| `--tls-key <path>` | HTTPS private key file (PEM) |
| `--loglevel <level>` | Log level: `debug`, `info`, `warn`, `error` |
| `--debug` | Write debug logs; same as `--loglevel debug` |
| `--open` | Open the console after starting; off by default |
| `--log <stdout\|directory>` | Console only, or write to the given folder |
| `--log-max-mb <MB>` | Total size limit for log files |
| `--browser <path>` | Browser used to sign in |
| `--persist-queue` | Persist the message queue next to the database |
| `--version` | Show the version |
| `version` | Show the version |

Environment variables:

| Environment variable | Purpose |
|---|---|
| `LIVE_RECHAT_CONFIG` | Configuration file |
| `LIVE_RECHAT_DATA_DIR` | Data directory |
| `LIVE_RECHAT_DB_PATH` | Database file |
| `LIVE_RECHAT_HOST` | Web listen address |
| `LIVE_RECHAT_PORT` | Web port |
| `LIVE_RECHAT_HTTPS` | Enable HTTPS when `true` |
| `LIVE_RECHAT_TLS_CERT` | HTTPS certificate file |
| `LIVE_RECHAT_TLS_KEY` | HTTPS private key file |
| `LIVE_RECHAT_LOGLEVEL` | Log level |
| `LIVE_RECHAT_DEBUG` | Write debug logs when `true` |
| `LIVE_RECHAT_LOG` | `stdout` or a log folder |
| `LIVE_RECHAT_LOG_MAX_MB` | Total size limit for logs (MB) |
| `LIVE_RECHAT_BROWSER` | Browser path for signing in |
| `LIVE_RECHAT_PERSIST_QUEUE` | Persist the message queue next to the database when `true` |

When both are set, command-line options take precedence over environment variables, and environment variables take precedence over the configuration file.

## Logs

Each start writes its log to `logs/` and shows it in the console at the same time. The file name contains the start time and ends in `.log`; when the total size exceeds the limit, the oldest logs are deleted. Logs, error messages and connection status are in English; the startup banner and `--help` follow the interface language.

```powershell
# Console only, no log file
live-rechat --log stdout

# Write to the given folder and limit the total size to 50 MB
live-rechat --log D:\ReChat\logs --log-max-mb 50
```

Access logs record the request method, path, status, duration, direct connection address and visitor address. The visitor address is read from forwarding headers only when the direct connection address belongs to a trusted reverse proxy; it is used for logs only and does not affect access.

## Connection and privacy

- By default it listens only on this machine and requires no login. After you change it to `0.0.0.0`, devices on the LAN can open the console and overlay, still without a login.
- Login information, the HTTPS certificate and private key, the VTube Studio verification token and Webhook addresses (which may contain tokens) are stored in the local configuration; certificate files given by startup options or environment variables are not copied into the configuration. Do not use the program on a shared or untrusted computer, and keep the configuration and certificate files safe.
- When the console reads settings, saved cookies, platform keys, identity codes, access tokens, and the HTTPS certificate and private key are shown only as configured or not configured; saving submits only changes and does not overwrite credentials you did not edit.
- Login uses a separate temporary window and does not read your everyday browser's profile or extensions; the window is closed and that attempt's temporary profile is removed when login ends or fails. When the path is empty, the default browser, Chrome and Edge are tried in order; Firefox and browsers derived from it cannot read login information automatically.
- The trusted reverse proxy only affects the visitor address in logs; it does not restrict connections or provide access control.
- The Coyote pairing ID is generated in memory only and is never written to the configuration or logs; the page generates the QR code, and the program itself does not contact any DG-LAB service.
- The program collects no telemetry. It contacts a platform when you connect to it and when it fetches the gift list; it contacts GitHub Releases to check for a new version; the official identity code is sent to the signing service you enter; VRChat interaction sends OSC to the target address you enter and reads the VRChat parameter list from its OSCQuery service on the local network when you open the rule editor; VTS interaction only connects to the VTube Studio address you enter; and Webhook sends only matching messages to the rule addresses.

## Known limitations

- Kuaishou direct connection may be temporarily unavailable because of platform risk control or web changes. You can log in again, switch networks, or use Live Companion or the relay service.
- AcFun uses the web connection, so a site change can make it temporarily unavailable; the console shows the reason and retries automatically. Use the anonymous method when you have no account.
- Kuaishou Live Companion reads only interactions added after connecting; if the companion is not open, not signed in, or its data is unreadable, there are no messages. Injection depends on the companion version, does not provide fan club joins yet, and may be detected by the platform; if it cannot connect after an update, turn injection off and try again.
- The Bilibili official identity code has no viewer count, follow, or share events, and entry messages are rate-limited by the platform; the identity code is sent to the signing service you enter.
- The YouTube official method uses 5 quota units per read, 10,000 per day by default, which may run out during a long stream; Google does not provide a remaining-quota query. The API key can read public chat only; members-only chat is not supported yet. The web method needs no key but depends on the YouTube web page; when the channel is not live there are no messages, and it provides no viewer count.
- Both Twitch methods need a user access token; some EventSub events also need extra scopes, and the related content is not shown when they are missing. Neither method provides a viewer count, and IRC does not have channel points or follows yet.
- History is cleared on restart by default; with message queue persistence on, the overlay restores recent messages instead. Message styles and the gift list are stored in the local database.
- Style undo is available only for 5 seconds after the most recent style write. After the program exits or crashes, saved writes remain, but they can no longer be undone.
- The overlay page still opens after the web overlay is turned off, but it has no new messages; custom CSS changes appearance only, and content such as tags, scripts or `@import` is rejected.
- Webhook failures are not retried; new messages are skipped when the receiver responds slowly or too many are pending.
- VTube Studio interaction verifies and connects to one instance at a time; to switch instances, forget the verification and authorize again in VTube Studio. Hotkeys and parameters come from the current model, so choices made in older rules may be unavailable after a model change. Custom parameters are limited to 100; an injected value returns to its other input source after about one second without another injection, and timed recovery injects the reset value or triggers the same hotkey only once more rather than keeping the parameter occupied.
- Coyote control works over the LAN only: the phone and computer must be on the same network, the console cannot listen only on this machine, and remote control through the official relay is not supported. The pairing link changes when the program restarts, so scan again afterwards.
- Rules only raise the intensity temporarily. The app resets the temporary intensity to zero when the duration ends, while the base intensity you set in the app is kept.
- Custom waveforms are re-rendered from the intensity envelope and frequency settings in the `.pulse` file, with fixed, section-wide, within-element and between-element gradients supported. Different app versions may render them differently; the hardware is authoritative. Each file may be at most 128 KB; the waveform cycle may be up to 1 hour, but a rule runs for at most 60 seconds, so later parts are not played.
- The pairing QR code points at the official DG-LAB pairing page, which the phone may need to reach while scanning.
- Version checks depend on GitHub. If GitHub is unreachable or the repository has no release yet, the Settings page reports a fetch failure; using the program and other features is unaffected.

## Updates and recovery

The program checks GitHub Releases for the latest version at startup. When an update is found, a yellow notice with a download link appears at the top of the console; the diagnostics page also shows the result and lets you refresh it manually.

To update, quit the program and replace the executable with the new version, keeping `config.toml`, `data/` and `logs/`. To uninstall, quit the program and delete the program folder; the program writes no registry entries, system services or other user directories.

| Situation | What you can do |
|---|---|
| The database schema does not match this version | The database was created by another version. Quit the program, delete `live-rechat.db` in the data folder, and restart |
| The port is already in use | Close the program using the port, or use another port; you can also start with `--port <port>` |
| The browser cannot open the console | Make sure the program is still running and use the full address from the window; if you changed the listen address, restart first and try again |
| LAN devices time out | Check the listen address, port and firewall inbound rules, and make sure the device is on the same network as the computer |
| No login window appears, or login information cannot be read | Set the path to Chrome or Edge, then click Log in and finish the sign-in; Firefox and browsers derived from it are not supported |
| Kuaishou direct connection reports risk control or not live | Log in again, switch networks, or use Live Companion or the relay service; it retries automatically when the streamer is not live |
| AcFun connects but shows no messages, or keeps reconnecting | Make sure the stream has started; if the anonymous method still fails, use the logged-in method or try again later |
| AcFun cannot read the room address | Paste the room link, or enter the room number |
| Kuaishou Live Companion has no messages | Make sure you are signed in and on the live page, and keep the window open; click "Open Live Companion" again and wait for the connection status to show "Connected" |
| Bilibili official identity code fails to connect | Make sure the identity code is valid and the stream has started, and check that the signing service is reachable |
| YouTube reports the quota is used up | Try again after midnight Pacific Time, raise the quota in Google Cloud, or switch to the web method |
| A YouTube channel has no messages | Make sure the channel is live, or enter the address of the current live video; the web method supports video addresses only |
| Twitch reports missing permissions | Generate a new access token and select `user:read:chat` plus the subscription, Bits, follow or channel point scopes you need |
| The Twitch token has expired | Enter the Client Secret and refresh token to renew it automatically, or enter the access token again |
| HTTPS cannot be enabled | Make sure the certificate and private key are both PEM, unencrypted and match each other, and provide both; when using files, check the paths and read permissions |
| The overlay is blank in OBS | Make sure the web overlay is enabled, that the address uses the current protocol (HTTP or HTTPS), and that the browser source can reach it |
| The phone cannot scan or reach the Coyote pairing | Make sure the listen address is `0.0.0.0`, the phone and computer are on the same network, and the phone can open the console address; click "Refresh addresses" and scan again |
| VTube Studio verification fails or cannot connect | Make sure VTube Studio is running, plugin API access is allowed, and the instance address and port are correct; if saved verification was revoked, click "Forget verification" and authorize again |
| VTube Studio hotkeys or parameters are unavailable | Make sure VTS interaction is connected and the model is loaded, then click "Refresh hotkeys and parameters"; custom parameters are created again when you save or reconnect |
| Webhook receives no pushes | Send a test first and check the address, port, receiving process and firewall; the receiver must return 2xx within the timeout |

When reporting a problem, include the system diagnostics from the Settings page and the relevant log excerpt; do not submit full login information, certificate private keys or Webhook addresses that contain tokens.

## Acknowledgements

- [copyliu/bililive_dm](https://github.com/copyliu/bililive_dm): reference for the official identity code integration, and the source of the default application ID and signing service.
- [BanqiJane/Bilibili_Danmuji](https://github.com/BanqiJane/Bilibili_Danmuji): reference for Bilibili web chat integration.
- [wushuaihua520/BarrageGrab](https://github.com/wushuaihua520/BarrageGrab): reference for the Kuaishou message relay format.
- [ThemeMasterOS/ThemeMasterChat](https://github.com/ThemeMasterOS/ThemeMasterChat): reference for YouTube web chat integration.

## License

The source code, tests, scripts and documentation of this project are released under the [MIT license](../LICENSE) and may be used, modified and redistributed in accordance with that license. The project's names, icons and related visual identity are not covered by the MIT license, and the related rights are reserved by Kyree Jonas (TurboKre) . No separate permission is required to redistribute official releases unchanged, to refer to the project with attribution in introductions or compatibility notes, or to engage in learning, research and upstream contributions as permitted by the brand policy. A modified version must be renamed and have its icons replaced before it is published or operated externally. Use of the brand elements in commercial products or services requires prior written permission. See the [brand and trademark policy](../TRADEMARK.md#brand-and-trademark-policy) for the full scope, restrictions and requirements for modified versions.
