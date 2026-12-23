# AGENTS.md: web

The React web app of this product. It has no API of its own, no database and no store. Its pages are written as HTML
at build time, so they read without scripts. It may read one outside API that another party runs.

Follow the Yggdrasil invariants:
<https://github.com/ouroboric-dev/yggdrasil/blob/main/AGENTS.md#invariants>
This file only adds rules for this leaf. Read `docs/` for the design; this file says how to work here.

## Work here

- `npm ci` first (`./init.sh`). Then `npm test` (unit tests), `npm run lint`, `npm run typecheck`,
  `npm run build`, and `npm run test:e2e` (Playwright, against the built app).
- Run one file or one test alone (OU-WI-10): `npm test -- src/lib/utils.test.ts`, `npm test -- -t '<name>'`,
  `npm run test:e2e -- e2e/smoke.spec.ts -g '<name>'`; the full `npm test` stays the CI verdict.
- Stack: React, Vite, TypeScript (strict), Tailwind, shadcn/ui style components in `src/components/ui`,
  TanStack Router for pages and TanStack Query for data.
- Pin every dependency to an exact version (`x.y.z`; `~x.y.z` also passes the factory) and commit `package-lock.json`. A new dependency needs a reason
  the standard library, the browser and what is here cannot give.

## Rules for every change

- **Test first.** A new test fails on the parent commit, for the reason the task gives. The factory
  checks this: a change to code without a new or changed test is refused. Unit tests are `*.test.ts(x)`
  beside the code, with Vitest and Testing Library. One Playwright spec in `e2e/` per acceptance criterion
  that a person does in the browser.
- **Keep to the screen model, `screen-model.md`.** It binds every change: each screen's type, hook and view, what
  each may import, and what a view never does.
- **Pages and their content.** The site's content is in the code, in the screens under `src/screens/`, so that it is
  there when the build writes the page. A new page is a route in `src/router.tsx`, a file under `src/routes` and a
  line in `src/routes/pages.ts` with its title and description. The build fails when the routes and that list differ,
  and an address takes no parameter. Nothing that runs while a page is written may read `window`, `document` or
  `localStorage` (read them in an effect), and no fetch is made then.
- **The outside API, when the product has one.** Its contract is `contracts/api.openapi.yaml`, copied exactly from the
  task. Run `npm run gen:api`; `src/api/schema.d.ts` is generated and committed, never edited by hand. The client is
  `src/lib/api.ts` (openapi-fetch, typed by the contract, `baseUrl: window.location.origin` made when it is first
  used, not when the module loads). The browser calls `/api/...` only; every path of the contract starts with
  `/api/`. A page stays readable when the service does not answer: its own content needs no call.
- The service's address is the file `outside-api.url` at the top of the leaf: one http or https origin, such as
  `https://stories.example.org`, with no path, query or credentials. `API_URL`, when set, takes its place. The checks
  set `API_URL` themselves, so no check calls the real service. Never write the address anywhere else.
- The address and the contract go together: the `contract` check refuses `outside-api.url` with no contract, and a
  task that removes the contract it started with. Only a person takes an outside API away.
- Handle every state a user can see: loading, empty, error, and the result.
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
  `src/routes/pages.ts` lists the addresses. A provider every page needs goes in the root route's component.
- `src/screens/<screen>/`: one screen: `screen.ts` (what it shows and can do, types only), `hook.ts` (gives the content, or calls the outside API),
  `view.tsx` (draws it) and their tests. `src/screens/home/` is the example.
- `src/data`: adapter code that screens share (query keys, common API errors).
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
- `src/lib`: shared pure code, and `api.ts`, the typed client, when the product reads an outside API.
- `design/`: the company's design input (tokens, fonts, logo, reference), written by the factory. Read it; never
  change it. `theme.mjs` makes `src/theme.css` from it (`npm run dev` and `build` run it; the file is not
  committed). Use the theme's names, not literal values: shadcn/ui colours (`bg-primary`, `text-muted-foreground`),
  `text-body`, `font-heading`, `rounded-button`, `shadow-card`, spacing steps `p-s3`. Tailwind's stock palette,
  sizes, corners and depths are not there. The factory's first check refuses a literal colour, font family, font
  size, radius, shadow or duration anywhere in the source (tests too), a stock class that holds one (`rounded-full`,
  `duration-150`, `animate-spin`, `drop-shadow-lg`), and any change to `design/`.
- `contracts/`: the outside API's contract, when there is one. `e2e/`: Playwright specs.
- `init.sh` installs the packages. `run.sh` starts the leaf: `PORT=3000 ./run.sh` builds and serves it with
  `serve.mjs`, the leaf's own server (Node's standard library, no package). It listens on `HOST` (default
  `127.0.0.1`), answers each address with its page from `dist/`, answers 404 for a path with none, and forwards reads
  of `/api/` to the outside API. `run.sh` installs nothing. `release.sh` builds the release into `$OUT`; it starts
  with Node alone. Keep `run.sh`, `serve.mjs` and `release.sh` working.
