package midgard

import (
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The build config and the server a check uses are the realm's, baked into the image, and the standalone template
// holds the same bytes: what a check builds and serves is what the product builds and serves.
func TestTheBakedStandaloneConfigAndServerAreTheTemplates(t *testing.T) {
	t.Parallel()
	template := templateFiles(t, standaloneTemplate)
	for _, name := range []string{"vite.config.ts", "serve.mjs"} {
		b, err := os.ReadFile(filepath.Join("devcontainer", "checks", "config", "standalone", name))
		if err != nil || string(b) != template[name] {
			t.Errorf("checks/config/standalone/%s is not templates/%s/%s: %v", name, standaloneTemplate, name, err)
		}
	}
}

// shapeTools are the stand-ins of a rung that builds and serves: vite logs which config it was given ("pages" is the
// standalone one, which writes the pages), node serves when it is given a serve.mjs and logs which and with what
// API_URL, and prism and Playwright log.
func shapeTools(t *testing.T) string {
	t.Helper()
	bin := t.TempDir()
	stub(t, bin, "prism", "echo \"prism $*\" >> \""+bin+"/calls.log\"\n"+serve("--port"))
	stub(t, bin, "node", `case "$1" in
  *serve.mjs) echo "serve $1 API_URL=${API_URL-unset}" >> "`+bin+`/calls.log"
    exec python3 -m http.server "$PORT" --bind 127.0.0.1 >/dev/null 2>&1 ;;
  -e) cat >/dev/null; exit 0 ;; # web-protected.sh pipes package.json into node
esac
echo "node $*" >> "`+bin+`/calls.log"
`)
	tools := webE2ETools(bin)
	tools["vite"] = `if [ -f .ygg-vite.config.ts ] && grep -q ygg-pages .ygg-vite.config.ts; then c=standalone; else c=api; fi
echo "vite $1 config=$c" >> "` + bin + `/calls.log"
mkdir -p dist && echo built > dist/index.html
[ "$1" = preview ] || exit 0
` + serve("--port")
	tools["eslint"] = ""
	tools["openapi-typescript"] = ""
	webTools(t, bin, tools)
	return bin
}

func shapePorts(t *testing.T) []string {
	return []string{"YGG_MOCK_PORT=" + strconv.Itoa(freePort(t)), "YGG_APP_PORT=" + strconv.Itoa(freePort(t)), "YGG_E2E_WAIT=5"}
}

// shaped runs a rung of the ladder with the arguments the pack gives it.
func shaped(t *testing.T, dir, bin, rung string, args []string, env ...string) (int, string) {
	t.Helper()
	abs, err := filepath.Abs(filepath.Join("devcontainer", "checks", rung))
	if err != nil {
		t.Fatal(err)
	}
	wrapper := filepath.Join(t.TempDir(), rung)
	if err := os.WriteFile(wrapper, []byte("exec bash "+abs+" "+strings.Join(args, " ")+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return runScript(t, wrapper, dir, bin, env...)
}

var alone = []string{"standalone"}

// The shape comes from the argument the pack gives, never from the leaf: a leaf that consumes an API leaf cannot take
// the standalone path by deleting its contract, naming an outside API or putting the standalone files in place.
func TestAnAPILeafCannotReachTheStandaloneShapeByItsOwnFiles(t *testing.T) {
	t.Parallel()
	needPython(t)
	template := templateFiles(t, standaloneTemplate)
	files := map[string]string{"package.json": "{}", ".gitignore": "node_modules/\ndist/\n", "outside-api.url": "https://example.org\n",
		"vite.config.ts": template["vite.config.ts"], "src/routes/pages.ts": template["src/routes/pages.ts"]}
	bin := shapeTools(t)
	if code, out := shaped(t, repo(t, files), bin, "web-static.sh", nil); code != 0 || !strings.Contains(calls(bin), "config=api") || strings.Contains(calls(bin), "standalone") {
		t.Errorf("web-static: exit %d, calls %q\n%s", code, calls(bin), out)
	}
	bin = shapeTools(t)
	if code, out := shaped(t, repo(t, files), bin, "web-contract.sh", nil); code == 0 || !strings.Contains(out, "has no contracts/api.openapi.yaml") {
		t.Errorf("web-contract of an API leaf with no contract passed: exit %d\n%s", code, out)
	}
}

func TestAShapeNoRungKnowsIsRefused(t *testing.T) {
	t.Parallel()
	for _, rung := range []string{"web-static.sh", "web-contract.sh", "web-e2e.sh", "web-a11y.sh", "web-screens-build.sh", "web-screens.sh", "web-fidelity.sh", "web-pages.sh", "accept-e2e.sh"} {
		if code, out := shaped(t, repo(t, map[string]string{"package.json": "{}"}), shapeTools(t), rung, []string{"other"}); code == 0 || !strings.Contains(out, "unknown shape") {
			t.Errorf("%s other: exit %d\n%s", rung, code, out)
		}
	}
}

func TestStandaloneStaticBuildsWithTheStandaloneConfig(t *testing.T) {
	t.Parallel()
	bin := shapeTools(t)
	code, out := shaped(t, repo(t, map[string]string{"package.json": "{}", ".gitignore": "node_modules/\ndist/\n"}), bin, "web-static.sh", alone)
	if code != 0 || !strings.Contains(calls(bin), "vite build config=standalone") {
		t.Errorf("exit %d, calls %q\n%s", code, calls(bin), out)
	}
}

func TestStandaloneContractPassesWithNoContractAndSaysSo(t *testing.T) {
	t.Parallel()
	dir := repo(t, map[string]string{"package.json": "{}"})
	bin := shapeTools(t)
	code, out := shaped(t, dir, bin, "web-contract.sh", alone)
	if code != 0 || !strings.Contains(out, "no contracts/api.openapi.yaml: this app calls no API") {
		t.Errorf("exit %d\n%s", code, out)
	}
	// A run with a binding contract still asks for it.
	if code, out := shaped(t, dir, bin, "web-contract.sh", alone, "YGG_CONTRACT_SHA256="+strings.Repeat("a", 64)); code == 0 || !strings.Contains(out, "is missing") {
		t.Errorf("a binding contract that is missing passed: exit %d\n%s", code, out)
	}
}

// No rung calls the outside API for real: API_URL is the mock of the leaf's contract, or empty, so the server
// forwards nothing, whatever the leaf's outside-api.url says. The app is served by the baked standalone server.
func TestStandaloneRungsServeWithTheBakedServerAndNeverCallTheRealAPI(t *testing.T) {
	t.Parallel()
	needPython(t)
	serveArg := filepath.Join("config", "standalone", "serve.mjs") + " API_URL="
	for _, rung := range []string{"web-e2e.sh", "web-a11y.sh", "web-screens.sh"} {
		for name, contract := range map[string]bool{"with no contract": false, "with a contract": true} {
			t.Run(rung+" "+name, func(t *testing.T) {
				t.Parallel()
				files := map[string]string{"package.json": "{}", ".gitignore": "node_modules/\ndist/\n", "outside-api.url": "https://real.example.org\n"}
				if contract {
					files["contracts/api.openapi.yaml"] = "openapi: 3.1.0\n"
				}
				dir := repo(t, files)
				put(t, dir, map[string]string{"dist/index.html": "built"})
				bin := shapeTools(t)
				env := shapePorts(t)
				env = append(env, `YGG_SCREENS=[{"id":"home","address":"/","prototype":"home.html"}]`)
				code, out := shaped(t, dir, bin, rung, alone, env...)
				got := calls(bin)
				want := serveArg + "\n"
				if contract {
					want = serveArg + "http://127.0.0.1:" + strings.TrimPrefix(env[0], "YGG_MOCK_PORT=") + "\n"
				}
				if code != 0 || !strings.Contains(got, want) || strings.Contains(got, "prism mock") != contract || strings.Contains(got, "preview") {
					t.Errorf("exit %d, want %q and a mock only with a contract, calls:\n%s\n%s", code, want, got, out)
				}
			})
		}
	}
}

// A web leaf that consumes no leaf is standalone: the pack gives it its own template, no store and no API setting,
// and a ladder whose rungs that build or serve are told the shape on their command line.
func TestThePackGivesAStandaloneLeafItsOwnTemplateLadderAndSettings(t *testing.T) {
	t.Parallel()
	p := loadPack(t)
	if p.Version != "0.4.0" {
		t.Errorf("version %s, want 0.4.0: the acceptance check takes its shape from its command", p.Version)
	}
	v := p.Standalone()
	if v == p {
		t.Fatal("the pack has no leaf.standalone block")
	}
	if v.Leaf.Template != "templates/"+standaloneTemplate || len(v.Needs) != 0 {
		t.Errorf("template %q, needs %v; want %s and none", v.Leaf.Template, v.Needs, "templates/"+standaloneTemplate)
	}
	var settings []string
	for name := range v.Settings {
		settings = append(settings, name)
	}
	slices.Sort(settings)
	if strings.Join(settings, ",") != "HOST,PORT" {
		t.Errorf("settings %v, want HOST and PORT", settings)
	}
	want := []string{"tokens", "boundaries", "static", "unit", "tdd", "contract", "deps", "security", "e2e", "a11y", "pages", "screens-build", "screens"}
	if strings.Join(v.Leaf.Checks, ",") != strings.Join(want, ",") {
		t.Errorf("the ladder is %v, want %v", v.Leaf.Checks, want)
	}
	if v.Leaf.Make == nil || v.Leaf.Make.Lint != p.Leaf.Make.Lint || v.Leaf.Make.Test != p.Leaf.Make.Test {
		t.Errorf("make %+v, want the web leaf's", v.Leaf.Make)
	}
	shaped := []string{"static", "contract", "e2e", "a11y", "pages", "screens-build", "screens", "fidelity", "accept"}
	for name, argv := range v.Checks {
		if want := slices.Contains(shaped, name); want != (len(argv) == 2 && argv[1] == "standalone") {
			t.Errorf("check %s of the standalone shape is %v; shaped: %v", name, argv, want)
		}
		if st, err := os.Stat(filepath.Join("devcontainer", "checks", filepath.Base(argv[0]))); err != nil || st.Mode()&0o111 == 0 {
			t.Errorf("check %s names %s, which devcontainer/checks does not hold as an executable: %v", name, argv[0], err)
		}
	}
	// The shape of a leaf with an API leaf is as it was.
	if _, ok := p.Checks["pages"]; ok {
		t.Error("the pack's own checks gained pages; only the standalone shape has it")
	}
}

// "With no contract the check passes" is for an app that never had one. An app whose task started with a contract, or
// that names an outside API's address, keeps its contract: without it nothing checks what the app calls. Both facts
// of the leaf only make the check stricter; no file of the leaf relaxes it.
func TestStandaloneContractIsKeptOnceTheAppHasOne(t *testing.T) {
	t.Parallel()
	const c = "contracts/api.openapi.yaml"
	url := "https://stories.example.org\n"
	refused := func(t *testing.T, dir, want string) {
		t.Helper()
		if code, out := shaped(t, dir, shapeTools(t), "web-contract.sh", alone); code == 0 || !strings.Contains(out, want) {
			t.Errorf("want a failure that says %q: exit %d\n%s", want, code, out)
		}
	}
	for name, commit := range map[string]bool{"committed": true, "in the working tree": false} {
		t.Run("the contract of the task's start is gone, "+name, func(t *testing.T) {
			t.Parallel()
			dir := repo(t, map[string]string{"package.json": "{}", c: "openapi: 3.1.0\n", "outside-api.url": url})
			git(t, dir, "switch", "-q", "-c", "work")
			for _, f := range []string{c, "outside-api.url"} {
				if err := os.Remove(filepath.Join(dir, f)); err != nil {
					t.Fatal(err)
				}
			}
			if commit {
				git(t, dir, "commit", "-qam", "drop the outside API")
			}
			refused(t, dir, "the task started with "+c)
		})
	}
	t.Run("an address with no contract", func(t *testing.T) {
		t.Parallel()
		refused(t, repo(t, map[string]string{"package.json": "{}", "outside-api.url": url}), "outside-api.url names an outside API")
	})
	t.Run("an address as a link to nothing", func(t *testing.T) {
		t.Parallel()
		dir := repo(t, map[string]string{"package.json": "{}"})
		if err := os.Symlink("gone", filepath.Join(dir, "outside-api.url")); err != nil {
			t.Fatal(err)
		}
		refused(t, dir, "outside-api.url names an outside API")
	})
}

// acceptIn runs the acceptance check in a project of files, with the word or none, and gives what it called. No API can be
// built there: go fails.
func acceptIn(t *testing.T, files map[string]string, word []string, env ...string) (int, string, string) {
	t.Helper()
	needPython(t)
	bin := shapeTools(t)
	stub(t, bin, "oasdiff", `echo "oasdiff $*" >> "$(dirname "$0")/calls.log"`+"\n")
	stub(t, bin, "go", `echo "go $*" >> "$(dirname "$0")/calls.log"; exit 1`+"\n")
	db, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	env = append([]string{"YGG_DB_HOST=127.0.0.1", "YGG_DB_PORT=" + strconv.Itoa(db.Addr().(*net.TCPAddr).Port), "YGG_API_PORT=" + strconv.Itoa(freePort(t)),
		"YGG_APP_PORT=" + strconv.Itoa(freePort(t)), "YGG_E2E_WAIT=5"}, env...)
	code, out := shaped(t, leaf(t, files), bin, "accept-e2e.sh", word, env...)
	return code, out, calls(bin)
}

// The word decides, never the layout: a website that consumes nothing is checked as such beside an API, wherever it lies.
func TestAcceptTakesItsShapeFromTheCommand(t *testing.T) {
	t.Parallel()
	files := map[string]string{"repos/api/openapi.yaml": "openapi: 3.1.0\n", "repos/api/cmd/api/main.go": "package main\n",
		"apps/site/contracts/api.openapi.yaml": "openapi: 3.1.0\n", "repos/web/contracts/api.openapi.yaml": "openapi: 3.1.0\n"}
	for _, web := range []string{"apps/site", "repos/web"} {
		code, out, got := acceptIn(t, files, alone, "YGG_WEB_DIR="+web)
		if code != 0 || !strings.Contains(got, "vite build config=standalone") || !strings.Contains(got, "prism mock") || strings.Contains(got, "oasdiff") || strings.Contains(got, "go ") {
			t.Errorf("standalone at %s: exit %d, calls:\n%s\n%s", web, code, got, out)
		}
	}
	if code, out, got := acceptIn(t, files, nil); code == 0 || !strings.Contains(got, "oasdiff breaking repos/web/contracts/api.openapi.yaml repos/api/openapi.yaml") || !strings.Contains(got, "go build") {
		t.Errorf("with no word: exit %d, want the API compared and built, calls:\n%s\n%s", code, got, out)
	}
}

// Without the word the website has an API. A layout with none was once taken for a website of its own, and passed against a
// mock.
func TestAcceptFailsWithoutTheAPI(t *testing.T) {
	t.Parallel()
	files := map[string]string{"repos/web/contracts/api.openapi.yaml": "openapi: 3.1.0\n"}
	for _, c := range []struct {
		word []string
		env  []string
		want []string
	}{
		{nil, nil, []string{"the website repos/web consumes an API", "no folder repos/api", "umbrella.yaml"}},
		{nil, []string{"YGG_WEB_DIR=repos/web", "YGG_API_DIR=services/api"}, []string{"no folder services/api"}},
		{alone, []string{"YGG_WEB_DIR=apps/site"}, []string{"no website at apps/site"}},
	} {
		code, out, got := acceptIn(t, files, c.word, c.env...)
		if code == 0 || got != "" {
			t.Errorf("%v %v: exit %d, calls %q\n%s", c.word, c.env, code, got, out)
		}
		for _, w := range c.want {
			if !strings.Contains(out, w) {
				t.Errorf("%v %v does not say %q:\n%s", c.word, c.env, w, out)
			}
		}
	}
}

// An older ygg gives no folder, and one command for all websites of the project. The word beside an API may then be meant
// for another website, so a mock never stands in for the API of repos/web.
func TestAcceptOfAnOlderYggIsNoSilentPass(t *testing.T) {
	t.Parallel()
	files := map[string]string{"repos/api/openapi.yaml": "openapi: 3.1.0\n", "repos/web/contracts/api.openapi.yaml": "openapi: 3.1.0\n"}
	if code, out, got := acceptIn(t, files, alone); code == 0 || got != "" || !strings.Contains(out, "update ygg") {
		t.Errorf("exit %d, calls %q\n%s", code, got, out)
	}
	delete(files, "repos/api/openapi.yaml")
	if code, out, _ := acceptIn(t, files, alone); code != 0 {
		t.Errorf("a project of one website alone: exit %d\n%s", code, out)
	}
}

// The scenarios check reads no word: the start it shares with the acceptance check takes its shape from the layout.
func TestTheScenariosCheckTakesItsShapeFromTheLayout(t *testing.T) {
	t.Parallel()
	check, err := os.ReadFile(filepath.Join("devcontainer", "checks", "accept-scenarios.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(check), "ygg_product_shape") || strings.Contains(string(check), "ygg_shape") {
		t.Error("accept-scenarios.sh takes its shape from a word")
	}
	checks, err := filepath.Abs(filepath.Join("devcontainer", "checks"))
	if err != nil {
		t.Fatal(err)
	}
	probe := filepath.Join(t.TempDir(), "probe.sh")
	body := "set -euo pipefail\nYGG_CHECK_NAME=scenarios\n. " + checks + "/web-configs.sh\n. " + checks + "/lib/result.sh\n. " + checks +
		"/lib/product.sh\necho \"has_api=$has_api standalone=${ygg_standalone:-0}\"\n"
	if err := os.WriteFile(probe, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	web := map[string]string{"repos/web/package.json": "{}"}
	if code, out := runScript(t, probe, leaf(t, web), ""); code != 0 || !strings.Contains(out, "has_api=0 standalone=1") {
		t.Errorf("with no API: exit %d\n%s", code, out)
	}
	web["repos/api/openapi.yaml"] = "openapi: 3.1.0\n"
	if code, out := runScript(t, probe, leaf(t, web), ""); code != 0 || !strings.Contains(out, "has_api=1 standalone=0") {
		t.Errorf("with an API: exit %d\n%s", code, out)
	}
}
