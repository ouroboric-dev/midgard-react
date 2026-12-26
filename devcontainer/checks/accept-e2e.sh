#!/bin/bash
# The acceptance run of a pointer move (spec §4.5, §9.5): the whole product, as it would be built, on a
# snapshot of the project in the acceptance sandbox, which has the services of every leaf. It checks that the
# API still keeps what the web app's copy of the contract promises, builds the API, starts it against
# Postgres, builds the web app, compares its /styleguide with its design input (the fidelity check, lib/fidelity.sh),
# calls every operation of the API's contract through the web server (the contract probe, lib/probe.mjs) and runs
# its Playwright specs against both. The leaves are at repos/api and repos/web unless
# YGG_API_DIR and YGG_WEB_DIR say otherwise. With no argument the web app has an API leaf, and the check fails when its
# folder is not there. With "standalone" (the pack's leaf.standalone.commands) it has none, whatever else the project
# holds: then the oasdiff, build and start steps are skipped, and the web app runs its specs against a mock of its copy
# of the outside API's contract (Prism), or with no API when it has no copy. Run in the top folder of the snapshot.
set -euo pipefail
# shellcheck source-path=SCRIPTDIR source=web-configs.sh
. "$(dirname "$0")/web-configs.sh"
ygg_shape "$@"
# shellcheck disable=SC2034 # read by lib/product.sh
ygg_product_shape=word
# The pack names this check accept (pack.yaml), not after the script.
YGG_CHECK_NAME=accept
# shellcheck source-path=SCRIPTDIR source=lib/result.sh
. "$(dirname "$0")/lib/result.sh"
# shellcheck source-path=SCRIPTDIR source=lib/fidelity.sh
. "$(dirname "$0")/lib/fidelity.sh"
# shellcheck source-path=SCRIPTDIR source=lib/product.sh
. "$(dirname "$0")/lib/product.sh"
trap 'rc=$?; ygg_finish "$rc"' EXIT
refuse() { # message
  ygg_stage other "$1"
  echo "$1"
  exit 1
}
# A ygg from before YGG_WEB_DIR runs this check once for the realm, on repos/web, with the command of any of its web
# leaves. Beside an API leaf the word can then be another website's, and a mock would stand in for this one's real API.
if [ "$has_api" -eq 0 ] && [ -z "${YGG_WEB_DIR:-}" ] && [ -e "$api" ]; then
  refuse "accept: the project has an API at $api, and this ygg does not say which website is checked (YGG_WEB_DIR): update ygg"
fi
[ -d "$web" ] || refuse "accept: there is no website at $web. A ygg that does not say where the website is (YGG_WEB_DIR) needs an update"
if [ "$has_api" -eq 1 ] && [ ! -d "$api" ]; then
  refuse "accept: the website $web consumes an API, and there is no folder $api for it. Put the API's repository there, or take consumes out of the website's entry in umbrella.yaml when it has no API in this project. A ygg that does not say where the API is (YGG_API_DIR) needs an update"
fi
# Taken before anything of a leaf runs (the API, the web app's build): the fidelity check compares with this page.
reference="$(ygg_fidelity_reference "$web")"
if [ "$has_api" -eq 1 ]; then
  ygg_stage other "accept: the API leaf has no $api/openapi.yaml"
  [ -f "$api/openapi.yaml" ] || { echo "accept: the API leaf has no $api/openapi.yaml"; exit 1; }
  ygg_stage other "accept: the web leaf has no $web/contracts/api.openapi.yaml"
  [ -f "$web/contracts/api.openapi.yaml" ] || { echo "accept: the web leaf has no $web/contracts/api.openapi.yaml"; exit 1; }
  echo "== the API keeps what the web app's copy of the contract promises"
  # The copy may lag behind the API (the API's task comes first), but the API may not take away or change what the
  # copy has: oasdiff reads the copy as the old contract and the API's file as the new one.
  if ! ygg_oasdiff "$web/contracts/api.openapi.yaml" "$api/openapi.yaml"; then
    ygg_tool oasdiff-json "$ygg_out/oasdiff.json"
    echo "accept: the API's contract breaks what the web app's copy of it promises. Change the web app to the API's contract: copy $api/openapi.yaml to $web/contracts/api.openapi.yaml, run npm run gen:api in the web leaf, and fix what it breaks."
    exit 1
  fi
fi
ygg_product_begin
cleanup() {
  local rc=$?
  ygg_product_stop
  ygg_configs_remove
  ygg_finish "$rc"
}
trap cleanup EXIT
ygg_product_api
ygg_product_web_build
# Before the leaf's own specs run: they are its code, and could rewrite the bundle.
if ygg_fidelity_wanted "$web"; then ygg_fidelity "$web" "$reference"; fi
ygg_product_web_start
if [ "$has_api" -eq 1 ]; then
  # The seam between the two leaves, which the leaf's own specs may stand in for (change 2026-12-10-api-seam): every
  # operation of the API's contract, called through the web server's port with no session, gets an answer the
  # contract declares, and not the answer of a path with no route. One failure for each operation that does not. In a
  # run with a binding contract, Odin's YGG_OPERATIONS reaches the probe, which then calls only the built operations.
  echo "== the API answers every operation of its contract through the web server"
  ygg_lines test "probe: the contract probe failed" node "$(dirname "$0")/lib/probe.mjs" "$api/openapi.yaml" "http://127.0.0.1:$app_port"
fi
echo "== playwright"
# YGG_E2E_STORE=1 tells a spec that a real store is behind /<bucket>/; with no API there is none.
if ygg_on; then
  ygg_leaf="$(cd "$web" && pwd)"
  ygg_tool playwright-json "$ygg_out/playwright.json"
  (cd "$web" && unset YGG_E2E_STORE && env E2E_URL="http://127.0.0.1:$app_port" PLAYWRIGHT_JSON_OUTPUT_NAME="$ygg_out/playwright.json" ${store:+YGG_E2E_STORE=1} node_modules/.bin/playwright test --config .ygg-playwright.config.ts --reporter=list,json)
else
  (cd "$web" && unset YGG_E2E_STORE && env E2E_URL="http://127.0.0.1:$app_port" ${store:+YGG_E2E_STORE=1} node_modules/.bin/playwright test --config .ygg-playwright.config.ts)
fi
