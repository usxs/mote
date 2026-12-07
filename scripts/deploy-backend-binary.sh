#!/usr/bin/env bash
# Deploy the Mote backend to a small Docker host by uploading a Linux binary
# and building a replacement image on the host.
#
# This mode is for hosts that already keep a base Mote image locally and use
# the "copy a new binary over the old one" update pattern. It does not need a
# registry, GHCR login, or a Docker socket exposed over the network.
#
# Configure in .env.deploy (git-ignored):
#   MOTE_DEPLOY_MODE=binary
#   MOTE_BASE_IMAGE=mote:0.4.6
#   MOTE_REMOTE_DATA_DIR=/mnt/nvme0n1-4/mote/data
#   MOTE_SSH_KEY=/absolute/path/to/deploy_key
#
# The old compose file is kept next to docker-compose.yml, and the script
# restores it automatically when the health check fails.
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
DIR="${MOTE_DIR:-/opt/mote}"
BATCH="${MOTE_SSH_BATCH_MODE:-yes}"
BASE_IMAGE="${MOTE_BASE_IMAGE:-mote:0.4.6}"
VERSION="${MOTE_VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}"
VERSION="${VERSION#v}"
COMMIT="${MOTE_COMMIT:-$(git rev-parse --short HEAD)}"
IMAGE="mote:${VERSION}-${COMMIT}"
ARCH="${MOTE_TARGET_ARCH:-auto}"
DATA_DIR="${MOTE_REMOTE_DATA_DIR:-}"
BACKUP_DIR="${MOTE_REMOTE_BACKUP_DIR:-${DIR}/backups}"
SITE_URL="${MOTE_SITE_URL:-https://www.example.com}"
HEALTH_URL="${MOTE_HEALTH_URL:-${SITE_URL%/}/healthz}"
VERSION_URL="${MOTE_VERSION_URL:-${SITE_URL%/}/api/v1/version}"
SSH_BATCH="$BATCH"

SSH_OPTS=(-p "$PORT" -o "BatchMode=$BATCH" -o ConnectTimeout=10 -o ServerAliveInterval=15)
SCP_OPTS=(-P "$PORT" -o "BatchMode=$BATCH" -o ConnectTimeout=10)
if [ -n "$KEY" ]; then
  SSH_OPTS+=(-i "$KEY" -o IdentitiesOnly=yes)
  SCP_OPTS+=(-i "$KEY" -o IdentitiesOnly=yes)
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

if ! remote "test -f '$DIR/docker-compose.yml'"; then
  echo "找不到 $DIR/docker-compose.yml，请检查 MOTE_DIR。" >&2
  exit 1
fi

if [ "$ARCH" = "auto" ]; then
  machine="$(remote "uname -m" | tr -d '\r' | head -n 1)"
  case "$machine" in
    x86_64|amd64) ARCH=amd64 ;;
    aarch64|arm64) ARCH=arm64 ;;
    *)
      echo "不支持的远程架构：$machine（可用 MOTE_TARGET_ARCH 指定）" >&2
      exit 1
      ;;
  esac
fi

echo "构建 linux/$ARCH 二进制：v$VERSION ($COMMIT)"
mkdir -p dist
BIN="dist/mote-linux-$ARCH"
BUILD_DATE="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
CGO_ENABLED=0 GOOS=linux GOARCH="$ARCH" go build -trimpath \
  -ldflags "-s -w -X github.com/usxs/mote/internal/version.Version=$VERSION -X github.com/usxs/mote/internal/version.Commit=$COMMIT -X github.com/usxs/mote/internal/version.BuildDate=$BUILD_DATE" \
  -o "$BIN" ./cmd/mote

if [ -n "$DATA_DIR" ]; then
  STAMP="$(date +%Y%m%d-%H%M%S)"
  echo "备份远程数据：$DATA_DIR -> $BACKUP_DIR/data-$COMMIT-$STAMP.tgz"
  remote "set -e; umask 077; mkdir -p '$BACKUP_DIR'; tar -czf '$BACKUP_DIR/data-$COMMIT-$STAMP.tgz' -C '$DATA_DIR' .; cp '$DIR/docker-compose.yml' '$BACKUP_DIR/docker-compose-$COMMIT.yml'"
fi

echo "上传二进制到 $DIR/mote-$COMMIT"
scp "${SCP_OPTS[@]}" "$BIN" "$USER@$HOST:$DIR/mote-$COMMIT"

old_image="$(remote "awk '/^[[:space:]]*image:/{print \$2; exit}' '$DIR/docker-compose.yml'" | tr -d '\r' | head -n 1)"
if [ -z "$old_image" ]; then
  echo "无法读取旧的 compose image。" >&2
  exit 1
fi
echo "旧镜像：$old_image -> 新镜像：$IMAGE"

rollback() {
  echo "部署失败，回滚到 $old_image" >&2
  remote "set -e; cd '$DIR'; cp 'docker-compose.yml.bak-$COMMIT' docker-compose.yml; $COMPOSE up -d --force-recreate" || true
}

if ! remote "set -e; cd '$DIR'; cat > Dockerfile.mote-update <<'DOCKERFILE'
FROM $BASE_IMAGE
COPY mote-$COMMIT /usr/local/bin/mote
DOCKERFILE
docker build -f Dockerfile.mote-update -t '$IMAGE' .
cp docker-compose.yml 'docker-compose.yml.bak-$COMMIT'
sed -i 's|^\([[:space:]]*image:\).*|\1 $IMAGE|' docker-compose.yml
$COMPOSE up -d --force-recreate"; then
  rollback
  exit 1
fi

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
  echo "健康检查失败。容器日志：docker logs --tail 100 mote" >&2
  rollback
  exit 1
fi

echo "版本校验：$VERSION_URL"
ok=0
for _ in $(seq 1 20); do
  body="$(curl -fsS --max-time 10 "$VERSION_URL" 2>/dev/null || true)"
  case "$body" in
    *"$COMMIT"*) ok=1; break ;;
  esac
  sleep 2
done
if [ "$ok" -ne 1 ]; then
  echo "版本接口未返回 commit ${COMMIT}，回滚。" >&2
  rollback
  exit 1
fi
echo "版本校验通过：${COMMIT}"

echo "后端部署完成：$IMAGE"
