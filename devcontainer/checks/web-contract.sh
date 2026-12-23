#!/bin/bash
# Rung 3 of the ladder for a web leaf (spec §9.5): the contract this app uses. The copy of the API's
# contract is linted; when Odin gave the leaf the API leaf's contract, as the project records it, the copy is
# compared with it as the acceptance run compares them; the types generated from the copy are what it says, and
# the changes of the copy against the commit the task started from are listed. Odin writes the API's contract to
# .ygg-inputs/api_contract/openapi.yaml for this command only, when this leaf consumes an API leaf (change
# contract-input); with no such file the comparison is the acceptance run's alone. Run in the leaf's top folder.
set -euo pipefail
# shellcheck source-path=SCRIPTDIR source=web-configs.sh
. "$(dirname "$0")/web-configs.sh"
ygg_shape "$@"
# shellcheck source-path=SCRIPTDIR source=lib/result.sh
. "$(dirname "$0")/lib/result.sh"
trap 'rc=$?; ygg_finish "$rc"' EXIT
c=contracts/api.openapi.yaml
# A binding contract (change 2026-12-12-binding-contract-and-scenarios): in a run whose graph writes the API's whole
# contract before any code, Odin gives the contract's hash in YGG_CONTRACT_SHA256, and the copy must be those bytes, as
# a regular file. Only a ruling changes the contract, never a task. With no hash the step does not run.
if [ -n "${YGG_CONTRACT_SHA256:-}" ]; then
  echo "== binding contract"
  binding() {
    ygg_stage policy "$1"
    echo "$1"
    exit 1
  }
  [[ "$YGG_CONTRACT_SHA256" =~ ^[0-9a-f]{64}$ ]] ||
    binding "contract: the run gave YGG_CONTRACT_SHA256 '$YGG_CONTRACT_SHA256', which is not the SHA-256 of a contract (64 lowercase hex digits), so $c cannot be compared with it"
  [ -e "$c" ] || [ -L "$c" ] ||
    binding "contract: $c is missing; it is the binding contract, which no task changes: put it back as it was"
  if [ ! -f "$c" ] || [ -L "$c" ]; then
    binding "contract: $c is not a regular file; it is the binding contract, which no task changes: put it back as it was"
  fi
  got="$(sha256sum "$c")" || binding "contract: $c could not be read, so it cannot be compared with the binding contract"
  got="${got%% *}"
  [ "$got" = "$YGG_CONTRACT_SHA256" ] ||
    binding "contract: $c is not the binding contract (SHA-256 $got, want $YGG_CONTRACT_SHA256); no task changes it: put it back as it was, and if the contract is wrong, answer blocked and say what is wrong"
  echo "$c is the binding contract"
fi
if [ -n "$ygg_standalone" ] && [ ! -e "$c" ] && [ ! -L "$c" ]; then
  ygg_protected
  # Passing with no contract is for an app that never had one. What the leaf holds only makes this stricter.
  kept() {
    ygg_stage policy "$1"
    echo "$1"
    exit 1
  }
  base="$(git merge-base HEAD refs/heads/main)" || kept "contract: this leaf has no main to compare with"
  if git cat-file -e "$base:./$c" 2>/dev/null; then
    kept "contract: the task started with $c and it is gone: put it back as it was. An app that stops calling its outside API is a change a person makes, not a task"
  fi
  if [ -e outside-api.url ] || [ -L outside-api.url ]; then
    kept "contract: outside-api.url names an outside API and there is no $c: add the API's contract, or remove outside-api.url"
  fi
  echo "no $c: this app calls no API"
  exit 0
fi
ygg_stage other "contract: this leaf has no $c"
[ -f "$c" ] || { echo "contract: this leaf has no $c"; exit 1; }
ygg_protected
# A clean install first: npm ci deletes node_modules, which the agent can write, so no tool it left there runs.
ygg_logged build "npm ci failed" npm ci --ignore-scripts --no-audit --no-fund
echo "== openapi lint"
ygg_logged lint "vacuum: $c has errors" vacuum lint --no-style --details --fail-severity error "$c"
api=.ygg-inputs/api_contract/openapi.yaml
if [ -f "$api" ]; then
  echo "== the API keeps what this app's copy of the contract promises"
  # The acceptance run's comparison (accept-e2e.sh): the copy may lag behind the API, but the API may not take away or
  # change what the copy has. oasdiff reads the copy as the old contract and the API's file as the new one.
  broken="contract: the API's contract breaks what the web app's copy of it promises. Change the web app to the API's contract: copy $api to $c, run npm run gen:api, and fix what it breaks."
  # The log gets oasdiff's whole report; the finding gets its last 3000 bytes, as Odin caps a check's log
  # (checks.TailBytes), so a large break does not fill the implementer's prompt.
  report="$(mktemp -d)"
  trap 'rc=$?; ygg_finish "$rc"; rm -rf -- "$report"' EXIT
  ygg_stage other "$broken"
  if ! oasdiff breaking "$c" "$api" --fail-on ERR >"$report/full" 2>&1; then
    cat "$report/full"
    tail -c 3000 "$report/full" >"$report/end"
    ygg_stage other "$broken" "$report/end"
    echo "$broken"
    exit 1
  fi
  cat "$report/full"
else
  echo "== no API contract to compare the copy with: Odin gives one when this leaf consumes an API leaf; the acceptance run compares"
fi
echo "== generated types"
tmp="$(mktemp -d)"
trap 'rc=$?; rm -rf -- "$tmp" ${report:+"$report"}; ygg_finish "$rc"' EXIT
ygg_stage build "openapi-typescript could not generate the types from $c"
node_modules/.bin/openapi-typescript "$c" -o "$tmp/schema.d.ts" >/dev/null
ygg_stage build "contract: src/api/schema.d.ts is not what $c generates; run npm run gen:api"
if ! diff -q "$tmp/schema.d.ts" src/api/schema.d.ts >/dev/null; then
  echo "contract: src/api/schema.d.ts is not what $c generates; run npm run gen:api"
  exit 1
fi
echo "== changes of the contract since the task started"
ygg_stage other "contract: this leaf has no main to compare with"
base="$(git merge-base HEAD refs/heads/main)" || { echo "contract: this leaf has no main to compare with"; exit 1; }
ygg_stage other "contract: the changes of the contract could not be listed"
# oasdiff only lists the changes here and the check passes whatever it says, so its output is not a failure: it is not given to ygg-check-result.
if git cat-file -e "$base:$c" 2>/dev/null; then
  git show "$base:$c" > "$tmp/old.yaml"
  if [ "$(oasdiff breaking "$tmp/old.yaml" "$c" --format json)" = "[]" ]; then
    echo "none"
  else
    echo "BREAKING: the API this app calls changed in ways that break callers; say so in your summary."
    oasdiff breaking "$tmp/old.yaml" "$c"
  fi
else
  echo "$c is new in this change"
fi
