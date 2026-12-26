#!/bin/bash
# shellcheck disable=SC2154 # ygg_serve, ygg_out, ygg_msg and ygg_kind are set by web-configs.sh and lib/result.sh
# Sourced after web-configs.sh and lib/result.sh, not run: the start of the whole product (spec §4.5, §9.5), as every
# acceptance run starts it. The API leaf is built and run against the sandbox's Postgres and S3, and the web app is
# built and served by the baked server. With no API leaf the web app is standalone: it is built with the standalone
# config and served by the standalone server, against a mock of its copy of an outside API's contract (Prism), or
# forwarding nothing when it has no copy. The pack's command says which in accept-e2e.sh, and the project's layout in
# accept-scenarios.sh, never a file of the web leaf. accept-e2e.sh runs the steps one by one, with
# its fidelity check between the web app's build and its start; a check that starts the product as one step calls
# ygg_product_start, and then a start that fails is one failure, "the product did not start" (ygg_product_stop).
# The leaves are at repos/api and repos/web unless YGG_API_DIR and YGG_WEB_DIR say otherwise. The caller traps its
# EXIT with ygg_product_stop, ygg_configs_remove and ygg_finish.
set -euo pipefail
api="${YGG_API_DIR:-repos/api}" web="${YGG_WEB_DIR:-repos/web}" wait_s="${YGG_E2E_WAIT:-60}"
api_port="${YGG_API_PORT:-8080}" app_port="${YGG_APP_PORT:-4173}"
db_host="${YGG_DB_HOST:-postgres}" db_port="${YGG_DB_PORT:-5432}"
s3_endpoint="${YGG_S3_ENDPOINT:-http://s3:8333}" s3_bucket=ygg-store
# ygg_product_shape is "word" for a caller that read its shape from the pack's command (ygg_shape), and the layout else.
has_api=1
if [ "${ygg_product_shape:-layout}" = word ]; then
  [ -z "$ygg_standalone" ] || has_api=0
else
  [ -e "$api" ] || has_api=0
  [ "$has_api" -eq 1 ] || ygg_use_standalone
fi
log="" pids=() store="" ygg_product_starting=""

# ygg_product_begin refuses a port a server of an earlier run may still hold, and makes the folder of the logs.
ygg_product_begin() {
  local p
  for p in "$api_port" "$app_port"; do
    if (exec 3<>"/dev/tcp/127.0.0.1/$p") 2>/dev/null; then ygg_stage other "accept: port $p is already in use; a server of an earlier run may still be up"; echo "accept: port $p is already in use; a server of an earlier run may still be up"; exit 1; fi
  done
  log="$(mktemp -d)"
}

ygg_product_wait() { # port name
  for ((i = 0; i < wait_s; i++)); do
    if (exec 3<>"/dev/tcp/127.0.0.1/$1") 2>/dev/null; then return 0; fi
    sleep 1
  done
  ygg_stage other "accept: $2 did not answer on port $1 in ${wait_s}s: $(tail -n 15 "$log/$2.log" 2>/dev/null || true)"
  echo "accept: $2 did not answer on port $1 in ${wait_s}s"
  tail -n 15 "$log/$2.log" 2>/dev/null || true
  exit 1
}

ygg_product_api() {
  if [ "$has_api" -eq 1 ]; then
    for ((i = 0; i < wait_s; i++)); do
      if (exec 3<>"/dev/tcp/$db_host/$db_port") 2>/dev/null; then break; fi
      [ "$i" -lt $((wait_s - 1)) ] || { ygg_stage other "accept: Postgres at $db_host:$db_port did not answer in ${wait_s}s"; echo "accept: Postgres at $db_host:$db_port did not answer in ${wait_s}s"; exit 1; }
      sleep 1
    done
    echo "== build the API"
    # shellcheck disable=SC2016 # the script is bash -c's, expanded there
    ygg_logged build "go build of the API failed" bash -c 'cd "$1" && go build -o "$2" ./cmd/api' _ "$api" "$log/api"
    echo "== start the API"
    mkdir -p "$log/data"
    # The sandbox's SeaweedFS has no identity file and accepts any key: the pair is a fixed dummy one.
    PORT="$api_port" HOST=127.0.0.1 DATABASE_URL="postgres://postgres@$db_host:$db_port/app?sslmode=disable" DATA_DIR="$log/data" \
      S3_ENDPOINT="$s3_endpoint" S3_REGION=us-east-1 S3_BUCKET="$s3_bucket" S3_ACCESS_KEY_ID=ygg-accept S3_SECRET_ACCESS_KEY=ygg-accept-secret \
      "$log/api" >"$log/api.log" 2>&1 &
    pids+=($!)
    ygg_product_wait "$api_port" api
  elif [ -f "$web/contracts/api.openapi.yaml" ]; then
    echo "== no API leaf: a mock of the web app's copy of the contract"
    (cd "$web" && exec prism mock --host 127.0.0.1 --port "$api_port" contracts/api.openapi.yaml) >"$log/api.log" 2>&1 &
    pids+=($!)
    ygg_product_wait "$api_port" api
  else
    echo "== no API leaf and no contract: the web app calls no API"
    api_port=""
  fi
}

ygg_product_web_build() {
  echo "== build the web app"
  # shellcheck disable=SC2016 # the script is bash -c's, expanded there
  ygg_logged build "npm ci failed" bash -c 'cd "$1" && npm ci --ignore-scripts --no-audit --no-fund' _ "$web"
  # The baked configs go in after the install and are the only ones the tools read (web-configs.sh).
  ygg_stage build "the baked tool configs could not be installed in the leaf"
  ygg_configs_install "$web"
  ygg_logged build "the theme could not be made from design/" ygg_theme "$web"
  # shellcheck disable=SC2016 # the script is bash -c's, expanded there
  ygg_logged build "tsc or vite build failed" bash -c 'cd "$1" && node_modules/.bin/tsc --noEmit -p .ygg-tsconfig.json && node_modules/.bin/vite build --config .ygg-vite.config.ts' _ "$web"
}

ygg_product_web_start() {
  echo "== start the web app"
  if [ "$has_api" -eq 1 ]; then
    # The baked server, from the leaf's folder (it serves ./dist), never the leaf's own serve.mjs.
    (cd "$web" && exec env PORT="$app_port" HOST=127.0.0.1 API_URL="http://127.0.0.1:$api_port" S3_ENDPOINT="$s3_endpoint" S3_BUCKET="$s3_bucket" node "$ygg_serve") >"$log/app.log" 2>&1 &
    # shellcheck disable=SC2034 # read by the caller: a real store is behind the web server
    store=1
  else
    # API_URL is set in both cases, so the server never reads the leaf's outside-api.url: no check calls the real one.
    (cd "$web" && exec env -u DIST PORT="$app_port" HOST=127.0.0.1 API_URL="${api_port:+http://127.0.0.1:$api_port}" node "$ygg_serve") >"$log/app.log" 2>&1 &
  fi
  pids+=($!)
  ygg_product_wait "$app_port" app
}

ygg_product_start() {
  ygg_product_starting=1
  ygg_product_begin
  ygg_product_api
  ygg_product_web_build
  ygg_product_web_start
  ygg_product_starting=""
}

# ygg_product_stop stops the servers and removes the logs. If ygg_product_start failed, its failure becomes the one
# "the product did not start", of the kind of the step that failed, with what that step said, the tail of its output
# and the tail of each part's log.
ygg_product_stop() {
  local p f
  if [ -n "$ygg_product_starting" ] && ygg_on; then
    f="$ygg_out/product.log"
    {
      printf '%s\n' "${ygg_msg%%$'\n'*}"
      if [ -n "$ygg_log" ] && [ -s "$ygg_log" ]; then tail -n 10 "$ygg_log"; fi
      for p in api app; do
        if [ -n "$log" ] && [ -s "$log/$p.log" ]; then printf -- '-- the %s log:\n' "$p" && tail -n 8 "$log/$p.log"; fi
      done
    } >"$f"
    ygg_stage "$ygg_kind" "the product did not start" "$f"
  fi
  for p in "${pids[@]}"; do kill "$p" 2>/dev/null || true; done
  wait 2>/dev/null || true
  [ -z "$log" ] || rm -rf -- "$log"
}
