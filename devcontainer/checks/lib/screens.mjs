// The browser's side of web-screens.sh (spec §9.5, "Screens, capture"): it photographs each view the task lists, built
// and as its prototype, in light and dark at 390, 820 and 1280 pixels wide.
//   node screens.mjs APP_URL DIST CAPTURES PROTOTYPES FINDINGS
// YGG_SCREENS holds the views, as Odin writes them from the run's record, a JSON list of
//   {"id": screen, "state": state's id (optional), "address": "/path?query", "prototype": "file.html",
//    "answer": {"method": "GET", "path": "/path/{id}", "status": 410}}   (the answer, only with a state)
// A picture is written to CAPTURES as <screen>.<state or _>.<mode>.<width>.<built or prototype>.png: the full page, cut at
// 1600 pixels, under a caption of 32 pixels that this script draws in a page of its own, never in the app's. The
// findings, a line each, go to FINDINGS. It exits 0 with none, 1 with findings, 2 when the views are not as promised or it
// is stopped, and 3 when it cannot run (no browser). Its packages are the a11y project's, baked beside the checks.
//
// The built page is photographed with a prepared session and nothing else: localStorage "session" = "sample" and the
// cookie session=sample on the app's origin, written before the view loads. A guard that needs another name still
// redirects, and the caption says so.
//
// The app is not trusted. The browser loads the app's origin and nothing else: an image that the app asks for and its
// build does not hold, and any image from another origin, shows a placeholder, and every other request is refused,
// sockets too. Downloads and service workers are off.
//
// The prototype is not trusted either. It loads with scripts off, from a made-up origin, and with it the files of its
// own folder, PROTOTYPES, which Odin wrote beside it: the stylesheets, the fonts, the logo of each mode and the
// placeholder picture. A request for anything that is not a file under that folder is refused (another origin, a file
// address, "..", a link that leads out), a picture too, and a page that asks to go elsewhere stays.
//
// The icons of the prototype (svg data-icon, the company's icons by name) must be in the built page, in the same section,
// known by its label or its first heading; an icon of a section the built page does not have is looked for in the whole
// page (change product-icons). They are read once a view, in light mode at the widest width.
//
// A page that does not settle within YGG_SCREENS_PAGE_MS (20 s) is a finding, and the whole run ends within 5 minutes.
import console from "node:console";
import fs from "node:fs";
import { createRequire } from "node:module";
import path from "node:path";
import process from "node:process";
import { setTimeout, clearTimeout } from "node:timers";
import { URL } from "node:url";
import zlib from "node:zlib";
import { keepRoutes, pattern, tidy } from "./routes.mjs";

const [app, dist, outDir, protoDir, findingsFile] = process.argv.slice(2);
const modes = ["light", "dark"];
const widths = [390, 820, 1280];
const captionHeight = 32;
const cut = 1600;
const fileMost = 2 << 20;
const totalMost = 18 << 20;
const protoMost = 4 << 20;
const pageMs = Number(process.env.YGG_SCREENS_PAGE_MS) || 20_000;
const quietMs = 3_000;
const prototypeOrigin = "http://prototype.ygg.invalid";
const appOrigin = new URL(app).origin;
// The prepared session (spec §9.5): the names are the realm's, fixed here and never read from the leaf's packages. The
// value is data; the mock accepts any.
const sessionName = "session";
const sessionValue = "sample";

const findings = [];
const find = (line) => {
  findings.push(line);
  console.log(line);
};
const tame = (text, most = 200) => String(text).replace(/[^\x20-\x7e]+/g, "?").slice(0, most);
const wait = (ms) => new Promise((done) => setTimeout(done, ms));

// ---- The views, as Odin promised them.
const idPattern = /^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$/;
function views() {
  let list;
  try {
    list = JSON.parse(process.env.YGG_SCREENS ?? "");
  } catch (e) {
    throw new Error(`YGG_SCREENS is not JSON: ${e.message}`);
  }
  if (!Array.isArray(list) || list.length === 0) throw new Error("YGG_SCREENS is not a list of views");
  const names = new Set();
  return list.map((v, i) => {
    const at = `view ${i + 1}`;
    if (v === null || typeof v !== "object") throw new Error(`${at} is not an object`);
    if (typeof v.id !== "string" || !idPattern.test(v.id)) throw new Error(`${at}: the screen's id is not a plain name`);
    if (v.state !== undefined && (typeof v.state !== "string" || !idPattern.test(v.state))) throw new Error(`${at}: the state's id is not a plain name`);
    if (typeof v.address !== "string" || !/^\/(?!\/)[A-Za-z0-9._~\-/?=&]*$/.test(v.address) || v.address.length > 200) throw new Error(`${at}: the address is not a path of the app`);
    if (typeof v.prototype !== "string" || !/^[A-Za-z0-9][A-Za-z0-9._-]*$/.test(v.prototype)) throw new Error(`${at}: the prototype is not a plain file name`);
    const key = `${v.id}.${v.state ?? "_"}`;
    if (names.has(key)) throw new Error(`${at}: the view ${key} is listed twice`);
    names.add(key);
    if (v.state !== undefined) {
      const a = v.answer;
      if (a === null || typeof a !== "object" || !/^(GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS)$/.test(a.method) || typeof a.path !== "string" || !a.path.startsWith("/") ||
        !Number.isInteger(a.status) || a.status < 100 || a.status > 599) {
        throw new Error(`${at}: a view with a state names the answer that brings it about: a method, a path of the contract and a status`);
      }
    }
    return { id: v.id, state: v.state, address: v.address, prototype: v.prototype, answer: v.state === undefined ? undefined : v.answer };
  });
}

// ---- What the browser may load.
const crcTable = Array.from({ length: 256 }, (_, n) => {
  let c = n;
  for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
  return c >>> 0;
});
function chunk(type, data) {
  const body = Buffer.concat([Buffer.from(type, "ascii"), data]);
  let crc = 0xffffffff;
  for (const byte of body) crc = crcTable[(crc ^ byte) & 0xff] ^ (crc >>> 8);
  const head = Buffer.alloc(4);
  head.writeUInt32BE(data.length);
  const tail = Buffer.alloc(4);
  tail.writeUInt32BE((crc ^ 0xffffffff) >>> 0);
  return Buffer.concat([head, body, tail]);
}
// A flat grey picture stands for every image the build does not hold.
const placeholder = (() => {
  const size = 8;
  const header = Buffer.alloc(13);
  header.writeUInt32BE(size, 0);
  header.writeUInt32BE(size, 4);
  header.set([8, 2, 0, 0, 0], 8);
  const rows = Buffer.alloc((size * 3 + 1) * size, 0xc8);
  for (let y = 0; y < size; y++) rows[y * (size * 3 + 1)] = 0;
  return Buffer.concat([Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]), chunk("IHDR", header), chunk("IDAT", zlib.deflateSync(rows)), chunk("IEND", Buffer.alloc(0))]);
})();
const showPlaceholder = (route) => route.fulfill({ status: 200, contentType: "image/png", body: placeholder });

let distReal = "";
function inBuild(pathname) {
  try {
    const file = path.join(dist, path.posix.normalize(`/${decodeURIComponent(pathname)}`));
    if (!fs.statSync(file, { throwIfNoEntry: false })?.isFile()) return false;
    return fs.realpathSync(file).startsWith(distReal + path.sep);
  } catch {
    return false;
  }
}

// templateMatches says whether a request path is one of the contract's path templates, as /galleries/{id}.
function templateMatches(template, requested) {
  const escape = (s) => s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  const source = template.split(/\{[^}]*\}/).map(escape).join("[^/]+");
  return new RegExp(`^${source}/?$`).test(requested);
}

// The built page: its own origin only. A view with a state asks the mock for the named answer to that method and path
// (Prism's Prefer header) and for the success answer to everything else.
function guard(view) {
  return async (route) => {
    const request = route.request();
    let url;
    try {
      url = new URL(request.url());
    } catch {
      return route.abort();
    }
    const image = request.resourceType() === "image";
    if (url.origin !== appOrigin) return image ? showPlaceholder(route) : route.abort();
    if (image && !inBuild(url.pathname)) return showPlaceholder(route);
    const answer = view.answer;
    // The answer's path is the contract's, /api included, as the request's is (change 2026-12-10-api-seam).
    if (answer && request.method() === answer.method && url.pathname.startsWith("/api/") && templateMatches(answer.path, url.pathname)) {
      return route.continue({ headers: { ...request.headers(), prefer: `code=${answer.status}` } });
    }
    return route.continue();
  };
}

// The prototype page: the files of its own folder only.
const types = {
  ".html": "text/html; charset=utf-8", ".css": "text/css; charset=utf-8", ".svg": "image/svg+xml", ".png": "image/png", ".jpg": "image/jpeg",
  ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp", ".avif": "image/avif", ".ico": "image/x-icon", ".woff2": "font/woff2",
  ".woff": "font/woff", ".ttf": "font/ttf", ".otf": "font/otf", ".txt": "text/plain; charset=utf-8",
};
// beside is the file under the prototypes' folder that a request's path names, or null: where the path leads decides,
// links followed, so neither ".." nor a link takes a request out of the folder.
function beside(pathname) {
  try {
    const folder = fs.realpathSync(protoDir);
    const led = fs.realpathSync(path.join(folder, decodeURIComponent(pathname)));
    return led.startsWith(folder + path.sep) && fs.statSync(led).isFile() ? led : null;
  } catch {
    return null;
  }
}
// prototypeGuard answers every request of one picture of a prototype. The page is served once, as a page. A later
// navigation, of the page or of a frame in it, gets an answer with no content, which leaves the page where it is (a
// refused one would put the browser's error page in its place). Everything else is a file of the folder, or is refused.
function prototypeGuard(html) {
  const asked = `${prototypeOrigin}/`;
  let opened = false;
  return (route) => {
    const request = route.request();
    if (request.isNavigationRequest()) {
      if (opened || request.url() !== asked) return route.fulfill({ status: 204 });
      opened = true;
      return route.fulfill({ status: 200, contentType: types[".html"], body: html });
    }
    let url;
    try {
      url = new URL(request.url());
    } catch {
      return route.abort();
    }
    if (url.origin !== prototypeOrigin) return route.abort();
    const file = beside(url.pathname);
    if (!file) return route.abort();
    return route.fulfill({ status: 200, contentType: types[path.extname(file).toLowerCase()] ?? "application/octet-stream", body: fs.readFileSync(file) });
  };
}

// ---- Time: a page that never stops ends in a finding, and so does the whole run.
class Stuck extends Error {}
async function within(ms, work) {
  let timer;
  try {
    return await Promise.race([work(), new Promise((_, no) => { timer = setTimeout(() => no(new Stuck(`did not settle in ${Math.round(ms / 1000)} s`)), ms); })]);
  } finally {
    clearTimeout(timer);
  }
}
const quietly = (promise) => promise.catch(() => {});
const close = (context) => quietly(Promise.race([context.close(), wait(5000)]));

// ---- Pictures.
const escapeHtml = (text) => text.replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[c]);

let browser;
let written = 0;

// settle runs in the page: the mode as the theme reads it (data-theme, beside the browser's own setting), then the fonts,
// the transitions and the images, each bounded.
async function settle(mode) {
  document.documentElement.setAttribute("data-theme", mode);
  const frame = () => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)));
  await frame();
  const finished = Promise.all(document.getAnimations().map((a) => a.finished.catch(() => {})));
  const images = Promise.all([...document.images].map((i) => (i.complete ? null : new Promise((done) => { i.onload = i.onerror = done; }))));
  await Promise.race([Promise.all([document.fonts.ready, finished, images]), new Promise((done) => setTimeout(done, 3000))]);
  await frame();
  return Math.max(document.documentElement.scrollHeight, document.body?.scrollHeight ?? 0);
}

async function photograph(tab, width, height) {
  const high = Math.min(Math.max(Math.ceil(height), 1), cut);
  return tab.screenshot({ type: "png", fullPage: true, clip: { x: 0, y: 0, width, height: high }, animations: "disabled", caret: "hide" });
}

// compose draws the caption in a page of its own, with scripts off, above the picture: nothing of the app is near it.
async function compose(shot, width, lines) {
  const image = PNGsize(shot);
  const context = await browser.newContext({ viewport: { width, height: image.height + captionHeight }, javaScriptEnabled: false, serviceWorkers: "block", acceptDownloads: false });
  try {
    await context.route("**/*", (route) => route.abort());
    const tab = await context.newPage();
    const [first, ...rest] = lines;
    await tab.setContent(
      `<!doctype html><meta charset="utf-8"><style>html,body{margin:0;background:#fff}
.c{box-sizing:border-box;width:${width}px;height:${captionHeight}px;padding:2px 6px;background:#1b1b1f;color:#fff;font:11px/14px monospace}
.c div{height:14px;overflow:hidden;white-space:nowrap;text-overflow:ellipsis}
img{display:block;width:${width}px;height:${image.height}px}</style>
<div class="c"><div>${escapeHtml(first)}</div><div>${escapeHtml(rest.join(" | "))}</div></div>
<img src="data:image/png;base64,${shot.toString("base64")}">`,
      { waitUntil: "load" },
    );
    return await tab.screenshot({ type: "png", clip: { x: 0, y: 0, width, height: image.height + captionHeight } });
  } finally {
    await close(context);
  }
}
const PNGsize = (buffer) => ({ width: buffer.readUInt32BE(16), height: buffer.readUInt32BE(20) });

function keep(view, name, buffer, text) {
  const label = view.state ? `${view.id} (state ${view.state})` : view.id;
  if (buffer.length > fileMost) {
    find(`screens: ${label}: the picture ${name} is ${buffer.length} bytes, over the 2 MiB a picture may hold: the page is too heavy to keep`);
    return;
  }
  if (written + buffer.length > totalMost) {
    find(`screens: ${label}: the picture ${name} takes the pictures of the task over 18 MiB`);
    return;
  }
  fs.writeFileSync(path.join(outDir, name), buffer, { flag: "wx", mode: 0o644 });
  written += buffer.length;
  console.log(`screens: wrote ${name}: ${text}`);
}

const nameOf = (view, mode, width, side) => `${view.id}.${view.state ?? "_"}.${mode}.${width}.${side}.png`;
const headOf = (view, mode, width, side) => [`screen ${view.id}`, `state ${view.state ?? "none"}`, mode, `${width}px`, side];

// built takes the built page's picture. It says whether the address is one of the router's routes, and takes no
// picture when it is not.
// iconsIn runs in a page: each icon named by data-icon, with the section it is in, known by its label or its first
// heading ("" outside any).
function iconsIn() {
  const sectionOf = (el) => {
    const s = el.closest("section, aside, nav, header, footer, form, article");
    if (!s) return "";
    const label = s.getAttribute("aria-label") ?? s.querySelector("h1, h2, h3, h4, h5, h6")?.textContent ?? "";
    return label.replace(/\s+/g, " ").trim();
  };
  return [...document.querySelectorAll("[data-icon]")].map((el) => [sectionOf(el), el.getAttribute("data-icon") ?? ""]);
}

// sameIcons finds each icon of the prototype in the built page: in the same section when the built page has one by
// that name, and anywhere in the page otherwise.
function sameIcons(label, built, prototype) {
  const sections = new Set(built.map(([section]) => section));
  const seen = new Set();
  for (const [section, name] of prototype) {
    const key = `${section}\u0000${name}`;
    if (seen.has(key)) continue;
    seen.add(key);
    const found = sections.has(section) ? built.some(([s, n]) => s === section && n === name) : built.some(([, n]) => n === name);
    if (!found) {
      const where = section ? `in the section ${JSON.stringify(tame(section, 60))}` : "outside any section";
      find(`screens: ${label}: the prototype's icon ${JSON.stringify(tame(name, 40))} ${where} is not in the built page; ` +
        `draw it with <Icon name=${JSON.stringify(tame(name, 40))} /> (src/components/ui/icon.tsx)`);
    }
  }
}

async function built(view, mode, width, routed) {
  const context = await browser.newContext({ colorScheme: mode, reducedMotion: "reduce", viewport: { width, height: 900 }, serviceWorkers: "block", acceptDownloads: false });
  try {
    await context.addInitScript(keepRoutes);
    await context.addInitScript(([name, value]) => window.localStorage.setItem(name, value), [sessionName, sessionValue]);
    await context.addCookies([{ name: sessionName, value: sessionValue, url: appOrigin }]);
    await context.route("**/*", guard(view));
    await context.routeWebSocket(/.*/, (socket) => quietly(socket.close()));
    const tab = await context.newPage();
    let errors = 0;
    tab.on("pageerror", () => { errors++; });
    return await within(pageMs, async () => {
      await tab.goto(`${app}${view.address}`, { waitUntil: "load", timeout: pageMs });
      await tab.waitForLoadState("networkidle", { timeout: quietMs }).catch(() => {});
      if (routed.value === undefined) {
        const routes = (await tab.evaluate(() => (window.__yggRoutes ? window.__yggRoutes() : []))).map(tidy);
        const asked = tidy(view.address.split("?")[0]);
        if (routes.length === 0) {
          routed.value = false;
          find(`screens: ${view.id}: the routes of the app cannot be listed: it made no TanStack router (src/router.tsx)`);
        } else {
          routed.value = routes.some((route) => pattern(route).match.test(asked));
          if (!routed.value) find(`screens: ${view.id}: the address ${tame(view.address)} matches no route of the app's router`);
        }
      }
      if (!routed.value) return null;
      const height = await tab.evaluate(settle, mode);
      const shot = await photograph(tab, width, height);
      const now = new URL(tab.url());
      const shown = `${tidy(now.pathname)}${now.search}`;
      const parts = headOf(view, mode, width, "built");
      const [askedPath, ...askedQuery] = view.address.split("?");
      if (shown !== tidy(askedPath) + (askedQuery.length ? `?${askedQuery.join("?")}` : "")) {
        parts.push(`address ${tame(view.address, 80)}, shown at ${tame(shown, 80)}`);
      }
      if (errors > 0) parts.push(`${errors} ${errors === 1 ? "error" : "errors"}`);
      return { shot, parts, icons: await tab.evaluate(iconsIn) };
    });
  } finally {
    await close(context);
  }
}

// settlePrototype runs in the prototype's page. With scripts off the page has no timer and no frame callback, so it
// waits only for what the browser itself promises: it sets the mode as the theme reads it (data-theme, beside the
// browser's own setting) and waits for the faces that the page then shows. The height is the styled page's.
async function settlePrototype(mode) {
  const root = document.documentElement;
  root.setAttribute("data-theme", mode);
  await document.fonts.ready;
  return Math.max(root.scrollHeight, document.body?.scrollHeight ?? 0);
}

// prototyped takes the prototype page's picture: scripts off, and nothing loaded but the page and the files of its folder.
async function prototyped(view, html, mode, width) {
  const context = await browser.newContext({ colorScheme: mode, reducedMotion: "reduce", viewport: { width, height: 900 }, serviceWorkers: "block", javaScriptEnabled: false, acceptDownloads: false });
  try {
    await context.route("**/*", prototypeGuard(html));
    await context.routeWebSocket(/.*/, (socket) => quietly(socket.close()));
    const tab = await context.newPage();
    return await within(pageMs, async () => {
      await tab.goto(`${prototypeOrigin}/`, { waitUntil: "load", timeout: pageMs });
      // With scripts off, the page can still be told its mode from outside.
      const height = await tab.evaluate(settlePrototype, mode);
      return { shot: await photograph(tab, width, height), parts: headOf(view, mode, width, "prototype"), icons: await tab.evaluate(iconsIn) };
    });
  } finally {
    await close(context);
  }
}

function prototypeOf(view) {
  const file = path.join(protoDir, view.prototype);
  try {
    const info = fs.lstatSync(file);
    if (!info.isFile()) throw new Error("it is not a regular file");
    if (info.size > protoMost) throw new Error("it is over 4 MiB");
    return fs.readFileSync(file, "utf8");
  } catch (e) {
    find(`screens: ${view.id}: the prototype ${view.prototype} cannot be read from the design input: ${tame(e.message)}`);
    return null;
  }
}

async function run(list) {
  for (const view of list) {
    const label = view.state ? `${view.id} (state ${view.state})` : view.id;
    const html = prototypeOf(view);
    const routed = { value: undefined };
    const icons = { built: null, prototype: null };
    const widest = widths[widths.length - 1];
    let builtOk = true;
    for (const mode of modes) {
      for (const width of widths) {
        if (builtOk) {
          try {
            const taken = await built(view, mode, width, routed);
            if (taken) {
              keep(view, nameOf(view, mode, width, "built"), await compose(taken.shot, width, taken.parts), taken.parts.join(" | "));
              if (mode === modes[0] && width === widest) icons.built = taken.icons;
            } else builtOk = false;
          } catch (e) {
            builtOk = false;
            const why = e instanceof Stuck || e?.name === "TimeoutError" ? `the page did not settle in ${Math.round(pageMs / 1000)} s` : `the page could not be photographed: ${tame(e?.message ?? e, 300)}`;
            find(`screens: ${label}: ${why} (${mode}, ${width}px)`);
          }
        }
        if (html === null || routed.value === false) continue;
        try {
          const taken = await prototyped(view, html, mode, width);
          keep(view, nameOf(view, mode, width, "prototype"), await compose(taken.shot, width, taken.parts), taken.parts.join(" | "));
          if (mode === modes[0] && width === widest) icons.prototype = taken.icons;
        } catch (e) {
          find(`screens: ${label}: the prototype could not be photographed: ${tame(e?.message ?? e, 300)} (${mode}, ${width}px)`);
        }
      }
    }
    if (icons.built && icons.prototype) sameIcons(label, icons.built, icons.prototype);
  }
}

// ---- Main.
const watchdog = setTimeout(() => {
  console.error("screens: the capture did not end in 5 minutes");
  process.exit(2);
}, 280_000);
let code = 0;
try {
  if (!app || !dist || !outDir || !protoDir || !findingsFile) throw new Error("usage: node screens.mjs <app url> <dist> <captures> <prototypes> <findings>");
  distReal = fs.realpathSync(dist);
  const list = views();
  const baked = createRequire(new URL("../../a11y/package.json", import.meta.url));
  try {
    browser = await baked(process.env.YGG_PLAYWRIGHT || "playwright-core").chromium.launch();
  } catch (e) {
    console.error(`screens: no browser: ${e}`);
    process.exit(3);
  }
  try {
    await run(list);
  } finally {
    await quietly(Promise.race([browser.close(), wait(10_000)]));
  }
  fs.writeFileSync(findingsFile, findings.map((line) => `${line}\n`).join(""));
  console.log(`screens: ${list.length} view(s), ${findings.length} finding(s)`);
  code = findings.length ? 1 : 0;
} catch (e) {
  console.error(`screens: ${e?.message ?? e}`);
  code = 2;
}
clearTimeout(watchdog);
process.exit(code);
