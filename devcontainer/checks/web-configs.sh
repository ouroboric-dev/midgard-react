#!/bin/bash
# Sourced by the rungs of the ladder for a web leaf (spec §9.5), not run: it puts the tool configs that are
# baked into the image (checks/config, root-owned) into the leaf, where the tools find the packages the config
# imports (a plugin resolves from the folder of the config file; so do tsconfig's include and vite's alias).
# The rung calls each tool with its copy by name (eslint --no-config-lookup -c, tsc -p, vite --config, vitest
# --config, playwright test --config) so no config the leaf has is read: not one added in a folder (ESLint
# looks for the nearest), not a symlink, not one git ignores. The copies are made AFTER npm ci, as fresh
# files: whatever the agent left at their names (a file, a symlink, a folder) is removed first. They are
# removed when the rung ends, so the leaf is as it was. The acceptance run also serves the bundle with the baked
# server (ygg_serve, a copy of the template's serve.mjs), not the leaf's, so the leaf cannot change how the
# product is served while it is checked.
set -euo pipefail
ygg_config_src="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/config"
# shellcheck disable=SC2034 # used by accept-e2e.sh, which sources this file
ygg_serve="$ygg_config_src/serve.mjs"
ygg_config_names=(eslint.config.js tsconfig.json vite.config.ts playwright.config.ts)
ygg_config_copies=()
ygg_vite="$ygg_config_src/vite.config.ts"
ygg_standalone=""

# ygg_use_standalone makes the rung build and serve a leaf that consumes no leaf: the standalone template's build
# config, which writes a page for each address, and its server.
# shellcheck disable=SC2034 # the rungs that source this file read both
ygg_use_standalone() {
  ygg_standalone=1
  ygg_vite="$ygg_config_src/standalone/vite.config.ts"
  ygg_serve="$ygg_config_src/standalone/serve.mjs"
}

# ygg_shape reads the shape the pack's command names: no argument, or "standalone". A rung knows the shape from that
# argument only, never from a file of the leaf, so no change a task makes to its leaf changes what is checked.
ygg_shape() { # the rung's arguments
  case "$*" in
    '') ;;
    standalone) ygg_use_standalone ;;
    *) echo "unknown shape '$*': a rung takes no argument, or standalone"; exit 2 ;;
  esac
}

ygg_configs_install() { # leaf folder
  local dir="$1" name
  for name in "${ygg_config_names[@]}"; do
    rm -rf -- "${dir:?}/.ygg-$name"
    local src="$ygg_config_src/$name"
    [ "$name" != vite.config.ts ] || src="$ygg_vite"
    install -m 0644 -- "$src" "$dir/.ygg-$name"
    ygg_config_copies+=("$dir/.ygg-$name")
  done
}

# ygg_theme makes the leaf's src/theme.css from its design input (spec §9.4) with the generator baked here, never
# the leaf's own theme.mjs. A rung that builds calls it first. A leaf with no theme.mjs was made from a template
# without a theme: it is left alone, since it does not ignore the file this would write.
ygg_theme() { # leaf folder
  if [ -f "$1/theme.mjs" ]; then
    node "$ygg_config_src/theme.mjs" "$1"
  fi
}

ygg_configs_remove() {
  [ ${#ygg_config_copies[@]} -eq 0 ] || rm -rf -- "${ygg_config_copies[@]}"
  ygg_config_copies=()
}
