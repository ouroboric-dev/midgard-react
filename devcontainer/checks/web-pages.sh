#!/bin/bash
# A rung of the ladder of a standalone web leaf only: every page of the built app is opened with scripts off, as a
# search engine or a link preview reads it, and must show a heading and text of its own. The app is built with the
# standalone config and served by its server, which forwards nothing. Run in the leaf's top folder.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source-path=SCRIPTDIR source=web-configs.sh
. "$here/web-configs.sh"
ygg_shape "$@"
[ -n "$ygg_standalone" ] || { echo "unknown shape: the pages rung is the standalone shape's: web-pages.sh standalone"; exit 2; }
# shellcheck source-path=SCRIPTDIR source=lib/result.sh
. "$here/lib/result.sh"
app_port="${YGG_APP_PORT:-4173}" wait_s="${YGG_E2E_WAIT:-60}"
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
if busy "$app_port"; then ygg_stage other "pages: port $app_port is already in use; a server of an earlier run may still be up"; echo "pages: port $app_port is already in use; a server of an earlier run may still be up"; exit 1; fi
ygg_protected
ygg_logged build "npm ci failed" npm ci --ignore-scripts --no-audit --no-fund
ygg_stage build "the baked tool configs could not be installed in the leaf"
ygg_configs_install "$PWD"
echo "== build"
ygg_logged build "the theme could not be made from design/" ygg_theme "$PWD"
ygg_logged build "vite build failed" node_modules/.bin/vite build --config .ygg-vite.config.ts
echo "== app"
(exec env -u DIST PORT="$app_port" HOST=127.0.0.1 API_URL="" node "$ygg_serve") >"$log/app.log" 2>&1 &
pids+=($!)
for ((i = 0; i < wait_s; i++)); do
  if busy "$app_port"; then break; fi
  sleep 1
done
busy "$app_port" || { ygg_stage other "pages: the app did not answer on port $app_port in ${wait_s}s: $(tail -n 15 "$log/app.log" 2>/dev/null || true)"; echo "pages: the app did not answer on port $app_port in ${wait_s}s"; exit 1; }
echo "== every page, with scripts off"
findings="${ygg_out:-$log}/findings"
rc=0
ygg_logged other "pages: the check could not run" timeout -k 5 280 node "$here/lib/pages.mjs" "http://127.0.0.1:$app_port" "$PWD/dist" "$findings" || rc=$?
if [ "$rc" -eq 1 ] && [ -s "$findings" ]; then
  ygg_stage lint "pages: some pages cannot be read without scripts" "$findings" lines
fi
exit "$rc"
