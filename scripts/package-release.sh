#!/usr/bin/env bash
# Build local, installable Mote release artifacts.
#
# Usage:
#   scripts/package-release.sh [version]
#   MOTE_VERSION=v0.8.0 scripts/package-release.sh
#
# Outputs to dist/release-<version>/:
#   *.tar.gz                 Linux amd64/arm64 offline installer bundles
#   raw/mote-<os>-<arch>     standalone binaries for every release platform
#   <theme>-<version>.zip    installable packages for local themes/
#   SHA256SUMS
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

VERSION="${1:-${MOTE_VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}}"
case "$VERSION" in
  v*) ;;
  *) VERSION="v${VERSION}" ;;
esac
COMMIT="$(git rev-parse --short HEAD 2>/dev/null || echo unknown)"
DATE="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
OUT="${MOTE_DIST_DIR:-${ROOT}/dist/release-${VERSION#v}}"
RAW="${OUT}/raw"
LDFLAGS="-s -w \
  -X github.com/usxs/mote/internal/version.Version=${VERSION} \
  -X github.com/usxs/mote/internal/version.Commit=${COMMIT} \
  -X github.com/usxs/mote/internal/version.BuildDate=${DATE}"

rm -rf "$OUT"
mkdir -p "$RAW"

build() {
  local goos=$1 goarch=$2 ext="" name
  name="mote-${goos}-${goarch}"
  if [ "$goos" = "windows" ]; then
    ext=".exe"
    name="${name}.exe"
  fi
  printf '  %-28s' "$name"
  CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" \
    go build -trimpath -ldflags "$LDFLAGS" -o "${RAW}/${name}" ./cmd/mote
  printf 'ok\n'
}

echo "==> Version ${VERSION} (${COMMIT})"
echo "==> Build binaries"
for target in linux/amd64 linux/arm64 darwin/arm64 darwin/amd64 windows/amd64; do
  build "${target%/*}" "${target#*/}"
done

THEME_DIRS=()
if [ -d themes ]; then
  for dir in themes/*/; do
    [ -f "${dir}theme.json" ] || continue
    THEME_DIRS+=("${dir%/}")
  done
fi

if [ "${#THEME_DIRS[@]}" -gt 0 ]; then
  echo "==> Build local theme packages"
  for dir in "${THEME_DIRS[@]}"; do
    theme_id="$(basename "$dir")"
    theme_version="$(sed -n 's/^[[:space:]]*"version":[[:space:]]*"\([^"]*\)".*/\1/p' "${dir}/theme.json" | head -n 1)"
    theme_version="${theme_version:-dev}"
    theme_zip="${OUT}/${theme_id}-${theme_version}.zip"
    (
      cd "$dir"
      zip -q -r "$theme_zip" . -x '*.DS_Store'
    )
    printf '  %-40s ok\n' "$(basename "$theme_zip")"
  done
else
  echo "==> No local themes found; skipping theme packages"
fi

echo "==> Build offline Linux installer bundles"
for arch in amd64 arm64; do
  name="mote-${VERSION#v}-linux-${arch}"
  dir="${OUT}/${name}"
  mkdir -p "$dir"
  cp "${RAW}/mote-linux-${arch}" "${dir}/mote-linux-${arch}"
  cp scripts/install.sh "${dir}/install.sh"
  if [ "${#THEME_DIRS[@]}" -gt 0 ]; then
    mkdir -p "${dir}/themes"
    for theme in "${THEME_DIRS[@]}"; do
      cp -R "$theme" "${dir}/themes/"
    done
  fi
  {
    cat <<EOF
Mote ${VERSION} (linux/${arch})

离线安装：
  tar xzf ${name}.tar.gz
  cd ${name}
  sudo bash install.sh

安装脚本会优先使用同目录的 mote-linux-${arch}。默认安装到 /opt/mote，
数据在 /var/lib/mote。安装完成后访问 http://<服务器地址>:8787/ 并完成初始化。
EOF
    if [ "${#THEME_DIRS[@]}" -gt 0 ]; then
      echo "包内的 themes/ 目录会在首次安装时复制到主题目录，不会覆盖已有主题。"
    else
      echo "此离线包不包含外部主题，可在后台「系统 → 主题管理」上传安装。"
    fi
  } > "${dir}/INSTALL.txt"
  tar -C "$OUT" -czf "${OUT}/${name}.tar.gz" "$name"
  rm -rf "$dir"
  printf '  %-40s ok\n' "${name}.tar.gz"
done

echo "==> Write checksums"
(
  cd "$OUT"
  checksum_files=(raw/* ./*.tar.gz)
  for file in ./*.zip; do
    [ -e "$file" ] && checksum_files+=("$file")
  done
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "${checksum_files[@]}" > SHA256SUMS
  else
    shasum -a 256 "${checksum_files[@]}" > SHA256SUMS
  fi
)

echo
echo "Artifacts: $OUT"
ls -lh "$OUT"
