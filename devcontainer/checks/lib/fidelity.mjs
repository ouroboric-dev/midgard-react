// The fidelity check of a web leaf (spec §9.5): a headless browser draws the built product's /styleguide and the
// design input's reference page (design/reference/playground.html), in light and dark at 390, 820 and 1280 pixels
// wide, and compares the computed styles of each base component and state, and of the layout classes. The logo and
// the mark it shows are the design input's files of the mode. Every difference is a finding.
//
//   node fidelity.mjs <leaf, built: its dist/ is the product> <file for the findings> [the reference page's SHA-256
//     from before the build, or "none"]
//
// It exits 0 with no difference, 1 with differences, 3 with no browser and 2 when it cannot compare.
//
// The product and the design input are the leaf's files, so neither answers for itself:
// - the list of specimens is here: one the product leaves out or hides is a finding;
// - the browser reads the styles in a world of its own, where the product's scripts have replaced nothing;
// - the reference page is only drawn: no script of it runs and it loads nothing;
// - the product is served from dist/ by this script, and asks no other server for anything.
// The browser is the stack's, driven by the Playwright library of the a11y project baked beside these scripts, not
// by a package of the leaf. YGG_PLAYWRIGHT names another copy of it, for the realm's own tests.
import console from "node:console";
import { createHash } from "node:crypto";
import fs from "node:fs";
import { createRequire } from "node:module";
import path from "node:path";
import process from "node:process";
import { setTimeout, clearTimeout } from "node:timers";
import { URL } from "node:url";

const modes = ["light", "dark"];
const widths = [390, 820, 1280];
const app = "http://product.ygg.invalid";
const page = "design/reference/playground.html";
const limit = 100; // the failures one typed result of a split log holds

const sides = ["top", "right", "bottom", "left"];
const props = [
  "color", "background-color", "background-image",
  ...sides.flatMap((s) => [`border-${s}-width`, `border-${s}-style`, `border-${s}-color`]),
  "border-top-left-radius", "border-top-right-radius", "border-bottom-right-radius", "border-bottom-left-radius",
  "box-shadow", "font-family", "font-size", "font-weight", "line-height",
  ...sides.map((s) => `padding-${s}`),
  "row-gap", "column-gap", "outline-style", "outline-width", "outline-color", "outline-offset", "min-height",
  "transition-duration", "transition-timing-function", "animation-duration", "filter", "transform", "opacity", "cursor",
  "text-decoration-line", "text-underline-offset", "flex-direction", "justify-content", "align-items",
  "fill", "stroke", "stroke-width",
];
const size = ["width", "height"];
const inherited = ["color", "font-family", "font-size", "font-weight", "line-height"];

// The specimens: for each base component, variant and state, where it is on /styleguide and on the reference page.
const specimens = [];
const own = (component, variant, state) => `[data-component="${component}"]${variant ? `[data-variant="${variant}"]` : ""}[data-state="${state}"]`;
// drawn: the product draws the state from data-state. real: the browser puts the product's default specimen in the
// state, as a reader would, and it must look the same. reference.how makes the state on the reference page.
const drawn = (name, state, product, reference, more = {}) => specimens.push({ name, state, product, reference, names: props, ...more });
const real = (name, state, kind, product, how, reference) =>
  specimens.push({ name, state: `${state} (real ${kind})`, product, how, reference, names: props, real: true });
const pseudo = (p) => ({ pseudo: p });
const set = (attributes) => ({ set: attributes });
const disabled = set({ "aria-disabled": "true" });
const pressed = [["hover", "hover"], ["active", "active"], ["focus", "focus-visible"]];

for (const [component, cls, section, variants] of [["button", ".ds-btn", "Buttons", ["filled", "outlined", "soft"]], ["link", ".ds-link", "Links", ["underlined", "colour"]]]) {
  for (const v of variants) {
    const name = `${component} ${v}`;
    const reference = { section, root: `${cls}[data-variant="${v}"]` };
    const base = { root: own(component, v, "default") };
    drawn(name, "default", base, reference);
    for (const [state, p] of pressed) {
      drawn(name, state, { root: own(component, v, state) }, { ...reference, how: pseudo(p) });
      real(name, state, "pseudo-class", base, pseudo(p), { ...reference, how: pseudo(p) });
    }
    drawn(name, "disabled", { root: own(component, v, "disabled") }, { ...reference, how: disabled });
    // A button element is disabled by its own attribute, anything else says so.
    real(name, "disabled", "attribute", base, { disable: true }, { ...reference, how: disabled });
  }
}

const field = { section: "Fields", root: ".ds-field", nth: 0 };
const wrong = { section: "Fields", root: ".ds-field", nth: 1 };
const control = '[data-part="control"]';
const off = set({ disabled: "" });
for (const state of ["default", "focus", "error", "disabled"]) {
  const product = { root: own("field", "", state) };
  const reference = state === "error" ? wrong : field;
  const how = state === "focus" ? pseudo("focus-visible") : state === "disabled" ? off : undefined;
  const referred = (part) => ({ ...reference, part, how, on: how && "input" });
  drawn("field", state, product, referred(undefined));
  drawn("field label", state, { ...product, part: "label" }, referred(undefined), { names: inherited });
  drawn("field control", state, { ...product, part: control }, referred("input"));
  if (state === "error") drawn("field error", state, { ...product, part: '[data-part="error"]' }, referred(".ds-error"));
}
drawn("field placeholder", "default", { root: own("field", "", "default"), part: control, placeholder: true }, { ...field, part: "input", placeholder: true }, { names: ["color"] });
const baseControl = { root: own("field", "", "default"), part: control };
real("field control", "focus", "pseudo-class", baseControl, pseudo("focus-visible"), { ...field, part: "input", how: pseudo("focus-visible") });
real("field control", "disabled", "attribute", baseControl, off, { ...field, part: "input", how: off });
real("field control", "error", "attribute", baseControl, set({ "aria-invalid": "true" }), { ...wrong, part: "input" });

for (const v of ["bordered", "surface", "raised"]) {
  const reference = { section: "Cards", root: `.ds-card[data-variant="${v}"]` };
  const product = { root: own("card", v, "default") };
  drawn(`card ${v}`, "default", product, reference);
  drawn(`card ${v} title`, "default", { ...product, part: '[data-part="title"]' }, { ...reference, part: "h3" });
  drawn(`card ${v} text`, "default", { ...product, part: "p" }, { ...reference, part: "p" });
}
for (const v of ["tint", "bar"]) {
  for (const tone of ["ok", "warn", "crit"]) {
    drawn(`message ${v} ${tone}`, "default", { root: `${own("message", v, "default")}[data-tone="${tone}"]` },
      { section: "Messages", root: `.ds-message[data-variant="${v}"][data-tone="${tone}"]` });
  }
}
for (const v of ["left", "centre"]) {
  const name = `navigation ${v}`;
  const reference = { root: `nav.ds-nav[data-variant="${v}"]` };
  const root = own("navigation", v, "default");
  const link = (state) => ({ root: `${root} [data-part="link"][data-state="${state}"]` });
  const other = { ...reference, part: "a:not([aria-current])" };
  drawn(name, "default", { root }, reference);
  drawn(`${name} current link`, "default", link("current"), { ...reference, part: 'a[aria-current="page"]' });
  drawn(`${name} link`, "default", link("default"), other);
  const current = { ...reference, part: 'a[aria-current="page"]' };
  for (const [state, p] of pressed) {
    drawn(`${name} link`, state, link(state), { ...other, how: pseudo(p) });
    real(`${name} link`, state, "pseudo-class", link("default"), pseudo(p), { ...other, how: pseudo(p) });
    real(`${name} current link`, state, "pseudo-class", link("current"), pseudo(p), { ...current, how: pseudo(p) });
  }
  // The logo is the company's own picture: only its size is the recipe's. The one shown in the mode is compared.
  drawn(`${name} logo`, "default", { root, part: "img", shown: true }, { ...reference, part: ".logo svg", shown: true }, { names: size });
}
for (const v of ["borderless", "rounded", "framed"]) {
  drawn(`image ${v}`, "default", { root: own("image", v, "default") }, { section: "Images", root: `.ds-image[data-variant="${v}"]` });
}

// The icons follow the reference page. Before the company chooses its set, it shows a drawn star in each variant, and
// so does /styleguide. After, it shows the company's icons by name (data-icon), each its own file in the text colour:
// each is compared by name, its colour and size; the file's own paint is the company's, not a recipe's.
function iconSpecimens(html) {
  const named = [...new Set([...html.matchAll(/class="ds-icon" data-icon="([a-z0-9-]+)"/g)].map((m) => m[1]))];
  if (named.length > 0) {
    for (const name of named) {
      drawn(`icon ${name}`, "default", { root: `[data-component="icon"][data-icon="${name}"][data-state="default"]` },
        { section: "Icons", root: `.ds-icon[data-icon="${name}"]` }, { names: ["color", ...size] });
    }
    return;
  }
  for (const v of ["outline", "filled"]) {
    const reference = { section: "Icons", root: `.ds-icon[data-variant="${v}"]` };
    const product = { root: own("icon", v, "default") };
    drawn(`icon ${v}`, "default", product, reference, { names: [...props, ...size] });
    drawn(`icon ${v} path`, "default", { ...product, part: "path" }, { ...reference, part: "path" }, { names: [...props, ...size] });
  }
}

// A checkbox or a radio button in a field keeps its own size, beside its label. The reference page shows none: its
// first field is compared with its control turned into one.
for (const type of ["checkbox", "radio"]) {
  const product = { root: `[data-component="field"]:has(> [type="${type}"])` };
  const reference = { ...field, how: set({ type }), on: "input" };
  drawn(`field ${type}`, "default", product, reference, { names: ["display", "align-items", "min-height", "column-gap"] });
  drawn(`field ${type} control`, "default", { ...product, part: control }, { ...reference, part: "input" },
    { names: [...size, "min-height", "flex-shrink", ...sides.flatMap((side) => [`margin-${side}`, `padding-${side}`])] });
}

// The layout classes: a page, a stack, a row and a grid. Both pages are laid out with them, and /styleguide shows each
// in a section "Layout". The reference's own are put in the state compared: data-width on its page, data-gap on its
// first stack, row and grid.
const frame = ["box-sizing", "max-width", ...sides.map((side) => `padding-${side}`)];
const laid = ["display", "row-gap", "column-gap", "flex-wrap", "align-items", "align-content"];
const shows = 'main section[aria-label="Layout"]';
const layouts = [["stack", "main.ds-page > section.ds-stack"], ["row", "main.ds-page .ds-row"], ["grid", "main.ds-page .ds-grid"]];
drawn("page", "default", { root: "main.ds-page" }, { root: "main.ds-page" }, { names: frame });
drawn("page", "narrow", { root: `${shows} .ds-page[data-width="narrow"]` }, { root: "main.ds-page", how: set({ "data-width": "narrow" }) }, { names: frame });
// The blocks of a page are set apart by the page.
drawn("page section", "default", { root: "main.ds-page > section + section" }, { root: "main.ds-page > section + section" }, { names: ["margin-top"] });
for (const [name, reference] of layouts) drawn(name, "default", { root: `${shows} .ds-${name}:not([data-gap])` }, { root: reference }, { names: laid });
// A link that stands alone in a row is as high as the target.
drawn("row link", "default", { root: `${shows} .ds-row > a[data-component="link"]` }, { root: "main.ds-page .ds-row > a.ds-link" }, { names: ["display", "align-items", "min-height"] });

// data-gap takes each step of the company's spacing scale: the steps are the ones the reference page's tokens set.
function gapSpecimens(html) {
  const steps = [...new Set([...html.matchAll(/--space-(\d+)\s*:/g)].map((m) => Number(m[1])))].sort((a, b) => a - b);
  for (const [name, reference] of layouts) {
    for (const n of steps) {
      drawn(name, `gap ${n}`, { root: `${shows} .ds-${name}[data-gap="${n}"]` }, { root: reference, how: set({ "data-gap": String(n) }) }, { names: laid });
    }
  }
}

// What runs in the browser's own world of a page (never the page's): it finds specimens and reads their styles.
function world() {
  const shown = (el) => {
    if (!el.checkVisibility({ opacityProperty: true, visibilityProperty: true, contentVisibilityAuto: true })) return false;
    const r = el.getBoundingClientRect();
    return r.width > 0 && r.height > 0 && r.right + window.scrollX > 0 && r.bottom + window.scrollY > 0;
  };
  const find = (q) => {
    let roots = q.section
      ? [...document.querySelectorAll("main > section")]
          .filter((s) => s.querySelector(":scope > h2")?.textContent.trim() === q.section)
          .flatMap((s) => [...s.querySelectorAll(q.root)])
      : [...document.querySelectorAll(q.root)];
    if (q.reference) roots = roots.slice(q.nth ?? 0, (q.nth ?? 0) + 1);
    return roots.map((root) => {
      if (!q.part) return root;
      const parts = [...root.querySelectorAll(q.part)];
      return (q.shown ? parts.find(shown) : parts[0]) ?? null;
    });
  };
  const read = (el, names) => {
    const s = window.getComputedStyle(el);
    return Object.fromEntries(names.map((n) => [n, s.getPropertyValue(n)]));
  };
  // A change of state may animate: the style is read where every animation that ends has ended.
  const settle = () => {
    for (const a of document.getAnimations()) {
      try {
        a.finish();
      } catch {
        // One that never ends has no end to go to; its duration is compared all the same.
      }
    }
  };
  window.ygg = {
    find,
    read,
    shown,
    settle,
    all: (q, names) => {
      settle();
      return find(q).map((el) => (el ? { shown: shown(el), style: read(el, names) } : null));
    },
    // The text of the file that each image shown under the selector loads; none for one that cannot be loaded.
    pictures: (selector) =>
      Promise.all([...document.querySelectorAll(`${selector} img`)].filter(shown).map((img) => fetch(img.currentSrc).then((r) => r.text()).catch(() => ""))),
    theme: (mode) => {
      const before = document.documentElement.getAttribute("data-theme");
      if (mode === null) document.documentElement.removeAttribute("data-theme");
      else document.documentElement.setAttribute("data-theme", mode);
      return before;
    },
    set: (el, attributes) => {
      const before = Object.keys(attributes).map((k) => [k, el.getAttribute(k)]);
      for (const [k, v] of Object.entries(attributes)) el.setAttribute(k, v);
      return before;
    },
    unset: (el, before) => {
      for (const [k, v] of before) {
        if (v === null) el.removeAttribute(k);
        else el.setAttribute(k, v);
      }
    },
  };
}

// normalise takes out what a computed style says and nothing shows: the colour and line of a side with no width,
// the details of an outline that is not drawn, and the two ways of saying no minimum height.
function normalise(style) {
  const out = { ...style };
  for (const side of sides) {
    if (out[`border-${side}-width`] === "0px") {
      delete out[`border-${side}-style`];
      delete out[`border-${side}-color`];
    }
  }
  if (out["outline-style"] === "none") {
    delete out["outline-width"];
    delete out["outline-color"];
    delete out["outline-offset"];
  }
  if (out["min-height"] === "auto") out["min-height"] = "0px";
  return out;
}

// A drawn page: its own world, and the browser's protocol for what only it can do.
async function open(context, load) {
  const tab = await context.newPage();
  const errors = [];
  tab.on("pageerror", (e) => errors.push(String(e)));
  await load(tab);
  const cdp = await context.newCDPSession(tab);
  const { frameTree } = await cdp.send("Page.getFrameTree");
  const { executionContextId } = await cdp.send("Page.createIsolatedWorld", { frameId: frameTree.frame.id, worldName: "ygg-fidelity" });
  const evaluate = async (expression, returnByValue = true) => {
    const { result, exceptionDetails } = await cdp.send("Runtime.evaluate", { expression, contextId: executionContextId, returnByValue, awaitPromise: true });
    if (exceptionDetails) throw new Error(exceptionDetails.exception?.description ?? exceptionDetails.text);
    return returnByValue ? result.value : result;
  };
  const call = async (objectId, fn, ...args) => {
    const { result, exceptionDetails } = await cdp.send("Runtime.callFunctionOn", { objectId, functionDeclaration: fn, arguments: args.map((value) => ({ value })), returnByValue: true });
    if (exceptionDetails) throw new Error(exceptionDetails.exception?.description ?? exceptionDetails.text);
    return result.value;
  };
  await evaluate(`(${world})()`);
  return { cdp, errors, evaluate, call };
}

async function ready(p) {
  await p.evaluate("document.fonts.ready.then(() => true)");
  await p.cdp.send("DOM.enable");
  await p.cdp.send("CSS.enable");
  await p.cdp.send("DOM.getDocument");
}

const element = async (p, q, index) => (await p.evaluate(`window.ygg.find(${JSON.stringify(q)})[${index}]`, false)).objectId;

// The placeholder is in the browser's own tree under the control, which no script of a page reaches.
async function placeholder(p, objectId) {
  const { node } = await p.cdp.send("DOM.describeNode", { objectId, depth: -1, pierce: true });
  const search = (n) => {
    const a = n.attributes ?? [];
    if (a.some((x, i) => i % 2 === 0 && x === "pseudo" && a[i + 1] === "-webkit-input-placeholder")) return n;
    for (const child of [...(n.shadowRoots ?? []), ...(n.children ?? [])]) {
      const found = search(child);
      if (found) return found;
    }
    return null;
  };
  const found = search(node);
  if (!found) return null;
  const { nodeIds } = await p.cdp.send("DOM.pushNodesByBackendIdsToFrontend", { backendNodeIds: [found.backendNodeId] });
  const { computedStyle } = await p.cdp.send("CSS.getComputedStyleForNode", { nodeId: nodeIds[0] });
  return Object.fromEntries(computedStyle.map((c) => [c.name, c.value]));
}

// inState reads element index of q (its part) while how holds on the element "on" of the same root.
async function inState(p, q, index, how, names) {
  const target = await element(p, { ...q, part: q.on ?? q.part }, index);
  if (!target) return null;
  let before, nodeId;
  if (how.pseudo) {
    ({ nodeId } = await p.cdp.send("DOM.requestNode", { objectId: target }));
    await p.cdp.send("CSS.forcePseudoState", { nodeId, forcedPseudoClasses: [how.pseudo] });
  } else {
    const attributes = how.set ?? ((await p.call(target, "function () { return this.tagName; }")) === "BUTTON" ? { disabled: "" } : { "aria-disabled": "true" });
    before = await p.call(target, "function (a) { return window.ygg.set(this, a); }", attributes);
  }
  const result = (await p.evaluate(`window.ygg.all(${JSON.stringify(q)}, ${JSON.stringify(names)})`))[index];
  if (how.pseudo) await p.cdp.send("CSS.forcePseudoState", { nodeId, forcedPseudoClasses: [] });
  else await p.call(target, "function (b) { window.ygg.unset(this, b); }", before);
  await p.evaluate("window.ygg.settle()");
  return result;
}

// styles reads every element q names (the product's, all of them; the reference's, one): null where there is none,
// else whether it is shown and its computed style.
async function styles(p, q, how, names) {
  const read = await p.evaluate(`window.ygg.all(${JSON.stringify(q)}, ${JSON.stringify(names)})`);
  for (let i = 0; i < read.length; i++) {
    if (!read[i]) continue;
    if (q.placeholder) {
      const style = await placeholder(p, await element(p, q, i));
      read[i] = style && { shown: read[i].shown, style: Object.fromEntries(names.map((n) => [n, style[n]])) };
    } else if (how) {
      read[i] = await inState(p, q, i, how, names);
    }
  }
  return read;
}

const clean = (value) => String(value).replace(/\s+/g, " ").slice(0, 300);
const selector = (q) => [q.section && `section "${q.section}"`, q.root, q.part].filter(Boolean).join(" ");

async function compare(product, reference, mode, width, report) {
  let compared = 0;
  const absent = new Set();
  for (const s of specimens) {
    const say = (what) => report({ key: `${s.name}|${s.state}|${what.split(":")[0]}`, line: `fidelity: ${s.name}, state ${s.state}, ${mode} mode, ${width}px wide: ${what}` });
    const where = JSON.stringify([s.product.root, s.product.part]);
    // A specimen that is not there is one finding where it is drawn, not one more for each state it is put in.
    if (s.real && absent.has(where)) continue;
    const q = { ...s.reference, reference: true };
    const [theirs] = await styles(reference, q, q.how, s.names);
    if (!theirs) {
      say(`the reference page has no such specimen: expected ${selector(q)} in ${page}, found none`);
      continue;
    }
    const mine = await styles(product, s.product, s.how, s.names);
    if (mine.length === 0) mine.push(null);
    for (const one of mine) {
      if (!one) {
        absent.add(where);
        say(`specimen: expected an element matching ${selector(s.product)} on /styleguide, found none`);
        continue;
      }
      if (!one.shown) {
        absent.add(where);
        say(`specimen: expected ${selector(s.product)} shown on /styleguide, found it hidden`);
        continue;
      }
      compared++;
      const expected = normalise(theirs.style);
      const found = normalise(one.style);
      for (const name of s.names) {
        // A property one side leaves out (normalise) is reported by the one that decides it.
        if (name in expected && name in found && expected[name] !== found[name]) {
          say(`${name}: expected ${clean(expected[name])}, found ${clean(found[name])}`);
        }
      }
    }
  }
  return compared;
}

// The logo of the mode. /styleguide shows the logo and the mark in a section "Logo"; the one picture shown of each is
// the design input's file of the mode, for the reader's mode and for the other one set on the page with data-theme,
// as the tokens follow both. The file of dark mode is the light file's name with -dark before .svg. A company may
// have no mark, and while it has no logo the product shows its name.
function logoFiles(leaf, report) {
  const files = {};
  for (const name of ["logo", "logo-dark", "mark", "mark-dark"]) {
    const file = designFile(leaf, `design/logo/${name}.svg`);
    // One that is there and is no file of the design input (a link, say) is a finding, not a logo left unchecked.
    if (file.problem) report({ key: `logo|${name}`, line: `fidelity: ${file.problem}` });
    if (file.bytes) files[`${name}.svg`] = samePicture(file.bytes.toString("utf8"));
  }
  return files;
}

// samePicture writes an SVG as the build may have written it into the bundle: one kind of quote, and no space that
// says nothing.
const samePicture = (svg) => svg.replace(/"/g, "'").replace(/>\s+</g, "><").replace(/\s+/g, " ").trim();

async function logos(product, files, mode, width, report) {
  let compared = 0;
  const other = mode === "dark" ? "light" : "dark";
  for (const [set, state] of [[null, "default"], [other, `data-theme ${other}`]]) {
    const before = await product.evaluate(`window.ygg.theme(${JSON.stringify(set)})`);
    for (const name of ["logo", "mark"]) {
      if (!files[`${name}.svg`]) continue;
      const say = (what) => report({ key: `${name}|${state}|${what.split(":")[0]}`, line: `fidelity: ${name}, state ${state}, ${mode} mode, ${width}px wide: ${what}` });
      const dark = `${name}-dark.svg`;
      const want = (set ?? mode) === "dark" && files[dark] ? dark : `${name}.svg`;
      const selector = `main section[aria-label="Logo"] [data-part="${name}"]`;
      const seen = (await product.evaluate(`window.ygg.pictures(${JSON.stringify(selector)})`)).map(samePicture);
      compared++;
      if (seen.length !== 1) {
        say(`specimen: expected one picture shown in ${selector} on /styleguide, found ${seen.length === 0 ? "none" : seen.length}`);
        continue;
      }
      if (seen[0] !== files[want]) {
        const found = Object.keys(files).find((file) => files[file] === seen[0]);
        say(`picture: expected design/logo/${want}, found ${found ? `design/logo/${found}` : "another picture"}`);
      }
    }
    await product.evaluate(`window.ygg.theme(${JSON.stringify(before)})`);
  }
  return compared;
}

const types = { ".html": "text/html; charset=utf-8", ".js": "text/javascript", ".mjs": "text/javascript", ".css": "text/css", ".json": "application/json", ".svg": "image/svg+xml", ".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp", ".ico": "image/x-icon", ".woff": "font/woff", ".woff2": "font/woff2", ".ttf": "font/ttf", ".otf": "font/otf" };

// serve answers the product's requests from dist/, as its own server does for a page: a file, or the address's index.html, or the app's. There
// is no API behind it and no other server.
function serve(dist, standalone) {
  return async (route) => {
    const url = new URL(route.request().url());
    if (url.origin !== app) return route.abort();
    if (url.pathname.startsWith("/api/")) return route.fulfill({ status: 404, body: "" });
    let name;
    try {
      name = path.posix.normalize(`/${decodeURIComponent(url.pathname)}`);
    } catch {
      return route.fulfill({ status: 400, body: "" });
    }
    // The file, else, in a standalone build only, the page it wrote for the address, else the app's one page. In any
    // other build such a file is the leaf's own, and is not what its app shows at the address.
    const inside = (file) => fs.statSync(file, { throwIfNoEntry: false })?.isFile() && fs.realpathSync(file).startsWith(fs.realpathSync(dist) + path.sep);
    const own = standalone ? [path.join(dist, name, "index.html")] : [];
    const file = [path.join(dist, name), ...own].find(inside) ?? path.join(dist, "index.html");
    return route.fulfill({ status: 200, contentType: types[path.extname(file).toLowerCase()] ?? "application/octet-stream", body: fs.readFileSync(file) });
  };
}

// designFile reads a file of the design input, named from the leaf's top: a regular file, with no link on the way to
// it. One that is not there is missing; one that is something else is a problem.
function designFile(leaf, name) {
  let at = leaf;
  const parts = name.split("/");
  for (const [i, part] of parts.entries()) {
    at = path.join(at, part);
    const info = fs.lstatSync(at, { throwIfNoEntry: false });
    if (!info) return { missing: true };
    if (i < parts.length - 1 ? !info.isDirectory() : !info.isFile()) return { problem: `${name} is not a file of the design input (${parts.slice(0, i + 1).join("/")} is something else)` };
  }
  return { bytes: fs.readFileSync(at) };
}

// referencePage is the design input's own reference page, and (with before) the one that was there before the leaf
// was built.
function referencePage(leaf, before) {
  const file = designFile(leaf, page);
  if (file.missing) return { problem: `${page} is missing${before && before !== "none" ? ": it changed while the leaf was built" : ""}` };
  if (file.problem) return file;
  if (before && createHash("sha256").update(file.bytes).digest("hex") !== before) return { problem: `${page} changed while the leaf was built: the product does not write what it is compared with` };
  return { html: file.bytes.toString("utf8") };
}

// The first finding of each component, state and property goes first, so that a result that holds only so many
// shows every kind of difference.
function ordered(findings) {
  const seen = new Set();
  const first = [];
  const rest = [];
  for (const f of findings) {
    (seen.has(f.key) ? rest : first).push(f.line);
    seen.add(f.key);
  }
  return [...first, ...rest];
}

async function main(leaf, out, before, standalone) {
  const findings = [];
  const report = (f) => findings.push(f);
  const finish = (compared) => {
    const lines = ordered(findings);
    for (const line of lines) console.log(line);
    if (lines.length === 0) {
      if (compared === 0) throw new Error("nothing was compared");
      console.log(`fidelity: ${compared} comparisons of computed styles in light and dark at ${widths.join(", ")}px: no difference`);
      return 0;
    }
    const kept = lines.length > limit ? [...lines.slice(0, limit - 1), `fidelity: ${lines.length - limit + 1} more differences; the log of the check lists them all`] : lines;
    fs.writeFileSync(out, kept.join("\n") + "\n");
    console.log(`fidelity: ${lines.length} differences from the design input's reference`);
    return 1;
  };

  const dist = path.join(leaf, "dist");
  if (!fs.existsSync(path.join(dist, "index.html"))) throw new Error("the leaf has no built product (dist/index.html)");
  const drawing = referencePage(leaf, before);
  if (drawing.problem) {
    report({ key: page, line: `fidelity: ${drawing.problem}` });
    return finish(0);
  }
  gapSpecimens(drawing.html);
  iconSpecimens(drawing.html);
  const files = logoFiles(leaf, report);

  // The library of the image's browser, from the a11y project baked beside the checks. Not from beside node: in a run
  // the factory's own copy of node comes first on PATH, with no packages.
  const baked = createRequire(new URL("../../a11y/package.json", import.meta.url));
  let browser;
  try {
    browser = await baked(process.env.YGG_PLAYWRIGHT || "playwright-core").chromium.launch();
  } catch (e) {
    console.error(`fidelity: no browser: ${e}`);
    return 3;
  }
  try {
    let compared = 0;
    for (const mode of modes) {
      for (const width of widths) {
        const viewport = { width, height: 900 };
        const mine = await browser.newContext({ colorScheme: mode, viewport, serviceWorkers: "block" });
        await mine.route("**/*", serve(dist, standalone));
        const theirs = await browser.newContext({ colorScheme: mode, viewport, serviceWorkers: "block", javaScriptEnabled: false });
        await theirs.route("**/*", (route) => route.abort());
        const reference = await open(theirs, (tab) => tab.setContent(drawing.html, { waitUntil: "load" }));
        await ready(reference);
        const product = await open(mine, (tab) => tab.goto(`${app}/styleguide`, { waitUntil: "load" }));
        let specimen = 0;
        for (const until = Date.now() + 15000; specimen === 0 && Date.now() < until; ) {
          specimen = await product.evaluate('new Promise((r) => setTimeout(r, 50)).then(() => document.querySelectorAll("[data-component][data-state]").length)');
        }
        if (specimen === 0) {
          const errors = product.errors.length ? ` (the page failed: ${clean(product.errors.join("; "))})` : "";
          report({ key: "styleguide", line: `fidelity: /styleguide, ${mode} mode, ${width}px wide: expected specimens marked data-component and data-state, found none${errors}` });
          return finish(0);
        }
        await ready(product);
        compared += await compare(product, reference, mode, width, report);
        compared += await logos(product, files, mode, width, report);
        await mine.close();
        await theirs.close();
      }
    }
    return finish(compared);
  } finally {
    await browser.close();
  }
}

const [leaf, out, before, shape] = process.argv.slice(2);
// A page that never stops (a script that loops) must not hold the run.
const watchdog = setTimeout(() => {
  console.error("fidelity: the comparison did not end in 5 minutes");
  process.exit(2);
}, 300000);
try {
  if (!leaf || !out) throw new Error("usage: node fidelity.mjs <leaf> <file for the findings>");
  process.exitCode = await main(path.resolve(leaf), path.resolve(out), before, shape === "standalone");
} catch (e) {
  console.error(`fidelity: ${e.stack ?? e}`);
  process.exitCode = 2;
} finally {
  clearTimeout(watchdog);
}
