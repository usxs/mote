#!/usr/bin/env bash
# Refuse to publish obvious secrets. This is a guardrail, not a replacement for
# reviewing the diff.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

MODE="${1:-working}"
FAIL=0
FILES=()

if [ "$MODE" = "--staged" ]; then
  while IFS= read -r file; do
    [ -n "$file" ] && FILES+=("$file")
  done < <(git diff --cached --name-only)
else
  while IFS= read -r file; do
    [ -n "$file" ] && FILES+=("$file")
  done < <(git status --porcelain | sed -E 's/^...//' | sed 's/.* -> //')
fi

bad_name() {
  case "$1" in
    .env.example|.env.deploy.example|.env.sample) return 1 ;;
    .env|.env.*|*.pem|*.key|id_rsa*|id_ed25519*|id_ecdsa*|.deploy/*|.wrangler/*|frontend/assets/config.js|frontend/config.js) return 0 ;;
  esac
  return 1
}

if [ "${#FILES[@]}" -gt 0 ]; then
  for file in "${FILES[@]}"; do
    [ -f "$file" ] || continue
    if bad_name "$file"; then
      echo "发现不应提交的敏感/本地文件：$file" >&2
      FAIL=1
      continue
    fi
    if grep -IqE -- '-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----|CLOUDFLARE_API_TOKEN[[:space:]]*=[[:space:]]*[^[:space:]]{20,}|ghp_[A-Za-z0-9]{30,}|github_pat_[A-Za-z0-9_]{30,}|AKIA[0-9A-Z]{16}' "$file"; then
      echo "文件中发现疑似密钥：$file" >&2
      grep -InE -- '-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----|CLOUDFLARE_API_TOKEN[[:space:]]*=[[:space:]]*[^[:space:]]{20,}|ghp_[A-Za-z0-9]{30,}|github_pat_[A-Za-z0-9_]{30,}|AKIA[0-9A-Z]{16}' "$file" >&2 || true
      FAIL=1
    fi
  done
fi

if [ "$MODE" = "--staged" ]; then
  DIFF="$(git diff --cached -U0 -- .)"
else
  DIFF="$(git diff -U0 -- .)"
fi
if printf '%s' "$DIFF" | grep -qE -- '^\+.*(-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----|CLOUDFLARE_API_TOKEN[[:space:]]*=[[:space:]]*[^[:space:]]{20,}|ghp_[A-Za-z0-9]{30,}|github_pat_[A-Za-z0-9_]{30,}|AKIA[0-9A-Z]{16})'; then
  echo "新增内容中发现疑似密钥，请先移除。" >&2
  FAIL=1
fi

if [ "$FAIL" -ne 0 ]; then
  echo "已阻止发布。请把密钥放到 .env.deploy 或 CI secrets，不要提交到 git。" >&2
  exit 1
fi
echo "敏感信息扫描通过（${MODE}）。"
