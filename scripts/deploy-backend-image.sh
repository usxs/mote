#!/usr/bin/env bash
# Pull the image built for the current git commit and recreate the remote Mote
# container over SSH.
#
# The image is built by .github/workflows/image.yml on every push to main. This
# script waits for ghcr.io/usxs/mote:sha-<commit> to appear, then redeploys.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

if [ -f .env.deploy ]; then
  set -a
  # shellcheck disable=SC1091
  . ./.env.deploy
  set +a
fi

HOST="${MOTE_SSH_HOST:-192.168.100.1}"
USER="${MOTE_SSH_USER:-root}"
PORT="${MOTE_SSH_PORT:-22}"
KEY="${MOTE_SSH_KEY:-}"
DIR="${MOTE_DIR:-}"
WAIT="${MOTE_IMAGE_WAIT:-600}"
BATCH="${MOTE_SSH_BATCH_MODE:-yes}"
SHA="$(git rev-parse HEAD)"
IMAGE="${MOTE_IMAGE:-ghcr.io/usxs/mote:sha-$SHA}"
SITE_URL="${MOTE_SITE_URL:-https://www.example.com}"
HEALTH_URL="${MOTE_HEALTH_URL:-${SITE_URL%/}/healthz}"
VERSION_URL="${MOTE_VERSION_URL:-${SITE_URL%/}/api/v1/version}"

SSH_OPTS=(-p "$PORT" -o "BatchMode=$BATCH" -o ConnectTimeout=10 -o ServerAliveInterval=15)
if [ -n "$KEY" ]; then
  SSH_OPTS+=(-i "$KEY" -o IdentitiesOnly=yes)
fi

remote() {
  ssh "${SSH_OPTS[@]}" "$USER@$HOST" "$*"
}

echo "检查远程主机 $USER@$HOST:$PORT"
if ! remote "command -v docker >/dev/null 2>&1"; then
  echo "远程主机没有 docker，或 SSH 无权执行。" >&2
  exit 1
fi

if remote "docker compose version >/dev/null 2>&1"; then
  COMPOSE="docker compose"
elif remote "docker-compose version >/dev/null 2>&1"; then
  COMPOSE="docker-compose"
else
  echo "远程主机没有 Docker Compose v2。" >&2
  exit 1
fi

if [ -z "$DIR" ]; then
  DIR="$(remote "docker inspect -f '{{ index .Config.Labels \"com.docker.compose.project.working_dir\" }}' mote 2>/dev/null || true" | tr -d '\r' | head -n 1)"
fi
if [ -z "$DIR" ]; then
  echo "无法自动定位 docker-compose 目录。请在 .env.deploy 设置 MOTE_DIR=/path/to/mote。" >&2
  exit 1
fi
echo "Compose 目录：$DIR"

echo "等待镜像 ${IMAGE}（最多 ${WAIT}s）"
deadline=$(( $(date +%s) + WAIT ))
while :; do
  if remote "docker pull '$IMAGE'"; then
    break
  fi
  if [ "$(date +%s)" -ge "$deadline" ]; then
    echo "等待镜像超时。请检查 GitHub Actions 的 image workflow 是否成功。" >&2
    exit 1
  fi
  sleep 10
done

echo "重建容器"
remote "set -e; cd '$DIR'; docker tag '$IMAGE' ghcr.io/usxs/mote:latest; $COMPOSE up -d --force-recreate; docker image prune -f >/dev/null 2>&1 || true"

echo "健康检查：$HEALTH_URL"
ok=0
for _ in $(seq 1 30); do
  if curl -fsS --max-time 5 "$HEALTH_URL" >/dev/null 2>&1; then
    ok=1
    break
  fi
  sleep 3
done
if [ "$ok" -ne 1 ]; then
  echo "健康检查失败。请登录主机查看：docker logs --tail 100 mote" >&2
  exit 1
fi

short="$(git rev-parse --short HEAD)"
body="$(curl -fsS --max-time 10 "$VERSION_URL" 2>/dev/null || true)"
case "$body" in
  *"$short"*) echo "版本校验通过：$short" ;;
  *) echo "提示：未能从 $VERSION_URL 确认 commit $short，请手动核对后台版本。" ;;
esac

echo "后端部署完成。"
