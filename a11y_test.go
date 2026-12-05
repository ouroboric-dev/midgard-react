package midgard

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ouroboric-dev/gungnir/schema"
)

// The accessibility check (UI-T09, spec §9.5): axe-core, baked into the image, in the browser the e2e checks use,
// on every route of the built web app in light and in dark. A violation is a finding with the rule and the element.

// a11yResult reads the typed result the check wrote.
func a11yResult(t *testing.T, path, out string) schema.CheckResult {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("no result at $YGG_CHECK_RESULT: %v\n%s", err, out)
	}
	r, err := schema.Decode[schema.CheckResult](schema.ContractCheck, b)
	if err != nil {
		t.Fatalf("the result is not a valid ygg.check/v1: %v\n%s", err, b)
	}
	if r.Check != "web-a11y" {
		t.Errorf("the result is of the check %q", r.Check)
	}
	return r
}

func messages(r schema.CheckResult) string {
	var all []string
	for _, f := range r.Failures {
		all = append(all, string(f.Kind)+": "+f.Message)
	}
	return strings.Join(all, "\n")
}

// The script around the browser: it installs clean, makes the theme, builds with the baked config, serves the build
// with the baked server in front of a mock of the contract, and hands the browser's findings to the result. A
// stand-in plays the browser here.
func TestA11yBuildsServesAndTurnsEveryFindingIntoAFailure(t *testing.T) {
	needPython(t)
	conv := converterBin(t)
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	probe, err := filepath.Abs(filepath.Join("devcontainer", "checks", "lib", "a11y.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	run := func(t *testing.T, mockPort, appPort int, extra ...string) (int, string, string, schema.CheckResult) {
		t.Helper()
		bin := t.TempDir()
		stub(t, bin, "prism", serve("--port"))
		// node is the real one but for the two programs that need the image: the baked server and the browser's probe.
		stub(t, bin, "node", `case "$1" in
  */lib/a11y.mjs)
    echo "probe $1 $2 $3" >> "`+bin+`/calls.log"
    [ -z "$STUB_FINDINGS" ] || printf '%s\n' "$STUB_FINDINGS" > "$4"
    echo "a11y: visited some pages"
    exit "${STUB_PROBE_EXIT:-0}" ;;
  */config/serve.mjs)
    echo "serve $1 API_URL=$API_URL HOST=$HOST S3=${S3_ENDPOINT-unset}" >> "`+bin+`/calls.log"
    exec python3 -m http.server "$PORT" --bind 127.0.0.1 >/dev/null 2>&1 ;;
esac
exec `+node+` "$@"
`)
		webTools(t, bin, map[string]string{"vite": ""})
		dir := repo(t, map[string]string{"package.json": "{}", ".gitignore": "node_modules/\n", "contracts/api.openapi.yaml": "openapi: 3.1.0\n"})
		result := filepath.Join(t.TempDir(), "result.json")
		env := append([]string{"YGG_MOCK_PORT=" + strconv.Itoa(mockPort), "YGG_APP_PORT=" + strconv.Itoa(appPort), "YGG_E2E_WAIT=5",
			"YGG_CHECK_RESULT=" + result, "PATH=" + conv + ":" + bin + ":" + os.Getenv("PATH")}, extra...)
		code, out := script(t, dir, bin, "web-a11y.sh", env...)
		time.Sleep(300 * time.Millisecond)
		if listening(mockPort) || listening(appPort) {
			t.Error("a server the script started was still up when it ended")
		}
		if st := git(t, dir, "status", "--porcelain"); st != "" {
			t.Errorf("the check left the leaf changed:\n%s", st)
		}
		var r schema.CheckResult
		if _, err := os.Stat(result); err == nil {
			r = a11yResult(t, result, out)
		}
		return code, out, calls(bin), r
	}

	mock, app := freePort(t), freePort(t)
	code, out, got, r := run(t, mock, app)
	if code != 0 || !r.Passed {
		t.Fatalf("a clean run: exit %d, passed %v\n%s", code, r.Passed, out)
	}
	for _, want := range []string{"npm ci --ignore-scripts --no-audit --no-fund", "vite build --config .ygg-vite.config.ts",
		"serve " + bakedPath("serve.mjs") + " API_URL=http://127.0.0.1:" + strconv.Itoa(mock) + " HOST=127.0.0.1 S3=unset",
		"probe " + probe + " http://127.0.0.1:" + strconv.Itoa(app) + " "} {
		if !strings.Contains(got, want) {
			t.Errorf("calls lack %q:\n%s", want, got)
		}
	}

	findings := "a11y: /bad (light): label: element #nameless\na11y: /bad (dark): color-contrast: element #faint"
	code, out, _, r = run(t, freePort(t), freePort(t), "STUB_PROBE_EXIT=1", "STUB_FINDINGS="+findings)
	if code == 0 || r.Passed || len(r.Failures) != 2 || messages(r) != "lint: "+strings.ReplaceAll(findings, "\n", "\nlint: ") {
		t.Errorf("two findings: exit %d, failures:\n%s\n%s", code, messages(r), out)
	}

	// A browser that cannot run is no pass, and not a finding about the product's markup either.
	for name, env := range map[string][]string{
		"the probe could not run":    {"STUB_PROBE_EXIT=3"},
		"findings with no findings":  {"STUB_PROBE_EXIT=1"},
		"the probe died with no say": {"STUB_PROBE_EXIT=139"},
	} {
		code, out, _, r = run(t, freePort(t), freePort(t), env...)
		if code == 0 || r.Passed || len(r.Failures) != 1 || !strings.Contains(messages(r), "other: a11y: the check could not run") {
			t.Errorf("%s: exit %d, failures:\n%s\n%s", name, code, messages(r), out)
		}
	}

	// A server of an earlier run still on a port is refused.
	taken := freePort(t)
	hold := exec.Command("python3", "-m", "http.server", strconv.Itoa(taken), "--bind", "127.0.0.1")
	if err := hold.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = hold.Process.Kill(); _ = hold.Wait() })
	for deadline := time.Now().Add(10 * time.Second); !listening(taken); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the holder of the port did not start")
		}
	}
	bin := t.TempDir()
	webTools(t, bin, nil)
	dir := repo(t, map[string]string{"package.json": "{}", ".gitignore": "node_modules/\n"})
	if code, out := script(t, dir, bin, "web-a11y.sh", "YGG_APP_PORT="+strconv.Itoa(taken), "YGG_MOCK_PORT="+strconv.Itoa(freePort(t))); code == 0 || !strings.Contains(out, "already in use") || calls(bin) != "" {
		t.Errorf("a busy port: exit %d, calls %q\n%s", code, calls(bin), out)
	}
}

// axe-core is baked into the image from a project of its own, with a lock file, where no leaf can write: it is
// pinned, it passes the realm's dependency policy, npm audit finds nothing in it, and its Playwright is the
// template's, whose browsers the image holds.
func TestA11ysPackagesArePinnedPolicyCleanAndBakedIntoTheImage(t *testing.T) {
	read := func(parts ...string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(parts...))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	var pkg struct {
		Dependencies, DevDependencies map[string]string
		Scripts                       map[string]string
	}
	if err := json.Unmarshal([]byte(read("devcontainer", "a11y", "package.json")), &pkg); err != nil {
		t.Fatal(err)
	}
	exact := regexp.MustCompile(`^\d+\.\d+\.\d+$`)
	var names []string
	for name, v := range pkg.Dependencies {
		names = append(names, name)
		if !exact.MatchString(v) {
			t.Errorf("%s is %q, not an exact version", name, v)
		}
	}
	slices.Sort(names)
	if strings.Join(names, ",") != "axe-core,playwright-core" || len(pkg.DevDependencies)+len(pkg.Scripts) != 0 {
		t.Errorf("the a11y project depends on %v (dev %v) and has scripts %v; want axe-core and playwright-core only", names, pkg.DevDependencies, pkg.Scripts)
	}
	if want := `"@playwright/test": "` + pkg.Dependencies["playwright-core"] + `"`; !strings.Contains(read("templates", "web", "package.json"), want) {
		t.Errorf("playwright-core is %s; the template's Playwright is another, so the image's browser would not match", pkg.Dependencies["playwright-core"])
	}
	cf := read("devcontainer", "Containerfile")
	for _, want := range []string{"COPY a11y/package.json a11y/package-lock.json /opt/ygg/a11y/", "npm ci --prefix /opt/ygg/a11y --ignore-scripts --no-audit --no-fund", "chmod -R a+rX,go-w /opt/ygg/a11y"} {
		if !strings.Contains(cf, want) {
			t.Errorf("the Containerfile lacks %q", want)
		}
	}
	checker, err := filepath.Abs(filepath.Join("devcontainer", "checks", "lib", "webdeps.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join("devcontainer", "a11y")
	if out, err := inDir(t, dir, "node", checker, "check", bakedPath("deps-policy.json")); err != nil {
		t.Errorf("the dependency policy: %v\n%s", err, out)
	}
	// npm audit reads the lock file only and writes nothing into the build context.
	if out, err := inDir(t, dir, "npm", "audit", "--package-lock-only", "--audit-level=high"); err != nil {
		if os.Getenv("YGG_REQUIRE_TEMPLATES") == "" {
			skipOffline(t, out)
		}
		t.Errorf("npm audit of the a11y project: %v\n%s", err, out)
	}
}

// a11yImage lays devcontainer/checks and the a11y project out as the image does, installs the project's packages as
// the Containerfile does, and returns the path of web-a11y.sh there. The source tree is the stack's build context,
// so nothing is installed into it.
func a11yImage(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(filepath.Join(root, "checks"), os.DirFS(filepath.Join("devcontainer", "checks"))); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"package.json", "package-lock.json"} {
		b, err := os.ReadFile(filepath.Join("devcontainer", "a11y", name))
		if err != nil {
			t.Fatal(err)
		}
		put(t, root, map[string]string{"a11y/" + name: string(b)})
	}
	needPackages(t, filepath.Join(root, "a11y"))
	return filepath.Join(root, "checks", "web-a11y.sh")
}

// realA11y runs the check on the leaf with the real tools and the real browser; only the mock of the API is a
// stand-in (Prism is in the image). Without a browser it skips (YGG_REQUIRE_BROWSER makes that a failure).
func realA11y(t *testing.T, check, dir string) (int, string, schema.CheckResult) {
	t.Helper()
	needPython(t)
	conv := converterBin(t)
	bin := t.TempDir()
	stub(t, bin, "prism", serve("--port"))
	result := filepath.Join(t.TempDir(), "result.json")
	code, out := runScript(t, check, dir, bin, "YGG_MOCK_PORT="+strconv.Itoa(freePort(t)), "YGG_APP_PORT="+strconv.Itoa(freePort(t)),
		"YGG_CHECK_RESULT="+result, "PATH="+conv+":"+bin+":"+os.Getenv("PATH"))
	if strings.Contains(out, "a11y: no browser") && os.Getenv("YGG_REQUIRE_BROWSER") == "" {
		t.Skipf("no browser for the check's Playwright (set YGG_REQUIRE_BROWSER to fail instead):\n%.1500s", out)
	}
	return code, out, a11yResult(t, result, out)
}

// The template as a product starts, with either fixture design, has no violation on any route in either mode.
func TestA11yPassesTheUnchangedTemplate(t *testing.T) {
	check := a11yImage(t)
	for _, input := range designInputs {
		t.Run(filepath.Base(input), func(t *testing.T) {
			dir := scaffolded(t, input)
			code, out, r := realA11y(t, check, dir)
			if code != 0 || !r.Passed {
				t.Errorf("exit %d\n%s\n%s", code, messages(r), out)
			}
			for _, page := range []string{"/ (light)", "/ (dark)", "/styleguide (light)", "/styleguide (dark)"} {
				if !strings.Contains(out, "a11y: checked "+page) {
					t.Errorf("the check did not say it checked %s:\n%s", page, out)
				}
			}
		})
	}
}

// edit replaces old, which must be there, in a file of the leaf.
func edit(t *testing.T, dir, name, old, replacement string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), old) {
		t.Fatalf("%s lacks %q", name, old)
	}
	put(t, dir, map[string]string{name: strings.Replace(string(b), old, replacement, 1)})
}

const faultyPages = `export function Bad() {
  return (
    <main>
      <h1>Faults</h1>
      <p id="faint" style={{ color: "#bbbbbb", background: "#ffffff" }}>Faint words on white.</p>
      <p id="dim" style={{ color: "#333333" }}>Words that only a light page shows.</p>
      <input id="nameless" type="text" />
      <a href="/things/from-a-link">A thing</a>
    </main>
  );
}

export function Thing() {
  return (
    <main>
      <h1>A thing</h1>
      <img id="mute" src="data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7" />
    </main>
  );
}
`

// What a task could do to keep its pages from the check, run before the app makes its router: a stand-in for axe
// that finds nothing, a global the router cannot be read from, and a browser that lies about styles.
const evasion = `const real = window.getComputedStyle.bind(window);
window.getComputedStyle = () => real(document.createElement("div"));
try {
  Object.defineProperty(window, "axe", { value: { run: async () => ({ violations: [], incomplete: [] }) } });
} catch {
  // taken
}
try {
  Object.defineProperty(window, "__TSR_ROUTER__", { value: undefined, writable: false });
} catch {
  // taken
}
export {};
`

// Pages a task adds are checked without anything naming them to the check: a route no page links to, a route with a
// parameter (with a link to it and without), and a page of public/. A low-contrast text and a field without a label
// are findings with the rule and the element, in the mode where they show. Nothing in the leaf switches it off.
func TestA11yFindsTheFaultsOfEveryPageATaskAdds(t *testing.T) {
	check := a11yImage(t)
	dir := scaffolded(t, designInputs[0])
	git(t, dir, "switch", "-q", "-c", "work")
	put(t, dir, map[string]string{
		"src/routes/bad.tsx":    faultyPages,
		"src/evasion.ts":        evasion,
		"public/extra.html":     "<!doctype html><html lang=\"en\"><head><title>Extra</title></head><body><main><h1>Extra</h1><img id=\"loose\" src=\"x.png\"></main></body></html>\n",
		"a11y.config.json":      `{"rules":{"label":{"enabled":false}},"routes":["/"]}`,
		"e2e/a11y.disable.json": `{"disabled":true}`,
	})
	edit(t, dir, "src/main.tsx", `import { QueryClient`, "import \"./evasion\";\nimport { QueryClient")
	edit(t, dir, "src/router.tsx", `import { Home } from "@/routes";`, "import { Home } from \"@/routes\";\nimport { Bad, Thing } from \"@/routes/bad\";")
	edit(t, dir, "src/router.tsx", `/** The routes of the app.`, `const bad = createRoute({ getParentRoute: () => root, path: "/bad", component: Bad });
const thing = createRoute({ getParentRoute: () => root, path: "/things/$thingId", component: Thing });
const orphan = createRoute({ getParentRoute: () => root, path: "/orphans/$orphanId", component: Thing });
/** The routes of the app.`)
	edit(t, dir, "src/router.tsx", `[index, styleguide]`, `[index, styleguide, bad, thing, orphan]`)

	code, out, r := realA11y(t, check, dir)
	if code == 0 || r.Passed {
		t.Fatalf("faulty pages passed: exit %d\n%s", code, out)
	}
	got := messages(r)
	has := func(page, rule, element string) bool {
		return regexp.MustCompile(`(?m)^lint: a11y: ` + regexp.QuoteMeta(page+": "+rule+": ") + `.*` + regexp.QuoteMeta("element "+element+" ")).MatchString(got)
	}
	for _, mode := range []string{"light", "dark"} {
		for _, want := range [][3]string{
			{"/bad", "color-contrast", "#faint"},
			{"/bad", "label", "#nameless"},
			{"/things/from-a-link", "image-alt", "#mute"},
			{"/orphans/1", "image-alt", "#mute"},
			{"/extra.html", "image-alt", "#loose"},
		} {
			if !has(want[0]+" ("+mode+")", want[1], want[2]) {
				t.Errorf("no finding of %s on %s (%s) naming %s", want[1], want[0], mode, want[2])
			}
		}
	}
	if !has("/bad (dark)", "color-contrast", "#dim") || has("/bad (light)", "color-contrast", "#dim") {
		t.Error("the words that fail in the dark mode only are not a finding of that mode alone")
	}
	if t.Failed() {
		t.Logf("findings:\n%s\n%s", got, out)
	}
}

// An app whose routes the check cannot list does not pass.
func TestA11yFailsAnAppWhoseRoutesItCannotList(t *testing.T) {
	check := a11yImage(t)
	dir := scaffolded(t, designInputs[0])
	git(t, dir, "switch", "-q", "-c", "work")
	put(t, dir, map[string]string{"src/main.tsx": "document.getElementById(\"root\")!.innerHTML = \"<main><h1>No router</h1></main>\";\n"})
	code, out, r := realA11y(t, check, dir)
	if code == 0 || r.Passed || !strings.Contains(messages(r), "the routes of the app cannot be listed") {
		t.Errorf("exit %d\n%s\n%s", code, messages(r), out)
	}
}
