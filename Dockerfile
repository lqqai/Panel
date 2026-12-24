# syntax=docker/dockerfile:1

FROM --platform=$BUILDPLATFORM node:22-alpine AS frontend-builder
WORKDIR /src/frontend
RUN corepack enable && corepack prepare pnpm@10 --activate
COPY frontend/package.json frontend/pnpm-lock.yaml frontend/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile
COPY frontend/ ./
RUN pnpm run typecheck && pnpm build

FROM --platform=$BUILDPLATFORM golang:1.26-bookworm AS go-builder
WORKDIR /src
ARG VERSION=v1.0.10
ARG COMMIT=dev
ARG TARGETOS=linux
ARG TARGETARCH=amd64
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY appstore/ ./appstore/
COPY --from=frontend-builder /src/internal/embedfs/dist ./internal/embedfs/dist
RUN BUILD_TIME="$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
    && SHORT_COMMIT="$(printf '%s' "${COMMIT}" | cut -c1-7)" \
    && CGO_ENABLED=0 GOOS="${TARGETOS}" GOARCH="${TARGETARCH}" \
       go build -ldflags="-s -w -X panel/internal/version.Version=${VERSION} -X panel/internal/version.Commit=${SHORT_COMMIT} -X panel/internal/version.BuildTime=${BUILD_TIME}" \
       -o /out/panel-server ./cmd/panel-server \
    && CGO_ENABLED=0 GOOS="${TARGETOS}" GOARCH="${TARGETARCH}" \
       go build -ldflags="-s -w -X panel/internal/version.Version=${VERSION} -X panel/internal/version.Commit=${SHORT_COMMIT} -X panel/internal/version.BuildTime=${BUILD_TIME}" \
       -o /out/panel-agent ./cmd/panel-agent \
    && CGO_ENABLED=0 GOOS="${TARGETOS}" GOARCH="${TARGETARCH}" \
       go build -tags agent_lite -ldflags="-s -w -X panel/internal/version.Version=${VERSION} -X panel/internal/version.Commit=${SHORT_COMMIT} -X panel/internal/version.BuildTime=${BUILD_TIME}" \
       -o /out/panel-agent-lite ./cmd/panel-agent

FROM debian:bookworm-slim AS runtime
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl tzdata openssh-client \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /opt/panel
COPY --from=go-builder /out/panel-server /opt/panel/panel-server
COPY --from=go-builder /out/panel-agent /opt/panel/panel-agent
COPY --from=go-builder /out/panel-agent-lite /opt/panel/panel-agent-lite
RUN ln -sf /opt/panel/panel-server /usr/local/bin/panel \
    && mkdir -p /opt/panel/data && chmod 0700 /opt/panel/data

ENV PANEL_DATA_DIR=/opt/panel/data \
    PANEL_WEB_PORT=18888 \
    PANEL_API_PORT=19999

EXPOSE 18888 19999
VOLUME ["/opt/panel/data"]

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD curl -fsSk "https://127.0.0.1:${PANEL_WEB_PORT}/api/v1/health" >/dev/null || curl -fsS "http://127.0.0.1:${PANEL_WEB_PORT}/api/v1/health" >/dev/null || exit 1

ENTRYPOINT ["/opt/panel/panel-server"]
