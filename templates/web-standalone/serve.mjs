// The web leaf's own server (node:http and node:fs only, no package). It serves the built bundle (DIST, default
// "dist") on HOST:PORT. An address of the app answers its page, dist/<address>/index.html; a path that names no page
// and no file answers dist/404.html with status 404.
//
// A product that reads an outside API names its origin in outside-api.url, beside this file: one http or https
// origin, such as https://stories.example.org, with no credentials, path or query. API_URL, when set, takes its
// place; set and empty, nothing is forwarded. Reads (GET and HEAD) of /api/... are forwarded there with the path
// unchanged, without the cookie and authorization headers, and a redirect to another host is refused. With no
// outside API, /api/ is forwarded nowhere. It reads no secret.
import console from "node:console";
import fs from "node:fs";
import http from "node:http";
import https from "node:https";
import path from "node:path";
import process from "node:process";
import { URL } from "node:url";
import { pipeline } from "node:stream";

const port = Number(process.env.PORT);
const host = process.env.HOST || "127.0.0.1";
const dist = path.resolve(process.env.DIST || "dist");

if (!Number.isInteger(port) || port <= 0) {
  console.error("serve.mjs: PORT must be a number");
  process.exit(1);
}

// The origin of the outside API that text names, which where says; the server does not start on anything else.
function origin(text, where) {
  const value = text.replace(/\r?\n$/, "");
  let url = null;
  try {
    url = new URL(value);
  } catch {
    // url stays null
  }
  const web = url !== null && (url.protocol === "http:" || url.protocol === "https:");
  if (!web || (value !== url.origin && value !== `${url.origin}/`)) {
    console.error(`serve.mjs: ${where} must hold one http or https origin, such as https://api.example.org, not ${JSON.stringify(value)}`);
    process.exit(1);
  }
  return url;
}

function outsideApi() {
  let named = null;
  try {
    named = fs.readFileSync(path.resolve("outside-api.url"), "utf8"); // the leaf's folder, as dist/ is
  } catch (err) {
    if (err.code !== "ENOENT") {
      console.error(`serve.mjs: outside-api.url cannot be read: ${err.code || err.message}`);
      process.exit(1);
    }
  }
  const fromFile = named === null ? null : origin(named, "outside-api.url");
  const env = process.env.API_URL;
  if (env === undefined) return fromFile;
  return env === "" ? null : origin(env, "API_URL");
}

const apiUrl = outsideApi();

const types = {
  ".html": "text/html; charset=utf-8",
  ".js": "text/javascript; charset=utf-8",
  ".mjs": "text/javascript; charset=utf-8",
  ".css": "text/css; charset=utf-8",
  ".json": "application/json; charset=utf-8",
  ".map": "application/json; charset=utf-8",
  ".svg": "image/svg+xml",
  ".png": "image/png",
  ".jpg": "image/jpeg",
  ".jpeg": "image/jpeg",
  ".gif": "image/gif",
  ".webp": "image/webp",
  ".ico": "image/x-icon",
  ".txt": "text/plain; charset=utf-8",
  ".woff": "font/woff",
  ".woff2": "font/woff2",
  ".wasm": "application/wasm",
};

// forward sends req to target as path, with headers, and streams the answer back.
function forward(req, res, target, urlPath, headers) {
  const secure = target.protocol === "https:";
  const upstream = (secure ? https : http).request(
    {
      protocol: target.protocol,
      hostname: target.hostname,
      port: target.port || (secure ? 443 : 80),
      method: req.method,
      path: urlPath,
      headers,
    },
    (answer) => {
      // The client may have gone before the answer came: pipeline throws on a closed response.
      if (res.destroyed) {
        answer.destroy();
        return;
      }
      const out = hopFree(answer.headers);
      delete out["set-cookie"];
      if (answer.statusCode >= 300 && answer.statusCode < 400 && out.location !== undefined) {
        const to = URL.canParse(out.location, target) ? new URL(out.location, target) : null;
        if (to === null || to.origin !== target.origin) {
          answer.destroy();
          res.writeHead(502, { "content-type": "text/plain; charset=utf-8" });
          res.end(`serve.mjs: ${target.origin} redirected to another host\n`);
          return;
        }
        out.location = to.pathname + to.search;
      }
      res.writeHead(answer.statusCode, answer.statusMessage, out);
      pipeline(answer, res, () => {});
    },
  );
  upstream.on("error", (err) => {
    if (res.headersSent || res.destroyed) {
      res.destroy();
      return;
    }
    res.writeHead(502, { "content-type": "text/plain; charset=utf-8" });
    res.end(`serve.mjs: ${target.origin} did not answer: ${err.code || err.message}\n`);
  });
  res.on("close", () => upstream.destroy());
  pipeline(req, upstream, () => {});
}

function hopFree(headers) {
  const out = { ...headers };
  for (const h of ["connection", "keep-alive", "proxy-connection", "transfer-encoding", "upgrade", "te", "trailer"]) {
    // A body keeps its framing: node adds chunked encoding itself when no content-length is set.
    delete out[h];
  }
  return out;
}

function sendFile(req, res, file, status) {
  const type = types[path.extname(file).toLowerCase()] || "application/octet-stream";
  const cache = path.extname(file) === ".html" ? "no-cache" : "public, max-age=3600";
  const stream = fs.createReadStream(file);
  // A client that leaves before the file opens stops the read. The file still opens, and pipeline throws on a
  // closed response, so the open handler answers only a client that is still there.
  res.once("close", () => stream.destroy());
  stream.once("open", () => {
    if (res.destroyed) {
      return;
    }
    res.writeHead(status, { "content-type": type, "cache-control": cache });
    if (req.method === "HEAD") {
      stream.destroy();
      res.end();
      return;
    }
    pipeline(stream, res, () => {});
  });
  stream.once("error", () => {
    // A read can fail after the headers went out (pipeline then ends the answer), or after the client left.
    if (res.headersSent || res.destroyed) {
      res.destroy();
      return;
    }
    res.writeHead(404, { "content-type": "text/plain; charset=utf-8" });
    res.end("not found\n");
  });
}

function serveBundle(req, res, pathname) {
  if (req.method !== "GET" && req.method !== "HEAD") {
    res.writeHead(405, { allow: "GET, HEAD", "content-type": "text/plain; charset=utf-8" });
    res.end("method not allowed\n");
    return;
  }
  let decoded;
  try {
    decoded = decodeURIComponent(pathname);
  } catch {
    decoded = null;
  }
  if (decoded === null || decoded.includes("\0")) {
    res.writeHead(400, { "content-type": "text/plain; charset=utf-8" });
    res.end("bad path\n");
    return;
  }
  // Normalising a rooted path first removes every ".." that would climb above the root.
  const wanted = path.join(dist, path.posix.normalize(`/${decoded}`));
  const found = [wanted, path.join(wanted, "index.html")].find((file) => file.startsWith(dist + path.sep) && isFile(file));
  if (found) {
    sendFile(req, res, found, 200);
    return;
  }
  sendFile(req, res, path.join(dist, "404.html"), 404);
}

function isFile(file) {
  try {
    return fs.statSync(file).isFile();
  } catch {
    return false;
  }
}

const server = http.createServer((req, res) => {
  const url = req.url || "/";
  const pathname = url.split("?")[0];

  if (apiUrl && pathname.startsWith("/api/")) {
    if (req.method !== "GET" && req.method !== "HEAD") {
      res.writeHead(405, { allow: "GET, HEAD", "content-type": "text/plain; charset=utf-8" });
      res.end("method not allowed: the outside API is read only\n");
      return;
    }
    const headers = hopFree(req.headers);
    for (const name of ["host", "cookie", "authorization", "proxy-authorization"]) {
      delete headers[name];
    }
    forward(req, res, apiUrl, url, headers);
    return;
  }
  serveBundle(req, res, pathname);
});

server.listen(port, host, () => {
  console.log(`serve.mjs: serving ${dist} on ${host}:${port}`);
});
for (const signal of ["SIGINT", "SIGTERM"]) {
  process.on(signal, () => process.exit(0));
}
