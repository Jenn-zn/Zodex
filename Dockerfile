# 构建参数：镜像仓库前缀，国内构建可传 --build-arg REGISTRY=docker.m.daocloud.io/library
ARG REGISTRY=docker.io/library

# 阶段 1：前端构建（http 模式，容器内前后端同源，API 走相对路径）
FROM ${REGISTRY}/node:20-alpine AS web
WORKDIR /web
COPY web/package*.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
ENV VITE_API_MODE=http
ENV VITE_API_BASE_URL=/api
RUN npm run build

# 阶段 2：后端构建（纯 stdlib，CGO 全关，静态二进制）
FROM ${REGISTRY}/golang:1.27-alpine AS app
WORKDIR /app
COPY server/go.mod ./
COPY server/ ./
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /out/baseswitch ./cmd/server

# 阶段 3：运行时（distroless 级别精简）
FROM ${REGISTRY}/alpine:3.20
RUN adduser -D -u 10001 appuser && mkdir -p /data /codex-home && chown appuser /data
COPY --from=app /out/baseswitch /usr/local/bin/baseswitch
COPY --from=web /web/dist /app/web/dist
USER appuser

ENV BASESWITCH_PORT=8420 \
    BASESWITCH_ROUTER_PORT=8421 \
    BASESWITCH_CODEX_HOME=/codex-home \
    BASESWITCH_DATA_DIR=/data \
    BASESWITCH_WEB_DIR=/app/web/dist

EXPOSE 8420 8421
HEALTHCHECK --interval=30s --timeout=3s \
  CMD wget -qO- http://127.0.0.1:8421/healthz >/dev/null 2>&1 || exit 1

ENTRYPOINT ["baseswitch"]
