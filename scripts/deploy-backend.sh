#!/usr/bin/env bash
# Choose the backend deployment transport.
#
#   MOTE_DEPLOY_MODE=image   pull a GHCR image built by GitHub Actions (default)
#   MOTE_DEPLOY_MODE=binary  upload a Linux binary and rebuild the image remotely
#
# Set MOTE_DEPLOY_MODE in .env.deploy (git-ignored).
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

if [ -f "${MOTE_DEPLOY_CONFIG:-$HOME/.config/mote/deploy.conf}" ]; then
  set -a
  # shellcheck disable=SC1091
  . "${MOTE_DEPLOY_CONFIG:-$HOME/.config/mote/deploy.conf}"
  set +a
fi

if [ -f .env.deploy ]; then
  set -a
  # shellcheck disable=SC1091
  . ./.env.deploy
  set +a
fi

MODE="${MOTE_DEPLOY_MODE:-image}"
case "$MODE" in
  image)
    exec bash "$ROOT/scripts/deploy-backend-image.sh"
    ;;
  binary)
    exec bash "$ROOT/scripts/deploy-backend-binary.sh"
    ;;
  *)
    echo "未知 MOTE_DEPLOY_MODE=$MODE（可选 image 或 binary）" >&2
    exit 1
    ;;
esac
