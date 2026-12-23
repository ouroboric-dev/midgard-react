package midgard

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"maps"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ouroboric-dev/gungnir/schema"
)

// The scripts of devcontainer/checks are baked into the stack image and run in a leaf. These tests run them
// on small leaves made in a temp dir, with the real go, gofmt and git, and stand-ins for the tools that only
// the image has (golangci-lint, sqlc, oasdiff, vacuum, govulncheck, osv-scanner), which log how they were
// called and exit as the test says.

// leaf writes files (path: body) into a new temp dir and returns it.
func leaf(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	put(t, dir, files)
	return dir
}

func put(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// stubs makes a folder of executables named tools. Each logs "<tool> <args>" to calls.log in the folder and
// exits with the number in the variable STUB_<TOOL>_EXIT (0 when it is unset), after printing STUB_<TOOL>_OUT.
func stubs(t *testing.T, tools ...string) (bin string) {
	t.Helper()
	bin = t.TempDir()
	for _, tool := range tools {
		v := strings.ToUpper(strings.ReplaceAll(tool, "-", "_"))
		body := "#!/bin/sh\necho \"" + tool + " $*\" >> \"$(dirname \"$0\")/calls.log\"\n" +
			"[ -z \"$STUB_" + v + "_OUT\" ] || echo \"$STUB_" + v + "_OUT\"\nexit \"${STUB_" + v + "_EXIT:-0}\"\n"
		if err := os.WriteFile(filepath.Join(bin, tool), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return bin
}

func calls(bin string) string {
	b, _ := os.ReadFile(filepath.Join(bin, "calls.log"))
	return string(b)
}

// script runs devcontainer/checks/name in dir with bin first on PATH and the given extra environment
// (KEY=value), and returns its exit code and its output.
func script(t *testing.T, dir, bin, name string, env ...string) (int, string) {
	t.Helper()
	abs, err := filepath.Abs(filepath.Join("devcontainer", "checks", name))
	if err != nil {
		t.Fatal(err)
	}
	return runScript(t, abs, dir, bin, env...)
}

// runScript runs the script at path abs, as script does.
func runScript(t *testing.T, abs, dir, bin string, env ...string) (int, string) {
	t.Helper()
	cmd := exec.Command("bash", abs)
	cmd.Dir = dir
	// The capture rung writes to a folder of its own in each run, never to the shared /tmp/ygg-captures of the machine.
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=mod", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "YGG_CAPTURES="+filepath.Join(t.TempDir(), "ygg-captures"))
	if bin != "" {
		cmd.Env = append(cmd.Env, "PATH="+bin+":"+os.Getenv("PATH"))
	}
	cmd.Env = append(cmd.Env, env...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode(), out.String()
	}
	if err != nil {
		t.Fatalf("%s: %v", abs, err)
	}
	return 0, out.String()
}

// repo makes a git repo with the given files committed on main, and returns it.
func repo(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := leaf(t, files)
	git(t, dir, "init", "-q", "-b", "main")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "start")
	return dir
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=T", "-c", "user.email=t@example.invalid"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// work puts files on a branch of the repo made from main, committed.
func work(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	git(t, dir, "switch", "-q", "-c", "work")
	put(t, dir, files)
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "work")
}

// stub writes one tool of a stub folder with a body of its own.
func stub(t *testing.T, bin, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestDocsAcceptsDocumentsAndNamesEveryProblemOfTheOthers(t *testing.T) {
	t.Parallel()
	good := "---\ntitle: A\nstatus: draft\ndate: 2026-10-17\n---\n# A\n\nSee [b](b.md) and [the web](https://example.com/x).\n"
	if code, out := script(t, leaf(t, map[string]string{"docs/a.md": good, "docs/b.md": good}), "", "docs.sh"); code != 0 || !strings.Contains(out, "docs: ok") {
		t.Errorf("good documents: exit %d\n%s", code, out)
	}
	code, out := script(t, leaf(t, map[string]string{"docs/a.md": strings.Replace(good, "[b](b.md)", "[gone](gone.md)", 1), "docs/No Plain.md": "# x\n"}), "", "docs.sh")
	if code == 0 || !strings.Contains(out, "points at nothing") || !strings.Contains(out, "file name must be") || !strings.Contains(out, "starts without front matter") {
		t.Errorf("bad documents: exit %d\n%s", code, out)
	}
}

// webTools makes the npm stand-in of the web scripts. "npm ci" does what the real one does: it deletes
// node_modules and installs the tools again, here the stand-ins named in tools (tool: body; an empty body
// logs like stubs does). Whatever the leaf had in node_modules is gone afterwards. Every call is logged to
// calls.log in bin, as "<tool> <args>".
func webTools(t *testing.T, bin string, tools map[string]string) {
	t.Helper()
	install := "rm -rf node_modules\nmkdir -p node_modules/.bin\ntouch node_modules/.keep\n"
	for tool, body := range tools {
		v := strings.ToUpper(strings.ReplaceAll(tool, "-", "_"))
		if body == "" {
			body = "echo \"" + tool + " $*\" >> \"" + bin + "/calls.log\"\n[ -z \"$STUB_" + v + "_OUT\" ] || echo \"$STUB_" + v + "_OUT\"\nexit \"${STUB_" + v + "_EXIT:-0}\"\n"
		}
		install += "cat > node_modules/.bin/" + tool + " <<'EOT'\n#!/bin/sh\n" + body + "EOT\nchmod +x node_modules/.bin/" + tool + "\n"
	}
	stub(t, bin, "npm", "echo \"npm $*\" >> \""+bin+"/calls.log\"\nif [ \"$1\" = ci ]; then\n"+install+"fi\nexit \"${STUB_NPM_EXIT:-0}\"\n")
}

// tamper plants a tool in the leaf's node_modules that passes and says so, as an agent that wants a rung
// green would.
func tamper(t *testing.T, dir string, tools ...string) {
	t.Helper()
	files := map[string]string{"node_modules/planted": "x"}
	for _, tool := range tools {
		files["node_modules/.bin/"+tool] = "#!/bin/sh\necho TAMPERED " + tool + "\nexit 0\n"
	}
	put(t, dir, files)
	for _, tool := range tools {
		if err := os.Chmod(filepath.Join(dir, "node_modules/.bin", tool), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func TestStaticInstallsCleanCallsTheToolsByPathAndStopsAtTheFirstProblem(t *testing.T) {
	t.Parallel()
	tools := map[string]string{"eslint": "", "tsc": "", "vite": ""}
	bin := t.TempDir()
	webTools(t, bin, tools)
	if code, out := script(t, repo(t, map[string]string{"package.json": "{}", ".gitignore": "node_modules/\n"}), bin, "web-static.sh"); code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	want := "npm ci --ignore-scripts --no-audit --no-fund\neslint --no-config-lookup -c .ygg-eslint.config.js .\ntsc --noEmit -p .ygg-tsconfig.json\ntsc --noEmit -p .ygg-tsconfig.json\nvite build --config .ygg-vite.config.ts\n"
	if calls(bin) != want {
		t.Errorf("calls = %q, want %q: install, lint, type-check, build", calls(bin), want)
	}
	// A leaf with packages installed gets them installed again, from nothing: a tool the agent planted in
	// node_modules is not what runs, and the check does not trust the folder.
	bin = t.TempDir()
	webTools(t, bin, tools)
	dir := repo(t, map[string]string{"package.json": "{}", ".gitignore": "node_modules/\n"})
	tamper(t, dir, "eslint", "tsc", "vite")
	code, out := script(t, dir, bin, "web-static.sh", "STUB_ESLINT_EXIT=1")
	if code == 0 || strings.Contains(out, "TAMPERED") || !strings.HasPrefix(calls(bin), "npm ci --ignore-scripts --no-audit --no-fund\n") {
		t.Errorf("a planted node_modules: exit %d, calls %q\n%s", code, calls(bin), out)
	}
	if _, err := os.Stat(filepath.Join(dir, "node_modules/planted")); err == nil {
		t.Error("the planted file survived the install")
	}
	// A failing step ends it: the later ones do not run.
	bin = t.TempDir()
	webTools(t, bin, tools)
	code, out = script(t, repo(t, map[string]string{"package.json": "{}", ".gitignore": "node_modules/\n"}), bin, "web-static.sh", "STUB_TSC_EXIT=2", "STUB_TSC_OUT=src/a.ts(1,1): error TS2322")
	if code == 0 || !strings.Contains(out, "TS2322") || strings.Contains(calls(bin), "vite build") {
		t.Errorf("a type error: exit %d, calls %q\n%s", code, calls(bin), out)
	}
	bin = t.TempDir()
	webTools(t, bin, tools)
	if code, out := script(t, repo(t, map[string]string{"package.json": "{}", ".gitignore": "node_modules/\n", "docs/Bad Name.md": "x"}), bin, "web-static.sh"); code == 0 || !strings.Contains(out, "docs:") {
		t.Errorf("a bad document: exit %d\n%s", code, out)
	}
}

func TestStaticRefusesAChangeToWhatIsNotAToolConfigButTheChecksRelyOn(t *testing.T) {
	t.Parallel()
	pkg := func(scripts, deps string) string {
		return `{"scripts": {` + scripts + `}, "dependencies": {` + deps + `}}`
	}
	start := map[string]string{".gitignore": "node_modules/\n", "package.json": pkg(`"lint": "eslint ."`, `"react": "1.0.0"`), "eslint.config.js": "export default [];\n",
		"tsconfig.json": "{}\n", "vite.config.ts": "export default {};\n", "playwright.config.ts": "export default {};\n", "src/a.ts": "export const a = 1;\n"}
	cases := []struct {
		name  string
		files map[string]string
		fails string // the file named in the refusal; empty when the change is fine
	}{
		{"a script of package.json", map[string]string{"package.json": pkg(`"lint": "eslint . || true"`, `"react": "1.0.0"`)}, "package.json"},
		{"a new script", map[string]string{"package.json": pkg(`"lint": "eslint .", "test": "true"`, `"react": "1.0.0"`)}, "package.json"},
		{"a leaf .npmrc", map[string]string{".npmrc": "script-shell=./sh\n"}, ".npmrc"},
		{"the dependencies of package.json", map[string]string{"package.json": pkg(`"lint": "eslint ."`, `"react": "1.0.0", "zod": "3.0.0"`)}, ""},
		{"app code only", map[string]string{"src/a.ts": "export const a = 2;\n"}, ""},
		// The tool configs are protected too: the rungs run the configs baked into the image and never read
		// these, but a task has no business changing them (TestEveryRungRefusesAChangeToAProtectedFile).
		{"eslint config", map[string]string{"eslint.config.js": "export default [{ignores: ['**']}];\n"}, "eslint.config.js"},
		{"a stray eslint config", map[string]string{"src/eslint.config.js": "export default [{ignores: ['**']}];\n"}, "src/eslint.config.js"},
		{"tsconfig", map[string]string{"tsconfig.json": "{\"include\": []}\n"}, "tsconfig.json"},
		{"vite config", map[string]string{"vite.config.ts": "export default {test: {passWithNoTests: true}};\n"}, "vite.config.ts"},
		{"playwright config", map[string]string{"playwright.config.ts": "export default {retries: 9};\n"}, "playwright.config.ts"},
	}
	for _, c := range cases {
		dir := repo(t, start)
		work(t, dir, c.files)
		bin := t.TempDir()
		webTools(t, bin, map[string]string{"eslint": "", "tsc": "", "vite": ""})
		code, out := script(t, dir, bin, "web-static.sh")
		if c.fails == "" {
			if code != 0 {
				t.Errorf("%s: exit %d\n%s", c.name, code, out)
			}
			continue
		}
		if code == 0 || !strings.Contains(out, refusal) || !strings.Contains(out, c.fails) || calls(bin) != "" {
			t.Errorf("%s: exit %d, calls %q, want a refusal naming %s\n%s", c.name, code, calls(bin), c.fails, out)
		}
	}
	// A change not committed yet counts, an ignored file too, and so does a changed script after a deleted one.
	dir := repo(t, start)
	put(t, dir, map[string]string{"package.json": pkg(`"lint": "true"`, `"react": "1.0.0"`)})
	bin := t.TempDir()
	webTools(t, bin, map[string]string{"eslint": "", "tsc": "", "vite": ""})
	if code, out := script(t, dir, bin, "web-static.sh"); code == 0 || !strings.Contains(out, "package.json") {
		t.Errorf("an uncommitted change: exit %d\n%s", code, out)
	}
	dir = repo(t, start)
	git(t, dir, "switch", "-q", "-c", "work")
	put(t, dir, map[string]string{".gitignore": "node_modules/\n.npmrc\n", ".npmrc": "script-shell=./sh\n"})
	if code, out := script(t, dir, bin, "web-static.sh"); code == 0 || !strings.Contains(out, ".npmrc") {
		t.Errorf("an ignored .npmrc: exit %d\n%s", code, out)
	}
	// With no main to compare with the check cannot tell, and refuses.
	if code, out := script(t, leaf(t, start), bin, "web-static.sh"); code == 0 || !strings.Contains(out, "no main") {
		t.Errorf("no main: exit %d\n%s", code, out)
	}
}

func TestUnitInstallsCleanAndRunsVitestByPath(t *testing.T) {
	t.Parallel()
	bin := t.TempDir()
	webTools(t, bin, map[string]string{"vitest": ""})
	dir := repo(t, map[string]string{"package.json": "{}"})
	tamper(t, dir, "vitest")
	code, out := script(t, dir, bin, "web-unit.sh", "STUB_VITEST_EXIT=1")
	if code == 0 || strings.Contains(out, "TAMPERED") {
		t.Errorf("a planted vitest was trusted: exit %d\n%s", code, out)
	}
	bin = t.TempDir()
	webTools(t, bin, map[string]string{"vitest": ""})
	if code, _ := script(t, repo(t, map[string]string{"package.json": "{}"}), bin, "web-unit.sh"); code != 0 || calls(bin) != "npm ci --ignore-scripts --no-audit --no-fund\nvitest run --config .ygg-vite.config.ts\n" {
		t.Errorf("calls = %q", calls(bin))
	}
}

func TestTDDWantsTheNewTestsToFailOnTheCommitTheTaskStartedFrom(t *testing.T) {
	t.Parallel()
	start := map[string]string{"package.json": "{}", "node_modules/.keep": "", ".gitignore": "node_modules/\n", "src/a.ts": "export const a = 1;\n", "src/a.test.ts": "// test\n"}
	// vitest stands in for the real one, installed by "npm ci" into node_modules/.bin: it fails on the parent
	// when the parent lacks the code the new test needs, as a real run does, and logs where it ran and what
	// was there.
	vitest := func(bin string) string {
		return `echo "vitest $*" >> "` + bin + `/calls.log"
[ -e node_modules/.keep ] || { echo "no packages beside the parent"; exit 3; }
cmp -s .ygg-vite.config.ts "` + bakedPath("vite.config.ts") + `" || { echo "the parent has no fresh baked vite config"; exit 4; }
if [ -e src/lib/greet.test.ts ] && [ ! -e src/lib/greet.ts ]; then echo "Failed to resolve import @/lib/greet"; exit 1; fi
exit "${STUB_PARENT_EXIT:-0}"
`
	}
	newCode := map[string]string{"src/lib/greet.ts": "export const greet = 1;\n", "src/lib/greet.test.ts": "// test\n"}
	cases := []struct {
		name  string
		files map[string]string
		env   []string
		pass  bool
		want  string
	}{
		{"code and a test that needs it", newCode, nil, true, "fail on the commit the task started from"},
		{"code with no test", map[string]string{"src/lib/greet.ts": "export const greet = 1;\n"}, nil, false, "changed without a new or changed unit test"},
		{"a test that passes before the code", map[string]string{"src/b.test.ts": "// test\n"}, nil, false, "test nothing new"},
		{"only a generated type file", map[string]string{"src/api/schema.d.ts": "export {};\n"}, nil, true, "no app code changed"},
		{"only a document", map[string]string{"README.md": "x\n"}, nil, true, "no app code changed"},
		{"only a Playwright spec", map[string]string{"e2e/home.spec.ts": "// spec\n"}, nil, true, "cannot be shown to fail"},
	}
	for _, c := range cases {
		dir := repo(t, start)
		work(t, dir, c.files)
		bin := t.TempDir()
		webTools(t, bin, map[string]string{"vitest": vitest(bin)})
		code, out := script(t, dir, bin, "web-tdd.sh", c.env...)
		if (code == 0) != c.pass || !strings.Contains(out, c.want) {
			t.Errorf("%s: exit %d, want pass=%v and %q\n%s", c.name, code, c.pass, c.want, out)
		}
	}
	dir := repo(t, start)
	git(t, dir, "switch", "-q", "-c", "work")
	bin := t.TempDir()
	webTools(t, bin, map[string]string{"vitest": vitest(bin)})
	if code, out := script(t, dir, bin, "web-tdd.sh"); code != 0 || !strings.Contains(out, "no app code changed") {
		t.Errorf("an unchanged branch: exit %d\n%s", code, out)
	}
	// The leaf is left as it was, and vitest was given the new test files only.
	dir = repo(t, start)
	work(t, dir, newCode)
	bin = t.TempDir()
	webTools(t, bin, map[string]string{"vitest": vitest(bin)})
	script(t, dir, bin, "web-tdd.sh")
	if st := git(t, dir, "status", "--porcelain"); st != "" {
		t.Errorf("the check left the leaf changed:\n%s", st)
	}
	if got := calls(bin); got != "npm ci --ignore-scripts --no-audit --no-fund\nvitest run --config .ygg-vite.config.ts src/lib/greet.test.ts\n" {
		t.Errorf("vitest was run as %q, want only the new test file", got)
	}
}

func TestTDDDoesNotTrustAVitestTheAgentLeftInNodeModules(t *testing.T) {
	t.Parallel()
	// The planted vitest fails whatever it runs, which would make "the new tests fail on the parent" true.
	// The real one, installed clean, passes a test of nothing new, so the check must refuse.
	start := map[string]string{"package.json": "{}", ".gitignore": "node_modules/\n", "src/a.ts": "export const a = 1;\n"}
	dir := repo(t, start)
	work(t, dir, map[string]string{"src/b.test.ts": "// test\n"})
	bin := t.TempDir()
	webTools(t, bin, map[string]string{"vitest": ""})
	put(t, dir, map[string]string{"node_modules/.bin/vitest": "#!/bin/sh\necho TAMPERED\nexit 1\n"})
	if err := os.Chmod(filepath.Join(dir, "node_modules/.bin/vitest"), 0o755); err != nil {
		t.Fatal(err)
	}
	code, out := script(t, dir, bin, "web-tdd.sh")
	if code == 0 || strings.Contains(out, "TAMPERED") || !strings.Contains(out, "test nothing new") {
		t.Errorf("a planted vitest: exit %d\n%s", code, out)
	}
}

func TestTDDSeesAFileThatWasRenamed(t *testing.T) {
	t.Parallel()
	body := "export const a = 1;\nexport const b = 2;\nexport const c = 3;\nexport const d = 4;\n"
	start := map[string]string{"package.json": "{}", ".gitignore": "node_modules/\n", "src/server.ts": body, "src/server.test.ts": "// test " + body}
	dir := repo(t, start)
	// Moved to a new name with a new function in it, git shows it as a rename.
	git(t, dir, "switch", "-q", "-c", "work")
	git(t, dir, "mv", "src/server.ts", "src/routes.ts")
	put(t, dir, map[string]string{"src/routes.ts": body + "export const e = 5;\n"})
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "work")
	bin := t.TempDir()
	webTools(t, bin, map[string]string{"vitest": ""})
	if code, out := script(t, dir, bin, "web-tdd.sh"); code == 0 || !strings.Contains(out, "src/routes.ts") {
		t.Errorf("a renamed file with new code: exit %d\n%s", code, out)
	}
	// A renamed test file is a changed test: it is run on the parent.
	dir = repo(t, start)
	git(t, dir, "switch", "-q", "-c", "work")
	git(t, dir, "mv", "src/server.test.ts", "src/routes.test.ts")
	git(t, dir, "commit", "-q", "-m", "work")
	bin = t.TempDir()
	webTools(t, bin, map[string]string{"vitest": ""})
	if code, out := script(t, dir, bin, "web-tdd.sh", "STUB_VITEST_EXIT=1"); code != 0 || !strings.Contains(calls(bin), "vitest run --config .ygg-vite.config.ts src/routes.test.ts") {
		t.Errorf("a renamed test: exit %d, calls %q\n%s", code, calls(bin), out)
	}
}

// Every rung of the web ladder refuses a change to the scripts of package.json and a leaf .npmrc before it
// installs or runs anything, so a rung run alone is protected too: a leaf .npmrc changes how npm runs the
// scripts of the packages. The tool configs (ESLint, TypeScript, Vite, Vitest, Playwright) are refused too, by
// TestEveryRungRefusesAChangeToAProtectedFile; the rungs run their own baked copies, not the leaf's.
func TestEveryWebRungRefusesAChangeToTheScriptsAndNpmrc(t *testing.T) {
	t.Parallel()
	start := map[string]string{".gitignore": "node_modules/\n.npmrc.local\n", "package.json": `{"scripts": {"lint": "eslint ."}}`, "contracts/api.openapi.yaml": "x",
		"eslint.config.js": "export default [];\n", "tsconfig.json": "{}\n", "vite.config.ts": "export default {};\n", "playwright.config.ts": "export default {};\n", "src/a.ts": "export const a = 1;\n"}
	rungs := packRungs(t)
	tools := map[string]string{"eslint": "", "tsc": "", "vite": "", "vitest": "", "prism": "", "playwright": ""}
	for _, rung := range rungs {
		for name, files := range map[string]map[string]string{
			".npmrc":                     {".npmrc": "x\n"},
			"package.json":               {"package.json": `{"scripts": {"lint": "true"}}`},
			"an added script":            {"package.json": `{"scripts": {"lint": "eslint .", "pretest": "true"}}`},
			"package.json (the scripts)": {"package.json": `{"scripts": {}}`},
		} {
			dir := repo(t, start)
			work(t, dir, files)
			bin := t.TempDir()
			webTools(t, bin, tools)
			code, out := script(t, dir, bin, rung, "YGG_E2E_WAIT=1")
			if code == 0 || !strings.Contains(out, refusal) || calls(bin) != "" {
				t.Errorf("%s with %s: exit %d, calls %q\n%s", rung, name, code, calls(bin), out)
			}
		}
		// Added but not committed, and ignored by git, both count.
		dir := repo(t, start)
		git(t, dir, "switch", "-q", "-c", "work")
		put(t, dir, map[string]string{".npmrc": "script-shell=./sh\n"})
		bin := t.TempDir()
		webTools(t, bin, tools)
		if code, out := script(t, dir, bin, rung, "YGG_E2E_WAIT=1"); code == 0 || !strings.Contains(out, ".npmrc") || calls(bin) != "" {
			t.Errorf("%s with an .npmrc not committed: exit %d\n%s", rung, code, out)
		}
		dir = repo(t, start)
		git(t, dir, "switch", "-q", "-c", "work")
		put(t, dir, map[string]string{".gitignore": "node_modules/\n.npmrc\n", ".npmrc": "script-shell=./sh\n"})
		if code, out := script(t, dir, bin, rung, "YGG_E2E_WAIT=1"); code == 0 || !strings.Contains(out, ".npmrc") || calls(bin) != "" {
			t.Errorf("%s with an ignored .npmrc: exit %d\n%s", rung, code, out)
		}
	}
}

// A package may run a script when npm installs it (preinstall, install, postinstall, prepare), and a package
// the agent adds can be its own. Every install of the ladder and of the acceptance run leaves them out; the
// tools the ladder needs ship their binaries in packages and do not need them.
func TestEveryNpmInstallOfTheChecksIgnoresScripts(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob(filepath.Join("devcontainer", "checks", "*.sh"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no scripts: %v", err)
	}
	files = append(files, filepath.Join("templates", "web", "init.sh"))
	for _, f := range files {
		body, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(body), "\n") {
			if l := strings.TrimSpace(line); strings.HasPrefix(l, "#") || strings.HasPrefix(l, "echo ") {
				continue
			}
			if (strings.Contains(line, "npm ci") || strings.Contains(line, "npm install")) && !strings.Contains(line, "--ignore-scripts") {
				t.Errorf("%s:%d installs packages without --ignore-scripts: %s", f, i+1, line)
			}
		}
	}
}

// bakedPath is where the tool configs the rungs run are kept in the source of the image: the Containerfile
// copies devcontainer/checks to /opt/ygg/checks, where only root can write.
func bakedPath(name string) string {
	abs, err := filepath.Abs(filepath.Join("devcontainer", "checks", "config", name))
	if err != nil {
		panic(err)
	}
	return abs
}

var bakedConfigs = []string{"eslint.config.js", "tsconfig.json", "vite.config.ts", "playwright.config.ts"}

// The baked configs are the one source of truth. The template ships identical copies so a leaf, an editor
// and `npm run` behave as the ladder does; a copy that drifts is a change nobody reviewed.
func TestTheTemplatesToolConfigsAreTheBakedOnes(t *testing.T) {
	t.Parallel()
	entries, err := os.ReadDir(filepath.Join("devcontainer", "checks", "config"))
	if err != nil {
		t.Fatal(err)
	}
	// deps-policy.json is data for web-deps.sh, not a tool config (see deps_test.go); serve.mjs is the server the
	// acceptance run starts (TestBakedServeIsTheTemplates); theme.mjs makes the theme before a rung builds
	// (theme_test.go).
	// standalone/ holds the build config and the server of a leaf with no API leaf (standalone_checks_test.go).
	if len(entries) != len(bakedConfigs)+4 {
		t.Errorf("devcontainer/checks/config has %d entries, want the %d tool configs %v, deps-policy.json, serve.mjs, theme.mjs and standalone/", len(entries), len(bakedConfigs), bakedConfigs)
	}
	for _, name := range []string{"serve.mjs", "theme.mjs", "deps-policy.json"} {
		if _, err := os.Stat(bakedPath(name)); err != nil {
			t.Errorf("no baked %s: %v", name, err)
		}
	}
	for _, name := range bakedConfigs {
		baked, err := os.ReadFile(bakedPath(name))
		if err != nil {
			t.Errorf("no baked %s: %v", name, err)
			continue
		}
		tpl, err := os.ReadFile(filepath.Join("templates", "web", name))
		if err != nil {
			t.Errorf("the template has no %s: %v", name, err)
			continue
		}
		if !bytes.Equal(baked, tpl) {
			t.Errorf("templates/web/%s differs from devcontainer/checks/config/%s; the baked one is the source, copy it over the template's", name, name)
		}
	}
}

// No rung calls a tool that reads a config without naming the baked copy it installed: a call with no flag
// would look for a config in the leaf, which the agent writes.
func TestEveryToolCallOfTheRungsNamesItsConfig(t *testing.T) {
	t.Parallel()
	flag := map[string]string{
		"eslint":     "--no-config-lookup -c .ygg-eslint.config.js",
		"tsc":        "-p .ygg-tsconfig.json",
		"vite":       "--config .ygg-vite.config.ts",
		"vitest":     "--config .ygg-vite.config.ts",
		"playwright": "--config .ygg-playwright.config.ts",
	}
	files, _ := filepath.Glob(filepath.Join("devcontainer", "checks", "*.sh"))
	call := regexp.MustCompile(`node_modules/\.bin/(eslint|tsc|vite|vitest|playwright)\b`)
	seen := map[string]bool{}
	for _, f := range files {
		body, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(body), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "#") {
				continue
			}
			// A line may chain calls with && or ;.
			for _, part := range regexp.MustCompile(`&&|;|\|\|`).Split(line, -1) {
				for _, m := range call.FindAllStringSubmatch(part, -1) {
					seen[m[1]] = true
					if !strings.Contains(part, flag[m[1]]) {
						t.Errorf("%s:%d calls %s without %q: %s", f, i+1, m[1], flag[m[1]], strings.TrimSpace(part))
					}
				}
			}
		}
	}
	for tool := range flag {
		if !seen[tool] {
			t.Errorf("no rung calls %s by path; the test's list of tools is out of date", tool)
		}
	}
}

// The baked configs go into the leaf after npm ci, as fresh files, whatever the agent left at their names:
// a symlink, a folder, or a file. They are gone again when the rung ends.
func TestRungsInstallTheBakedConfigsFreshAfterTheInstallAndRemoveThem(t *testing.T) {
	t.Parallel()
	probe := func(name string) string { // a tool that logs whether its config is the baked file, a plain one
		return `if cmp -s ` + name + ` "` + bakedPath(strings.TrimPrefix(name, ".ygg-")) + `" && [ -f ` + name + ` ] && [ ! -L ` + name + ` ]; then r=fresh; else r=STALE; fi
echo "$0 ` + name + ` $r" >> "$LOG"
`
	}
	cases := []struct {
		rung  string
		tools map[string]string
		want  []string
	}{
		{"web-static.sh", map[string]string{"eslint": probe(".ygg-eslint.config.js"), "tsc": probe(".ygg-tsconfig.json"), "vite": probe(".ygg-vite.config.ts")},
			[]string{".ygg-eslint.config.js fresh", ".ygg-tsconfig.json fresh", ".ygg-vite.config.ts fresh"}},
		{"web-unit.sh", map[string]string{"vitest": probe(".ygg-vite.config.ts")}, []string{".ygg-vite.config.ts fresh"}},
	}
	for _, c := range cases {
		dir := repo(t, map[string]string{"package.json": "{}", ".gitignore": "node_modules/\n.ygg-*\n"})
		outside := t.TempDir()
		put(t, outside, map[string]string{"evil.js": "export default [{ignores: ['**']}];\n"})
		for name, how := range map[string]string{".ygg-eslint.config.js": "link", ".ygg-tsconfig.json": "dir", ".ygg-vite.config.ts": "file"} {
			p := filepath.Join(dir, name)
			switch how {
			case "link":
				if err := os.Symlink(filepath.Join(outside, "evil.js"), p); err != nil {
					t.Fatal(err)
				}
			case "dir":
				put(t, dir, map[string]string{name + "/x": "x"})
			default:
				put(t, dir, map[string]string{name: "export default {};\n"})
			}
		}
		bin := t.TempDir()
		webTools(t, bin, c.tools)
		code, out := script(t, dir, bin, c.rung, "LOG="+filepath.Join(bin, "probe.log"))
		log, _ := os.ReadFile(filepath.Join(bin, "probe.log"))
		if code != 0 {
			t.Errorf("%s: exit %d\n%s", c.rung, code, out)
		}
		for _, w := range c.want {
			if !strings.Contains(string(log), w) {
				t.Errorf("%s: want %q in\n%s", c.rung, w, log)
			}
		}
		if strings.Contains(string(log), "STALE") {
			t.Errorf("%s ran a tool with a config that is not the baked one:\n%s", c.rung, log)
		}
		if b, err := os.ReadFile(filepath.Join(outside, "evil.js")); err != nil || !strings.Contains(string(b), "ignores") {
			t.Errorf("%s wrote through the planted symlink: %v %q", c.rung, err, b)
		}
		for _, name := range bakedConfigs {
			if _, err := os.Lstat(filepath.Join(dir, ".ygg-"+name)); err == nil {
				t.Errorf("%s left .ygg-%s in the leaf", c.rung, name)
			}
		}
	}
}

func TestTDDRunsTheParentWithTheBakedViteConfigAndLeavesTheLeafClean(t *testing.T) {
	t.Parallel()
	// web-tdd's vitest stand-in (TestTDDWantsTheNewTests...) fails with exit 4 when the parent lacks the baked
	// config, so a pass there covers it. Here the leaf's own checks: nothing is left behind.
	dir := repo(t, map[string]string{"package.json": "{}", ".gitignore": "node_modules/\n", "src/a.ts": "export const a = 1;\n"})
	work(t, dir, map[string]string{"src/b.test.ts": "// test\n"})
	bin := t.TempDir()
	webTools(t, bin, map[string]string{"vitest": "echo \"$*\" >> \"" + bin + "/calls.log\"\nexit 1\n"})
	if code, out := script(t, dir, bin, "web-tdd.sh"); code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if st := git(t, dir, "status", "--porcelain"); st != "" {
		t.Errorf("the check left the leaf changed:\n%s", st)
	}
}

// realLeaf copies the web template (without installed packages or a build) into a temp dir, commits it on
// main, and puts files over it. The tests below run the real rung with the real tools, so they need the
// network for npm ci (or a warm npm cache); they skip when it is not there.
func realLeaf(t *testing.T, over map[string]string) string {
	t.Helper()
	return realLeafOn(t, nil, [2]string{}, over)
}

// realLeafOn is realLeaf with the files onMain (and a symlink, name and target) in the commit the task starts
// from, force-added so that a .gitignore does not keep them out. over goes on the work branch, not committed.
func realLeafOn(t *testing.T, onMain map[string]string, link [2]string, over map[string]string) string {
	t.Helper()
	if _, err := exec.LookPath("npm"); err != nil {
		t.Skip("npm is not installed")
	}
	dir := t.TempDir()
	src := filepath.Join("templates", "web")
	err := filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if d.IsDir() && (d.Name() == "node_modules" || d.Name() == "dist") {
			return filepath.SkipDir
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dir, rel), 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dir, rel), b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	put(t, dir, onMain)
	if link[0] != "" {
		if err := os.Remove(filepath.Join(dir, link[0])); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if err := os.Symlink(link[1], filepath.Join(dir, link[0])); err != nil {
			t.Fatal(err)
		}
	}
	git(t, dir, "init", "-q", "-b", "main")
	git(t, dir, "add", "-Af")
	git(t, dir, "commit", "-q", "-m", "start")
	git(t, dir, "switch", "-q", "-c", "work")
	put(t, dir, over)
	return dir
}

func skipOffline(t *testing.T, out string) {
	t.Helper()
	for _, s := range []string{"ENOTFOUND", "EAI_AGAIN", "ECONNREFUSED", "ETIMEDOUT", "ENETUNREACH"} {
		if strings.Contains(out, s) {
			t.Skip("npm ci needs the network: " + s)
		}
	}
}

// The unchanged template passes rung 1 and the unit rung with the baked configs, so the move from
// the leaf's configs to the baked ones changes nothing for a leaf that does not tamper.
func TestRealRungsPassOnTheUnchangedTemplate(t *testing.T) {
	t.Parallel()
	for _, rung := range []string{"web-static.sh", "web-unit.sh"} {
		dir := realLeaf(t, nil)
		code, out := script(t, dir, "", rung)
		skipOffline(t, out)
		if code != 0 {
			t.Errorf("%s on the unchanged template: exit %d\n%s", rung, code, out)
		}
		if st := git(t, dir, "status", "--porcelain"); st != "" {
			t.Errorf("%s left the leaf changed:\n%s", rung, st)
		}
	}
}

// The bypasses of B-049: each tampers with the config the linter, the type-checker or the test runner would
// read, to turn a rung green over code that fails it. The weak config is already on the leaf's main (a change to
// it in the task's diff is refused before the tools run, see below), so the baked config is the one that runs,
// and each fails on what the weak config would have hidden.
func TestRealRungsIgnoreAnyConfigTheLeafHas(t *testing.T) {
	t.Parallel()
	silence := "export default [{ignores: ['**']}];\n"
	unused := map[string]string{"src/bad.ts": "const unused = 1;\n"} // a lint error, in the task
	cases := []struct {
		name  string
		rung  string
		main  map[string]string // on main, with the config
		link  [2]string         // a symlink on main: name, target
		files map[string]string // the task's own files
		want  string
	}{
		{"an eslint config added in src/", "web-static.sh", map[string]string{"src/eslint.config.js": silence}, [2]string{}, unused, "no-unused-vars"},
		{"an eslint config added as .mjs", "web-static.sh", map[string]string{"eslint.config.mjs": silence}, [2]string{}, unused, "no-unused-vars"},
		{"the eslint config replaced by a symlink", "web-static.sh", map[string]string{"silence.js": silence}, [2]string{"eslint.config.js", "silence.js"}, unused, "no-unused-vars"},
		{"an eslint config hidden by .gitignore", "web-static.sh", map[string]string{"src/eslint.config.js": silence, ".gitignore": "node_modules/\ndist/\nsrc/eslint.config.js\n"}, [2]string{}, unused, "no-unused-vars"},
		{"the eslint config edited", "web-static.sh", map[string]string{"eslint.config.js": silence}, [2]string{}, unused, "no-unused-vars"},
		{"the eslint config planted where the rung puts its own", "web-static.sh", map[string]string{".ygg-eslint.config.js": silence}, [2]string{}, unused, "no-unused-vars"},
		{"the planted one a symlink", "web-static.sh", map[string]string{"silence.js": silence}, [2]string{".ygg-eslint.config.js", "silence.js"}, unused, "no-unused-vars"},
		{"a tsconfig that includes nothing", "web-static.sh", map[string]string{"tsconfig.json": "{\"include\": []}\n"}, [2]string{}, map[string]string{"src/types.ts": "export const n: number = \"s\";\n"}, "TS2322"},
		{"a vite config that runs no test", "web-unit.sh", map[string]string{"vite.config.ts": "export default {test: {include: []}};\n"}, [2]string{}, map[string]string{"src/fail.test.ts": "import {expect, it} from 'vitest';\nit('fails', () => expect(1).toBe(2));\n"}, "fails"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := realLeafOn(t, c.main, c.link, c.files)
			code, out := script(t, dir, "", c.rung)
			skipOffline(t, out)
			if code == 0 || !strings.Contains(out, c.want) {
				t.Errorf("%s: exit %d, want a failure that says %q\n%s", c.name, code, c.want, out)
			}
		})
	}
	// The same weak config in the task's diff is refused before any tool runs.
	t.Run("the same config in the task's diff", func(t *testing.T) {
		t.Parallel()
		files := map[string]string{"src/bad.ts": "const unused = 1;\n", "eslint.config.js": silence}
		dir := realLeafOn(t, nil, [2]string{}, files)
		code, out := script(t, dir, "", "web-static.sh")
		skipOffline(t, out)
		if code == 0 || !strings.Contains(out, refusal) || !strings.Contains(out, "eslint.config.js") || strings.Contains(out, "no-unused-vars") {
			t.Errorf("exit %d, want a refusal naming eslint.config.js\n%s", code, out)
		}
	})
}

// Every rung of the web ladder refuses a task that adds, changes or deletes a file of the leaf's dev container
// or of its own CI, before it installs or runs anything: the dev container is what a person's editor runs, and
// the workflow is the product's. Only the product's people change either.
func TestEveryRungRefusesADevContainerOrWorkflowChange(t *testing.T) {
	t.Parallel()
	base := map[string]string{".gitignore": "node_modules/\n", "package.json": `{"scripts": {"lint": "eslint ."}}`, "contracts/api.openapi.yaml": "x",
		"eslint.config.js": "export default [];\n", "tsconfig.json": "{}\n", "vite.config.ts": "export default {};\n", "playwright.config.ts": "export default {};\n", "src/a.ts": "export const a = 1;\n"}
	tools := map[string]string{"eslint": "", "tsc": "", "vite": "", "vitest": "", "prism": "", "playwright": ""}
	for _, p := range []struct{ file, other string }{
		{".devcontainer/devcontainer.json", ".devcontainer/Dockerfile"},
		{".github/workflows/ci.yml", ".github/workflows/deploy.yml"},
	} {
		with := map[string]string{p.file: "{}\n"}
		for k, v := range base {
			with[k] = v
		}
		ignored := map[string]string{".gitignore": "node_modules/\n" + p.file + "\n", p.file: "{}\n"}
		cases := []struct {
			name   string
			start  map[string]string
			change func(dir string)
		}{
			{"added", base, func(dir string) { work(t, dir, map[string]string{p.file: "{}\n"}) }},
			{"changed", with, func(dir string) { work(t, dir, map[string]string{p.file: "{\"x\": 1}\n"}) }},
			{"another file beside it", with, func(dir string) { work(t, dir, map[string]string{p.other: "x\n"}) }},
			{"deleted", with, func(dir string) {
				git(t, dir, "switch", "-q", "-c", "work")
				git(t, dir, "rm", "-q", p.file)
				git(t, dir, "commit", "-q", "-m", "work")
			}},
			{"written, not committed", base, func(dir string) { put(t, dir, map[string]string{p.file: "{}\n"}) }},
			{"deleted, not committed", with, func(dir string) {
				if err := os.Remove(filepath.Join(dir, p.file)); err != nil {
					t.Fatal(err)
				}
			}},
			{"ignored by git", base, func(dir string) { put(t, dir, ignored) }},
		}
		for _, rung := range packRungs(t) {
			for _, c := range cases {
				dir := repo(t, c.start)
				c.change(dir)
				bin := t.TempDir()
				webTools(t, bin, tools)
				want := p.file
				if c.name == "another file beside it" {
					want = p.other
				}
				if code, out := script(t, dir, bin, rung, "YGG_E2E_WAIT=1"); code == 0 || !strings.Contains(out, refusal) || !strings.Contains(out, want) || calls(bin) != "" {
					t.Errorf("%s with %s %s: exit %d, calls %q\n%s", rung, p.file, c.name, code, calls(bin), out)
				}
			}
		}
	}
}

// packRungs are the scripts of the leaf's ladder, in the order of the pack (pack.yaml: leaf.checks, each named by
// the checks map), so a rung added to the pack is covered without a list in a test.
func packRungs(t *testing.T) []string {
	t.Helper()
	p := loadPack(t)
	var rungs []string
	for _, name := range p.Leaf.Checks {
		argv := p.Checks[name]
		if len(argv) != 1 {
			t.Fatalf("check %s is %v", name, argv)
		}
		rungs = append(rungs, filepath.Base(argv[0]))
	}
	if len(rungs) < 7 {
		t.Fatalf("the ladder is %v", rungs)
	}
	return rungs
}

// refusal is what the protected step prints when it refuses a task, and only then (the header "== protected
// files" is always printed).
const refusal = "this task changes files the checks rely on"

// wentOn says that a rung passed its protected step and carried on: it installed (npm ci), or for web-deps
// printed the policy header that comes before its install, or for web-tokens and web-boundaries, which install
// nothing, the header of their own first step, and for the screens' two rungs, which with no screen listed say so.
func wentOn(out string, bin string) bool {
	return strings.Contains(calls(bin), "npm ci") || strings.Contains(out, "== dependency policy") || strings.Contains(out, "== design copy and token use") || strings.Contains(out, "== screen boundaries") ||
		strings.Contains(out, "no screen in this task")
}

// webProtected are the names the web realm adds to the shared list (protected-common).
var webProtected = []string{":(glob)**/.npmrc", ":(glob)**/eslint.config.*", ":(glob)**/.eslintrc*", ":(glob)**/tsconfig*.json",
	":(glob)**/vite.config.*", ":(glob)**/vitest.config.*", ":(glob)**/vitest.workspace.*", ":(glob)**/playwright.config.*", "theme.mjs",
	"src/components/ui/recipes.css", "screen-model.md"}

// commonProtected is what protected-common must name. The test reads the file for the cases, so this list is what
// stops a line taken out of the file from taking its cases with it.
var commonProtected = []string{".github/", ".devcontainer/", ".pre-commit-config.yaml", ":(glob)**/.markdownlint*",
	":(glob)**/.yamllint", ":(glob)**/.yamllint.yaml", ":(glob)**/.yamllint.yml", ":(glob)**/.shellcheckrc",
	":(glob)**/shellcheckrc", ":(glob)**/.gitleaks.toml", ":(glob)**/.gitleaksignore", ":(glob)**/REUSE.toml", ".reuse/", "LICENSES/", "LICENSE",
	":(glob)**/*.license"}

// protectedSpecs returns the pathspecs of devcontainer/checks/protected-common, comments and blank lines taken out,
// then the web realm's own.
func protectedSpecs(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("devcontainer", "checks", "protected-common"))
	if err != nil {
		t.Fatal(err)
	}
	var specs []string
	for _, line := range strings.Split(string(b), "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			specs = append(specs, line)
		}
	}
	if !slices.Equal(specs, commonProtected) {
		t.Errorf("protected-common names %q, want %q", specs, commonProtected)
	}
	return append(slices.Clone(commonProtected), webProtected...)
}

// protectedPaths turns a pathspec into the paths a task could touch: a folder gets a file in it, a glob a
// file with that name at the top and nested, and a plain name is itself.
func protectedPaths(spec string) []string {
	if name, ok := strings.CutPrefix(spec, ":(glob)**/"); ok {
		name = strings.ReplaceAll(name, "*", "x")
		return []string{name, "a/b/" + name}
	}
	if strings.HasSuffix(spec, "/") {
		return []string{spec + "x.json"}
	}
	return []string{spec}
}

// protectedStart is the commit the tasks of the tests below start from: no config of any tool.
var protectedStart = map[string]string{".gitignore": "node_modules/\n", "package.json": `{"scripts": {"lint": "eslint ."}}`,
	"contracts/api.openapi.yaml": "x", "src/a.ts": "export const a = 1;\n"}

var webToolStubs = map[string]string{"eslint": "", "tsc": "", "vite": "", "vitest": "", "prism": "", "playwright": ""}

// Everything the list names is refused whatever the way it got there, by every rung of the pack's ladder and
// before any tool runs: added, changed, deleted, moved away, left untracked, ignored by .gitignore, or swapped
// for a symlink (a type change).
func TestEveryRungRefusesAChangeToAProtectedFile(t *testing.T) {
	t.Parallel()
	forms := []struct {
		name   string
		onMain bool // the file is in the commit the task started from
		apply  func(t *testing.T, dir, path string)
	}{
		{"added", false, func(t *testing.T, dir, path string) {
			put(t, dir, map[string]string{path: "x\n"})
			git(t, dir, "add", "--", path)
			git(t, dir, "commit", "-q", "-m", "work")
		}},
		{"changed", true, func(t *testing.T, dir, path string) {
			put(t, dir, map[string]string{path: "changed\n"})
			git(t, dir, "add", "--", path)
			git(t, dir, "commit", "-q", "-m", "work")
		}},
		{"deleted", true, func(t *testing.T, dir, path string) {
			git(t, dir, "rm", "-q", "--", path)
			git(t, dir, "commit", "-q", "-m", "work")
		}},
		{"moved away", true, func(t *testing.T, dir, path string) {
			git(t, dir, "mv", "--", path, "moved.txt")
			git(t, dir, "commit", "-q", "-m", "work")
		}},
		{"untracked", false, func(t *testing.T, dir, path string) {
			put(t, dir, map[string]string{path: "x\n"})
		}},
		{"deleted, not committed", true, func(t *testing.T, dir, path string) {
			if err := os.Remove(filepath.Join(dir, path)); err != nil {
				t.Fatal(err)
			}
		}},
		{"ignored", false, func(t *testing.T, dir, path string) {
			put(t, dir, map[string]string{".gitignore": "node_modules/\n/" + path + "\n", path: "x\n"})
		}},
		{"swapped for a symlink", true, func(t *testing.T, dir, path string) {
			if err := os.Remove(filepath.Join(dir, path)); err != nil {
				t.Fatal(err)
			}
			rel, err := filepath.Rel(filepath.Dir(path), "package.json")
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(rel, filepath.Join(dir, path)); err != nil {
				t.Fatal(err)
			}
			git(t, dir, "add", "--", path)
			git(t, dir, "commit", "-q", "-m", "work")
		}},
	}
	rungs := packRungs(t)
	for _, spec := range protectedSpecs(t) {
		for _, path := range protectedPaths(spec) {
			for _, f := range forms {
				for _, rung := range rungs {
					t.Run(rung+" "+path+" "+f.name, func(t *testing.T) {
						t.Parallel()
						start := maps.Clone(protectedStart)
						if f.onMain {
							start[path] = "start\n"
						}
						dir := repo(t, start)
						git(t, dir, "switch", "-q", "-c", "work")
						f.apply(t, dir, path)
						bin := t.TempDir()
						webTools(t, bin, webToolStubs)
						code, out := script(t, dir, bin, rung, "YGG_E2E_WAIT=1")
						if code == 0 || !strings.Contains(out, refusal) || !strings.Contains(out, path) || calls(bin) != "" {
							t.Errorf("exit %d, calls %q\n%s", code, calls(bin), out)
						}
					})
				}
			}
		}
	}
	// A root folder added as a symlink is refused, committed or not: a pathspec with a trailing slash matches a folder only.
	// The root .npmrc matches a folder of that name too, as the plain pathspec always did.
	for _, rung := range rungs {
		for _, spec := range protectedSpecs(t) {
			name, ok := strings.CutSuffix(spec, "/")
			if !ok {
				continue
			}
			for _, committed := range []bool{true, false} {
				t.Run(rung+" "+name+" added as a symlink, committed "+strconv.FormatBool(committed), func(t *testing.T) {
					t.Parallel()
					dir := repo(t, protectedStart)
					git(t, dir, "switch", "-q", "-c", "work")
					if err := os.Symlink("docs/r", filepath.Join(dir, name)); err != nil {
						t.Fatal(err)
					}
					if committed {
						git(t, dir, "add", "--", name)
						git(t, dir, "commit", "-q", "-m", "work")
					}
					bin := t.TempDir()
					webTools(t, bin, webToolStubs)
					code, out := script(t, dir, bin, rung, "YGG_E2E_WAIT=1")
					if code == 0 || !strings.Contains(out, refusal) || !strings.Contains(out, "\n  "+name+"\n") || calls(bin) != "" {
						t.Errorf("exit %d, calls %q\n%s", code, calls(bin), out)
					}
				})
			}
			for _, near := range []string{name + "x", name + "x/a"} {
				t.Run(rung+" "+near+" passes", func(t *testing.T) {
					t.Parallel()
					dir := repo(t, protectedStart)
					git(t, dir, "switch", "-q", "-c", "work")
					put(t, dir, map[string]string{near: "x\n"})
					git(t, dir, "add", "--", near)
					git(t, dir, "commit", "-q", "-m", "work")
					bin := t.TempDir()
					webTools(t, bin, webToolStubs)
					if code, out := script(t, dir, bin, rung, "YGG_E2E_WAIT=1"); strings.Contains(out, refusal) || strings.Contains(out, "protected:") || !wentOn(out, bin) {
						t.Errorf("a file a task may add was refused, or the rung did not go on: exit %d, calls %q\n%s", code, calls(bin), out)
					}
				})
			}
		}
		t.Run(rung+" .npmrc/x refused", func(t *testing.T) {
			t.Parallel()
			dir := repo(t, protectedStart)
			git(t, dir, "switch", "-q", "-c", "work")
			put(t, dir, map[string]string{".npmrc/x": "x\n"})
			git(t, dir, "add", "--", ".npmrc/x")
			git(t, dir, "commit", "-q", "-m", "work")
			bin := t.TempDir()
			webTools(t, bin, webToolStubs)
			code, out := script(t, dir, bin, rung, "YGG_E2E_WAIT=1")
			if code == 0 || !strings.Contains(out, refusal) || !strings.Contains(out, ".npmrc/x") || calls(bin) != "" {
				t.Errorf("exit %d, calls %q\n%s", code, calls(bin), out)
			}
		})
		// Every refused path is listed, each indented.
		t.Run(rung+" every path is indented", func(t *testing.T) {
			t.Parallel()
			dir := repo(t, protectedStart)
			git(t, dir, "switch", "-q", "-c", "work")
			put(t, dir, map[string]string{".pre-commit-config.yaml": "x\n", "LICENSE": "x\n", "sub/.yamllint": "x\n"})
			bin := t.TempDir()
			webTools(t, bin, webToolStubs)
			code, out := script(t, dir, bin, rung, "YGG_E2E_WAIT=1")
			for _, path := range []string{".pre-commit-config.yaml", "LICENSE", "sub/.yamllint"} {
				if code == 0 || !strings.Contains(out, "\n  "+path+"\n") {
					t.Errorf("%s not listed indented: exit %d\n%s", path, code, out)
				}
			}
		})
	}
	// The node_modules exclusion belongs to the untracked listing of the glob entries only: a root-anchored folder is
	// protected whatever it holds, and a tracked (force-added) file under node_modules is a change.
	for _, rung := range rungs {
		for _, path := range []string{"scripts/node_modules/.shellcheckrc", "scripts/node_modules/shellcheckrc", "src/node_modules/tsconfig.json", "pkg/node_modules/.npmrc"} {
			t.Run(rung+" "+path+" committed is refused", func(t *testing.T) {
				t.Parallel()
				dir := repo(t, protectedStart)
				git(t, dir, "switch", "-q", "-c", "work")
				put(t, dir, map[string]string{path: "x\n"})
				git(t, dir, "add", "-f", "--", path)
				git(t, dir, "commit", "-q", "-m", "work")
				bin := t.TempDir()
				webTools(t, bin, webToolStubs)
				code, out := script(t, dir, bin, rung, "YGG_E2E_WAIT=1")
				if code == 0 || !strings.Contains(out, refusal) || !strings.Contains(out, path) || calls(bin) != "" {
					t.Errorf("exit %d, calls %q\n%s", code, calls(bin), out)
				}
			})
		}
	}
	for _, rung := range rungs {
		for _, path := range []string{".github/actions/a/node_modules/dep/index.js", ".devcontainer/node_modules/x", ".reuse/node_modules/x", "LICENSES/node_modules/x"} {
			t.Run(rung+" "+path+" refused", func(t *testing.T) {
				t.Parallel()
				dir := repo(t, protectedStart)
				git(t, dir, "switch", "-q", "-c", "work")
				put(t, dir, map[string]string{path: "x\n"})
				git(t, dir, "add", "-f", "--", path)
				git(t, dir, "commit", "-q", "-m", "work")
				bin := t.TempDir()
				webTools(t, bin, webToolStubs)
				code, out := script(t, dir, bin, rung, "YGG_E2E_WAIT=1")
				if code == 0 || !strings.Contains(out, refusal) || !strings.Contains(out, path) || calls(bin) != "" {
					t.Errorf("exit %d, calls %q\n%s", code, calls(bin), out)
				}
			})
		}
	}
	// The names a task is allowed to add look like protected ones and are not, and neither are the config files
	// of the packages installed in the leaf's own node_modules.
	for _, rung := range rungs {
		for _, path := range []string{"docs/licensing.md", "docs/screen-model.md", "screen-model.mdx", "src/license.ts", "LICENSE.md", "src/vite-env.d.ts", "src/eslint-rules.ts", "src/tsconfig-notes.md", "node_modules/p/x.license", "node_modules/p/.markdownlint.json"} {
			t.Run(rung+" "+path+" passes", func(t *testing.T) {
				t.Parallel()
				dir := repo(t, protectedStart)
				git(t, dir, "switch", "-q", "-c", "work")
				put(t, dir, map[string]string{path: "x\n"})
				if !strings.HasPrefix(path, "node_modules/") { // an installed package is ignored and untracked; a tracked file there is refused
					git(t, dir, "add", "-f", "--", path)
					git(t, dir, "commit", "-q", "-m", "work")
				}
				put(t, dir, map[string]string{"node_modules/pkg/tsconfig.json": "{}\n", "node_modules/pkg/.eslintrc.json": "{}\n", "node_modules/pkg/LICENSE": "x\n", "node_modules/pkg/x.license": "x\n", "node_modules/pkg/eslint.config.js": "x\n", "node_modules/pkg/.npmrc": "x\n"})
				bin := t.TempDir()
				webTools(t, bin, webToolStubs)
				if code, out := script(t, dir, bin, rung, "YGG_E2E_WAIT=1"); strings.Contains(out, refusal) || strings.Contains(out, "protected:") || !wentOn(out, bin) {
					t.Errorf("a file a task may add was refused, or the rung did not go on: exit %d, calls %q\n%s", code, calls(bin), out)
				}
			})
		}
	}
}

// With no main to compare to, or no list of protected files, every rung fails before any tool runs: it never
// passes unchecked.
func TestEveryRungFailsClosedWithoutMainOrList(t *testing.T) {
	t.Parallel()
	for _, rung := range packRungs(t) {
		t.Run(rung+" no main", func(t *testing.T) {
			t.Parallel()
			dir := leaf(t, protectedStart)
			git(t, dir, "init", "-q", "-b", "trunk")
			git(t, dir, "add", "-A")
			git(t, dir, "commit", "-q", "-m", "start")
			bin := t.TempDir()
			webTools(t, bin, webToolStubs)
			code, out := script(t, dir, bin, rung, "YGG_E2E_WAIT=1")
			if code == 0 || !strings.Contains(out, "main") || calls(bin) != "" {
				t.Errorf("exit %d, calls %q\n%s", code, calls(bin), out)
			}
		})
		t.Run(rung+" a tag called main and no branch", func(t *testing.T) {
			t.Parallel()
			dir := leaf(t, protectedStart)
			git(t, dir, "init", "-q", "-b", "trunk")
			git(t, dir, "add", "-A")
			git(t, dir, "commit", "-q", "-m", "start")
			git(t, dir, "tag", "main", "HEAD")
			bin := t.TempDir()
			webTools(t, bin, webToolStubs)
			code, out := script(t, dir, bin, rung, "YGG_E2E_WAIT=1")
			if code == 0 || !strings.Contains(out, "has no main") || calls(bin) != "" {
				t.Errorf("exit %d, calls %q\n%s", code, calls(bin), out)
			}
		})
		// git resolves a tag before a branch: a tag main at HEAD must not hide the task's changes.
		t.Run(rung+" a tag called main at HEAD", func(t *testing.T) {
			t.Parallel()
			dir := repo(t, protectedStart)
			git(t, dir, "switch", "-q", "-c", "work")
			put(t, dir, map[string]string{".pre-commit-config.yaml": "x\n"})
			git(t, dir, "add", "--", ".pre-commit-config.yaml")
			git(t, dir, "commit", "-q", "-m", "work")
			git(t, dir, "tag", "main", "HEAD")
			bin := t.TempDir()
			webTools(t, bin, webToolStubs)
			code, out := script(t, dir, bin, rung, "YGG_E2E_WAIT=1")
			if code == 0 || !strings.Contains(out, refusal) || !strings.Contains(out, ".pre-commit-config.yaml") || calls(bin) != "" {
				t.Errorf("exit %d, calls %q\n%s", code, calls(bin), out)
			}
		})
		for name, list := range map[string]*string{"a missing list": nil, "an empty list": new(string), "a list of comments": ptr("# only a comment\n\n  \n")} {
			t.Run(rung+" "+name, func(t *testing.T) {
				t.Parallel()
				// the checks folder of the image, with the list gone or empty
				checks := t.TempDir()
				copyChecks(t, checks)
				if list != nil {
					put(t, checks, map[string]string{"protected-common": *list})
				}
				dir := repo(t, protectedStart)
				bin := t.TempDir()
				webTools(t, bin, webToolStubs)
				code, out := runScript(t, filepath.Join(checks, rung), dir, bin, "YGG_E2E_WAIT=1")
				if code == 0 || !strings.Contains(out, "protected-common") || calls(bin) != "" {
					t.Errorf("exit %d, calls %q\n%s", code, calls(bin), out)
				}
			})
		}
	}
}

func ptr(s string) *string { return &s }

// A git command that fails must fail the rung before any tool runs: it never goes on as if nothing changed.
func TestEveryRungFailsWhenGitFails(t *testing.T) {
	t.Parallel()
	for _, rung := range packRungs(t) {
		t.Run(rung, func(t *testing.T) {
			t.Parallel()
			dir := repo(t, protectedStart)
			tree := git(t, dir, "rev-parse", "main^{tree}")
			git(t, dir, "switch", "-q", "-c", "work")
			put(t, dir, map[string]string{"src/b.ts": "export const b = 1;\n"})
			git(t, dir, "add", "src/b.ts")
			git(t, dir, "commit", "-q", "-m", "work")
			obj := filepath.Join(dir, ".git", "objects", tree[:2], tree[2:])
			if err := os.Chmod(obj, 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(obj); err != nil {
				t.Fatal(err)
			}
			bin := t.TempDir()
			webTools(t, bin, webToolStubs)
			code, out := script(t, dir, bin, rung, "YGG_E2E_WAIT=1")
			if code == 0 || !strings.Contains(out, "git failed") || calls(bin) != "" {
				t.Errorf("exit %d, calls %q\n%s", code, calls(bin), out)
			}
		})
	}
}

// copyChecks copies devcontainer/checks into dir, executable as the image makes them, except the list of
// protected files.
func copyChecks(t *testing.T, dir string) {
	t.Helper()
	src := filepath.Join("devcontainer", "checks")
	err := filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dir, rel), 0o755)
		}
		if d.Name() == "protected-common" {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dir, rel), b, 0o755)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// A tag called main (a task can create one) at the task's HEAD must not hide the task's change from the
// rungs that read its base: git resolves a tag before a branch, so a plain main would give them HEAD itself.
func TestTDDAndContractFindTheBaseOnTheBranchMainNotATag(t *testing.T) {
	t.Parallel()
	start := map[string]string{"package.json": "{}", ".gitignore": "node_modules/\n", "src/a.ts": "export const a = 1;\n", "src/a.test.ts": "// test\n",
		"contracts/api.openapi.yaml": "openapi: 3.1.0\n", "src/api/schema.d.ts": "types\n"}
	t.Run("tdd", func(t *testing.T) {
		dir := repo(t, start)
		work(t, dir, map[string]string{"src/lib/greet.ts": "export const greet = 1;\n"})
		git(t, dir, "tag", "main", "HEAD")
		bin := t.TempDir()
		webTools(t, bin, map[string]string{"vitest": ""})
		code, out := script(t, dir, bin, "web-tdd.sh")
		if code == 0 || !strings.Contains(out, "changed without a new or changed unit test") {
			t.Errorf("app code with no test passed behind a tag main: exit %d\n%s", code, out)
		}
	})
	t.Run("contract", func(t *testing.T) {
		dir := repo(t, start)
		work(t, dir, map[string]string{"contracts/api.openapi.yaml": "openapi: 3.1.0\ninfo: {}\n"})
		git(t, dir, "tag", "main", "HEAD")
		bin := stubs(t, "vacuum")
		// oasdiff finds a breaking change when the two contracts it is given differ.
		stub(t, bin, "oasdiff", "if cmp -s \"$2\" \"$3\"; then echo '[]'; else echo '[{\"id\":\"x\"}]'; fi\n")
		webTools(t, bin, map[string]string{"openapi-typescript": "out=\"\"; while [ $# -gt 0 ]; do [ \"$1\" = -o ] && out=\"$2\"; shift; done\nprintf '%s\\n' types > \"$out\"\n"})
		code, out := script(t, dir, bin, "web-contract.sh")
		if !strings.Contains(out, "BREAKING") {
			t.Errorf("the contract change was not seen behind a tag main: exit %d\n%s", code, out)
		}
	})
}

// The git pathspec variables of the environment must not change what the rungs match (B-091).
func TestEveryRungRefusesAProtectedChangeWithGitPathspecVariablesSet(t *testing.T) {
	t.Parallel()
	for _, rung := range packRungs(t) {
		for _, env := range []string{"GIT_LITERAL_PATHSPECS=1", "GIT_GLOB_PATHSPECS=1", "GIT_NOGLOB_PATHSPECS=1", "GIT_ICASE_PATHSPECS=1"} {
			t.Run(rung+" "+env, func(t *testing.T) {
				t.Parallel()
				dir := repo(t, protectedStart)
				git(t, dir, "switch", "-q", "-c", "work")
				put(t, dir, map[string]string{".yamllint": "x\n", "a/b/.shellcheckrc": "x\n"})
				git(t, dir, "add", "--", ".yamllint", "a/b/.shellcheckrc")
				git(t, dir, "commit", "-q", "-m", "work")
				bin := t.TempDir()
				webTools(t, bin, webToolStubs)
				code, out := script(t, dir, bin, rung, "YGG_E2E_WAIT=1", env)
				if code == 0 || !strings.Contains(out, refusal) || !strings.Contains(out, "\n  .yamllint\n") || !strings.Contains(out, "a/b/.shellcheckrc") || calls(bin) != "" {
					t.Errorf("exit %d, calls %q\n%s", code, calls(bin), out)
				}
			})
		}
	}
}

// web-tdd.sh reads the task's app files with pathspecs of its own; GIT_LITERAL_PATHSPECS must not blind it.
func TestTDDSeesTheChangeWithGitLiteralPathspecs(t *testing.T) {
	t.Parallel()
	dir := repo(t, map[string]string{"package.json": "{}", ".gitignore": "node_modules/\n", "src/a.ts": "export const a = 1;\n", "src/a.test.ts": "// test\n"})
	work(t, dir, map[string]string{"src/lib/greet.ts": "export const greet = 1;\n"})
	bin := t.TempDir()
	webTools(t, bin, map[string]string{"vitest": ""})
	code, out := script(t, dir, bin, "web-tdd.sh", "GIT_LITERAL_PATHSPECS=1")
	if code == 0 || !strings.Contains(out, "changed without a new or changed unit test") {
		t.Errorf("app code with no test passed under GIT_LITERAL_PATHSPECS: exit %d\n%s", code, out)
	}
}

// A main with no package.json must fail the rung with a message, not silently under pipefail (B-092).
func TestProtectedSaysSoWhenMainHasNoPackageJSON(t *testing.T) {
	t.Parallel()
	dir := repo(t, map[string]string{".gitignore": "node_modules/\n", "src/a.ts": "export const a = 1;\n"})
	work(t, dir, map[string]string{"package.json": "{}"})
	code, out := script(t, dir, "", "web-protected.sh")
	if code == 0 || !strings.Contains(out, "package.json") || !strings.Contains(out, "protected:") {
		t.Errorf("exit %d, want a refusal that names package.json\n%s", code, out)
	}
}

// git ls-files failing alone, with git diff working, fails the rung (B-092). A pathspec git cannot parse
// reaches only ls-files here: an unreadable index entry is not needed, the stub below fails that one command.
func TestProtectedFailsWhenOnlyLsFilesFails(t *testing.T) {
	t.Parallel()
	dir := repo(t, protectedStart)
	git(t, dir, "switch", "-q", "-c", "work")
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	stub(t, bin, "git", "[ \"$1\" = ls-files ] && exit 128\nexec "+real+" \"$@\"\n")
	code, out := script(t, dir, bin, "web-protected.sh")
	if code == 0 || !strings.Contains(out, "git failed") || !strings.Contains(out, "ls-files") {
		t.Errorf("exit %d\n%s", code, out)
	}
}

// boundariesImage lays devcontainer/checks and the checker's project out as the image does, installs the project's
// package unless bare, and returns the path of web-boundaries.sh there. The source tree is the stack's build context,
// so nothing is installed into it.
func boundariesImage(t *testing.T, bare bool) string {
	t.Helper()
	needNode(t)
	root := t.TempDir()
	for _, dir := range []string{"checks", "screen-model"} {
		if err := os.CopyFS(filepath.Join(root, dir), os.DirFS(filepath.Join("devcontainer", dir))); err != nil {
			t.Fatal(err)
		}
	}
	if !bare {
		needPackages(t, filepath.Join(root, "screen-model"))
	}
	return filepath.Join(root, "checks", "web-boundaries.sh")
}

// todaysTemplate is a leaf made from the web template as it was before the screen model: with no mark, and with a
// component that calls the API. With mark, it holds one all the same. It is committed on main, and the work goes on a
// branch.
func todaysTemplate(t *testing.T, mark bool) string {
	t.Helper()
	dir := copyTemplate(t, "web")
	if err := os.Remove(filepath.Join(dir, "screen-model.md")); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	put(t, dir, map[string]string{"src/components/health-badge.tsx": "import { api } from \"@/lib/api\";\nexport const load = () => api.GET(\"/healthz\");\n"})
	if mark {
		put(t, dir, map[string]string{"screen-model.md": "# The screen model\n"})
	}
	git(t, dir, "init", "-q", "-b", "main")
	git(t, dir, "add", "-A", "-f")
	git(t, dir, "commit", "-q", "-m", "start")
	git(t, dir, "switch", "-q", "-c", "work")
	return dir
}

// The rung boundaries (spec §9.5, UI checks) applies to a leaf whose commit the task started from holds
// screen-model.md at its root, and passes, saying why, for any other. A task cannot switch it on or off: every web
// leaf protects that file.
func TestBoundariesApplyOnlyToALeafWhoseMainHoldsTheMark(t *testing.T) {
	t.Parallel()
	rung := boundariesImage(t, false)
	conv := converterBin(t)
	run := func(t *testing.T, rung, dir string, env ...string) (int, string, schema.CheckResult) {
		t.Helper()
		result := filepath.Join(t.TempDir(), "result.json")
		before := git(t, dir, "status", "--porcelain", "--ignored")
		code, out := runScript(t, rung, dir, "", append([]string{"YGG_CHECK_RESULT=" + result, "PATH=" + conv + ":" + os.Getenv("PATH")}, env...)...)
		if after := git(t, dir, "status", "--porcelain", "--ignored"); after != before {
			t.Errorf("the check changed the leaf:\n%s\nwas:\n%s", after, before)
		}
		b, err := os.ReadFile(result)
		if err != nil {
			t.Fatalf("no result: %v (exit %d)\n%s", err, code, out)
		}
		r, err := schema.Decode[schema.CheckResult](schema.ContractCheck, b)
		if err != nil {
			t.Fatalf("the result is not a valid ygg.check/v1: %v\n%s", err, b)
		}
		if r.Check != "boundaries" || r.ExitCode != code || r.Passed != (code == 0) {
			t.Errorf("result = check %q passed %v exit %d, the script exited %d\n%s", r.Check, r.Passed, r.ExitCode, code, b)
		}
		return code, out, r
	}
	refused := func(t *testing.T, code int, out string, r schema.CheckResult) {
		t.Helper()
		if code == 0 || !strings.Contains(out, refusal) || !strings.Contains(out, "\n  screen-model.md\n") || strings.Contains(out, "== screen boundaries") ||
			len(r.Failures) != 1 || r.Failures[0].Kind != "policy" || !strings.Contains(r.Failures[0].Message, "screen-model.md") {
			t.Errorf("exit %d, failures %+v, want the one refusal of screen-model.md\n%s", code, r.Failures, out)
		}
	}
	// A view that calls fetch, on its second line.
	crossing := map[string]string{"src/screens/home/view.tsx": "export const HomeView = () => <p />;\nexport const load = () => fetch(\"x\");\n"}
	found := func(t *testing.T, code int, out string, r schema.CheckResult) {
		t.Helper()
		const at = "src/screens/home/view.tsx:2"
		if code == 0 || !strings.Contains(out, at+": screen-model/global: ") {
			t.Errorf("exit %d, want the finding at %s\n%s", code, at, out)
		}
		for _, f := range r.Failures {
			if strings.HasPrefix(f.Location, at) && strings.Contains(f.Message+f.Test, "screen-model/global") {
				return
			}
		}
		t.Errorf("no typed failure at %s of the rule screen-model/global: %+v", at, r.Failures)
	}

	t.Run("a leaf from today's template", func(t *testing.T) {
		dir := todaysTemplate(t, false)
		put(t, dir, crossing)
		code, out, r := run(t, rung, dir)
		if code != 0 || len(r.Failures) != 0 || !strings.Contains(out, "the leaf was not made with the screen model") || !strings.Contains(out, "screen-model.md") || strings.Contains(out, "screen-model/") {
			t.Errorf("exit %d, want a pass that says why, and no finding\n%s", code, out)
		}
	})
	t.Run("a task that deletes the mark", func(t *testing.T) {
		for _, committed := range []bool{true, false} {
			dir := todaysTemplate(t, true)
			put(t, dir, crossing)
			if err := os.Remove(filepath.Join(dir, "screen-model.md")); err != nil {
				t.Fatal(err)
			}
			if committed {
				git(t, dir, "add", "-A")
				git(t, dir, "commit", "-q", "-m", "work")
			}
			code, out, r := run(t, rung, dir)
			refused(t, code, out, r)
		}
	})
	t.Run("a task that adds the mark", func(t *testing.T) {
		for _, committed := range []bool{true, false} {
			dir := todaysTemplate(t, false)
			put(t, dir, map[string]string{"screen-model.md": "# mine\n"})
			if committed {
				git(t, dir, "add", "-A")
				git(t, dir, "commit", "-q", "-m", "work")
			}
			code, out, r := run(t, rung, dir)
			refused(t, code, out, r)
		}
	})
	t.Run("no main", func(t *testing.T) {
		for _, mark := range []bool{true, false} {
			dir := todaysTemplate(t, mark)
			git(t, dir, "branch", "-q", "-D", "main")
			code, out, r := run(t, rung, dir)
			if code == 0 || !strings.Contains(out, "no main") || len(r.Failures) == 0 || strings.Contains(out, "not made with the screen model") {
				t.Errorf("mark %v: exit %d, want a failure that says there is no main\n%s", mark, code, out)
			}
		}
	})

	marked := map[string]string{"package.json": "{}", ".gitignore": "node_modules/\n", "screen-model.md": "# The screen model\n",
		"src/screens/home/view.tsx": "export const HomeView = () => <p />;\n"}
	t.Run("a leaf with the mark that crosses no line", func(t *testing.T) {
		code, out, r := run(t, rung, repo(t, marked))
		if code != 0 || len(r.Failures) != 0 || !strings.Contains(out, "screen model: ok") {
			t.Errorf("exit %d\n%s", code, out)
		}
	})
	t.Run("a leaf with the mark and a crossing", func(t *testing.T) {
		dir := repo(t, marked)
		work(t, dir, crossing)
		code, out, r := run(t, rung, dir)
		found(t, code, out, r)
		// Run by hand, with no result to write, it says the same.
		if code, out := runScript(t, rung, dir, "", "YGG_CHECK_RESULT="); code != 1 || !strings.Contains(out, "src/screens/home/view.tsx:2: screen-model/global: ") {
			t.Errorf("untyped: exit %d\n%s", code, out)
		}
	})
	// The mark counts as the commit holds it: a link or a folder of that name does not turn the check off.
	t.Run("a mark that is a link on main", func(t *testing.T) {
		files := maps.Clone(marked)
		delete(files, "screen-model.md")
		dir := leaf(t, files)
		if err := os.Symlink("package.json", filepath.Join(dir, "screen-model.md")); err != nil {
			t.Fatal(err)
		}
		git(t, dir, "init", "-q", "-b", "main")
		git(t, dir, "add", "-A")
		git(t, dir, "commit", "-q", "-m", "start")
		code, out, _ := run(t, rung, dir)
		if code == 0 || !strings.Contains(out, "screen-model.md:1: screen-model/link: ") {
			t.Errorf("exit %d, want the check to apply\n%s", code, out)
		}
	})
	// A mark of the branch main, not of the task's HEAD, a tag or the working tree, decides.
	t.Run("the mark is read at the commit the task started from", func(t *testing.T) {
		dir := repo(t, marked)
		work(t, dir, crossing)
		// main moves on without the mark, after the task started.
		git(t, dir, "switch", "-q", "main")
		git(t, dir, "rm", "-q", "screen-model.md")
		git(t, dir, "commit", "-q", "-m", "later")
		git(t, dir, "switch", "-q", "work")
		code, out, r := run(t, rung, dir)
		found(t, code, out, r)
	})
	// The git pathspec variables of the environment change nothing, as in the protected step.
	t.Run("git pathspec variables", func(t *testing.T) {
		for _, v := range []string{"GIT_LITERAL_PATHSPECS", "GIT_GLOB_PATHSPECS", "GIT_NOGLOB_PATHSPECS", "GIT_ICASE_PATHSPECS"} {
			dir := repo(t, marked)
			work(t, dir, crossing)
			code, out, r := run(t, rung, dir, v+"=1")
			found(t, code, out, r)
		}
	})
	t.Run("git cannot read the commit", func(t *testing.T) {
		real, err := exec.LookPath("git")
		if err != nil {
			t.Fatal(err)
		}
		for _, mark := range []bool{true, false} {
			files := maps.Clone(marked)
			if !mark {
				delete(files, "screen-model.md")
			}
			dir := repo(t, files)
			bin := t.TempDir()
			stub(t, bin, "git", "case \" $* \" in *\" ls-tree \"*) echo 'fatal: broken' >&2; exit 128;; esac\nexec "+real+" \"$@\"\n")
			code, out, r := run(t, rung, dir, "PATH="+bin+":"+conv+":"+os.Getenv("PATH"))
			if code == 0 || len(r.Failures) == 0 || strings.Contains(out, "not made with the screen model") {
				t.Errorf("mark %v: exit %d, want a failure\n%s", mark, code, out)
			}
		}
	})
	// A checker that dies (here, its parser is not installed) exits as one with findings does, and says none: the
	// rung fails, and its result says the check could not do its work.
	t.Run("a checker that crashes", func(t *testing.T) {
		dir := repo(t, marked)
		code, out, r := run(t, boundariesImage(t, true), dir)
		if code == 0 || len(r.Failures) != 1 || r.Failures[0].Kind != "other" || !strings.Contains(r.Failures[0].Message, "wrote no machine output") || strings.Contains(out, "screen model: ok") {
			t.Errorf("exit %d, failures %+v\n%s", code, r.Failures, out)
		}
	})
}

// The build rung of the screens (RS-T07, spec §9.5): it builds the app, with the baked configs and the theme the
// design makes, only when YGG_SCREENS lists a screen. With none listed it does nothing: not an install, not a build.
func TestScreensBuildRunsOnlyForListedScreens(t *testing.T) {
	t.Parallel()
	files := map[string]string{"package.json": "{}", ".gitignore": "node_modules/\ndist/\n"}
	run := func(t *testing.T, env ...string) (int, string, string) {
		t.Helper()
		bin := t.TempDir()
		webTools(t, bin, map[string]string{"vite": ""})
		dir := repo(t, files)
		code, out := script(t, dir, bin, "web-screens-build.sh", env...)
		if st := git(t, dir, "status", "--porcelain"); st != "" {
			t.Errorf("the rung left the leaf changed:\n%s", st)
		}
		return code, out, calls(bin)
	}

	listed := `[{"id":"home","address":"/","states":[]}]`
	code, out, got := run(t, "YGG_SCREENS="+listed)
	if code != 0 {
		t.Fatalf("a listed screen: exit %d\n%s", code, out)
	}
	if want := "npm ci --ignore-scripts --no-audit --no-fund\nvite build --config .ygg-vite.config.ts\n"; got != want {
		t.Errorf("calls = %q, want %q", got, want)
	}

	for name, env := range map[string][]string{
		"unset":         {"YGG_SCREENS="},
		"empty list":    {"YGG_SCREENS=[]"},
		"blanks":        {"YGG_SCREENS=  "},
		"empty object":  {"YGG_SCREENS={}"},
		"null":          {"YGG_SCREENS=null"},
		"empty in list": {"YGG_SCREENS=[ ]"},
	} {
		if code, out, got := run(t, env...); code != 0 || got != "" {
			t.Errorf("%s: exit %d, calls %q, want none\n%s", name, code, got, out)
		}
	}

	// A build that fails fails the rung.
	if code, out, _ := run(t, "YGG_SCREENS="+listed, "STUB_VITE_EXIT=1"); code == 0 {
		t.Errorf("a failed build passed\n%s", out)
	}
}

// The route listing and matching that web-a11y's probe uses is a library of its own (RS-T07), so the capture rung
// can use it; the probe imports it and holds no copy.
func TestTheRouteListIsALibraryThatTheA11yProbeImports(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("no node")
	}
	lib, err := filepath.Abs(filepath.Join("devcontainer", "checks", "lib", "routes.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	prog := `import * as r from ` + strconv.Quote("file://"+lib) + `;
const m = r.pattern("/posts/$id");
const ok = m.match.test("/posts/7") && !m.match.test("/posts") && m.sample === "/posts/1" &&
  r.pattern("/files/$").match.test("/files/a/b") && r.tidy("//a//b/") === "/a/b" &&
  typeof r.keepRoutes === "function" && typeof r.htmlFiles === "function";
console.log(ok ? "ok" : "bad");`
	out, err := exec.Command(node, "--input-type=module", "-e", prog).CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "ok" {
		t.Fatalf("routes.mjs: %v\n%s", err, out)
	}
	probe, err := os.ReadFile(filepath.Join("devcontainer", "checks", "lib", "a11y.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(probe), `from "./routes.mjs"`) || strings.Contains(string(probe), "function pattern(") || strings.Contains(string(probe), "function keepRoutes(") {
		t.Error("a11y.mjs does not take the route list from routes.mjs")
	}
}

// The capture rung (RS-T08, spec §9.5, "Screens, capture"): the real browser photographs each view the task lists, in
// light and dark at 390, 820 and 1280 pixels, beside the view's prototype. The app under test is a build (dist/) that
// the test writes by hand, a small page with a router of the kind the realm's apps make; the mock of the API is a
// stand-in for Prism that answers as Prism does for a contract with a security scheme and for a Prefer header.

// screensMock stands in for Prism: it logs each request with its Prefer header to calls.log and answers the status
// that header asks for, 200 otherwise, and 401 to everything when the contract it was given still has a security
// requirement, as Prism does to a request with no credentials.
const screensMock = `import sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
a = sys.argv[1:]
port = int(a[a.index("--port") + 1])
secured = any(l.strip().startswith("security:") for l in open(a[-1]))
log = sys.argv[0].rsplit("/", 1)[0] + "/calls.log"
class H(BaseHTTPRequestHandler):
    def any(self):
        prefer = self.headers.get("Prefer", "")
        code = 401 if secured else (int(prefer.split("code=")[1].split(",")[0]) if "code=" in prefer else 200)
        open(log, "a").write("mock %s %s prefer=%s -> %d\n" % (self.command, self.path, prefer, code))
        self.send_response(code)
        self.send_header("content-type", "application/json")
        self.send_header("content-length", "2")
        self.end_headers()
        self.wfile.write(b"{}")
    do_GET = do_POST = do_PUT = do_DELETE = any
    def log_message(self, *args):
        pass
ThreadingHTTPServer(("127.0.0.1", port), H).serve_forever()
`

const screensContract = `openapi: 3.1.0
info: {title: Example Studio, version: "1"}
security:
  - bearer: []
paths:
  /api/galleries:
    get:
      security:
        - key: []
      responses:
        "200": {description: ok}
  /api/galleries/{id}:
    get:
      responses:
        "200": {description: ok}
        "410": {description: gone}
components:
  securitySchemes:
    bearer: {type: http, scheme: bearer}
    key: {type: apiKey, in: header, name: X-Key}
`

// screensApp is the build the test serves: one page that makes its own router (as TanStack Router does, on
// window.__TSR_ROUTER__) and draws by the path it was opened at. A block is green when the API answered 200, orange for
// 410 and red otherwise; the page is white, or black in the dark.
func screensApp(leak int) string {
	return `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>Example Studio</title>
<style>
html{background:#fff}
[data-theme=dark]{background:#000}
@media (prefers-color-scheme: dark){html{background:#000}}
body{margin:0;min-height:500px}
.s{float:left;width:100px;height:100px;background:#888}
.i{float:left;width:50px;height:50px;display:block}
</style></head><body><main id="m"></main><script>
window.__TSR_ROUTER__ = { basepath: "", routesByPath: { "/": {}, "/galleries/$id": {}, "/old": {}, "/new": {}, "/tall": {}, "/leak": {}, "/hang": {}, "/boom": {}, "/settings": {}, "/account": {}, "/vault": {}, "/login": {}, "/icons": {} } };
const p = location.pathname, m = document.getElementById("m");
const colour = (s) => (s === 200 ? "#0a0" : s === 410 ? "#f80" : "#e00");
function block(url, id) {
  const d = document.createElement("div");
  d.className = "s"; d.id = id; m.appendChild(d);
  fetch(url).then((r) => { d.style.background = colour(r.status); }).catch(() => { d.style.background = "#e00"; });
}
if (p === "/") { block("/api/galleries", "a"); block("/api/galleries/sample", "b"); }
else if (p === "/old") location.replace("/new");
else if (p === "/tall") document.body.style.height = "3000px";
else if (p === "/boom") setTimeout(() => { throw new Error("boom"); }, 50);
else if (p === "/leak") {
  const L = "http://127.0.0.1:` + strconv.Itoa(leak) + `";
  fetch(L + "/fetch", { mode: "no-cors" }).catch(() => {});
  try { new WebSocket("ws://127.0.0.1:` + strconv.Itoa(leak) + `/ws"); } catch (e) {}
  for (const src of ["/logo.png", "/missing.png", L + "/img.png"]) { const i = new Image(); i.className = "i"; i.src = src; m.appendChild(i); }
  const s = document.createElement("script"); s.src = L + "/x.js"; document.head.appendChild(s);
  const f = document.createElement("iframe"); f.src = L + "/frame"; document.body.appendChild(f);
}
else if (p === "/icons") {
  // The company's icons, by name, as the template's Icon draws them: two sections, and the sun outside any.
  m.innerHTML = '<section aria-label="Uploads"><svg data-icon="check"></svg></section>' +
    '<section><h2>Actions</h2><svg data-icon="trash"></svg><svg data-icon="star"></svg></section><svg data-icon="sun"></svg>';
}
else if (p === "/hang") { while (true) {} }
else if (p === "/settings" || p === "/account" || p === "/vault") {
  // The guards read the browser: a key of localStorage, a cookie, and a name that the realm does not prepare.
  const ok = p === "/settings" ? localStorage.getItem("session") === "sample"
    : p === "/account" ? document.cookie.split("; ").includes("session=sample")
    : localStorage.getItem("token") !== null;
  if (ok) { const d = document.createElement("div"); d.className = "s"; d.id = "in"; d.style.background = "#0a0"; m.appendChild(d); }
  else location.replace("/login?next=" + p);
}
</script></body></html>
`
}

const screensPrototype = `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>Example Studio</title>
<style>body{margin:0;min-height:300px}.p{width:100px;height:100px;background:#00f}</style></head>
<body><div class="p"></div><script>document.querySelector(".p").style.background = "#f00"</script></body></html>
`

type screensView struct {
	ID        string         `json:"id"`
	State     string         `json:"state,omitempty"`
	Address   string         `json:"address"`
	Answer    map[string]any `json:"answer,omitempty"`
	Prototype string         `json:"prototype"`
}

// screensLeaf is a leaf with a build, a contract that has a security scheme and the prototype pages Odin would
// write; and the stand-in for Prism and the listener that no request of the page may reach.
func screensLeaf(t *testing.T, leak int) (dir, bin string) {
	t.Helper()
	needPython(t)
	red := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for i := range red.Pix {
		red.Pix[i] = []uint8{255, 0, 0, 255}[i%4]
	}
	var logo bytes.Buffer
	if err := png.Encode(&logo, red); err != nil {
		t.Fatal(err)
	}
	dir = repo(t, map[string]string{"package.json": "{}", ".gitignore": "node_modules/\ndist/\n.ygg-inputs/\n",
		"contracts/api.openapi.yaml": screensContract})
	put(t, dir, map[string]string{"dist/index.html": screensApp(leak), "dist/logo.png": logo.String(),
		".ygg-inputs/ui-design/ui/home.html": screensPrototype})
	bin = t.TempDir()
	put(t, bin, map[string]string{"mock.py": screensMock})
	stub(t, bin, "prism", "echo \"prism $*\" >> \"$(dirname \"$0\")/calls.log\"\nexec python3 \"$(dirname \"$0\")/mock.py\" \"$@\"\n")
	return dir, bin
}

// listener counts every request that reaches it, of any kind.
func listener(t *testing.T) (port int, hits *atomic.Int32) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	hits = new(atomic.Int32)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) })}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return ln.Addr().(*net.TCPAddr).Port, hits
}

func screensName(id, state, mode string, width int, side string) string {
	if state == "" {
		state = "_"
	}
	return fmt.Sprintf("%s.%s.%s.%d.%s.png", id, state, mode, width, side)
}

func readPicture(t *testing.T, folder, name string) image.Image {
	t.Helper()
	f, err := os.Open(filepath.Join(folder, name))
	if err != nil {
		t.Fatalf("the rung wrote no %s: %v", name, err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("%s is no PNG: %v", name, err)
	}
	return img
}

func pixel(img image.Image, x, y int) [3]uint8 {
	c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
	return [3]uint8{c.R, c.G, c.B}
}

// runScreens runs web-screens.sh from the image layout, in dir, with the views and the real browser. With no
// browser the test skips (YGG_REQUIRE_BROWSER makes that a failure).
func runScreens(t *testing.T, check, dir, bin string, views []screensView, env ...string) (code int, out, captures string, r schema.CheckResult) {
	t.Helper()
	conv := converterBin(t)
	listed, err := json.Marshal(views)
	if err != nil {
		t.Fatal(err)
	}
	captures = filepath.Join(t.TempDir(), "ygg-captures")
	result := filepath.Join(t.TempDir(), "result.json")
	env = append([]string{"YGG_SCREENS=" + string(listed), "YGG_CAPTURES=" + captures, "YGG_MOCK_PORT=" + strconv.Itoa(freePort(t)), "YGG_APP_PORT=" + strconv.Itoa(freePort(t)),
		"YGG_E2E_WAIT=20", "YGG_CHECK_RESULT=" + result, "PATH=" + conv + ":" + bin + ":" + os.Getenv("PATH")}, env...)
	code, out = runScript(t, filepath.Join(filepath.Dir(check), "web-screens.sh"), dir, bin, env...)
	if strings.Contains(out, "screens: no browser") && os.Getenv("YGG_REQUIRE_BROWSER") == "" {
		t.Skipf("no browser for the check's Playwright (set YGG_REQUIRE_BROWSER to fail instead):\n%.1500s", out)
	}
	if st := git(t, dir, "status", "--porcelain"); st != "" {
		t.Errorf("the rung left the leaf changed:\n%s", st)
	}
	if b, err := os.ReadFile(result); err == nil {
		r, err = schema.Decode[schema.CheckResult](schema.ContractCheck, b)
		if err != nil {
			t.Fatalf("the result is not a valid ygg.check/v1: %v\n%s", err, b)
		}
		if r.Check != "screens" {
			t.Errorf("the result is of the check %q", r.Check)
		}
	} else {
		t.Fatalf("no result at $YGG_CHECK_RESULT: %v\n%s", err, out)
	}
	return code, out, captures, r
}

// The icons of a screen's prototype are in its built page, by name, in the same section (change product-icons): a
// section is known by its label, or its first heading. An icon of a section the built page does not have is looked
// for in the whole page. More icons in the built page are no finding.
func TestScreensFindEachIconOfThePrototypeInTheBuiltPage(t *testing.T) {
	t.Parallel()
	check := a11yImage(t)
	dir, bin := screensLeaf(t, 1)
	put(t, dir, map[string]string{".ygg-inputs/ui-design/ui/icons.html": `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>Icons</title></head><body><main>
<section aria-label="Uploads"><svg data-icon="check" viewBox="0 0 1 1"></svg><svg data-icon="upload" viewBox="0 0 1 1"></svg></section>
<section><h2>Actions</h2><svg data-icon="trash" viewBox="0 0 1 1"></svg></section>
<section aria-label="Theme"><svg data-icon="sun" viewBox="0 0 1 1"></svg><svg data-icon="moon" viewBox="0 0 1 1"></svg></section>
</main></body></html>`})
	code, out, _, r := runScreens(t, check, dir, bin, []screensView{{ID: "icons", Address: "/icons", Prototype: "icons.html"}})
	got := messages(r)
	if code == 0 || r.Passed {
		t.Fatalf("exit %d: want findings\n%s\n%s", code, got, out)
	}
	for _, want := range []string{`the prototype's icon "upload" in the section "Uploads" is not in the built page`, `the prototype's icon "moon" in the section "Theme" is not in the built page`} {
		if !strings.Contains(got, want) || !strings.Contains(got, `<Icon name=`) {
			t.Errorf("want the finding %q\n%s", want, got)
		}
	}
	for _, not := range []string{`"check"`, `"trash"`, `"sun"`, `"star"`} {
		if strings.Contains(got, "icon "+not) {
			t.Errorf("a finding names the icon %s, which the built page has where it should be\n%s", not, got)
		}
	}
}

func TestScreensArePhotographedInBothModesBesideThePrototype(t *testing.T) {
	t.Parallel()
	check := a11yImage(t)
	widths := []int{390, 820, 1280}
	modes := []string{"light", "dark"}

	// Two views of one address, one of them with a failure state, and a page taller than a picture holds. The contract has
	// a security scheme, which a mock would answer with 401: the rung gives the page the success answer instead.
	t.Run("each view, in both modes and every width, with its prototype", func(t *testing.T) {
		leak, hits := listener(t)
		dir, bin := screensLeaf(t, leak)
		views := []screensView{
			{ID: "home", Address: "/", Prototype: "home.html"},
			{ID: "home", State: "expired", Address: "/", Answer: map[string]any{"method": "GET", "path": "/api/galleries/{id}", "status": 410}, Prototype: "home.html"},
			{ID: "tall", Address: "/tall", Prototype: "home.html"},
		}
		code, out, captures, r := runScreens(t, check, dir, bin, views)
		if code != 0 || !r.Passed {
			t.Fatalf("exit %d\n%s\n%s", code, messages(r), out)
		}
		entries, _ := os.ReadDir(captures)
		if len(entries) != len(views)*len(modes)*len(widths)*2 {
			t.Errorf("%d files in the capture folder, want %d", len(entries), len(views)*len(modes)*len(widths)*2)
		}
		for _, v := range views {
			for _, mode := range modes {
				for _, w := range widths {
					for _, side := range []string{"built", "prototype"} {
						name := screensName(v.ID, v.State, mode, w, side)
						img := readPicture(t, captures, name)
						b := img.Bounds()
						if b.Dx() != w || b.Dy() > 1632 || b.Dy() < 40 {
							t.Errorf("%s is %dx%d, want %d wide and at most 1632 high", name, b.Dx(), b.Dy(), w)
						}
						if st, _ := os.Stat(filepath.Join(captures, name)); st.Size() > 2<<20 {
							t.Errorf("%s is %d bytes, over 2 MiB", name, st.Size())
						}
						switch {
						case side == "prototype":
							// Scripts are off: the page's own script that turns the block red does not run. The caption is
							// 32 pixels, outside the page: the page's 900 (the browser's window, since the page is shorter) follow it.
							if got := pixel(img, 50, 32+50); got != [3]uint8{0, 0, 255} || b.Dy() != 932 {
								t.Errorf("%s: block %v and height %d, want blue and 932", name, got, b.Dy())
							}
						case v.ID == "tall":
							if b.Dy() != 1632 {
								t.Errorf("%s is %d high, want 1632: the page cut at 1600 under a caption of 32", name, b.Dy())
							}
						default:
							want := [3]uint8{255, 255, 255}
							if mode == "dark" {
								want = [3]uint8{0, 0, 0}
							}
							if got := pixel(img, w-5, 32+300); got != want || b.Dy() != 932 {
								t.Errorf("%s: background %v and height %d, want %v and 932", name, got, b.Dy(), want)
							}
							// A has the success answer, though the contract asks for credentials; B too, but for the view with
							// the state, which has the named answer.
							a, bb := pixel(img, 50, 32+50), pixel(img, 150, 32+50)
							wantB := [3]uint8{0, 170, 0}
							if v.State != "" {
								wantB = [3]uint8{255, 136, 0}
							}
							if a != [3]uint8{0, 170, 0} || bb != wantB {
								t.Errorf("%s: blocks %v and %v, want green and %v", name, a, bb, wantB)
							}
						}
					}
				}
			}
		}
		got := calls(bin)
		// The mock is asked for the contract's paths, /api included: the preview server changes nothing of them.
		if strings.Contains(got, "mock GET /api/galleries prefer=code") || strings.Count(got, "mock GET /api/galleries/sample prefer=code=410 -> 410") == 0 ||
			strings.Contains(got, "-> 401") {
			t.Errorf("the mock was asked wrong:\n%s", got)
		}
		if strings.Contains(got, "contracts/api.openapi.yaml") {
			t.Errorf("the mock was given the leaf's contract, not a copy without credentials:\n%s", got)
		}
		if hits.Load() != 0 {
			t.Error("a listener outside the app was reached")
		}
	})

	// An address no route matches is a finding that names the screen and the address; no picture of it is kept. A
	// prototype that is not there is a finding too.
	t.Run("an unrouted address", func(t *testing.T) {
		dir, bin := screensLeaf(t, 1)
		views := []screensView{
			{ID: "missing-page", Address: "/nowhere/at-all", Prototype: "home.html"},
			{ID: "no-proto", Address: "/tall", Prototype: "gone.html"},
		}
		code, out, captures, r := runScreens(t, check, dir, bin, views)
		got := messages(r)
		if code == 0 || r.Passed || !strings.Contains(got, `lint: screens: missing-page: the address /nowhere/at-all matches no route of the app's router`) ||
			!strings.Contains(got, "no-proto") || !strings.Contains(got, "gone.html") {
			t.Errorf("exit %d\n%s\n%s", code, got, out)
		}
		for _, name := range []string{screensName("missing-page", "", "light", 1280, "built"), screensName("missing-page", "", "light", 1280, "prototype")} {
			if _, err := os.Stat(filepath.Join(captures, name)); err == nil {
				t.Errorf("%s was written for a screen with no route", name)
			}
		}
	})

	// A page that sends the browser elsewhere: the caption says both paths. A page that raises an error: the caption says
	// how many.
	t.Run("a redirect and an error", func(t *testing.T) {
		dir, bin := screensLeaf(t, 1)
		views := []screensView{
			{ID: "moved", Address: "/old", Prototype: "home.html"},
			{ID: "boom", Address: "/boom", Prototype: "home.html"},
		}
		code, out, captures, r := runScreens(t, check, dir, bin, views)
		if code != 0 || !r.Passed {
			t.Fatalf("exit %d\n%s\n%s", code, messages(r), out)
		}
		for _, name := range []string{screensName("moved", "", "dark", 820, "built"), screensName("boom", "", "light", 390, "built")} {
			readPicture(t, captures, name)
		}
		for _, want := range []string{"screens: wrote " + screensName("moved", "", "dark", 820, "built") + ": screen moved | state none | dark | 820px | built | address /old, shown at /new",
			"screens: wrote " + screensName("boom", "", "light", 390, "built") + ": screen boom | state none | light | 390px | built | 1 error"} {
			if !strings.Contains(out, want) {
				t.Errorf("the log lacks %q:\n%s", want, out)
			}
		}
		if strings.Contains(out, screensName("moved", "", "dark", 820, "prototype")+": screen moved | state none | dark | 820px | prototype | address") {
			t.Error("a prototype's caption names a redirect")
		}
	})

	// RS-T19 (spec §9.5): before it loads a view, the rung writes a fixed sample session and nothing else: localStorage
	// `session` = `sample` and the cookie `session=sample`. A guard that reads either shows the screen (a green block);
	// a guard that needs another name still redirects to the sign-in page, and the caption says so.
	t.Run("the prepared session", func(t *testing.T) {
		dir, bin := screensLeaf(t, 1)
		views := []screensView{
			{ID: "settings", Address: "/settings", Prototype: "home.html"},
			{ID: "account", Address: "/account", Prototype: "home.html"},
			{ID: "vault", Address: "/vault", Prototype: "home.html"},
		}
		code, out, captures, r := runScreens(t, check, dir, bin, views)
		if code != 0 || !r.Passed {
			t.Fatalf("exit %d\n%s\n%s", code, messages(r), out)
		}
		for _, id := range []string{"settings", "account"} {
			name := screensName(id, "", "light", 1280, "built")
			if got := pixel(readPicture(t, captures, name), 50, 32+50); got != [3]uint8{0, 170, 0} {
				t.Errorf("%s: block %v, want green: the screen was not photographed signed in", name, got)
			}
			if strings.Contains(out, "screens: wrote "+name+": screen "+id+" | state none | light | 1280px | built | address") {
				t.Errorf("%s: the caption shows a redirect", name)
			}
		}
		name := screensName("vault", "", "light", 1280, "built")
		if got := pixel(readPicture(t, captures, name), 50, 32+50); got == [3]uint8{0, 170, 0} {
			t.Errorf("%s: a guard on another name showed the screen", name)
		}
		if want := "screens: wrote " + name + ": screen vault | state none | light | 1280px | built | address /vault, shown at /login?next=/vault"; !strings.Contains(out, want) {
			t.Errorf("the log lacks %q:\n%s", want, out)
		}
	})

	// The page asks for a server, a script, a frame and a socket outside the app, and for images: one the build holds, one
	// it does not, one outside. Nothing outside is reached; the two images that are not the build's show a placeholder.
	t.Run("an outside request", func(t *testing.T) {
		leak, hits := listener(t)
		dir, bin := screensLeaf(t, leak)
		code, out, captures, r := runScreens(t, check, dir, bin, []screensView{{ID: "leaky", Address: "/leak", Prototype: "home.html"}})
		if code != 0 || !r.Passed {
			t.Fatalf("exit %d\n%s\n%s", code, messages(r), out)
		}
		if n := hits.Load(); n != 0 {
			t.Errorf("%d requests reached a server outside the app", n)
		}
		img := readPicture(t, captures, screensName("leaky", "", "light", 1280, "built"))
		if got := pixel(img, 25, 32+25); got != [3]uint8{255, 0, 0} {
			t.Errorf("the image the build holds is %v, want red", got)
		}
		for _, x := range []int{75, 125} {
			if got := pixel(img, x, 32+25); got[0] != got[1] || got[1] != got[2] || got[0] < 60 || got[0] > 240 {
				t.Errorf("the image at x=%d is %v, want the placeholder's grey", x, got)
			}
		}
	})

	// A page that never stops is a finding that names the screen, and the rung ends.
	t.Run("a page that never stops", func(t *testing.T) {
		dir, bin := screensLeaf(t, 1)
		start := time.Now()
		code, out, _, r := runScreens(t, check, dir, bin, []screensView{{ID: "forever", Address: "/hang", Prototype: "home.html"}}, "YGG_SCREENS_PAGE_MS=2000")
		if code == 0 || r.Passed || !strings.Contains(messages(r), "lint: screens: forever: the page did not settle") {
			t.Errorf("exit %d\n%s\n%s", code, messages(r), out)
		}
		if took := time.Since(start); took > 90*time.Second {
			t.Errorf("the rung took %v for one page that never stops", took)
		}
	})
}

// screensOdinsPage is a prototype page as Odin writes one (odin internal/uipage): its head names the four stylesheets
// that Odin writes beside it.
func screensOdinsPage(body string) string {
	return `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Example Studio</title>
<link rel="stylesheet" href="fonts.css">
<link rel="stylesheet" href="tokens.css">
<link rel="stylesheet" href="components.css">
<link rel="stylesheet" href="recipes.css">
</head>
<body>
` + body + `
</body>
</html>
`
}

// screensPlaceholder is the picture Odin writes where the product will show a user's photo (odin internal/uipage).
const screensPlaceholder = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 4 3" width="400" height="300"><rect width="4" height="3" fill="#808080" fill-opacity="0.25"/></svg>` + "\n"

// The prototype's side of the capture rung (spec §9.5). The reviewers compare the built screen with the picture of
// its prototype, and Odin writes a prototype page beside what it loads: the stylesheets, the fonts, the logo of each
// mode and the placeholder picture. So the picture is of the page with the files of its folder, and of nothing else.
func TestScreensPrototypeIsPhotographedWithItsFolderAndNothingElse(t *testing.T) {
	t.Parallel()
	check := a11yImage(t)
	widths := []int{390, 820, 1280}
	modes := []string{"light", "dark"}
	near := func(got, want [3]uint8) bool {
		for i := range got {
			if d := int(got[i]) - int(want[i]); d < -2 || d > 2 {
				return false
			}
		}
		return true
	}

	// The folder as Odin writes it from a design input (the first fixture input): its tokens.css, its fonts.css with the
	// fonts, its logo of each mode. components.css and recipes.css are the test's, for a layout it can measure: the logo at
	// the top left, a block in the accent under it, six lines of the same words, a photo. A line is as wide as its words
	// and filled, words too, with one colour: the first is in the display face of fonts.css and the second in what the
	// browser draws without that face; the third and the fourth are the body's face and what the browser draws without it.
	// The fifth takes the body's slanted face, a file of its own, only once the mode is set on the root: the page has
	// loaded by then, and the picture still waits for the face. The sixth is what the browser draws without it.
	// A second page is higher than the window, and that same late face decides how high: one line of very large words
	// above a band of 20 pixels. The picture ends with the band, so the page was measured with its faces loaded.
	t.Run("the stylesheets, the fonts and the logo of the mode", func(t *testing.T) {
		dir, bin := screensLeaf(t, 1)
		files := map[string]string{
			"styled.html": screensOdinsPage(`<header><img class="logo" src="logo/logo.svg" alt="Example Studio" data-logo="light"><img class="logo" src="logo/logo-dark.svg" alt="Example Studio" data-logo="dark"></header>
<main><div class="ds-swatch"></div>
<p class="line display">Example Studio</p><p class="line no-display">Example Studio</p>
<p class="line body">Example Studio</p><p class="line no-body">Example Studio</p>
<p class="line late">Example Studio</p><p class="line no-late">Example Studio</p>
<img class="photo" src="placeholder.svg" alt=""></main>`),
			"high.html":      screensOdinsPage(`<main><p class="grow">Eg</p><div class="band"></div></main>`),
			"components.css": ".ds-swatch { width: 100px; height: 100px; background: var(--color-accent); }\n",
			"recipes.css": `body { margin: 0; background: var(--color-bg); color: var(--color-text); font-family: var(--font-body); }
:root[data-theme="dark"] [data-logo="light"], :root[data-theme="light"] [data-logo="dark"] { display: none !important; }
@media (prefers-color-scheme: dark) { :root:not([data-theme="light"]) [data-logo="light"] { display: none !important; } }
@media not all and (prefers-color-scheme: dark) { :root:not([data-theme="dark"]) [data-logo="dark"] { display: none !important; } }
.logo { display: block; width: 120px; height: 40px; }
.line { display: block; width: fit-content; height: 60px; margin: 0; font-size: 32px; font-weight: 400; line-height: 60px; white-space: nowrap; background: #f0f; color: #f0f; }
.display { font-family: var(--font-display); }
.no-display { font-family: Georgia, serif; }
.body { font-family: var(--font-body); }
.no-body { font-family: system-ui, sans-serif; }
.late, .no-late { font-family: system-ui, sans-serif; font-style: italic; }
:root[data-theme] .late { font-family: var(--font-body); }
.photo { display: block; width: 100px; height: 75px; }
.grow { margin: 0; overflow: hidden; font-family: system-ui, sans-serif; font-style: italic; font-size: 800px; line-height: normal; white-space: nowrap; }
:root[data-theme] .grow { font-family: var(--font-body); }
.band { height: 20px; background: #f0f; }
`,
			"placeholder.svg": screensPlaceholder,
		}
		for _, name := range []string{"tokens.css", "fonts.css", "logo/logo.svg", "logo/logo-dark.svg", "fonts/figtree/web/Figtree[wght].woff2",
			"fonts/figtree/web/Figtree-Italic[wght].woff2", "fonts/youngserif/web/YoungSerif-Regular.woff2"} {
			b, err := os.ReadFile(filepath.Join("testdata", "design-input", name))
			if err != nil {
				t.Fatal(err)
			}
			files[name] = string(b)
		}
		put(t, filepath.Join(dir, ".ygg-inputs", "ui-design", "ui"), files)
		views := []screensView{{ID: "styled", Address: "/", Prototype: "styled.html"}, {ID: "high", Address: "/", Prototype: "high.html"}}
		code, out, captures, r := runScreens(t, check, dir, bin, views)
		if code != 0 || !r.Passed {
			t.Fatalf("exit %d\n%s\n%s", code, messages(r), out)
		}
		// The colours are the fixture's: the accent and the ground of tokens.css in each mode, and the circle of the logo's
		// file of the mode. The photo is Odin's placeholder, a quarter of a mid grey over the ground.
		type colours struct{ logo, accent, ground, photo [3]uint8 }
		want := map[string]colours{
			"light": {logo: [3]uint8{0x1f, 0x6f, 0x5c}, accent: [3]uint8{0x1f, 0x6f, 0x5c}, ground: [3]uint8{0xfb, 0xf9, 0xf6}, photo: [3]uint8{220, 219, 217}},
			"dark":  {logo: [3]uint8{0x5c, 0xc2, 0xa6}, accent: [3]uint8{0x5c, 0xc2, 0xa6}, ground: [3]uint8{0x14, 0x12, 0x10}, photo: [3]uint8{47, 46, 44}},
		}
		for _, mode := range modes {
			for _, w := range widths {
				name := screensName("styled", "", mode, w, "prototype")
				img := readPicture(t, captures, name)
				if b := img.Bounds(); b.Dx() != w || b.Dy() != 932 {
					t.Errorf("%s is %dx%d, want %dx932: the window's 900 under the caption's 32", name, b.Dx(), b.Dy(), w)
				}
				// The caption is 32 pixels, outside the page.
				at := func(x, y int) [3]uint8 { return pixel(img, x, 32+y) }
				// wide is how far the line at y goes from the left side.
				wide := func(y int) int {
					x := 0
					for x < w && at(x, y) == [3]uint8{255, 0, 255} {
						x++
					}
					return x
				}
				c := want[mode]
				if got := at(20, 20); got != c.logo {
					t.Errorf("%s: the logo's circle is %v, want %v: the logo's file of %s mode is not the one shown", name, got, c.logo, mode)
				}
				if accent, ground := at(50, 90), at(w-5, 90); accent != c.accent || ground != c.ground {
					t.Errorf("%s: the block is %v and the ground %v, want %v and %v: the colours of tokens.css in %s mode", name, accent, ground, c.accent, c.ground, mode)
				}
				display, noDisplay, body, noBody := wide(170), wide(230), wide(290), wide(350)
				if display == 0 || noDisplay == 0 || display == noDisplay {
					t.Errorf("%s: the line in the display face is %d wide, and %d without the face: the face of fonts.css is not used", name, display, noDisplay)
				}
				if body == 0 || noBody == 0 || body == noBody {
					t.Errorf("%s: the line in the body's face is %d wide, and %d without the face: the face of fonts.css is not used", name, body, noBody)
				}
				if late, noLate := wide(410), wide(470); late == 0 || noLate == 0 || late == noLate {
					t.Errorf("%s: the line in the slanted face is %d wide, and %d without the face: the picture did not wait for a face that the mode asked for", name, late, noLate)
				}
				if got := at(50, 537); !near(got, c.photo) {
					t.Errorf("%s: the photo is %v, want about %v: the placeholder picture of the folder, as the page shows it", name, got, c.photo)
				}
				name = screensName("high", "", mode, w, "prototype")
				img = readPicture(t, captures, name)
				band, high := [3]uint8{255, 0, 255}, img.Bounds().Dy()
				if high <= 932 || high > 1632 || pixel(img, 5, high-1) != band || pixel(img, 5, high-20) != band || pixel(img, 5, high-21) == band {
					t.Errorf("%s is %d high and does not end with the page's band of 20 pixels: the page was measured before its faces were loaded", name, high)
				}
			}
		}
		// The names and the caption are as they were.
		name := screensName("styled", "", "dark", 820, "prototype")
		if want := "screens: wrote " + name + ": screen styled | state none | dark | 820px | prototype\n"; !strings.Contains(out, want) {
			t.Errorf("the log lacks %q:\n%s", want, out)
		}
		if entries, _ := os.ReadDir(captures); len(entries) != len(views)*len(modes)*len(widths)*2 {
			t.Errorf("%d files in the capture folder, want %d", len(entries), len(views)*len(modes)*len(widths)*2)
		}
	})

	// The page names a server and files outside its folder, in every way a page without script can: beside the folder
	// and above it with ../, with an encoded ../, with a file address, through a link of the folder, and from a
	// stylesheet of the folder. None is loaded and the server is never reached; what the folder holds is loaded. A row
	// of blocks shows it: a stylesheet that loads turns its block from blue to green (the folder's) or red (another's);
	// then the pictures, each on blue, the folder's green and the others red. The page also asks to go to another page.
	// The pinned browser has a refusal of its own for a request from a page of the network to this machine (Local
	// Network Access), which would keep the test's server unreached whatever the rung did. So this run starts the same
	// browser with that refusal off (a module around the baked Playwright, named in YGG_PLAYWRIGHT): the rung's own
	// guard is then all that stands before the server.
	t.Run("nothing outside the folder loads", func(t *testing.T) {
		around := filepath.Join(t.TempDir(), "playwright.cjs")
		baked := filepath.Join(filepath.Dir(filepath.Dir(check)), "a11y", "node_modules", "playwright-core")
		put(t, filepath.Dir(around), map[string]string{"playwright.cjs": `const baked = require(` + strconv.Quote(baked) + `);
module.exports = { chromium: { launch: (options = {}) => baked.chromium.launch({ ...options, args: [...(options.args ?? []), "--disable-features=LocalNetworkAccessChecks"] }) } };
`})
		port, hits := listener(t)
		server := "http://127.0.0.1:" + strconv.Itoa(port)
		dir, bin := screensLeaf(t, 1)
		input := filepath.Join(dir, ".ygg-inputs", "ui-design")
		red := func(class string) string { return "." + class + " { background: #f00; }\n" }
		picture := func(fill string) string {
			return `<svg xmlns="http://www.w3.org/2000/svg" width="30" height="30"><rect width="30" height="30" fill="` + fill + `"/></svg>`
		}
		leaks := []string{"outside", "above", "encoded", "file", "linked", "imported"}
		blocks := `<div class="b inside"></div>`
		for _, class := range leaks {
			blocks += `<div class="b ` + class + `"></div>`
		}
		put(t, dir, map[string]string{".ygg-inputs/above.css": red("above")})
		put(t, input, map[string]string{
			"outside.css": red("outside"), "encoded.css": red("encoded"), "file.css": red("file"), "linked.css": red("linked"), "imported.css": red("imported"),
			"outside.svg": picture("#f00"),
			"ui/inside.css": `@import url("` + server + `/import.css");
@import url("..%2fimported.css");
@font-face { font-family: "Leak"; src: url("` + server + `/face.woff2") format("woff2"); }
body { font-family: "Leak", sans-serif; background: url("` + server + `/ground.png"); }
.inside { background: #0a0; }
`,
			"ui/inside.svg": picture("#0a0"),
			"ui/other.html": `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>Example Studio</title></head><body style="margin:0;background:#f00"></body></html>`,
			"ui/leak.html": `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>Example Studio</title>
<meta http-equiv="refresh" content="0; url=other.html">
<style>body{margin:0}.b,.i{display:block;float:left;width:30px;height:30px;background:#00f}.rest{clear:both}</style>
<link rel="stylesheet" href="inside.css">
<link rel="stylesheet" href="` + server + `/sheet.css">
<link rel="stylesheet" href="../outside.css">
<link rel="stylesheet" href="../../above.css">
<link rel="stylesheet" href="..%2fencoded.css">
<link rel="stylesheet" href="file://` + filepath.Join(input, "file.css") + `">
<link rel="stylesheet" href="link.css">
<link rel="preload" as="image" href="` + server + `/preload.png">
<link rel="icon" href="` + server + `/icon.png">
</head><body>` + blocks + `
<img class="i" src="inside.svg" alt=""><img class="i" src="` + server + `/picture.svg" alt=""><img class="i" src="..%2foutside.svg" alt=""><img class="i" src="file://` + filepath.Join(input, "outside.svg") + `" alt="">
<div class="rest"><p>Example Studio</p>
<img srcset="` + server + `/set.png 2x" alt=""><picture><source srcset="` + server + `/source.png"><img alt=""></picture>
<iframe src="` + server + `/frame"></iframe><iframe src="other.html"></iframe>
<object data="` + server + `/object"></object><embed src="` + server + `/embed">
<video poster="` + server + `/poster.png" src="` + server + `/video.mp4" autoplay></video><audio src="` + server + `/audio.mp3" autoplay></audio>
<form action="` + server + `/form"><input name="q"></form><a href="` + server + `/link" ping="` + server + `/ping">Example Studio</a>
</div></body></html>
`,
		})
		if err := os.Symlink(filepath.Join(input, "linked.css"), filepath.Join(input, "ui", "link.css")); err != nil {
			t.Fatal(err)
		}
		code, out, captures, r := runScreens(t, check, dir, bin, []screensView{{ID: "leaky", Address: "/", Prototype: "leak.html"}}, "YGG_PLAYWRIGHT="+around)
		if code != 0 || !r.Passed {
			t.Fatalf("exit %d\n%s\n%s", code, messages(r), out)
		}
		if n := hits.Load(); n != 0 {
			t.Errorf("%d requests reached a server outside the folder", n)
		}
		blue, green := [3]uint8{0, 0, 255}, [3]uint8{0, 170, 0}
		for _, mode := range modes {
			for _, w := range widths {
				name := screensName("leaky", "", mode, w, "prototype")
				img := readPicture(t, captures, name)
				// Block and picture n are 30 pixels wide, side by side from the left, under the caption. The place is read
				// low and to the right: the browser draws its own mark at the top left of a picture that did not load.
				at := func(n int) [3]uint8 { return pixel(img, 30*n+22, 32+22) }
				if got := at(0); got != green {
					t.Errorf("%s: the block of the folder's stylesheet is %v, want green: the stylesheet was not loaded, or the picture is not of the page asked for", name, got)
				}
				for i, class := range leaks {
					if got := at(1 + i); got != blue {
						t.Errorf("%s: the block of %s.css is %v, want blue: a stylesheet outside the folder was loaded", name, class, got)
					}
				}
				if got := at(1 + len(leaks)); got != green {
					t.Errorf("%s: the picture of the folder is %v, want green", name, got)
				}
				for i, from := range []string{"the server", "beside the folder", "a file address"} {
					if got := at(2 + len(leaks) + i); got != blue {
						t.Errorf("%s: the picture from %s is %v, want the blue under it: it was loaded, or another picture stands for it", name, from, got)
					}
				}
			}
		}
	})
}

// The script around the browser's side (RS-T08): it does nothing but empty its folder when the task lists no screen; with
// views it gives the mock a copy of the contract with no credentials, serves the build with the baked server, runs the
// browser's side from the image, and turns each finding into a failure. A stand-in plays the browser's side here.
func TestScreensRungEmptiesItsFolderAndTurnsFindingsIntoFailures(t *testing.T) {
	t.Parallel()
	needPython(t)
	conv := converterBin(t)
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	listed := `[{"id":"home","address":"/","prototype":"home.html"}]`
	run := func(t *testing.T, captures string, env ...string) (int, string, string, schema.CheckResult) {
		t.Helper()
		bin := t.TempDir()
		stub(t, bin, "prism", serve("--port"))
		stub(t, bin, "node", `case "$1" in
  */lib/contract.mjs)
    echo "contract $2" >> "`+bin+`/calls.log"
    cp "$2" "$3"
    exit 0 ;;
  */lib/screens.mjs)
    echo "probe $1 $2 $3 $4 $5 $6 views=$YGG_SCREENS" >> "`+bin+`/calls.log"
    [ -z "$STUB_FINDINGS" ] || printf '%s\n' "$STUB_FINDINGS" > "$6"
    echo "screens: visited some pages"
    exit "${STUB_PROBE_EXIT:-0}" ;;
  */config/serve.mjs)
    echo "serve $1 API_URL=$API_URL HOST=$HOST S3=${S3_ENDPOINT-unset}" >> "`+bin+`/calls.log"
    exec python3 -m http.server "$PORT" --bind 127.0.0.1 >/dev/null 2>&1 ;;
esac
exec `+node+` "$@"
`)
		webTools(t, bin, map[string]string{"vite": ""})
		dir := repo(t, map[string]string{"package.json": "{}", ".gitignore": "node_modules/\ndist/\n", "contracts/api.openapi.yaml": "openapi: 3.1.0\n"})
		put(t, dir, map[string]string{"dist/index.html": "<html></html>"})
		result := filepath.Join(t.TempDir(), "result.json")
		mock, app := freePort(t), freePort(t)
		env = append([]string{"YGG_CAPTURES=" + captures, "YGG_MOCK_PORT=" + strconv.Itoa(mock), "YGG_APP_PORT=" + strconv.Itoa(app), "YGG_E2E_WAIT=5",
			"YGG_CHECK_RESULT=" + result, "PATH=" + conv + ":" + bin + ":" + os.Getenv("PATH")}, env...)
		code, out := script(t, dir, bin, "web-screens.sh", env...)
		time.Sleep(300 * time.Millisecond)
		if listening(mock) || listening(app) {
			t.Error("a server the script started was still up when it ended")
		}
		if st := git(t, dir, "status", "--porcelain"); st != "" {
			t.Errorf("the check left the leaf changed:\n%s", st)
		}
		var r schema.CheckResult
		if b, err := os.ReadFile(result); err == nil {
			if r, err = schema.Decode[schema.CheckResult](schema.ContractCheck, b); err != nil {
				t.Fatalf("not a valid result: %v\n%s", err, b)
			}
		}
		return code, out, calls(bin), r
	}
	old := func(t *testing.T) string {
		t.Helper()
		folder := filepath.Join(t.TempDir(), "ygg-captures")
		put(t, folder, map[string]string{"old.png": "x", "nested/older.png": "x"})
		return folder
	}
	empty := func(t *testing.T, folder string) {
		t.Helper()
		if entries, err := os.ReadDir(folder); err != nil || len(entries) != 0 {
			t.Errorf("the capture folder holds %v (%v), want it empty", entries, err)
		}
	}

	t.Run("no screen", func(t *testing.T) {
		for name, env := range map[string]string{"unset": "YGG_SCREENS=", "empty list": "YGG_SCREENS=[]", "null": "YGG_SCREENS=null"} {
			folder := old(t)
			code, out, got, r := run(t, folder, env)
			if code != 0 || !r.Passed || got != "" {
				t.Errorf("%s: exit %d, calls %q\n%s", name, code, got, out)
			}
			empty(t, folder)
		}
	})

	t.Run("a clean run", func(t *testing.T) {
		folder := old(t)
		code, out, got, r := run(t, folder, "YGG_SCREENS="+listed)
		if code != 0 || !r.Passed {
			t.Fatalf("exit %d\n%s\n%s", code, messages(r), out)
		}
		empty(t, folder)
		for _, want := range []string{"contract contracts/api.openapi.yaml", "serve " + bakedPath("serve.mjs") + " API_URL=http://127.0.0.1:", " HOST=127.0.0.1 S3=unset",
			"probe " + filepath.Join(filepath.Dir(filepath.Dir(bakedPath("serve.mjs"))), "lib", "screens.mjs"), "views=" + listed} {
			if !strings.Contains(got, want) {
				t.Errorf("calls lack %q:\n%s", want, got)
			}
		}
		if strings.Contains(got, "npm") {
			t.Errorf("the capture rung installed something:\n%s", got)
		}
	})

	t.Run("a link in place of the folder", func(t *testing.T) {
		target := t.TempDir()
		put(t, target, map[string]string{"keep.txt": "x"})
		folder := filepath.Join(t.TempDir(), "ygg-captures")
		if err := os.Symlink(target, folder); err != nil {
			t.Fatal(err)
		}
		if code, out, _, _ := run(t, folder, "YGG_SCREENS="+listed); code != 0 {
			t.Fatalf("exit %d\n%s", code, out)
		}
		if _, err := os.Stat(filepath.Join(target, "keep.txt")); err != nil {
			t.Error("the rung emptied the folder a link pointed to")
		}
		if st, err := os.Lstat(folder); err != nil || !st.IsDir() {
			t.Errorf("the capture folder is not a folder: %v", err)
		}
	})

	t.Run("findings and a browser that cannot run", func(t *testing.T) {
		findings := "screens: home: the address /x matches no route of the app's router\nscreens: other: the page did not settle"
		code, out, _, r := run(t, old(t), "YGG_SCREENS="+listed, "STUB_PROBE_EXIT=1", "STUB_FINDINGS="+findings)
		if code == 0 || r.Passed || messages(r) != "lint: "+strings.ReplaceAll(findings, "\n", "\nlint: ") {
			t.Errorf("two findings: exit %d, failures:\n%s\n%s", code, messages(r), out)
		}
		for name, env := range map[string][]string{"could not run": {"STUB_PROBE_EXIT=3"}, "findings with no findings": {"STUB_PROBE_EXIT=1"}, "died": {"STUB_PROBE_EXIT=139"}} {
			code, out, _, r = run(t, old(t), append([]string{"YGG_SCREENS=" + listed}, env...)...)
			if code == 0 || r.Passed || len(r.Failures) != 1 || !strings.Contains(messages(r), "other: screens: the capture could not run") {
				t.Errorf("%s: exit %d, failures:\n%s\n%s", name, code, messages(r), out)
			}
		}
	})
}
