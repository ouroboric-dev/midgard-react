// tokens.mjs is the UI check of a web leaf (spec §9.5), run in the leaf's top folder by web-tokens.sh:
//   design copy: design/ is the run's design input or, without one, what it was at the commit that the website's branch
//                starts from, by the hash the run gives in YGG_DESIGN_SHA256;
//   token use:   the product's source sets no colour, font family, font size, radius, shadow or duration of its own.
// The product's source is src/ (without the generated src/theme.css), index.html, the stylesheets, pages and scripts
// of public/, and any code or style file of the leaf that one of those imports. The leaf is untrusted: nothing of it
// is run or imported, no file of it configures the check, and no comment in it silences a finding. It reads text, so
// it finds literals as they are written; a value put together at run time is for the fidelity check and the reviewers.
//
//   node tokens.mjs [--json FILE]    the findings on stdout, and in FILE as an ESLint JSON report; exit 1 with any
//
// Node's standard library only.
import { execFileSync } from "node:child_process";
import console from "node:console";
import crypto from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import process from "node:process";

const leaf = process.cwd();
const found = new Map(); // "file\0line\0rule" -> finding

function add(file, line, rule, message) {
  const key = `${file}\0${line}\0${rule}`;
  if (!found.has(key)) found.set(key, { file, line, rule, message });
}

const stat = (rel) => fs.lstatSync(path.join(leaf, rel), { throwIfNoEntry: false });

// ---- design copy ----

// The bounds Odin's own reader of a design input has (internal/design): more is not a copy of one.
const maxFiles = 500;
const maxBytes = 32 << 20;

function designCopy() {
  const want = process.env.YGG_DESIGN_SHA256 ?? "";
  const say = (file, message) => add(file, 1, "design-copy", message);
  if (!/^[0-9a-f]{64}$/.test(want)) {
    say("design", "the run gave no hash to compare design/ with (YGG_DESIGN_SHA256): this website had no whole design input at design/ at the commit that its branch starts from, or an older ygg gave none; no task can mend this: commit a whole design input at design/ to main, then start a new run; --design helps only with a graph that copies that folder into the website");
    return;
  }
  const top = stat("design");
  if (!top?.isDirectory()) {
    say("design", `design/ ${top ? "is not a folder" : "is missing"}; the run checks it against the design that it recorded, and no task changes it`);
    return;
  }
  const files = []; // [path inside design/, as bytes]
  let bad = false;
  let size = 0;
  const walk = (dir, prefix) => {
    for (const entry of fs.readdirSync(dir, { withFileTypes: true, encoding: "buffer" })) {
      const name = entry.name.toString();
      const rel = prefix.length ? Buffer.concat([prefix, Buffer.from("/"), entry.name]) : entry.name;
      const full = Buffer.concat([dir, Buffer.from("/"), entry.name]);
      if (name.startsWith(".git") || !(entry.isFile() || entry.isDirectory())) {
        bad = true;
        say(`design/${rel}`, "a design input holds only folders and regular files, and no git file");
      } else if (entry.isDirectory()) {
        walk(full, rel);
      } else {
        size += fs.lstatSync(full).size;
        files.push([rel, full]);
        if (files.length > maxFiles || size > maxBytes) throw new RangeError("too big");
      }
    }
  };
  try {
    walk(Buffer.from(path.join(leaf, "design")), Buffer.alloc(0));
  } catch (e) {
    if (!(e instanceof RangeError)) throw e;
    say("design", `design/ holds more than ${maxFiles} files or ${maxBytes} bytes, so it is not a design input`);
    return;
  }
  const hash = crypto.createHash("sha256");
  for (const [rel, full] of files.sort(([a], [b]) => Buffer.compare(a, b))) {
    const body = fs.readFileSync(full);
    hash.update(rel).update(`\0${body.length}\0`).update(body);
  }
  const got = hash.digest("hex");
  if (got === want && !bad) return;
  const why = `design/ differs from the design that the run recorded (sha256:${want}, this is sha256:${got}); no task changes it: put it back as the task found it (git show main:<file> > <file>) and delete what was added; when that does not help, a person changed design/ on main during the run: start a new run`;
  const changed = changedSinceMain();
  if (changed.length === 0) say("design", why);
  for (const file of changed) say(file, why);
}

// changedSinceMain names the files of design/ that differ from the commit the task started from, for the findings'
// locations only: what passes is decided by the hash.
function changedSinceMain() {
  const git = (...args) => execFileSync("git", args, { cwd: leaf, encoding: "utf8", stdio: ["ignore", "pipe", "ignore"] });
  try {
    const base = git("merge-base", "HEAD", "refs/heads/main").trim();
    const list = git("diff", "--no-renames", "--name-only", "-z", base, "--", "design") + git("ls-files", "--others", "-z", "--", "design");
    return [...new Set(list.split("\0").filter(Boolean))].sort();
  } catch {
    return [];
  }
}

// ---- what a literal is ----

const named = `aliceblue antiquewhite aqua aquamarine azure beige bisque black blanchedalmond blue blueviolet brown burlywood
cadetblue chartreuse chocolate coral cornflowerblue cornsilk crimson cyan darkblue darkcyan darkgoldenrod darkgray darkgreen
darkgrey darkkhaki darkmagenta darkolivegreen darkorange darkorchid darkred darksalmon darkseagreen darkslateblue
darkslategray darkslategrey darkturquoise darkviolet deeppink deepskyblue dimgray dimgrey dodgerblue firebrick floralwhite
forestgreen fuchsia gainsboro ghostwhite gold goldenrod gray green greenyellow grey honeydew hotpink indianred indigo ivory
khaki lavender lavenderblush lawngreen lemonchiffon lightblue lightcoral lightcyan lightgoldenrodyellow lightgray lightgreen
lightgrey lightpink lightsalmon lightseagreen lightskyblue lightslategray lightslategrey lightsteelblue lightyellow lime
limegreen linen magenta maroon mediumaquamarine mediumblue mediumorchid mediumpurple mediumseagreen mediumslateblue
mediumspringgreen mediumturquoise mediumvioletred midnightblue mintcream mistyrose moccasin navajowhite navy oldlace olive
olivedrab orange orangered orchid palegoldenrod palegreen paleturquoise palevioletred papayawhip peachpuff peru pink plum
powderblue purple rebeccapurple red rosybrown royalblue saddlebrown salmon sandybrown seagreen seashell sienna silver skyblue
slateblue slategray slategrey snow springgreen steelblue tan teal thistle tomato turquoise violet wheat white whitesmoke
yellow yellowgreen`
  .split(/\s+/)
  .join("|");
const namedColour = new RegExp(`(?<![\\w-])(${named})(?![\\w(-])`, "i");
const colourFunction = /(?<![\w-])(rgba?|hsla?|hwb|lab|lch|oklab|oklch)\(|(?<![\w-])color\(\s*(srgb|display-p3|a98-rgb|prophoto-rgb|rec2020|xyz|from\b)/i;
const cssHex = /#([0-9a-f]{8}|[0-9a-f]{6}|[0-9a-f]{3,4})(?![\w-])/i;
// In a string of code a # after a letter, a digit or a URL's punctuation is a fragment or an entity, not a colour.
const textHex = /(?<![A-Za-z0-9&/=?.#-])#([0-9a-fA-F]{8}|[0-9a-fA-F]{6}|[0-9a-fA-F]{3,4})(?![A-Za-z0-9-])/;
const colourProperty = /color|^background|^border|^outline|^fill$|^stroke$|shadow|^text-decoration|^text-emphasis|^column-rule|filter$|^mask|^--|^-webkit-/;

const cssWide = "inherit|initial|unset|revert-layer|revert";
const sizeKeyword = /(?<![\w-])(xx-small|x-small|small|medium|large|x-large|xx-large|xxx-large|smaller|larger)(?![\w-])/i;

const nonzero = (matches) => [...matches].find((m) => Number(m[1]) !== 0)?.[0];
const dimension = (v) => nonzero(v.matchAll(/(?<![\w#.])-?(\d*\.?\d+)(?:%|[a-z]+(?!\w))/gi));
const time = (v) => nonzero(v.matchAll(/(?<![\w#.])-?(\d*\.?\d+)(?:ms|s)(?![\w])/gi));

// A value without the names of the custom properties it reads; what stands in a var()'s fallback stays.
const unnamed = (v) => v.replace(/var\(\s*--[\w-]+\s*,?/g, "var(");
// What is left of a value once the properties it reads, the CSS-wide keywords and more are taken out.
const residue = (v, more = "") =>
  unnamed(v)
    .replace(new RegExp(`var\\(|(?<![\\w-])(${cssWide}${more})(?![\\w-])|[(),]`, "gi"), " ")
    .trim();

// The kinds of value a property sets, each with the literal it finds in a value. A custom property is of the kind
// its name says.
const kinds = [
  { rule: "font-family", of: /^font-family$|^face$|^--(?!.*(weight|size)).*font-/, find: (v) => residue(v) },
  { rule: "font", of: /^font$/, find: (v) => residue(v) },
  { rule: "font-size", of: /^font-size$|^--.*font-size|^--text-(?!shadow)/, find: (v) => dimension(unnamed(v)) ?? unnamed(v).match(sizeKeyword)?.[0] },
  { rule: "radius", of: /^(-\w+-)?border(-[a-z]+)*-radius$|^--.*(radius|rounded)/, find: (v) => dimension(unnamed(v)) },
  { rule: "shadow", of: /^(-\w+-)?(box|text)-shadow$|^--(?!.*color).*shadow/, find: (v) => residue(v, "|none|inset") },
  { rule: "shadow", of: /^(-\w+-)?(backdrop-)?filter$/, find: (v) => unnamed(v).match(/drop-shadow\(.*?\d.*\)/i)?.[0] },
  { rule: "duration", of: /^(-\w+-)?(transition|animation)(-duration|-delay)?$|^--.*(duration|delay)/, find: (v) => time(unnamed(v)) },
];

// The custom properties the source itself defines, by name: a value that reads one is judged by what it holds.
const defined = new Map();
const uses = []; // typed values that read custom properties, judged once every file has been read

const advice = {
  colour: "use a theme colour",
  "font-family": "use a font of the theme",
  font: "use the theme's font names",
  "font-size": "use a text size of the theme",
  radius: "use a radius of the theme",
  shadow: "use a shadow of the theme",
  duration: "use the theme's motion duration",
};
const literal = (file, line, rule, what) => add(file, line, `token-use/${rule}`, `a literal ${rule} outside the theme, "${what.slice(0, 80)}": ${advice[rule]}`);

function colourIn(file, line, property, value) {
  const bare = value.replace(/url\([^)]*\)/gi, "").replace(/"[^"]*"|'[^']*'/g, "");
  const m = bare.match(cssHex) ?? bare.match(colourFunction) ?? (colourProperty.test(property) ? bare.match(namedColour) : null);
  if (m) literal(file, line, "colour", m[0]);
}

// declaration judges one property and its value, as CSS writes them.
function declaration(file, line, name, raw) {
  const property = name.startsWith("--") ? name : name.toLowerCase();
  const value = raw.replace(/!\s*important/gi, "").trim();
  if (property.startsWith("--")) {
    if (!defined.has(property)) defined.set(property, []);
    defined.get(property).push({ file, line, value });
  }
  colourIn(file, line, property, value);
  for (const kind of kinds) {
    if (!kind.of.test(property)) continue;
    const what = kind.find(value);
    if (what) literal(file, line, kind.rule, what);
    if (value.includes("var(")) uses.push({ kind, value });
  }
}

function judgeReferences() {
  const seen = new Set();
  while (uses.length) {
    const { kind, value } = uses.pop();
    for (const [, name] of value.matchAll(/var\(\s*(--[\w-]+)/g)) {
      if (seen.has(`${kind.rule}\0${name}`)) continue;
      seen.add(`${kind.rule}\0${name}`);
      for (const d of defined.get(name) ?? []) {
        const what = kind.find(d.value);
        if (what) literal(d.file, d.line, kind.rule, what);
        uses.push({ kind, value: d.value });
      }
    }
  }
}

// ---- Tailwind classes ----

const colourUtility = /^(bg|text|border(-[trblxyse])?|ring|ring-offset|inset-ring|fill|stroke|from|via|to|outline|decoration|accent|caret|shadow|inset-shadow|drop-shadow|text-shadow|divide|placeholder)$/;
const stock = [
  ["duration", /^(duration|delay)-0*[1-9]\d*$/],
  ["duration", /^animate-(spin|ping|pulse|bounce)$/],
  ["radius", /^rounded(-[a-z]{1,2})?-full$/],
  ["shadow", /^(drop-shadow(-(xs|sm|md|lg|xl|2xl))?|(inset-shadow|text-shadow)-(2xs|xs|sm|md|lg))$/],
];

// bareClass is a class without its variants (hover:, md:, [&>a]:), its importance and its sign.
function bareClass(token) {
  let depth = 0;
  let start = 0;
  for (let i = 0; i < token.length; i++) {
    if (token[i] === "[" || token[i] === "(") depth++;
    else if (token[i] === "]" || token[i] === ")") depth--;
    else if (token[i] === ":" && depth === 0) start = i + 1;
  }
  return token.slice(start).replace(/^!|!$/g, "").replace(/^-/, "");
}

function classes(file, line, text) {
  for (const token of text.split(/\s+/)) {
    const name = bareClass(token);
    for (const [rule, of] of stock) if (of.test(name)) literal(file, line, rule, token);
    const property = name.match(/^\[(-{0,2}[a-zA-Z][\w-]*):(.+)\](\/.*)?$/);
    if (property) {
      declaration(file, line, property[1], property[2].replaceAll("_", " "));
      continue;
    }
    const arbitrary = name.match(/^([a-z][a-z0-9-]*?)-\[(.*)\](\/(\[[^\]]*\]|[\w.%]+))?$/);
    if (!arbitrary) continue;
    const [, utility] = arbitrary;
    let value = arbitrary[2].replaceAll("_", " ");
    const hint = value.match(/^(length|color|family-name|shadow|number):/)?.[1];
    if (hint) value = value.slice(hint.length + 1);
    if (colourUtility.test(utility)) {
      const bare = value.replace(/url\([^)]*\)/gi, "");
      const m = bare.match(cssHex) ?? bare.match(colourFunction) ?? bare.match(namedColour);
      if (m) literal(file, line, "colour", token);
    }
    let as;
    if (utility === "text") as = "font-size";
    else if (/^rounded(-[a-z]{1,2})?$/.test(utility)) as = "border-radius";
    else if (/^(shadow|inset-shadow|text-shadow)$/.test(utility)) as = "box-shadow";
    else if (utility === "drop-shadow") as = "box-shadow";
    else if (utility === "duration" || utility === "delay") as = "transition-duration";
    else if (utility === "animate") as = "animation";
    else if (utility === "font" && !/^(\d+|var\(.*\))$/.test(value)) as = "font-family";
    if (!as) continue;
    // A shadow's utility that holds only a colour sets the colour of a shadow, judged above.
    if (as === "box-shadow" && (hint === "color" || /^(#[0-9a-fA-F]+|var\(--color-[\w-]+\))$/.test(value))) continue;
    if (as === "transition-duration" && /^\d*\.?\d+$/.test(value)) value += "ms";
    const kind = kinds.find((k) => k.of.test(as));
    const what = kind.find(value);
    if (what) literal(file, line, kind.rule, token);
    if (value.includes("var(")) uses.push({ kind, value });
  }
}

// ---- reading the files ----

const newlines = new Map(); // text -> the offsets of its newlines
// lineAt is the line, from 1, that offset at of text is on.
function lineAt(text, at) {
  let ends = newlines.get(text);
  if (!ends) {
    ends = [];
    for (let i = text.indexOf("\n"); i >= 0; i = text.indexOf("\n", i + 1)) ends.push(i);
    newlines.set(text, ends);
  }
  let low = 0;
  let high = ends.length;
  while (low < high) {
    const mid = (low + high) >> 1;
    if (ends[mid] < at) low = mid + 1;
    else high = mid;
  }
  return low + 1;
}
const blank = (s) => s.replace(/[^\n]/g, " ");

// css reads the declarations and @apply rules of a stylesheet, or of a style attribute. first is the line it
// starts on.
function css(file, source, first = 1, lineComments = false) {
  let text = "";
  for (let i = 0; i < source.length; i++) {
    const c = source[i];
    if (c === '"' || c === "'") {
      let j = i + 1;
      while (j < source.length && source[j] !== c && source[j] !== "\n") j += source[j] === "\\" ? 2 : 1;
      text += source.slice(i, j + 1);
      i = j;
    } else if (source.startsWith("/*", i)) {
      const end = source.indexOf("*/", i + 2);
      const stop = end < 0 ? source.length : end + 2;
      text += blank(source.slice(i, stop));
      i = stop - 1;
    } else if (lineComments && source.startsWith("//", i) && /(^|\n)[ \t]*$/.test(text)) {
      const end = source.indexOf("\n", i);
      const stop = end < 0 ? source.length : end;
      text += blank(source.slice(i, stop));
      i = stop - 1;
    } else text += c;
  }
  let start = 0;
  let depth = 0;
  let quote = "";
  const segment = (end, closer) => {
    const part = text.slice(start, end);
    const line = first - 1 + lineAt(text, start + part.length - part.trimStart().length);
    start = end + 1;
    if (closer === "{") return; // a selector or an at-rule's head
    const apply = part.match(/^\s*@apply\s+([\s\S]*)$/);
    if (apply) return classes(file, line, apply[1]);
    const m = part.match(/^\s*(-{0,2}[a-zA-Z][\w-]*)\s*:([\s\S]*)$/);
    if (m) declaration(file, line, m[1], m[2]);
  };
  for (let i = 0; i < text.length; i++) {
    const c = text[i];
    if (quote) {
      if (c === "\\") i++;
      else if (c === quote || c === "\n") quote = "";
    } else if (c === '"' || c === "'") quote = c;
    else if (c === "(") depth++;
    else if (c === ")") depth = Math.max(0, depth - 1);
    else if (c === "{" || c === "}" || (c === ";" && depth === 0)) {
      segment(i, c);
      depth = 0;
    }
  }
  segment(text.length, "");
  return text;
}

// lex blanks the comments of a script and finds its strings, a template literal's text among them. A quote with no
// partner on its line (an apostrophe in JSX text) opens nothing, and what may be text rather than a comment is read.
function lex(source) {
  const out = source.split("");
  const strings = [];
  const templates = []; // the open braces of each ${ } being read
  const wipe = (from, to) => {
    for (let i = from; i < to; i++) if (out[i] !== "\n") out[i] = " ";
  };
  const template = (i) => {
    let j = i;
    while (j < source.length && source[j] !== "`" && !source.startsWith("${", j)) j += source[j] === "\\" ? 2 : 1;
    strings.push({ at: i, value: source.slice(i, j) });
    if (source[j] !== "$") return j;
    templates.push(0);
    return j + 1;
  };
  const opensComment = (i) => i === 0 || /[\s;{}(),=]/.test(source[i - 1]);
  for (let i = 0; i < source.length; i++) {
    const c = source[i];
    if (source.startsWith("//", i) && opensComment(i)) {
      let end = source.indexOf("\n", i);
      if (end < 0) end = source.length;
      if (/<\/|\/>/.test(source.slice(i + 2, end))) continue; // JSX follows: this was text
      wipe(i, end);
      i = end - 1;
    } else if (source.startsWith("/*", i) && opensComment(i) && source.indexOf("*/", i + 2) >= 0) {
      const end = source.indexOf("*/", i + 2) + 2;
      wipe(i, end);
      i = end - 1;
    } else if (c === '"' || c === "'") {
      let j = i + 1;
      while (j < source.length && source[j] !== c && source[j] !== "\n") j += source[j] === "\\" ? 2 : 1;
      if (source[j] !== c) continue;
      strings.push({ at: i + 1, value: source.slice(i + 1, j) });
      i = j;
    } else if (c === "`") i = template(i + 1);
    else if (c === "{" && templates.length) templates[templates.length - 1]++;
    else if (c === "}" && templates.length) {
      if (templates.at(-1) === 0) {
        templates.pop();
        i = template(i + 1);
      } else templates[templates.length - 1]--;
    }
  }
  return { code: out.join(""), strings };
}

// The names a script gives a style: a key of a style object, a property assigned, or an attribute in JSX.
const styleKey =
  /(?<![\w$-])(["']?)(color|background|backgroundColor|border|borderColor|border(?:Top|Right|Bottom|Left)Color|outline|outlineColor|textDecorationColor|caretColor|accentColor|fill|stroke|stopColor|stop-color|floodColor|flood-color|lightingColor|lighting-color|fontFamily|font-family|fontSize|font-size|font|borderRadius|border(?:TopLeft|TopRight|BottomLeft|BottomRight|StartStart|StartEnd|EndStart|EndEnd)Radius|boxShadow|textShadow|filter|transition|transitionDuration|transitionDelay|animation|animationDuration|animationDelay)\1[ \t]*(=(?![=>])|:)\s*/g;
const kebab = (name) => name.replace(/[A-Z]/g, (c) => `-${c.toLowerCase()}`);

// valueAt reads the expression that starts at i: to the end of the braces of a JSX attribute, to the closing quote
// of an attribute, or else to what ends a property or a statement.
function valueAt(code, i, separator) {
  let depth = 0;
  const attribute = separator === "=" && /["'{]/.test(code[i] ?? "");
  for (let j = i; j < code.length && j - i < 2000; j++) {
    const c = code[j];
    if (c === '"' || c === "'" || c === "`") {
      let k = j + 1;
      while (k < code.length && code[k] !== c && (c === "`" || code[k] !== "\n")) k += code[k] === "\\" ? 2 : 1;
      j = k;
      if (attribute && depth === 0) return code.slice(i, j + 1);
    } else if (c === "(" || c === "[" || c === "{") depth++;
    else if (c === ")" || c === "]" || c === "}") {
      if (depth === 0) return code.slice(i, j);
      depth--;
      if (attribute && depth === 0) return code.slice(i, j + 1);
    } else if (depth === 0 && (c === "," || c === ";")) return code.slice(i, j);
    else if (depth === 0 && c === "\n" && !/[?:|&+=]\s*$/.test(code.slice(i, j)) && !/^\s*[?:|&+.]/.test(code.slice(j + 1, j + 200))) return code.slice(i, j);
  }
  return code.slice(i, i + 2000);
}

function styles(file, code, first) {
  for (const m of code.matchAll(styleKey)) {
    const property = kebab(m[2]);
    const start = m.index + m[0].length;
    const expression = valueAt(code, start, m[3]);
    const values = [];
    for (const s of expression.matchAll(/(["'`])((?:\\.|(?!\1)[^\\])*)\1/g)) {
      if (!/[!=]=\s*$/.test(expression.slice(0, s.index))) values.push({ at: s.index, value: s[2] });
    }
    // A number is a value when it is the whole of the expression, or of one side of a choice.
    const unit = /radius|font-size/.test(property) ? "px" : /duration|delay/.test(property) ? "ms" : "";
    if (unit) {
      for (const n of expression.matchAll(/(?<=^\s*\{?\s*|[?:|]\s*)(-?\d*\.?\d+)(?=\s*(\}?\s*$|[:|]))/g)) values.push({ at: n.index, value: n[1] + unit });
    }
    for (const { at, value } of values) {
      const line = first - 1 + lineAt(code, start + at);
      // In a script these two names are as often data as style: only what can be nothing but a style is judged.
      if (property === "font") {
        const what = dimension(unnamed(value));
        if (what) literal(file, line, "font", what);
      } else if (property === "filter") {
        const kind = kinds.find((k) => k.of.test(property));
        const what = kind.find(value);
        if (what) literal(file, line, kind.rule, what);
      } else declaration(file, line, property, value);
    }
  }
}

const cssInText = /(^|[;{\s])(font-family|font-size|border-radius|box-shadow|text-shadow|transition(-duration|-delay)?|animation(-duration|-delay)?)\s*:/i;

// script reads a script (or a JSON file): its strings, and the styles it names.
function script(file, source, first = 1) {
  const { code, strings } = lex(source);
  for (const { at, value } of strings) {
    const line = first - 1 + lineAt(source, at);
    const plain = value.replace(/url\([^)]*\)/gi, "");
    const link = /(?<![\w-])(href|to|hash|xlinkHref)["']?\s*[=:]\s*\{?\s*["'`]$/.test(source.slice(Math.max(0, at - 40), at)) && /^#[\w-]*$/.test(value);
    for (const of of link ? [] : [textHex, colourFunction]) {
      const m = plain.match(of);
      if (m) literal(file, line + lineAt(plain, m.index) - 1, "colour", m[0]);
    }
    value.split("\n").forEach((part, n) => {
      classes(file, line + n, part);
      // A string that holds quotes (markup in a template, or code read as one after a lone backtick in JSX text):
      // what each pair holds is read for classes too.
      for (const inner of part.matchAll(/"([^"]*)"|'([^']*)'/g)) classes(file, line + n, inner[1] ?? inner[2]);
    });
    if (cssInText.test(value)) css(file, value, line);
  }
  styles(file, code, first);
  return code;
}

// markup reads a page or an SVG: its style and script elements, and its attributes.
function markup(file, source) {
  const text = source.replace(/<!--[\s\S]*?-->/g, blank);
  const rest = text.replace(/(<(style|script)\b(?:"[^"]*"|'[^']*'|[^'">])*>)([\s\S]*?)(<\/\2\s*>)/gi, (_, open, element, body, close, at) => {
    const first = lineAt(text, at + open.length);
    if (element.toLowerCase() === "style") css(file, body, first);
    else script(file, body, first);
    return open + blank(body) + close;
  });
  for (const tag of rest.matchAll(/<[a-zA-Z](?:"[^"]*"|'[^']*'|[^'">])*>/g)) {
    for (const a of tag[0].matchAll(/([^\s"'<>/=]+)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))/g)) {
      const name = a[1].toLowerCase();
      const value = a[2] ?? a[3] ?? a[4];
      const line = lineAt(rest, tag.index + a.index);
      if (name === "style") css(file, value, line);
      else if (name === "class") classes(file, line, value);
      else if (/^(color|fill|stroke|stop-color|flood-color|lighting-color|bgcolor)$/.test(name)) declaration(file, line, name === "bgcolor" ? "background-color" : name, value);
      else if (/^(font-family|font-size|face)$/.test(name)) declaration(file, line, name, value);
      else if (!/^(href|xlink:href|src|id|for|name|aria-.*|data-.*)$/.test(name)) {
        const m = value.replace(/url\([^)]*\)/gi, "").match(textHex) ?? value.match(colourFunction);
        if (m) literal(file, line, "colour", m[0]);
      }
    }
  }
  return text;
}

const styleFiles = [".css", ".scss", ".sass", ".less", ".pcss"];
const scriptFiles = [".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".mts", ".cts"];
const markupFiles = [".html", ".htm", ".svg"];

// read judges one file of the source and returns the paths it imports.
function read(rel) {
  const ext = path.extname(rel).toLowerCase();
  const source = () => fs.readFileSync(path.join(leaf, rel), "utf8");
  const imports = (text, ...patterns) => patterns.flatMap((p) => [...text.matchAll(p)].map((m) => m[1]));
  if (styleFiles.includes(ext)) {
    const text = css(rel, source(), 1, ext !== ".css" && ext !== ".pcss");
    return imports(text, /@(?:import|plugin|config|reference|use|forward)\s+(?:url\(\s*)?["']?([^"')\s;]+)/g, /url\(\s*["']?([^"')\s]+)/g);
  }
  if (scriptFiles.includes(ext) || ext === ".json") {
    const code = script(rel, source());
    return ext === ".json" ? [] : imports(code, /(?:\bfrom\s*|\bimport\s*\(?\s*|\brequire\s*\(\s*|\bnew\s+URL\s*\(\s*)["'`]([^"'`\n]+)["'`]/g);
  }
  if (markupFiles.includes(ext)) {
    const text = markup(rel, source());
    // A page's icon is an asset, not source: only what it runs and the sheets it links are followed.
    return ext === ".svg" ? [] : imports(text, /\b(?:src|href)\s*=\s*["']([^"']+)["']/g).filter((s) => [...styleFiles, ...scriptFiles].includes(path.extname(s.split(/[?#]/)[0]).toLowerCase()));
  }
  return [];
}

// resolve is the file of the leaf that spec, written in from, names; nothing for a package, the design input (the
// theme's own source) or what is not there.
function resolve(from, spec) {
  const clean = spec.split(/[?#]/)[0];
  if (!clean || /^[a-z][a-z0-9+.-]*:|^\/\//i.test(clean)) return;
  let bases;
  if (clean.startsWith("@/")) bases = [path.posix.join("src", clean.slice(2))];
  else if (clean.startsWith("/")) bases = [clean.slice(1), path.posix.join("public", clean)];
  else if (clean.startsWith(".") || styleFiles.includes(path.posix.extname(from))) bases = [path.posix.join(path.posix.dirname(from), clean)];
  else return;
  for (const base of bases) {
    const stem = base.replace(/\.[mc]?jsx?$/, "");
    const tries = [base, ...[...scriptFiles, ".json", ".css"].flatMap((e) => [base + e, stem + e, path.posix.join(base, "index" + e)])];
    for (const rel of tries) {
      if (/^(\.\.|design|node_modules)(\/|$)/.test(rel)) continue;
      const s = stat(rel);
      if (s?.isFile() || s?.isSymbolicLink()) return rel;
    }
  }
}

function tokenUse() {
  // The theme the build makes from the design input holds the design's own values. With no generator in the leaf
  // nothing makes it again, so what stands there is source.
  const generated = stat("theme.mjs")?.isFile() ? "src/theme.css" : "";
  const queue = [];
  const walk = (dir, wanted) => {
    for (const entry of fs.readdirSync(path.join(leaf, dir), { withFileTypes: true })) {
      const rel = `${dir}/${entry.name}`;
      if (entry.isDirectory()) walk(rel, wanted);
      else if (entry.isSymbolicLink() || (wanted(rel) && rel !== generated)) queue.push(rel);
    }
  };
  for (const [dir, wanted] of [
    ["src", () => true],
    ["public", (rel) => [...styleFiles, ...scriptFiles, ".html", ".htm"].includes(path.extname(rel).toLowerCase())],
  ]) {
    const s = stat(dir);
    if (s?.isDirectory()) walk(dir, wanted);
    else if (s) queue.push(dir);
  }
  if (stat("index.html")) queue.push("index.html");
  const seen = new Set([generated]);
  while (queue.length) {
    const rel = queue.shift();
    if (seen.has(rel)) continue;
    seen.add(rel);
    // A link, of the file or of a folder above it, could lead anywhere: the source holds none.
    if (fs.realpathSync.native(path.dirname(path.join(leaf, rel))) !== path.join(fs.realpathSync.native(leaf), path.dirname(rel)) || stat(rel).isSymbolicLink()) {
      add(rel, 1, "token-use/link", "a symbolic link in the product's source cannot be checked: put the file itself there");
      continue;
    }
    for (const spec of read(rel)) {
      const next = resolve(rel, spec);
      if (next) queue.push(next);
    }
  }
  judgeReferences();
}

const [flag, report] = process.argv.slice(2);
designCopy();
tokenUse();
const findings = [...found.values()].sort((a, b) => a.file.localeCompare(b.file, "en") || a.line - b.line || a.rule.localeCompare(b.rule, "en"));
for (const f of findings) console.log(`${f.file}:${f.line}: ${f.rule}: ${f.message}`);
if (flag === "--json") {
  const files = Map.groupBy(findings, (f) => f.file);
  const doc = [...files].map(([file, list]) => ({
    filePath: path.join(leaf, file),
    messages: list.map((f) => ({ ruleId: f.rule, severity: 2, message: f.message, line: f.line, column: 1 })),
  }));
  fs.writeFileSync(report, JSON.stringify(doc));
}
if (findings.length) {
  console.log(`design copy and token use: ${findings.length} finding(s)`);
  process.exitCode = 1;
} else console.log("design copy and token use: ok");
