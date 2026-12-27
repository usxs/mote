#!/bin/sh
# Seed the official theme into the themes volume on first start without
# overwriting an existing installation (themes can be updated from the admin UI).
set -eu

seed_dir="${MOTE_THEMES_SEED_DIR:-/opt/mote/themes-seed}"
themes_dir="${MOTE_THEMES_DIR:-/themes}"

if [ -d "$seed_dir" ]; then
  if ! mkdir -p "$themes_dir" 2>/dev/null; then
    echo "mote: themes directory $themes_dir is not writable; skipping theme seed" >&2
  else
    for src in "$seed_dir"/*; do
      [ -d "$src" ] || continue
      name="$(basename "$src")"
      if [ -e "$themes_dir/$name" ]; then
        continue
      fi
      tmp="$themes_dir/.${name}.seed.$$"
      rm -rf "$tmp"
      if cp -R "$src" "$tmp" && mv "$tmp" "$themes_dir/$name"; then
        echo "mote: seeded theme $name" >&2
      else
        rm -rf "$tmp"
        echo "mote: failed to seed theme $name into $themes_dir" >&2
      fi
    done
  fi
fi

exec "$@"
