#!/usr/bin/env bash
# Build local, installable Mote release artifacts.
#
# Usage:
#   scripts/package-release.sh [version]
#   MOTE_VERSION=v0.8.0 scripts/package-release.sh
#
# Outputs to dist/release-<version>/:
#   mote-<ver>-linux-<arch>.tar.gz           Linux amd64/arm64 offline installer bundles (with Folio theme)
#   mote-<ver>-<os>-<arch>-bundle.tar.gz     complete Linux/macOS bundles (binary + themes/folio)
#   mote-<ver>-windows-amd64-bundle.zip      complete Windows bundle (binary + themes/folio)
#   raw/mote-<os>-<arch>                     standalone binaries for every release platform
#   folio.zip                                official Mote Folio theme package
#   SHA256SUMS
#
# The official theme is resolved at build time from usxs/mote-theme-folio's
# latest stable release (no lockfile is committed). Set MOTE_THEME_VERSION to
# pin a tag, or MOTE_THEME_ZIP=/path/folio.zip to use a local package (useful
# offline). The resolved tag is injected into the binary as version.ThemeVersion.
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

THEME_VERSION="${MOTE_THEME_VERSION:-latest}"
THEME_ZIP="${MOTE_THEME_ZIP:-}"
if [ -z "$THEME_ZIP" ] && [ "$THEME_VERSION" = "latest" ]; then
  echo "==> Resolve latest official theme release"
  THEME_VERSION="$(bash scripts/fetch-theme.sh --resolve-latest)"
fi
case "$THEME_VERSION" in
  ""|latest) THEME_TAG="" ;;
  v*) THEME_TAG="$THEME_VERSION" ;;
  [0-9]*) THEME_TAG="v${THEME_VERSION}" ;;
  *) THEME_TAG="$THEME_VERSION" ;;
esac

LDFLAGS="-s -w \
  -X github.com/usxs/mote/internal/version.Version=${VERSION} \
  -X github.com/usxs/mote/internal/version.Commit=${COMMIT} \
  -X github.com/usxs/mote/internal/version.BuildDate=${DATE} \
  -X github.com/usxs/mote/internal/version.ThemeVersion=${THEME_TAG}"

rm -rf "$OUT"
mkdir -p "$RAW"
THEME_STAGE="$(mktemp -d "${TMPDIR:-/tmp}/mote-themes.XXXXXX")"
BUNDLE_STAGE="$(mktemp -d "${TMPDIR:-/tmp}/mote-bundles.XXXXXX")"
trap 'rm -rf "$THEME_STAGE" "$BUNDLE_STAGE"' EXIT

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
if [ -n "$THEME_TAG" ]; then
  echo "==> Fetch official theme ${THEME_TAG}"
else
  echo "==> Fetch official theme (unpinned)"
fi
bash scripts/fetch-theme.sh --version "$THEME_VERSION" --expect-id folio --zip "${OUT}/folio.zip" --dest "$THEME_STAGE"

THEME_DIRS=()
for dir in "${THEME_STAGE}"/*/; do
  [ -f "${dir}theme.json" ] || continue
  THEME_DIRS+=("${dir%/}")
done
[ "${#THEME_DIRS[@]}" -gt 0 ] || { echo "No theme was fetched" >&2; exit 1; }
FOLIO_DIR="${THEME_STAGE}/folio"
if [ ! -f "${FOLIO_DIR}/theme.json" ]; then
  echo "Fetched theme package is missing folio/theme.json" >&2
  exit 1
fi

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
    if [ -n "$THEME_TAG" ]; then
      echo "包内的 themes/ 目录（官方主题 ${THEME_TAG}）会在首次安装时复制到主题目录，不会覆盖已有主题。"
    else
      echo "包内的 themes/ 目录会在首次安装时复制到主题目录，不会覆盖已有主题。"
    fi
    echo "升级 Mote 不会覆盖已有主题，可在后台「系统 → 主题管理」中更新。"
  } > "${dir}/INSTALL.txt"
  tar -C "$OUT" -czf "${OUT}/${name}.tar.gz" "$name"
  rm -rf "$dir"
  printf '  %-40s ok\n' "${name}.tar.gz"
done

echo "==> Build complete platform bundles"
for target in linux/amd64 linux/arm64 darwin/arm64 darwin/amd64 windows/amd64; do
  goos="${target%/*}"
  goarch="${target#*/}"
  ext=""
  if [ "$goos" = "windows" ]; then ext=".exe"; fi
  name="mote-${VERSION#v}-${goos}-${goarch}-bundle"
  dir="${BUNDLE_STAGE}/${name}"
  mkdir -p "${dir}/themes"
  cp "${RAW}/mote-${goos}-${goarch}${ext}" "${dir}/mote${ext}"
  chmod +x "${dir}/mote${ext}"
  cp -R "$FOLIO_DIR" "${dir}/themes/folio"
  {
    echo "Mote ${VERSION#v} (${goos}/${goarch})"
    echo
    cat <<'EOF'
启动 / Start:
  运行二进制 ./mote（Windows 为 mote.exe）
  Run the binary: ./mote (Windows: mote.exe)
  访问 http://localhost:8787/setup 完成初始化向导
  Open http://localhost:8787/setup to finish the setup wizard.

升级 / Upgrade:
  只替换二进制，保留 themes/ 与数据目录。
  Replace only the binary; keep themes/ and your data directory.

主题 / Theme:
EOF
    if [ -n "$THEME_TAG" ]; then
      echo "  已包含官方主题 themes/folio/（${THEME_TAG}）。"
      echo "  Includes the official Folio theme at themes/folio/ (${THEME_TAG})."
    else
      echo "  已包含官方主题 themes/folio/。"
      echo "  Includes the official Folio theme at themes/folio/."
    fi
    cat <<'EOF'
  升级 Mote 不会覆盖已有主题；请在后台「系统 → 主题管理」中更新主题。
  Upgrading Mote does not overwrite existing themes; update them from Admin → Themes.
EOF
  } > "${dir}/README.txt"
  if [ "$goos" = "windows" ]; then
    if command -v zip >/dev/null 2>&1; then
      (cd "$BUNDLE_STAGE" && zip -qr "${OUT}/${name}.zip" "$name")
    else
      python3 - "$BUNDLE_STAGE" "$name" "${OUT}/${name}.zip" <<'PY'
import os, sys, zipfile
root, name, out = sys.argv[1], sys.argv[2], sys.argv[3]
base = os.path.join(root, name)
with zipfile.ZipFile(out, "w", zipfile.ZIP_DEFLATED) as zf:
    for dirpath, _, filenames in os.walk(base):
        for filename in sorted(filenames):
            path = os.path.join(dirpath, filename)
            zf.write(path, os.path.join(name, os.path.relpath(path, base)))
PY
    fi
    printf '  %-52s ok\n' "${name}.zip"
  else
    tar -C "$BUNDLE_STAGE" -czf "${OUT}/${name}.tar.gz" "$name"
    printf '  %-52s ok\n' "${name}.tar.gz"
  fi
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
