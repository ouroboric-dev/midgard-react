// The browser's side of web-render.sh (change ui-design-quality, "the measured check"; pack.yaml leaf.renders): it
// draws prototype pages in the realm's pinned browser and runs in them the rule script it is given. It knows no rule
// and no number of a rule: the script and its config are Odin's, and what the script returns is written as it is.
//   node render.mjs            in the working folder: one folder Odin wrote, with the pages and the rules
// YGG_RENDER holds the job, a JSON object:
//   {"pages": "pages", "rules": "rules.js", "config": {...},
//    "draws": [{"page": "home.html", "name": "home._.light.390.png", "width": 390, "mode": "light", "measure": true}]}
// pages and rules are paths in the working folder, and a draw's page is a path in pages: plain names with "/" between
// them, so no "..", no absolute path and no link that leads out. A name is a plain file name that ends in .png, once.
// There are 1 to 32 draws, a width is a whole number from 320 to 1280, a mode is light or dark, and measure is true
// or false. rules and config are read only when a draw asks to measure.
// YGG_RENDER_OUT is the folder of the results (Odin sets /tmp/ygg-render), outside the working folder. It is made new
// first, whatever the job is: what an earlier run left is removed, and a link in its place is removed, not followed.
// A run that passed leaves in it one PNG for each draw, under the draw's name, and measure.json:
//   {"browser": "chromium <version>", "draws": [{"name": "home._.light.390.png", "target": "home.html", "findings": [...]}]}
// with the draws in the job's order. target is the draw's page. findings is what the rules returned for that draw, and
// [] for a draw that was not measured.
//
// A draw: a new page 900 pixels high at the draw's width, the mode as the system's (prefers-color-scheme) and, once
// the page is loaded, as data-theme on the root, for light and for dark; the changes the mode started are ended and
// the faces are loaded; then, with measure, the content of the rules file is evaluated in the page, it must be a
// function, and it is called with the config: it returns the list of findings, or an object that holds it as
// `findings` (Odin's does). Then the picture: the full page at the window's width, cut at 1600 pixels, at most 2 MiB.
//
// The pages are not trusted. Page JavaScript is off, so no script of a page runs, whatever names it: the rules are
// evaluated from outside the page, which the pinned browser still does. The browser is given the files of the pages
// folder and nothing else: each page is served from a made-up origin, a request for anything that is not a file under
// pages is refused (another origin, a file address, a link that leads out), and a page that asks to go elsewhere
// stays. Downloads and service workers are off.
//
// It exits 0 only when every picture and measure.json are written. Any failure is one line on stderr: exit 1 when a
// draw failed (the rules' own error too: never an empty list), 2 when the job is not as promised or the run is stopped
// after 5 minutes, and 3 when it cannot run (no browser). A page that does not settle in YGG_RENDER_PAGE_MS (20 s) fails
// its draw. Its browser is the a11y project's, baked beside the checks.
import console from "node:console";
import fs from "node:fs";
import { createRequire } from "node:module";
import path from "node:path";
import process from "node:process";
import { setTimeout, clearTimeout } from "node:timers";
import { URL } from "node:url";

const high = 900;
const cut = 1600;
const fileMost = 2 << 20;
const drawsMost = 32;
const widthLeast = 320;
const widthMost = 1280;
const rulesMost = 1 << 20;
const pageMs = Number(process.env.YGG_RENDER_PAGE_MS) || 20_000;
const origin = "http://pages.ygg.invalid";

const tame = (text, most = 300) => String(text).replace(/[^\x20-\x7e]+/g, " ").trim().slice(0, most);
const wait = (ms) => new Promise((done) => setTimeout(done, ms));
const quietly = (promise) => promise.catch(() => {});

// Refused is a job that is not as promised, and Failed a draw that failed.
class Refused extends Error {}
class Failed extends Error {}

// ---- The folder of the results.
// emptied makes the folder new. Its last name is never followed when it is a link, and the folder is neither the
// working folder, nor in it, nor above it: emptying it then would take the job away.
function emptied(work) {
  const named = process.env.YGG_RENDER_OUT ?? "";
  if (named === "") throw new Refused("YGG_RENDER_OUT names no folder for the results");
  const asked = path.resolve(named);
  let above = path.dirname(asked);
  try {
    above = fs.realpathSync(above);
  } catch {
    // The folder above is not there: making the folder fails below, and says so.
  }
  const out = path.join(above, path.basename(asked));
  const inside = (a, b) => a === b || a.startsWith(b.endsWith(path.sep) ? b : b + path.sep);
  if (inside(out, work) || inside(work, out)) throw new Refused(`the folder of the results, ${tame(named)}, is not outside the working folder`);
  fs.rmSync(out, { recursive: true, force: true });
  fs.mkdirSync(out, { mode: 0o755 });
  return out;
}

// ---- The job, as Odin promised it.
const plain = /^[A-Za-z0-9][A-Za-z0-9._-]*(\/[A-Za-z0-9][A-Za-z0-9._-]*)*$/;
const pictureName = /^[A-Za-z0-9][A-Za-z0-9._-]*\.png$/;

// under is the file or folder that the plain path names in the folder base, which it does not leave: by its text, and
// by where it leads.
function under(base, name, kind) {
  if (typeof name !== "string" || !plain.test(name)) return null;
  try {
    const file = fs.realpathSync(path.join(base, name));
    if (!file.startsWith(base + path.sep)) return null;
    const info = fs.statSync(file);
    return (kind === "folder" ? info.isDirectory() : info.isFile()) ? file : null;
  } catch {
    return null;
  }
}
const quoted = (value) => tame(JSON.stringify(value) ?? "nothing", 80);

function job(work) {
  let asked;
  try {
    asked = JSON.parse(process.env.YGG_RENDER ?? "");
  } catch (e) {
    throw new Refused(`YGG_RENDER is not JSON: ${e.message}`);
  }
  if (asked === null || typeof asked !== "object" || Array.isArray(asked)) throw new Refused("YGG_RENDER is not a job: an object with pages, rules, config and draws");
  const pages = under(work, asked.pages, "folder");
  if (!pages) throw new Refused(`pages: ${quoted(asked.pages)} is not a folder in the working folder`);
  if (!Array.isArray(asked.draws) || asked.draws.length === 0) throw new Refused("draws is not a list of draws");
  if (asked.draws.length > drawsMost) throw new Refused(`draws holds ${asked.draws.length} draws, and a job holds at most ${drawsMost}`);
  const names = new Set();
  const draws = asked.draws.map((d, i) => {
    const at = `draw ${i + 1}`;
    if (d === null || typeof d !== "object" || Array.isArray(d)) throw new Refused(`${at} is not an object`);
    if (!under(pages, d.page, "file")) throw new Refused(`${at}: the page ${quoted(d.page)} is not a file under pages`);
    if (typeof d.name !== "string" || !pictureName.test(d.name)) throw new Refused(`${at}: the name ${quoted(d.name)} is not a plain file name that ends in .png`);
    if (names.has(d.name)) throw new Refused(`${at}: the name ${d.name} is listed twice`);
    names.add(d.name);
    if (!Number.isInteger(d.width) || d.width < widthLeast || d.width > widthMost) throw new Refused(`${at}: the width ${quoted(d.width)} is not a whole number from ${widthLeast} to ${widthMost}`);
    if (d.mode !== "light" && d.mode !== "dark") throw new Refused(`${at}: the mode ${quoted(d.mode)} is not light or dark`);
    if (typeof d.measure !== "boolean") throw new Refused(`${at}: measure is ${quoted(d.measure)}, not true or false`);
    return { page: d.page, name: d.name, width: d.width, mode: d.mode, measure: d.measure };
  });
  let rules = "";
  let config;
  if (draws.some((d) => d.measure)) {
    const file = under(work, asked.rules, "file");
    if (!file) throw new Refused(`rules: ${quoted(asked.rules)} is not a file in the working folder`);
    if (fs.statSync(file).size > rulesMost) throw new Refused(`rules: ${quoted(asked.rules)} is over 1 MiB`);
    rules = fs.readFileSync(file, "utf8");
    config = asked.config;
    if (config === null || typeof config !== "object" || Array.isArray(config)) throw new Refused("config is not an object: the rules are called with it");
  }
  return { pages, rules, config, draws };
}

// ---- What the browser may load: the files of the pages folder.
const types = {
  ".html": "text/html; charset=utf-8", ".css": "text/css; charset=utf-8", ".svg": "image/svg+xml", ".png": "image/png", ".jpg": "image/jpeg",
  ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp", ".avif": "image/avif", ".ico": "image/x-icon", ".woff2": "font/woff2",
  ".woff": "font/woff", ".ttf": "font/ttf", ".otf": "font/otf", ".txt": "text/plain; charset=utf-8",
};
// held is the file under pages that a request's path names, or null: where the path leads decides, links followed, so
// neither ".." nor a link takes a request out of the folder.
function held(pages, pathname) {
  try {
    const led = fs.realpathSync(path.join(pages, decodeURIComponent(pathname)));
    return led.startsWith(pages + path.sep) && fs.statSync(led).isFile() ? led : null;
  } catch {
    return null;
  }
}
// guard answers every request of one draw. The page asked for is served once, as a page. A later navigation, of the
// page or of a frame in it, gets an answer with no content, which leaves the page where it is (a refused one would
// put the browser's error page in its place). Everything else is a file under pages, or is refused.
function guard(pages, asked) {
  let opened = false;
  return (route) => {
    const request = route.request();
    if (request.isNavigationRequest()) {
      const file = !opened && request.url() === asked ? held(pages, new URL(asked).pathname) : null;
      if (!file) return route.fulfill({ status: 204 });
      opened = true;
      return route.fulfill({ status: 200, contentType: types[".html"], body: fs.readFileSync(file) });
    }
    let url;
    try {
      url = new URL(request.url());
    } catch {
      return route.abort();
    }
    if (url.origin !== origin) return route.abort();
    const file = held(pages, url.pathname);
    if (!file) return route.abort();
    return route.fulfill({ status: 200, contentType: types[path.extname(file).toLowerCase()] ?? "application/octet-stream", body: fs.readFileSync(file) });
  };
}

// ---- Time: a page that never stops fails its draw.
class Stuck extends Error {}
async function within(ms, work) {
  let timer;
  try {
    return await Promise.race([work(), new Promise((_, no) => { timer = setTimeout(() => no(new Stuck()), ms); })]);
  } finally {
    clearTimeout(timer);
  }
}

// ---- In the page. With scripts off the page has no timer and no frame callback: these wait only for what the
// browser itself promises.

// settle sets the mode as the theme reads it (data-theme, beside the browser's own setting), ends the transitions
// that started, and waits for the faces the page shows.
async function settle(mode) {
  const root = document.documentElement;
  root.setAttribute("data-theme", mode);
  for (let turn = 0; turn < 3; turn++) {
    void root.getBoundingClientRect();
    for (const a of document.getAnimations()) if (a instanceof CSSTransition) a.finish();
    await document.fonts.ready;
    if (document.fonts.status !== "loading") break;
  }
}

// measure evaluates the rules file, which must be a function, and calls it with the config. It returns the list of
// findings as JSON, so that what cannot be written is an error here.
async function measure([source, config]) {
  const rules = (0, eval)(source);
  if (typeof rules !== "function") throw new Error("the rules file is not a function");
  const said = await rules(config);
  const findings = Array.isArray(said) ? said : said?.findings;
  if (!Array.isArray(findings)) throw new Error("the rules returned no list of findings");
  return JSON.stringify(findings);
}

const tall = () => Math.max(document.documentElement.scrollHeight, document.body?.scrollHeight ?? 0);

// ---- A draw.
const close = (context) => quietly(Promise.race([context.close(), wait(5000)]));

async function draw(browser, pages, rules, config, d) {
  const context = await browser.newContext({
    colorScheme: d.mode, reducedMotion: "reduce", viewport: { width: d.width, height: high }, javaScriptEnabled: false,
    serviceWorkers: "block", acceptDownloads: false,
  });
  try {
    const asked = `${origin}/${d.page}`;
    await context.route("**/*", guard(pages, asked));
    const tab = await context.newPage();
    return await within(pageMs, async () => {
      await tab.goto(asked, { waitUntil: "load", timeout: pageMs });
      await tab.evaluate(settle, d.mode);
      let findings = [];
      if (d.measure) {
        try {
          findings = JSON.parse(await tab.evaluate(measure, [rules, config]));
        } catch (e) {
          throw new Failed(`the rules failed: ${tame(String(e?.message ?? e).replace(/^page\.evaluate: /, "").split("\n")[0])}`);
        }
      }
      const height = Math.min(Math.max(Math.ceil(await tab.evaluate(tall)), 1), cut);
      const shot = await tab.screenshot({ type: "png", fullPage: true, clip: { x: 0, y: 0, width: d.width, height }, animations: "disabled", caret: "hide" });
      return { findings, shot };
    });
  } finally {
    await close(context);
  }
}

async function run(browser, out, { pages, rules, config, draws }) {
  const drawn = [];
  for (const d of draws) {
    let taken;
    try {
      taken = await draw(browser, pages, rules, config, d);
    } catch (e) {
      if (e instanceof Failed) throw new Failed(`${d.name}: ${e.message}`);
      const why = e instanceof Stuck || e?.name === "TimeoutError" ? `the page did not settle in ${Math.round(pageMs / 1000)} s` : `the page could not be drawn: ${tame(e?.message ?? e)}`;
      throw new Failed(`${d.name}: ${why}`);
    }
    if (taken.shot.length > fileMost) throw new Failed(`${d.name}: the picture is ${taken.shot.length} bytes, over the 2 MiB a picture may hold`);
    fs.writeFileSync(path.join(out, d.name), taken.shot, { flag: "wx", mode: 0o644 });
    drawn.push({ name: d.name, target: d.page, findings: taken.findings });
    console.log(`render: wrote ${d.name}: ${d.page}, ${d.mode}, ${d.width}px, ${d.measure ? `${taken.findings.length} finding(s)` : "not measured"}`);
  }
  const name = `chromium ${browser.version()}`;
  fs.writeFileSync(path.join(out, "measure.json"), `${JSON.stringify({ browser: name, draws: drawn })}\n`, { flag: "wx", mode: 0o644 });
  console.log(`render: ${drawn.length} draw(s) by ${name}`);
}

// ---- Main.
const watchdog = setTimeout(() => {
  console.error("render: the drawing did not end in 5 minutes");
  process.exit(2);
}, 280_000);
let code = 0;
try {
  const work = fs.realpathSync(process.cwd());
  const out = emptied(work);
  const asked = job(work);
  const baked = createRequire(new URL("../../a11y/package.json", import.meta.url));
  let browser;
  try {
    browser = await baked(process.env.YGG_PLAYWRIGHT || "playwright-core").chromium.launch();
  } catch (e) {
    console.error(`render: no browser: ${tame(e?.message ?? e)}`);
    process.exit(3);
  }
  try {
    await run(browser, out, asked);
  } finally {
    await quietly(Promise.race([browser.close(), wait(10_000)]));
  }
} catch (e) {
  console.error(`render: ${tame(e?.message ?? e, 600)}`);
  code = e instanceof Failed ? 1 : 2;
}
clearTimeout(watchdog);
process.exit(code);
