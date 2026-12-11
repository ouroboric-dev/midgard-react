// The contract probe of the acceptance run (change 2026-12-10-api-seam): every operation of the API's contract, called
// through the web server's port as a browser would, with no session and placeholder values, must get an answer that
// the contract declares for it, and not the answer a path with no route gets.
//   node probe.mjs <the API's contract> <the web server's address>
// It sends no cookie and no credential, a placeholder for each path variable ("ygg-probe") and an empty JSON object
// as the body of an operation that takes JSON, and follows no redirect. Only the answer's status and body are read.
// It prints one line for each operation that fails and exits 1; it exits 0 when every operation passes, and 3 when it
// cannot read the contract. The parser is the a11y project's, baked beside the checks, not a package of the leaf.
//
// In a run with a binding contract (change 2026-12-12-binding-contract-and-scenarios) the whole contract is there from
// the first task, and Odin gives the operations built so far (the done tasks' and the moving task's) in YGG_OPERATIONS,
// by operationId, separated by commas or spaces. Then the probe calls only those, names the others as not built yet,
// and fails an id the contract lacks. With no list, or an empty one, it calls every operation.
import console from "node:console";
import fs from "node:fs";
import { createRequire } from "node:module";
import process from "node:process";
import { URL } from "node:url";

const [contract, base] = process.argv.slice(2);
const methods = ["get", "put", "post", "delete", "patch", "head", "options"];
const most = 4 << 20;
// Answers that the probe's own request explains (no session, a placeholder value, an empty body, many calls), so a
// contract that leaves one out is not failed for it: the probe checks the seam, not that the contract is complete.
// A route the API does not have is still caught whatever its status, by the control below.
const excused = new Set([400, 401, 403, 413, 415, 422, 429]);
const wait = Number(process.env.YGG_PROBE_TIMEOUT_MS || 10000);
const built = (process.env.YGG_OPERATIONS ?? "").split(/[\s,]+/).filter((id) => id !== "");
const only = built.length > 0 ? new Set(built) : null;

function cannot(error) {
  console.error(`probe: the contract could not be read: ${error?.message ?? error}`);
  process.exit(3);
}

let doc;
try {
  const baked = createRequire(new URL("../../a11y/package.json", import.meta.url));
  const YAML = baked("yaml");
  const info = fs.lstatSync(contract);
  if (!info.isFile()) throw new Error(`${contract} is not a regular file`);
  if (info.size > most) throw new Error(`${contract} is over 4 MiB`);
  doc = YAML.parse(fs.readFileSync(contract, "utf8"));
  if (doc === null || typeof doc !== "object" || Array.isArray(doc)) throw new Error(`${contract} is not an OpenAPI document`);
} catch (e) {
  cannot(e);
}

async function call(method, path, body) {
  const headers = { accept: "application/json" };
  const init = { method: method.toUpperCase(), headers, redirect: "manual", signal: AbortSignal.timeout(wait) };
  if (body !== undefined) {
    headers["content-type"] = "application/json";
    init.body = body;
  }
  try {
    const res = await fetch(new URL(path, base), init);
    return { status: res.status, text: await res.text() };
  } catch (e) {
    return { status: 0, text: String(e?.cause?.code ?? e?.message ?? e) };
  }
}

function declared(responses, status) {
  const keys = Object.keys(responses ?? {});
  return keys.includes(String(status)) || keys.includes(`${String(status)[0]}XX`) || keys.includes("default");
}

// The control: a path no API has. Its answer must be a 404, and an operation that gets the very same answer did not
// reach a route of the API. Any other answer (the bundle's index.html, a 401 of a gate before the routes) leaves the
// probe unable to tell a route from none, and so fails.
const control = "/api/ygg-probe-no-route";
const noRoute = await call("get", control);
if (noRoute.status !== 404) {
  console.log(`probe: a path with no route, GET ${control}, answered ${noRoute.status}, not 404; the web server must forward /api/ to the API, and the API must answer 404 to a path it has no route for`);
  process.exit(1);
}
const problems = [];
let count = 0;
const later = [];
const ids = new Set();
for (const [path, item] of Object.entries(doc.paths ?? {}).sort(([a], [b]) => a.localeCompare(b))) {
  if (item === null || typeof item !== "object") continue;
  for (const method of methods) {
    const op = item[method];
    if (!op || typeof op !== "object") continue;
    if (typeof op.operationId === "string") ids.add(op.operationId);
    if (only && !only.has(op.operationId)) {
      later.push(op.operationId ?? `${method.toUpperCase()} ${path}`);
      continue;
    }
    count++;
    const name = `${method.toUpperCase()} ${path}`;
    if (!path.startsWith("/api/")) {
      problems.push(`${name}: the path does not start with /api/, and the web server forwards only /api/ to the API, so a browser cannot reach it`);
      continue;
    }
    const json = Object.keys(op.requestBody?.content ?? {}).some((t) => t.includes("json"));
    const got = await call(method, path.replace(/\{[^}]+\}/g, "ygg-probe"), json ? "{}" : undefined);
    const want = Object.keys(op.responses ?? {}).join(", ") || "nothing";
    if (got.status === 0) {
      problems.push(`${name}: no answer through the web server (${got.text})`);
    } else if (got.status === noRoute.status && got.text === noRoute.text) {
      problems.push(`${name}: answered ${got.status}, the same answer as a path with no route; the API has no route for it, or the web server changes the path on the way (the contract declares ${want})`);
    } else if (!declared(op.responses, got.status) && !excused.has(got.status)) {
      problems.push(`${name}: answered ${got.status} through the web server; the contract declares ${want}`);
    }
  }
}
for (const id of built) {
  if (!ids.has(id)) problems.push(`the run built ${id}, which is no operation of the API's contract`);
}
if (problems.length > 0) {
  for (const p of problems) console.log(`probe: ${p}`);
  process.exit(1);
}
if (only) {
  const rest = later.length > 0 ? `; ${later.length} not built yet ${later.length === 1 ? "was" : "were"} not called: ${later.join(", ")}` : "";
  console.log(`probe: the ${count} built operations of the contract answered as it declares, through the web server${rest}`);
} else {
  console.log(`probe: the ${count} operations of the contract answered as it declares, through the web server`);
}
