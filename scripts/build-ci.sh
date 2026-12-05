#!/usr/bin/env bash
# Build one portable release target for CI (also usable locally).
#
# Usage: scripts/build-ci.sh <windows|linux|macos> <amd64|arm64>
#
# Every target is cross-compiled from Linux. The program is pure Go (the SQLite
# driver is modernc.org/sqlite), so macOS and Windows need no runner of their
# own; Go links the matching binary for the requested target, with `macos`
# mapped to GOOS=darwin. Windows also gets the application icon from
# assets/app.ico through `go tool rsrc`.
#
# The frontend is built here unless SKIP_WEB=1, in which case web/dist must
# already exist. Set SKIP_WEB=1 only after running `pnpm --dir web build`.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

TARGET="${1:-}"
GOARCH="${2:-}"
if [[ -z "$TARGET" || -z "$GOARCH" ]]; then
  echo "用法：scripts/build-ci.sh <windows|linux|macos> <amd64|arm64>" >&2
  exit 2
fi
case "$TARGET" in
  windows | linux | macos) ;;
  *)
    echo "不支持的平台：$TARGET" >&2
    exit 2
    ;;
esac
case "$GOARCH" in
  amd64 | arm64) ;;
  *)
    echo "不支持的 GOARCH：$GOARCH（仅构建 amd64 与 arm64）" >&2
    exit 2
    ;;
esac

GOOS="$TARGET"
if [[ "$TARGET" == "macos" ]]; then
  GOOS="darwin"
fi

if ! command -v go >/dev/null 2>&1; then
  echo "未找到 Go。" >&2
  exit 1
fi

if [[ "${SKIP_WEB:-0}" == "1" ]]; then
  if [[ ! -f "$ROOT/web/dist/index.html" ]]; then
    echo "web/dist 尚未构建；请先运行 pnpm --dir web build。" >&2
    exit 1
  fi
else
  if ! command -v pnpm >/dev/null 2>&1; then
    echo "未找到 pnpm。" >&2
    exit 1
  fi
  echo "构建网页界面..."
  (cd "$ROOT/web" && pnpm install --frozen-lockfile && pnpm build)
fi

# 版本标签指向当前提交时是正式版，否则按 nightly 构建。
VERSION="0.1.0"
CHANNEL="nightly"
if TAG="$(git describe --tags --exact-match HEAD 2>/dev/null)" && [[ -n "$TAG" ]]; then
  VERSION="${TAG#[vV]}"
  CHANNEL="release"
fi
COMMIT="$(git rev-parse --short HEAD 2>/dev/null || echo dev)"
BUILT="$(date -u +%Y-%m-%dT%H:%M:%SZ)"

if [[ "$GOOS" == "windows" ]]; then
  if [[ ! -f "$ROOT/assets/app.ico" ]]; then
    echo "未找到应用图标 assets/app.ico。" >&2
    exit 1
  fi
  echo "生成 Windows 图标资源（$GOARCH）..."
  go tool rsrc -arch "$GOARCH" -ico "$ROOT/assets/app.ico" -o "$ROOT/rsrc_windows_${GOARCH}.syso"
fi

NAME="live-rechat-${TARGET}-${GOARCH}"
OUT="$ROOT/dist"
STAGE="$OUT/$NAME"
# 只允许清理本次构建的暂存目录。
case "$STAGE" in
  "$OUT"/live-rechat-*) ;;
  *)
    echo "拒绝清理意外路径：$STAGE" >&2
    exit 1
    ;;
esac
rm -rf -- "$STAGE"
mkdir -p "$STAGE"

BIN="live-rechat"
if [[ "$GOOS" == "windows" ]]; then
  BIN="live-rechat.exe"
fi

LDFLAGS="-s -w -X github.com/ohmykreee/live-rechat/internal/version.Version=$VERSION -X github.com/ohmykreee/live-rechat/internal/version.Channel=$CHANNEL -X github.com/ohmykreee/live-rechat/internal/version.Commit=$COMMIT -X github.com/ohmykreee/live-rechat/internal/version.BuildTime=$BUILT"

echo "构建 $NAME（$CHANNEL v$VERSION，提交 $COMMIT）..."
CGO_ENABLED=0 GOOS="$GOOS" GOARCH="$GOARCH" \
  go build -trimpath -ldflags "$LDFLAGS" -o "$STAGE/$BIN" .
# Windows ignores the executable bit; Unix targets need it inside the tar.gz.
if [[ "$GOOS" != "windows" ]]; then
  chmod +x "$STAGE/$BIN"
fi

cp "$ROOT/README.md" "$ROOT/LICENSE" "$STAGE/"
cp "$ROOT/config.example.toml" "$STAGE/config.toml"

case "$TARGET" in
  windows)
    rm -f -- "$OUT/$NAME.zip"
    (cd "$OUT" && zip -r -q "$NAME.zip" "$NAME")
    ARCHIVE="$OUT/$NAME.zip"
    ;;
  *)
    rm -f -- "$OUT/$NAME.tar.gz"
    tar -C "$OUT" -czf "$OUT/$NAME.tar.gz" "$NAME"
    ARCHIVE="$OUT/$NAME.tar.gz"
    ;;
esac

echo
echo "打包完成：$ARCHIVE"
ls -lh "$ARCHIVE"
