# ---- 前端：bun 构建 web/dist ----
FROM oven/bun:1.4 AS web
WORKDIR /build/web
COPY web/package.json web/bun.lock ./
RUN bun install --frozen-lockfile
COPY web/ ./
RUN bun run build

# ---- 后端：把 web/dist embed 进二进制 ----
FROM golang:1.25-alpine AS builder
ENV CGO_ENABLED=0 GOTOOLCHAIN=auto
WORKDIR /build
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /build/web/dist ./web/dist
ARG VERSION=dev
RUN go build -trimpath -ldflags "-s -w -X github.com/touwaeriol/newapi-keyload/common.Version=${VERSION}" -o /keydispatch .

# ---- 运行 ----
FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata && adduser -D -u 10001 app
COPY --from=builder /keydispatch /usr/local/bin/keydispatch
USER app
EXPOSE 3000
ENTRYPOINT ["/usr/local/bin/keydispatch"]
