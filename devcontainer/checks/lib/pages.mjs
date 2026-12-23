// The browser's side of web-pages.sh: every .html file of the build, opened with scripts off.
//   node pages.mjs APP_URL DIST FINDINGS
// A page must show a heading, and text beside its headings. It writes one line for each page that does not to the
// file FINDINGS and exits 1; it exits 0 when every page reads, and 3 when it cannot check. The browser is the a11y
// project's, baked beside the checks; it loads the app's own origin only, and nothing of the leaf configures it.
import console from "node:console";
import fs from "node:fs";
import { createRequire } from "node:module";
import path from "node:path";
import process from "node:process";
import { URL } from "node:url";

const [app, dist, findingsFile] = process.argv.slice(2);
const baked = createRequire(new URL("../../a11y/package.json", import.meta.url));

function cannot(what, error) {
  console.error(`pages: ${what}: ${error?.message ?? error}`);
  process.exit(3);
}

let browser;
try {
  browser = await baked("playwright-core").chromium.launch();
} catch (e) {
  cannot("no browser", e);
}

// The addresses of the build: dist/index.html is /, dist/about/index.html is /about, any other file is its own path.
const addresses = fs
  .readdirSync(dist, { recursive: true })
  .map((file) => String(file).split(path.sep).join("/"))
  .filter((file) => file.endsWith(".html"))
  .map((file) => `/${file}`.replace(/\/index\.html$/, "") || "/")
  .sort();
if (addresses.length === 0) cannot("the build has no page", "no .html file in dist");

const findings = [];
try {
  const context = await browser.newContext({ javaScriptEnabled: false });
  await context.route("**/*", (route) => (new URL(route.request().url()).origin === new URL(app).origin ? route.continue() : route.abort()));
  for (const address of addresses) {
    const page = await context.newPage();
    await page.goto(new URL(address, app).href, { waitUntil: "load", timeout: 30_000 });
    const headings = (await page.getByRole("heading").allInnerTexts()).map((t) => t.trim()).filter((t) => t !== "");
    let rest = await page.locator("body").innerText();
    for (const heading of headings) rest = rest.replace(heading, "");
    if (headings.length === 0) findings.push(`${address}: pages/heading: the page shows no heading with scripts off`);
    if (rest.trim() === "") findings.push(`${address}: pages/text: the page shows no text beside its headings with scripts off`);
    console.log(`pages: checked ${address}`);
    await page.close();
  }
} catch (e) {
  cannot("a page could not be opened", e);
} finally {
  await browser.close();
}
fs.writeFileSync(findingsFile, findings.map((f) => `${f}\n`).join(""));
for (const f of findings) console.log(f);
process.exit(findings.length === 0 ? 0 : 1);
