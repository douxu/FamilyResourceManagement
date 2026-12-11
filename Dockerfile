# ---- Build stage ----
FROM golang:1.27.3-alpine AS builder

WORKDIR /src

# Allow builds in networks where the default Go proxy is slow or blocked.
ARG GOPROXY=https://proxy.golang.org,direct
ENV GOPROXY=${GOPROXY}

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build \
    -trimpath \
    -ldflags="-s -w" \
    -o /out/family-resource-management \
    ./cmd/server \
    && CGO_ENABLED=0 GOOS=linux go build \
    -trimpath \
    -ldflags="-s -w" \
    -o /out/frmctl \
    ./cmd/frmctl

# ---- Runtime stage ----
FROM alpine:3.24

ARG VERSION=dev
LABEL org.opencontainers.image.title="family-resource-management" \
      org.opencontainers.image.version="${VERSION}"

# Run as a non-root user. UID/GID are fixed so bind mounts are predictable.
RUN addgroup -S -g 10001 app \
    && adduser -S -D -H -u 10001 -G app app \
    && mkdir -p /data \
    && chown -R 10001:10001 /data

WORKDIR /app

COPY --from=builder /out/family-resource-management /app/family-resource-management
COPY --from=builder /out/frmctl /app/frmctl

ENV APP_ENV=production \
    HTTP_ADDR=:8080 \
    SQLITE_PATH=/data/family.db \
    LOG_LEVEL=info

EXPOSE 8080
VOLUME ["/data"]
USER 10001:10001

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD wget -q -O /dev/null "http://127.0.0.1:${HTTP_ADDR##*:}/healthz" || exit 1

ENTRYPOINT ["/app/family-resource-management"]
