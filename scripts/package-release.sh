#!/usr/bin/env bash
# Build local, installable Mote release artifacts.
#
# Usage:
#   scripts/package-release.sh [version]
#   MOTE_VERSION=v0.8.0 scripts/package-release.sh
#
# Outputs to dist/release-<version>/:
#   *.tar.gz                 Linux amd64/arm64 offline installer bundles (with Folio theme)
#   raw/mote-<os>-<arch>     standalone binaries for every release platform
#   folio.zip                official Mote Folio theme package
#   SHA256SUMS
#
# The official theme is fetched from usxs/mote-theme-folio's latest release.
# Set MOTE_THEME_VERSION to pin a tag, or MOTE_THEME_ZIP=/path/folio.zip to use
# a local package (useful offline).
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
THEME_STAGE="$(mktemp -d "${TMPDIR:-/tmp}/mote-themes.XXXXXX")"
trap 'rm -rf "$THEME_STAGE"' EXIT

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
echo "==> Fetch official theme"
bash scripts/fetch-theme.sh --zip "${OUT}/folio.zip" --dest "$THEME_STAGE"

THEME_DIRS=()
for dir in "${THEME_STAGE}"/*/; do
  [ -f "${dir}theme.json" ] || continue
  THEME_DIRS+=("${dir%/}")
done
[ "${#THEME_DIRS[@]}" -gt 0 ] || { echo "No theme was fetched" >&2; exit 1; }

echo "==> Build binaries"
for target in linux/amd64 linux/arm64 darwin/arm64 darwin/amd64 windows/amd64; do
  build "${target%/*}" "${target#*/}"
done

echo "==> Build offline Linux installer bundles"
for arch in amd64 arm64; do
  name="mote-${VERSION#v}-linux-${arch}"
  dir="${OUT}/${name}"
  mkdir -p "$dir"
  cp "${RAW}/mote-linux-${arch}" "${dir}/mote-linux-${arch}"
  cp scripts/install.sh "${dir}/install.sh"
  mkdir -p "${dir}/themes"
  for theme in "${THEME_DIRS[@]}"; do
    cp -R "$theme" "${dir}/themes/"
  done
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
    echo "包内的 themes/ 目录会在首次安装时复制到主题目录，不会覆盖已有主题。"
  } > "${dir}/INSTALL.txt"
  tar -C "$OUT" -czf "${OUT}/${name}.tar.gz" "$name"
  rm -rf "$dir"
  printf '  %-40s ok\n' "${name}.tar.gz"
done

echo "==> Write checksums"
(
  cd "$OUT"
  checksum_files=(raw/* ./*.tar.gz ./*.zip)
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "${checksum_files[@]}" > SHA256SUMS
  else
    shasum -a 256 "${checksum_files[@]}" > SHA256SUMS
  fi
)

echo
echo "Artifacts: $OUT"
ls -lh "$OUT"
