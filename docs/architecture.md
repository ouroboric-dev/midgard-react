---
title: midgard-react architecture
status: draft
date: 2026-10-12
related: [https://github.com/ouroboric-dev/yggdrasil/blob/main/docs/2-engineering/specs/2026-10-11-yggdrasil-v0-spec.md]
style: reference
---

# midgard-react architecture

The Midgard realm's React flavor: implementer prompt, devcontainer stack layer, templates and checks for
web frontends.

Midgard is the realm of web frontends, and this is its React flavor (realm leaf naming, Yggdrasil
change proposal `2026-10-17-realm-leaf-naming`).

## Responsibilities

- Holds the recipe of a React web leaf (spec §9, as changed by realm leaf naming): the `implementer`
  prompt, the React devcontainer stack layer, the web leaf template and its checks, under the role
  names every build realm shares.
- Holds no graph and no stage prompt. Voluspa's `software` graph holds the stages (spec §4.2) and the
  prompts of the planners and the reviewers; this realm is a flavor that a project's leaf pins. The api
  leaf's recipe is `helheim-go`'s.
- Its templates are copied into products, so they are MIT-licensed (`templates/`).

## What is here

- `pack.yaml`: the leaf recipe (template, implementer prompt, the ladder by name), the check scripts, and
  the sandbox: two images built from `devcontainer/`, the leaf's stack (`web`) and the one for acceptance
  checks (`acceptance`, with Go).
- The stack's Go is 1.26.12 (`golang:1.26.12-bookworm`, by digest; the repo's own devcontainer takes the same
  image). Why: GO-2026-6809 (`crypto/x509`, fixed in 1.26.10) is reached from the API template, GO-2026-7052 is
  fixed in 1.26.12, and the stack builds the API's release too. The 1.26.10 image was younger than RR-13's two
  weeks: the founder approved the exception on 2026-10-23, as for `helheim-go`. The 1.26.12 image is also younger
  than two weeks; EX-2026-003 (yggdrasil `standards/urd/exceptions.yaml`, yggdrasil#308) covers it for this repo
  until 2026-12-22, and B-401 then removes the record once the image is two weeks old.
- `prompts/implementer.md`: the implementer prompt, the only prompt here. The graph's other prompts are
  Voluspa's. For the user interface (spec §9.4) it points the implementer at its input `ui-design`: `ui.md` and
  the screens' prototypes, which Odin writes into the leaf's `.ygg-inputs/ui-design/` for the session, and the
  design input's reference in `design/`. A screen or a component the design lacks is answered `blocked`: only the
  UI gate changes the design. In a leaf that holds `screen-model.md`, it says to follow that file and to run
  `web-boundaries.sh` before stopping; in any other leaf that section is skipped.
- `devcontainer/Containerfile` and `devcontainer/checks/`: the stack and the ladder's scripts. `web-static`,
  `web-unit`, `web-tdd` (new tests fail on the commit the task started from), `web-contract` (when Odin wrote the
  consumed API leaf's contract to `.ygg-inputs/api_contract/openapi.yaml`, as `leaf.contract_copy` asks, it compares
  the copy with it as `accept-e2e` does, and fails with the same words), `web-deps` (the
  dependency policy of `config/deps-policy.json`: pinned minor lines, minimum patched versions, then the
  audits the policy names), `web-security`, `web-e2e` (Playwright against the built app and a Prism mock of the
  contract), `web-a11y` (below) and, first, the UI checks `web-tokens` and `web-boundaries` (below) make the
  leaf's ladder.
  `accept-e2e` is the acceptance run: on a snapshot of the project it checks the API still keeps what the
  web app's copy of the contract promises (the copy may lag; the API may not break it), builds and starts
  the API against Postgres and the sandbox's SeaweedFS (the service `s3`; `YGG_S3_ENDPOINT` moves it) with the
  runtime's names (`PORT`, `HOST`, `DATABASE_URL`, `DATA_DIR`, `S3_*`), serves the built app with the baked
  `serve.mjs` (`devcontainer/checks/config/`, byte for byte `templates/web/serve.mjs`), and runs the Playwright
  specs with `YGG_E2E_STORE=1`: a real store is behind `/<bucket>/`. In `web-e2e` the flag is unset, so a spec
  stubs the store there (for example with `page.route` on `/<bucket>/`) and uses the real one in the acceptance run.
  Before the specs, the contract probe (`lib/probe.mjs`) calls every operation of the API's contract through the
  web server and fails one that gets an answer the contract does not declare, or the answer of a path with no route.
- A binding contract (change 2026-12-12-binding-contract-and-scenarios): in a run whose graph writes the API's whole
  contract before any code, Odin gives every check `YGG_CONTRACT_SHA256`, the contract's SHA-256 as 64 lowercase hex
  digits, and `YGG_OPERATIONS`, the operations built so far (the done tasks' and the current task's) by
  `operationId`, separated by commas or spaces. With the hash, `web-contract` fails a copy
  (`contracts/api.openapi.yaml`) of other bytes, a missing one or one that is not a regular file with a `policy`
  failure, before anything else. With the list, the contract probe calls only the built operations, names the
  others as not built yet, and fails an id the contract lacks. Without either variable (or with an empty one), both
  are as they were. The implementer prompt's paragraph on a binding contract is the Go realm's word for word.
- The scenarios (same change, CS-T14): `accept-scenarios.sh`, the check `scenarios`, runs the feature files of
  `YGG_SCENARIOS` (default `docs/scenarios`) that the tag expression `YGG_SCENARIO_TAGS` chooses, with playwright-bdd,
  against the product started by `lib/product.sh`, as `accept-e2e` starts it. Its step patterns are
  `checks/scenarios/steps.txt` (Gungnir's subset of Cucumber Expressions), defined once in `checks/scenarios/steps.js`, run with the config `checks/scenarios/playwright.config.ts`:
  browser steps go to the web port, "I call" to the API's own port, by `operationId`. playwright-bdd, Playwright,
  `@cucumber/gherkin` and `@cucumber/cucumber-expressions` come from `devcontainer/scenarios/` (a lock file of its
  own, installed at `/opt/ygg/scenarios`). The typed result has one failure per failing scenario: its id as the test,
  the failing step and the error as the message, the step's line as the location; one failure, "the product did not
  start", when it does not, and the kind `service` when Postgres or the store does not answer. The third reader
  (`scenarios_test.go`) holds those packages to Gungnir's scenarios corpus, from the Gungnir that `go.mod` pins.
- `devcontainer/checks/protected-common`: the files that configure the checks of every product, one git
  pathspec a line: the CI and dev container (`.github/`, `.devcontainer/`), `.pre-commit-config.yaml`, the
  markdown, YAML, shell and secret-scan configs, and the licensing files. `web-protected.sh`, the first step of
  every rung, adds the web names (`.npmrc`, `eslint.config.*`, `.eslintrc*`, `tsconfig*.json`, `vite.config.*`,
  `vitest.config.*`, `vitest.workspace.*`, `playwright.config.*`, the theme generator `theme.mjs`, the base
  components' `src/components/ui/recipes.css` and the screen model's mark `screen-model.md`) and refuses a task's
  change to any of them: added, changed, deleted, moved, swapped for a symlink, untracked or ignored by `.gitignore`, against `main`.
  `main` is the branch: a tag or another ref called `main` does not count. The `**/` entries skip
  `node_modules/`, where installed packages keep config files of their own, in the listing of untracked files
  only: a tracked file there is a change. The root-anchored entries (`.github/`, `.devcontainer/`, `.reuse/`,
  `LICENSES/`) skip nothing, and go to `git` without their trailing slash, so a folder swapped for a symlink is
  caught too; the root `.npmrc` is named plain as well, so a folder of that name is caught. With no `main`, a
  missing or empty list, or a failing `git`, the rung fails. The file is shared: the Go realm keeps a
  byte-for-byte copy, and `check-repos.sh --check shared` fails when they differ. The Containerfile bakes it
  with the folder into `/opt/ygg/checks`. The rungs still run the tool configs baked beside the scripts, not
  the leaf's.
- Accessibility (`web-a11y`, per task, after `web-e2e`; spec §9.5, UI checks): it builds the app with the baked
  configs, serves it with the baked `serve.mjs` in front of the Prism mock, and runs axe-core on every page in light
  and in dark (the browser's setting and `data-theme` both), at 1280 pixels wide; a violation of any default rule is a
  finding with the page, the mode, the rule and the element, and what axe cannot decide goes to the log only. The
  pages are the routes of the app's router, read in the browser (TanStack Router's `window.__TSR_ROUTER__`, taken
  before the page's scripts run), and every other `.html` file of the build; a route with a parameter is opened at
  the first link a page has to it, or else with `1`. An app that makes no such router fails. axe-core and the
  Playwright library come from `devcontainer/a11y/` (a lock file of its own, installed into the image at
  `/opt/ygg/a11y`), never from the leaf; the check reads no setting of the leaf, and axe runs in an isolated world
  the page's scripts cannot reach. axe-core is MPL-2.0: it is installed unchanged in the factory's image and copied
  into no product. Not covered: a screen that only a state reaches (not a route of its own), a narrow screen's
  layout, the inside of a frame, a hover or pressed look drawn with `filter`, and an app that behaves otherwise
  under an automated browser.
- The theme (spec §9.4, UI realms): a run puts the design input at the leaf's `design/`, in a commit on top of
  the template. `templates/web/theme.mjs` (Node's standard library) writes `src/theme.css` from it: the input's
  `@font-face` rules (the build serves the font files as the product's own), its `tokens.css`, the shadcn/ui
  variables made from the contract's properties, and Tailwind's `@theme` with the stock colours, fonts, weights,
  sizes, line heights, corners, depths, easings and breakpoints taken out and the design's put in (spacing steps
  are `s1`, `s2`, … beside Tailwind's multiples). It also writes the `data-gap` rule of the layout classes (below), once
  for each step of the input's spacing scale, into the layer of the recipes. The file is not committed: `npm run dev`, `npm run build` (so
  `run.sh` and `release.sh`) and `init.sh` make it, and the rungs that build (`web-static`, `web-e2e`,
  `web-a11y`, `accept-e2e`) make it with the copy baked in `devcontainer/checks/config/theme.mjs` (byte for byte the
  template's), never the leaf's (a leaf with no `theme.mjs`, made from an older template, is left alone). A task
  may not change the leaf's `theme.mjs`. With no `design/` the theme holds no value; a `design/` it cannot read
  fails the build.
- The base components (`templates/web/src/components/ui/`: button, link, field, card, message, navigation, image,
  icon): their recipes are one stylesheet, `recipes.css`, in Tailwind's components layer, written with the theme's
  properties and the recipes' own numbers, as the design input's `reference/components.css` builds them (where the
  token contract's text and the reference differ, the reference is followed, since the product is compared with it).
  The one recipe shadow, the framed image's, is `--frame-shadow`, which `theme.mjs` writes. A task may not change
  `recipes.css` (`web-protected.sh`): its numbers are the recipes' own, which no token names and the token check does
  not judge. A component of the product's own gets its recipe in a stylesheet of its own. A checkbox or a radio button
  in a `Field` keeps its own size and stands before its label, beside it. `src/lib/design.ts` reads
  the company's variants (`design/tokens.json`, its `components` key only, and the length of `space`, so nothing else of
  the file is bundled), the logo (`design/logo/logo.svg`, `logo-dark.svg`) and the mark (`mark.svg`, `mark-dark.svg`;
  a company may have none) with Vite's globs, which match nothing while there is no
  `design/`: the template then builds with each component's first variant and the product's name for a logo. A
  variant the contract does not have fails the leaf's tests and the page. `/styleguide`
  (`src/routes/styleguide.tsx`) renders every component, variant and state, the layout classes and the logo, follows
  the reader's mode and can force light or dark; no page links to it. Each specimen carries `data-component`, `data-variant`, `data-state` (and
  `data-tone` on a message); inner parts carry `data-part`. A `data-state` of `hover`, `active` or `focus` draws as
  the pseudo-class does.
- The layout classes (change `2026-12-07-ui-design-quality`): `recipes.css` holds `ds-page` (`data-width="narrow"` for a
  page of fields), `ds-stack`, `ds-row`, `ds-grid` and the rhythm of plain content inside a page, under the names and
  with the rules of the design input's `reference/components.css`, so a prototype's layout classes are the product's.
  They name the spacing scale and the target only. `data-gap` takes a step of the scale; `theme.mjs` writes its rule for
  each step the input has. The stylesheet is a translation, not a copy (a button is `.ui-button`), and two things keep
  it in step: `TestTheTemplateHoldsTheLayoutRulesOfTheReference` compares every layout rule of each fixture's
  reference with the template's, declaration by declaration, and the browser tests and the fidelity check compare what
  is drawn. One declaration is the template's own: a plain list in a page keeps its markers, which Tailwind's reset
  takes away and the reference shows. `/styleguide` and the example screen are laid out with the classes.
- The logo of the mode: `Logo` (`src/components/ui/logo.tsx`) is the one way to place the company's logo, or its mark
  (`mark`). It shows the light file, and the `-dark` file in dark mode: the reader's device, or `data-theme` on the
  page, as the tokens follow both. A company with no mark shows its logo; with no dark file, the one file; with no
  logo, the product's name. `Navigation` uses it.
- The screen boundaries (`web-boundaries`, the rung `boundaries`, per task, after `tokens`; spec §9.5, UI checks):
  it applies to a leaf whose commit the task started from (`main`) holds `screen-model.md` at its root, in any form,
  and passes any other, saying why; the working tree and a `main` that moved since do not decide. With no `main`, a
  failing `git` or a checker that dies, it fails. `web-protected.sh` refuses a task that adds, changes, deletes or
  links the file, in every web leaf. The rung installs nothing, runs nothing of the leaf and creates nothing in it:
  it runs the checker below from the image, where `devcontainer/screen-model/` is copied to `/opt/ygg/screen-model`
  (root's, installed as its lock file says, with package scripts off), and makes its typed result from the checker's
  `--json` report. The web template holds the
  mark, so a new leaf is checked; a leaf made from an earlier template has none and needs no change.
- The screens' capture (`web-screens-build` and `web-screens`, the rungs `screens-build` and `screens`, last in the
  ladder, per task; spec §9.5, "Screens, build" and "Screens, capture"; `leaf.captures` names `screens`). Odin gives them
  the task's views in `YGG_SCREENS`, a JSON list: `id` (the screen), `state` (optional), `address`, `prototype` (the
  file of the prototype page in `.ygg-inputs/ui-design/ui/`, which Odin writes after the build) and, with a state,
  `answer` (`method`, a `path` of the contract, `status`). With no view, both do nothing (the capture only empties its
  folder). The capture installs nothing and reads no setting of the leaf: it empties `/tmp/ygg-captures`, serves
  `dist/` with the baked server in front of Prism, which mocks a copy of the contract with no `security` requirement
  (`lib/contract.mjs`, which reads the contract with the `yaml` package of the a11y project), and runs
  `lib/screens.mjs`. For each view, in light and dark at 390, 820 and 1280 pixels, it writes
  `<screen>.<state or _>.<mode>.<width>.<built or prototype>.png`: the full page, cut at 1600 pixels, under a caption
  of 32 pixels that a page of its own draws (screen, state, mode, width, side; both paths when the app led elsewhere;
  the count of errors the page raised). A state's answer is asked of Prism with a `Prefer: code=` header on that
  method and path only. Before a built view loads, the capture writes a fixed sample session and nothing else:
  `localStorage` key `session` with the value `sample` (`addInitScript`) and the cookie `session=sample` on the app's
  origin (`addCookies`). The names are constants of the check, never read from the leaf's packages; a guard that reads
  another name still redirects, and the caption says so. The prototype gets no session. The browser loads the app's origin only: an image the build does not hold, or from another
  origin, is a grey placeholder, every other request and every socket is refused, and downloads and service workers
  are off. The prototype page loads with scripts off, from a made-up origin, with the files of its own folder and
  nothing else: what Odin wrote beside the page (`tokens.css`, `fonts.css` and the fonts, `components.css`,
  `recipes.css`, `logo/`, `placeholder.svg`). So its picture is of the styled page: the company's colours and faces,
  the logo's file of the mode, and Odin's placeholder where the product shows a photo. A request for anything that is
  not a file under that folder is refused, a picture too (another origin, a file address, `..`, a link that leads
  out), and a page that asks to go elsewhere stays where it is. The picture is taken once the mode is set
  (`prefers-color-scheme`, and `data-theme` on the root) and the faces are loaded.
  An address that matches no route of the router, a page that does not
  settle in 20 seconds, a prototype that is missing, a picture over 2 MiB or pictures over 18 MiB are findings; the run
  ends within 5 minutes.
- The render command (`web-render.sh`, the check `render`, which `leaf.renders` names; change
  `2026-12-07-ui-design-quality`, "the measured check"). It is no rung of the ladder and it reads no leaf. In the UI
  design stage Odin writes one folder for a screen, starts a sandbox on the `web` image with no network and that
  folder as its working folder, and runs the command. The command draws the pages in the pinned browser and runs in
  them the rule script it is given. It knows no rule and no number of a rule: the rules are Odin's, one set for every
  realm. The protocol:
  - The working folder holds `pages/` (the `.html` pages and what they load beside them: `tokens.css`, `fonts.css`
    and the fonts, `components.css`, `recipes.css`, `logo/`, `placeholder.svg`) and `rules.js`: comments, then one
    function.
  - `YGG_RENDER` is the job, a JSON object: `pages` and `rules` (paths in the working folder), `config` (an object,
    given to the rules as it is) and `draws`, a list of 1 to 32. A draw has `page` (a path in `pages`), `name` (the
    picture's file name), `width` (a whole number from 320 to 1280), `mode` (`light` or `dark`) and `measure` (`true`
    or `false`). A path is plain names with `/` between them: no `..`, no absolute path, no link that leads out of
    its folder. A name is a plain file name that ends in `.png`, used once. `rules` and `config` are read only when a
    draw measures. A job that is not so is refused before the browser starts.
  - `YGG_RENDER_OUT` names the folder of the results (Odin sets `/tmp/ygg-render`). It must be outside the working
    folder, and it is made new first: what an earlier run left is removed, and a link in its place is removed, not
    followed. A run that passed leaves one PNG for each draw, under the draw's `name`, and `measure.json`:
    `{"browser": "chromium <version>", "draws": [{"name", "target", "findings"}]}`, the draws in the job's order.
    `target` is the draw's `page`. `findings` is what the rules returned for that draw, and `[]` for a draw with
    `"measure": false`.
  - A draw is a new page, 900 pixels high at its width. The mode is set both ways, for light and for dark: as the
    system's (`prefers-color-scheme`) and, once the page is loaded, as `data-theme` on the root. Then the
    transitions that the mode started are ended and the faces the page shows are loaded. With `measure`, the content
    of `rules.js` is evaluated in the page, it must be a function, and it is called with `config`. It returns the list
    of findings, or an object that holds the list as `findings`, as Odin's does; the list is written as it is. Then
    the picture: the full page at the window's width, cut at 1600 pixels, at most 2 MiB, with no caption.
  - The pages are not trusted. Page JavaScript is off, so no script of a page runs; the rules are evaluated from
    outside the page, which the pinned browser still does. The browser gets the files under `pages/` and nothing
    else: a page is served from a made-up origin, a request for anything that is not a file under `pages/` is
    refused (another origin, a file address, `..`, a link that leads out), and a page that asks to go elsewhere
    stays where it is. Downloads and service workers are off.
  - It exits 0 only when every picture and `measure.json` are written. A failure is one line on stderr: exit 1 when
    a draw failed (the page did not settle in 20 seconds, a picture is out of its bounds, or the rules failed: their
    own error is never an empty list), 2 when the job is not as promised or the run was stopped after 5 minutes, 3
    with no browser. A failed run leaves no `measure.json`. It writes no `ygg.check/v1` result.

  The browser's side is `lib/render.mjs`. `render_test.go` draws Odin's fixture pages with a copy of Odin's rules
  (`testdata/render/`, fixtures only: the image never holds them) and finds the faults of Odin's table.
- The screen model's checker, `devcontainer/screen-model/check.mjs` (spec §9.4, §9.5): run in a leaf's top folder,
  it places every script of `src/` in a zone by its path (screen type, hook, view, component, `lib`, API client, schema, `data`, wiring, test) and judges each import, in every
  written form, against the zones' import table and the presentation list of packages; a screen type holds only
  types. It also refuses the ways around: the network's globals and `/api` strings in a screen type, a view, a
  component, `lib` and wiring; `eval`, `require` and an `import()` with no literal address; `import.meta.glob` but
  `lib`'s under `design/`; a symbolic link anywhere in the leaf (installed packages aside); a script in `public/` or
  in `index.html` other than `/src/main.tsx`; and an import of the leaf by its own package name. A finding is
  `file:line: screen-model/<rule>`. It parses each script with TypeScript, the one package of its own project (the
  template's version, with its lock file), found from the checker's folder; it runs nothing of the leaf and reads no
  setting of it (of a `package.json` only the name, to refuse that import), so the alias `@/` and the lists are in the
  checker. What it cannot follow to a file or a package is a finding.
  The web template holds a copy, `.github/screen-model/check.mjs`, the same bytes, and the job `test` of its CI runs
  it after the install, where it finds the TypeScript of the leaf's own packages
  (`TestTheProductsCIRunsTheBoundaryCheck`; the copy is MIT by `REUSE.toml`'s path rules). Every rung refuses a task's
  change under `.github/`. A product keeps the checker it was created with.
- The UI checks (spec §9.5): `web-tokens.sh` (the check `tokens`, first in the ladder) installs nothing and runs
  nothing of the leaf; its reader is `devcontainer/checks/lib/tokens.mjs` (Node's standard library). Design copy:
  the sha256 of `design/`, computed as Odin computes it, must be the one Odin gives in `YGG_DESIGN_SHA256` from the
  run's record, of the run's design input or, without one, of the leaf's own `design/` at the commit that its branch
  starts from; with none given the check fails, and a link or a git file in `design/` fails it. Token use: no colour
  (hex, a colour function, a named colour in a style), font family, font size, radius, shadow or duration written as
  a value, in CSS, in a style a script or a page names, in a Tailwind arbitrary value, or in a stock class that holds
  one; a custom property the source defines is judged where such a value reads it. It reads `src/` (not the generated
  `src/theme.css`, while the leaf has `theme.mjs`), `index.html`, the sheets, pages and scripts of `public/`, and any
  file of the leaf those import. No file or comment of the leaf configures or silences it. It reads text: a value
  put together at run time, and numbers that are none of these (widths, border widths, offsets), it does not find.
- The fidelity check (spec §9.5, merge gate): `lib/fidelity.mjs` has the stack's headless browser (its Chromium,
  with the library of `devcontainer/a11y/` baked at `/opt/ygg/a11y`, not a package of the leaf) draw the built `/styleguide` and the design
  input's `reference/playground.html`, in light and dark at 390, 820 and 1280 pixels, and compare the computed
  styles of every base component, variant and state, and the size of the icons and logo. Each `data-state` specimen
  is compared with the reference put in that state, and so is the default specimen the browser itself puts in it.
  Each difference is a failure naming the component, the state, the mode, the width, the property and both values
  (a result holds 100: one of each kind comes first, and the last says how many more the log has). It compares the
  layout too: the page (and the narrow one), the space between a page's sections, a stack, a row and a grid with their
  own gap and with each `data-gap` step of the reference's scale, a link that stands alone in a row, and a checkbox and
  a radio button in a field; the reference's own element is put in the state compared (`data-width`, `data-gap`, the
  control's `type`). The logo and the mark that `/styleguide` shows must be the design input's file of the mode
  (`design/logo/`), for the reader's mode and for the other one set with `data-theme`. The list of
  specimens is the check's own, so a specimen left out or hidden is a finding, as is one the reference lacks: a
  reference made before the layout classes is made again with the brand tools, and a leaf made from an earlier
  template takes the template's recipes and styleguide. The
  styles are read in a browser world the page's scripts do not reach; the reference's scripts do not run and it
  loads nothing; a reference page that is a link, or that changed while the leaf was built, is a finding. The
  product is served from `dist/` by the script itself (a file, else, in the standalone shape, the address's `index.html`, else the app's), with
  no API and no other server. It runs in the acceptance
  run of a pointer move (`accept-e2e.sh`, after the web build and before the leaf's specs), so at the merge gate and
  not in a task's loop; `web-fidelity.sh` (the pack's `fidelity` check, no rung of the ladder) runs it alone in a
  leaf. A leaf with `theme.mjs` and no `design/` fails; one with neither has nothing to compare. What it proves is
  that `/styleguide` looks as the reference does: that the product's screens use those components is for the token
  check and the reviewers.
- `templates/web/`: the leaf a new web app starts from: Vite, React, TypeScript, Tailwind, TanStack Router
  and Query, a typed client for the contract, the base components and a Playwright spec. It has the screen model's
  shape (spec §9.4): an example screen, `src/screens/home/` (screen type, hook, view, a test of each of the last two),
  which `src/routes/index.tsx` only joins, and at its root `screen-model.md`, the rules for people and agents with a
  section "For reviewers", the same bytes as its source `devcontainer/screen-model/screen-model.md`
  (`TestTheTemplateAsScaffoldedKeepsTheScreenModel`; `REUSE.toml`'s path rules make the source AGPL and the template's
  copy MIT, as for `theme.mjs`). It also holds the
  leaf run contract's `run.sh` (change proposal `2026-10-21-leaf-run-contract`): with `PORT` set it builds the
  bundle with `npm run build` and serves it with `serve.mjs` (Node's standard library) on `$HOST:$PORT` (`HOST`
  defaults to `127.0.0.1`; the product start sets `0.0.0.0` and port 3000). `serve.mjs` answers the bundle with an
  `index.html` fallback, forwards `/api/` to `API_URL` with `X-Forwarded-Host` and `X-Forwarded-Proto`, and forwards
  the bucket's path (`/$S3_BUCKET/`, `ygg-store`) to `S3_ENDPOINT` unchanged and with no `X-Forwarded-*` header
  (delta §9.3; `TestServeForwards`). `vite.config.ts` keeps the dev server's own proxy. `run.sh` installs nothing
  (`init.sh` does), exits non-zero with a message when `PORT` is unset or `node_modules` is missing, and is not a
  protected file. `TestRunScriptStarts` starts it from a copy of the template and waits for the port.
  `release.sh` (gallery-runtime T17) builds the release the product start runs: with `OUT` set it runs
  `npm ci --ignore-scripts --no-audit --no-fund` and `npm run build`, then writes `OUT/dist`, `OUT/serve.mjs` and an
  `OUT/run.sh` that checks `PORT` and runs `exec node serve.mjs` in its own folder, so the release starts with Node
  alone (no npm, no `node_modules`) and holds only regular files. `TestReleaseScriptStarts` builds it from a copy
  with no `node_modules` and starts it with a `PATH` that holds `node` and no `npm`.

## The standalone shape

A web leaf that consumes no leaf is standalone (Yggdrasil change `2026-12-23-web-only-product`). `pack.yaml` says
so in `leaf.standalone`: the template `templates/web-standalone/`, no service, the settings `PORT` and `HOST`, a
ladder with the rung `pages`, and the commands of the rungs that build or serve. Each of those is the same script
with the argument `standalone`. A rung knows the shape from that argument only, never from a file of the leaf, so no
change a task makes to its leaf changes what is checked. An argument a rung does not know is refused.

- The template has no API of its own, no contract and no API client. `src/routes/pages.ts` lists the addresses.
  `vite.config.ts` renders each one at build time and writes `dist/<address>/index.html` with its title, and
  `dist/404.html`. The server-side entry is written in the config, not in `src/`. The build fails when the list and
  the router's routes differ, or an address takes a parameter.
- `serve.mjs` answers each address with its page and any other path with 404. An outside API is named by the file
  `outside-api.url` (one http or https origin; the server does not start on anything else) or by `API_URL`, which
  takes its place. It forwards only `GET` and `HEAD` under `/api/`, without cookies or credentials, and refuses a
  redirect to another origin. With `API_URL` set and empty it forwards nothing. `release.sh` puts the file in the
  release.
- The rungs use `devcontainer/checks/config/standalone/`, byte for byte the template's build config and server.
  With no `contracts/api.openapi.yaml`, `contract` passes and says so, unless the commit the task started from had
  one or `outside-api.url` is there: then it fails. With no contract no mock is started; with one, the mock
  stands for the outside API. Every rung that serves sets `API_URL` to the mock or to nothing, so no check calls
  the real service.
- `web-pages` (the rung `pages`, after `a11y`) opens every `.html` file of the build with scripts off and fails a
  page with no heading or no text beside its headings.
- The acceptance run takes the shape from its command too: `accept` with `standalone` checks the web app with no API,
  also in a project that has one, and without the word it fails when the folder of the API is not there. Odin gives the
  folders of the leaves in `YGG_WEB_DIR` and `YGG_API_DIR`. With `standalone`, no `YGG_WEB_DIR` and an API at `repos/api`,
  as a ygg from before those variables runs it, the check fails and asks for a newer ygg. The scenarios check takes the
  shape from the product's layout: with no API leaf, the web app is built and served as standalone (`lib/product.sh`).

## Routing

Voluspa's graph ships the routing indexes (spec §8). A contract file is a file whose name ends in `openapi.yaml` or `openapi.yml`. The web template keeps
its copy of the API contract in `contracts/api.openapi.yaml`, and a test checks the name. A byte-identical copy
of the API's contract is an `extracted` edge. A copy with the same title and other bytes is `inferred`. Keep the
copy current, or the gate escalates. The pack sets no `routing` block.

## Tests

`go test ./...` checks the pack against Gungnir's schemas and the implementer prompt; runs the scripts on
small leaves with stand-ins for the image's tools (and python3 for the servers); and builds the template,
which needs the npm registry the first time (set `YGG_REQUIRE_TEMPLATES` to fail instead of skipping when
it cannot be reached). The theme's and the components' tests give a scaffolded copy a fixture design input; some of them read the
built product in the template's Playwright Chromium (the components' one compares each specimen of `/styleguide`
with the fixture's reference page; the layout's one puts the same content into both pages and reads how it is laid
out, and which logo each mode shows) and skip when there is none, as in this repo's CI (set `YGG_REQUIRE_BROWSER` to
fail instead). The fixtures' references are made with the brand tools of the company side; the first fixture has a
mark and the second none. So do the fidelity check's tests that draw a page: they run `web-fidelity.sh` on a scaffolded leaf,
as it is for each fixture and with a deliberate drift for each family of properties, with the leaf's Playwright in
place of the stack's (`YGG_PLAYWRIGHT`). The accessibility check's tests do the same, with its own packages
installed in a temporary copy of the image's layout. The image and the tools in it are checked on a real engine (Phase 5b,
v0-H14).

## CI

`.github/workflows/ci.yml` has one job, `test`, the required check on `main`. It runs in the Node image (the
template tests need `npm`) with `git`, `python3` (the e2e test's servers) and `gcc` (for `-race`) installed by
`apt-get`, and Go from `actions/setup-go`, without `go.work`,
and runs `gofmt`, `go vet`, `go test -race -v` as the non-root user `node`, and `govulncheck`. The tests get 25
minutes (the job 30): the template tests scaffold and build real products, and `go test` stops at 10 by default. It sets
`YGG_REQUIRE_TEMPLATES`, so the template tests fail instead of skipping when the npm registry cannot be
reached. The pr-bot cannot change the workflow; the founder pushes changes to it.

The web template carries its own CI (`templates/web/.github/workflows/ci.yml`), so a product's first commit
has the required check `test` too. It runs in the same Node image as the `web` stage of the Containerfile, from the AWS public registry at the same digest (OU-WI-05)
(no `apt-get` step, no service, no Playwright) and runs `npm ci --ignore-scripts`, `lint`, `typecheck`,
`test` and `build`. `TestTemplateCI` keeps it in step with the Containerfile and `package.json`. Every rung
of the web ladder refuses a task's change under `.github/` (`web-protected.sh`), so only the product's people
change the workflow. Its lint and typecheck use the leaf's own tool configs, which the ladder does not read but
also does not let a task change. The `lint` script is `eslint --no-config-lookup -c eslint.config.js .`
(`TestTemplateCI` pins it): ESLint reads the one protected config at the top and looks for no other.

## Depends on

- Gungnir's schemas.
- Havamal's `ponytail-review` skill, for the reuse review and the simplicity reviewer.
- Voluspa's `software` graph, which a run names with `--graph`. The graph's `implement` node takes this
  realm's `implementer` prompt, template and checks from the leaf that pins it.

## Source

The v0 engineering spec, §2.1, §9, and the change proposal realm leaf naming. When this page and the spec differ, the spec wins.
