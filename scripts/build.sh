#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
VERSION="${1:-0.1.0}"

if command -v go >/dev/null 2>&1; then
  GO="$(command -v go)"
elif [[ -x "$HOME/.version-fox/sdks/golang/bin/go" ]]; then
  GO="$HOME/.version-fox/sdks/golang/bin/go"
else
  echo "未找到 Go。请先运行：vfox add golang; vfox install golang@1.27.4; vfox use golang@1.27.4" >&2
  exit 1
fi

if ! command -v pnpm >/dev/null 2>&1; then
  echo "未找到 pnpm。请安装 Node.js 与 pnpm 后重试。" >&2
  exit 1
fi

ICON="$ROOT/assets/app.ico"
if [[ ! -f "$ICON" ]]; then
  echo "未找到应用图标 assets/app.ico。" >&2
  exit 1
fi
echo "生成 Windows 图标资源..."
"$GO" tool rsrc -arch amd64 -ico "$ICON" -o "$ROOT/rsrc_windows_amd64.syso"
"$GO" tool rsrc -arch arm64 -ico "$ICON" -o "$ROOT/rsrc_windows_arm64.syso"

if [[ "${SKIP_WEB:-0}" != "1" ]]; then
  echo "构建网页界面..."
  (cd web && pnpm install --frozen-lockfile && pnpm build)
fi

COMMIT="dev"
if git rev-parse --short HEAD >/dev/null 2>&1; then
  COMMIT="$(git rev-parse --short HEAD)"
fi
# 当前提交带版本标签时是正式版，标签即版本号；没有标签时按 nightly 构建。
CHANNEL="nightly"
if TAG="$(git describe --tags --exact-match HEAD 2>/dev/null)" && [[ -n "$TAG" ]]; then
  CHANNEL="release"
  VERSION="${TAG#[vV]}"
fi
BUILT="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
OUT="$ROOT/dist"
mkdir -p "$OUT"
LDFLAGS="-s -w -X github.com/ohmykreee/live-rechat/internal/version.Version=$VERSION -X github.com/ohmykreee/live-rechat/internal/version.Channel=$CHANNEL -X github.com/ohmykreee/live-rechat/internal/version.Commit=$COMMIT -X github.com/ohmykreee/live-rechat/internal/version.BuildTime=$BUILT"

LABEL="v$VERSION"
if [[ "$CHANNEL" == "nightly" ]]; then
  LABEL="nightly v$VERSION"
fi
echo "版本 $LABEL（提交 $COMMIT）"
echo "构建 live-rechat..."
"$GO" build -trimpath -ldflags "$LDFLAGS" -o "$OUT/live-rechat" .
cp "$ROOT/README.md" "$OUT/README.md"
cp "$ROOT/LICENSE" "$OUT/LICENSE"
if [[ ! -f "$ROOT/config.example.toml" ]]; then
  echo "未找到 config.example.toml。" >&2
  exit 1
fi
cp "$ROOT/config.example.toml" "$OUT/config.toml"
rm -rf "$OUT/data"
rm -f "$OUT"/*.db "$OUT"/*.db-wal "$OUT"/*.db-shm
echo
echo "构建完成：$OUT"
