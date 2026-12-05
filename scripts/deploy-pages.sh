#!/usr/bin/env bash
# Deploy dist/pages to the Cloudflare Pages project with Wrangler.
#
# Required in .env.deploy (or the environment):
#   CLOUDFLARE_API_TOKEN   Account -> Cloudflare Pages -> Edit
#   CLOUDFLARE_ACCOUNT_ID  Cloudflare account ID
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

if [ -f .env.deploy ]; then
  set -a
  # shellcheck disable=SC1091
  . ./.env.deploy
  set +a
fi

MOTE_PAGES_PROJECT="${MOTE_PAGES_PROJECT:-starspace}"
MOTE_PAGES_BRANCH="${MOTE_PAGES_BRANCH:-main}"

if [ -z "${CLOUDFLARE_API_TOKEN:-}" ]; then
  echo "缺少 CLOUDFLARE_API_TOKEN。请创建 Account -> Cloudflare Pages -> Edit 的 API Token，并写入 .env.deploy。" >&2
  exit 1
fi
if [ -z "${CLOUDFLARE_ACCOUNT_ID:-}" ]; then
  echo "缺少 CLOUDFLARE_ACCOUNT_ID。" >&2
  exit 1
fi

bash ./scripts/pages-build.sh "$ROOT/dist/pages"

if command -v wrangler >/dev/null 2>&1; then
  WRANGLER=(wrangler)
else
  WRANGLER=(npx --yes wrangler@4)
fi

echo "部署 $ROOT/dist/pages -> Pages 项目 $MOTE_PAGES_PROJECT ($MOTE_PAGES_BRANCH)"
"${WRANGLER[@]}" pages deploy "$ROOT/dist/pages" \
  --project-name "$MOTE_PAGES_PROJECT" \
  --branch "$MOTE_PAGES_BRANCH" \
  --commit-dirty=true
