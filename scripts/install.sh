#!/usr/bin/env bash
#
# Mote installer for Linux (systemd).
#
# Interactive:
#   sudo bash scripts/install.sh
#
# After installation, run:
#   mote
#
# Non-interactive:
#   sudo bash scripts/install.sh install
#   sudo bash scripts/install.sh uninstall
#   sudo bash scripts/install.sh passwd
#   sudo bash scripts/install.sh disable-2fa
#
# Environment overrides:
#   MOTE_VERSION=v0.5.0      install a specific release (default: latest)
#   MOTE_INSTALL_DIR=/opt/mote
#   MOTE_DATA_DIR=/var/lib/mote
#   MOTE_USER=mote
#   MOTE_PORT=8787
#   MOTE_PROXIES="https://ghproxy.net/ https://gh-proxy.com/"
#   MOTE_THEME_REPO=usxs/mote-theme-folio
#   MOTE_THEME_VERSION=latest
#   MOTE_THEME_ASSET=folio.zip
#
# By default the installer fetches folio.zip from the exact same Mote Release
# as the binary being installed (including resolving the tag for
# MOTE_VERSION=latest). Set MOTE_THEME_VERSION, MOTE_THEME_REPO or
# MOTE_THEME_ASSET to override and download from the theme repository instead.
#
set -Eeuo pipefail

REPO="${MOTE_REPO:-usxs/mote}"
INSTALL_DIR="${MOTE_INSTALL_DIR:-/opt/mote}"
DATA_DIR="${MOTE_DATA_DIR:-/var/lib/mote}"
RUN_USER="${MOTE_USER:-mote}"
SERVICE="${MOTE_SERVICE_NAME:-mote}"
PORT="${MOTE_PORT:-8787}"
LISTEN="${MOTE_LISTEN:-:${PORT}}"
BIN="${INSTALL_DIR}/mote"
INSTALL_SCRIPT="${INSTALL_DIR}/install.sh"
MOTE_COMMAND="${MOTE_COMMAND:-/usr/local/bin/mote}"
THEMES_DIR="${INSTALL_DIR}/themes"
SERVICE_FILE="/etc/systemd/system/${SERVICE}.service"
VERSION="${MOTE_VERSION:-latest}"
THEME_REPO="${MOTE_THEME_REPO:-usxs/mote-theme-folio}"
THEME_VERSION="${MOTE_THEME_VERSION:-latest}"
THEME_ASSET="${MOTE_THEME_ASSET:-folio.zip}"
if [ "${MOTE_THEME_CUSTOM:-}" = "1" ] || [ -n "${MOTE_THEME_REPO:-}" ] || [ -n "${MOTE_THEME_VERSION:-}" ] || [ -n "${MOTE_THEME_ASSET:-}" ]; then
  THEME_CUSTOM=1
else
  THEME_CUSTOM=0
fi
VERSION_RESOLVED=0
EXPECTED_SHA256="${MOTE_SHA256:-}"
SCRIPT_DIR=""
if [ -n "${BASH_SOURCE[0]:-}" ] && [ -f "${BASH_SOURCE[0]}" ]; then
  SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
fi

if [ -t 1 ]; then
  C_RESET=$'\033[0m'
  C_BOLD=$'\033[1m'
  C_GREEN=$'\033[32m'
  C_YELLOW=$'\033[33m'
  C_RED=$'\033[31m'
  C_CYAN=$'\033[36m'
else
  C_RESET='' C_BOLD='' C_GREEN='' C_YELLOW='' C_RED='' C_CYAN=''
fi

info() { printf '%s==>%s %s\n' "$C_CYAN" "$C_RESET" "$*"; }
ok() { printf '%s✓%s %s\n' "$C_GREEN" "$C_RESET" "$*"; }
warn() { printf '%s!%s %s\n' "$C_YELLOW" "$C_RESET" "$*" >&2; }
die() { printf '%s✗%s %s\n' "$C_RED" "$C_RESET" "$*" >&2; exit 1; }

usage() {
  cat <<'EOF'
Mote 安装脚本（Linux + systemd）

用法:
  sudo bash scripts/install.sh [命令]

命令:
  install        安装或升级到最新版（默认）
  update         同 install
  uninstall      卸载服务（默认保留数据）
  username       修改管理员用户名
  passwd         修改管理员密码
  disable-2fa    关闭管理员两步验证
  status         查看服务状态与管理员账号
  logs           查看最近日志
  restart        重启服务
  backup         停止服务并打包数据目录
  menu           打开交互菜单

环境变量:
  MOTE_VERSION       指定版本，例如 v0.5.0；默认 latest
  MOTE_INSTALL_DIR   程序目录，默认 /opt/mote
  MOTE_DATA_DIR      数据目录，默认 /var/lib/mote
  MOTE_USER          运行用户，默认 mote
  MOTE_PORT          监听端口，默认 8787
  MOTE_PROXIES       GitHub 代理列表，空格分隔
  MOTE_SHA256        可选，下载文件的 SHA-256，用于手工校验
  MOTE_LOCAL_BINARY  可选，使用本地二进制而不是从 GitHub 下载
  MOTE_THEMES_SOURCE 可选，安装时复制该目录下尚未安装的主题
  MOTE_THEME_REPO    官方主题仓库，默认 usxs/mote-theme-folio
  MOTE_THEME_VERSION 官方主题版本；默认使用与所装 Mote Release 同期的 folio.zip
  MOTE_THEME_ASSET   官方主题 Release 资产名，默认 folio.zip
                     设置以上任一变量或 MOTE_THEME_CUSTOM=1 时改为从主题仓库下载
  MOTE_BACKUP_DIR    backup 命令的保存目录，默认 /root（不可写时用 /tmp）
  MOTE_COMMAND       快捷命令路径，默认 /usr/local/bin/mote
EOF
}

need_root() {
  if [ "$(id -u)" -eq 0 ]; then
    return 0
  fi
  if [ "${MOTE_INSTALL_REEXEC:-}" = "1" ]; then
    die "需要 root 权限"
  fi
  if [ -f "$0" ]; then
    info "需要 root 权限，正在使用 sudo 重新运行"
    exec sudo env \
      MOTE_INSTALL_REEXEC=1 \
      MOTE_REPO="$REPO" \
      MOTE_VERSION="$VERSION" \
      MOTE_INSTALL_DIR="$INSTALL_DIR" \
      MOTE_DATA_DIR="$DATA_DIR" \
      MOTE_USER="$RUN_USER" \
      MOTE_SERVICE_NAME="$SERVICE" \
      MOTE_PORT="$PORT" \
      MOTE_LISTEN="$LISTEN" \
      MOTE_PROXIES="${MOTE_PROXIES:-}" \
      MOTE_SHA256="$EXPECTED_SHA256" \
      MOTE_LOCAL_BINARY="${MOTE_LOCAL_BINARY:-}" \
      MOTE_THEMES_SOURCE="${MOTE_THEMES_SOURCE:-}" \
      MOTE_THEME_REPO="${MOTE_THEME_REPO:-}" \
      MOTE_THEME_VERSION="${MOTE_THEME_VERSION:-}" \
      MOTE_THEME_ASSET="${MOTE_THEME_ASSET:-}" \
      MOTE_THEME_CUSTOM="$THEME_CUSTOM" \
      MOTE_BACKUP_DIR="${MOTE_BACKUP_DIR:-}" \
      MOTE_COMMAND="$MOTE_COMMAND" \
      bash "$0" "$@"
  fi
  die "请使用 sudo 运行，例如: curl -fsSL <url> -o /tmp/mote-install.sh && sudo bash /tmp/mote-install.sh"
}

validate_paths() {
  case "$DATA_DIR" in
    ""|"/"|"/usr"|"/etc"|"/var"|"/home"|"/opt"|"/root") die "MOTE_DATA_DIR 不能是 $DATA_DIR" ;;
    /*) ;;
    *) die "MOTE_DATA_DIR 必须是绝对路径: $DATA_DIR" ;;
  esac
  case "$INSTALL_DIR" in
    ""|"/"|"/usr"|"/etc"|"/var"|"/home"|"/root") die "MOTE_INSTALL_DIR 不能是 $INSTALL_DIR" ;;
    /*) ;;
    *) die "MOTE_INSTALL_DIR 必须是绝对路径: $INSTALL_DIR" ;;
  esac
  case "$MOTE_COMMAND" in
    ""|"/") die "MOTE_COMMAND 不能是 $MOTE_COMMAND" ;;
    /*) ;;
    *) die "MOTE_COMMAND 必须是绝对路径: $MOTE_COMMAND" ;;
  esac
}

detect_target() {
  case "$(uname -s)" in
    Linux) ;;
    Darwin) die "此脚本面向 Linux 服务器；macOS 请从 GitHub Releases 手动下载 mote-darwin-* 并自行配置启动项" ;;
    *) die "暂不支持当前系统: $(uname -s)" ;;
  esac
  case "$(uname -m)" in
    x86_64|amd64) ARCH=amd64 ;;
    aarch64|arm64) ARCH=arm64 ;;
    *) die "暂不支持当前指令集: $(uname -m)（支持 amd64 / arm64）" ;;
  esac
  ASSET="mote-linux-${ARCH}"
  if [ "$VERSION" != "latest" ]; then
    case "$VERSION" in
      v*) ;;
      *) VERSION="v${VERSION}" ;;
    esac
  fi
}

require_systemd() {
  command -v systemctl >/dev/null 2>&1 || die "未找到 systemd。请使用 Docker 安装，或手动运行二进制。"
}

ensure_tools() {
  if ! command -v curl >/dev/null 2>&1 && ! command -v wget >/dev/null 2>&1; then
    die "需要 curl 或 wget 才能下载 Mote"
  fi
  command -v tar >/dev/null 2>&1 || die "需要 tar"
}

ensure_user() {
  if id -u "$RUN_USER" >/dev/null 2>&1; then
    RUN_GROUP="$(id -gn "$RUN_USER")"
    return 0
  fi
  local nologin
  nologin="$(command -v nologin || echo /bin/false)"
  if command -v useradd >/dev/null 2>&1; then
    useradd --system --home-dir "$DATA_DIR" --shell "$nologin" "$RUN_USER"
  elif command -v adduser >/dev/null 2>&1; then
    adduser -S -D -H -h "$DATA_DIR" -s "$nologin" "$RUN_USER"
  else
    die "无法创建运行用户 $RUN_USER，请手动创建或通过 MOTE_USER 指定已有用户"
  fi
  RUN_GROUP="$(id -gn "$RUN_USER")"
}

install_self() {
  local src="$0" resolved
  if [ ! -f "$src" ]; then
    warn "无法定位安装脚本，跳过注册快捷命令"
    return 0
  fi
  resolved="$src"
  if command -v readlink >/dev/null 2>&1; then
    resolved="$(readlink -f "$src" 2>/dev/null || printf '%s' "$src")"
  fi
  if [ "$resolved" = "$INSTALL_SCRIPT" ]; then
    chmod 0755 "$INSTALL_SCRIPT"
    return 0
  fi
  install -m 0755 "$resolved" "$INSTALL_SCRIPT"
}

install_mote_command() {
  local dir target
  dir="$(dirname "$MOTE_COMMAND")"
  mkdir -p "$dir"
  if [ -e "$MOTE_COMMAND" ] && [ ! -L "$MOTE_COMMAND" ]; then
    warn "${MOTE_COMMAND} 已存在且不是符号链接，未覆盖；可设置 MOTE_COMMAND 指定其他路径"
    return 0
  fi
  if [ -L "$MOTE_COMMAND" ]; then
    target="$(readlink "$MOTE_COMMAND" 2>/dev/null || true)"
    if [ "$target" != "$INSTALL_SCRIPT" ]; then
      warn "${MOTE_COMMAND} 已指向 ${target:-未知目标}，未覆盖；可设置 MOTE_COMMAND 指定其他路径"
      return 0
    fi
  fi
  ln -sfn "$INSTALL_SCRIPT" "$MOTE_COMMAND"
  chmod 0755 "$INSTALL_SCRIPT"
}

remove_mote_command() {
  if [ -L "$MOTE_COMMAND" ] && [ "$(readlink "$MOTE_COMMAND" 2>/dev/null || true)" = "$INSTALL_SCRIPT" ]; then
    rm -f "$MOTE_COMMAND"
  fi
  rm -f "$INSTALL_SCRIPT"
}

verify_sha256() {
  local file=$1 expected actual
  [ -n "$EXPECTED_SHA256" ] || return 0
  expected=$(printf '%s' "$EXPECTED_SHA256" | tr -d '[:space:]' | tr 'A-F' 'a-f')
  if command -v sha256sum >/dev/null 2>&1; then
    actual=$(sha256sum "$file" | awk '{print $1}')
  elif command -v shasum >/dev/null 2>&1; then
    actual=$(shasum -a 256 "$file" | awk '{print $1}')
  else
    die "设置了 MOTE_SHA256，但系统缺少 sha256sum / shasum"
  fi
  if [ "$actual" != "$expected" ]; then
    warn "SHA-256 校验失败（期望 ${expected}，实际 ${actual}）"
    return 1
  fi
  ok "SHA-256 校验通过"
}

validate_binary() {
  local file=$1 magic size
  size=$(wc -c < "$file" | tr -d ' ')
  [ "${size:-0}" -gt 1048576 ] || return 1
  magic=$(head -c 4 "$file" | od -An -tx1 | tr -d ' \n')
  [ "$magic" = "7f454c46" ] || return 1
  verify_sha256 "$file" || return 1
  chmod +x "$file"
  "$file" --version >/dev/null 2>&1
}

fetch_url() {
  local url=$1 dest=$2
  if command -v curl >/dev/null 2>&1; then
    curl -fL --connect-timeout 10 --retry 1 --retry-delay 2 --progress-bar "$url" -o "$dest"
  else
    wget -q --show-progress --timeout=15 --tries=2 -O "$dest" "$url"
  fi
}

resolve_latest_release_tag() {
  local repo=$1 tmp url tag=""
  tmp="$(mktemp "${TMPDIR:-/tmp}/mote-release.XXXXXX" 2>/dev/null || true)"
  [ -n "$tmp" ] || return 1
  url="https://api.github.com/repos/${repo}/releases/latest"
  if command -v curl >/dev/null 2>&1; then
    local args=(
      -fsSL --connect-timeout 10 --retry 1 --retry-delay 2
      -H "Accept: application/vnd.github+json"
      -H "User-Agent: mote-install"
    )
    if [ -n "${GITHUB_TOKEN:-}" ]; then
      args+=(-H "Authorization: Bearer ${GITHUB_TOKEN}")
    fi
    if ! curl "${args[@]}" "$url" -o "$tmp" 2>/dev/null; then
      rm -f "$tmp"
      tmp=""
    fi
  elif command -v wget >/dev/null 2>&1; then
    local wget_args=(
      -q --timeout=15 --tries=2 -O "$tmp"
      --header="Accept: application/vnd.github+json"
      --header="User-Agent: mote-install"
    )
    if [ -n "${GITHUB_TOKEN:-}" ]; then
      wget_args+=(--header="Authorization: Bearer ${GITHUB_TOKEN}")
    fi
    if ! wget "${wget_args[@]}" "$url" 2>/dev/null; then
      rm -f "$tmp"
      tmp=""
    fi
  fi
  if [ -n "$tmp" ] && [ -s "$tmp" ]; then
    if command -v python3 >/dev/null 2>&1; then
      tag="$(python3 -c 'import json,sys; d=json.load(open(sys.argv[1], encoding="utf-8")); print(d.get("tag_name","") if not d.get("draft") and not d.get("prerelease") else "")' "$tmp" 2>/dev/null || true)"
    else
      tag="$(sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$tmp" | head -n 1)"
    fi
  fi
  rm -f "$tmp"
  if ! printf '%s' "$tag" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$'; then
    tag=""
  fi
  if [ -z "$tag" ] && command -v curl >/dev/null 2>&1; then
    local effective
    effective="$(curl -fsSL --connect-timeout 10 --retry 1 -o /dev/null -w '%{url_effective}' "https://github.com/${repo}/releases/latest" 2>/dev/null || true)"
    tag="${effective##*/}"
    if ! printf '%s' "$tag" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$'; then
      tag=""
    fi
  fi
  [ -n "$tag" ] || return 1
  printf '%s\n' "$tag"
}

resolve_release_version() {
  if [ "$VERSION" = "latest" ] && [ "$VERSION_RESOLVED" -eq 0 ]; then
    VERSION_RESOLVED=1
    local resolved
    if resolved="$(resolve_latest_release_tag "$REPO")"; then
      VERSION="$resolved"
      info "已解析最新 Mote Release: ${VERSION}"
    else
      warn "无法解析 Mote 最新 Release 标签，继续使用 latest 下载"
    fi
  fi
}

download_mote() {
  local dest=$1
  local direct proxies proxy url
  local local_bin="${MOTE_LOCAL_BINARY:-}"
  if [ -z "$local_bin" ] && [ -n "$SCRIPT_DIR" ]; then
    local_bin="${SCRIPT_DIR}/${ASSET}"
  fi
  if [ -n "$local_bin" ] && [ -f "$local_bin" ]; then
    info "使用本地安装包 ${local_bin} ..."
    cp "$local_bin" "$dest"
    if validate_binary "$dest"; then
      ok "本地二进制校验通过"
      return 0
    fi
    warn "本地二进制不可用，回退到 GitHub 下载"
  fi
  if [ "$VERSION" = "latest" ]; then
    direct="https://github.com/${REPO}/releases/latest/download/${ASSET}"
  else
    direct="https://github.com/${REPO}/releases/download/${VERSION}/${ASSET}"
  fi
  if [ -n "${MOTE_PROXIES:-}" ]; then
    read -r -a proxies <<< "$MOTE_PROXIES"
  else
    proxies=(
      "https://ghproxy.net/"
      "https://gh-proxy.com/"
      "https://ghfast.top/"
      "https://gh.llkk.cc/"
    )
  fi
  local candidates=("$direct")
  for proxy in "${proxies[@]}"; do
    [ -n "$proxy" ] || continue
    candidates+=("${proxy%/}/${direct}")
  done
  local index=0
  for url in "${candidates[@]}"; do
    if [ "$index" -eq 0 ]; then
      info "从 GitHub 下载 ${ASSET} ..."
    else
      warn "GitHub 直连失败，尝试加速节点 ${index}/${#proxies[@]}"
      warn "加速节点为第三方服务，请确认其可信；有校验条件时建议设置 MOTE_SHA256"
      info "下载: $url"
    fi
    rm -f "$dest"
    if fetch_url "$url" "$dest" && validate_binary "$dest"; then
      ok "下载完成"
      return 0
    fi
    index=$((index + 1))
  done
  rm -f "$dest"
  return 1
}

seed_bundled_themes() {
  local source="${MOTE_THEMES_SOURCE:-}"
  if [ -z "$source" ] && [ -n "$SCRIPT_DIR" ] && [ -d "${SCRIPT_DIR}/themes" ]; then
    source="${SCRIPT_DIR}/themes"
  fi
  [ -n "$source" ] && [ -d "$source" ] || return 0
  local src name target
  for src in "$source"/*; do
    [ -d "$src" ] || continue
    name="$(basename "$src")"
    target="${THEMES_DIR}/${name}"
    if [ -e "$target" ]; then
      continue
    fi
    info "安装随包主题 ${name} ..."
    cp -R "$src" "$target"
  done
}

download_theme_zip() {
  local dest=$1 direct proxies proxy url
  if [ "$THEME_CUSTOM" -eq 0 ]; then
    if [ "$VERSION" = "latest" ]; then
      direct="https://github.com/${REPO}/releases/latest/download/folio.zip"
    else
      direct="https://github.com/${REPO}/releases/download/${VERSION}/folio.zip"
    fi
  elif [ "$THEME_VERSION" = "latest" ]; then
    direct="https://github.com/${THEME_REPO}/releases/latest/download/${THEME_ASSET}"
  else
    local theme_version="$THEME_VERSION"
    case "$theme_version" in
      v*) ;;
      *) theme_version="v${theme_version}" ;;
    esac
    direct="https://github.com/${THEME_REPO}/releases/download/${theme_version}/${THEME_ASSET}"
  fi
  if [ -n "${MOTE_PROXIES:-}" ]; then
    read -r -a proxies <<< "$MOTE_PROXIES"
  else
    proxies=(
      "https://ghproxy.net/"
      "https://gh-proxy.com/"
      "https://ghfast.top/"
      "https://gh.llkk.cc/"
    )
  fi
  local candidates=("$direct")
  for proxy in "${proxies[@]}"; do
    [ -n "$proxy" ] || continue
    candidates+=("${proxy%/}/${direct}")
  done
  local index=0
  for url in "${candidates[@]}"; do
    if [ "$index" -gt 0 ]; then
      warn "主题直连失败，尝试加速节点 ${index}/${#proxies[@]}: $url"
    fi
    rm -f "$dest"
    if fetch_url "$url" "$dest" && [ -s "$dest" ]; then
      return 0
    fi
    index=$((index + 1))
  done
  rm -f "$dest"
  return 1
}

extract_theme_zip_safe() {
  local zip=$1 extract_dir=$2
  mkdir -p "$extract_dir"
  if command -v python3 >/dev/null 2>&1; then
    python3 - "$zip" "$extract_dir" <<'PY'
import pathlib, sys, zipfile
zip_path, out_dir = sys.argv[1], pathlib.Path(sys.argv[2])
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
PY
    return $?
  fi
  command -v unzip >/dev/null 2>&1 || return 1
  local listing entry_count total_uncompressed unsafe_entry
  listing="$(unzip -Z1 "$zip")" || return 1
  entry_count="$(printf '%s\n' "$listing" | sed '/^$/d' | wc -l | tr -d ' ')"
  if [ "$entry_count" -eq 0 ] || [ "$entry_count" -gt 1000 ]; then
    return 1
  fi
  if printf '%s\n' "$listing" | grep -Eq '(^/|(^|/)\.\.(/|$)|\\)|:'; then
    return 1
  fi
  if ! unzip -Z -l "$zip" | awk '$1 ~ /^l/ { exit 2 } $1 ~ /^[-d]/ && ($4 + 0) > 10485760 { exit 3 }'; then
    return 1
  fi
  total_uncompressed="$(unzip -Z -t "$zip" 2>/dev/null | sed -n 's/^[0-9][0-9]* files*, \([0-9][0-9]*\) bytes uncompressed.*/\1/p' | head -n 1)"
  case "$total_uncompressed" in
    ''|*[!0-9]*) return 1 ;;
  esac
  [ "$total_uncompressed" -le 83886080 ] || return 1
  unzip -q "$zip" -d "$extract_dir" || return 1
  unsafe_entry="$(find "$extract_dir" \( -type l -o \( ! -type f ! -type d \) \) -print -quit)"
  [ -z "$unsafe_entry" ]
}

ensure_official_theme() {
  if [ -f "${THEMES_DIR}/folio/theme.json" ] && [ "$THEME_REPO" = "usxs/mote-theme-folio" ]; then
    return 0
  fi
  local tmpdir zip extract_dir root theme_id target
  tmpdir="$(mktemp -d "${TMPDIR:-/tmp}/mote-theme.XXXXXX")"
  zip="${tmpdir}/theme.zip"
  extract_dir="${tmpdir}/extract"
  if [ "$THEME_CUSTOM" -eq 0 ]; then
    if [ "$VERSION" = "latest" ]; then
      info "获取同期官方主题 ${REPO} latest/folio.zip ..."
    else
      info "获取同期官方主题 ${REPO} ${VERSION}/folio.zip ..."
    fi
  else
    info "获取官方主题 ${THEME_REPO} ${THEME_VERSION}/${THEME_ASSET} ..."
  fi
  if ! download_theme_zip "$zip"; then
    rm -rf "$tmpdir"
    if [ "$THEME_CUSTOM" -eq 0 ]; then
      warn "同期官方主题下载失败；跳过主题预置。安装后可在后台「系统 → 主题管理」上传 folio.zip，或用 MOTE_THEME_VERSION 指定其他主题版本后重新安装"
    else
      warn "官方主题下载失败；跳过主题预置。安装后可在后台「系统 → 主题管理」上传 ${THEME_ASSET}，或检查 MOTE_THEME_REPO/MOTE_THEME_VERSION/MOTE_PROXIES 后重试"
    fi
    return 0
  fi
  if ! extract_theme_zip_safe "$zip" "$extract_dir"; then
    rm -rf "$tmpdir"
    warn "官方主题包校验或解压失败；跳过主题预置"
    return 0
  fi
  local candidates=()
  if [ -f "${extract_dir}/theme.json" ]; then
    candidates=("$extract_dir")
  else
    local child
    while IFS= read -r child; do
      if [ -f "${child}/theme.json" ]; then
        candidates+=("$child")
      fi
    done < <(find "$extract_dir" -mindepth 1 -maxdepth 1 -type d ! -name '__MACOSX')
  fi
  local root=""
  if [ "${#candidates[@]}" -eq 1 ]; then
    root="${candidates[0]}"
  fi
  if [ -z "$root" ] || [ ! -f "${root}/index.html" ]; then
    rm -rf "$tmpdir"
    warn "官方主题包缺少有效的 theme.json 或 index.html；跳过主题预置"
    return 0
  fi
  if command -v python3 >/dev/null 2>&1; then
    theme_id="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1], encoding="utf-8")).get("id",""))' "${root}/theme.json" 2>/dev/null || true)"
  fi
  if [ -z "${theme_id:-}" ]; then
    theme_id="$(sed -n 's/^[[:space:]]*"id":[[:space:]]*"\([^"]*\)".*/\1/p' "${root}/theme.json" | head -n 1)"
  fi
  if ! printf '%s' "$theme_id" | grep -Eq '^[a-z0-9][a-z0-9._-]{0,63}$' || [ "$theme_id" = "." ] || [ "$theme_id" = ".." ]; then
    rm -rf "$tmpdir"
    warn "官方主题包 theme.json 中的 id 无效；跳过主题预置"
    return 0
  fi
  target="${THEMES_DIR}/${theme_id}"
  if [ -e "$target" ]; then
    rm -rf "$tmpdir"
    return 0
  fi
  mkdir -p "$THEMES_DIR"
  mv "$root" "$target"
  rm -rf "$tmpdir"
  ok "已预置官方主题 ${theme_id}"
}

write_service() {
  mkdir -p "$INSTALL_DIR" "$THEMES_DIR" "$DATA_DIR"
  seed_bundled_themes
  ensure_official_theme
  chown -R "$RUN_USER:$RUN_GROUP" "$THEMES_DIR" "$DATA_DIR"
  chmod 0750 "$DATA_DIR" "$THEMES_DIR"
  cat > "$SERVICE_FILE" <<EOF
[Unit]
Description=Mote blog and navigation server
Documentation=https://github.com/${REPO}
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=${RUN_USER}
Group=${RUN_GROUP}
WorkingDirectory="${DATA_DIR}"
Environment="MOTE_DATA_DIR=${DATA_DIR}"
Environment="MOTE_LISTEN=${LISTEN}"
Environment="MOTE_THEMES_DIR=${THEMES_DIR}"
ExecStart="${BIN}"
Restart=on-failure
RestartSec=5
TimeoutStartSec=300
TimeoutStopSec=30
UMask=0027
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=full

[Install]
WantedBy=multi-user.target
EOF
  systemctl daemon-reload
  systemctl enable "$SERVICE" >/dev/null 2>&1
}

display_url() {
  local ip
  ip=$(hostname -I 2>/dev/null | awk '{print $1}')
  [ -n "$ip" ] || ip="127.0.0.1"
  case "$LISTEN" in
    :*) printf 'http://%s%s' "$ip" "$LISTEN" ;;
    *) printf 'http://%s' "$LISTEN" ;;
  esac
}

install_mote() {
  detect_target
  require_systemd
  ensure_tools
  resolve_release_version
  info "安装目标: linux/${ARCH}，版本: ${VERSION}"
  ensure_user
  mkdir -p "$INSTALL_DIR"
  local tmp
  tmp="$(mktemp "${TMPDIR:-/tmp}/mote.XXXXXX")"
  if ! download_mote "$tmp"; then
    rm -f "$tmp"
    die "下载失败。请检查网络，或通过 MOTE_PROXIES 指定可用的 GitHub 加速地址"
  fi
  if systemctl is-active --quiet "$SERVICE" 2>/dev/null; then
    info "停止正在运行的服务"
    systemctl stop "$SERVICE"
  fi
  if [ -x "$BIN" ]; then
    cp -p "$BIN" "${BIN}.bak" 2>/dev/null || true
  fi
  install -m 0755 "$tmp" "$BIN"
  rm -f "$tmp"
  install_self
  install_mote_command
  write_service
  info "启动服务"
  systemctl restart "$SERVICE"
  sleep 1
  if ! systemctl is-active --quiet "$SERVICE"; then
    journalctl -u "$SERVICE" -n 30 --no-pager >&2 || true
    die "服务启动失败，请查看上方日志"
  fi
  ok "Mote 已安装并启动"
  "$BIN" --version || true
  printf '\n访问: %s\n' "$(display_url)"
  printf '数据目录: %s\n' "$DATA_DIR"
  printf '快捷命令: %s（输入 mote 打开安装与维护菜单）\n' "$MOTE_COMMAND"
  printf '管理配置: systemctl status %s\n' "$SERVICE"
  if command -v ufw >/dev/null 2>&1 && ufw status 2>/dev/null | grep -q "Status: active"; then
    warn "防火墙已启用，请确认放行端口 ${LISTEN##*:}"
  fi
}

require_installed() {
  require_systemd
  [ -x "$BIN" ] || die "未找到 ${BIN}，请先执行安装"
  [ -f "$SERVICE_FILE" ] || die "未找到 systemd 服务，请先执行安装"
}

with_service_stopped() {
  local was_active=0 rc
  if systemctl is-active --quiet "$SERVICE" 2>/dev/null; then
    was_active=1
    systemctl stop "$SERVICE"
  fi
  set +e
  "$@"
  rc=$?
  set -e
  if [ "$was_active" -eq 1 ]; then
    systemctl start "$SERVICE" || warn "服务重新启动失败，请执行 systemctl status $SERVICE 检查"
  fi
  return "$rc"
}

as_mote() {
  if [ "$RUN_USER" = "root" ]; then
    "$@"
    return
  fi
  if command -v runuser >/dev/null 2>&1; then
    runuser -u "$RUN_USER" -- "$@"
  elif command -v sudo >/dev/null 2>&1; then
    sudo -u "$RUN_USER" -- "$@"
  else
    su -s /bin/sh "$RUN_USER" -c "$(printf '%q ' "$@")"
  fi
}

read_new_password() {
  local first second bytes
  while true; do
    IFS= read -r -s -p "新密码: " first
    printf '\n' >&2
    IFS= read -r -s -p "再次输入: " second
    printf '\n' >&2
    if [ "$first" != "$second" ]; then
      warn "两次输入的密码不一致，请重试"
      continue
    fi
    bytes=$(printf '%s' "$first" | wc -c | tr -d '[:space:]')
    if [ "${#first}" -lt 8 ] || [ "$bytes" -gt 72 ]; then
      warn "密码至少 8 个字符，且不能超过 72 字节（一个中文字符约占 3 字节）"
      continue
    fi
    printf '%s' "$first"
    return 0
  done
}

change_password_action() {
  local password=$1
  printf '%s\n' "$password" | as_mote "$BIN" admin set-password --data-dir "$DATA_DIR" --stdin
}

change_username_action() {
  as_mote "$BIN" admin set-username "$1" --data-dir "$DATA_DIR"
}

change_account_action() {
  change_username_action "$1" && change_password_action "$2"
}

change_credentials() {
  require_installed
  local mode choice username='' password=''
  printf '1) 修改用户名\n2) 修改密码\n3) 同时修改\n'
  read -r -p "请选择 [1-3]: " choice
  case "$choice" in
    1|3)
      while true; do
        read -r -p "新用户名（3-32 位字母、数字或 _ . -）: " username
        if [[ "$username" =~ ^[A-Za-z0-9_.-]{3,32}$ ]]; then break; fi
        warn "用户名格式不正确"
      done
      ;;
  esac
  case "$choice" in
    2|3)
      password="$(read_new_password)"
      ;;
    1|2|3) ;;
    *) die "无效选择" ;;
  esac
  if [ "$choice" = "3" ]; then
    with_service_stopped change_account_action "$username" "$password" || die "修改账户信息失败"
  elif [ "$choice" = "1" ]; then
    with_service_stopped change_username_action "$username" || die "修改用户名失败"
  else
    with_service_stopped change_password_action "$password" || die "修改密码失败"
  fi
  ok "账户信息已更新，旧登录会话已全部失效"
}

change_password_only() {
  require_installed
  local password
  password="$(read_new_password)"
  with_service_stopped change_password_action "$password" || die "修改密码失败"
  ok "密码已更新，旧登录会话已全部失效"
}

change_username_only() {
  require_installed
  local username
  while true; do
    read -r -p "新用户名（3-32 位字母、数字或 _ . -）: " username
    if [[ "$username" =~ ^[A-Za-z0-9_.-]{3,32}$ ]]; then break; fi
    warn "用户名格式不正确"
  done
  with_service_stopped change_username_action "$username" || die "修改用户名失败"
  ok "用户名已更新，旧登录会话已全部失效"
}

disable_2fa() {
  require_installed
  warn "关闭 2FA 会清除 TOTP 密钥与恢复码，并使该管理员的全部会话失效。"
  local answer
  read -r -p "确认关闭？输入 yes 继续: " answer
  [ "$answer" = "yes" ] || { info "已取消"; return 0; }
  with_service_stopped as_mote "$BIN" admin disable-2fa --data-dir "$DATA_DIR" || die "关闭 2FA 失败"
  ok "2FA 已关闭"
}

show_status() {
  systemctl status "$SERVICE" --no-pager --full 2>/dev/null || true
  printf '\n'
  if [ -x "$BIN" ]; then
    "$BIN" --version || true
    if [ -f "$DATA_DIR/config.json" ]; then
      as_mote "$BIN" admin status --data-dir "$DATA_DIR" || true
    fi
  fi
}

show_logs() {
  journalctl -u "$SERVICE" -n 120 --no-pager
}

restart_service() {
  require_installed
  systemctl restart "$SERVICE"
  sleep 1
  systemctl is-active --quiet "$SERVICE" || die "服务启动失败，请执行 journalctl -u $SERVICE -n 50"
  ok "服务已重启"
}

backup_data() {
  require_installed
  local target dir base was_active=0
  if [ -f "$DATA_DIR/config.json" ] && grep -Eq '"driver"[[:space:]]*:[[:space:]]*"mysql"' "$DATA_DIR/config.json"; then
    warn "当前使用 MySQL。这里只打包数据目录，不包含数据库内容；请使用后台备份/恢复或 mysqldump。"
  fi
  dir="${MOTE_BACKUP_DIR:-/root}"
  if [ ! -d "$dir" ] || [ ! -w "$dir" ]; then
    dir="${TMPDIR:-/tmp}"
  fi
  # Never write the archive inside the directory being archived: tar would
  # include its own growing output and could fill the disk.
  if data_real="$(cd "$DATA_DIR" && pwd -P)" && dir_real="$(cd "$dir" && pwd -P)"; then
    case "$dir_real" in
      "$data_real"|"$data_real"/*)
        warn "备份目录不能位于数据目录内，改用 ${TMPDIR:-/tmp}"
        dir="${TMPDIR:-/tmp}"
        ;;
    esac
  fi
  base="mote-data-$(date +%Y%m%d-%H%M%S).tar.gz"
  target="${dir%/}/${base}"
  if systemctl is-active --quiet "$SERVICE" 2>/dev/null; then
    was_active=1
    systemctl stop "$SERVICE"
  fi
  if tar -czf "$target" -C "$(dirname "$DATA_DIR")" "$(basename "$DATA_DIR")"; then
    ok "数据已备份到 $target"
  else
    rm -f "$target"
    warn "备份失败"
  fi
  if [ "$was_active" -eq 1 ]; then
    systemctl start "$SERVICE" || warn "服务重新启动失败"
  fi
}

uninstall_mote() {
  require_installed
  warn "将停止并删除 Mote 服务与程序文件；默认保留数据目录 ${DATA_DIR}。"
  local answer
  read -r -p "输入 yes 继续卸载: " answer
  [ "$answer" = "yes" ] || { info "已取消"; return 0; }
  systemctl stop "$SERVICE" 2>/dev/null || true
  systemctl disable "$SERVICE" >/dev/null 2>&1 || true
  rm -f "$SERVICE_FILE"
  systemctl daemon-reload
  remove_mote_command
  rm -f "$BIN" "${BIN}.bak"
  rmdir "$INSTALL_DIR" 2>/dev/null || true
  ok "服务与程序已卸载"
  if [ -d "$THEMES_DIR" ]; then
    info "主题目录已保留: ${THEMES_DIR}"
  fi

  local delete_data=''
  read -r -p "是否删除数据目录 ${DATA_DIR}？[y/N]: " delete_data
  if [[ "$delete_data" =~ ^[Yy]$ ]]; then
    warn "此操作会永久删除数据库、上传文件和配置。"
    local confirm
    read -r -p "最后确认，输入 DELETE: " confirm
    if [ "$confirm" = "DELETE" ]; then
      rm -rf "$DATA_DIR"
      ok "数据目录已删除；运行用户 ${RUN_USER} 保留未动"
    else
      info "未删除数据目录"
    fi
  else
    info "数据保留在 ${DATA_DIR}"
  fi
}

main_menu() {
  require_systemd
  while true; do
    cat <<EOF

${C_BOLD}Mote 安装与维护${C_RESET}
  1) 安装 / 升级到最新版
  2) 卸载
  3) 修改账户 / 密码
  4) 关闭 2FA
  5) 其他（状态、日志、重启、备份）
  6) 退出
EOF
    local choice
    read -r -p "请选择 [1-6]: " choice
    case "$choice" in
      1) install_mote ;;
      2) uninstall_mote ;;
      3) change_credentials ;;
      4) disable_2fa ;;
      5) other_menu ;;
      6) exit 0 ;;
      *) warn "无效选择" ;;
    esac
  done
}

other_menu() {
  while true; do
    cat <<EOF

${C_BOLD}其他操作${C_RESET}
  1) 查看运行状态
  2) 查看最近日志
  3) 重启服务
  4) 备份数据目录
  5) 返回
EOF
    local choice
    read -r -p "请选择 [1-5]: " choice
    case "$choice" in
      1) show_status ;;
      2) show_logs ;;
      3) restart_service ;;
      4) backup_data ;;
      5) return 0 ;;
      *) warn "无效选择" ;;
    esac
  done
}

main() {
  local command="${1:-menu}"
  case "$command" in
    -h|--help|help) usage; exit 0 ;;
  esac
  need_root "$@"
  validate_paths
  detect_target
  case "$command" in
    menu) main_menu ;;
    install|update) install_mote ;;
    uninstall|remove) uninstall_mote ;;
    passwd|password|change-password) change_password_only ;;
    username|change-username) change_username_only ;;
    disable-2fa|2fa|disable2fa) disable_2fa ;;
    status) show_status ;;
    logs) show_logs ;;
    restart) restart_service ;;
    backup) backup_data ;;
    *) usage; exit 1 ;;
  esac
}

main "$@"
