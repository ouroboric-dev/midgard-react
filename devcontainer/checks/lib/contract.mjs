// The mock's contract for the screens' capture (spec §9.5): a copy of the leaf's contract with no security
// requirement, so that the mock answers a request with no credentials with the success answer instead of 401.
//   node contract.mjs <the leaf's contract> <the copy>
// Only the requirements go (the top level's `security` and each operation's); the schemes, the paths, the answers and
// their examples stay as they are. The leaf's file is read and never written. The parser is the a11y project's, baked
// beside the checks, not a package of the leaf. It exits 0, and 3 when it cannot make the copy.
import console from "node:console";
import fs from "node:fs";
import { createRequire } from "node:module";
import process from "node:process";
import { URL } from "node:url";

const [from, to] = process.argv.slice(2);
const methods = ["get", "put", "post", "delete", "options", "head", "patch", "trace"];
const most = 4 << 20;

function cannot(error) {
  console.error(`screens: the mock's contract could not be made: ${error?.message ?? error}`);
  process.exit(3);
}

try {
  const baked = createRequire(new URL("../../a11y/package.json", import.meta.url));
  const YAML = baked("yaml");
  const info = fs.lstatSync(from);
  if (!info.isFile()) throw new Error(`${from} is not a regular file`);
  if (info.size > most) throw new Error(`${from} is over 4 MiB`);
  const doc = YAML.parse(fs.readFileSync(from, "utf8"));
  if (doc === null || typeof doc !== "object" || Array.isArray(doc)) throw new Error(`${from} is not an OpenAPI document`);
  delete doc.security;
  for (const item of Object.values(doc.paths ?? {})) {
    if (item === null || typeof item !== "object") continue;
    for (const method of methods) {
      if (item[method] && typeof item[method] === "object") delete item[method].security;
    }
  }
  fs.writeFileSync(to, YAML.stringify(doc));
} catch (e) {
  cannot(e);
}
