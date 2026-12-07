#!/bin/bash
# The render command (change ui-design-quality, "the measured check"; pack.yaml leaf.renders names its check): the
# realm's pinned browser draws the prototype pages of a UI design and runs in them the rule script it is given. It is
# no rung of the ladder and it reads no leaf: Odin runs it in the UI design stage, in a sandbox with no network, on one
# folder that Odin wrote. It knows no rule: the rules and their numbers are Odin's, one set for every realm.
#
# Run in the working folder, which holds the pages (the .html pages and what they load beside them: stylesheets, fonts,
# the logo, the placeholder picture) and the rules.
#   YGG_RENDER      the job, a JSON object: {"pages": "pages", "rules": "rules.js", "config": {...}, "draws": [{"page":
#                   "home.html", "name": "home._.light.390.png", "width": 390, "mode": "light", "measure": true}]}.
#                   Every path stays in the working folder and a page is a file under pages; a name is a plain file
#                   name that ends in .png; 1 to 32 draws; a width from 320 to 1280; a mode light or dark.
#   YGG_RENDER_OUT  the folder of the results (Odin sets /tmp/ygg-render), outside the working folder. It is made new
#                   first. A run that passed leaves in it one PNG for each draw, under the draw's name, and
#                   measure.json: {"browser": "chromium <version>", "draws": [{"name", "target", "findings"}]}, the
#                   draws in the job's order, target the draw's page, findings what the rules returned ([] for a draw
#                   with "measure": false).
# For each draw: a new page at the width, 900 pixels high, in the mode (the system's, and data-theme on the root); the
# faces loaded; with measure, the content of the rules file called as a function with the config; then the picture, the
# full page cut at 1600 pixels, at most 2 MiB. No script of a page runs, and nothing loads but the files under pages.
# The browser's side is lib/render.mjs, which says the rest. It exits 0 only when every picture and measure.json are
# written; any failure is one line on stderr and another exit code (1 a draw failed, 2 the job is not as promised or
# the run was stopped, 3 no browser). It ends within 5 minutes. It writes no ygg.check/v1 result.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
rc=0
timeout -k 5 290 node "$here/lib/render.mjs" || rc=$?
if [ "$rc" -eq 124 ] || [ "$rc" -eq 137 ]; then
  echo "render: the drawing did not end in 5 minutes" >&2
  rc=2
fi
exit "$rc"
