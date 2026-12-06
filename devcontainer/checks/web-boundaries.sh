#!/bin/bash
# The screen boundaries of a web leaf (spec §9.4, §9.5, UI checks): the rung boundaries. It applies to a leaf whose
# commit the task started from (main) holds screen-model.md at its root, the mark that the leaf has the screen model's
# shape, and passes, saying why, for any other. web-protected.sh refuses a task that touches that file, so a task can
# switch the check neither on nor off. It installs nothing and runs nothing of the leaf, and creates nothing in it:
# only the checker baked into the image, ../screen-model/check.mjs, which parses the leaf's files and reads no setting
# of it. With no main to read, a git that fails or a checker that dies, it fails. Run in the leaf's top folder.
set -euo pipefail
# shellcheck source-path=SCRIPTDIR source=lib/result.sh
. "$(dirname "$0")/lib/result.sh"
trap 'ygg_finish $?' EXIT
ygg_protected
# As in web-protected.sh: the git pathspec variables of the environment change what a pathspec matches.
unset GIT_LITERAL_PATHSPECS GIT_GLOB_PATHSPECS GIT_NOGLOB_PATHSPECS GIT_ICASE_PATHSPECS
checker="$(dirname "$0")/../screen-model/check.mjs"
echo "== screen boundaries"
ygg_stage other "boundaries: the commit the task started from (main) could not be read, so it cannot be told whether the screen model applies"
base="$(git merge-base HEAD refs/heads/main)"
# Whatever stands at that name in the commit counts, a link or a folder too.
mark="$(git ls-tree --name-only "$base" -- screen-model.md)"
if [ -z "$mark" ]; then
  echo "boundaries: the leaf was not made with the screen model (the commit the task started from holds no screen-model.md): nothing to check"
  exit 0
fi
if ygg_on; then
  # The findings go to the log as lines, and to the file the result is made from, each with its file and line. A
  # checker that dies writes no such file, and the result says so.
  ygg_tool eslint-json "$ygg_out/boundaries.json"
  node "$checker" --json "$ygg_out/boundaries.json"
else
  node "$checker"
fi
