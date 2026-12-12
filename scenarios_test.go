package midgard

import (
	"bytes"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ouroboric-dev/gungnir/schema"
)

// The scenario check (CS-T14): accept-scenarios.sh runs the scenarios Odin gives with playwright-bdd, baked into the
// acceptance image from devcontainer/scenarios, against the whole product, and writes one failure per failing
// scenario. The runner's tests lay the image out as a11yImage does and run the check on a fixture product
// (testdata/scenarios/product): a Go API played by a small Python server, a web app whose build is a fixed page, the
// baked web server, the real playwright-bdd and the real converter. The third reader holds the packages the runner
// reads Gherkin and step patterns with to Gungnir's scenarios corpus (CS-T10), from the Gungnir that go.mod pins.

// scenariosImage lays devcontainer/checks and the scenarios project out as the image does, installs the project's
// packages as the Containerfile does, and returns the path of accept-scenarios.sh there.
func scenariosImage(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(filepath.Join(root, "checks"), os.DirFS(filepath.Join("devcontainer", "checks"))); err != nil {
		t.Fatal(err)
	}
	scenarioPackages(t, filepath.Join(root, "scenarios"))
	return filepath.Join(root, "checks", "accept-scenarios.sh")
}

// scenarioPackages installs the scenarios project's packages, exactly as its lock file says, in dir.
func scenarioPackages(t *testing.T, dir string) {
	t.Helper()
	for _, name := range []string{"package.json", "package-lock.json"} {
		b, err := os.ReadFile(filepath.Join("devcontainer", "scenarios", name))
		if err != nil {
			t.Fatal(err)
		}
		put(t, dir, map[string]string{name: string(b)})
	}
	needPackages(t, dir)
}

const scenariosFeature = `Feature: Example Studio's API

  Background: a note is there
    Given I call "addNote" with:
      """
      {"text": "first {run}"}
      """
    Then the answer is 201
    And I keep "note.id" as "noteId"

  @api @S01
  Scenario: The API names its version and finds the note
    When I call "getVersion"
    Then the answer is 200
    When I call "getNote"
    Then the answer is 200

  @api @S02
  Scenario: The API refuses a note already there, and says why
    When I call "addNote" with:
      """
      {"text": "first {run}"}
      """
    Then the answer is 409 "note_taken"

  @api @S03
  Scenario: The API names a version it does not have
    When I call "getVersion"
    Then the answer is 201
`

// scenarioRun is one run of the check on a fixture product: its folder, its stand-ins, the ports and the services.
type scenarioRun struct {
	dir, bin    string
	env         []string
	apiPort     int
	appPort     int
	result      string
	servicesOff func()
}

// newScenarioRun makes a fixture product with the given feature files in docs/scenarios, stand-ins for go (its API is
// testdata/scenarios/product/api.py), npm and the web build (its bundle is testdata/scenarios/product/web), and
// listeners for Postgres and the store.
func newScenarioRun(t *testing.T, features map[string]string) *scenarioRun {
	t.Helper()
	needPython(t)
	r := &scenarioRun{bin: t.TempDir(), apiPort: freePort(t), appPort: freePort(t), result: filepath.Join(t.TempDir(), "result.json")}
	fixture, err := filepath.Abs(filepath.Join("testdata", "scenarios", "product"))
	if err != nil {
		t.Fatal(err)
	}
	contract, err := os.ReadFile(filepath.Join(fixture, "openapi.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{"repos/api/openapi.yaml": string(contract), "repos/api/cmd/api/main.go": "package main\n",
		"repos/web/package.json": "{}", "repos/web/contracts/api.openapi.yaml": string(contract)}
	for name, text := range features {
		files["docs/scenarios/"+name] = text
	}
	r.dir = leaf(t, files)
	stub(t, r.bin, "go", `echo "go $*" >> "$(dirname "$0")/calls.log"
[ -z "$STUB_GO_EXIT" ] || { echo "cmd/api/main.go:1: syntax error"; exit "$STUB_GO_EXIT"; }
out=""; while [ $# -gt 0 ]; do [ "$1" = -o ] && out="$2"; shift; done
printf '#!/bin/sh\nexec python3 %s\n' '`+filepath.Join(fixture, "api.py")+`' > "$out"
chmod +x "$out"
`)
	webTools(t, r.bin, map[string]string{"tsc": "", "vite": `[ "$1" = build ] && mkdir -p dist && cp '` + filepath.Join(fixture, "web") + `'/* dist/` + "\n"})
	db, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	store, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	r.servicesOff = func() { db.Close(); store.Close() }
	t.Cleanup(r.servicesOff)
	r.env = []string{"YGG_DB_HOST=127.0.0.1", "YGG_DB_PORT=" + strconv.Itoa(db.Addr().(*net.TCPAddr).Port),
		"YGG_S3_ENDPOINT=http://127.0.0.1:" + strconv.Itoa(store.Addr().(*net.TCPAddr).Port),
		"YGG_API_PORT=" + strconv.Itoa(r.apiPort), "YGG_APP_PORT=" + strconv.Itoa(r.appPort), "YGG_E2E_WAIT=10",
		"YGG_CHECK_RESULT=" + r.result, "PATH=" + converterBin(t) + ":" + r.bin + ":" + os.Getenv("PATH")}
	return r
}

// run runs the check, and returns its exit code, its log and its typed result.
func (r *scenarioRun) run(t *testing.T, check string, env ...string) (int, string, schema.CheckResult) {
	t.Helper()
	code, out := runScript(t, check, r.dir, "", append(slices.Clone(r.env), env...)...)
	b, err := os.ReadFile(r.result)
	if err != nil {
		t.Fatalf("no result at $YGG_CHECK_RESULT: %v\n%s", err, out)
	}
	res, err := schema.Decode[schema.CheckResult](schema.ContractCheck, b)
	if err != nil {
		t.Fatalf("the result is not a valid ygg.check/v1: %v\n%s", err, b)
	}
	if res.Check != "scenarios" {
		t.Errorf("the result is of the check %q, want scenarios", res.Check)
	}
	time.Sleep(300 * time.Millisecond)
	if listening(r.apiPort) || listening(r.appPort) {
		t.Error("a server the check started was still up when it ended")
	}
	return code, out, res
}

func TestScenariosRunOnTheProductAndGiveOneFailurePerFailingScenario(t *testing.T) {
	t.Parallel()
	check := scenariosImage(t)
	r := newScenarioRun(t, map[string]string{"api/notes.feature": scenariosFeature})
	// The tags Odin gives choose the scenarios; these pass, setup, kept values and reasons included.
	code, out, res := r.run(t, check, "YGG_SCENARIO_TAGS=@S01 or @S02")
	if code != 0 || !res.Passed || len(res.Failures) != 0 {
		t.Fatalf("passing scenarios: exit %d, %+v\n%s", code, res, out)
	}
	if !reflect.DeepEqual(res.PassedTests, []string{"S01", "S02"}) || res.Counts == nil || res.Counts.Run != 2 {
		t.Errorf("passed %v, counts %+v; want S01 and S02 run, and only they", res.PassedTests, res.Counts)
	}
	// A failing scenario is one failure: its id, the step that failed and its place, and the error.
	code, out, res = r.run(t, check, "YGG_SCENARIO_TAGS=@S01 or @S03")
	if code == 0 || res.Passed || len(res.Failures) != 1 {
		t.Fatalf("a failing scenario: exit %d, %+v\n%s", code, res, out)
	}
	f := res.Failures[0]
	want := `S03 "The API names a version it does not have" failed at the step "Then the answer is 201" (api/notes.feature:29): Error: the answer of getVersion (GET /api/version) is 200, not 201: `
	if f.Kind != "test" || f.Test != "S03" || f.Location != "api/notes.feature:29" || !strings.HasPrefix(f.Message, want) || strings.Contains(f.Message, "steps.js") {
		t.Errorf("the failure is %+v; want kind test, test S03, location api/notes.feature:29, a message that starts %q and no stack", f, want)
	}
	if !reflect.DeepEqual(res.PassedTests, []string{"S01"}) {
		t.Errorf("passed %v; want S01", res.PassedTests)
	}
	// A failing step of the Background names that step; with no tags every scenario runs.
	broken := strings.Replace(scenariosFeature, "Then the answer is 201\n    And I keep", "Then the answer is 200\n    And I keep", 1)
	r = newScenarioRun(t, map[string]string{"notes.feature": broken})
	if code, out, res := r.run(t, check); code == 0 || len(res.Failures) != 3 || res.Counts.Run != 3 ||
		!strings.Contains(res.Failures[0].Message, `failed at the step "Then the answer is 200" (notes.feature:8)`) {
		t.Errorf("a failing Background: exit %d, %+v\n%s", code, res, out)
	}
	// Tags that choose no scenario fail the check before the product starts.
	r = newScenarioRun(t, map[string]string{"notes.feature": scenariosFeature})
	if code, out, res := r.run(t, check, "YGG_SCENARIO_TAGS=@S99"); code == 0 || len(res.Failures) != 1 ||
		!strings.Contains(res.Failures[0].Message, "no scenario has the tags @S99") || strings.Contains(calls(r.bin), "go build") {
		t.Errorf("no scenario chosen: exit %d, %+v, calls %q\n%s", code, res, calls(r.bin), out)
	}
}

func TestScenariosOfAProductThatDoesNotStartGiveOneFailureAndRunNone(t *testing.T) {
	t.Parallel()
	check := scenariosImage(t)
	r := newScenarioRun(t, map[string]string{"notes.feature": scenariosFeature})
	code, out, res := r.run(t, check, "STUB_GO_EXIT=1")
	if code == 0 || len(res.Failures) != 1 || res.Counts != nil || len(res.PassedTests) != 0 || strings.Contains(out, "== playwright-bdd") {
		t.Fatalf("a product that does not build: exit %d, %+v\n%s", code, res, out)
	}
	if f := res.Failures[0]; f.Kind != "build" || !strings.HasPrefix(f.Message, "the product did not start") || !strings.Contains(f.Message, "syntax error") {
		t.Errorf("the failure is %+v; want the one failure \"the product did not start\", of the kind build, with the build's output", f)
	}
}

func TestScenariosWhenAServiceDoesNotAnswerFailWithTheKindService(t *testing.T) {
	t.Parallel()
	check := scenariosImage(t)
	r := newScenarioRun(t, map[string]string{"notes.feature": scenariosFeature})
	r.servicesOff()
	code, out, res := r.run(t, check, "YGG_E2E_WAIT=1")
	if code == 0 || !res.ServiceUnavailable() || len(res.Failures) != 1 || !strings.Contains(res.Failures[0].Message, "Postgres at 127.0.0.1:") ||
		strings.Contains(calls(r.bin), "go build") {
		t.Errorf("no Postgres: exit %d, %+v, calls %q\n%s", code, res, calls(r.bin), out)
	}
}

// The browser steps, through the web app's port, beside the setup through the API's. Without a browser it skips
// (YGG_REQUIRE_BROWSER makes that a failure), as the capture rung's tests do.
func TestBrowserScenariosDriveTheWebAppThroughItsPort(t *testing.T) {
	t.Parallel()
	check := scenariosImage(t)
	feature := `Feature: Example Studio's notes

  @browser @S04
  Scenario: The page refuses a note already there, and keeps it
    Given I call "addNote" with:
      """
      {"text": "hello {run}"}
      """
    Then the answer is 201
    When I open the home page
    Then the page says "Version 1.0.0"
    And no "Save" control shows
    When I choose "Add a note"
    And I enter "hello {run}" in "Note"
    And I choose "Save"
    Then the page says "That note is already there"
    And "Note" still holds "hello {run}"
    And no "Add a note" control shows

  @browser @S05
  Scenario: A page that says what it does not
    When I open the home page
    Then the page says "Version 2.0.0"
`
	r := newScenarioRun(t, map[string]string{"notes.feature": feature})
	code, out, res := r.run(t, check)
	if strings.Contains(out, "Executable doesn't exist") && os.Getenv("YGG_REQUIRE_BROWSER") == "" {
		t.Skipf("no browser for the runner's Playwright (set YGG_REQUIRE_BROWSER to fail instead):\n%.1500s", out)
	}
	if code == 0 || !reflect.DeepEqual(res.PassedTests, []string{"S04"}) || len(res.Failures) != 1 || res.Failures[0].Test != "S05" ||
		!strings.Contains(res.Failures[0].Message, `failed at the step "Then the page says "Version 2.0.0"" (notes.feature:23)`) {
		t.Errorf("browser scenarios: exit %d, %+v\n%s", code, res, out)
	}
}

// The run needs no network: in a network namespace of its own, with only the loopback, the scenarios pass. Where no
// such namespace can be made, it runs with every proxy and the npm registry pointed at a closed port.
func TestScenariosRunWithNoNetwork(t *testing.T) {
	t.Parallel()
	check := scenariosImage(t)
	r := newScenarioRun(t, map[string]string{"notes.feature": scenariosFeature})
	cut := []string{"HTTP_PROXY=http://127.0.0.1:9", "HTTPS_PROXY=http://127.0.0.1:9", "http_proxy=http://127.0.0.1:9",
		"https_proxy=http://127.0.0.1:9", "NO_PROXY=", "no_proxy=", "npm_config_registry=http://127.0.0.1:9/", "npm_config_offline=true"}
	if exec.Command("unshare", "-rn", "ip", "link", "set", "lo", "up").Run() == nil {
		// The services and the servers start inside the namespace too: its loopback is its own.
		wrapper := filepath.Join(t.TempDir(), "offline.sh")
		put(t, filepath.Dir(wrapper), map[string]string{"offline.sh": `exec unshare -rn bash -c '
ip link set lo up || exit 97
python3 -c "import socket, sys, time; s = [socket.create_server((\"127.0.0.1\", int(p))) for p in sys.argv[1:]]; time.sleep(600)" "$YGG_DB_PORT" "$STORE_PORT" &
services=$!
rc=0
bash "$1" || rc=$?
kill "$services"
exit "$rc"' _ '` + check + `'
`})
		store := strings.TrimPrefix(r.env[2], "YGG_S3_ENDPOINT=http://127.0.0.1:")
		r.servicesOff()
		check = wrapper
		cut = append(cut, "STORE_PORT="+store)
	} else {
		t.Log("no network namespace here: the run has no proxy and no registry instead")
	}
	if code, out, res := r.run(t, check, append(cut, "YGG_SCENARIO_TAGS=@S01 or @S02")...); code != 0 || !res.Passed {
		t.Errorf("with no network: exit %d, %+v\n%s", code, res, out)
	}
}

// The patterns of the realm's steps are in the subset Gungnir reads (CS-T10), hold every generic step of its corpus,
// and are exactly the patterns steps.js defines.
func TestTheRealmsStepPatternsAreInTheSubsetAndAreTheStepsDefined(t *testing.T) {
	t.Parallel()
	read := func(parts ...string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(parts...))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	names := func(ps []schema.StepPattern) []string {
		var out []string
		for _, p := range ps {
			out = append(out, p.String())
		}
		slices.Sort(out)
		return out
	}
	realm, err := schema.ParseStepPatterns(read("devcontainer", "checks", "scenarios", "steps.txt"))
	if err != nil {
		t.Fatalf("devcontainer/checks/scenarios/steps.txt: %v", err)
	}
	corpus, err := schema.ParseStepPatterns(read(scenariosCorpus(t), "steps.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range names(corpus) {
		if !slices.Contains(names(realm), p) {
			t.Errorf("the corpus's generic step %q is not a step of the realm", p)
		}
	}
	var defined []string
	for _, m := range regexp.MustCompile(`(?m)^Step\('((?:[^'\\]|\\.)*)'`).FindAllStringSubmatch(read("devcontainer", "checks", "scenarios", "steps.js"), -1) {
		defined = append(defined, strings.ReplaceAll(m[1], `\'`, `'`))
	}
	slices.Sort(defined)
	if !reflect.DeepEqual(defined, names(realm)) {
		t.Errorf("steps.js defines %q; steps.txt holds %q", defined, names(realm))
	}
}

// The runner's packages are baked into the image from a project of its own, with a lock file, where no leaf can write:
// playwright-bdd 9.2.1, at the Playwright of the template (whose browsers the image holds), with @cucumber/gherkin and
// @cucumber/cucumber-expressions at the versions playwright-bdd asks for, one copy of each, which the third reader
// reads. They pass the realm's dependency policy and npm audit.
func TestTheScenarioPackagesArePinnedAndBakedIntoTheImage(t *testing.T) {
	t.Parallel()
	read := func(parts ...string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(parts...))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	var lock struct {
		Packages map[string]struct {
			Version      string
			Dependencies map[string]string
		}
	}
	if err := json.Unmarshal([]byte(read("devcontainer", "scenarios", "package-lock.json")), &lock); err != nil {
		t.Fatal(err)
	}
	version := func(name string) string { return lock.Packages["node_modules/"+name].Version }
	pw := regexp.MustCompile(`"@playwright/test": "(\d+\.\d+\.\d+)"`).FindStringSubmatch(read("templates", "web", "package.json"))
	if pw == nil {
		t.Fatal("the template pins no @playwright/test")
	}
	bdd := lock.Packages["node_modules/playwright-bdd"].Dependencies
	for name, want := range map[string]string{"playwright-bdd": "9.2.1", "@playwright/test": pw[1], "playwright": pw[1], "playwright-core": pw[1],
		"@cucumber/gherkin": "39.1.0", "@cucumber/cucumber-expressions": bdd["@cucumber/cucumber-expressions"]} {
		if got := version(name); got != want || got == "" {
			t.Errorf("%s is %q in the lock file; want %q", name, got, want)
		}
	}
	if bdd["@cucumber/gherkin"] != "^39.1.0" || bdd["@cucumber/cucumber-expressions"] != "19.0.0" {
		t.Errorf("playwright-bdd asks for gherkin %q and cucumber-expressions %q; the corpus was read at ^39.1.0 and 19.0.0", bdd["@cucumber/gherkin"], bdd["@cucumber/cucumber-expressions"])
	}
	for key := range lock.Packages {
		if strings.HasPrefix(key, "node_modules/playwright-bdd/node_modules/") || strings.HasSuffix(key, "/node_modules/@cucumber/cucumber-expressions") {
			t.Errorf("%s: playwright-bdd would not read the packages the third reader reads", key)
		}
	}
	cf := read("devcontainer", "Containerfile")
	for _, want := range []string{"COPY scenarios/package.json scenarios/package-lock.json /opt/ygg/scenarios/",
		"npm ci --prefix /opt/ygg/scenarios --ignore-scripts --no-audit --no-fund", "chmod -R a+rX,go-w /opt/ygg/scenarios"} {
		if !strings.Contains(cf, want) {
			t.Errorf("the Containerfile lacks %q", want)
		}
	}
	checker, err := filepath.Abs(filepath.Join("devcontainer", "checks", "lib", "webdeps.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join("devcontainer", "scenarios")
	if out, err := inDir(t, dir, "node", checker, "check", bakedPath("deps-policy.json")); err != nil {
		t.Errorf("the dependency policy: %v\n%s", err, out)
	}
	if out, err := inDir(t, dir, "npm", "audit", "--package-lock-only", "--audit-level=high"); err != nil {
		if os.Getenv("YGG_REQUIRE_TEMPLATES") == "" {
			skipOffline(t, out)
		}
		t.Errorf("npm audit of the scenarios project: %v\n%s", err, out)
	}
}

// scenariosCorpus is Gungnir's scenarios corpus, in the module go.mod pins.
func scenariosCorpus(t *testing.T) string {
	t.Helper()
	cmd := exec.Command("go", "mod", "download", "-json", "github.com/ouroboric-dev/gungnir")
	cmd.Env = append(os.Environ(), "GOWORK=off")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go mod download gungnir: %v", err)
	}
	var m struct{ Dir string }
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(m.Dir, "schema", "testdata", "scenarios")
	if _, err := os.Stat(filepath.Join(dir, "steps.txt")); err != nil {
		t.Fatalf("the pinned Gungnir has no scenarios corpus: %v", err)
	}
	return dir
}

// thirdReader runs testdata/scenarios/reader.mjs beside the runner's packages and decodes what it prints into v.
func thirdReader(t *testing.T, v any, args ...string) {
	t.Helper()
	dir := t.TempDir()
	scenarioPackages(t, dir)
	src, err := os.ReadFile(filepath.Join("testdata", "scenarios", "reader.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	put(t, dir, map[string]string{"reader.mjs": string(src)})
	cmd := exec.Command("node", append([]string{"reader.mjs"}, args...)...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("reader.mjs %v: %v\n%s", args, err, stderr.String())
	}
	if err := json.Unmarshal(out, v); err != nil {
		t.Fatalf("reader.mjs printed %s: %v", out, err)
	}
}

type readerStep struct {
	Text      string  `json:"text"`
	DocString *string `json:"doc_string,omitempty"`
}

type readerDocString struct {
	Delimiter string `json:"delimiter"`
	MediaType string `json:"mediaType"`
}

type readerASTStep struct {
	Keyword   string `json:"keyword"`
	Text      string `json:"text"`
	DocString bool   `json:"docString"`
}

type readerFile struct {
	File    string `json:"file"`
	Error   string `json:"error"`
	Pickles []struct {
		Name  string       `json:"name"`
		Tags  []string     `json:"tags"`
		Steps []readerStep `json:"steps"`
	} `json:"pickles"`
	AST *struct {
		Keywords     []string          `json:"keywords"`
		FeatureTags  []string          `json:"featureTags"`
		Tags         []string          `json:"tags"`
		Steps        []readerASTStep   `json:"steps"`
		Descriptions int               `json:"descriptions"`
		DataTables   int               `json:"dataTables"`
		DocStrings   []readerDocString `json:"docStrings"`
	} `json:"ast"`
}

// features lists the feature files of a fixture of the corpus, in the order of their names.
func features(t *testing.T, dir string) []string {
	t.Helper()
	names, err := filepath.Glob(filepath.Join(dir, "*.feature"))
	if err != nil || len(names) == 0 {
		t.Fatalf("%s holds no feature file: %v", dir, err)
	}
	slices.Sort(names)
	return names
}

// Every valid fixture of the corpus compiles under @cucumber/gherkin to the pickles Gungnir's reader gives: each
// scenario's name, tags, and steps, the Background's first, with their doc strings.
func TestTheThirdReaderCompilesEveryValidScenarioOfTheCorpusToTheSamePickles(t *testing.T) {
	t.Parallel()
	corpus := scenariosCorpus(t)
	oks, _ := filepath.Glob(filepath.Join(corpus, "ok", "*"))
	if len(oks) == 0 {
		t.Fatal("the corpus has no valid fixture")
	}
	var args []string
	for _, dir := range oks {
		args = append(args, features(t, dir)...)
	}
	var got struct{ Files []readerFile }
	thirdReader(t, &got, append([]string{"pickles"}, args...)...)
	at := 0
	for _, dir := range oks {
		var want struct {
			Scenarios []struct {
				File  string       `json:"file"`
				Name  string       `json:"name"`
				Tags  []string     `json:"tags"`
				Steps []readerStep `json:"steps"`
			}
		}
		b, err := os.ReadFile(filepath.Join(dir, "want.json"))
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(b, &want); err != nil {
			t.Fatal(err)
		}
		var pickles []any
		for range features(t, dir) {
			f := got.Files[at]
			at++
			if f.Error != "" {
				t.Errorf("ok/%s/%s: @cucumber/gherkin refuses it: %s", filepath.Base(dir), f.File, f.Error)
			}
			for _, p := range f.Pickles {
				pickles = append(pickles, map[string]any{"file": f.File, "name": p.Name, "tags": p.Tags, "steps": p.Steps})
			}
		}
		var wanted []any
		for _, s := range want.Scenarios {
			wanted = append(wanted, map[string]any{"file": s.File, "name": s.Name, "tags": s.Tags, "steps": s.Steps})
		}
		if g, w := mustJSON(t, pickles), mustJSON(t, wanted); g != w {
			t.Errorf("ok/%s: @cucumber/gherkin compiles\n%s\nGungnir's reader gives (want.json)\n%s", filepath.Base(dir), g, w)
		}
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// uses says whether a fixture that @cucumber/gherkin accepts uses the construct its reason names, by the fixture's
// label. A fixture refused as outside the subset with no entry here fails the test: what it names must be read.
var subsetConstructs = map[string]func(f readerFile, text string) bool{
	"ability":       func(f readerFile, _ string) bool { return slices.Contains(f.AST.Keywords, "Ability") },
	"business-need": func(f readerFile, _ string) bool { return slices.Contains(f.AST.Keywords, "Business Need") },
	"background-description": func(f readerFile, _ string) bool {
		return slices.Contains(f.AST.Keywords, "Background") && f.AST.Descriptions > 0
	},
	"scenario-description": func(f readerFile, _ string) bool { return f.AST.Descriptions > 0 },
	"backtick-doc-string": func(f readerFile, _ string) bool {
		return slices.ContainsFunc(f.AST.DocStrings, func(d readerDocString) bool {
			return d.Delimiter == "```"
		})
	},
	"content-type": func(f readerFile, _ string) bool {
		return slices.ContainsFunc(f.AST.DocStrings, func(d readerDocString) bool {
			return d.MediaType != ""
		})
	},
	"bad-tag": func(f readerFile, _ string) bool {
		return slices.ContainsFunc(f.AST.Tags, func(tag string) bool { return !regexp.MustCompile(`^@[A-Za-z0-9_-]+$`).MatchString(tag) })
	},
	"data-table": func(f readerFile, _ string) bool { return f.AST.DataTables > 0 },
	"doc-string-without-with": func(f readerFile, _ string) bool {
		return slices.ContainsFunc(f.AST.Steps, func(s readerASTStep) bool {
			return s.DocString && !strings.HasSuffix(s.Text, "with:")
		})
	},
	"example-keyword":   func(f readerFile, _ string) bool { return slices.Contains(f.AST.Keywords, "Example") },
	"examples":          func(f readerFile, _ string) bool { return slices.Contains(f.AST.Keywords, "Examples") },
	"scenarios-keyword": func(f readerFile, _ string) bool { return slices.Contains(f.AST.Keywords, "Scenarios") },
	"scenario-outline":  func(f readerFile, _ string) bool { return slices.Contains(f.AST.Keywords, "Scenario Outline") },
	"scenario-template": func(f readerFile, _ string) bool { return slices.Contains(f.AST.Keywords, "Scenario Template") },
	"rule":              func(f readerFile, _ string) bool { return slices.Contains(f.AST.Keywords, "Rule") },
	"feature-tags":      func(f readerFile, _ string) bool { return len(f.AST.FeatureTags) > 0 },
	"star-keyword": func(f readerFile, _ string) bool {
		return slices.ContainsFunc(f.AST.Steps, func(s readerASTStep) bool {
			return s.Keyword == "* "
		})
	},
	"language": func(_ readerFile, text string) bool {
		return regexp.MustCompile(`(?m)^\s*#\s*language\s*:`).MatchString(text)
	},
	// Gherkin reads a line that starts with a lower-case keyword, or with a keyword and a tab, as a description, not as
	// a step.
	"lowercase-keyword": func(f readerFile, text string) bool {
		return f.AST.Descriptions > 0 && regexp.MustCompile(`(?m)^\s*(given|when|then|and|but) `).MatchString(text)
	},
	"tab-after-keyword": func(f readerFile, text string) bool {
		return f.AST.Descriptions > 0 && regexp.MustCompile(`(?m)^\s*(Given|When|Then|And|But)\t`).MatchString(text)
	},
	"no-break-space": func(_ readerFile, text string) bool { return strings.ContainsRune(text, ' ') },
	"text-after-closing-delimiter": func(_ readerFile, text string) bool {
		return regexp.MustCompile(`(?m)^\s*"""[ \t]*\S`).MatchString(text)
	},
}

// Every fixture the subset refuses by name as outside it is either refused by @cucumber/gherkin or uses the construct
// named, so the subset is strictly inside Gherkin. A line with the escaped delimiter twice is refused because Gherkin
// unescapes only the first: the third reader shows that it does.
func TestTheThirdReaderSeesEveryConstructTheSubsetRefusesByName(t *testing.T) {
	t.Parallel()
	corpus := scenariosCorpus(t)
	var reasons map[string]string
	b, err := os.ReadFile(filepath.Join(corpus, "reasons.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &reasons); err != nil {
		t.Fatal(err)
	}
	var labels, args []string
	for label, reason := range reasons {
		if strings.Contains(reason, "outside the subset") || label == "two-escaped-delimiters" {
			labels = append(labels, label)
		}
	}
	slices.Sort(labels)
	if len(labels) < 20 {
		t.Fatalf("only %d fixtures are refused by name as outside the subset", len(labels))
	}
	for _, label := range labels {
		args = append(args, features(t, filepath.Join(corpus, "bad", label))...)
	}
	var got struct{ Files []readerFile }
	thirdReader(t, &got, append([]string{"pickles"}, args...)...)
	at := 0
	for _, label := range labels {
		for _, name := range features(t, filepath.Join(corpus, "bad", label)) {
			f := got.Files[at]
			at++
			text, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			switch uses, known := subsetConstructs[label]; {
			case label == "two-escaped-delimiters":
				if f.Error != "" || len(f.Pickles) != 1 || f.Pickles[0].Steps[0].DocString == nil ||
					strings.Count(*f.Pickles[0].Steps[0].DocString, `"""`) != 1 || strings.Count(*f.Pickles[0].Steps[0].DocString, `\"\"\"`) != 1 {
					t.Errorf("bad/%s: @cucumber/gherkin does not unescape only the first escaped delimiter: %+v", label, f)
				}
			case f.Error != "":
			case !known:
				t.Errorf("bad/%s: @cucumber/gherkin accepts it, and this test cannot tell that it uses what %q names: add the construct to subsetConstructs", label, reasons[label])
			case f.AST == nil || !uses(f, string(text)):
				t.Errorf("bad/%s: @cucumber/gherkin accepts it, and it does not use what %q names: %+v", label, reasons[label], f.AST)
			}
		}
	}
}

// Every pair of the corpus's expressions.json gives the same match and arguments under @cucumber/cucumber-expressions.
func TestTheThirdReaderMatchesEveryExpressionOfTheCorpusTheSameWay(t *testing.T) {
	t.Parallel()
	file := filepath.Join(scenariosCorpus(t), "expressions.json")
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var want struct {
		Matches []struct {
			Pattern string           `json:"pattern"`
			Text    string           `json:"text"`
			Args    *json.RawMessage `json:"args"`
		} `json:"matches"`
	}
	if err := json.Unmarshal(b, &want); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Matches []struct {
			Pattern string           `json:"pattern"`
			Text    string           `json:"text"`
			Args    *json.RawMessage `json:"args"`
		} `json:"matches"`
	}
	thirdReader(t, &got, "expressions", file)
	if len(got.Matches) != len(want.Matches) || len(want.Matches) == 0 {
		t.Fatalf("%d matches read, %d in the corpus", len(got.Matches), len(want.Matches))
	}
	norm := func(m *json.RawMessage) string {
		if m == nil {
			return "null"
		}
		var v any
		if err := json.Unmarshal(*m, &v); err != nil {
			t.Fatal(err)
		}
		return mustJSON(t, v)
	}
	for i, w := range want.Matches {
		if g := got.Matches[i]; norm(g.Args) != norm(w.Args) {
			t.Errorf("%q against %q: @cucumber/cucumber-expressions gives %s; the corpus says %s", w.Pattern, w.Text, norm(g.Args), norm(w.Args))
		}
	}
}
