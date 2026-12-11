package midgard

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The base components and the styleguide (UI-T03, spec §9.4): the components of a leaf follow the recipes of the
// token contract with the variants its design input names, and /styleguide shows every one in every state.

// tokensWith writes into the leaf's design/tokens.json an exception the founder kept, with words that must not
// reach the product.
func tokensWith(t *testing.T, leafDir, reason string) {
	t.Helper()
	p := filepath.Join(leafDir, "design", "tokens.json")
	var tok map[string]any
	if err := json.Unmarshal([]byte(readInput(t, filepath.Join(leafDir, "design"), "tokens.json")), &tok); err != nil {
		t.Fatal(err)
	}
	tok["accepted"] = []map[string]string{{"check": "contrast", "value": "x", "reason": reason, "by": reason, "date": "2026-01-01"}}
	b, err := json.Marshal(tok)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func bundleText(t *testing.T, dir string) string {
	t.Helper()
	var all strings.Builder
	err := filepath.WalkDir(filepath.Join(dir, "dist"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !slices.Contains([]string{".js", ".css", ".html", ".svg"}, filepath.Ext(p)) {
			return err
		}
		b, err := os.ReadFile(p)
		all.Write(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return all.String()
}

// With a design input, the leaf's own tests and rungs pass, the bundle takes from tokens.json the variants only,
// and no value of the reference is needed to build.
func TestTheBaseComponentsBuildWithTheDesignInput(t *testing.T) {
	t.Parallel()
	for _, input := range designInputs {
		t.Run(filepath.Base(input), func(t *testing.T) {
			dir := scaffolded(t, input)
			const private = "WORDS-THE-FOUNDER-KEPT"
			tokensWith(t, dir, private)
			for _, name := range []string{"typecheck", "lint", "test", "build"} {
				if out, err := inDir(t, dir, "npm", "run", name); err != nil {
					t.Fatalf("npm run %s with design/: %v\n%s", name, err, out)
				}
			}
			bundle := bundleText(t, dir)
			for _, bad := range []string{private, "A made-up company", "ofl/figtree", ".ds-btn"} {
				if strings.Contains(bundle, bad) {
					t.Errorf("the bundle holds %q of the design input", bad)
				}
			}
			for _, want := range []string{"ui-button", "/styleguide", "--frame-shadow"} {
				if !strings.Contains(bundle, want) {
					t.Errorf("the bundle lacks %s", want)
				}
			}
		})
	}
}

// A variant the token contract does not have is not drawn as another one: the leaf's own tests fail, naming it.
func TestAnUnknownVariantIsRefused(t *testing.T) {
	t.Parallel()
	dir := scaffolded(t, designInputs[0])
	p := filepath.Join(dir, "design", "tokens.json")
	s := readInput(t, filepath.Join(dir, "design"), "tokens.json")
	changed := strings.Replace(s, `"card": "bordered"`, `"card": "glass"`, 1)
	if changed == s {
		t.Fatal("the fixture no longer names the bordered card")
	}
	if err := os.WriteFile(p, []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := inDir(t, dir, "npm", "test"); err == nil || !strings.Contains(out, `card variant "glass"`) {
		t.Errorf("npm test = %v, want a failure naming the variant\n%.3000s", err, out)
	}
}

// componentsProbe reads the computed style of every specimen of the product's /styleguide, and of the same part in
// the same state on the design input's reference page, in light and dark at a phone's and a desktop's width. A state
// of the reference is made by the browser (a forced pseudo-class, or the attribute set on the element); the product
// draws it from data-state, and its real pseudo-classes are read too.
const componentsProbe = `import { chromium } from "@playwright/test";
let browser;
try {
  browser = await chromium.launch();
} catch (e) {
  console.error(String(e));
  process.exit(3);
}
const props = ["color", "background-color", "border-top-width", "border-top-style", "border-top-color", "border-left-width",
  "border-left-style", "border-left-color", "border-bottom-width", "border-bottom-style", "border-bottom-color",
  "border-top-left-radius", "border-top-right-radius", "border-bottom-left-radius", "box-shadow", "font-family", "font-size",
  "font-weight", "line-height", "padding-top", "padding-right", "padding-bottom", "padding-left", "row-gap", "column-gap",
  "outline-style", "outline-width", "outline-color", "outline-offset", "min-height", "transition-duration",
  "transition-timing-function", "animation-duration", "filter", "transform", "opacity", "cursor", "text-decoration-line",
  "text-underline-offset", "flex-direction", "justify-content", "align-items", "fill", "stroke", "stroke-width"];
const sized = ["width", "height"];
const specimens = [];
const at = (key, product, reference, more = {}) => specimens.push({ key, product, reference, ...more });
const own = (c, v, s) => '[data-component="' + c + '"]' + (v ? '[data-variant="' + v + '"]' : "") + '[data-state="' + s + '"]';
const section = (title) => 'main > section:has(> h2:text-is("' + title + '"))';
for (const [component, cls, title, variants] of [["button", ".ds-btn", "Buttons", ["filled", "outlined", "soft"]], ["link", ".ds-link", "Links", ["underlined", "colour"]]]) {
  for (const v of variants) {
    const ref = { section: title, selector: cls + '[data-variant="' + v + '"]' };
    at(component + "/" + v + "/default", own(component, v, "default"), ref);
    for (const [state, pseudo] of [["hover", "hover"], ["active", "active"], ["focus", "focus-visible"]]) {
      at(component + "/" + v + "/" + state, own(component, v, state), ref, { pseudo, real: own(component, v, "default") });
    }
    at(component + "/" + v + "/disabled", own(component, v, "disabled"), ref, { set: { "aria-disabled": "true" } });
  }
}
const field = { section: "Fields", selector: ".ds-field", nth: 0 };
const wrong = { section: "Fields", selector: ".ds-field", nth: 1 };
const parts = (key, product, reference, list, more) => list.forEach(([part, p, r]) => at(key + part, product + p, { ...reference, inner: r }, more?.(part)));
const control = ' [data-part="control"]';
parts("field/default", own("field", "", "default"), field, [["", "", ""], ["/control", control, "input"]]);
parts("field/focus", own("field", "", "focus"), field, [["/control", control, "input"]], () => ({ pseudo: "focus-visible", real: own("field", "", "default") + control }));
parts("field/error", own("field", "", "error"), wrong, [["", "", ""], ["/control", control, "input"], ["/error", ' [data-part="error"]', ".ds-error"]]);
parts("field/disabled", own("field", "", "disabled"), field, [["/control", control, "input"]], () => ({ set: { disabled: "" } }));
for (const v of ["bordered", "surface", "raised"]) {
  parts("card/" + v, own("card", v, "default"), { section: "Cards", selector: '.ds-card[data-variant="' + v + '"]' }, [["", "", ""], ["/title", ' [data-part="title"]', "h3"], ["/text", " p", "p"]]);
}
for (const v of ["tint", "bar"]) for (const tone of ["ok", "warn", "crit"]) {
  at("message/" + v + "/" + tone, own("message", v, "default") + '[data-tone="' + tone + '"]', { section: "Messages", selector: '.ds-message[data-variant="' + v + '"][data-tone="' + tone + '"]' });
}
for (const v of ["left", "centre"]) {
  const nav = { selector: 'nav.ds-nav[data-variant="' + v + '"]' };
  const root = own("navigation", v, "default");
  const link = (s) => root + ' [data-part="link"][data-state="' + s + '"]';
  at("navigation/" + v, root, nav);
  at("navigation/" + v + "/current", link("current"), { ...nav, inner: 'a[aria-current="page"]' });
  at("navigation/" + v + "/link", link("default"), { ...nav, inner: "a:not([aria-current])" });
  for (const [state, pseudo] of [["hover", "hover"], ["active", "active"], ["focus", "focus-visible"]]) {
    at("navigation/" + v + "/" + state, link(state), { ...nav, inner: "a:not([aria-current])" }, { pseudo, real: link("default") });
  }
  at("navigation/" + v + "/logo", root + " img >> visible=true", { ...nav, inner: ".logo svg >> visible=true" }, { only: ["height", "width"] });
}
for (const v of ["borderless", "rounded", "framed"]) {
  at("image/" + v, own("image", v, "default"), { section: "Images", selector: '.ds-image[data-variant="' + v + '"]' });
}
// A company with an icon set (ICONS, the names the reference shows) has its icons compared by name, in colour and
// size; one with none has the drawn star in each variant.
const icons = (process.env.ICONS || "").split(",").filter(Boolean);
for (const name of icons) {
  at("icon/" + name, '[data-component="icon"][data-icon="' + name + '"][data-state="default"]',
    { section: "Icons", selector: '.ds-icon[data-icon="' + name + '"]' }, { only: ["color", "width", "height"] });
}
for (const v of icons.length ? [] : ["outline", "filled"]) {
  const ref = { section: "Icons", selector: '.ds-icon[data-variant="' + v + '"]' };
  at("icon/" + v, own("icon", v, "default"), ref, { size: true });
  at("icon/" + v + "/path", own("icon", v, "default") + " path", { ...ref, inner: "path" });
}

const style = (locator, names) => locator.evaluate((el, names) => {
  const s = getComputedStyle(el);
  const out = Object.fromEntries(names.map((n) => [n, s.getPropertyValue(n)]));
  // A side with no width shows no colour and no line, whatever a reset leaves there; the same for no outline.
  for (const side of ["top", "left", "bottom"]) {
    if (out["border-" + side + "-width"] === "0px") { delete out["border-" + side + "-style"]; delete out["border-" + side + "-color"]; }
  }
  if (out["outline-style"] === "none") { delete out["outline-width"]; delete out["outline-color"]; delete out["outline-offset"]; }
  // "auto" is how a flex or grid item says it has no minimum.
  if (out["min-height"] === "auto") out["min-height"] = "0px";
  return out;
}, names);
// A change of state may animate: the style is read when the element's transitions have ended.
const settle = (locator) => locator.evaluate((el) => Promise.all(el.getAnimations().map((a) => a.finished)).then(() => {}));
async function forced(page, locator, pseudo, names) {
  const cdp = await page.context().newCDPSession(page);
  await cdp.send("DOM.enable");
  await cdp.send("CSS.enable");
  await locator.evaluate((el) => el.setAttribute("data-probe", ""));
  const { root } = await cdp.send("DOM.getDocument");
  const { nodeId } = await cdp.send("DOM.querySelector", { nodeId: root.nodeId, selector: "[data-probe]" });
  await cdp.send("CSS.forcePseudoState", { nodeId, forcedPseudoClasses: [pseudo] });
  await settle(locator);
  const out = await style(locator, names);
  await locator.evaluate((el) => el.removeAttribute("data-probe"));
  await cdp.detach();
  return out;
}
async function attributed(page, locator, set, names) {
  await locator.evaluate((el, set) => { for (const [k, v] of Object.entries(set)) el.setAttribute(k, v); }, set);
  await settle(locator);
  const out = await style(locator, names);
  await locator.evaluate((el, set) => { for (const k of Object.keys(set)) el.removeAttribute(k); }, set);
  await settle(locator);
  return out;
}
function referenced(page, r) {
  let l = page.locator((r.section ? section(r.section) + " " : "") + r.selector).nth(r.nth ?? 0);
  if (r.inner) l = l.locator(r.inner).first();
  return l;
}

const out = { seen: {}, chosen: {}, switched: {}, outside: [], errors: [] };
for (const scheme of ["light", "dark"]) {
  for (const width of [390, 1280]) {
    const context = await browser.newContext({ colorScheme: scheme, viewport: { width, height: 900 } });
    const product = await context.newPage();
    product.on("request", (r) => { if (!r.url().startsWith(process.env.APP) && !r.url().startsWith("data:")) out.outside.push(r.url()); });
    product.on("pageerror", (e) => out.errors.push(String(e)));
    await product.goto(process.env.APP + "styleguide");
    await product.getByRole("heading", { name: "Styleguide" }).waitFor();
    const reference = await context.newPage();
    await reference.goto(process.env.REFERENCE);
    for (const p of [product, reference]) await p.evaluate(() => document.fonts.ready);
    for (const s of specimens) {
      const names = s.only ?? (s.size ? [...props, ...sized] : props);
      const mine = product.locator(s.product).first();
      const theirs = referenced(reference, s.reference);
      const row = {};
      row.product = await style(mine, names);
      if (s.pseudo) {
        row.reference = await forced(reference, theirs, s.pseudo, names);
        row.real = await forced(product, product.locator(s.real).first(), s.pseudo, names);
      } else if (s.set) {
        row.reference = await attributed(reference, theirs, s.set, names);
      } else {
        row.reference = await style(theirs, names);
      }
      out.seen[scheme + "/" + width + "/" + s.key] = row;
    }
    out.chosen = await product.getByRole("region", { name: "As chosen" }).evaluate((el) =>
      Object.fromEntries([...el.querySelectorAll("[data-component][data-variant]")].map((c) => [c.dataset.component, c.dataset.variant])));
    // The switch forces a mode over the reader's setting.
    const other = scheme === "light" ? "Dark" : "Light";
    await product.getByRole("button", { name: other, exact: true }).click();
    await settle(product.locator("body"));
    out.switched[scheme] = await product.evaluate(() => getComputedStyle(document.body).backgroundColor);
    await context.close();
  }
}
await browser.close();
console.log(JSON.stringify(out));
`

type seenComponents struct {
	Seen             map[string]map[string]map[string]string
	Chosen, Switched map[string]string
	Outside, Errors  []string
}

// served builds the leaf and serves it as the product does, and gives its address.
func served(t *testing.T, dir string) string {
	t.Helper()
	if out, err := inDir(t, dir, "npm", "run", "build"); err != nil {
		t.Fatalf("npm run build: %v\n%s", err, out)
	}
	port := freePort(t)
	server := exec.Command("node", "serve.mjs")
	server.Dir = dir
	server.Env = append(os.Environ(), "PORT="+strconv.Itoa(port), "HOST=127.0.0.1", "API_URL=http://127.0.0.1:"+strconv.Itoa(freePort(t)))
	server.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- server.Wait() }()
	t.Cleanup(func() { stopGroup(server, exited) })
	for deadline := time.Now().Add(30 * time.Second); !listening(port); time.Sleep(100 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("serve.mjs did not answer")
		}
	}
	return "http://127.0.0.1:" + strconv.Itoa(port) + "/"
}

// probePage runs a probe in the leaf's Playwright against the built product at app and decodes what it prints into
// got. Without a browser the test skips, unless YGG_REQUIRE_BROWSER is set.
func probePage(t *testing.T, dir, app, source string, env []string, got any) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "probe.mjs"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	probe := exec.Command("node", "probe.mjs")
	probe.Dir = dir
	probe.Env = append(append(os.Environ(), "APP="+app), env...)
	var stdout, stderr bytes.Buffer
	probe.Stdout, probe.Stderr = &stdout, &stderr
	if err := probe.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() == 3 && os.Getenv("YGG_REQUIRE_BROWSER") == "" {
			t.Skipf("no browser for the template's Playwright (set YGG_REQUIRE_BROWSER to fail instead): %.300s", stderr.String())
		}
		t.Fatalf("the probe: %v\n%.4000s", err, stderr.String())
	}
	if err := json.Unmarshal(stdout.Bytes(), got); err != nil {
		t.Fatalf("%v: %.2000s", err, stdout.String())
	}
}

// The built /styleguide in a real browser: every variant and state draws differently, each is what the design
// input's reference draws, and a real pseudo-class draws what data-state shows. It needs the Chromium of the
// template's Playwright and skips without it, as the theme's browser test does.
func TestTheStyleguideShowsEveryComponentAsTheReferenceDoes(t *testing.T) {
	t.Parallel()
	for _, input := range designInputs {
		t.Run(filepath.Base(input), func(t *testing.T) {
			tok := loadDesignTokens(t, input)
			dir := scaffolded(t, input)
			app := served(t, dir)
			reference, err := filepath.Abs(filepath.Join(input, "reference", "playground.html"))
			if err != nil {
				t.Fatal(err)
			}
			var got seenComponents
			probePage(t, dir, app, componentsProbe, []string{"REFERENCE=file://" + reference, "ICONS=" + strings.Join(referenceIcons(t, reference), ",")}, &got)
			if len(got.Outside) != 0 || len(got.Errors) != 0 {
				t.Errorf("requests to another server: %v; page errors: %v", got.Outside, got.Errors)
			}
			compareWithReference(t, got)
			variantsDiffer(t, got, len(referenceIcons(t, reference)) > 0)
			for component, key := range map[string]string{"button": "button", "link": "link", "card": "card", "message": "message",
				"navigation": "nav", "image": "image", "icon": "icons"} {
				if got.Chosen[component] != tok.Components[key] {
					t.Errorf("the %s as chosen is %q; the design input names %q", component, got.Chosen[component], tok.Components[key])
				}
			}
			for scheme, palette := range map[string]map[string]string{"light": tok.Dark, "dark": tok.Light} {
				if got.Switched[scheme] != rgb(t, palette["bg"]) {
					t.Errorf("a %s reader who switches mode sees the background %s, want %s", scheme, got.Switched[scheme], rgb(t, palette["bg"]))
				}
			}
		})
	}
}

func compareWithReference(t *testing.T, got seenComponents) {
	t.Helper()
	if len(got.Seen) < 200 {
		t.Fatalf("the probe saw %d specimens", len(got.Seen))
	}
	for key, row := range got.Seen {
		for name, other := range map[string]map[string]string{"the reference": row["reference"], "its own pseudo-class": row["real"]} {
			if other == nil {
				continue
			}
			mine := row["product"]
			all := map[string]bool{}
			for p := range mine {
				all[p] = true
			}
			for p := range other {
				all[p] = true
			}
			for p := range all {
				if mine[p] != other[p] {
					t.Errorf("%s: %s is %q; %s has %q", key, p, mine[p], name, other[p])
				}
			}
		}
	}
}

// pressProbe hovers and presses each pressable part of the built /styleguide with the pointer, with and without
// reduced motion, and a link it puts inside a sentence. It reads what the browser draws: a transform on a run of text
// is in the computed style and changes nothing, so the boxes and the pixels are read too.
const pressProbe = `import { chromium } from "@playwright/test";
let browser;
try {
  browser = await chromium.launch();
} catch (e) {
  console.error(String(e));
  process.exit(3);
}
const part = (c, v, s, more = "") => '[data-component="' + c + '"][data-variant="' + v + '"][data-state="' + s + '"]' + more;
const link = (v, s) => '[data-component="navigation"][data-variant="' + v + '"] [data-part="link"][data-state="' + s + '"]';
const targets = {
  "button": part("button", "filled", "default"),
  "underlined link": part("link", "underlined", "default"),
  "colour link": part("link", "colour", "default"),
  "navigation link": link("left", "default"),
  "current navigation link": link("centre", "current"),
  "link in a sentence": "#sentence a",
};
const read = (el) => el.evaluate(async (el) => {
  await new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)));
  await Promise.all(el.getAnimations().map((a) => a.finished));
  const s = getComputedStyle(el);
  return {
    filter: s.filter, transform: s.transform, line: s.textDecorationLine,
    property: s.transitionProperty, duration: s.transitionDuration, motion: s.getPropertyValue("--motion-duration").trim(),
    width: el.getBoundingClientRect().width,
    boxes: [...el.getClientRects()].map((b) => [b.x, b.y, b.width, b.height].map((v) => Math.round(v * 10) / 10)),
  };
});
const out = {};
for (const motion of ["no-preference", "reduce"]) {
  const context = await browser.newContext({ reducedMotion: motion, viewport: { width: 1280, height: 900 } });
  const page = await context.newPage();
  await page.goto(process.env.APP + "styleguide");
  await page.getByRole("heading", { name: "Styleguide" }).waitFor();
  await page.evaluate(() => document.fonts.ready);
  await page.evaluate(() => {
    const p = document.createElement("p");
    p.id = "sentence";
    p.style.width = "260px";
    p.innerHTML = 'Some words before <a class="ui-link" data-variant="underlined" href="#top">a rather long link that has to wrap over several lines</a> and after.';
    document.querySelector("main").prepend(p);
  });
  for (const [name, selector] of Object.entries(targets)) {
    const el = page.locator(selector).first();
    await el.scrollIntoViewIfNeeded();
    await page.mouse.move(0, 0);
    const now = async () => ({ ...(await read(el)), pixels: (await el.screenshot()).toString("base64") });
    const row = { base: await now() };
    const [x, y] = await el.evaluate((el) => {
      const b = [...el.getClientRects()].sort((a, b) => b.width - a.width)[0];
      return [b.x + b.width / 2, b.y + b.height / 2];
    });
    await page.mouse.move(x, y);
    row.hover = await now();
    await page.mouse.down();
    row.active = await now();
    // Released away from the part, so that nothing is clicked.
    await page.mouse.move(0, 0);
    await page.mouse.up();
    out[motion + "/" + name] = row;
  }
  await context.close();
}
await browser.close();
console.log(JSON.stringify(out));
`

type drawnPart struct {
	Filter, Transform, Line, Property, Duration, Motion, Pixels string
	Width                                                       float64
	Boxes                                                       [][]float64
}

// Every pressable part (spec brand tools §5.5: a button, a link, a navigation link) answers a real pointer: hover
// lowers its brightness by 7% and active scales it to 0.97, both over the motion tokens; a device that asks for
// reduced motion gets no animation and no scale. A link inside a sentence stays a run of text: it answers hover and
// wraps as before, and CSS gives it no scale.
func TestEveryPressablePartAnswersHoverAndPress(t *testing.T) {
	t.Parallel()
	for _, input := range designInputs {
		t.Run(filepath.Base(input), func(t *testing.T) {
			dir := scaffolded(t, input)
			var got map[string]struct{ Base, Hover, Active drawnPart }
			probePage(t, dir, served(t, dir), pressProbe, nil, &got)
			if len(got) != 12 {
				t.Fatalf("the probe saw %d parts", len(got))
			}
			for key, row := range got {
				motion, name, _ := strings.Cut(key, "/")
				if row.Hover.Filter != "brightness(0.93)" || row.Hover.Pixels == row.Base.Pixels {
					t.Errorf("%s: hover draws filter %q, and the pixels changed: %v", key, row.Hover.Filter, row.Hover.Pixels != row.Base.Pixels)
				}
				if name == "colour link" && (row.Base.Line != "none" || row.Hover.Line != "underline") {
					t.Errorf("%s: the underline is %q and %q on hover", key, row.Base.Line, row.Hover.Line)
				}
				if name == "link in a sentence" {
					if len(row.Base.Boxes) < 2 || !reflect.DeepEqual(row.Hover.Boxes, row.Base.Boxes) || !reflect.DeepEqual(row.Active.Boxes, row.Base.Boxes) {
						t.Errorf("%s: it is drawn in %v, %v on hover and %v pressed; it wraps with its sentence", key, row.Base.Boxes, row.Hover.Boxes, row.Active.Boxes)
					}
					continue
				}
				if motion == "reduce" {
					if strings.Trim(row.Base.Duration, "0s, ") != "" || row.Active.Transform != "none" || !reflect.DeepEqual(row.Active.Boxes, row.Base.Boxes) {
						t.Errorf("%s: duration %q, pressed transform %q: nothing moves", key, row.Base.Duration, row.Active.Transform)
					}
					continue
				}
				if scale := row.Active.Width / row.Base.Width; scale < 0.968 || scale > 0.972 {
					t.Errorf("%s: pressed it is %.4f of its width, want 0.97", key, scale)
				}
				// The build may write the token's 240ms as .24s.
				token, err := time.ParseDuration(row.Base.Motion)
				if err != nil || token <= 0 {
					t.Fatalf("%s: --motion-duration is %q", key, row.Base.Motion)
				}
				want := strconv.FormatFloat(token.Seconds(), 'f', -1, 64) + "s"
				if row.Base.Property != "filter, transform" || row.Base.Duration != want+", "+want {
					t.Errorf("%s: it animates %q over %q, want filter and transform over %s", key, row.Base.Property, row.Base.Duration, want)
				}
			}
		})
	}
}

// variantsDiffer takes the fingerprint of each variant (every part of it) and of each state, and wants no two alike.
func variantsDiffer(t *testing.T, got seenComponents, iconSet bool) {
	t.Helper()
	print := func(prefix string) string {
		t.Helper()
		var keys []string
		for key := range got.Seen {
			if key == prefix || strings.HasPrefix(key, prefix+"/") {
				keys = append(keys, key)
			}
		}
		if len(keys) == 0 {
			t.Fatalf("no specimen %s", prefix)
		}
		slices.Sort(keys)
		var all strings.Builder
		for _, key := range keys {
			b, err := json.Marshal(got.Seen[key]["product"])
			if err != nil {
				t.Fatal(err)
			}
			all.WriteString(strings.TrimPrefix(key, prefix) + string(b))
		}
		return all.String()
	}
	distinct := func(what string, prefixes ...string) {
		t.Helper()
		seen := map[string]string{}
		for _, p := range prefixes {
			f := print(p)
			if other, ok := seen[f]; ok {
				t.Errorf("%s: %s and %s draw the same", what, other, p)
			}
			seen[f] = p
		}
	}
	for _, at := range []string{"light/390/", "dark/1280/"} {
		distinct("button variants", at+"button/filled/default", at+"button/outlined/default", at+"button/soft/default")
		distinct("link variants", at+"link/underlined/default", at+"link/colour/default")
		distinct("card variants", at+"card/bordered", at+"card/surface", at+"card/raised")
		for _, tone := range []string{"ok", "warn", "crit"} {
			distinct("message variants", at+"message/tint/"+tone, at+"message/bar/"+tone)
		}
		for _, v := range []string{"tint", "bar"} {
			distinct("message tones", at+"message/"+v+"/ok", at+"message/"+v+"/warn", at+"message/"+v+"/crit")
		}
		distinct("navigation variants", at+"navigation/left", at+"navigation/centre")
		distinct("image variants", at+"image/borderless", at+"image/rounded", at+"image/framed")
		if !iconSet {
			distinct("icon variants", at+"icon/outline", at+"icon/filled")
		}
		for _, v := range []string{"filled", "outlined", "soft"} {
			b := at + "button/" + v + "/"
			distinct("button states", b+"default", b+"hover", b+"active", b+"focus", b+"disabled")
		}
		distinct("underlined link states", at+"link/underlined/default", at+"link/underlined/focus", at+"link/underlined/disabled")
		distinct("colour link states", at+"link/colour/default", at+"link/colour/hover", at+"link/colour/focus", at+"link/colour/disabled")
		distinct("field states", at+"field/default/control", at+"field/focus/control", at+"field/error/control", at+"field/disabled/control")
		distinct("navigation links", at+"navigation/left/link", at+"navigation/left/current", at+"navigation/left/focus")
	}
	if got.Seen["light/390/button/filled/default"]["product"]["background-color"] == got.Seen["dark/390/button/filled/default"]["product"]["background-color"] {
		t.Error("the dark mode draws the filled button as the light one")
	}
}

// referenceIcons are the company's icons that the reference page shows, by name; none before the company chose a set.
func referenceIcons(t *testing.T, page string) []string {
	t.Helper()
	b, err := os.ReadFile(page)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, m := range regexp.MustCompile(`class="ds-icon" data-icon="([a-z0-9-]+)"`).FindAllStringSubmatch(string(b), -1) {
		names = append(names, m[1])
	}
	return names
}
