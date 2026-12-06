// check.mjs holds a web leaf to the screen model (spec §9.4, §9.5), run in the leaf's top folder:
//   node check.mjs [--json FILE]    the findings on stdout, one a line as "file:line: screen-model/<rule>: message",
//                                   and in FILE as an ESLint JSON report; exit 1 with any
// Every script of src/ is in one zone by its path, and a zone imports only what the import table below gives it:
//   zone        a script of src/ is none, or one of the zones of zoneOf
//   import      an import of the product that the table refuses
//   package     an import of a package that the zone may not have
//   types-only  a screen type holds something that is not a type
//   draw        a hook or data/ can draw: it is not .ts, or it imports react-dom or createElement
//   unresolved  an import that cannot be followed to a file or a package, so it cannot be judged
//   parse       a script that does not parse
// and has no way around it:
//   global       a screen type, a view, a component, lib or wiring reaches the network: fetch and its like, bare or
//                as a member of a global object, or a computed member of window, globalThis or self
//   api-address  one of those holds a string that starts with /api
//   eval         eval
//   require      require
//   glob         import.meta.glob, but for lib's with patterns under design/
//   link         a symbolic link anywhere in the leaf outside src/ (in src/ it is a zone's), packages aside
//   script       a script in public/, or one of index.html other than /src/main.tsx
// An import() whose address is not a literal is unresolved, and one that leaves src/ is refused by the table.
// The leaf is untrusted: nothing of it is run or imported. It is read as TypeScript's parser reads it, so a comment
// is never code and silences nothing. The zones, the alias @/ (src/) and the lists are here: no tsconfig, lint
// config or other setting of the leaf is read. Of a package.json only the name is read, to refuse an import of the
// leaf by its own name. Tests (*.test.ts(x), src/test-setup.ts, src/test/) are not read.
//
// Its one package is TypeScript, found as Node finds any package from this file's folder: beside it in the work
// image, in the leaf's own packages where a product holds a copy of this file.
import console from "node:console";
import fs from "node:fs";
import path from "node:path";
import process from "node:process";
import ts from "typescript";

const leaf = process.cwd();
const found = new Map(); // "file\0line\0rule" -> finding

function add(file, line, rule, message) {
  const key = `${file}\0${line}\0${rule}`;
  if (!found.has(key)) found.set(key, { file, line, rule: `screen-model/${rule}`, message });
}

// stat is what stands at a path of the leaf, or nothing: an address may take a file for a folder, or be too long.
function stat(rel) {
  try {
    return fs.lstatSync(path.join(leaf, rel), { throwIfNoEntry: false });
  } catch (error) {
    if (error.code === "ENOTDIR" || error.code === "ENAMETOOLONG") return;
    throw error;
  }
}
const isFile = (rel) => stat(rel)?.isFile() === true;

// ---- zones ----

const scriptName = /\.(?:[cm]?[jt]s|[jt]sx)$/i;
const assetName = /\.(?:css|svg|png|jpe?g|gif|webp|avif|ico|bmp|woff2?|ttf|otf|eot|mp3|mp4|webm|ogg|wav)$/i;

// zoneOf is the zone of a script under src/, by its path alone, or nothing when it fits none.
function zoneOf(rel) {
  const inner = rel.slice("src/".length);
  if (/\.test\.tsx?$/.test(inner) || inner === "test-setup.ts" || inner.startsWith("test/")) return { kind: "test" };
  if (!/\.tsx?$/.test(inner) || /(^|\/)node_modules\//.test(inner)) return;
  if (inner === "api/schema.d.ts") return { kind: "schema" };
  const screen = inner.match(/^screens\/([^/]+)\/([^/]+)$/);
  if (screen) {
    const [, name, file] = screen;
    if (file === "screen.ts") return { kind: "screen type", screen: name };
    // A hook in a .tsx file is still a hook: it is held to a hook's imports, and its name is a finding of its own.
    if (/^(?:.+\.)?hook\.tsx?$/.test(file)) return { kind: "hook", screen: name };
    if (/^(?:.+\.)?view\.tsx$/.test(file)) return { kind: "view", screen: name };
    return;
  }
  if (inner === "lib/api.ts") return { kind: "API client" };
  if (inner.startsWith("lib/")) return { kind: "lib" };
  if (inner.startsWith("components/")) return { kind: "component" };
  if (inner.startsWith("data/")) return { kind: "data" };
  if (inner === "main.tsx" || inner === "router.tsx" || inner.startsWith("routes/")) return { kind: "wiring" };
}

// targetOf is what a file of the leaf is to the one that imports it.
function targetOf(rel) {
  if (!rel.startsWith("src/")) return { kind: "outside" };
  if (rel.startsWith("src/test/")) return { kind: "test" };
  if (scriptName.test(rel)) return zoneOf(rel) ?? { kind: "no zone" };
  if (assetName.test(rel)) return { kind: "asset", screen: rel.match(/^src\/screens\/([^/]+)\//)?.[1] };
  return { kind: "other" };
}

// ---- the import table ----

const screenParts = ["screen type", "hook", "view"];

// What each zone may import from the product. A screen's parts are its own, but for wiring, which joins any.
const table = {
  "screen type": ["lib"],
  hook: ["screen type", "hook", "lib", "data", "API client", "schema"],
  view: ["screen type", "view", "component", "lib", "asset"],
  component: ["component", "lib", "asset"],
  lib: ["lib", "asset"],
  "API client": ["schema", "lib"],
  schema: [],
  data: ["data", "API client", "schema", "lib"],
  wiring: ["wiring", ...screenParts, "component", "lib", "data", "asset"],
};

function allows(from, to) {
  if (!table[from.kind].includes(to.kind)) return false;
  // A screen's files, its assets among them, are for that screen and for wiring.
  return to.screen === undefined || from.kind === "wiring" || from.screen === to.screen;
}

const described = (zone) => {
  if (zone.screen !== undefined) return `the ${zone.kind} of the screen "${zone.screen}"`;
  return { outside: "a file outside src/", "no zone": "a script that fits no zone", other: "a file that is no script and no asset", asset: "an asset" }[zone.kind] ?? `${zone.kind}`;
};

// The packages a view, a component and lib may import: an allow list, so a package it does not name is refused.
const presentation = new Set(["react", "react-dom", "class-variance-authority", "clsx", "tailwind-merge"]);
const router = "@tanstack/react-router";
const linkTypes = new Set(["LinkProps", "LinkOptions", "LinkComponent", "LinkComponentProps", "ActiveLinkOptions"]);
const query = "@tanstack/react-query";

// judgePackage says what is wrong with an import of a package by a script of a zone.
function judgePackage(file, zone, ref, name) {
  const refuse = (message, node = ref.node) => ref.report(node, "package", message);
  switch (zone.kind) {
    case "screen type":
    case "schema":
      return refuse(`${described(zone)} imports no package, and this imports "${ref.spec}"`);
    case "view":
    case "component":
    case "lib": {
      if (name === router) {
        const only = `from ${router}, ${described(zone)} may import only Link and Link's types, by name`;
        if (ref.clean !== router || !ref.names?.length) return refuse(`${only}, and this imports "${ref.spec}" otherwise`);
        for (const n of ref.names) if (n.name !== "Link" && !(n.type && linkTypes.has(n.name))) refuse(`${only}, not "${n.name}"`, n.node);
        return;
      }
      if (presentation.has(name) || name.startsWith("@radix-ui/")) return;
      return refuse(`${described(zone)} may import only the packages of the presentation list, and "${name}" is not on it`);
    }
    case "wiring":
      if (name === query && file !== "src/main.tsx") return refuse(`of the wiring, only src/main.tsx may import ${query}`);
  }
}

// judgeDraw keeps a hook and data/ from drawing: no react-dom and no createElement, from React or from anywhere.
function judgeDraw(zone, ref, name) {
  const refuse = (what, node = ref.node) => ref.report(node, "draw", `${described(zone)} draws nothing, and this imports ${what}`);
  if (name === "react-dom") return refuse(`"${ref.spec}"`);
  for (const n of ref.names ?? []) if (n.name === "createElement") refuse("createElement", n.node);
  if (name !== "react") return;
  if (/^react\/jsx(-dev)?-runtime$/.test(ref.clean)) return refuse(`"${ref.spec}"`);
  if (ref.names === null || ref.names.some((n) => n.name === "default")) refuse("all of React, createElement with it: import what it uses by name");
}

// ---- following an import ----

// ownNames are the names under which a script may import its own leaf: those of the package.json beside it and above
// it. With "exports" there, such an import reaches any file, whatever the table says. A name only adds findings.
function ownNames(from) {
  const names = [];
  for (let dir = path.posix.dirname(from); ; dir = path.posix.dirname(dir)) {
    const manifest = path.posix.join(dir, "package.json");
    if (isFile(manifest)) {
      try {
        names.push(JSON.parse(fs.readFileSync(path.join(leaf, manifest), "utf8").replace(/^\uFEFF/, "")).name);
      } catch (error) {
        if (!(error instanceof SyntaxError || error instanceof TypeError)) throw error; // nothing resolves by it either
      }
    }
    if (dir === ".") return names;
  }
}

const extensions = [".mjs", ".js", ".mts", ".ts", ".jsx", ".tsx", ".json", ".cjs", ".cts", ".d.ts"];

// filesAt are the files that a path of the leaf may stand for, as the bundler and the type check look for them: the
// two do not pick alike, so every one of them is judged.
function filesAt(base) {
  if (isFile(base)) return [base];
  const js = base.match(/^(.*)\.(?:[cm]?js|jsx)$/);
  const tries = [...extensions.map((e) => base + e), ...(js ? [".ts", ".tsx", ".mts", ".cts", ".d.ts"].map((e) => js[1] + e) : [])];
  const files = [...new Set(tries.filter(isFile))];
  if (files.length || !stat(base)?.isDirectory() || stat(path.posix.join(base, "package.json"))) return files;
  return extensions.map((e) => path.posix.join(base, "index" + e)).filter(isFile);
}

// follow is what the address of an import in the file from stands for: a package, files of the leaf, or nothing that
// can be judged, with why. relative is true for new URL, whose bare address is a file beside it.
function follow(from, spec, relative) {
  const clean = spec.split(/[?#]/)[0];
  if (!clean || /^[a-z][a-z0-9+.-]*:|^\/\//i.test(spec)) return { why: "it is no file and no package of the leaf" };
  let base;
  if (clean === "@" || clean.startsWith("@/")) base = path.posix.join("src", clean.slice(2));
  else if (clean.startsWith("/")) base = path.posix.join(".", clean.slice(1));
  else if (relative || /^\.\.?(\/|$)/.test(clean)) base = path.posix.join(path.posix.dirname(from), clean);
  else {
    const parts = clean.split("/");
    if (parts.some((p) => p === "" || p === "." || p === ".." || p.includes("\\"))) return { why: "it is no name of a package" };
    // The type check would read it from the leaf's top (baseUrl), where the bundler looks for a package.
    if (parts[0] === "src" || (parts[0] !== "node_modules" && stat(parts[0])?.isDirectory())) return { why: "it reads as a path from the leaf's top: write it relative, or with @/" };
    const name = parts.slice(0, clean.startsWith("@") ? 2 : 1).join("/");
    if (ownNames(from).includes(name)) return { why: "it names the leaf itself as a package: write it relative, or with @/" };
    return { name, clean };
  }
  base = base.replace(/(?<=.)\/+$/, ""); // a slash at the end hides no file
  // What is outside the leaf is not looked at.
  if (/^\.\.(\/|$)/.test(base)) return { files: [base] };
  const files = filesAt(base);
  return files.length ? { files } : { why: "there is no file at that address that can be judged" };
}

// ---- reading a script ----

const literal = (node) => (node && ts.isStringLiteralLike(node) ? node.text : null);

// mentionsModuleUrl says whether an expression holds import.meta.url, the address of the script it is in.
function mentionsModuleUrl(node) {
  const name = ts.isPropertyAccessExpression(node) ? node.name.text : ts.isElementAccessExpression(node) ? literal(node.argumentExpression) : null;
  if (name === "url" && ts.isMetaProperty(node.expression) && node.expression.keywordToken === ts.SyntaxKind.ImportKeyword) return true;
  return ts.forEachChild(node, mentionsModuleUrl) === true;
}

// isImportCallee says whether a call is an import(), import.defer() and its like among them.
const isImportCallee = (e) => e.kind === ts.SyntaxKind.ImportKeyword || (ts.isMetaProperty(e) && e.keywordToken === ts.SyntaxKind.ImportKeyword && e.name.text !== "meta");

// elements are the names a list of an import or an export takes from the other module.
const elements = (list, typeOnly) => list.map((e) => ({ name: (e.propertyName ?? e.name).text, type: typeOnly || e.isTypeOnly, node: e }));
const allTypes = (names) => names !== null && names.length > 0 && names.every((n) => n.type);

// referenceOf is the import that a node writes, in any of its forms: the address (null when it is not a literal), the
// names it takes (null for the whole module) and whether it takes only types. Nothing for any other node.
function referenceOf(node) {
  if (ts.isImportDeclaration(node)) {
    const clause = node.importClause;
    const typeOnly = clause?.isTypeOnly === true;
    let names = null;
    if (clause && !(clause.namedBindings && ts.isNamespaceImport(clause.namedBindings))) {
      names = clause.name ? [{ name: "default", type: typeOnly, node: clause.name }] : [];
      if (clause.namedBindings) names.push(...elements(clause.namedBindings.elements, typeOnly));
    }
    return { at: node.moduleSpecifier, spec: literal(node.moduleSpecifier), names, type: typeOnly || allTypes(names) };
  }
  if (ts.isExportDeclaration(node) && node.moduleSpecifier) {
    const names = node.exportClause && ts.isNamedExports(node.exportClause) ? elements(node.exportClause.elements, node.isTypeOnly) : null;
    return { at: node.moduleSpecifier, spec: literal(node.moduleSpecifier), names, type: node.isTypeOnly || allTypes(names) };
  }
  if (ts.isImportEqualsDeclaration(node) && ts.isExternalModuleReference(node.moduleReference)) {
    const at = node.moduleReference.expression;
    return { at, spec: literal(at), names: null, type: node.isTypeOnly };
  }
  if (ts.isImportTypeNode(node)) {
    const at = ts.isLiteralTypeNode(node.argument) ? node.argument.literal : node.argument;
    let first = node.qualifier;
    while (first && ts.isQualifiedName(first)) first = first.left;
    return { at, spec: literal(at), names: first ? [{ name: first.text, type: true, node: first }] : null, type: true };
  }
  if (ts.isModuleDeclaration(node) && ts.isStringLiteral(node.name)) return { at: node.name, spec: node.name.text, names: null, type: true };
  if (ts.isCallExpression(node) && isImportCallee(node.expression)) {
    const at = node.arguments[0];
    return { at, spec: literal(at), names: null, type: false };
  }
  // new URL(address, import.meta.url) is how the bundler takes a file in without the word import.
  if (ts.isNewExpression(node) && node.arguments?.length > 1 && mentionsModuleUrl(node.arguments[1])) {
    const callee = ts.isPropertyAccessExpression(node.expression) ? node.expression.name : node.expression;
    if (ts.isIdentifier(callee) && callee.text === "URL") return { at: node.arguments[0], spec: literal(node.arguments[0]), names: null, type: false, relative: true };
  }
}

// isType says whether a statement of a screen type declares or passes on types and nothing else.
function isType(statement) {
  if (ts.isInterfaceDeclaration(statement) || ts.isTypeAliasDeclaration(statement) || ts.isEmptyStatement(statement)) return true;
  if (ts.isImportDeclaration(statement) || (ts.isImportEqualsDeclaration(statement) && ts.isExternalModuleReference(statement.moduleReference))) return referenceOf(statement).type;
  if (!ts.isExportDeclaration(statement)) return false;
  if (statement.moduleSpecifier) return referenceOf(statement).type;
  const list = statement.exportClause.elements;
  return statement.isTypeOnly || list.every((e) => e.isTypeOnly); // export {} among them
}

// ---- globals and ways out ----

const network = new Set(["fetch", "XMLHttpRequest", "WebSocket", "EventSource", "sendBeacon"]);
const offline = new Set(["screen type", "view", "component", "lib", "wiring"]); // the zones that may not reach it
const globalObjects = new Set(["window", "globalThis", "self", "navigator"]);

// unwrap is the expression under what changes nothing of its value.
function unwrap(e) {
  for (;;) {
    if (ts.isParenthesizedExpression(e) || ts.isAsExpression(e) || ts.isSatisfiesExpression(e) || ts.isNonNullExpression(e) || ts.isTypeAssertionExpression(e)) e = e.expression;
    else if (ts.isBinaryExpression(e) && e.operatorToken.kind === ts.SyntaxKind.CommaToken) e = e.right;
    else return e;
  }
}

const isAccess = (node) => ts.isPropertyAccessExpression(node) || ts.isElementAccessExpression(node);

// memberName is the member that an access names, or null when it is computed.
function memberName(node) {
  if (ts.isPropertyAccessExpression(node)) return node.name.text;
  const at = unwrap(node.argumentExpression);
  return literal(at) ?? (ts.isNumericLiteral(at) ? at.text : null);
}

// globalName is the global object that an expression is, by itself or through others (window.self), or nothing.
function globalName(expression) {
  const e = unwrap(expression);
  const name = ts.isIdentifier(e) ? e.text : isAccess(e) && globalName(e.expression) ? memberName(e) : null;
  return globalObjects.has(name) ? name : undefined;
}

// isUse says whether an identifier is used as a value: it is not the name that a declaration or a member gives.
function isUse(node) {
  const parent = node.parent;
  if (ts.isShorthandPropertyAssignment(parent)) return true;
  if (ts.isExportSpecifier(parent)) return !parent.parent.parent.moduleSpecifier && (parent.propertyName ?? parent.name) === node;
  return parent.name !== node && parent.propertyName !== node;
}

// isTypePosition says whether a node is a type, which is never run. What a class extends is run.
function isTypePosition(node) {
  if (!ts.isExpressionWithTypeArguments(node)) return ts.isTypeNode(node);
  const clause = node.parent;
  return ts.isHeritageClause(clause) && !(clause.token === ts.SyntaxKind.ExtendsKeyword && ts.isClassLike(clause.parent));
}

// takenFrom are the members that a destructuring takes from a global object: [name or null when computed or the
// rest, node, the pattern the member is taken apart with].
function takenFrom(node) {
  if ((ts.isVariableDeclaration(node) || ts.isParameter(node)) && ts.isObjectBindingPattern(node.name) && node.initializer) {
    const from = globalName(node.initializer);
    return from && { from, pattern: node.name };
  }
  if (ts.isBinaryExpression(node) && node.operatorToken.kind === ts.SyntaxKind.EqualsToken && ts.isObjectLiteralExpression(node.left)) {
    const from = globalName(node.right);
    return from && { from, pattern: node.left };
  }
}

const keyName = (key) => (ts.isIdentifier(key) ? key.text : literal(ts.isComputedPropertyName(key) ? key.expression : key));

function judgePattern(from, pattern, judgeMember) {
  for (const element of pattern.elements ?? pattern.properties) {
    const rest = element.dotDotDotToken !== undefined || ts.isSpreadAssignment(element);
    const name = rest ? null : keyName(element.propertyName ?? element.name);
    judgeMember(from, name, element);
    const inner = ts.isBindingElement(element) ? element.name : element.initializer;
    if (globalObjects.has(name) && inner && (ts.isObjectBindingPattern(inner) || ts.isObjectLiteralExpression(inner))) judgePattern(name, inner, judgeMember);
  }
}

// underDesign says whether a pattern of import.meta.glob in the file from stays under the leaf's design/: written
// relative or from the leaf's top, and with nothing after its start that could walk up again.
function underDesign(from, pattern) {
  const bare = pattern.replace(/^!/, "");
  const start = bare.match(/^(?:\/|(?:\.\.?\/)+)/)?.[0];
  if (!start || /[\\{[(]/.test(bare) || bare.slice(start.length).includes("..")) return false;
  const full = start === "/" ? bare.slice(1) : path.posix.join(path.posix.dirname(from), bare);
  return full.startsWith("design/");
}

// readsDesign says whether a call of import.meta.glob reads under design/ and nothing else. An option base would
// move its patterns, so the options are written out and have none.
function readsDesign(from, call) {
  const [first, options, ...more] = call.arguments;
  if (!first || more.length) return false;
  const patterns = ts.isArrayLiteralExpression(first) ? [...first.elements] : [first];
  if (!patterns.length || !patterns.every((p) => literal(p) !== null && underDesign(from, literal(p)))) return false;
  if (!options) return true;
  return ts.isObjectLiteralExpression(options) && options.properties.every((p) => ts.isPropertyAssignment(p) && !ts.isComputedPropertyName(p.name) && p.name.text !== "base");
}

// judgeOut reports what a node of a script reaches past the table: the network, eval, require and import.meta.glob.
function judgeOut(file, zone, node, inType, report) {
  const refuseNetwork = (what, at) => offline.has(zone.kind) && report(at, "global", `${described(zone)} does not reach the network, and this uses ${what}`);
  const judgeName = (name, at) => {
    if (network.has(name)) refuseNetwork(name, at);
    if (name === "eval" || name === "require") report(at, name, `${name} is no way for a script of the product to run or load code`);
  };
  const judgeMember = (from, name, at) => {
    if (name !== null) judgeName(name, at);
    else if (from !== "navigator") refuseNetwork(`a computed member of ${from}`, at);
  };
  if (offline.has(zone.kind) && (ts.isStringLiteralLike(node) || ts.isTemplateHead(node)) && node.text.startsWith("/api"))
    report(node, "api-address", `${described(zone)} holds no address of the API: "${node.text}"`);
  if (isAccess(node)) {
    const object = unwrap(node.expression);
    if (ts.isMetaProperty(object) && object.keywordToken === ts.SyntaxKind.ImportKeyword) {
      const name = memberName(node);
      const allowed = zone.kind === "lib" && ts.isPropertyAccessExpression(node) && name === "glob" && ts.isCallExpression(node.parent) && node.parent.expression === node && readsDesign(file, node.parent);
      if ((name === null || name.startsWith("glob")) && !allowed) report(node, "glob", "only lib may use import.meta.glob, called with literal patterns under design/ and no option base");
    }
  }
  if (inType) return;
  if (ts.isIdentifier(node) && isUse(node)) judgeName(node.text, node);
  if (isAccess(node)) {
    const from = globalName(node.expression);
    if (from) judgeMember(from, memberName(node), node);
  }
  const taken = takenFrom(node);
  if (taken) judgePattern(taken.from, taken.pattern, judgeMember);
}

function read(file, zone) {
  const text = fs.readFileSync(path.join(leaf, file), "utf8");
  const source = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true, file.endsWith(".tsx") ? ts.ScriptKind.TSX : ts.ScriptKind.TS);
  const lineAt = (at) => source.getLineAndCharacterOfPosition(at).line + 1;
  const report = (node, rule, message) => add(file, lineAt(node.getStart(source)), rule, message);
  // The parser goes on past an error and may lose what follows; a script it cannot read is not judged as if it could.
  if (!Array.isArray(source.parseDiagnostics)) throw new Error("this TypeScript does not say whether a script parsed");
  const [error] = source.parseDiagnostics;
  if (error) return add(file, lineAt(error.start), "parse", `the script does not parse: ${ts.flattenDiagnosticMessageText(error.messageText, " ")}`);
  const typesOnly = (node) => report(node, "types-only", "a screen type holds only type declarations and type imports and exports");
  if (zone.kind === "screen type") for (const statement of source.statements) if (!isType(statement)) typesOnly(statement);
  const visit = (node, inType) => {
    const ref = referenceOf(node);
    if (ref) judge({ ...ref, node: ref.at ?? node, report });
    const typed = inType || isTypePosition(node);
    judgeOut(file, zone, node, typed, report);
    ts.forEachChild(node, (child) => visit(child, typed));
  };
  const judge = (ref) => {
    if (zone.kind === "screen type" && !ref.type) typesOnly(ref.node);
    if (ref.spec === null) return report(ref.node, "unresolved", "the address of this import is not a literal, so it cannot be judged");
    const to = follow(file, ref.spec, ref.relative);
    if (to.why) return report(ref.node, "unresolved", `"${ref.spec}" cannot be judged: ${to.why}`);
    ref.clean = to.clean;
    if (zone.kind === "hook" || zone.kind === "data") judgeDraw(zone, ref, to.name);
    if (to.name !== undefined) return judgePackage(file, zone, ref, to.name);
    for (const rel of to.files) {
      const target = targetOf(rel);
      if (!allows(zone, target)) report(ref.node, "import", `${described(zone)} may not import ${described(target)} ("${ref.spec}")`);
    }
  };
  visit(source, false);
}

// ---- the source ----

function walk(dir) {
  for (const entry of fs.readdirSync(path.join(leaf, dir), { withFileTypes: true })) {
    const rel = `${dir}/${entry.name}`;
    if (entry.isDirectory()) walk(rel);
    else if (entry.isSymbolicLink()) add(rel, 1, "zone", "a symbolic link fits no zone: put the file itself there");
    else if (scriptName.test(entry.name)) {
      const zone = zoneOf(rel);
      if (!zone) {
        add(rel, 1, "zone", "this script fits no zone: see the folders of screen-model.md (screens/<screen>/, routes/, components/, data/, lib/)");
        continue;
      }
      if (zone.kind === "test") continue;
      if ((zone.kind === "hook" || zone.kind === "data") && !rel.endsWith(".ts")) add(rel, 1, "draw", `${described(zone)} draws nothing: its file is .ts`);
      read(rel, zone);
    }
  }
}

// ---- the page and public/ ----

const markupName = /\.(?:html?|xhtml|xht|svg|xml)$/i;
const rawText = new Set(["style", "title", "textarea", "xmp", "iframe", "noembed", "noframes", "noscript"]);
// A page's white space is these five characters, fewer than \s.
const tagStart = /<([a-z][^\t\n\f\r />]*)|<\/([a-z][^\t\n\f\r />]*)/iy;
const attributeStart = /[\t\n\f\r /]*(?:(>)|([^\t\n\f\r />][^\t\n\f\r />=]*)(?:[\t\n\f\r ]*=[\t\n\f\r ]*(?:"([^"]*)"|'([^']*)'|([^\t\n\f\r >"'][^\t\n\f\r >]*)))?)/y;
// endOf finds the end tag of an element whose content is not markup.
const endOf = (name) => new RegExp(`</${name}(?=[\\t\\n\\f\\r />])`, "gi");

// address is an attribute's value as far as it can hide javascript: in it.
const address = (value) =>
  value
    .replace(/&#(?:x([0-9a-f]+)|(\d+));?/gi, (_, hex, dec) => String.fromCodePoint(Math.min(parseInt(hex ?? dec, hex ? 16 : 10), 0x10ffff)))
    .replace(/&colon;/g, ":")
    .replace(/&(?:Tab|NewLine);/g, "")
    // eslint-disable-next-line no-control-regex
    .replace(/[\x00-\x20]/g, "")
    .toLowerCase();

// tagAt reads the tag that starts at a place of a page, or nothing.
function tagAt(text, at) {
  tagStart.lastIndex = at;
  const start = tagStart.exec(text);
  if (!start) return;
  const attributes = [];
  let end = tagStart.lastIndex;
  for (attributeStart.lastIndex = end; ; ) {
    const found = attributeStart.exec(text);
    if (!found) return { name: (start[1] ?? start[2]).toLowerCase(), closes: !start[1], attributes, end: text.length };
    end = attributeStart.lastIndex;
    if (found[1]) return { name: (start[1] ?? start[2]).toLowerCase(), closes: !start[1], attributes, end };
    attributes.push({ name: found[2].toLowerCase(), value: found[3] ?? found[4] ?? found[5] ?? "" });
  }
}

// judgeMarkup reports the scripts of a page, all but the one at the address main. A comment is passed over only
// where it surely is one: past inline svg or math a browser reads comments and raw text otherwise, so from there on
// every tag is judged wherever it stands.
function judgeMarkup(file, main) {
  const text = fs.readFileSync(path.join(leaf, file), "utf8");
  const xml = !/\.html?$/i.test(file);
  const refuse = (at, message) => add(file, text.slice(0, at).split("\n").length, "script", message);
  if (text.includes("\0")) return refuse(0, "this page is not text that can be read for scripts");
  // after is the place past the first match from a place on, or the end of the page.
  const after = (pattern, from) => {
    pattern.lastIndex = from;
    return pattern.exec(text) ? pattern.lastIndex : text.length;
  };
  let sure = true;
  for (let at = text.indexOf("<"), next; at >= 0; at = text.indexOf("<", next)) {
    next = at + 1;
    const tag = tagAt(text, at);
    if (!tag) {
      if (!sure) continue;
      if (text.startsWith("<!--", at)) next = !xml && /^-?>/.test(text.slice(at + 4, at + 6)) ? at + 5 : after(xml ? /-->/g : /--!?>/g, at + 4);
      else if (xml && text.startsWith("<![CDATA[", at)) next = after(/\]\]>/g, at);
      else if (!xml && /^<(?:[!?]|\/)/.test(text.slice(at, at + 2))) next = after(/>/g, at);
      continue;
    }
    if (sure) next = tag.end;
    if (tag.closes) continue;
    for (const { name, value } of tag.attributes) {
      if (name.startsWith("on") || name === "srcdoc" || address(value).startsWith("javascript:")) refuse(at, `the attribute ${name} of <${tag.name}> holds a script`);
    }
    if (tag.name.replace(/^.*:/, "") === "script") {
      const close = endOf(tag.name);
      close.lastIndex = tag.end;
      const end = close.exec(text)?.index ?? text.length;
      const src = tag.attributes.find((a) => a.name === "src")?.value;
      if (main === undefined || src !== main || text.slice(tag.end, end).trim() !== "")
        refuse(at, main === undefined ? "public/ holds no script: it would be served as it is, unchecked" : `the only script of the page is ${main}, with nothing in it`);
      if (sure) next = end;
    } else if (!xml && sure) {
      if (tag.name === "svg" || tag.name === "math") sure = false;
      else if (tag.name === "plaintext") return;
      else if (rawText.has(tag.name)) {
        const close = endOf(tag.name);
        close.lastIndex = tag.end;
        next = close.exec(text)?.index ?? text.length;
      }
    }
  }
}

// outside walks the leaf but for src/, which walk reads, and its installed packages: no link anywhere, and no script
// in public/.
function outside(dir) {
  for (const entry of fs.readdirSync(path.join(leaf, dir), { withFileTypes: true })) {
    const rel = path.posix.join(dir, entry.name);
    const served = rel === "public" || rel.startsWith("public/");
    if (entry.name === ".git" || (entry.name === "node_modules" && !served) || (rel === "src" && !entry.isSymbolicLink())) continue;
    if (entry.isSymbolicLink()) add(rel, 1, "link", "a symbolic link leads where the check does not look: put the file itself there");
    else if (entry.isDirectory()) outside(rel);
    else if (served && scriptName.test(entry.name)) add(rel, 1, "script", "public/ holds no script: it would be served as it is, unchecked");
    else if (served && markupName.test(entry.name)) judgeMarkup(rel);
    else if (rel === "index.html") judgeMarkup(rel, "/src/main.tsx");
  }
}

const [flag, report] = process.argv.slice(2);

outside(".");
if (stat("src")?.isDirectory()) walk("src");
else add("src", 1, "zone", "there is no folder src/ to check");

const findings = [...found.values()].sort((a, b) => a.file.localeCompare(b.file, "en") || a.line - b.line || a.rule.localeCompare(b.rule, "en"));
for (const f of findings) console.log(`${f.file}:${f.line}: ${f.rule}: ${f.message}`);
if (flag === "--json") {
  const doc = [...Map.groupBy(findings, (f) => f.file)].map(([file, list]) => ({
    filePath: path.join(leaf, file),
    messages: list.map((f) => ({ ruleId: f.rule, severity: 2, message: f.message, line: f.line, column: 1 })),
  }));
  fs.writeFileSync(report, JSON.stringify(doc));
}
if (findings.length) {
  console.log(`screen model: ${findings.length} finding(s)`);
  process.exitCode = 1;
} else console.log("screen model: ok");
