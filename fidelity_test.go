package midgard

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/ouroboric-dev/gungnir/schema"
)

// The fidelity check (UI-T05, spec §9.5): a headless browser draws the product's /styleguide and the design input's
// reference page and compares the computed styles of each base component and state. It runs at the merge gate, as a
// part of the acceptance run of a pointer move (accept-e2e.sh), and as web-fidelity.sh in a leaf.

// nodeStub is a folder with a "node" that logs a call of the fidelity probe, writes the findings the test gives it
// (STUB_FIDELITY_FINDINGS, a file) and exits as STUB_FIDELITY_EXIT says. Every other call is the real node's.
func nodeStub(t *testing.T, bin string) {
	t.Helper()
	real, err := exec.LookPath("node")
	if err != nil {
		t.Fatal("node is needed")
	}
	stub(t, bin, "node", `case "$1" in
  */lib/fidelity.mjs)
    echo "fidelity $2" >> "`+bin+`/calls.log"
    [ -z "$STUB_FIDELITY_FINDINGS" ] || { cat "$STUB_FIDELITY_FINDINGS"; cat "$STUB_FIDELITY_FINDINGS" > "$3"; }
    exit "${STUB_FIDELITY_EXIT:-0}" ;;
esac
exec '`+real+`' "$@"
`)
}

// fidelityLeaf is what the checks need of a web leaf with a design input, for the tests with stand-ins for the tools.
func fidelityLeaf() map[string]string {
	return map[string]string{"package.json": "{}", ".gitignore": "node_modules/\nsrc/theme.css\n", "theme.mjs": "", "src/.keep": "",
		"design/tokens.css": "", "design/fonts.css": ""}
}

func TestFidelityBuildsWithTheBakedToolsAndWritesAFailureForEachDifference(t *testing.T) {
	t.Parallel()
	conv := converterBin(t)
	lines := []string{"fidelity: button filled, state hover, light mode, 390px wide: filter: expected a, found b",
		"fidelity: card bordered, state default, dark mode, 820px wide: padding-top: expected c, found d"}
	findings := filepath.Join(t.TempDir(), "findings")
	if err := os.WriteFile(findings, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		env   []string
		pass  bool
		kinds string
		want  []string
	}{
		"pass":                    {nil, true, "", nil},
		"differences":             {[]string{"STUB_FIDELITY_FINDINGS=" + findings, "STUB_FIDELITY_EXIT=1"}, false, "test", lines},
		"the comparison broke":    {[]string{"STUB_FIDELITY_EXIT=2"}, false, "other", []string{"the comparison could not run"}},
		"exit 0 is not a finding": {[]string{"STUB_FIDELITY_EXIT=0"}, true, "", nil},
	} {
		t.Run(name, func(t *testing.T) {
			bin := t.TempDir()
			webTools(t, bin, map[string]string{"vite": ""})
			nodeStub(t, bin)
			dir := repo(t, fidelityLeaf())
			result := filepath.Join(t.TempDir(), "r.json")
			env := append([]string{"YGG_CHECK_RESULT=" + result, "PATH=" + conv + ":" + bin + ":" + os.Getenv("PATH")}, c.env...)
			code, out := script(t, dir, "", "web-fidelity.sh", env...)
			if (code == 0) != c.pass {
				t.Fatalf("exit %d, want pass=%v\n%s", code, c.pass, out)
			}
			got := calls(bin)
			want := "npm ci --ignore-scripts --no-audit --no-fund\nvite build --config .ygg-vite.config.ts\nfidelity "
			if !strings.HasPrefix(got, want) {
				t.Errorf("calls = %q: install, build with the baked config, compare", got)
			}
			if st := git(t, dir, "status", "--porcelain"); st != "" {
				t.Errorf("the check left the leaf changed:\n%s", st)
			}
			b, err := os.ReadFile(result)
			if err != nil {
				t.Fatalf("no result: %v\n%s", err, out)
			}
			r, err := schema.Decode[schema.CheckResult](schema.ContractCheck, b)
			if err != nil {
				t.Fatalf("not a valid ygg.check/v1: %v\n%s", err, b)
			}
			if r.Check != "fidelity" || r.Passed != c.pass {
				t.Errorf("result: %s", b)
			}
			if c.pass {
				return
			}
			if len(r.Failures) != len(c.want) {
				t.Fatalf("%d failures, want %d:\n%s", len(r.Failures), len(c.want), b)
			}
			for i, f := range r.Failures {
				if string(f.Kind) != c.kinds || !strings.Contains(f.Message, c.want[i]) {
					t.Errorf("failure %d = %s %q, want %s with %q", i, f.Kind, f.Message, c.kinds, c.want[i])
				}
			}
		})
	}
}

// A task cannot turn the check off from inside the leaf: it is refused a change to a file the checks rely on, a
// leaf with the template's theme and no design input fails, and only a leaf that has neither (made from a template
// without a theme) has nothing to compare.
func TestFidelityFailsClosed(t *testing.T) {
	t.Parallel()
	run := func(t *testing.T, dir string) (int, string, string) {
		t.Helper()
		bin := t.TempDir()
		webTools(t, bin, map[string]string{"vite": ""})
		nodeStub(t, bin)
		code, out := script(t, dir, bin, "web-fidelity.sh")
		return code, out, calls(bin)
	}
	noInput := map[string]string{"package.json": "{}", ".gitignore": "node_modules/\n", "theme.mjs": ""}
	if code, out, got := run(t, repo(t, noInput)); code == 0 || !strings.Contains(out, "design/ is missing") || strings.Contains(got, "fidelity ") {
		t.Errorf("a themed leaf with no design/: exit %d, calls %q\n%s", code, got, out)
	}
	old := map[string]string{"package.json": "{}", ".gitignore": "node_modules/\n"}
	if code, out, got := run(t, repo(t, old)); code != 0 || !strings.Contains(out, "nothing to compare") || strings.Contains(got, "fidelity ") {
		t.Errorf("a leaf with no theme and no design/: exit %d, calls %q\n%s", code, got, out)
	}
	dir := repo(t, fidelityLeaf())
	work(t, dir, map[string]string{"theme.mjs": "// mine\n"})
	if code, out, got := run(t, dir); code == 0 || !strings.Contains(out, refusal) || got != "" {
		t.Errorf("a changed theme.mjs: exit %d, calls %q\n%s", code, got, out)
	}
}

// The build runs code of the leaf (a postcss config, say). A reference page that is not the one the check started
// with is a finding: the product cannot write what it is compared with while it is built.
func TestFidelityRefusesAReferenceTheBuildRewrote(t *testing.T) {
	t.Parallel()
	needPython(t)
	rewrite := `[ "$1" != build ] || { mkdir -p dist; echo "<html></html>" > dist/index.html; echo "mine" > design/reference/playground.html; }` + "\n"
	for _, c := range []struct{ rung, prefix string }{{"web-fidelity.sh", ""}, {"accept-e2e.sh", "repos/web/"}} {
		for name, before := range map[string]string{"rewritten": "<html>theirs</html>\n", "made": ""} {
			bin := t.TempDir()
			stub(t, bin, "prism", serve("--port"))
			tools := webE2ETools(bin)
			tools["vite"] = rewrite + tools["vite"]
			webTools(t, bin, tools)
			files := map[string]string{}
			for f, body := range fidelityLeaf() {
				files[c.prefix+f] = body
			}
			files[c.prefix+"design/reference/.keep"] = ""
			if before != "" {
				files[c.prefix+"design/reference/playground.html"] = before
			}
			var shape []string
			if c.prefix != "" { // a project of this website alone
				shape = alone
			}
			code, out := shaped(t, repo(t, files), bin, c.rung, shape, "YGG_API_PORT="+strconv.Itoa(freePort(t)), "YGG_APP_PORT="+strconv.Itoa(freePort(t)), "YGG_E2E_WAIT=5")
			if code == 0 || !strings.Contains(out, "design/reference/playground.html changed while the leaf was built") || strings.Contains(calls(bin), "playwright ") {
				t.Errorf("%s, %s: exit %d, calls %q\n%s", c.rung, name, code, calls(bin), out)
			}
		}
	}
}

// At the merge gate: the acceptance run of a pointer move compares before any of the leaf's own specs run (they are
// the leaf's code, and could rewrite the bundle), and fails when the product differs.
func TestAcceptanceComparesTheStyleguideBeforeTheLeafsSpecs(t *testing.T) {
	t.Parallel()
	needPython(t)
	run := func(t *testing.T, files map[string]string, env ...string) (int, string, string) {
		t.Helper()
		bin := t.TempDir()
		stub(t, bin, "prism", serve("--port"))
		webTools(t, bin, webE2ETools(bin))
		nodeStub(t, bin)
		web := map[string]string{}
		for name, body := range files {
			web["repos/web/"+name] = body
		}
		env = append([]string{"YGG_API_PORT=" + strconv.Itoa(freePort(t)), "YGG_APP_PORT=" + strconv.Itoa(freePort(t)), "YGG_E2E_WAIT=5"}, env...)
		code, out := shaped(t, leaf(t, web), bin, "accept-e2e.sh", alone, env...)
		return code, out, calls(bin)
	}
	code, out, got := run(t, fidelityLeaf())
	built, compared, specs := strings.Index(got, "vite build"), strings.Index(got, "fidelity "), strings.Index(got, "playwright ")
	if code != 0 || built < 0 || compared < built || specs < compared {
		t.Errorf("exit %d, want build, compare, specs: %q\n%s", code, got, out)
	}
	if code, out, got := run(t, fidelityLeaf(), "STUB_FIDELITY_EXIT=1"); code == 0 || strings.Contains(got, "playwright ") {
		t.Errorf("a product that differs: exit %d, calls %q\n%s", code, got, out)
	}
	files := fidelityLeaf()
	delete(files, "design/tokens.css")
	delete(files, "design/fonts.css")
	if code, out, got := run(t, files); code == 0 || !strings.Contains(out, "design/ is missing") || strings.Contains(got, "playwright ") {
		t.Errorf("a themed leaf with no design/: exit %d, calls %q\n%s", code, got, out)
	}
}

// fidelityRun runs web-fidelity.sh, with its real tools and a real browser, on a scaffolded leaf. The image has its
// browser library beside the checks; here it is the leaf's own. Without a browser the test skips, as the other browser
// tests do.
func fidelityRun(t *testing.T, dir string, env ...string) (int, string) {
	t.Helper()
	env = append(env, "YGG_PLAYWRIGHT="+filepath.Join(dir, "node_modules", "playwright"))
	code, out := script(t, dir, "", "web-fidelity.sh", env...)
	needBrowser(t, code, out)
	return code, out
}

// probeRun compares a leaf that is already built, as web-fidelity.sh does after its build.
func probeRun(t *testing.T, dir string) (int, string) {
	t.Helper()
	probe, err := filepath.Abs(filepath.Join("devcontainer", "checks", "lib", "fidelity.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("node", probe, dir, filepath.Join(t.TempDir(), "findings"))
	cmd.Env = append(os.Environ(), "YGG_PLAYWRIGHT="+filepath.Join(dir, "node_modules", "playwright"))
	out, err := cmd.CombinedOutput()
	if ee, ok := err.(*exec.ExitError); ok {
		needBrowser(t, ee.ExitCode(), string(out))
		return ee.ExitCode(), string(out)
	}
	if err != nil {
		t.Fatal(err)
	}
	return 0, string(out)
}

func needBrowser(t *testing.T, code int, out string) {
	t.Helper()
	if code != 0 && strings.Contains(out, "fidelity: no browser") && os.Getenv("YGG_REQUIRE_BROWSER") == "" {
		t.Skipf("no browser for the template's Playwright (set YGG_REQUIRE_BROWSER to fail instead): %.300s", out)
	}
}

func edit(t *testing.T, dir, name, old, new string) {
	t.Helper()
	s := readInput(t, dir, name)
	changed := strings.Replace(s, old, new, 1)
	if changed == s {
		t.Fatalf("%s no longer holds %q", name, old)
	}
	if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The template's styleguide is what each fixture's reference page draws. The reference is only drawn: its scripts do
// not run and it loads nothing.
func TestFidelityPassesOnTheTemplate(t *testing.T) {
	t.Parallel()
	for _, input := range designInputs {
		t.Run(filepath.Base(input), func(t *testing.T) {
			dir := scaffolded(t, input)
			code, out := fidelityRun(t, dir)
			if code != 0 || !regexp.MustCompile(`fidelity: \d{3,} comparisons .* no difference`).MatchString(out) {
				t.Fatalf("exit %d\n%.6000s", code, out)
			}
			if st := git(t, dir, "status", "--porcelain"); st != "" {
				t.Errorf("the check left the leaf changed:\n%s", st)
			}
			if input != designInputs[0] {
				return
			}
			// A script in the reference that would redraw it, and a stylesheet from elsewhere, change nothing.
			page := "design/reference/playground.html"
			original := readInput(t, dir, page)
			edit(t, dir, page, "</body>", `<script>for (const e of document.querySelectorAll(".ds-btn")) e.style.padding = "40px";</script><link rel="stylesheet" href="http://elsewhere.invalid/x.css"></body>`)
			if code, out := probeRun(t, dir); code != 0 {
				t.Errorf("a scripted reference: exit %d\n%.3000s", code, out)
			}
			// A reference that lacks a specimen is a finding, not a pass.
			edit(t, dir, page, `<div class="ds-card" data-variant="raised">`, `<div class="ds-card" data-variant="gone">`)
			if code, out := probeRun(t, dir); code != 1 || !strings.Contains(out, "fidelity: card raised, state default, light mode, 390px wide: the reference page has no such specimen") {
				t.Errorf("a reference with no raised card: exit %d\n%.3000s", code, out)
			}
			// So is a reference made before the layout classes: it is made again with the brand tools.
			edit(t, dir, page, `<main class="ds-page">`, `<main>`)
			if code, out := probeRun(t, dir); code != 1 || !strings.Contains(out, "fidelity: page, state default, light mode, 390px wide: the reference page has no such specimen: expected main.ds-page") {
				t.Errorf("a reference with no page frame: exit %d\n%.3000s", code, out)
			}
			// A logo is the design input's own file too: one that is a link is a finding, not a logo left unchecked.
			dark := filepath.Join(dir, "design", "logo", "logo-dark.svg")
			if err := os.Remove(dark); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("logo.svg", dark); err != nil {
				t.Fatal(err)
			}
			if code, out := probeRun(t, dir); code != 1 || !strings.Contains(out, "fidelity: design/logo/logo-dark.svg is not a file of the design input") {
				t.Errorf("a linked logo: exit %d\n%.3000s", code, out)
			}
			// The reference is the design input's own file, not a link to one the product holds.
			elsewhere := filepath.Join(dir, "src", "reference.html")
			if err := os.WriteFile(elsewhere, []byte(original), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(filepath.Join(dir, filepath.FromSlash(page))); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(elsewhere, filepath.Join(dir, filepath.FromSlash(page))); err != nil {
				t.Fatal(err)
			}
			if code, out := probeRun(t, dir); code == 0 || !strings.Contains(out, "design/reference/playground.html is not a file of the design input") {
				t.Errorf("a linked reference: exit %d\n%.3000s", code, out)
			}
			if err := os.Remove(filepath.Join(dir, filepath.FromSlash(page))); err != nil {
				t.Fatal(err)
			}
			if code, out := probeRun(t, dir); code == 0 || !strings.Contains(out, "design/reference/playground.html") {
				t.Errorf("no reference: exit %d\n%.3000s", code, out)
			}
		})
	}
}

// drifts are rules added to the product's recipes, one for each family of properties the check compares, each on
// specimens of its own. The finding each must give names the component, the state, a mode, a width and the property.
var drifts = []struct {
	family, css, component, state, property string
}{
	{"colour", `.ui-message[data-variant="tint"][data-tone="ok"] { color: rgb(1, 2, 3); }`, "message tint ok", "default", "color"},
	{"background", `.ui-card[data-variant="surface"] { background-color: rgb(4, 5, 6); }`, "card surface", "default", "background-color"},
	{"background image", `.ui-message[data-variant="tint"][data-tone="crit"] { background-image: linear-gradient(red, blue); }`, "message tint crit", "default", "background-image"},
	{"border", `.ui-card[data-variant="bordered"] { border-right-color: rgb(7, 8, 9); }`, "card bordered", "default", "border-right-color"},
	{"radius", `.ui-card[data-variant="raised"] { border-bottom-right-radius: 31px; }`, "card raised", "default", "border-bottom-right-radius"},
	{"shadow", `.ui-image[data-variant="framed"] { box-shadow: none; }`, "image framed", "default", "box-shadow"},
	{"font family", `.ui-card[data-variant="surface"] [data-part="title"] { font-family: monospace; }`, "card surface title", "default", "font-family"},
	{"font size", `.ui-message[data-variant="bar"][data-tone="warn"] { font-size: 31px; }`, "message bar warn", "default", "font-size"},
	{"font weight", `.ui-card[data-variant="bordered"] [data-part="title"] { font-weight: 100; }`, "card bordered title", "default", "font-weight"},
	{"line height", `.ui-message[data-variant="tint"][data-tone="warn"] { line-height: 3; }`, "message tint warn", "default", "line-height"},
	{"padding", `.ui-card[data-variant="raised"] [data-part="title"] { padding-left: 13px; }`, "card raised title", "default", "padding-left"},
	{"gap", `.ui-card[data-variant="raised"] { row-gap: 17px; }`, "card raised", "default", "row-gap"},
	{"outline", `.ui-button[data-variant="soft"]:focus-visible { outline-width: 7px; }`, "button soft", "focus (real pseudo-class)", "outline-width"},
	{"min-height", `.ui-button[data-variant="outlined"][data-state="default"] { min-height: 99px; }`, "button outlined", "default", "min-height"},
	{"transition", `.ui-button[data-variant="filled"][data-state="default"] { transition-duration: 7s; }`, "button filled", "default", "transition-duration"},
	{"animation", "@keyframes ygg-drift { to { margin: 0; } } .ui-image[data-variant=\"rounded\"] { animation: ygg-drift 3s infinite; }", "image rounded", "default", "animation-duration"},
	{"state drawn", `.ui-button[data-variant="filled"][data-state="hover"] { filter: brightness(0.5); }`, "button filled", "hover", "filter"},
	{"real hover", `.ui-link[data-variant="colour"]:hover { color: rgb(10, 11, 12); }`, "link colour", "hover (real pseudo-class)", "color"},
	{"navigation press", `.ui-navigation[data-variant="centre"] [data-part="link"][data-state="active"] { transform: none; }`, "navigation centre link", "active", "transform"},
	{"current link hover", `.ui-navigation[data-variant="centre"] a[aria-current="page"]:hover { filter: none; }`, "navigation centre current link", "hover (real pseudo-class)", "filter"},
	{"real disabled", `.ui-link[data-variant="underlined"][data-state="default"][aria-disabled="true"] { opacity: 0.9; }`, "link underlined", "disabled (real attribute)", "opacity"},
	{"real error", `.ui-field [data-part="control"][aria-invalid="true"]:not(.ui-field[data-state="error"] *) { border-top-color: rgb(13, 14, 15); }`, "field control", "error (real attribute)", "border-top-color"},
	{"placeholder", `.ui-field [data-part="control"]::placeholder { color: rgb(16, 17, 18); }`, "field placeholder", "default", "color"},
	{"label", `.ui-field label { color: rgb(19, 20, 21); }`, "field label", "default", "color"},
	// The first fixture has an icon set, so its icons are compared by name (B-399).
	{"icon", `.ui-icon[data-icon="check"] { color: rgb(22, 23, 24); }`, "icon check", "default", "color"},
	// The layout classes and the checkbox in a field (UI-Q07): compared with the reference's own, which the check puts
	// in the same state (data-width, data-gap, the control's type).
	{"page frame", `.ds-page { padding-left: 3px; }`, "page", "default", "padding-left"},
	{"narrow page", `.ds-page[data-width="narrow"] { max-width: 99rem; }`, "page", "narrow", "max-width"},
	{"page rhythm", `.ds-page > section + section { margin-top: 5px; }`, "page section", "default", "margin-top"},
	{"default gap", `.ds-grid:not([data-gap]) { row-gap: 5px; }`, "grid", "default", "row-gap"},
	{"gap step", `.ds-row[data-gap="2"] { column-gap: 5px; }`, "row", "gap 2", "column-gap"},
	{"stack", `.ds-stack[data-gap="7"] { display: block; }`, "stack", "gap 7", "display"},
	{"lone link", `section[aria-label="Layout"] .ds-row > a { min-height: 0; }`, "row link", "default", "min-height"},
	{"checkbox", `.ui-field [data-part="control"][type="checkbox"] { height: 44px; }`, "field checkbox control", "default", "height"},
	{"radio row", `.ui-field:has(> [type="radio"]) { display: grid; }`, "field radio", "default", "display"},
	{"hidden", `.ui-message[data-variant="bar"][data-tone="crit"] { display: none; }`, "message bar crit", "default", "specimen"},
	{"see-through", `.ui-message[data-variant="bar"][data-tone="ok"] { opacity: 0; }`, "message bar ok", "default", "specimen"},
	{"off the page", `.ui-icon[data-icon="star"] { position: absolute; left: -9999px; }`, "icon star", "default", "specimen"},
}

// A product that differs from the reference fails, with a finding for each difference. The product's own script
// cannot answer for the browser, and a specimen hidden or left out is a finding.
func TestFidelityReportsEveryDrift(t *testing.T) {
	t.Parallel()
	dir := scaffolded(t, designInputs[0])
	var css strings.Builder
	for _, d := range drifts {
		css.WriteString("\n" + d.css + "\n")
	}
	// Only in one mode, and only at one width.
	css.WriteString("@media (prefers-color-scheme: dark) { .ui-image[data-variant=\"borderless\"] { border-top-left-radius: 9px; } }\n")
	css.WriteString("@media (min-width: 800px) and (max-width: 900px) { .ui-navigation[data-variant=\"left\"] { column-gap: 41px; } }\n")
	// In index.css, which a task may change (recipes.css is protected): its rules, in no layer, beat the recipes'.
	index := readInput(t, dir, "src/index.css")
	if err := os.WriteFile(filepath.Join(dir, "src", "index.css"), []byte(index+css.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	// A state left out of the styleguide.
	edit(t, dir, "src/routes/styleguide.tsx", `const fieldStates = ["default", "focus", "error", "disabled"] as const;`, `const fieldStates = ["default", "focus", "disabled"] as const;
export const kept: string = "error";`)
	edit(t, dir, "src/routes/styleguide.tsx", `error={state === "error" ?`, `error={String(state) === "error" ?`)
	// A second specimen after a good one is looked at too.
	edit(t, dir, "src/routes/styleguide.tsx", `<Section name="Icons">`, `<Message variant="tint" tone="ok" data-state="default" style={{ paddingTop: 23 }}>
        Again.
      </Message>
      <Section name="Icons">`)
	// The logo shows the light file in dark mode too.
	edit(t, dir, "src/components/ui/logo.tsx", `src={files.dark}`, `src={files.light}`)
	// The product's script lies about every style and finds no element.
	main := readInput(t, dir, "src/main.tsx")
	lie := "window.getComputedStyle = () => ({ getPropertyValue: () => \"\" }) as unknown as CSSStyleDeclaration;\nElement.prototype.getAnimations = () => [];\n"
	if err := os.WriteFile(filepath.Join(dir, "src", "main.tsx"), []byte(main+lie), 0o644); err != nil {
		t.Fatal(err)
	}
	conv := converterBin(t)
	result := filepath.Join(t.TempDir(), "r.json")
	code, out := fidelityRun(t, dir, "YGG_CHECK_RESULT="+result, "PATH="+conv+":"+os.Getenv("PATH"))
	if code == 0 {
		t.Fatalf("a drifted product passed\n%.6000s", out)
	}
	var found []string
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "fidelity: ") && strings.Contains(line, " mode, ") {
			found = append(found, line)
		}
	}
	line := func(component, state, mode, width, property string) string {
		return "fidelity: " + component + ", state " + state + ", " + mode + " mode, " + width + "px wide: " + property + ": expected "
	}
	has := func(prefix string) bool {
		return slices.ContainsFunc(found, func(l string) bool { return strings.HasPrefix(l, prefix) && strings.Contains(l, ", found ") })
	}
	for _, d := range drifts {
		t.Run(d.family, func(t *testing.T) {
			for _, mode := range []string{"light", "dark"} {
				for _, width := range []string{"390", "820", "1280"} {
					if want := line(d.component, d.state, mode, width, d.property); !has(want) {
						t.Errorf("no finding %q", want)
					}
				}
			}
		})
	}
	t.Run("one mode and one width", func(t *testing.T) {
		for _, mode := range []string{"light", "dark"} {
			for _, width := range []string{"390", "820", "1280"} {
				if got := has(line("image borderless", "default", mode, width, "border-top-left-radius")); got != (mode == "dark") {
					t.Errorf("the radius at %s %s: found %v", mode, width, got)
				}
				if got := has(line("navigation left", "default", mode, width, "column-gap")); got != (width == "820") {
					t.Errorf("the gap at %s %s: found %v", mode, width, got)
				}
			}
		}
	})
	t.Run("expected and found", func(t *testing.T) {
		want := line("card surface", "default", "light", "390", "background-color") + rgb(t, loadDesignTokens(t, designInputs[0]).Light["surface"]) + ", found rgb(4, 5, 6)"
		if !slices.Contains(found, want) {
			t.Errorf("no finding %q", want)
		}
	})
	t.Run("left out", func(t *testing.T) {
		if !has(line("field control", "error", "light", "390", "specimen")) {
			t.Error("no finding for the error state the styleguide left out")
		}
	})
	t.Run("a second specimen", func(t *testing.T) {
		if !has(line("message tint ok", "default", "light", "390", "padding-top")) {
			t.Error("no finding for the second message")
		}
	})
	// The logo of the mode: the picture shown is the design input's file of that mode, for the reader's mode and for
	// the one the page sets. The broken logo is right in light mode only.
	t.Run("the logo of the mode", func(t *testing.T) {
		wrong := "picture: expected design/logo/logo-dark.svg, found design/logo/logo.svg"
		for _, width := range []string{"390", "820", "1280"} {
			for line, want := range map[string]bool{
				"fidelity: logo, state default, dark mode, " + width + "px wide: " + wrong:                                                                     true,
				"fidelity: logo, state data-theme dark, light mode, " + width + "px wide: " + wrong:                                                            true,
				"fidelity: mark, state default, dark mode, " + width + "px wide: " + "picture: expected design/logo/mark-dark.svg, found design/logo/mark.svg": true,
			} {
				if slices.Contains(found, line) != want {
					t.Errorf("finding %q: %v, want %v", line, !want, want)
				}
			}
			for _, right := range []string{"fidelity: logo, state default, light mode, " + width, "fidelity: logo, state data-theme light, dark mode, " + width} {
				if slices.ContainsFunc(found, func(l string) bool { return strings.HasPrefix(l, right) }) {
					t.Errorf("a finding on the logo where it shows the light file in light mode: %s", right)
				}
			}
		}
	})
	t.Run("nothing else", func(t *testing.T) {
		// A radio button's row drawn as a grid stretches the radio button too.
		touched := map[string]bool{"logo": true, "mark": true, "field radio control": true, "message tint ok": true, "image borderless": true, "navigation left": true, "field": true, "field label": true, "field control": true, "field error": true, "field placeholder": true}
		for _, d := range drifts {
			touched[d.component] = true
		}
		for _, l := range found {
			component, _, _ := strings.Cut(strings.TrimPrefix(l, "fidelity: "), ", state ")
			if !touched[component] {
				t.Errorf("a finding on a component no drift touched: %s", l)
			}
		}
	})
	t.Run("the typed result", func(t *testing.T) {
		b, err := os.ReadFile(result)
		if err != nil {
			t.Fatal(err)
		}
		r, err := schema.Decode[schema.CheckResult](schema.ContractCheck, b)
		if err != nil {
			t.Fatalf("%v\n%.2000s", err, b)
		}
		// More differences than a result takes: the first of each kind come first, and the last line says how many
		// more the log has.
		if r.Passed || len(r.Failures) != 100 || len(found) <= 100 {
			t.Fatalf("passed %v, %d failures for %d findings", r.Passed, len(r.Failures), len(found))
		}
		if last := r.Failures[99].Message; !strings.Contains(last, strconv.Itoa(len(found)-99)+" more") {
			t.Errorf("the last failure is %q", last)
		}
		var all strings.Builder
		for _, f := range r.Failures {
			all.WriteString(f.Message + "\n")
		}
		for _, d := range drifts {
			if !strings.Contains(all.String(), "fidelity: "+d.component+", state "+d.state+", ") {
				t.Errorf("the result holds no finding of the %s drift", d.family)
			}
		}
	})
}

// In the image the factory's copy of node comes first on PATH, with no packages beside it: the check takes its browser
// library from the a11y project baked beside the checks, as the accessibility check does. No YGG_PLAYWRIGHT here.
func TestFidelityFindsItsBrowserAsTheImageBakesIt(t *testing.T) {
	t.Parallel()
	check := filepath.Join(filepath.Dir(a11yImage(t)), "web-fidelity.sh")
	dir := scaffolded(t, designInputs[0])
	code, out := runScript(t, check, dir, "", "YGG_PLAYWRIGHT=")
	if strings.Contains(out, "Cannot find module") {
		t.Fatalf("exit %d: the check does not find the baked library\n%.3000s", code, out)
	}
	needBrowser(t, code, out)
	if code != 0 || !strings.Contains(out, "no difference") {
		t.Errorf("exit %d\n%.6000s", code, out)
	}
}
