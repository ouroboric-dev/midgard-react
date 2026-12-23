#!/bin/bash
# Accessibility for a web leaf (spec §9.5, UI checks): axe-core, in the browser the e2e rung uses, opens every route
# of the built app in light and in dark; a violation is a finding with the rule and the element. The app is built
# with the baked configs and theme generator and served by the baked server, in front of a mock of the leaf's copy
# of the contract (Prism). The browser's side is lib/a11y.mjs, which takes its packages from the a11y project baked
# beside the checks (never from the leaf's node_modules) and reads no setting of the leaf: every default rule of
# axe-core runs, and the routes are the ones the app's router holds. The ports are YGG_MOCK_PORT (4010) and
# YGG_APP_PORT (4173); it refuses to start if either is taken. Run in the leaf's top folder. Every server it starts
# is stopped.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source-path=SCRIPTDIR source=web-configs.sh
. "$here/web-configs.sh"
ygg_shape "$@"
# shellcheck source-path=SCRIPTDIR source=lib/result.sh
. "$here/lib/result.sh"
mock_port="${YGG_MOCK_PORT:-4010}" app_port="${YGG_APP_PORT:-4173}" wait_s="${YGG_E2E_WAIT:-60}"
log="$(mktemp -d)"
pids=()
# shellcheck disable=SC2329 # run by the EXIT trap
cleanup() {
  local rc=$?
  for p in "${pids[@]}"; do kill "$p" 2>/dev/null || true; done
  wait 2>/dev/null || true
  ygg_configs_remove
  rm -rf -- "$log"
  ygg_finish "$rc"
}
trap cleanup EXIT
busy() { (exec 3<>"/dev/tcp/127.0.0.1/$1") 2>/dev/null; }
for p in "$mock_port" "$app_port"; do
  if busy "$p"; then ygg_stage other "a11y: port $p is already in use; a server of an earlier run may still be up"; echo "a11y: port $p is already in use; a server of an earlier run may still be up"; exit 1; fi
done
wait_for() { # port name
  for ((i = 0; i < wait_s; i++)); do
    if (exec 3<>"/dev/tcp/127.0.0.1/$1") 2>/dev/null; then return 0; fi
    sleep 1
  done
  ygg_stage other "a11y: $2 did not answer on port $1 in ${wait_s}s: $(tail -n 15 "$log/$2.log" 2>/dev/null || true)"
  echo "a11y: $2 did not answer on port $1 in ${wait_s}s"
  tail -n 15 "$log/$2.log" 2>/dev/null || true
  exit 1
}
ygg_protected
# A clean install first: npm ci deletes node_modules, which the agent can write, so no tool it left there runs.
ygg_logged build "npm ci failed" npm ci --ignore-scripts --no-audit --no-fund
ygg_stage build "the baked tool configs could not be installed in the leaf"
ygg_configs_install "$PWD"
api_url=""
if [ -z "$ygg_standalone" ] || [ -f contracts/api.openapi.yaml ]; then
  echo "== mock API from contracts/api.openapi.yaml"
  prism mock --host 127.0.0.1 --port "$mock_port" contracts/api.openapi.yaml >"$log/mock.log" 2>&1 &
  pids+=($!)
  wait_for "$mock_port" mock
  api_url="http://127.0.0.1:$mock_port"
fi
echo "== build"
ygg_logged build "the theme could not be made from design/" ygg_theme "$PWD"
ygg_logged build "vite build failed" node_modules/.bin/vite build --config .ygg-vite.config.ts
echo "== app"
# The baked server, serving ./dist with no store behind it.
(exec env -u S3_ENDPOINT -u S3_BUCKET -u DIST PORT="$app_port" HOST=127.0.0.1 API_URL="$api_url" node "$ygg_serve") >"$log/app.log" 2>&1 &
pids+=($!)
wait_for "$app_port" app
echo "== axe-core on every route, light and dark"
# Where the browser's side writes its findings, a line each. It exits 1 when there are any.
findings="${ygg_out:-$log}/findings"
rc=0
ygg_logged other "a11y: the check could not run" node "$here/lib/a11y.mjs" "http://127.0.0.1:$app_port" "$PWD/dist" "$findings" || rc=$?
if [ "$rc" -eq 1 ] && [ -s "$findings" ]; then
  ygg_stage lint "a11y: the pages have violations" "$findings" lines
fi
exit "$rc"
