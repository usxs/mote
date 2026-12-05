#!/usr/bin/env bash
# One-command local publish:
#   1. run tests and a secret scan
#   2. commit and push to GitHub
#   3. wait for the image workflow, deploy the Docker backend
#   4. refresh the offline snapshot
#   5. build and deploy the Cloudflare Pages frontend
#
# Usage:
#   ./scripts/publish.sh "feat: ..."
#   make publish MSG="feat: ..."
#
# Configure credentials in .env.deploy (git-ignored), see .env.deploy.example.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

if [ -f .env.deploy ]; then
  set -a
  # shellcheck disable=SC1091
  . ./.env.deploy
  set +a
fi

MSG="${1:-chore: publish $(date '+%Y-%m-%d %H:%M')}"
API_BASE="${MOTE_API_BASE:-https://api.starspace.cc}"
SITE_URL="${MOTE_SITE_URL:-https://www.starspace.cc}"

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

echo "== 1/5 测试与敏感信息扫描 =="
bash ./scripts/check-secrets.sh
go test ./...
go vet ./...
if command -v node >/dev/null 2>&1; then
  node --check frontend/assets/app.js
fi
git diff --check

echo "== 2/5 提交并推送 =="
git add -A
if ! git diff --cached --quiet; then
  git commit -m "$MSG"
else
  echo "没有需要提交的改动。"
fi
bash ./scripts/check-secrets.sh --staged
push_main

if [ "${MOTE_DEPLOY_BACKEND:-1}" = "1" ]; then
  echo "== 3/5 部署 Docker 后端 =="
  bash ./scripts/deploy-backend.sh
else
  echo "== 3/5 已跳过后端部署（MOTE_DEPLOY_BACKEND=0） =="
fi

if [ "${MOTE_GENERATE_SNAPSHOT:-1}" = "1" ]; then
  echo "== 4/5 更新离线快照 =="
  if make snapshot BASE="$API_BASE"; then
    if ! git diff --quiet -- frontend/snapshot.json; then
      git add frontend/snapshot.json
      git commit -m "chore: refresh offline snapshot"
      push_main
    else
      echo "快照没有变化。"
    fi
  else
    echo "警告：快照更新失败，保留旧快照并继续。" >&2
  fi
else
  echo "== 4/5 已跳过快照更新（MOTE_GENERATE_SNAPSHOT=0） =="
fi

if [ "${MOTE_DEPLOY_PAGES:-1}" = "1" ]; then
  echo "== 5/5 部署 Cloudflare Pages =="
  bash ./scripts/deploy-pages.sh
else
  echo "== 5/5 已跳过 Pages 部署（MOTE_DEPLOY_PAGES=0） =="
fi

echo "验证：$SITE_URL"
code="$(curl -fsS -o /dev/null -w '%{http_code}' --max-time 15 "$SITE_URL" 2>/dev/null || true)"
if [ "$code" = "200" ]; then
  echo "发布完成，首页 HTTP 200。"
else
  echo "发布完成，但首页检查返回 ${code:-无响应}，请在 Cloudflare/容器日志中确认。" >&2
fi
