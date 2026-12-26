package midgard

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The theme (UI-T02, spec §9.4): a leaf's theme comes from its design input at design/, which Odin commits on top
// of the template. These tests give a copy of the template a fixture input after it is scaffolded.

// addDesign copies the fixture design input src into the leaf's design/, as Odin does.
func addDesign(t *testing.T, leafDir, src string) {
	t.Helper()
	if err := os.CopyFS(filepath.Join(leafDir, "design"), os.DirFS(src)); err != nil {
		t.Fatal(err)
	}
}

// scaffolded is a copy of the web template after ./init.sh, committed on main, with the design input src committed
// on top of it.
func scaffolded(t *testing.T, src string) string {
	t.Helper()
	dir := copyTemplate(t, "web")
	needPackages(t, dir)
	if out, err := inDir(t, dir, "./init.sh"); err != nil {
		t.Fatalf("init.sh: %v\n%s", err, out)
	}
	git(t, dir, "init", "-q", "-b", "main")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "template")
	addDesign(t, dir, src)
	git(t, dir, "add", "-f", "--", "design")
	git(t, dir, "commit", "-q", "-m", "design input")
	return dir
}

// squeeze lowers CSS and takes out its spaces and quotes, so a minified rule and a written one compare equal.
func squeeze(css string) string {
	return strings.NewReplacer(" ", "", "\n", "", "\t", "", `"`, "", "'", "").Replace(strings.ToLower(css))
}

func builtCSS(t *testing.T, dir string) string {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(dir, "dist", "assets", "*.css"))
	if len(files) == 0 {
		t.Fatal("the build wrote no stylesheet")
	}
	var all strings.Builder
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		all.Write(b)
	}
	return all.String()
}

func TestAScaffoldedProductTakesItsThemeFromTheDesignInput(t *testing.T) {
	t.Parallel()
	for _, input := range designInputs {
		t.Run(filepath.Base(input), func(t *testing.T) {
			tok := loadDesignTokens(t, input)
			dir := scaffolded(t, input)
			for _, script := range []string{"typecheck", "lint", "test", "build"} {
				if out, err := inDir(t, dir, "npm", "run", script); err != nil {
					t.Fatalf("npm run %s with design/: %v\n%s", script, err, out)
				}
			}
			css := builtCSS(t, dir)
			s := squeeze(css)
			for _, k := range []string{"bg", "accent", "accent-text", "on-accent", "text", "surface", "border"} {
				for mode, palette := range map[string]map[string]string{"light": tok.Light, "dark": tok.Dark} {
					want := squeeze("--color-" + k + ":" + palette[k])
					if !strings.Contains(s, want) && !strings.Contains(s, shortHex(want)) {
						t.Errorf("the built CSS lacks the %s --color-%s %s", mode, k, palette[k])
					}
				}
			}
			for _, want := range []string{
				"@media(prefers-color-scheme:dark)", ":root:not([data-theme=light])", ":root[data-theme=dark]",
				"--background:var(--color-bg)", "--foreground:var(--color-text)", "--primary:var(--color-accent)",
				"--primary-foreground:var(--color-on-accent)", "--card:var(--color-surface)", "--border:var(--color-border)",
				"--ring:var(--focus-color)", "--radius:var(--radius-md)", "--muted-foreground:var(--color-muted)",
				"background-color:var(--background)", "font-family:var(--font-body)", "font-family:var(--font-heading)",
				// The utilities the template's own components use resolve to the design's properties.
				"border:1.5pxsolidvar(--color-accent)", "color:var(--color-accent-text)", "border-radius:var(--radius-button)",
				"font-size:var(--text-small)", "min-height:var(--target)",
				// The layout classes, and data-gap for the last step of the input's scale.
				".ds-page{", "max-width:72rem", ".ds-row{", ".ds-grid{", "[data-gap=" + strconv.Itoa(len(tok.Space)) + "]{gap:var(--space-" + strconv.Itoa(len(tok.Space)) + ")}",
			} {
				if !strings.Contains(s, want) {
					t.Errorf("the built CSS lacks %s", want)
				}
			}
			// No stock palette is left, and no reference page of the input was scanned for classes.
			for _, bad := range []string{"--color-neutral", "oklch(", ".ds-btn"} {
				if strings.Contains(s, bad) {
					t.Errorf("the built CSS holds %s", bad)
				}
			}
			for role, f := range tok.Type.Fonts {
				if !strings.Contains(s, squeeze("--font-"+role+":"+f.Family)) {
					t.Errorf("the built CSS does not set --font-%s to %s", role, f.Family)
				}
				if !strings.Contains(s, squeeze("@font-face{font-family:"+f.Family+";")) {
					t.Errorf("the built CSS has no @font-face for %s (%s)", f.Family, role)
				}
			}
			// Every face is served by the product: its url is a file of the bundle with the input's bytes.
			faces := regexp.MustCompile(`url\(["']?([^"')]+)["']?\)`).FindAllStringSubmatch(css, -1)
			served := map[string]bool{}
			for _, m := range faces {
				if !strings.HasPrefix(m[1], "/assets/") {
					t.Errorf("a url of the built CSS is not the product's own file: %.80s", m[1])
					continue
				}
				b, err := os.ReadFile(filepath.Join(dir, "dist", filepath.FromSlash(m[1])))
				if err != nil {
					t.Errorf("the bundle lacks %s: %v", m[1], err)
					continue
				}
				served[string(b)] = true
			}
			woff, _ := fs.Glob(os.DirFS(input), "fonts/*/web/*.woff2")
			for _, name := range woff {
				if !served[readInput(t, input, name)] {
					t.Errorf("the bundle does not serve %s", name)
				}
			}
			// The static rung, with its real tools and baked configs, passes on the leaf as Odin leaves it, and the
			// dependency policy does too.
			if code, out := script(t, dir, "", "web-static.sh"); code != 0 {
				t.Errorf("web-static.sh with design/: exit %d\n%s", code, out)
			}
			checker, err := filepath.Abs(filepath.Join("devcontainer", "checks", "lib", "webdeps.mjs"))
			if err != nil {
				t.Fatal(err)
			}
			if out, err := inDir(t, dir, "node", checker, "check", bakedPath("deps-policy.json")); err != nil {
				t.Errorf("the dependency policy with design/: %v\n%s", err, out)
			}
			// Nothing the builds wrote is left for a checkpoint to commit.
			if st := git(t, dir, "status", "--porcelain"); st != "" {
				t.Errorf("the builds left changes in the leaf:\n%s", st)
			}
		})
	}
}

// shortHex is how a minifier may write #ffffff.
func shortHex(s string) string { return strings.ReplaceAll(s, "#ffffff", "#fff") }

// themeProbe reads, in the product's built home page, what a person sees: the page's colours, the outlined button's
// and the faces, with the reader's setting light or dark and with data-theme forcing each.
const themeProbe = `import { chromium } from "@playwright/test";
let browser;
try {
  browser = await chromium.launch();
} catch (e) {
  console.error(String(e));
  process.exit(3);
}
const out = {};
for (const scheme of ["light", "dark"]) {
  for (const forced of ["", "light", "dark"]) {
    const page = await browser.newPage({ colorScheme: scheme });
    const outside = [];
    page.on("request", (r) => { if (!r.url().startsWith(process.env.APP)) outside.push(r.url()); });
    await page.goto(process.env.APP);
    await page.getByRole("button", { name: "Reload" }).waitFor();
    if (forced) await page.evaluate((f) => { document.documentElement.dataset.theme = f; }, forced);
    await page.waitForTimeout(600);
    out[scheme + "/" + forced] = await page.evaluate(async () => {
      await document.fonts.ready;
      const css = (sel) => getComputedStyle(document.querySelector(sel));
      const loaded = [...document.fonts].filter((f) => f.status === "loaded").map((f) => f.family.replaceAll('"', ""));
      return {
        bg: css("body").backgroundColor, text: css("body").color, body: css("body").fontFamily, heading: css("h1").fontFamily,
        accent: css("button").borderTopColor, accentText: css("button").color, button: css("button").fontFamily,
        loaded: [...new Set(loaded)].sort(),
      };
    });
    out[scheme + "/" + forced].outside = outside;
    await page.close();
  }
}
await browser.close();
console.log(JSON.stringify(out));
`

type seenTheme struct {
	Bg, Text, Body, Heading, Accent, AccentText, Button string
	Loaded, Outside                                     []string
}

func rgb(t *testing.T, hex string) string {
	t.Helper()
	n, err := strconv.ParseUint(strings.TrimPrefix(hex, "#"), 16, 32)
	if err != nil {
		t.Fatal(err)
	}
	return "rgb(" + strconv.Itoa(int(n>>16)) + ", " + strconv.Itoa(int(n>>8&255)) + ", " + strconv.Itoa(int(n&255)) + ")"
}

// The built product in a real browser. It needs the Chromium of the template's Playwright; the product CI's image has
// none, so without it the test skips (YGG_REQUIRE_BROWSER makes that a failure).
func TestAScaffoldedProductShowsTheDesignInABrowser(t *testing.T) {
	t.Parallel()
	pages := map[string]map[string]seenTheme{}
	for _, input := range designInputs {
		tok := loadDesignTokens(t, input)
		dir := scaffolded(t, input)
		if out, err := inDir(t, dir, "npm", "run", "build"); err != nil {
			t.Fatalf("npm run build: %v\n%s", err, out)
		}
		port := strconv.Itoa(freePort(t))
		server := exec.Command("node", "serve.mjs")
		server.Dir = dir
		server.Env = append(os.Environ(), "PORT="+port, "HOST=127.0.0.1", "API_URL=http://127.0.0.1:"+strconv.Itoa(freePort(t)))
		server.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		if err := server.Start(); err != nil {
			t.Fatal(err)
		}
		exited := make(chan error, 1)
		go func() { exited <- server.Wait() }()
		t.Cleanup(func() { stopGroup(server, exited) })
		for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(100 * time.Millisecond) {
			p, _ := strconv.Atoi(port)
			if listening(p) {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("serve.mjs did not answer")
			}
		}
		if err := os.WriteFile(filepath.Join(dir, "probe.mjs"), []byte(themeProbe), 0o644); err != nil {
			t.Fatal(err)
		}
		probe := exec.Command("node", "probe.mjs")
		probe.Dir = dir
		probe.Env = append(os.Environ(), "APP=http://127.0.0.1:"+port+"/")
		var stdout, stderr bytes.Buffer
		probe.Stdout, probe.Stderr = &stdout, &stderr
		if err := probe.Run(); err != nil {
			if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() == 3 && os.Getenv("YGG_REQUIRE_BROWSER") == "" {
				t.Skipf("no browser for the template's Playwright (set YGG_REQUIRE_BROWSER to fail instead): %.300s", stderr.String())
			}
			t.Fatalf("the probe: %v\n%s", err, stderr.String())
		}
		seen := map[string]seenTheme{}
		if err := json.Unmarshal(stdout.Bytes(), &seen); err != nil {
			t.Fatalf("%v: %s", err, stdout.String())
		}
		pages[input] = seen
		for key, got := range seen {
			scheme, forced, _ := strings.Cut(key, "/")
			palette := tok.Light
			if forced == "dark" || forced == "" && scheme == "dark" {
				palette = tok.Dark
			}
			for what, c := range map[string][2]string{
				"background": {got.Bg, rgb(t, palette["bg"])}, "text": {got.Text, rgb(t, palette["text"])},
				"accent": {got.Accent, rgb(t, palette["accent"])}, "accent text": {got.AccentText, rgb(t, palette["accent-text"])},
			} {
				if c[0] != c[1] {
					t.Errorf("%s, reader %s, data-theme %q: %s = %s, want %s", input, scheme, forced, what, c[0], c[1])
				}
			}
			for what, c := range map[string]struct{ got, role string }{"body": {got.Body, "body"}, "heading": {got.Heading, "heading"}, "button": {got.Button, "ui"}} {
				family := tok.Type.Fonts[c.role].Family
				if first, _, _ := strings.Cut(c.got, ","); strings.Trim(first, `"`) != family {
					t.Errorf("%s %s: the %s face is %s, want %s", input, key, what, c.got, family)
				}
				if !slices.Contains(got.Loaded, family) {
					t.Errorf("%s %s: %s did not load (loaded: %v)", input, key, family, got.Loaded)
				}
			}
			if len(got.Outside) != 0 {
				t.Errorf("%s %s: the page asked another server: %v", input, key, got.Outside)
			}
		}
	}
	a, b := pages[designInputs[0]]["light/"], pages[designInputs[1]]["light/"]
	if a.Bg == b.Bg || a.Accent == b.Accent || a.Heading == b.Heading {
		t.Errorf("the second input does not change what is shown: %+v and %+v", a, b)
	}
}

// theme runs the template's generator in dir.
func theme(t *testing.T, dir string) (string, error) {
	t.Helper()
	abs, err := filepath.Abs(filepath.Join("templates", "web", "theme.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	return inDir(t, dir, "node", abs)
}

func themeCSS(t *testing.T, dir string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "src", "theme.css"))
	if err != nil {
		t.Fatalf("no theme: %v", err)
	}
	return string(b)
}

func needNode(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("node"); err != nil {
		if os.Getenv("YGG_REQUIRE_TEMPLATES") != "" {
			t.Fatal("node is not installed")
		}
		t.Skip("node is not installed")
	}
}

func TestTheThemeIsGeneratedFromTheDesignInput(t *testing.T) {
	t.Parallel()
	needNode(t)
	// A leaf with no design input yet (the template as scaffolded) gets a theme with no value in it.
	dir := t.TempDir()
	if out, err := theme(t, dir); err != nil {
		t.Fatalf("no design/: %v\n%s", err, out)
	}
	if css := themeCSS(t, dir); regexp.MustCompile(`#[0-9A-Fa-f]{3,8}\b|@font-face|\dpx|\dms`).MatchString(css) {
		t.Errorf("the theme with no design/ sets a value of its own:\n%s", css)
	} else if strings.Contains(css, "data-gap") {
		t.Errorf("the theme with no design/ names a step of a spacing scale it does not have:\n%s", css)
	}
	// With the input, the breakpoints, the spacing steps and the logo colours are as many as the input has, and each
	// font file is named from where theme.css is.
	addDesign(t, dir, designInputs[1])
	tokens := filepath.Join(dir, "design", "tokens.css")
	b, err := os.ReadFile(tokens)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tokens, append(b, ":root { --color-brand-1: #C2185B; --space-8: 96px; }\n"...), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := theme(t, dir); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	css := themeCSS(t, dir)
	for _, want := range []string{"--breakpoint-sm: 600px;", "--breakpoint-md: 900px;", "--breakpoint-lg: 1200px;",
		"--spacing-s1: var(--space-1);", "--spacing-s8: var(--space-8);", "--color-brand-1: var(--color-brand-1);",
		`url("../design/fonts/figtree/web/Figtree[wght].woff2")`, "--color-bg: #FFFFFF;", "--color-bg: #0F1220;",
		// data-gap takes each step of the input's scale, as its reference/components.css has it.
		`:is(.ds-stack, .ds-row, .ds-grid)[data-gap="1"] { gap: var(--space-1); }`, `:is(.ds-stack, .ds-row, .ds-grid)[data-gap="8"] { gap: var(--space-8); }`} {
		if !strings.Contains(css, want) {
			t.Errorf("theme.css lacks %s", want)
		}
	}
	// What is at theme.css is replaced, not written through.
	victim := filepath.Join(t.TempDir(), "victim")
	if err := os.WriteFile(victim, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	if err := os.Mkdir(filepath.Join(other, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, filepath.Join(other, "src", "theme.css")); err != nil {
		t.Fatal(err)
	}
	if out, err := theme(t, other); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if got, err := os.ReadFile(victim); err != nil || string(got) != "keep" {
		t.Errorf("theme.mjs wrote through a symlink: %q, %v", got, err)
	}
}

// A design input that is there and cannot make the theme stops the build with a message naming what is wrong.
func TestTheThemeRefusesABrokenDesignInput(t *testing.T) {
	t.Parallel()
	needNode(t)
	face := func(url string) string { return "@font-face { font-family: \"X\"; src: url(\"" + url + "\"); }\n" }
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"no tokens.css":      {map[string]string{"design/fonts.css": ""}, "design/tokens.css"},
		"no fonts.css":       {map[string]string{"design/tokens.css": ""}, "design/fonts.css"},
		"no font file":       {map[string]string{"design/tokens.css": "", "design/fonts.css": face("fonts/x.woff2")}, "fonts/x.woff2"},
		"a font elsewhere":   {map[string]string{"design/tokens.css": "", "design/fonts.css": face("https://fonts.example.com/x.woff2")}, "https://fonts.example.com/x.woff2"},
		"a font outside":     {map[string]string{"design/tokens.css": "", "design/fonts.css": face("../package.json"), "package.json": "{}"}, "../package.json"},
		"design is no input": {map[string]string{"design/readme": "x"}, "design/tokens.css"},
	} {
		dir := leaf(t, c.files)
		if out, err := theme(t, dir); err == nil || !strings.Contains(out, c.want) {
			t.Errorf("%s: theme.mjs = %v, want a failure naming %s\n%s", name, err, c.want, out)
		}
	}
}

// The ladder's builds make the theme with the generator baked into the image, before vite runs: never with the
// leaf's own copy, which a task could change.
func TestTheRungsThatBuildGenerateTheThemeWithTheBakedGenerator(t *testing.T) {
	t.Parallel()
	needPython(t)
	files := map[string]string{"package.json": "{}", ".gitignore": "node_modules/\nsrc/theme.css\n", "contracts/api.openapi.yaml": "openapi: 3.1.0\n",
		"theme.mjs":         "import { writeFileSync } from 'node:fs';\nwriteFileSync('src/theme.css', 'THE LEAF OWN');\n",
		"src/.keep":         "",
		"design/tokens.css": ":root { --color-bg: #ABCDEF; }\n", "design/fonts.css": ""}
	seeTheme := func(bin string) map[string]string {
		tools := webE2ETools(bin)
		tools["eslint"] = ""
		tools["vite"] = `[ "$1" != build ] || { echo "built with:"; cat src/theme.css; } >> "` + bin + `/calls.log"` + "\n" + tools["vite"]
		return tools
	}
	for _, rung := range []string{"web-static.sh", "web-e2e.sh"} {
		bin := t.TempDir()
		stub(t, bin, "prism", serve("--port"))
		webTools(t, bin, seeTheme(bin))
		code, out := script(t, repo(t, files), bin, rung, "YGG_MOCK_PORT="+strconv.Itoa(freePort(t)), "YGG_APP_PORT="+strconv.Itoa(freePort(t)), "YGG_E2E_WAIT=5")
		if got := calls(bin); code != 0 || !strings.Contains(got, "--color-bg: #ABCDEF;") || strings.Contains(got, "THE LEAF OWN") {
			t.Errorf("%s: exit %d, calls %q\n%s", rung, code, got, out)
		}
	}
	bin := t.TempDir()
	stub(t, bin, "prism", serve("--port"))
	webTools(t, bin, seeTheme(bin))
	nodeStub(t, bin) // the build here writes no product to compare (fidelity_test.go)
	web := map[string]string{}
	for name, body := range files {
		web["repos/web/"+name] = body
	}
	code, out := shaped(t, leaf(t, web), bin, "accept-e2e.sh", alone, "YGG_API_PORT="+strconv.Itoa(freePort(t)), "YGG_APP_PORT="+strconv.Itoa(freePort(t)), "YGG_E2E_WAIT=5")
	if got := calls(bin); code != 0 || !strings.Contains(got, "--color-bg: #ABCDEF;") || strings.Contains(got, "THE LEAF OWN") {
		t.Errorf("accept-e2e.sh: exit %d, calls %q\n%s", code, got, out)
	}
	// A leaf made from an older template, which has no theme.mjs, gets no theme file it does not ignore, even with
	// the design input the factory gives every UI leaf: a checkpoint would commit it.
	old := repo(t, map[string]string{"package.json": "{}", ".gitignore": "node_modules/\n", "design/tokens.css": "", "design/fonts.css": ""})
	bin = t.TempDir()
	webTools(t, bin, map[string]string{"eslint": "", "tsc": "", "vite": ""})
	if code, out := script(t, old, bin, "web-static.sh"); code != 0 || git(t, old, "status", "--porcelain") != "" {
		t.Errorf("a leaf with no theme.mjs: exit %d, left %q\n%s", code, git(t, old, "status", "--porcelain"), out)
	}
	// A design input the theme cannot be made from fails the rung before anything is built.
	broken := map[string]string{"package.json": "{}", ".gitignore": "node_modules/\n", "theme.mjs": "", "design/fonts.css": ""}
	bin = t.TempDir()
	webTools(t, bin, seeTheme(bin))
	if code, out := script(t, repo(t, broken), bin, "web-static.sh"); code == 0 || !strings.Contains(out, "design/tokens.css") || strings.Contains(calls(bin), "vite build") {
		t.Errorf("a broken design input: exit %d, calls %q\n%s", code, calls(bin), out)
	}
}

// The template sets no theme of its own: no stock palette, no theme file or design input shipped, and every build
// makes the theme first.
func TestTheTemplateSetsNoThemeOfItsOwn(t *testing.T) {
	t.Parallel()
	read := func(name string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join("templates", "web", filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if strings.Contains(read("components.json"), "baseColor") {
		t.Error("components.json still names a baseColor")
	}
	stock := regexp.MustCompile(`\b(bg|text|border|ring|fill|stroke)-(white|black|(slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose)-\d+)\b`)
	err := filepath.WalkDir(filepath.Join("templates", "web", "src"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() == "theme.css" {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if m := stock.FindString(string(b)); m != "" {
			t.Errorf("%s uses the stock class %s", p, m)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(read("src/index.css"), `@import "./theme.css";`) {
		t.Error("src/index.css does not import the generated theme")
	}
	if !slices.Contains(strings.Split(read(".gitignore"), "\n"), "src/theme.css") {
		t.Error(".gitignore does not name src/theme.css")
	}
	var pkg struct{ Scripts map[string]string }
	if err := json.Unmarshal([]byte(read("package.json")), &pkg); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"dev", "build"} {
		if !strings.HasPrefix(pkg.Scripts[name], "node theme.mjs && ") {
			t.Errorf("the %s script is %q; it makes the theme first", name, pkg.Scripts[name])
		}
	}
	if !strings.Contains(read("init.sh"), "node theme.mjs") {
		t.Error("init.sh does not make the theme")
	}
	baked, err := os.ReadFile(bakedPath("theme.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	if string(baked) != read("theme.mjs") {
		t.Error("devcontainer/checks/config/theme.mjs differs from templates/web/theme.mjs; copy one over the other")
	}
}
