#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

if [[ -x ".venv-www/bin/mkdocs" ]]; then
  MKDOCS=".venv-www/bin/mkdocs"
else
  MKDOCS="mkdocs"
fi

mkdir -p .www-build

"$MKDOCS" build --strict --site-dir .www-build/docs
cp -R www/. .www-build/
rm -rf .www-build/assets/mote/fonts
mkdir -p .www-build/assets/mote
cp -R internal/renderassets/static/fonts .www-build/assets/mote/fonts
