// The browser's side of web-a11y.sh (spec §9.5): axe-core on every page of the built app, in light and in dark.
//   node a11y.mjs APP_URL DIST FINDINGS
// It writes one line for each violation (the page, the mode, the rule, the element) to the file FINDINGS and exits 1
// when there is one; it exits 0 when there is none, and with another code when it cannot check. Its packages are the
// a11y project's, baked beside the checks. The app is not trusted: nothing of the leaf configures the check, axe
// runs in a world of its own that the page's scripts cannot reach, and every default rule runs.
//
// The pages are the routes the app's router holds (TanStack Router puts each router it makes on
// window.__TSR_ROUTER__; the name is taken before any script of the page runs), and every other .html file of the
// build. A route with a parameter is opened at the first link some page has to it, or else with 1 as the value.
import console from "node:console";
import fs from "node:fs";
import { createRequire } from "node:module";
import path from "node:path";
import process from "node:process";
import { URL } from "node:url";

const [app, dist, findingsFile] = process.argv.slice(2);
const baked = createRequire(new URL("../../a11y/package.json", import.meta.url));
const modes = ["light", "dark"];
const loadMs = 30_000;
const quietMs = 5_000;

function cannot(what, error) {
  console.error(`a11y: ${what}: ${error?.message ?? error}`);
  process.exit(3);
}

let axe, browser, chromium;
try {
  ({ chromium } = baked("playwright-core"));
  axe = fs.readFileSync(baked.resolve("axe-core/axe.min.js"), "utf8");
} catch (e) {
  cannot("the check's packages are not there", e);
}
try {
  browser = await chromium.launch();
} catch (e) {
  cannot("no browser", e);
}

// Runs in the page before any of its scripts: it keeps the paths of every router the app makes.
function keepRoutes() {
  const keys = Object.keys;
  const routers = [];
  const paths = Object.create(null);
  const read = (router) => {
    for (const route of keys(router?.routesByPath ?? {})) paths[`${router.basepath ?? ""}/${route}`] = true;
  };
  let last;
  Object.defineProperty(window, "__TSR_ROUTER__", {
    get: () => last,
    set: (router) => {
      last = router;
      routers[routers.length] = router;
      read(router);
    },
  });
  Object.defineProperty(window, "__yggRoutes", {
    value: () => {
      for (let i = 0; i < routers.length; i++) read(routers[i]);
      return keys(paths);
    },
  });
}

// Runs in the isolated world, after axe-core's source: the mode is forced on the page as the theme reads it
// (data-theme, beside the browser's own setting), and axe looks at the page once its fonts and transitions are done.
async function look(mode) {
  document.documentElement.setAttribute("data-theme", mode);
  const frame = () => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)));
  await frame();
  const finished = Promise.all(document.getAnimations().map((a) => a.finished.catch(() => {})));
  await Promise.race([Promise.all([document.fonts.ready, finished]), new Promise((done) => setTimeout(done, 3000))]);
  await frame();
  const result = await window.axe.run(document, { resultTypes: ["violations", "incomplete"] });
  return JSON.stringify({
    path: location.pathname,
    links: [...document.querySelectorAll("a[href]")].filter((a) => a.origin === location.origin).map((a) => a.pathname),
    violations: result.violations.map((v) => ({
      rule: v.id,
      help: v.help,
      nodes: v.nodes.map((n) => ({ target: n.target.flat().join(" "), html: n.html, why: n.failureSummary ?? "" })),
    })),
    incomplete: result.incomplete.map((v) => `${v.id} (${v.nodes.length})`),
  });
}

const tidy = (path) => path.replace(/\/{2,}/g, "/").replace(/(.)\/$/, "$1");
// The page's own text goes into a finding: it stays on one line, and short.
const oneLine = (text, most) => String(text).replace(/[\s\p{Cc}]+/gu, " ").trim().slice(0, most);

async function visit(page, mode) {
  const context = await browser.newContext({ colorScheme: mode, reducedMotion: "reduce", viewport: { width: 1280, height: 900 }, serviceWorkers: "block" });
  try {
    await context.addInitScript(keepRoutes);
    const tab = await context.newPage();
    const errors = [];
    tab.on("pageerror", (e) => errors.push(e.message));
    await tab.goto(new URL(page, app).href, { waitUntil: "load", timeout: loadMs });
    await tab.waitForLoadState("networkidle", { timeout: quietMs }).catch(() => {});
    const cdp = await context.newCDPSession(tab);
    const { frameTree } = await cdp.send("Page.getFrameTree");
    const { executionContextId } = await cdp.send("Page.createIsolatedWorld", { frameId: frameTree.frame.id, worldName: "ygg-a11y" });
    const evaluate = async (expression) => {
      const answer = await cdp.send("Runtime.evaluate", { expression, contextId: executionContextId, awaitPromise: true, returnByValue: true });
      if (answer.exceptionDetails) throw new Error(answer.exceptionDetails.exception?.description ?? answer.exceptionDetails.text);
      return answer.result.value;
    };
    await evaluate(`${axe}\n;undefined`);
    const seen = JSON.parse(await evaluate(`(${look})(${JSON.stringify(mode)})`));
    const routes = await tab.evaluate(() => window.__yggRoutes());
    return { ...seen, routes: routes.map(tidy), errors };
  } finally {
    await context.close();
  }
}

// pattern is a route with a parameter as a regular expression of the paths it matches, and the path to open when no
// page links to it. A segment is $name, the splat $, or holds {$name} or the optional {-$name}.
function pattern(route) {
  const escape = (s) => s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  let match = "";
  const sample = [];
  for (const segment of route.split("/").slice(1)) {
    const braced = /^(.*)\{(-?)\$[^}]*\}(.*)$/.exec(segment);
    if (segment === "$") {
      match += "/.+";
      sample.push("1");
    } else if (segment.startsWith("$")) {
      match += "/[^/]+";
      sample.push("1");
    } else if (braced) {
      const [, before, optional, after] = braced;
      const one = `/${escape(before)}[^/]+${escape(after)}`;
      match += optional ? `(?:${one})?` : one;
      if (!optional) sample.push(`${before}1${after}`);
    } else {
      match += `/${escape(segment)}`;
      sample.push(segment);
    }
  }
  return { match: new RegExp(`^${match || "/"}$`), sample: `/${sample.join("/")}` };
}

function htmlFiles(folder) {
  return fs
    .readdirSync(folder, { recursive: true })
    .filter((name) => name.endsWith(".html") && name !== "index.html")
    .map((name) => `/${name.split(path.sep).map(encodeURIComponent).join("/")}`);
}

const findings = [];
const find = (line) => {
  findings.push(line);
  console.log(line);
};
const routes = new Set(["/"]);
const links = new Set();
const done = new Set();
const files = htmlFiles(dist);
const dynamic = (route) => route.includes("$");

// The next route not yet opened: those without a parameter first, since their links say where the others are, then
// the shortest.
function next() {
  const rank = (route) => (dynamic(route) ? 1000 : 0) + route.split("/").length;
  return [...routes].filter((r) => !done.has(r)).sort((a, b) => rank(a) - rank(b) || a.localeCompare(b))[0];
}

let listed = false;
async function check(page, of) {
  for (const mode of modes) {
    const at = `${page} (${mode})`;
    let seen;
    try {
      seen = await visit(page, mode);
    } catch (e) {
      find(`a11y: ${at}: the page could not be checked: ${oneLine(e.message, 500)}`);
      continue;
    }
    if (seen.routes.length > 0) {
      listed = true;
      for (const route of seen.routes) routes.add(route);
    } else if (page === "/") {
      const errors = seen.errors.length ? `; the page failed with: ${oneLine(seen.errors.join("; "), 500)}` : "";
      find(`a11y: ${at}: the routes of the app cannot be listed: it made no TanStack router (src/router.tsx)${errors}`);
    }
    for (const link of seen.links) links.add(tidy(link));
    const moved = tidy(seen.path) === tidy(page) ? "" : `, which led to ${oneLine(seen.path, 200)}`;
    console.log(`a11y: checked ${at}${of ? ` for the route ${of}` : ""}${moved}`);
    if (seen.incomplete.length) console.log(`a11y: ${at}: axe could not decide, which is no finding: ${seen.incomplete.join(", ")}`);
    for (const violation of seen.violations) {
      for (const node of violation.nodes) {
        find(`a11y: ${at}: ${violation.rule}: ${oneLine(violation.help, 200)}: element ${oneLine(node.target, 300)} ${oneLine(node.html, 200)} (${oneLine(node.why, 400)})`);
      }
    }
  }
}

try {
  for (let route = next(); route !== undefined; route = next()) {
    done.add(route);
    if (!dynamic(route)) {
      await check(route);
      continue;
    }
    const { match, sample } = pattern(route);
    const link = [...links].sort().find((l) => match.test(l) && !(routes.has(l) && !dynamic(l)));
    if (!link) console.log(`a11y: no page links to the route ${route}; it is opened at ${sample}`);
    await check(link ?? sample, route);
  }
  // With no router the first page has said so already; there is nothing to add for the files of the build.
  if (listed) for (const file of files) await check(file);
} catch (e) {
  cannot("the check failed", e);
} finally {
  await browser.close();
}

fs.writeFileSync(findingsFile, findings.map((line) => `${line}\n`).join(""));
console.log(`a11y: ${done.size} route(s), ${findings.length} finding(s)`);
process.exit(findings.length ? 1 : 0);
