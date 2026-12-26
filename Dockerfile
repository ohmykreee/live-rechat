# syntax=docker/dockerfile:1

# Container image for live-rechat.
#
# Both build stages and the runtime stage use Debian 13 (trixie): Node and Go
# for the build, and the matching static distroless image at runtime.
#
# The `web` stage builds the Svelte console and overlay with the exact
# toolchain pinned in web/package.json; the `build` stage embeds that output
# into the Go binary.
# Both run on the native build platform; the Go stage cross-compiles with
# $TARGETARCH, so the amd64 and arm64 images never run Go under emulation. The
# final stage is distroless: the image adds only the static binary, its license,
# its brand notice, and writable config and data volumes.
#
# The release workflow passes VERSION, CHANNEL, COMMIT and BUILT so the image
# reports the same version as the archives. Without them it is a nightly build.

FROM --platform=$BUILDPLATFORM node:26.14.0-trixie-slim AS web

# Node 26 images no longer ship corepack; install the pnpm version that the
# frontend's `engines` field requires.
RUN npm install --global pnpm@12.31.0

WORKDIR /src/web
COPY web/package.json web/pnpm-lock.yaml web/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile
COPY web/ ./
RUN pnpm build

FROM --platform=$BUILDPLATFORM golang:1.26-trixie AS build

ARG TARGETOS
ARG TARGETARCH
ARG VERSION=1.1.0
ARG CHANNEL=nightly
ARG COMMIT=dev
ARG BUILT=unknown

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist

# -buildvcs=false keeps the build reproducible from a context without .git;
# the version values come from the build args instead.
RUN CGO_ENABLED=0 GOOS="${TARGETOS:-linux}" GOARCH="${TARGETARCH:-amd64}" \
    go build -trimpath -buildvcs=false \
    -ldflags "-s -w \
      -X github.com/ohmykreee/live-rechat/internal/version.Version=${VERSION} \
      -X github.com/ohmykreee/live-rechat/internal/version.Channel=${CHANNEL} \
      -X github.com/ohmykreee/live-rechat/internal/version.Commit=${COMMIT} \
      -X github.com/ohmykreee/live-rechat/internal/version.BuildTime=${BUILT}" \
    -o /out/live-rechat .

# Docker initializes a new named volume from the image directory, so /config and
# /data must already exist and belong to the nonroot uid used by the final image.
RUN install -d -o 65532 -g 65532 /out/config /out/data \
    && touch /out/config/.keep /out/data/.keep \
    && chown 65532:65532 /out/config/.keep /out/data/.keep

FROM gcr.io/distroless/static-debian13:nonroot

LABEL org.opencontainers.image.title="live-rechat" \
      org.opencontainers.image.description="Live chat relay with a local web console" \
      org.opencontainers.image.licenses="MIT"

COPY --from=build --chown=65532:65532 /out/live-rechat /app/live-rechat
COPY --from=build --chown=65532:65532 /out/config /config
COPY --from=build --chown=65532:65532 /out/data /data
COPY LICENSE /app/LICENSE
COPY TRADEMARK.md /app/TRADEMARK.md

# Paths and network defaults for a container: /config holds config.toml, /data
# holds the database, every interface is bound, and logs go to stdout for
# `docker logs`. Appended flags or environment variables override any of them.
ENV LIVE_RECHAT_CONFIG=/config/config.toml \
    LIVE_RECHAT_DATA_DIR=/data \
    LIVE_RECHAT_HOST=0.0.0.0 \
    LIVE_RECHAT_LOG=stdout

WORKDIR /app
USER 65532:65532
EXPOSE 8420
VOLUME ["/config", "/data"]
ENTRYPOINT ["/app/live-rechat"]
