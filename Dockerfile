# syntax=docker/dockerfile:1

# ---- Build stage -----------------------------------------------------------
FROM golang:1.27-alpine AS build

ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILD_DATE=unknown

WORKDIR /src

# Cache module downloads first.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

ENV CGO_ENABLED=0 GOOS=linux
RUN go build -trimpath -ldflags "-s -w \
      -X github.com/usxs/mote/internal/version.Version=${VERSION} \
      -X github.com/usxs/mote/internal/version.Commit=${COMMIT} \
      -X github.com/usxs/mote/internal/version.BuildDate=${BUILD_DATE}" \
    -o /out/mote ./cmd/mote

# ---- Runtime stage ---------------------------------------------------------
FROM alpine:3.22

RUN apk add --no-cache ca-certificates tzdata wget \
 && addgroup -S -g 10001 mote \
 && adduser -S -D -H -u 10001 -G mote mote \
 && mkdir -p /data /themes \
 && chown -R mote:mote /data /themes

COPY --from=build /out/mote /usr/local/bin/mote

ENV MOTE_DATA_DIR=/data \
    MOTE_LISTEN=:8787

USER mote
WORKDIR /data
VOLUME ["/data"]
EXPOSE 8787

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD wget -q -O /dev/null http://127.0.0.1:8787/healthz || exit 1

ENTRYPOINT ["mote"]
