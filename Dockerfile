# syntax=docker/dockerfile:1

# ---- Build stage -----------------------------------------------------------
FROM golang:1.27-alpine AS build

ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILD_DATE=unknown
ARG MOTE_THEME_REPO=usxs/mote-theme-folio
ARG MOTE_THEME_VERSION=latest
ARG MOTE_THEME_SHA256=
ARG MOTE_THEME_ASSET=folio.zip

WORKDIR /src

# Cache module downloads first.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

ENV CGO_ENABLED=0 GOOS=linux
RUN set -eu; \
    theme_version="${MOTE_THEME_VERSION}"; \
    if [ "$theme_version" = "latest" ]; then theme_version=""; fi; \
    go build -trimpath -ldflags "-s -w \
      -X github.com/usxs/mote/internal/version.Version=${VERSION} \
      -X github.com/usxs/mote/internal/version.Commit=${COMMIT} \
      -X github.com/usxs/mote/internal/version.BuildDate=${BUILD_DATE} \
      -X github.com/usxs/mote/internal/version.ThemeVersion=${theme_version}" \
    -o /out/mote ./cmd/mote

# Bundle the official theme release so fresh containers work out of the box.
RUN set -eu; \
    apk add --no-cache ca-certificates curl unzip bash; \
    mkdir -p /out/themes-seed; \
    set -- \
      --dest /out/themes-seed \
      --version "${MOTE_THEME_VERSION}" \
      --repo "${MOTE_THEME_REPO}" \
      --asset "${MOTE_THEME_ASSET}" \
      --expect-id folio; \
    if [ -n "${MOTE_THEME_SHA256}" ]; then set -- "$@" --sha256 "${MOTE_THEME_SHA256}"; fi; \
    bash ./scripts/fetch-theme.sh "$@"

# ---- Runtime stage ---------------------------------------------------------
FROM alpine:3.22

RUN apk add --no-cache ca-certificates tzdata wget \
 && addgroup -S -g 10001 mote \
 && adduser -S -D -H -u 10001 -G mote mote \
 && mkdir -p /data /themes /opt/mote/themes-seed \
 && chown -R mote:mote /data /themes

COPY --from=build /out/mote /usr/local/bin/mote
COPY --from=build /out/themes-seed /opt/mote/themes-seed
COPY --chmod=0755 scripts/docker-entrypoint.sh /usr/local/bin/docker-entrypoint.sh

ENV MOTE_DATA_DIR=/data \
    MOTE_THEMES_DIR=/themes \
    MOTE_LISTEN=:8787

USER mote
WORKDIR /data
VOLUME ["/data", "/themes"]
EXPOSE 8787

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD wget -q -O /dev/null http://127.0.0.1:8787/healthz || exit 1

ENTRYPOINT ["docker-entrypoint.sh"]
CMD ["mote"]
