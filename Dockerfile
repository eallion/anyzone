# syntax=docker/dockerfile:1

FROM node:22-alpine AS frontend-build
WORKDIR /src
COPY frontend/package.json frontend/package-lock.json ./frontend/
RUN --mount=type=cache,target=/root/.npm npm --prefix frontend ci --no-audit --no-fund
COPY frontend ./frontend
RUN npm --prefix frontend run build

FROM golang:1.27.3-alpine AS server-build
ARG APP_VERSION=0.0.0
RUN apk add --no-cache ca-certificates
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
COPY --from=frontend-build /src/frontend/dist ./frontend/dist
RUN CGO_ENABLED=0 GOOS=linux go build -mod=readonly -tags server -trimpath -ldflags="-s -w -X main.AppVersion=${APP_VERSION}" -o /out/anyzone-server .

FROM alpine:3.22
ARG APP_VERSION=0.0.0
RUN apk add --no-cache ca-certificates \
    && addgroup -g 65532 -S nonroot \
    && adduser -u 65532 -S -D -H -G nonroot nonroot \
    && mkdir -p /data \
    && chown -R 65532:65532 /data \
    && chmod 700 /data
COPY --from=server-build /out/anyzone-server /usr/local/bin/anyzone-server
LABEL org.opencontainers.image.title="AnyZone" \
      org.opencontainers.image.version="${APP_VERSION}" \
      org.opencontainers.image.source="https://github.com/eallion/anyzone"
ENV ANYZONE_ADDR=":8080" \
    ANYZONE_CONFIG_PATH="/data/anyzone.json"
STOPSIGNAL SIGTERM
USER 65532:65532
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 CMD wget -q -O /dev/null "http://127.0.0.1:${ANYZONE_ADDR##*:}/healthz" || exit 1
ENTRYPOINT ["/usr/local/bin/anyzone-server"]
