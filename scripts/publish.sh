#!/usr/bin/env bash
# One-command local publish:
#   1. run tests and a secret scan
#   2. commit and push to GitHub
#   3. deploy the backend
#   4. verify the public site
#
# The tracked offline snapshot is a sanitized placeholder and is never
# refreshed from production here. Build a private snapshot separately when
# your deployment needs one.
#
# Usage:
#   ./scripts/publish.sh "feat: ..."
#   make publish MSG="feat: ..."
#
# Configure credentials in .env.deploy (git-ignored), see .env.deploy.example.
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

MSG="${1:-chore: publish $(date '+%Y-%m-%d %H:%M')}"
SITE_URL="${MOTE_SITE_URL:-https://www.example.com}"

push_main() {
  if git push origin main; then
    return 0
  fi
  local repo_path
  repo_path="$(git remote get-url origin | sed -n 's#^git@github.com:##p')"
  if [ -z "$repo_path" ]; then
    echo "无法推导 GitHub 仓库路径，请检查 origin。" >&2
    return 1
  fi
  echo "默认 SSH 失败，改用 GitHub SSH 443 ..." >&2
  git push "ssh://git@ssh.github.com:443/$repo_path" main
}

echo "== 1/4 测试与敏感信息扫描 =="
bash ./scripts/check-secrets.sh
go test ./...
go vet ./...
if command -v node >/dev/null 2>&1; then
  node --check frontend/assets/app.js
fi
git diff --check

echo "== 2/4 提交并推送 =="
git add -A
if ! git diff --cached --quiet; then
  git commit -m "$MSG"
else
  echo "没有需要提交的改动。"
fi
bash ./scripts/check-secrets.sh --staged
push_main

if [ "${MOTE_DEPLOY_BACKEND:-1}" = "1" ]; then
  echo "== 3/4 部署后端 =="
  bash ./scripts/deploy-backend.sh
else
  echo "== 3/4 已跳过后端部署（MOTE_DEPLOY_BACKEND=0） =="
fi

echo "== 4/4 验证 $SITE_URL =="
code="$(curl -fsS -o /dev/null -w '%{http_code}' --max-time 15 "$SITE_URL/" 2>/dev/null || true)"
if [ "$code" = "200" ]; then
  echo "发布完成，首页 HTTP 200。"
else
  echo "发布完成，但首页检查返回 ${code:-无响应}，请在 Cloudflare/容器日志中确认。" >&2
fi
