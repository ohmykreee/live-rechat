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
#
# The staging folder keeps the plain `live-rechat-<platform>-<arch>` name; the
# archive appends the release tag (`-v1.0.0`) or the UTC build time
# (`-20251205T234837Z`) when the commit is untagged.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

TARGET="${1:-}"
GOARCH="${2:-}"
if [[ -z "$TARGET" || -z "$GOARCH" ]]; then
  echo "Usage: scripts/build-ci.sh <windows|linux|macos> <amd64|arm64>" >&2
  exit 2
fi
case "$TARGET" in
  windows | linux | macos) ;;
  *)
    echo "Unsupported platform: $TARGET" >&2
    exit 2
    ;;
esac
case "$GOARCH" in
  amd64 | arm64) ;;
  *)
    echo "Unsupported GOARCH: $GOARCH (only amd64 and arm64 are built)" >&2
    exit 2
    ;;
esac

GOOS="$TARGET"
if [[ "$TARGET" == "macos" ]]; then
  GOOS="darwin"
fi

if ! command -v go >/dev/null 2>&1; then
  echo "Go not found." >&2
  exit 1
fi

if [[ "${SKIP_WEB:-0}" == "1" ]]; then
  if [[ ! -f "$ROOT/web/dist/index.html" || ! -f "$ROOT/web/dist/overlay/overlay.html" ]]; then
    echo "web/dist has not been fully built; run pnpm --dir web build first." >&2
    exit 1
  fi
else
  if ! command -v pnpm >/dev/null 2>&1; then
    echo "pnpm not found." >&2
    exit 1
  fi
  echo "Building web interface..."
  (cd "$ROOT/web" && pnpm install --frozen-lockfile && pnpm build)
fi

# A version tag pointing at the current commit marks a release; otherwise build nightly.
# The archive name carries the tag (for example `-v1.0.0`) or the UTC build time,
# so archives from different commits never overwrite each other.
VERSION="1.0.10"
CHANNEL="nightly"
TAG=""
if TAG="$(git describe --tags --exact-match HEAD 2>/dev/null)" && [[ -n "$TAG" ]]; then
  VERSION="${TAG#[vV]}"
  CHANNEL="release"
fi
COMMIT="$(git rev-parse --short HEAD 2>/dev/null || echo dev)"
BUILT="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
if [[ "$CHANNEL" == "release" ]]; then
  SUFFIX="$TAG"
else
  # 2025-12-05T23:48:37Z -> 20251205T234837Z
  SUFFIX="${BUILT//[-:]/}"
fi

if [[ "$GOOS" == "windows" ]]; then
  if [[ ! -f "$ROOT/assets/app.ico" ]]; then
    echo "Application icon not found: assets/app.ico." >&2
    exit 1
  fi
  echo "Generating Windows icon resource ($GOARCH)..."
  go tool rsrc -arch "$GOARCH" -ico "$ROOT/assets/app.ico" -o "$ROOT/rsrc_windows_${GOARCH}.syso"
fi

NAME="live-rechat-${TARGET}-${GOARCH}"
PACKAGE="${NAME}-${SUFFIX}"
OUT="$ROOT/dist"
STAGE="$OUT/$NAME"
# Only clean the staging directory of this build.
case "$STAGE" in
  "$OUT"/live-rechat-*) ;;
  *)
    echo "Refusing to clean unexpected path: $STAGE" >&2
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

echo "Building $NAME ($CHANNEL v$VERSION, commit $COMMIT)..."
CGO_ENABLED=0 GOOS="$GOOS" GOARCH="$GOARCH" \
  go build -trimpath -ldflags "$LDFLAGS" -o "$STAGE/$BIN" .
# Windows ignores the executable bit; Unix targets need it inside the tar.gz.
if [[ "$GOOS" != "windows" ]]; then
  chmod +x "$STAGE/$BIN"
fi

cp "$ROOT/README.md" "$ROOT/LICENSE" "$ROOT/TRADEMARK.md" "$STAGE/"
cp "$ROOT/config.example.toml" "$STAGE/config.toml"

case "$TARGET" in
  windows)
    rm -f -- "$OUT/$PACKAGE.zip"
    (cd "$OUT" && zip -r -q "$PACKAGE.zip" "$NAME")
    ARCHIVE="$OUT/$PACKAGE.zip"
    ;;
  *)
    rm -f -- "$OUT/$PACKAGE.tar.gz"
    tar -C "$OUT" -czf "$OUT/$PACKAGE.tar.gz" "$NAME"
    ARCHIVE="$OUT/$PACKAGE.tar.gz"
    ;;
esac

echo
echo "Package complete: $ARCHIVE"
ls -lh "$ARCHIVE"
