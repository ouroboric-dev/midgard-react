# The screen model

How this web app keeps its user interface apart from its API. The rules bind every change. This file is also the mark
that the app has this shape: it is protected, and no task of the factory adds, changes or deletes it.

## The three parts of a screen

| Part | File | What it is | It may not |
| --- | --- | --- | --- |
| screen type | `src/screens/<screen>/screen.ts` | what the screen shows and can do, in UI terms. Types only | use the API's types, or any package |
| hook | `hook.ts`, `*.hook.ts` beside it | calls the API and maps the answers to the screen type | draw: no JSX, no view, no component |
| view | `view.tsx`, `*.view.tsx` beside it | markup built from the design system's components | call the API, or import anything that knows it |

What screens share goes elsewhere: adapter code in `src/data/`, pure code in `src/lib/`, the product's own components
in `src/components/`.

A route file only joins them:

```tsx
export function Home() {
  return <HomeView screen={useHome()} />;
}
```

`src/screens/home/` is a working example, with a test of its view and a test of its hook.

## Folders

```text
src/
  screens/<screen>/   screen.ts, hook.ts, view.tsx and their tests; more pieces as *.hook.ts and *.view.tsx
  routes/             wiring: a page calls a hook and renders a view
  router.tsx, main.tsx  wiring
  components/         the product's own components; components/ui the base ones. View side: no API
  data/               shared adapter code: the session, query keys, the mapping of common API errors
  lib/                shared pure code: formatting, UI types that screens share
  lib/api.ts          the API client
  api/schema.d.ts     generated from the contract
```

`<screen>` should be the screen's id in the UI design. Application chrome that needs data, such as a navigation bar
with the user's name, is a screen too (`screens/shell/`).

## Imports

Every script of `src/` is in one zone by its path. A script that fits no zone is refused.

| From | May import from the product | May import packages |
| --- | --- | --- |
| screen type | types from `lib` | none |
| hook | its own screen type and hook files, `lib`, `data`, the API client and schema | any |
| view | its own screen type and view files, `components`, `lib`, assets | the presentation list |
| component | `components`, `lib`, assets | the presentation list |
| `lib` (without `api.ts`) | `lib`, assets | the presentation list |
| API client (`lib/api.ts`) | the schema, `lib` | any |
| `data` | `data`, the API client and schema, `lib` | any |
| wiring (`main.tsx`, `router.tsx`, `routes/`) | wiring, any screen's three parts, `components`, `lib`, `data`, assets | any; `@tanstack/react-query` in `main.tsx` only |
| test (`*.test.ts(x)`, `test-setup.ts`, `test/`) | anything | any |

- The **presentation list** is `react`, `react-dom`, `@radix-ui/*`, `class-variance-authority`, `clsx`,
  `tailwind-merge`, and from `@tanstack/react-router` only `Link` and its types, imported by name. It is an allow list:
  a package it does not name is refused, whatever it does. A task that needs one answers `blocked`.
- A type import counts as an import, in every written form, `import("...")` in a type included.
- A screen imports nothing of another screen. What two screens share goes to `components`, `lib` or `data`.
- A hook and `data` draw nothing: their files are `.ts`, and they import neither `react-dom` nor `createElement`
  (so they import what they use from `react` by name).
- Nothing but a test imports a test.
- Write an import of the app's own code relative or with `@/`.

## Globals and ways out

- In a screen type, a view, a component, `lib` and wiring, these are refused: `fetch`, `XMLHttpRequest`, `WebSocket`,
  `EventSource` and `sendBeacon`, bare or as a member of `window`, `globalThis`, `self` or `navigator`; a computed
  member of `window`, `globalThis` or `self`; and a string or template that starts with `/api`.
- Outside tests, these are refused everywhere: `eval`, `require`, an `import()` whose address is not a literal, an
  import that leaves `src/`, a symbolic link, and `import.meta.glob` (only `lib` uses it, to read `design/`).
- A script in `public/`, and a script of `index.html` other than `/src/main.tsx`, are refused.

## Tests

Tests are `*.test.ts(x)` beside the code, `src/test-setup.ts` and `src/test/`. They may import anything.

- A view's test builds a screen object by hand and renders the view.
- A hook's test (`hook.test.tsx`) stubs `fetch` and reads the screen the hook returns.
- The Playwright specs in `e2e/` work as before: they use the app as a person does.

## Shared code, forms and states

- **Session.** `data/` reads it and maps it to a UI type that lives in `lib/`. A hook puts what its screen needs into
  the screen type (`canUpload`). A view reads no session. A route guard in `router.tsx` may use `data/`.
- **Formatting.** The screen type carries values (a date, a byte count). The view formats them with functions of
  `lib/`. The hook turns the API's strings into those values.
- **Forms.** A view holds what the person types. It calls an action of the screen type, such as `submit(values)`; the
  hook checks the values and sends them. The screen type carries `submitting`, the errors of each field and the problem
  the server answered, in UI terms. The server's answer wins.
- **Loading, empty, error.** The screen type should be a union with a `state` field, with one member for each state a
  person can see. A view words each state. The hook decides which state it is: a status code never reaches the view.
- **Rules.** Where what a person sees or may do depends on a rule, the API should send the answer (`canDownload`) and
  enforce it. A view never works out a rule of the business.

## The check

The factory's check `boundaries` reads the app's source and refuses what the sections "Imports" and "Globals and ways
out" refuse, and a screen type that holds anything but types. A finding names the file, the line and the rule
(`screen-model/<rule>`). It runs nothing of the app, reads none of its settings, and no comment silences it.

The app's own CI runs it too, after the install, from the copy in `.github/screen-model/`: the checker that the app
was created with, on the app's own TypeScript. To run it here: `node .github/screen-model/check.mjs`.

## For reviewers

The check cannot show these. Check the change against them; a break is a finding of severity major.

- a business rule creeping into a view, a component or a route, such as a permission worked out from a role or a date;
- a screen type that copies the API: its field names, status codes or paging cursors;
- a hook that decides looks: class names, markup in strings;
- a state a person can see that the screen type or the view does not have;
- a way around the check: the API client passed on through `data/`, or a global reached by another name.

Where the API lacks a rule that the web app needs, a task in this app cannot add it: name it in `notes`.
