#!/usr/bin/env bash
# Deploy dist/pages to the Cloudflare Pages project with Wrangler.
#
# Required in .env.deploy (or the environment):
#   CLOUDFLARE_API_TOKEN   Account -> Cloudflare Pages -> Edit
#   CLOUDFLARE_ACCOUNT_ID  Cloudflare account ID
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

if [ -z "${CLOUDFLARE_API_TOKEN:-}" ] && command -v security >/dev/null 2>&1; then
  CLOUDFLARE_API_TOKEN="$(security find-generic-password -s mote-cloudflare-pages -a token -w 2>/dev/null || true)"
  export CLOUDFLARE_API_TOKEN
fi

if [ -z "${CLOUDFLARE_ACCOUNT_ID:-}" ] && command -v security >/dev/null 2>&1; then
  CLOUDFLARE_ACCOUNT_ID="$(security find-generic-password -s mote-cloudflare-pages -a account_id -w 2>/dev/null || true)"
  export CLOUDFLARE_ACCOUNT_ID
fi

MOTE_PAGES_PROJECT="${MOTE_PAGES_PROJECT:-starspace}"
MOTE_PAGES_BRANCH="${MOTE_PAGES_BRANCH:-main}"

if [ "${CLOUDFLARE_ACCOUNT_ID:-}" = "your-cloudflare-account-id" ]; then
  unset CLOUDFLARE_ACCOUNT_ID
fi

if command -v wrangler >/dev/null 2>&1; then
  WRANGLER=(wrangler)
else
  WRANGLER=(npx --yes wrangler@4)
fi

if [ -z "${CLOUDFLARE_API_TOKEN:-}" ]; then
  WHOAMI="$("${WRANGLER[@]}" whoami 2>&1 || true)"
  case "$WHOAMI" in
    *"not authenticated"*)
      echo "缺少 CLOUDFLARE_API_TOKEN，且 Wrangler 尚未登录。" >&2
      echo "任选其一：创建 Account -> Cloudflare Pages -> Edit 的 API Token 写入 .env.deploy；或运行 npx wrangler login。" >&2
      exit 1
      ;;
  esac
  echo "使用 Wrangler OAuth 登录状态部署。"
elif [ -z "${CLOUDFLARE_ACCOUNT_ID:-}" ] || [ "${CLOUDFLARE_ACCOUNT_ID}" = "your-cloudflare-account-id" ]; then
  echo "缺少 CLOUDFLARE_ACCOUNT_ID。" >&2
  exit 1
fi

bash ./scripts/pages-build.sh "$ROOT/dist/pages"

echo "部署 $ROOT/dist/pages -> Pages 项目 $MOTE_PAGES_PROJECT ($MOTE_PAGES_BRANCH)"
# Run from the output directory so Wrangler also picks up functions/.
(
  cd "$ROOT/dist/pages"
  "${WRANGLER[@]}" pages deploy . \
    --project-name "$MOTE_PAGES_PROJECT" \
    --branch "$MOTE_PAGES_BRANCH" \
    --commit-dirty=true
)
