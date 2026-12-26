#!/bin/bash
# The UI checks of a web leaf's ladder (spec §9.5): design/ is the run's design input or, without one, what it was at
# the commit that the website's branch starts from, by the hash the run gives in YGG_DESIGN_SHA256, and the product's
# source sets no colour, font family, font size, radius, shadow or duration outside the theme. It installs nothing and
# runs nothing of the leaf: only the baked reader, lib/tokens.mjs, which reads the leaf's files. With no hash it
# fails: design/ never passes unchecked. Run in the leaf's top folder.
set -euo pipefail
# shellcheck source-path=SCRIPTDIR source=lib/result.sh
. "$(dirname "$0")/lib/result.sh"
trap 'ygg_finish $?' EXIT
ygg_protected
reader="$(dirname "$0")/lib/tokens.mjs"
echo "== design copy and token use"
if ygg_on; then
  # The findings go to the log as lines, and to the file the result is made from, each with its file and line.
  ygg_tool eslint-json "$ygg_out/tokens.json"
  node "$reader" --json "$ygg_out/tokens.json"
else
  node "$reader"
fi
