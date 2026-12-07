// theme.mjs writes src/theme.css, the product's theme, from the design input at design/ (a company's identity: its
// tokens.css, fonts.css and font files). Run it in the leaf's top folder, or name the folder: node theme.mjs [leaf].
// "npm run dev", "npm run build" and ./init.sh run it; src/theme.css is not committed. To change a colour, a font or
// a size, the design input changes, never the generated file. Node's standard library only.
//
// theme.css holds the input's @font-face rules (the build serves the font files as the product's own), its token
// properties (light, and dark under prefers-color-scheme and data-theme), the shadcn/ui variables made from them,
// the data-gap rule of the layout classes for each step of the design's spacing scale, and Tailwind's theme: the stock
// palette, sizes, corners and depths are taken out, and the design's put in.
// With no design/ yet (the leaf as scaffolded) it holds the names and no value.
import console from "node:console";
import fs from "node:fs";
import path from "node:path";
import process from "node:process";

const leaf = path.resolve(process.argv[2] ?? ".");
const design = path.join(leaf, "design");

// The shadcn/ui variables, each from a property of the token contract. shadcn's "muted" and "accent" are quiet
// surfaces; the contract's muted is secondary text and its accent is the brand colour, which is shadcn's "primary".
const shadcn = {
  background: "--color-bg",
  foreground: "--color-text",
  card: "--color-surface",
  "card-foreground": "--color-text",
  popover: "--color-surface",
  "popover-foreground": "--color-text",
  primary: "--color-accent",
  "primary-foreground": "--color-on-accent",
  secondary: "--color-surface",
  "secondary-foreground": "--color-text",
  muted: "--color-surface",
  "muted-foreground": "--color-muted",
  accent: "--color-surface",
  "accent-foreground": "--color-text",
  destructive: "--color-crit",
  "destructive-foreground": "--color-bg",
  border: "--color-border",
  input: "--color-border",
  ring: "--focus-color",
};
const colours = ["bg", "surface", "text", "accent-text", "on-accent", "ok", "warn", "crit"];
const roles = ["wordmark", "display", "heading", "body", "ui"];
const sizes = { small: "body", body: "body", h3: "heading", h2: "heading", h1: "heading", display: "display" };
// The names Tailwind gives the first breakpoints; the contract only orders them.
const screens = ["sm", "md", "lg", "xl", "2xl"];

function fail(message) {
  console.error(`theme.mjs: ${message}`);
  process.exit(1);
}

function read(name) {
  try {
    return fs.readFileSync(path.join(design, name), "utf8");
  } catch (e) {
    return fail(`design/${name} ${e.code === "ENOENT" ? "is missing" : `cannot be read (${e.code})`}`);
  }
}

// fontFaces is the input's fonts.css with each url named from src/, where theme.css is. A url must be a file of the
// input: the product serves its own fonts.
function fontFaces(css) {
  return css.replace(/url\(\s*(?:"([^"]*)"|'([^']*)'|([^"')\s]+))\s*\)/g, (_, double, single, bare) => {
    const url = double ?? single ?? bare;
    const file = path.posix.normalize(url);
    if (/^[a-z][a-z0-9+.-]*:/i.test(url) || file.startsWith("/") || file === ".." || file.startsWith("../")) {
      fail(`design/fonts.css names ${url}, which is not a file inside design/`);
    }
    if (!fs.statSync(path.join(design, file), { throwIfNoEntry: false })?.isFile()) {
      fail(`design/fonts.css names ${url}, and design/${file} is not a file`);
    }
    return `url("../design/${file}")`;
  });
}

// numbered is the properties --<prefix>-<n> the tokens set, as [n, value], in the order of n.
function numbered(css, prefix) {
  const found = new Map();
  for (const m of css.matchAll(new RegExp(`--${prefix}-(\\d+)\\s*:\\s*([^;}]+)`, "g"))) found.set(Number(m[1]), m[2].trim());
  return [...found].sort(([a], [b]) => a - b);
}

const hasDesign = fs.existsSync(design);
const tokens = hasDesign ? read("tokens.css") : "";
const faces = hasDesign ? fontFaces(read("fonts.css")) : "";

const theme = [];
const set = (name, value) => theme.push(`  ${name}: ${value};`);
const same = (name) => set(name, `var(${name})`);
for (const space of ["color", "font", "font-weight", "text", "leading", "radius", "shadow", "ease", "breakpoint"]) set(`--${space}-*`, "initial");
for (const name of Object.keys(shadcn)) set(`--color-${name}`, `var(--${name})`);
for (const name of colours) same(`--color-${name}`);
for (const [n] of numbered(tokens, "color-brand")) same(`--color-brand-${n}`);
for (const role of roles) {
  same(`--font-${role}`);
  set(`--font-weight-${role}-base`, `var(--weight-${role})`);
  set(`--font-weight-${role}-strong`, `var(--weight-${role}-strong)`);
}
set("--font-sans", "var(--font-body)");
for (const [size, leading] of Object.entries(sizes)) {
  same(`--text-${size}`);
  set(`--text-${size}--line-height`, `var(--leading-${leading})`);
}
for (const name of ["body", "heading", "display"]) same(`--leading-${name}`);
for (const name of ["sm", "md", "lg", "button"]) same(`--radius-${name}`);
for (const name of ["card", "overlay"]) same(`--shadow-${name}`);
// The design's spacing steps are s1, s2, ... (p-s4, gap-s2), beside Tailwind's own multiples.
for (const [n] of numbered(tokens, "space")) set(`--spacing-s${n}`, `var(--space-${n})`);
set("--spacing-target", "var(--target)");
set("--ease-motion", "var(--motion-easing)");
set("--default-transition-duration", "var(--motion-duration)");
set("--default-transition-timing-function", "var(--motion-easing)");
// A media query cannot read a property, so the breakpoints are written out.
for (const [n, value] of numbered(tokens, "bp")) set(`--breakpoint-${screens[n - 1] ?? `bp${n}`}`, value);

// The framed image's shadow is the contract's recipe, made here from the theme's text colour so that the product's
// source holds no shadow of its own.
const frame = hasDesign ? ":root { --frame-shadow: 0 1px 3px color-mix(in srgb, var(--color-text) 25%, transparent); }" : "";

// data-gap chooses the gap of a stack, a row or a grid (the layout classes of recipes.css). Its rule is written once
// for each step of the design's spacing scale, as the design input's reference/components.css has it, into the layer of
// the recipes.
const gaps = numbered(tokens, "space").map(([n]) => `  :is(.ds-stack, .ds-row, .ds-grid)[data-gap="${n}"] { gap: var(--space-${n}); }`);

const css = [
  "/* Generated by theme.mjs from design/: do not edit, and do not commit. */",
  faces,
  tokens,
  frame,
  ...(gaps.length ? ["@layer components {", ...gaps, "}"] : []),
  ":root {",
  ...Object.entries(shadcn).map(([name, property]) => `  --${name}: var(${property});`),
  "  --radius: var(--radius-md);",
  "}",
  "@theme inline reference {",
  ...theme,
  "}",
  "",
].join("\n");

const out = path.join(leaf, "src", "theme.css");
fs.mkdirSync(path.dirname(out), { recursive: true });
// Removed first and made new: what stands at the name (a link, say) is never written through.
fs.rmSync(out, { force: true });
fs.writeFileSync(out, css, { flag: "wx" });
