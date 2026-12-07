#!/usr/bin/env bash
# Extract the CHANGELOG section for a release tag.
#
# Usage: scripts/release-notes.sh v0.4.10 > release-notes.md
#
# The tag must be a stable semantic version (vMAJOR.MINOR.PATCH), and the
# matching "## [MAJOR.MINOR.PATCH]" section must exist in CHANGELOG.md. This
# keeps release pages tied to reviewed changelog entries instead of raw commit
# lists.
set -euo pipefail

tag="${1:-}"
if [[ ! "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo "release-notes: tag must look like vMAJOR.MINOR.PATCH (got: ${tag:-<empty>})" >&2
  exit 1
fi

version="${tag#v}"
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
changelog="$root/CHANGELOG.md"
if [[ ! -f "$changelog" ]]; then
  echo "release-notes: CHANGELOG.md not found at $changelog" >&2
  exit 1
fi

out="$(mktemp)"
trap 'rm -f "$out"' EXIT

awk -v version="$version" '
  index($0, "## [" version "]") == 1 { found = 1; next }
  found && /^## \[/ { exit }
  found { print }
  END { if (!found) exit 2 }
' "$changelog" >"$out" || {
  echo "release-notes: no '## [$version]' section in CHANGELOG.md; add it before tagging $tag" >&2
  exit 1
}

if ! grep -q '[^[:space:]]' "$out"; then
  echo "release-notes: the '## [$version]' section is empty" >&2
  exit 1
fi

cat "$out"
