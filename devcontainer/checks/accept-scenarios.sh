#!/bin/bash
# The scenario check (CS-T14, spec §9.5): the scenarios Odin gives, run with playwright-bdd against the whole product,
# started as the acceptance run starts it (lib/product.sh), on a snapshot of the project in the acceptance sandbox.
# Run in the top folder of the snapshot. Odin's interface:
#   YGG_SCENARIOS       the folder of the feature files (default docs/scenarios, where Odin publishes them); every
#                       .feature under it is copied into the run's own folder, so the run writes nothing beside them
#   YGG_SCENARIO_TAGS   a tag expression that chooses the scenarios, such as "@S01 or @S02"; unset or empty, every
#                       scenario runs; one that chooses none fails the check
#   YGG_CHECK_RESULT    the typed result, ygg.check/v1, of the check named scenarios: one failure per failing scenario,
#                       its test the scenario's id, its message the failing step and the error, its location the step's
#                       line in its feature file (relative to YGG_SCENARIOS); passed_tests the ids that passed
#   and lib/product.sh's: YGG_API_DIR, YGG_WEB_DIR, YGG_API_PORT, YGG_APP_PORT, YGG_DB_HOST, YGG_DB_PORT,
#   YGG_S3_ENDPOINT, YGG_E2E_WAIT.
# The scenarios are made into tests before the product starts. With an API leaf, Postgres and the store must answer
# first: one that does not is the one failure, of the kind service (Odin runs the check again and uses no attempt). A
# product that does not start is one failure, "the product did not start", and no scenario runs. Browser steps go to
# the web app's port; "I call" and the setup it writes go to the API's own port (a mock of the web app's copy of the
# contract when there is no API leaf). playwright-bdd and Playwright are the image's (/opt/ygg/scenarios), and so are
# the step definitions (scenarios/ here), never a leaf's; nothing is fetched, so the run needs no network. Every server
# it starts is stopped.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source-path=SCRIPTDIR source=web-configs.sh
. "$here/web-configs.sh"
# The pack names this check scenarios, not after the script.
YGG_CHECK_NAME=scenarios
# shellcheck source-path=SCRIPTDIR source=lib/result.sh
. "$here/lib/result.sh"
# shellcheck source-path=SCRIPTDIR source=lib/product.sh
. "$here/lib/product.sh"
scenarios="${YGG_SCENARIOS:-docs/scenarios}" tags="${YGG_SCENARIO_TAGS:-}"
packages="$(dirname "$here")/scenarios/node_modules"
work=""
# shellcheck disable=SC2329 # run by the EXIT trap
cleanup() {
  local rc=$?
  ygg_product_stop
  ygg_configs_remove
  [ -z "$work" ] || rm -rf -- "$work"
  ygg_finish "$rc"
}
trap cleanup EXIT

say() { # kind message: the failure of the check if it ends here, and the log's line
  ygg_stage "$1" "$2"
  echo "$2"
}

if [ ! -d "$packages" ]; then say other "scenarios: the runner's packages are not at $packages"; exit 1; fi
if [ ! -d "$scenarios" ] || [ -z "$(find "$scenarios" -name '*.feature' -type f -print -quit)" ]; then
  say other "scenarios: $scenarios holds no feature file"
  exit 1
fi
work="$(mktemp -d)"
mkdir "$work/features"
cp -R -- "$scenarios/." "$work/features/"
cp -- "$here/scenarios/steps.js" "$work/"
cp -- "$here/scenarios/playwright.config.ts" "$work/.ygg-playwright.config.ts"
printf '{"type": "module"}\n' >"$work/package.json"
ln -s -- "$packages" "$work/node_modules"

echo "== the scenarios${tags:+ tagged $tags}, made into tests"
# shellcheck disable=SC2016 # the script is bash -c's, expanded there
ygg_logged other "scenarios: playwright-bdd could not make tests of the scenarios" bash -c 'cd "$1" && YGG_SCENARIO_TAGS="$2" node_modules/.bin/bddgen --config .ygg-playwright.config.ts' _ "$work" "$tags"
if [ -z "$(find "$work/.features-gen" -name '*.spec.js' -type f -print -quit 2>/dev/null)" ]; then
  say other "scenarios: no scenario has the tags $tags"
  exit 1
fi

# ygg_service_wait NAME HOST PORT: a service of the sandbox that does not answer is the one failure, of the kind service.
ygg_service_wait() {
  for ((i = 0; i < wait_s; i++)); do
    if (exec 3<>"/dev/tcp/$2/$3") 2>/dev/null; then return 0; fi
    sleep 1
  done
  say service "scenarios: $1 at $2:$3 did not answer in ${wait_s}s"
  exit 1
}
if [ "$has_api" -eq 1 ]; then
  s3="${s3_endpoint#*://}" s3_port=80
  s3="${s3%%/*}"
  [[ "$s3_endpoint" != https://* ]] || s3_port=443
  if [[ "$s3" == *:* ]]; then s3_port="${s3##*:}" s3="${s3%:*}"; fi
  ygg_service_wait Postgres "$db_host" "$db_port"
  ygg_service_wait "the store" "$s3" "$s3_port"
fi

ygg_product_start

echo "== playwright-bdd"
api_url="" contract=""
[ -z "$api_port" ] || api_url="http://127.0.0.1:$api_port"
if [ "$has_api" -eq 1 ] && [ -f "$api/openapi.yaml" ]; then
  contract="$(cd "$api" && pwd)/openapi.yaml"
elif [ -f "$web/contracts/api.openapi.yaml" ]; then
  contract="$(cd "$web" && pwd)/contracts/api.openapi.yaml"
fi
ygg_stage other "scenarios: playwright-bdd ended with no report"
rc=0
(cd "$work" && env YGG_SCENARIO_TAGS="$tags" YGG_SCENARIO_API="$api_url" YGG_SCENARIO_WEB="http://127.0.0.1:$app_port" \
  YGG_SCENARIO_CONTRACT="$contract" node_modules/.bin/playwright test --config .ygg-playwright.config.ts) || rc=$?
if ygg_on; then
  if node "$here/lib/scenarios.mjs" "$work/report.json" "$work/cucumber.json" >"$ygg_out/scenarios.json"; then
    ygg_tool playwright-json "$ygg_out/scenarios.json"
  elif [ "$rc" -eq 0 ]; then
    rc=1
  fi
fi
exit "$rc"
