#!/usr/bin/env bash
# Build a self-contained Cloudflare Pages upload directory.
#
# Site-specific values come from environment variables, or from a local
# .env.deploy file (git-ignored). The checked-in frontend/ directory is never
# modified.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

if [ -f .env.deploy ]; then
  set -a
  # shellcheck disable=SC1091
  . ./.env.deploy
  set +a
fi

MOTE_API_BASE="${MOTE_API_BASE:-https://api.starspace.cc}"
MOTE_SITE_URL="${MOTE_SITE_URL:-https://www.starspace.cc}"
MOTE_SITE_NAME="${MOTE_SITE_NAME:-StarSpace}"
MOTE_SITE_DESCRIPTION="${MOTE_SITE_DESCRIPTION:-专注于网络基础设施、容器化部署、系统架构与日常折腾记录。}"
MOTE_API_TIMEOUT="${MOTE_API_TIMEOUT:-2500}"
MOTE_VERSION="${MOTE_VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}"
OUT="${1:-dist/pages}"

go run ./tools/pagesbundle \
  -src frontend \
  -out "$OUT" \
  -base "$MOTE_API_BASE" \
  -site-url "$MOTE_SITE_URL" \
  -site-name "$MOTE_SITE_NAME" \
  -description "$MOTE_SITE_DESCRIPTION" \
  -version "$MOTE_VERSION" \
  -api-timeout "$MOTE_API_TIMEOUT"
