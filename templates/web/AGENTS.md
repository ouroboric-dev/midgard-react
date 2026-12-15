# AGENTS.md: web

The React web app of this product. It talks to the API only through `contracts/api.openapi.yaml`.

Follow the Yggdrasil invariants:
<https://github.com/ouroboric-dev/yggdrasil/blob/main/AGENTS.md#invariants>
This file only adds rules for this leaf. Read `docs/` for the design; this file says how to work here.

## Work here

- `npm ci` first (`./init.sh`). Then `npm test` (unit tests), `npm run lint`, `npm run typecheck`,
  `npm run build`, and `npm run test:e2e` (Playwright, against the built app and an API behind it).
- Run one file or one test alone (OU-WI-10): `npm test -- src/lib/utils.test.ts`, `npm test -- -t '<name>'`,
  `npm run test:e2e -- e2e/smoke.spec.ts -g '<name>'`; the full `npm test` stays the CI verdict.
- Stack: React, Vite, TypeScript (strict), Tailwind, shadcn/ui style components in `src/components/ui`,
  TanStack Router for pages and TanStack Query for data. Uploads use Uppy with presigned URLs.
- Pin every dependency to an exact version (`x.y.z`; `~x.y.z` also passes the factory) and commit `package-lock.json`. A new dependency needs a reason
  the standard library, the browser and what is here cannot give.

## Rules for every change

- **Test first.** A new test fails on the parent commit, for the reason the task gives. The factory
  checks this: a change to code without a new or changed test is refused. Unit tests are `*.test.ts(x)`
  beside the code, with Vitest and Testing Library. One Playwright spec in `e2e/` per acceptance criterion
  that a person does in the browser. A spec stubs the store only when `YGG_E2E_STORE` is unset: the factory's
  rung has no store, so stub the calls to `/<bucket>/` (with `page.route`, for example). The bucket is `ygg-store`.
  Stub `/ygg-store/...` with the upload URL the API contract's example gives (which should use the bucket's path),
  or stub the API call that returns the upload URL too. When `YGG_E2E_STORE` is `1` (the acceptance run), a real
  store is behind `/<bucket>/` through the app's port: use it and stub nothing.
- **The contract is a copy.** `contracts/api.openapi.yaml` is the API leaf's contract as this app uses it.
  The task gives you the contract text when the API changes: copy it exactly. After a change, run
  `npm run gen:api`; `src/api/schema.d.ts` is generated and committed, never edited by hand. The
  copy may lag behind the API; the acceptance run fails if the API takes away or changes what the copy
  promises.
- **Keep to the screen model, `screen-model.md`.** It binds every change: each screen's type, hook and view, what
  each may import, and what a view never does.
- **Call the API through `src/lib/api.ts`,** from a screen's hook or from `src/data`. The client is typed by the
  contract. Never write `fetch` against a URL by hand, and never put a server address in the code: the browser calls
  `/api`. Every path of the contract starts with `/api/`, and the client takes it as it is (`api.GET("/api/healthz")`):
  that path is the request's path and the API's route, unchanged on the way.
- **Photo bytes never pass through the API.** Uploads and downloads use presigned URLs the API hands out.
  Thumbnails are made in the browser. Large downloads stream to disk.
- Handle every state a user can see: loading, empty, error, and the result. Forms validate before they
  send, and the server's answer wins.
- No secret, token or real person's data in the repository, in a test or in a log line.
- Accessible by default: real buttons and links, labels on inputs, text alternatives.
- **Do not change the files that configure the checks.** They are `.github/`, `.devcontainer/`,
  `.pre-commit-config.yaml`, `.npmrc`, `eslint.config.*`, `.eslintrc*`, `tsconfig*.json`, `vite.config.*`,
  `vitest.config.*`, `vitest.workspace.*`, `playwright.config.*`, `theme.mjs`, `src/components/ui/recipes.css`, `screen-model.md`, `.markdownlint*`, `.yamllint`, `.yamllint.yaml`, `.yamllint.yml`,
  `.shellcheckrc`, `shellcheckrc`, `.gitleaks.toml`, `.gitleaksignore`, `REUSE.toml`, `.reuse/`, `LICENSES/`, `LICENSE` and `*.license`, and the
  scripts in `package.json`. The factory refuses a task that adds, changes, deletes or links one. If a check
  is wrong, say so in your report; do not edit the file.

## Layout

- `src/main.tsx`, `src/router.tsx`: the app and its routes. A file in `src/routes` only joins a screen's hook and view.
- `src/screens/<screen>/`: one screen: `screen.ts` (what it shows and can do, types only), `hook.ts` (calls the API),
  `view.tsx` (draws it) and their tests. `src/screens/home/` is the example.
- `src/data`: adapter code that screens share (the session, query keys, common API errors).
- `src/components`: shared components, which never call the API; `src/components/ui` are the base ones (shadcn/ui style): `Button`, `Link`,
  `Field`, `Card`, `Message`, `Navigation`, `Image`, `Icon`. Their looks are the recipes of the design system
  (`recipes.css`), in the variant the design input names (`src/lib/design.ts`). Use them
  and pass no `variant` unless the screen needs another one; a secondary button is `outlined`.
- Layout: the design system's classes, as a prototype has them: `ds-page` around a screen's content (`data-width="narrow"`
  for a page of fields), `ds-stack`, `ds-row` and `ds-grid`, each with `data-gap` (a step of the spacing scale, from 1)
  where their own gap is not the one. `recipes.css` holds them. `src/screens/home/view.tsx` is the example.
- The logo: `<Logo name="..." />` of `src/components/ui/logo.tsx` (`mark` for the mark). It shows the file of the mode,
  the `-dark` file in dark mode. Never write an `<img>` of a logo file: it shows one file in both modes.
- Icons: `<Icon name="check" />` of `src/components/ui/icon.tsx`, the company's icon from `design/icons/`, in the text
  colour (`label` when no text says what it means). Never draw one by hand or add an icon library; ask for a missing one.
- `src/routes/styleguide.tsx` (`/styleguide`): every component in every variant and state, the layout classes and the
  logo. Add each component of the product's own there. No page of the product links to it.
- `src/lib`: `api.ts` (the typed client) and shared pure code.
- `design/`: the company's design input (tokens, fonts, logo, reference), written by the factory. Read it; never
  change it. `theme.mjs` makes `src/theme.css` from it (`npm run dev` and `build` run it; the file is not
  committed). Use the theme's names, not literal values: shadcn/ui colours (`bg-primary`, `text-muted-foreground`),
  `text-body`, `font-heading`, `rounded-button`, `shadow-card`, spacing steps `p-s3`. Tailwind's stock palette,
  sizes, corners and depths are not there. The factory's first check refuses a literal colour, font family, font
  size, radius, shadow or duration anywhere in the source (tests too), a stock class that holds one (`rounded-full`,
  `duration-150`, `animate-spin`, `drop-shadow-lg`), and any change to `design/`.
- `src/api/schema.d.ts`: generated from the contract.
- `contracts/`: the API contract. `e2e/`: Playwright specs.
- `init.sh` installs the packages. `run.sh` starts the leaf: `PORT=3000 ./run.sh` builds the bundle and serves
  it on that port with `serve.mjs`, the leaf's own server (Node's standard library, no package). `serve.mjs`
  listens on `HOST` (default `127.0.0.1`; the product start sets `0.0.0.0` and port 3000), serves `dist/` with
  `index.html` for a path that names no file, forwards `/api/` to `API_URL` with the path unchanged, and forwards the
  bucket's path (`/$S3_BUCKET/`, `ygg-store` in the product) to `S3_ENDPOINT` unchanged. `run.sh` installs
  nothing. `release.sh` builds the release into `$OUT` (`OUT/dist`, `OUT/serve.mjs` and `OUT/run.sh`) for the
  product start: `OUT=/path ./release.sh`; the release starts with Node alone. Keep `run.sh`, `serve.mjs` and
  `release.sh` working, and change `release.sh` only when the leaf's build changes: tests start them.
