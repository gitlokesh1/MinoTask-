# Task Platform — ek hi image me backend + admin panel.
# Teen charan: panel build, Go build, halka runtime.

# --- Charan 1: admin panel (React + Ant Design) ---
FROM node:20-alpine AS web
WORKDIR /build/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# --- Charan 2: Go backend ---
FROM golang:1.27-alpine AS server
WORKDIR /build
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /taskplatform ./cmd/server

# --- Charan 3: runtime ---
FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata wget \
 && addgroup -S taskplatform && adduser -S taskplatform -G taskplatform \
 && mkdir -p /app/web/dist && chown -R taskplatform:taskplatform /app
WORKDIR /app
COPY --from=server /taskplatform /app/taskplatform
COPY --from=web /build/web/dist /app/web/dist
USER taskplatform
ENV WEB_DIR=/app/web/dist
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=15s \
  CMD wget -qO- http://127.0.0.1:${PORT:-8080}/health || exit 1
ENTRYPOINT ["/app/taskplatform"]
