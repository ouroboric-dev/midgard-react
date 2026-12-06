// The route list of a built web app (spec §9.5), shared by the checks that open its pages: web-a11y's probe and the
// screens' capture. It holds the part that runs in the page and keeps the router's routes, the matching of a route with
// a parameter, and the .html files of a build. It reads no setting and runs nothing of the leaf.
import fs from "node:fs";
import path from "node:path";

// Runs in the page before any of its scripts: it keeps the paths of every router the app makes.
export function keepRoutes() {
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

export const tidy = (p) => p.replace(/\/{2,}/g, "/").replace(/(.)\/$/, "$1");

// pattern is a route with a parameter as a regular expression of the paths it matches, and the path to open when no
// page links to it. A segment is $name, the splat $, or holds {$name} or the optional {-$name}.
export function pattern(route) {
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

export function htmlFiles(folder) {
  return fs
    .readdirSync(folder, { recursive: true })
    .filter((name) => name.endsWith(".html") && name !== "index.html")
    .map((name) => `/${name.split(path.sep).map(encodeURIComponent).join("/")}`);
}
