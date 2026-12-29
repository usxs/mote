#!/usr/bin/env bash
# Download an official theme release zip and extract it into a themes directory.
#
# Usage:
#   scripts/fetch-theme.sh [options]
#
# Options:
#   --dest DIR          extract to DIR/<theme-id> (default: ./themes)
#   --zip FILE          also keep a copy of the downloaded zip at FILE
#   --no-extract        only download the zip (requires --zip)
#   --version TAG       release tag such as v1.0.0 (default: latest)
#   --repo OWNER/REPO   GitHub repository (default: usxs/mote-theme-folio)
#   --asset NAME        release asset name (default: folio.zip)
#   --file PATH         use a local zip instead of downloading
#   --sha256 HEX        verify the zip SHA-256 (also MOTE_THEME_SHA256)
#   --expect-id ID      require theme.json's id to match ID
#   --resolve-latest    print the latest stable theme release tag and exit
#
# Environment:
#   MOTE_THEME_REPO, MOTE_THEME_VERSION, MOTE_THEME_ASSET, MOTE_THEME_ZIP
#   MOTE_THEME_SHA256   expected zip SHA-256 (optional)
#   MOTE_PROXIES        space-separated GitHub proxy prefixes
#   GITHUB_TOKEN / GH_TOKEN  optional token for --resolve-latest API calls
set -euo pipefail

REPO="${MOTE_THEME_REPO:-usxs/mote-theme-folio}"
VERSION="${MOTE_THEME_VERSION:-latest}"
ASSET="${MOTE_THEME_ASSET:-folio.zip}"
LOCAL_ZIP="${MOTE_THEME_ZIP:-}"
SHA256="${MOTE_THEME_SHA256:-}"
EXPECT_ID=""
RESOLVE_LATEST=0
DEST="themes"
ZIP_OUT=""
EXTRACT=1
DEST_SET=0

die() { printf 'fetch-theme: %s\n' "$*" >&2; exit 1; }
info() { printf '==> %s\n' "$*" >&2; }

resolve_latest_tag() {
  local api tmp token tag
  api="https://api.github.com/repos/${REPO}/releases/latest"
  tmp="$(mktemp "${TMPDIR:-/tmp}/mote-theme-release.XXXXXX")"
  token="${GITHUB_TOKEN:-${GH_TOKEN:-}}"
  if command -v curl >/dev/null 2>&1; then
    local args=(
      -fsSL --connect-timeout 15 --retry 3 --retry-delay 2
      -H "Accept: application/vnd.github+json"
      -H "User-Agent: mote-fetch-theme"
      -H "X-GitHub-Api-Version: 2022-11-28"
    )
    if [ -n "$token" ]; then
      args+=(-H "Authorization: Bearer ${token}")
    fi
    if ! curl "${args[@]}" "$api" -o "$tmp"; then
      rm -f "$tmp"
      die "无法获取主题最新 Release 信息: $api"
    fi
  elif command -v wget >/dev/null 2>&1; then
    local wget_args=(
      -q --timeout=20 --tries=3 -O "$tmp"
      --header="Accept: application/vnd.github+json"
      --header="User-Agent: mote-fetch-theme"
      --header="X-GitHub-Api-Version: 2022-11-28"
    )
    if [ -n "$token" ]; then
      wget_args+=(--header="Authorization: Bearer ${token}")
    fi
    if ! wget "${wget_args[@]}" "$api"; then
      rm -f "$tmp"
      die "无法获取主题最新 Release 信息: $api"
    fi
  else
    die "需要 curl 或 wget 查询主题 Release 信息"
  fi
  command -v python3 >/dev/null 2>&1 || { rm -f "$tmp"; die "需要 python3 解析主题 Release 信息"; }
  tag="$(python3 - "$tmp" "$ASSET" <<'PY'
import json, re, sys
path, asset = sys.argv[1], sys.argv[2]
try:
    with open(path, encoding="utf-8") as fh:
        data = json.load(fh)
except Exception as exc:
    sys.exit(f"invalid GitHub Release response: {exc}")
if data.get("draft"):
    sys.exit("latest theme release is a draft")
if data.get("prerelease"):
    sys.exit("latest theme release is a prerelease")
tag = str(data.get("tag_name") or "")
if not re.fullmatch(r"v\d+\.\d+\.\d+", tag):
    sys.exit(f"latest theme release tag is not a stable semver tag: {tag!r}")
assets = data.get("assets") or []
if not any(isinstance(a, dict) and a.get("name") == asset for a in assets):
    sys.exit(f"theme release {tag} is missing required asset {asset}")
print(tag)
PY
)" || { rm -f "$tmp"; die "主题最新 Release 校验失败"; }
  rm -f "$tmp"
  printf '%s\n' "$tag"
}

while [ "$#" -gt 0 ]; do
  case "$1" in
    --dest)
      [ "$#" -ge 2 ] || die "--dest requires a path"
      DEST="$2"; DEST_SET=1; shift 2 ;;
    --zip)
      [ "$#" -ge 2 ] || die "--zip requires a path"
      ZIP_OUT="$2"; shift 2 ;;
    --no-extract)
      EXTRACT=0; shift ;;
    --version)
      [ "$#" -ge 2 ] || die "--version requires a tag"
      VERSION="$2"; shift 2 ;;
    --repo)
      [ "$#" -ge 2 ] || die "--repo requires owner/repo"
      REPO="$2"; shift 2 ;;
    --asset)
      [ "$#" -ge 2 ] || die "--asset requires a file name"
      ASSET="$2"; shift 2 ;;
    --file)
      [ "$#" -ge 2 ] || die "--file requires a zip path"
      LOCAL_ZIP="$2"; shift 2 ;;
    --sha256)
      [ "$#" -ge 2 ] || die "--sha256 requires a hex digest"
      SHA256="$2"; shift 2 ;;
    --expect-id)
      [ "$#" -ge 2 ] || die "--expect-id requires a theme id"
      EXPECT_ID="$2"; shift 2 ;;
    --resolve-latest)
      RESOLVE_LATEST=1; shift ;;
    -h|--help)
      awk 'NR > 1 && /^#/ { sub(/^# ?/, ""); print; next } NR > 1 { exit }' "$0"
      exit 0 ;;
    *)
      die "unknown option: $1" ;;
  esac
done

if [ "$RESOLVE_LATEST" -eq 1 ]; then
  resolve_latest_tag
  exit 0
fi

if [ "$EXTRACT" -eq 1 ] && [ "$DEST_SET" -eq 0 ] && [ -n "$ZIP_OUT" ]; then
  DEST="themes"
fi
if [ "$EXTRACT" -eq 0 ] && [ -z "$ZIP_OUT" ]; then
  die "--no-extract requires --zip"
fi
if [ "$EXTRACT" -eq 0 ] && [ -n "$EXPECT_ID" ]; then
  die "--expect-id requires extraction"
fi

fetch_url() {
  local url=$1 dest=$2
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL --connect-timeout 15 --retry 2 --retry-delay 2 "$url" -o "$dest"
  elif command -v wget >/dev/null 2>&1; then
    wget -q --timeout=20 --tries=2 -O "$dest" "$url"
  else
    die "需要 curl 或 wget 下载主题包"
  fi
}

download_zip() {
  local dest=$1
  if [ -n "$LOCAL_ZIP" ]; then
    [ -f "$LOCAL_ZIP" ] || die "本地主题包不存在: $LOCAL_ZIP"
    cp "$LOCAL_ZIP" "$dest"
    return 0
  fi
  if [ "$VERSION" = "latest" ]; then
    url="https://github.com/${REPO}/releases/latest/download/${ASSET}"
  else
    case "$VERSION" in
      v*) ;;
      *) VERSION="v${VERSION}" ;;
    esac
    url="https://github.com/${REPO}/releases/download/${VERSION}/${ASSET}"
  fi
  local proxies=()
  if [ -n "${MOTE_PROXIES+x}" ]; then
    read -r -a proxies <<< "${MOTE_PROXIES:-}"
  else
    proxies=(
      "https://ghproxy.net/"
      "https://gh-proxy.com/"
      "https://ghfast.top/"
      "https://gh.llkk.cc/"
    )
  fi
  local candidates=("$url")
  local proxy
  for proxy in "${proxies[@]}"; do
    [ -n "$proxy" ] || continue
    candidates+=("${proxy%/}/${url}")
  done
  local candidate index=0
  for candidate in "${candidates[@]}"; do
    if [ "$index" -gt 0 ]; then
      info "直连失败，尝试加速下载: $candidate"
    else
      info "下载主题 ${REPO} ${VERSION}/${ASSET}"
    fi
    rm -f "$dest"
    if fetch_url "$candidate" "$dest" && [ -s "$dest" ]; then
      return 0
    fi
    index=$((index + 1))
  done
  rm -f "$dest"
  die "主题下载失败；可用 MOTE_PROXIES 指定加速前缀，或通过 MOTE_THEME_ZIP 传入本地 folio.zip"
}

verify_sha256() {
  local file=$1 expected actual
  [ -n "$SHA256" ] || return 0
  expected="$(printf '%s' "$SHA256" | tr -d '[:space:]' | tr 'A-F' 'a-f')"
  if [ -z "$expected" ] || [ "${#expected}" -ne 64 ] || printf '%s' "$expected" | grep -Eq '[^0-9a-f]'; then
    die "无效的 --sha256 值: $SHA256"
  fi
  if command -v sha256sum >/dev/null 2>&1; then
    actual="$(sha256sum "$file" | awk '{print $1}')"
  elif command -v shasum >/dev/null 2>&1; then
    actual="$(shasum -a 256 "$file" | awk '{print $1}')"
  else
    die "设置了 --sha256，但系统缺少 sha256sum / shasum"
  fi
  if [ "$actual" != "$expected" ]; then
    die "主题包 SHA-256 校验失败（期望 ${expected}，实际 ${actual}）"
  fi
  info "主题包 SHA-256 校验通过"
}

TMP="$(mktemp -d "${TMPDIR:-/tmp}/mote-theme.XXXXXX")"
trap 'rm -rf "$TMP"' EXIT
ZIP_FILE="$TMP/theme.zip"
download_zip "$ZIP_FILE"
verify_sha256 "$ZIP_FILE"

if [ -n "$ZIP_OUT" ]; then
  mkdir -p "$(dirname "$ZIP_OUT")"
  cp "$ZIP_FILE" "$ZIP_OUT"
  info "已保存主题包: $ZIP_OUT"
fi

[ "$EXTRACT" -eq 1 ] || exit 0

if command -v python3 >/dev/null 2>&1; then
  THEME_ROOT="$(python3 - "$ZIP_FILE" "$TMP/extract" <<'PY'
import json, pathlib, re, sys, zipfile
zip_path, out_dir = sys.argv[1], pathlib.Path(sys.argv[2])
out_dir.mkdir(parents=True, exist_ok=True)
try:
    zf = zipfile.ZipFile(zip_path)
except Exception as exc:
    print(f'invalid zip: {exc}', file=sys.stderr)
    sys.exit(1)
total = 0
count = 0
with zf:
    for info in zf.infolist():
        name = info.filename
        if name.startswith('/') or '\\' in name or any(part == '..' for part in name.split('/')):
            print(f'unsafe path in theme zip: {name}', file=sys.stderr)
            sys.exit(1)
        mode = (info.external_attr >> 16) & 0o170000
        if mode == 0o120000:
            print(f'symlink not allowed in theme zip: {name}', file=sys.stderr)
            sys.exit(1)
        if info.is_dir():
            continue
        count += 1
        if count > 1000 or info.file_size > 10 << 20:
            print('theme zip exceeds size or file limits', file=sys.stderr)
            sys.exit(1)
        total += info.file_size
        if total > 80 << 20:
            print('theme zip exceeds size limits', file=sys.stderr)
            sys.exit(1)
    zf.extractall(out_dir)
candidates = []
if (out_dir / 'theme.json').is_file():
    candidates = [out_dir]
else:
    for child in out_dir.iterdir():
        if child.is_dir() and child.name != '__MACOSX' and (child / 'theme.json').is_file():
            candidates.append(child)
if len(candidates) != 1:
    print('theme zip must have theme.json at its root or in one top-level directory', file=sys.stderr)
    sys.exit(1)
root = candidates[0]
try:
    meta = json.loads((root / 'theme.json').read_text(encoding='utf-8'))
except Exception as exc:
    print(f'invalid theme.json: {exc}', file=sys.stderr)
    sys.exit(1)
theme_id = str(meta.get('id', ''))
if not re.match(r'^[a-z0-9][a-z0-9._-]{0,63}$', theme_id) or theme_id in ('.', '..'):
    print(f'invalid theme id: {theme_id!r}', file=sys.stderr)
    sys.exit(1)
if not (root / 'index.html').is_file():
    print('theme zip is missing index.html', file=sys.stderr)
    sys.exit(1)
print(root)
PY
)" || die "主题包校验/解压失败"
elif command -v unzip >/dev/null 2>&1; then
  mkdir -p "$TMP/extract"
  listing="$(unzip -Z1 "$ZIP_FILE")" || die "无法读取主题 zip"
  entry_count="$(printf '%s\n' "$listing" | sed '/^$/d' | wc -l | tr -d ' ')"
  if [ "$entry_count" -eq 0 ] || [ "$entry_count" -gt 1000 ]; then
    die "主题包文件数量异常"
  fi
  if printf '%s\n' "$listing" | grep -Eq '(^/|(^|/)\.\.(/|$)|\\)|:'; then
    die "主题包包含不安全路径"
  fi
  if ! unzip -Z -l "$ZIP_FILE" | awk '$1 ~ /^l/ { exit 2 } $1 ~ /^[-d]/ && ($4 + 0) > 10485760 { exit 3 }'; then
    die "主题包包含符号链接或超过单文件大小限制"
  fi
  total_uncompressed="$(unzip -Z -t "$ZIP_FILE" 2>/dev/null | sed -n 's/^[0-9][0-9]* files*, \([0-9][0-9]*\) bytes uncompressed.*/\1/p' | head -n 1)"
  case "$total_uncompressed" in
    ''|*[!0-9]*) die "无法校验主题包体积" ;;
  esac
  [ "$total_uncompressed" -le 83886080 ] || die "主题包解压后体积超过限制"
  unzip -q "$ZIP_FILE" -d "$TMP/extract" || die "解压主题包失败"
  unsafe_entry="$(find "$TMP/extract" \( -type l -o \( ! -type f ! -type d \) \) -print -quit)"
  [ -z "$unsafe_entry" ] || die "主题包包含不允许的文件类型"
  candidates=()
  if [ -f "$TMP/extract/theme.json" ]; then
    candidates=("$TMP/extract")
  else
    while IFS= read -r child; do
      if [ -f "$child/theme.json" ]; then
        candidates+=("$child")
      fi
    done < <(find "$TMP/extract" -mindepth 1 -maxdepth 1 -type d ! -name '__MACOSX')
  fi
  [ "${#candidates[@]}" -eq 1 ] || die "主题包根目录或唯一顶层目录中必须包含 theme.json"
  THEME_ROOT="${candidates[0]}"
else
  die "解压主题需要 python3 或 unzip"
fi

THEME_ID="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1], encoding="utf-8")).get("id",""))' "$THEME_ROOT/theme.json" 2>/dev/null || true)"
if [ -z "$THEME_ID" ]; then
  THEME_ID="$(sed -n 's/^[[:space:]]*"id":[[:space:]]*"\([^"]*\)".*/\1/p' "$THEME_ROOT/theme.json" | head -n 1)"
fi
case "$THEME_ID" in
  ""|.|..) die "主题包 theme.json 缺少有效 id" ;;
esac
if ! printf '%s' "$THEME_ID" | grep -Eq '^[a-z0-9][a-z0-9._-]{0,63}$'; then
  die "主题 id 无效: $THEME_ID"
fi
if [ -n "$EXPECT_ID" ] && [ "$THEME_ID" != "$EXPECT_ID" ]; then
  die "主题 id 不匹配: 期望 ${EXPECT_ID}，实际 ${THEME_ID}"
fi
[ -f "$THEME_ROOT/index.html" ] || die "主题包缺少 index.html"

mkdir -p "$DEST"
TARGET="${DEST%/}/${THEME_ID}"
rm -rf "$TARGET"
mv "$THEME_ROOT" "$TARGET"
info "主题已解压到: $TARGET"
