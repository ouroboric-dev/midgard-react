#!/bin/bash
# The fidelity check of a web leaf (spec §9.5, merge gate): the product's /styleguide is drawn beside the design
# input's reference page (design/reference/playground.html) by the stack's headless browser, in light and dark at
# 390, 820 and 1280 pixels, and every computed style of a base component or state that differs is a finding with the
# component, the state, the mode, the width, the property and both values. The acceptance run of a pointer move
# (accept-e2e.sh) runs the same comparison; this script runs it alone, in a leaf's top folder.
set -euo pipefail
# shellcheck source-path=SCRIPTDIR source=web-configs.sh
. "$(dirname "$0")/web-configs.sh"
ygg_shape "$@"
# shellcheck source-path=SCRIPTDIR source=lib/result.sh
. "$(dirname "$0")/lib/result.sh"
# shellcheck source-path=SCRIPTDIR source=lib/fidelity.sh
. "$(dirname "$0")/lib/fidelity.sh"
trap 'rc=$?; ygg_configs_remove; ygg_finish "$rc"' EXIT
ygg_protected
ygg_fidelity_wanted "$PWD" || exit 0
reference="$(ygg_fidelity_reference "$PWD")"
# As the e2e rung builds: a clean install, then the baked configs and theme generator.
echo "== npm ci"
ygg_logged build "npm ci failed" npm ci --ignore-scripts --no-audit --no-fund
ygg_stage build "the baked tool configs could not be installed in the leaf"
ygg_configs_install "$PWD"
ygg_logged build "the theme could not be made from design/" ygg_theme "$PWD"
echo "== build"
ygg_logged build "vite build failed" node_modules/.bin/vite build --config .ygg-vite.config.ts
ygg_fidelity "$PWD" "$reference"
