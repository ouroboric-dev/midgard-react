#!/bin/bash
# The build rung of the screens (spec §9.5, UI checks, "Screens, build"): it installs the leaf's packages clean, makes
# the theme from design/ and builds the app with the baked configs, from the attempt's commit, so that the capture
# rung (web-screens.sh) has a build to serve. YGG_SCREENS is what Odin gives it: the task's views, from the run's
# record. When it lists no screen (it is unset, empty, or an empty list) the task has none, and this rung does
# nothing. Run in the leaf's top folder.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source-path=SCRIPTDIR source=web-configs.sh
. "$here/web-configs.sh"
ygg_shape "$@"
# shellcheck source-path=SCRIPTDIR source=lib/result.sh
. "$here/lib/result.sh"
trap 'rc=$?; ygg_configs_remove; ygg_finish "$rc"' EXIT
# The protected files come first, for a task with screens or without: a rung refuses what it must refuse before it
# decides it has nothing to do.
ygg_protected
screens="$(printf '%s' "${YGG_SCREENS:-}" | tr -d '[:space:]')"
case "$screens" in
'' | '[]' | '{}' | 'null')
  echo "screens-build: no screen in this task; nothing to build"
  exit 0
  ;;
esac
# A clean install first: npm ci deletes node_modules, which the agent can write, so no tool it left there runs.
ygg_logged build "npm ci failed" npm ci --ignore-scripts --no-audit --no-fund
ygg_stage build "the baked tool configs could not be installed in the leaf"
ygg_configs_install "$PWD"
echo "== build"
ygg_logged build "the theme could not be made from design/" ygg_theme "$PWD"
ygg_logged build "vite build failed" node_modules/.bin/vite build --config .ygg-vite.config.ts
