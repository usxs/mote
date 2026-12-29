#!/usr/bin/env bash
# Build bilingual release notes from CHANGELOG.md and CHANGELOG.en.md.
#
# Usage: scripts/release-notes.sh v0.4.10 [theme-version] > release-notes.md
#        MOTE_THEME_VERSION=v1.0.4 scripts/release-notes.sh v0.4.10
#
# The tag must be a stable semantic version (vMAJOR.MINOR.PATCH), and both
# changelogs must contain the matching "## [MAJOR.MINOR.PATCH]" section. This
# keeps release pages tied to reviewed entries and guarantees Chinese/English
# notes for every GitHub Release. When a fixed official theme version is
# provided as the second argument or MOTE_THEME_VERSION, the notes record it.
set -euo pipefail

tag="${1:-}"
if [[ ! "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo "release-notes: tag must look like vMAJOR.MINOR.PATCH (got: ${tag:-<empty>})" >&2
  exit 1
fi

theme_version="${2:-${MOTE_THEME_VERSION:-}}"
if [[ -n "$theme_version" && "$theme_version" != "latest" ]]; then
  case "$theme_version" in
    v*) ;;
    *) theme_version="v${theme_version}" ;;
  esac
fi

version="${tag#v}"
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

extract_section() {
  local file="$1"
  local label="$2"
  if [[ ! -f "$file" ]]; then
    echo "release-notes: $label not found at $file" >&2
    return 1
  fi
  local out
  out="$(mktemp)"
  if ! awk -v version="$version" '
    index($0, "## [" version "]") == 1 { found = 1; next }
    found && /^## \[/ { exit }
    found { print }
    END { if (!found) exit 2 }
  ' "$file" >"$out"; then
    rm -f "$out"
    echo "release-notes: no '## [$version]' section in $file; add it before tagging $tag" >&2
    return 1
  fi
  if ! grep -q '[^[:space:]]' "$out"; then
    rm -f "$out"
    echo "release-notes: the '## [$version]' section in $file is empty" >&2
    return 1
  fi
  cat "$out"
  rm -f "$out"
}

zh="$(extract_section "$root/CHANGELOG.md" "CHANGELOG.md")"
en="$(extract_section "$root/CHANGELOG.en.md" "CHANGELOG.en.md")"
minor="${version%.*}"

printf '## Mote %s\n\n### 中文\n\n%s\n\n### English\n\n%s\n\n' \
  "$tag" "$zh" "$en"
if [[ -n "$theme_version" && "$theme_version" != "latest" ]]; then
  printf '### 官方主题 / Official theme\n\nOfficial theme: Mote Folio %s\n\n' "$theme_version"
fi
printf '### Docker\n\n```bash\ndocker pull ghcr.io/usxs/mote:%s\n```\n\n`linux/amd64` / `linux/arm64` · also tagged `%s` and `latest`.\n' \
  "$version" "$minor"
