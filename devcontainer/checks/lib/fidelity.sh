#!/bin/bash
# Sourced after web-configs.sh (the theme and tool configs of the build) and lib/result.sh, not run: the fidelity comparison (spec §9.5) of a web leaf, for
# web-fidelity.sh and for the acceptance run of a pointer move (accept-e2e.sh).
set -euo pipefail

# ygg_fidelity_wanted says whether the leaf has something to compare. A leaf with a theme generator is of a UI
# realm and has a design input: without design/ it fails, since a check that skipped then could be turned off by
# taking the folder away. (The rungs refuse a task that takes theme.mjs away.) A leaf with neither was made from
# a template without a theme.
ygg_fidelity_wanted() { # leaf folder
  if [ -e "$1/design" ] || [ -L "$1/design" ]; then return 0; fi
  if [ -e "$1/theme.mjs" ] || [ -L "$1/theme.mjs" ]; then
    local msg="fidelity: design/ is missing: a web leaf with a theme is compared with its design input, and has none"
    ygg_stage policy "$msg"
    echo "$msg"
    exit 1
  fi
  echo "fidelity: the leaf has no theme (theme.mjs) and no design/: nothing to compare"
  return 1
}

# ygg_fidelity_reference prints the hash of the leaf's reference page, or "none". A check takes it before anything
# of the leaf runs: the build runs code of the leaf, which must not write what the product is compared with.
ygg_fidelity_reference() { # leaf folder
  local sum
  if sum="$(sha256sum -- "$1/design/reference/playground.html" 2>/dev/null)"; then echo "${sum%% *}"; else echo none; fi
}

# ygg_fidelity compares the built leaf's /styleguide with its design input's reference page, with the comparison
# baked here (lib/fidelity.mjs): each difference is a failure of the check.
ygg_fidelity() { # leaf folder (built), the reference's hash before the build
  local rc=0 findings
  echo "== fidelity: /styleguide beside the design input's reference page"
  findings="$(mktemp "${ygg_out:-${TMPDIR:-/tmp}}/fidelity.XXXXXX")"
  ygg_logged other "fidelity: the comparison could not run" node "$(dirname "${BASH_SOURCE[0]}")/fidelity.mjs" "$1" "$findings" "$2" ${ygg_standalone:+standalone} || rc=$?
  if [ -s "$findings" ]; then
    ygg_stage test "fidelity: the product differs from the design input" "$findings" lines
  fi
  # With a result to write, the file is in ygg_out, which ygg_finish reads and removes.
  ygg_on || rm -f -- "$findings"
  return "$rc"
}
