#!/bin/bash
# The capture rung of the screens (spec §9.5, UI checks, "Screens, capture"): the realm's browser photographs each view
# that the task lists (YGG_SCREENS, from Odin's record of the run: the views, their addresses and their answers), in
# light and dark at 390, 820 and 1280 pixels wide, and the view's prototype beside it, into /tmp/ygg-captures. It runs
# directly after web-screens-build.sh, which made ./dist, and runs only code of the image: the baked server serves
# the build in front of Prism, which mocks a copy of the leaf's contract with no security requirement, so that a
# request with no credentials has the success answer. The browser's side is lib/screens.mjs. It installs nothing,
# builds nothing and reads no setting of the leaf. The prototype pages are Odin's, in the leaf's .ygg-inputs/ui-design/ui
# (YGG_PROTOTYPES). The ports are YGG_MOCK_PORT (4010) and YGG_APP_PORT (4173); it refuses to start if either is taken,
# and the browser's side ends within 5 minutes. With no screen in the task it empties the folder and does nothing else.
# Run in the leaf's top folder. Every server it starts is stopped.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source-path=SCRIPTDIR source=web-configs.sh
. "$here/web-configs.sh"
ygg_shape "$@"
# shellcheck source-path=SCRIPTDIR source=lib/result.sh
. "$here/lib/result.sh"
mock_port="${YGG_MOCK_PORT:-4010}" app_port="${YGG_APP_PORT:-4173}" wait_s="${YGG_E2E_WAIT:-60}"
captures="${YGG_CAPTURES:-/tmp/ygg-captures}" prototypes="${YGG_PROTOTYPES:-$PWD/.ygg-inputs/ui-design/ui}"
log="$(mktemp -d)"
pids=()
# shellcheck disable=SC2329 # run by the EXIT trap
cleanup() {
  local rc=$?
  for p in "${pids[@]}"; do kill "$p" 2>/dev/null || true; done
  wait 2>/dev/null || true
  rm -rf -- "$log"
  ygg_finish "$rc"
}
trap cleanup EXIT
busy() { (exec 3<>"/dev/tcp/127.0.0.1/$1") 2>/dev/null; }
wait_for() { # port name
  for ((i = 0; i < wait_s; i++)); do
    if (exec 3<>"/dev/tcp/127.0.0.1/$1") 2>/dev/null; then return 0; fi
    sleep 1
  done
  ygg_stage other "screens: $2 did not answer on port $1 in ${wait_s}s: $(tail -n 15 "$log/$2.log" 2>/dev/null || true)"
  echo "screens: $2 did not answer on port $1 in ${wait_s}s"
  tail -n 15 "$log/$2.log" 2>/dev/null || true
  exit 1
}
ygg_protected
# The folder is emptied first, whatever an earlier command left in it, and never through a link: a link is removed, not
# followed.
ygg_stage other "screens: the capture folder could not be emptied"
rm -rf -- "$captures"
mkdir -m 0755 -- "$captures"
screens="$(printf '%s' "${YGG_SCREENS:-}" | tr -d '[:space:]')"
case "$screens" in
'' | '[]' | '{}' | 'null')
  echo "screens: no screen in this task; nothing to photograph"
  exit 0
  ;;
esac
for p in "$mock_port" "$app_port"; do
  if busy "$p"; then ygg_stage other "screens: port $p is already in use; a server of an earlier run may still be up"; echo "screens: port $p is already in use; a server of an earlier run may still be up"; exit 1; fi
done
if [ ! -f dist/index.html ]; then
  ygg_stage other "screens: dist/index.html is missing: the build rung (web-screens-build) runs directly before this one"
  echo "screens: dist/index.html is missing: the build rung (web-screens-build) runs directly before this one"
  exit 1
fi
api_url=""
if [ -z "$ygg_standalone" ] || [ -f contracts/api.openapi.yaml ]; then
  echo "== mock API from contracts/api.openapi.yaml, without its security requirements"
  ygg_logged other "screens: the mock's contract could not be made" node "$here/lib/contract.mjs" contracts/api.openapi.yaml "$log/api.openapi.yaml"
  prism mock --host 127.0.0.1 --port "$mock_port" "$log/api.openapi.yaml" >"$log/mock.log" 2>&1 &
  pids+=($!)
  wait_for "$mock_port" mock
  api_url="http://127.0.0.1:$mock_port"
fi
echo "== app"
# The baked server, serving ./dist with no store behind it.
(exec env -u S3_ENDPOINT -u S3_BUCKET -u DIST PORT="$app_port" HOST=127.0.0.1 API_URL="$api_url" node "$ygg_serve") >"$log/app.log" 2>&1 &
pids+=($!)
wait_for "$app_port" app
echo "== the views, in light and dark, at 390, 820 and 1280 pixels, beside their prototypes"
# Where the browser's side writes its findings, a line each. It exits 1 when there are any.
findings="${ygg_out:-$log}/findings"
rc=0
ygg_logged other "screens: the capture could not run" timeout -k 5 290 node "$here/lib/screens.mjs" "http://127.0.0.1:$app_port" "$PWD/dist" "$captures" "$prototypes" "$findings" || rc=$?
if [ "$rc" -eq 1 ] && [ -s "$findings" ]; then
  ygg_stage lint "screens: the views have findings" "$findings" lines
fi
exit "$rc"
