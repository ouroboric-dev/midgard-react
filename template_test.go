package midgard

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// copyTemplate copies templates/<name> into a temp dir, as it is in a product.
func copyTemplate(t *testing.T, name string) string {
	t.Helper()
	dst := t.TempDir()
	if err := os.CopyFS(dst, os.DirFS(filepath.Join("templates", name))); err != nil {
		t.Fatalf("templates/%s: %v", name, err)
	}
	return dst
}

func inDir(t *testing.T, dir string, tool string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(tool, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// needPackages installs the template's packages, exactly as its lock file says, and skips the test when that
// can't be done: no npm, or no registry. YGG_REQUIRE_TEMPLATES makes it a failure instead (a CI that must not
// skip). It is the one place these tests need the network, and only on a machine without the npm cache.
func needPackages(t *testing.T, dir string) {
	t.Helper()
	if _, err := exec.LookPath("npm"); err != nil {
		if os.Getenv("YGG_REQUIRE_TEMPLATES") != "" {
			t.Fatal("npm is not installed")
		}
		t.Skip("npm is not installed (set YGG_REQUIRE_TEMPLATES to fail instead)")
	}
	if out, err := inDir(t, dir, "npm", "ci", "--ignore-scripts", "--no-audit", "--no-fund"); err != nil {
		if os.Getenv("YGG_REQUIRE_TEMPLATES") != "" {
			t.Fatalf("npm ci: %v\n%s", err, out)
		}
		t.Skipf("the template's packages can't be installed (set YGG_REQUIRE_TEMPLATES to fail instead): %v", err)
	}
}

func TestTheWebTemplateBuildsAndPassesItsOwnChecks(t *testing.T) {
	dir := copyTemplate(t, "web")
	needPackages(t, dir)
	for _, script := range []string{"typecheck", "lint", "test", "build"} {
		if out, err := inDir(t, dir, "npm", "run", script); err != nil {
			t.Errorf("npm run %s: %v\n%s", script, err, out)
		}
	}
	// The generated types are what the contract says: generating them again changes nothing.
	before, err := os.ReadFile(filepath.Join(dir, "src/api/schema.d.ts"))
	if err != nil {
		t.Fatal(err)
	}
	if out, err := inDir(t, dir, "npm", "run", "gen:api"); err != nil {
		t.Fatalf("npm run gen:api: %v\n%s", err, out)
	}
	after, _ := os.ReadFile(filepath.Join(dir, "src/api/schema.d.ts"))
	if string(before) != string(after) {
		t.Error("src/api/schema.d.ts is not what contracts/api.openapi.yaml generates; run npm run gen:api")
	}
}

func TestTheWebTemplateCarriesWhatARepoOfTheFactoryNeeds(t *testing.T) {
	dir := copyTemplate(t, "web")
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("the template lacks %s: %v", name, err)
		}
		return string(b)
	}
	if lic := read("LICENSE"); !strings.HasPrefix(lic, "MIT License") {
		t.Errorf("LICENSE starts %q; a product may use a template under its own licence only if it is MIT", lic[:20])
	}
	if n := strings.Count(read("AGENTS.md"), "\n"); n > 100 {
		t.Errorf("AGENTS.md is %d lines; a short file that points into docs, about 100 lines (spec §4.2)", n)
	}
	for _, name := range []string{"init.sh", "run.sh", "package-lock.json", "contracts/api.openapi.yaml", "src/api/schema.d.ts", "e2e/smoke.spec.ts", "playwright.config.ts", ".gitignore"} {
		read(name)
	}
	// Every dependency is pinned to one version: no range, no tag.
	var pkg struct {
		Dependencies, DevDependencies map[string]string
	}
	if err := json.Unmarshal([]byte(read("package.json")), &pkg); err != nil {
		t.Fatal(err)
	}
	for _, deps := range []map[string]string{pkg.Dependencies, pkg.DevDependencies} {
		for name, v := range deps {
			if strings.ContainsAny(v, "^~<>*|x ") || v == "latest" || v == "" {
				t.Errorf("%s is %q; the template pins an exact version", name, v)
			}
		}
	}
	// The devcontainer.json is for people's editors: the factory never reads it, and nothing in it runs.
	var dc map[string]any
	if err := json.Unmarshal([]byte(read(".devcontainer/devcontainer.json")), &dc); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"initializeCommand", "onCreateCommand", "updateContentCommand", "postCreateCommand", "postStartCommand",
		"postAttachCommand", "mounts", "runArgs", "privileged", "capAdd", "securityOpt", "dockerComposeFile", "build", "features", "containerEnv", "remoteEnv", "forwardPorts"} {
		if _, bad := dc[key]; bad {
			t.Errorf(".devcontainer/devcontainer.json sets %s, which runs or widens something when a person opens the repo", key)
		}
	}
}

// The web template is the screen model's shape from its first commit (spec §9.4): it holds the mark screen-model.md,
// the same bytes as its source, with the rules and "For reviewers"; a working example screen with a test of its view
// and of its hook; a route that only joins them; no component that calls the API; and the rung boundaries applies to
// it and passes. The template's own tests run the example's tests (TestTheWebTemplateBuildsAndPassesItsOwnChecks).
func TestTheTemplateAsScaffoldedKeepsTheScreenModel(t *testing.T) {
	dir := copyTemplate(t, "web")
	read := func(path string) string {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("missing: %v", err)
		}
		return string(b)
	}
	source := read(filepath.Join("devcontainer", "screen-model", "screen-model.md"))
	mark := read(filepath.Join(dir, "screen-model.md"))
	if mark != source {
		t.Error("templates/web/screen-model.md differs from devcontainer/screen-model/screen-model.md; copy one over the other")
	}
	var headings []string
	for _, m := range regexp.MustCompile(`(?m)^## (.+)$`).FindAllStringSubmatch(source, -1) {
		headings = append(headings, m[1])
	}
	want := []string{"The three parts of a screen", "Folders", "Imports", "Globals and ways out", "Tests", "Shared code, forms and states", "The check", "For reviewers"}
	if !slices.Equal(headings, want) {
		t.Errorf("screen-model.md has the sections %q, want %q", headings, want)
	}
	flat := strings.Join(strings.Fields(source), " ")
	for _, say := range []string{
		// The three parts, and what each may not do.
		"`src/screens/<screen>/screen.ts`", "Types only", "`hook.ts`, `*.hook.ts`", "`view.tsx`, `*.view.tsx`",
		"A route file only joins them", "`src/data/`", "`src/lib/`", "`src/components/`",
		"one member for each state a person can see", "A view words each state", "A view holds what the person types", "the hook checks",
		"A view never works out a rule of the business",
		// The import table, and the lists.
		"| screen type | types from `lib` | none |", "| hook | its own screen type and hook files, `lib`, `data`, the API client and schema | any |",
		"| view | its own screen type and view files, `components`, `lib`, assets | the presentation list |",
		"| component | `components`, `lib`, assets | the presentation list |", "| `lib` (without `api.ts`) | `lib`, assets | the presentation list |",
		"| API client (`lib/api.ts`) | the schema, `lib` | any |", "| `data` | `data`, the API client and schema, `lib` | any |",
		"`react`, `react-dom`, `@radix-ui/*`, `class-variance-authority`, `clsx`, `tailwind-merge`", "only `Link` and its types",
		"`@tanstack/react-query` in `main.tsx` only", "A screen imports nothing of another screen", "Nothing but a test imports a test", "`blocked`",
		"`fetch`, `XMLHttpRequest`, `WebSocket`, `EventSource` and `sendBeacon`", "starts with `/api`", "`eval`", "`require`", "`import.meta.glob`", "symbolic link", "`public/`",
		// What only a reviewer sees.
		"severity major", "a business rule", "copies the API", "decides looks", "a state a person can see", "a way around the check",
	} {
		if !strings.Contains(flat, say) {
			t.Errorf("screen-model.md does not say %q", say)
		}
	}
	for _, name := range []string{"screen.ts", "hook.ts", "view.tsx", "view.test.tsx", "hook.test.tsx"} {
		read(filepath.Join(dir, "src", "screens", "home", name))
	}
	for _, gone := range []string{"src/components/health-badge.tsx", "src/health.test.tsx"} {
		if _, err := os.Lstat(filepath.Join(dir, gone)); !os.IsNotExist(err) {
			t.Errorf("the template still holds %s", gone)
		}
	}
	// The route only joins the example's hook and view.
	route := read(filepath.Join(dir, "src", "routes", "index.tsx"))
	join := regexp.MustCompile(`^(//[^\n]*\n)*import \{ useHome \} from "@/screens/home/hook";\nimport \{ HomeView \} from "@/screens/home/view";\n\n(//[^\n]*\n)*export function Home\(\) \{\n  return <HomeView screen=\{useHome\(\)\} />;\n\}\n$`)
	if !join.MatchString(route) {
		t.Errorf("src/routes/index.tsx does more than join the screen's hook and view:\n%s", route)
	}
	agents := read(filepath.Join(dir, "AGENTS.md"))
	for _, say := range []string{"`screen-model.md`", "src/screens/<screen>/", "`screen.ts`", "`hook.ts`", "`view.tsx`", "`src/data`"} {
		if !strings.Contains(agents, say) {
			t.Errorf("the template's AGENTS.md does not show %s", say)
		}
	}
	// The rung applies to the scaffolded leaf, since its first commit holds the mark, and finds nothing.
	rung := boundariesImage(t, false)
	git(t, dir, "init", "-q", "-b", "main")
	git(t, dir, "add", "-A", "-f")
	git(t, dir, "commit", "-q", "-m", "start")
	git(t, dir, "switch", "-q", "-c", "work")
	if code, out := runScript(t, rung, dir, "", "YGG_CHECK_RESULT="); code != 0 || !strings.Contains(out, "screen model: ok") {
		t.Errorf("the rung boundaries on the template as scaffolded: exit %d\n%s", code, out)
	}
}
