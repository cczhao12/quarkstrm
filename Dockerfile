# syntax=docker/dockerfile:1
# 国内网络可换用镜像源构建：docker compose -f docker-compose.cn.yml up -d --build
ARG GO_IMAGE=golang:1.25-alpine
ARG RUNTIME_IMAGE=alpine:3.21

FROM ${GO_IMAGE} AS build
ARG VERSION=dev
WORKDIR /src
COPY go.mod ./
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/quarkstrm ./cmd/server

FROM ${RUNTIME_IMAGE}
RUN apk add --no-cache ca-certificates tzdata && adduser -D -H -u 10001 app && mkdir -p /app/data /app/strm && chown -R app:app /app
COPY --from=build /out/quarkstrm /usr/local/bin/quarkstrm
USER app
WORKDIR /app
ENV QSTRM_PORT=28090 TZ=Asia/Shanghai QSTRM_DATA=/app/data QSTRM_STRM_DIR=/app/strm
EXPOSE 28090
VOLUME ["/app/data", "/app/strm"]
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s CMD wget -qO- http://127.0.0.1:28090/api/status || exit 1
ENTRYPOINT ["/usr/local/bin/quarkstrm"]
