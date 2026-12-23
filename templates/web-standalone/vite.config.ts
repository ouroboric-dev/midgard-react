import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { pathToFileURL } from "node:url";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { build, type Plugin } from "vite";
import { defineConfig } from "vitest/config";

// An app with no API leaf. An outside API, when the product has one, is at API_URL (the mock in a check); the dev and
// preview servers forward /api to it with the path unchanged, and serve.mjs does in the product.
const proxy = process.env.API_URL ? { "/api": { target: process.env.API_URL, changeOrigin: true } } : undefined;
const alias = { "@": path.resolve(import.meta.dirname, "src") };

// The server side of the app, written here and not in src/, so no change to the app changes how its pages are written.
const entry = "virtual:ygg-pages";
const source = `
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { createMemoryHistory, RouterProvider } from "@tanstack/react-router";
import { createElement } from "react";
import { renderToString } from "react-dom/server";
import { createAppRouter } from "@/router";
export { pages } from "@/routes/pages";
export const routes = () => Object.keys(createAppRouter(createMemoryHistory()).routesByPath);
export async function render(address) {
  const router = createAppRouter(createMemoryHistory({ initialEntries: [address] }));
  await router.load();
  const app = createElement(RouterProvider, { router });
  return renderToString(createElement(QueryClientProvider, { client: new QueryClient() }, app));
}
`;

const escape = (text: string) => text.replace(/[&<>"]/g, (c) => `&#${c.charCodeAt(0)};`);

interface Page {
  path: string;
  title: string;
  description?: string;
  lang?: string;
}

/** The page for one address: the built index.html with the app's HTML in it, under the page's title. */
function fill(shell: string, html: string, page: Omit<Page, "path">): string {
  const root = '<div id="root"></div>';
  if (!shell.includes(root)) throw new Error(`index.html has no ${root}`);
  const meta = page.description === undefined ? "" : `<meta name="description" content="${escape(page.description)}" />`;
  let out = shell
    .replace(/<title>[^<]*<\/title>/, () => `<title>${escape(page.title)}</title>${meta}`)
    .replace(root, () => `<div id="root">${html}</div>`);
  if (page.lang !== undefined) out = out.replace(/<html lang="[^"]*"/, () => `<html lang="${escape(page.lang ?? "")}"`);
  return out;
}

/** Writes dist/<address>/index.html for each line of src/routes/pages.ts, and dist/404.html. */
function pages(): Plugin {
  let dist = "";
  let root = "";
  return {
    name: "ygg-pages",
    apply: "build",
    configResolved(config) {
      root = config.root;
      dist = path.resolve(config.root, config.build.outDir);
    },
    async closeBundle() {
      const out = fs.mkdtempSync(path.join(os.tmpdir(), "ygg-pages-"));
      try {
        await build({
          configFile: false,
          root,
          logLevel: "error",
          resolve: { alias },
          plugins: [
            react(),
            {
              name: "ygg-pages-entry",
              resolveId: (id) => (id === entry ? `\0${entry}` : undefined),
              load: (id) => (id === `\0${entry}` ? source : undefined),
            },
          ],
          ssr: { noExternal: true },
          build: { ssr: true, outDir: out, emptyOutDir: true, rollupOptions: { input: entry, output: { entryFileNames: "pages.mjs" } } },
        });
        const app: { pages: readonly Page[]; routes: () => string[]; render: (address: string) => Promise<string> } = await import(
          pathToFileURL(path.join(out, "pages.mjs")).href
        );
        const listed = app.pages.map((p) => p.path);
        const routes = app.routes();
        const withParameter = routes.filter((r) => r.includes("$"));
        if (withParameter.length > 0) throw new Error(`a page's address takes no parameter: ${withParameter.join(", ")}`);
        const missing = routes.filter((r) => !listed.includes(r));
        if (missing.length > 0) throw new Error(`src/routes/pages.ts lacks the route ${missing.join(", ")}`);
        const unknown = listed.filter((p) => !routes.includes(p));
        if (unknown.length > 0) throw new Error(`src/routes/pages.ts names ${unknown.join(", ")}, which no route serves`);
        if (new Set(listed).size !== listed.length) throw new Error("src/routes/pages.ts names an address twice");

        const shell = fs.readFileSync(path.join(dist, "index.html"), "utf8");
        const write = (file: string, text: string) => {
          fs.mkdirSync(path.dirname(file), { recursive: true });
          fs.writeFileSync(file, text);
        };
        for (const page of app.pages) {
          write(path.join(dist, ...page.path.split("/").filter(Boolean), "index.html"), fill(shell, await app.render(page.path), page));
        }
        write(path.join(dist, "404.html"), fill(shell, await app.render("/ygg-no-such-page"), { title: "Page not found" }));
      } finally {
        fs.rmSync(out, { recursive: true, force: true });
      }
    },
  };
}

export default defineConfig({
  plugins: [react(), tailwindcss(), pages()],
  resolve: { alias },
  server: { proxy },
  preview: { proxy },
  test: { environment: "jsdom", setupFiles: ["./src/test-setup.ts"], include: ["src/**/*.test.{ts,tsx}"] },
});
