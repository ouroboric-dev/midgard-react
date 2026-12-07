package midgard

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The render command (change ui-design-quality, "the measured check"): web-render.sh draws the prototype pages of a
// folder Odin wrote in the realm's pinned browser, runs the rule script Odin gives it in each page it is asked to
// measure, and writes a picture of each draw and one measure.json. It knows no rule. The tests that need no browser
// run the script from the source tree; the others lay the image out as a11yImage does, and skip with no browser
// (YGG_REQUIRE_BROWSER makes that a failure), as the capture rung's tests do.

// renderDraw is one draw of a job, as Odin writes it into YGG_RENDER.
type renderDraw struct {
	Page    string `json:"page"`
	Name    string `json:"name"`
	Width   int    `json:"width"`
	Mode    string `json:"mode"`
	Measure bool   `json:"measure"`
}

func renderJob(config map[string]any, draws ...renderDraw) map[string]any {
	return map[string]any{"pages": "pages", "rules": "rules.js", "config": config, "draws": draws}
}

// renderName is the name Odin gives the picture of a draw: the capture rung's, without a side.
func renderName(screen, state, mode string, width int) string {
	if state == "" {
		state = "_"
	}
	return fmt.Sprintf("%s.%s.%s.%d.png", screen, state, mode, width)
}

// renderOut is a folder for one run's results that does not exist yet, as /tmp/ygg-render in a new sandbox.
func renderOut(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "ygg-render")
}

// renderWork is a working folder as Odin writes one: the rules, and pages/ with the given files.
func renderWork(t *testing.T, rules string, pages map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	put(t, dir, map[string]string{"rules.js": rules})
	put(t, filepath.Join(dir, "pages"), pages)
	return dir
}

// runRender runs the script at abs in the working folder dir with the job (a text is given as it is) and the folder
// to write to, and returns its exit code and what it printed, each stream apart.
func runRender(t *testing.T, abs, dir, out string, job any, env ...string) (code int, stdout, stderr string) {
	t.Helper()
	text, isText := job.(string)
	if !isText {
		b, err := json.Marshal(job)
		if err != nil {
			t.Fatal(err)
		}
		text = string(b)
	}
	cmd := exec.Command("bash", abs)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "YGG_RENDER="+text, "YGG_RENDER_OUT="+out)
	cmd.Env = append(cmd.Env, env...)
	var o, e bytes.Buffer
	cmd.Stdout, cmd.Stderr = &o, &e
	err := cmd.Run()
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode(), o.String(), e.String()
	}
	if err != nil {
		t.Fatalf("%s: %v", abs, err)
	}
	return 0, o.String(), e.String()
}

// renderSource is web-render.sh in the source tree, where no browser's package is beside it.
func renderSource(t *testing.T) string {
	t.Helper()
	abs, err := filepath.Abs(filepath.Join("devcontainer", "checks", "web-render.sh"))
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

// noBrowser makes the browser's package one that is not there: a run that reaches the browser ends with exit 3.
const noBrowser = "YGG_PLAYWRIGHT=ygg-no-such-package"

// renderImage is web-render.sh in the image's layout, beside the browser's package.
func renderImage(t *testing.T) string {
	t.Helper()
	return filepath.Join(filepath.Dir(a11yImage(t)), "web-render.sh")
}

// rendered skips the test when the run found no browser, and fails it when the run failed.
func rendered(t *testing.T, code int, stdout, stderr string) {
	t.Helper()
	if code == 3 && strings.Contains(stderr, "render: no browser") && os.Getenv("YGG_REQUIRE_BROWSER") == "" {
		t.Skipf("no browser for the command's Playwright (set YGG_REQUIRE_BROWSER to fail instead):\n%.1500s", stderr)
	}
	if code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, stderr, stdout)
	}
}

// oneLine says whether stderr is one line that starts with "render: " and holds want.
func oneLine(stderr, want string) bool {
	line := strings.TrimSuffix(stderr, "\n")
	return line != "" && !strings.Contains(line, "\n") && strings.HasPrefix(line, "render: ") && strings.Contains(line, want)
}

// emptyFolder fails the test when folder is not a real folder with nothing in it.
func emptyFolder(t *testing.T, folder string) {
	t.Helper()
	st, err := os.Lstat(folder)
	if err != nil || !st.IsDir() {
		t.Errorf("%s is not a folder: %v", folder, err)
		return
	}
	if entries, err := os.ReadDir(folder); err != nil || len(entries) != 0 {
		t.Errorf("%s holds %v (%v), want it empty", folder, entries, err)
	}
}

type renderFinding struct {
	Rule    string  `json:"rule"`
	Key     string  `json:"key"`
	Element string  `json:"element"`
	What    string  `json:"what"`
	Value   float64 `json:"value"`
}

type renderedDraw struct {
	Name     string          `json:"name"`
	Target   json.RawMessage `json:"target"`
	Findings []renderFinding `json:"findings"`
}

type renderMeasure struct {
	Browser string         `json:"browser"`
	Draws   []renderedDraw `json:"draws"`
}

// odinRules are the rendered rules by the names Odin's function gives them (odin internal/uimeasure).
var odinRules = []string{"wider-than-window", "touches-the-side", "long-line", "pressables-too-near", "low-target", "low-link", "blocks-touch"}

// readMeasure reads measure.json as Odin's decoder does (odin internal/uimeasure, Decode), written here again: at most
// 4 MiB, no field it does not know and nothing after the result, a browser's name, each asked draw once and no other,
// a list of findings on every draw (at most 1000), a target that is a text or a number, and every text within its
// bound. With rules, each finding is of a rendered rule and its key is of its rule. It also holds the realm's own
// promise: the draws are in the job's order, the target is the draw's page, and a draw that was not measured has an
// empty list.
func readMeasure(t *testing.T, out string, asked []renderDraw, rules bool) renderMeasure {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(out, "measure.json"))
	if err != nil {
		t.Fatalf("no measure.json: %v", err)
	}
	if len(data) > 4<<20 {
		t.Fatalf("measure.json is %d bytes, over 4 MiB", len(data))
	}
	var m renderMeasure
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		t.Fatalf("measure.json: %v\n%s", err, data)
	}
	if _, err := dec.Token(); err != io.EOF {
		t.Fatalf("measure.json holds text after the result:\n%s", data)
	}
	if !regexp.MustCompile(`^chromium [0-9.]+$`).MatchString(m.Browser) || len(m.Browser) > 100 {
		t.Errorf("the browser is %q, want chromium and its version", m.Browser)
	}
	if len(m.Draws) != len(asked) {
		t.Fatalf("measure.json holds %d draws, and %d were asked for:\n%s", len(m.Draws), len(asked), data)
	}
	for i, d := range m.Draws {
		a := asked[i]
		if d.Name != a.Name {
			t.Errorf("draw %d is %q, want %q: each asked draw once, in the job's order", i+1, d.Name, a.Name)
		}
		var target string
		if err := json.Unmarshal(d.Target, &target); err != nil || target != a.Page || len(d.Target) > 512 {
			t.Errorf("%s: the target is %s, want the draw's page %q as a text", d.Name, d.Target, a.Page)
		}
		if d.Findings == nil {
			t.Errorf("%s has no list of findings", d.Name)
		}
		if !a.Measure && len(d.Findings) != 0 {
			t.Errorf("%s was not to be measured and has findings: %+v", d.Name, d.Findings)
		}
		if len(d.Findings) > 1000 {
			t.Errorf("%s has %d findings, over 1000", d.Name, len(d.Findings))
		}
		for _, f := range d.Findings {
			if rules && (!slices.Contains(odinRules, f.Rule) || (f.Key != f.Rule && !strings.HasPrefix(f.Key, f.Rule+" "))) {
				t.Errorf("%s: the finding %+v is of no rendered rule, or its key is not of its rule", d.Name, f)
			}
			if len(f.Key) > 4096 || len(f.Element) > 2048 || len(f.What) > 4096 {
				t.Errorf("%s: a text of the finding %+v is over its bound", d.Name, f)
			}
		}
	}
	return m
}

// The pack names the command under checks, names that check in leaf.renders and keeps it off the ladder: it runs for
// Odin in the UI design stage, on a folder that is no leaf.
func TestThePackNamesTheRenderCommandAndItIsNoRung(t *testing.T) {
	t.Parallel()
	p := loadPack(t)
	if argv := p.Checks["render"]; len(argv) != 1 || argv[0] != "/opt/ygg/checks/web-render.sh" {
		t.Errorf("the check render is %v, want /opt/ygg/checks/web-render.sh", argv)
	}
	if slices.Contains(p.Leaf.Checks, "render") {
		t.Errorf("the ladder %v holds render: the command that draws prototype pages is no rung", p.Leaf.Checks)
	}
	if p.Leaf.Renders != "render" {
		t.Errorf("leaf.renders is %q, want render: Odin finds the command that draws by it, and a UI realm that names none stops the UI design", p.Leaf.Renders)
	}
}

// A job that is not as promised is refused before any browser starts: one line on stderr, exit 2, and a folder with
// nothing in it. Every path stays in the working folder, a page is a file under pages, a name is a plain file name
// that ends in .png, and the numbers are within their bounds.
func TestRenderRefusesAJobThatIsNotAsPromised(t *testing.T) {
	t.Parallel()
	script := renderSource(t)
	// work is a working folder, and beside it what no path of a job may reach.
	work := func(t *testing.T) (dir, root string) {
		t.Helper()
		root = t.TempDir()
		dir = filepath.Join(root, "work")
		put(t, root, map[string]string{"outside.html": "<!doctype html><title>Example Studio</title>", "rules.js": "(cfg) => []\n",
			"elsewhere/home.html": "<!doctype html><title>Example Studio</title>"})
		put(t, dir, map[string]string{"rules.js": "(cfg) => []\n", "pages/home.html": "<!doctype html><title>Example Studio</title>",
			"pages/logo/logo.svg": "<svg xmlns=\"http://www.w3.org/2000/svg\"/>", "pages/odd#name.html": "<!doctype html><title>Example Studio</title>",
			"pages/odd name.html": "<!doctype html><title>Example Studio</title>"})
		for link, target := range map[string]string{"linked": filepath.Join(root, "elsewhere"), "linked.js": filepath.Join(root, "rules.js"),
			filepath.Join("pages", "linked.html"): filepath.Join(root, "outside.html")} {
			if err := os.Symlink(target, filepath.Join(dir, link)); err != nil {
				t.Fatal(err)
			}
		}
		return dir, root
	}
	good := func() map[string]any {
		return map[string]any{"pages": "pages", "rules": "rules.js", "config": map[string]any{"static": false},
			"draws": []any{map[string]any{"page": "home.html", "name": "home._.light.390.png", "width": 390, "mode": "light", "measure": true}}}
	}
	first := func(j map[string]any) map[string]any { return j["draws"].([]any)[0].(map[string]any) }

	// The job as Odin writes it passes the reading, and stops only where the browser would start.
	t.Run("the job as promised", func(t *testing.T) {
		dir, _ := work(t)
		out := renderOut(t)
		if code, stdout, stderr := runRender(t, script, dir, out, good(), noBrowser); code != 3 || !oneLine(stderr, "render: no browser") {
			t.Errorf("exit %d, want 3 and the line that says there is no browser\n%s\n%s", code, stderr, stdout)
		}
		emptyFolder(t, out)
		// A job that measures nothing needs no rules and no config.
		pictures := good()
		delete(pictures, "rules")
		delete(pictures, "config")
		first(pictures)["measure"] = false
		if code, stdout, stderr := runRender(t, script, dir, renderOut(t), pictures, noBrowser); code != 3 || !oneLine(stderr, "render: no browser") {
			t.Errorf("a job of pictures only: exit %d, want 3 and the line that says there is no browser\n%s\n%s", code, stderr, stdout)
		}
	})

	set := func(key string, value any) func(map[string]any, string, string) {
		return func(j map[string]any, _, _ string) { j[key] = value }
	}
	inDraw := func(key string, value any) func(map[string]any, string, string) {
		return func(j map[string]any, _, _ string) { first(j)[key] = value }
	}
	drop := func(key string) func(map[string]any, string, string) {
		return func(j map[string]any, _, _ string) { delete(first(j), key) }
	}
	many := make([]any, 33)
	for i := range many {
		many[i] = map[string]any{"page": "home.html", "name": "home._.light." + strconv.Itoa(320+i) + ".png", "width": 320 + i, "mode": "light", "measure": false}
	}
	cases := []struct {
		name string
		text string // the whole YGG_RENDER, when it is no JSON object
		edit func(job map[string]any, dir, root string)
		want string
	}{
		{name: "no job", text: " ", want: "YGG_RENDER is not JSON"},
		{name: "a job that is not JSON", text: `{"pages":`, want: "YGG_RENDER is not JSON"},
		{name: "a job that is a list", text: `[]`, want: "YGG_RENDER is not a job"},

		{name: "pages above the folder", edit: set("pages", ".."), want: "pages"},
		{name: "pages beside the folder", edit: set("pages", "../elsewhere"), want: "pages"},
		{name: "pages by an absolute path", edit: func(j map[string]any, dir, _ string) { j["pages"] = filepath.Join(dir, "pages") }, want: "pages"},
		{name: "pages that are not there", edit: set("pages", "nowhere"), want: "pages"},
		{name: "pages that are a file", edit: set("pages", "rules.js"), want: "pages"},
		{name: "pages that are a link out of the folder", edit: set("pages", "linked"), want: "pages"},
		{name: "pages that are no text", edit: set("pages", 7), want: "pages"},

		{name: "rules above the folder", edit: set("rules", "../rules.js"), want: "rules"},
		{name: "rules by an absolute path", edit: func(j map[string]any, _, root string) { j["rules"] = filepath.Join(root, "rules.js") }, want: "rules"},
		{name: "rules that are not there", edit: set("rules", "none.js"), want: "rules"},
		{name: "rules that are a folder", edit: set("rules", "pages"), want: "rules"},
		{name: "rules that are a link out of the folder", edit: set("rules", "linked.js"), want: "rules"},
		{name: "rules over 1 MiB", edit: func(j map[string]any, dir, _ string) {
			put(t, dir, map[string]string{"long.js": "(cfg) => []\n//" + strings.Repeat("x", 1<<20)})
			j["rules"] = "long.js"
		}, want: "rules"},

		{name: "a config that is a list", edit: set("config", []any{1}), want: "config"},
		{name: "no config", edit: func(j map[string]any, _, _ string) { delete(j, "config") }, want: "config"},

		{name: "no draws", edit: func(j map[string]any, _, _ string) { delete(j, "draws") }, want: "draws"},
		{name: "an empty list of draws", edit: set("draws", []any{}), want: "draws"},
		{name: "33 draws", edit: set("draws", many), want: "at most 32"},
		{name: "a draw that is no object", edit: set("draws", []any{"home.html"}), want: "draw 1"},

		{name: "a page above pages", edit: inDraw("page", "../rules.js"), want: "draw 1: the page"},
		{name: "a page above the folder", edit: inDraw("page", "../../outside.html"), want: "draw 1: the page"},
		{name: "a page by an absolute path", edit: func(j map[string]any, dir, _ string) { first(j)["page"] = filepath.Join(dir, "pages", "home.html") }, want: "draw 1: the page"},
		{name: "a page named from the working folder", edit: inDraw("page", "pages/home.html"), want: "draw 1: the page"},
		{name: "a page that is not there", edit: inDraw("page", "gone.html"), want: "draw 1: the page"},
		{name: "a page that is a folder", edit: inDraw("page", "logo"), want: "draw 1: the page"},
		{name: "a page that is a link out of pages", edit: inDraw("page", "linked.html"), want: "draw 1: the page"},
		{name: "a page with a query", edit: inDraw("page", "home.html?x=1"), want: "draw 1: the page"},
		// A file of the folder whose name an address would read as something else: the page is named by plain names.
		{name: "a page whose name is no plain name", edit: inDraw("page", "odd#name.html"), want: "draw 1: the page"},
		{name: "a page whose name has a space", edit: inDraw("page", "odd name.html"), want: "draw 1: the page"},
		{name: "no page", edit: drop("page"), want: "draw 1: the page"},

		{name: "a name in a folder", edit: inDraw("name", "sub/home.png"), want: "draw 1: the name"},
		{name: "a name above the folder", edit: inDraw("name", "../home.png"), want: "draw 1: the name"},
		{name: "a name by an absolute path", edit: inDraw("name", "/tmp/home.png"), want: "draw 1: the name"},
		{name: "a name that is no PNG", edit: inDraw("name", "home.jpg"), want: "draw 1: the name"},
		{name: "a name that is the result's", edit: inDraw("name", "measure.json"), want: "draw 1: the name"},
		{name: "a name that is only the ending", edit: inDraw("name", ".png"), want: "draw 1: the name"},
		{name: "no name", edit: drop("name"), want: "draw 1: the name"},
		{name: "a name twice", edit: func(j map[string]any, _, _ string) {
			j["draws"] = append(j["draws"].([]any), map[string]any{"page": "home.html", "name": "home._.light.390.png", "width": 1280, "mode": "light", "measure": false})
		}, want: "draw 2: the name"},

		{name: "a width under 320", edit: inDraw("width", 319), want: "draw 1: the width"},
		{name: "a width over 1280", edit: inDraw("width", 1281), want: "draw 1: the width"},
		{name: "a width that is no whole number", edit: inDraw("width", 390.5), want: "draw 1: the width"},
		{name: "a width that is a text", edit: inDraw("width", "390"), want: "draw 1: the width"},
		{name: "no width", edit: drop("width"), want: "draw 1: the width"},

		{name: "a mode that is neither", edit: inDraw("mode", "sepia"), want: "draw 1: the mode"},
		{name: "no mode", edit: drop("mode"), want: "draw 1: the mode"},

		{name: "a measure that is a text", edit: inDraw("measure", "yes"), want: "draw 1: measure"},
		{name: "no measure", edit: drop("measure"), want: "draw 1: measure"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir, root := work(t)
			var job any = c.text
			if c.edit != nil {
				j := good()
				c.edit(j, dir, root)
				job = j
			}
			out := renderOut(t)
			code, stdout, stderr := runRender(t, script, dir, out, job, noBrowser)
			if code != 2 || !oneLine(stderr, c.want) {
				t.Errorf("exit %d, want 2 and one line on stderr that names %q\nstderr: %s\nstdout: %s", code, c.want, stderr, stdout)
			}
			emptyFolder(t, out)
		})
	}
}

// The folder of the results is emptied first, whatever an earlier run left in it and whether this run can draw or
// not: an old measure.json never stands for a new one. A link in its place is removed, not followed, and a folder that
// is the working folder, in it or above it is refused, with nothing removed. The folder is always named.
func TestRenderEmptiesItsFolderFirstAndNeverFollowsALink(t *testing.T) {
	t.Parallel()
	script := renderSource(t)
	job := renderJob(map[string]any{"static": false}, renderDraw{"home.html", renderName("home", "", "light", 390), 390, "light", true})
	work := func(t *testing.T) (dir, root string) {
		t.Helper()
		root = t.TempDir()
		dir = filepath.Join(root, "work")
		put(t, root, map[string]string{"keep.txt": "x"})
		put(t, dir, map[string]string{"rules.js": "(cfg) => []\n", "pages/home.html": "<!doctype html><title>Example Studio</title>"})
		return dir, root
	}
	old := func(t *testing.T) string {
		t.Helper()
		out := renderOut(t)
		put(t, out, map[string]string{"measure.json": "{}", "home._.light.390.png": "x", "nested/older.png": "x"})
		return out
	}

	t.Run("a run that cannot draw", func(t *testing.T) {
		dir, _ := work(t)
		out := old(t)
		if code, stdout, stderr := runRender(t, script, dir, out, job, noBrowser); code != 3 || !oneLine(stderr, "render: no browser") {
			t.Errorf("exit %d\n%s\n%s", code, stderr, stdout)
		}
		emptyFolder(t, out)
	})

	t.Run("a job that is refused", func(t *testing.T) {
		dir, _ := work(t)
		out := old(t)
		if code, stdout, stderr := runRender(t, script, dir, out, `{}`, noBrowser); code != 2 {
			t.Errorf("exit %d\n%s\n%s", code, stderr, stdout)
		}
		emptyFolder(t, out)
	})

	t.Run("a link in place of the folder", func(t *testing.T) {
		dir, _ := work(t)
		target := t.TempDir()
		put(t, target, map[string]string{"keep.txt": "x"})
		out := renderOut(t)
		if err := os.Symlink(target, out); err != nil {
			t.Fatal(err)
		}
		if code, stdout, stderr := runRender(t, script, dir, out, job, noBrowser); code != 3 {
			t.Errorf("exit %d\n%s\n%s", code, stderr, stdout)
		}
		if _, err := os.Stat(filepath.Join(target, "keep.txt")); err != nil {
			t.Error("the command emptied the folder a link pointed to")
		}
		emptyFolder(t, out)
	})

	t.Run("a folder that is not outside the working folder", func(t *testing.T) {
		for name, at := range map[string]func(dir, root string) string{
			"the working folder": func(dir, _ string) string { return dir },
			"above it":           func(_, root string) string { return root },
			"the pages":          func(dir, _ string) string { return filepath.Join(dir, "pages") },
			"a new folder in it": func(dir, _ string) string { return filepath.Join(dir, "out") },
			"a relative path":    func(_, _ string) string { return "out" },
			"no path":            func(_, _ string) string { return "" },
		} {
			dir, root := work(t)
			out := at(dir, root)
			code, stdout, stderr := runRender(t, script, dir, out, job, noBrowser)
			// With no folder named the command writes nowhere: it has no folder of its own on the machine.
			want := "outside the working folder"
			if name == "no path" {
				want = "YGG_RENDER_OUT names no folder"
			}
			if code != 2 || !oneLine(stderr, want) {
				t.Errorf("%s: exit %d, want 2 and one line on stderr that says %q\n%s\n%s", name, code, want, stderr, stdout)
			}
			for _, kept := range []string{filepath.Join(root, "keep.txt"), filepath.Join(dir, "rules.js"), filepath.Join(dir, "pages", "home.html")} {
				if _, err := os.Stat(kept); err != nil {
					t.Errorf("%s: the command removed %s", name, kept)
				}
			}
			if _, err := os.Stat(filepath.Join(dir, "out")); err == nil {
				t.Errorf("%s: the command made a folder in the working folder", name)
			}
		}
	})
}

// A browser's side that does not end is stopped after 5 minutes, and the command says so in its one line: it is a run
// that was stopped, exit 2, not a silent exit of the tool that stopped it. A stand-in plays that tool here.
func TestRenderSaysWhenTheDrawingWasStopped(t *testing.T) {
	t.Parallel()
	script := renderSource(t)
	for _, exit := range []string{"124", "137"} {
		bin := t.TempDir()
		stub(t, bin, "timeout", "echo \"timeout $*\" >> \"$(dirname \"$0\")/calls.log\"\nexit "+exit+"\n")
		code, stdout, stderr := runRender(t, script, t.TempDir(), renderOut(t), `{}`, "PATH="+bin+":"+os.Getenv("PATH"))
		if code != 2 || !oneLine(stderr, "the drawing did not end in 5 minutes") {
			t.Errorf("stopped with %s: exit %d, want 2 and the line that says the drawing did not end\n%s\n%s", exit, code, stderr, stdout)
		}
		if want := "timeout -k 5 290 node " + filepath.Join(filepath.Dir(script), "lib", "render.mjs") + "\n"; calls(bin) != want {
			t.Errorf("the command ran %q, want %q", calls(bin), want)
		}
	}
}

// renderDelta is the config of the delta's numbers, as Odin writes it (odin internal/uimeasure, Config).
var renderDelta = map[string]any{"side": 12, "pressables": 8, "link_height": 24, "blocks": 4, "line_chars": 65, "target": 44, "static": false}

// Odin's fixtures (testdata/render/pages, two screens of a made-up Example Studio: home is clean, booking and its state
// full hold one fault for each rule), drawn with Odin's own rules (testdata/render/rules.js, a fixture: the realm holds
// no rule), have the faults of Odin's expectation table for the rendered rules and no other. Each page is drawn as
// Odin asks: in light mode at 390 and 1280 pixels and measured, and in dark mode at 390 pixels for the picture only.
func TestRenderFindsTheFaultsOfOdinsTableInOdinsFixtures(t *testing.T) {
	t.Parallel()
	script := renderImage(t)
	dir := filepath.Join(t.TempDir(), "work")
	if err := os.CopyFS(dir, os.DirFS(filepath.Join("testdata", "render"))); err != nil {
		t.Fatal(err)
	}
	pages := []struct{ screen, state, file string }{{"home", "", "home.html"}, {"booking", "", "booking.html"}, {"booking", "full", "booking.full.html"}}
	var draws []renderDraw
	for _, p := range pages {
		draws = append(draws,
			renderDraw{p.file, renderName(p.screen, p.state, "light", 390), 390, "light", true},
			renderDraw{p.file, renderName(p.screen, p.state, "light", 1280), 1280, "light", true},
			renderDraw{p.file, renderName(p.screen, p.state, "dark", 390), 390, "dark", false})
	}
	out := renderOut(t)
	code, stdout, stderr := runRender(t, script, dir, out, renderJob(renderDelta, draws...))
	rendered(t, code, stdout, stderr)
	if stderr != "" {
		t.Errorf("a run that passed wrote to stderr:\n%s", stderr)
	}
	m := readMeasure(t, out, draws, true)
	t.Logf("the browser: %s", m.Browser)

	// Each fault once, with the widths it was found at: the same key at another width is the same fault.
	type fault struct {
		page, rule, key, element string
		widths                   []int
		values                   map[int]float64
	}
	var faults []*fault
	for i, d := range m.Draws {
		for _, f := range d.Findings {
			t.Logf("%s: %s", d.Name, f.What)
			at := slices.IndexFunc(faults, func(x *fault) bool { return x.page == draws[i].Page && x.key == f.Key })
			if at < 0 {
				faults = append(faults, &fault{page: draws[i].Page, rule: f.Rule, key: f.Key, element: f.Element, values: map[int]float64{}})
				at = len(faults) - 1
			}
			faults[at].widths = append(faults[at].widths, draws[i].Width)
			faults[at].values[draws[i].Width] = f.Value
		}
	}
	// Odin's table (odin internal/uimeasure/fixtures_test.go, fixtureFaults): widths, an element and values where it gives them.
	table := []struct {
		page, rule string
		widths     []int
		element    string
		values     map[int]float64
	}{
		{page: "booking.html", rule: "touches-the-side", widths: []int{390}, element: `<h2.bleed> "Pick a day"`},
		{page: "booking.html", rule: "low-target", widths: []int{390, 1280}, element: `<button.ds-btn.small> "Hold"`, values: map[int]float64{390: 30, 1280: 30}},
		{page: "booking.full.html", rule: "wider-than-window", widths: []int{390}, element: `<div.fixed> "Monday to Friday, nine to five"`},
		{page: "booking.full.html", rule: "long-line", widths: []int{1280}},
		{page: "booking.full.html", rule: "pressables-too-near", values: map[int]float64{390: 5}},
		{page: "booking.full.html", rule: "low-link", values: map[int]float64{1280: 18}},
		{page: "booking.full.html", rule: "blocks-touch", element: `<h2> "Waiting list" and <p> "We write to you when a"`},
	}
	for _, row := range table {
		var got []*fault
		for _, f := range faults {
			if f.page == row.page && f.rule == row.rule {
				got = append(got, f)
			}
		}
		if len(got) != 1 {
			t.Errorf("%s: %s is found %d times, want once", row.page, row.rule, len(got))
			continue
		}
		f := got[0]
		if row.widths != nil && !slices.Equal(f.widths, row.widths) {
			t.Errorf("%s: %s is found at %v, want %v", row.page, row.rule, f.widths, row.widths)
		}
		if row.element != "" && f.element != row.element {
			t.Errorf("%s: %s names %s, want %s", row.page, row.rule, f.element, row.element)
		}
		for width, value := range row.values {
			if v, ok := f.values[width]; !ok || v != value {
				t.Errorf("%s: %s measures %v at %d (%v), want %v", row.page, row.rule, v, width, ok, value)
			}
		}
	}
	// No page has a fault the table does not hold: the clean page has none.
	if len(faults) != len(table) {
		t.Errorf("%d faults, want the %d of the table", len(faults), len(table))
	}

	// One picture for each draw under the name Odin gave, as wide as the window, cut as the capture rung cuts, within 2
	// MiB; and nothing else beside measure.json.
	entries, _ := os.ReadDir(out)
	if len(entries) != len(draws)+1 {
		t.Errorf("%d files in the folder, want the %d pictures and measure.json: %v", len(entries), len(draws), entries)
	}
	for _, d := range draws {
		b := readPicture(t, out, d.Name).Bounds()
		if b.Dx() != d.Width || b.Dy() < 900 || b.Dy() > 1600 {
			t.Errorf("%s is %dx%d, want %d wide and from 900 to 1600 high", d.Name, b.Dx(), b.Dy(), d.Width)
		}
		if st, err := os.Stat(filepath.Join(out, d.Name)); err != nil || st.Size() > 2<<20 {
			t.Errorf("%s is over 2 MiB, or not there: %v", d.Name, err)
		}
	}
	// The page's stylesheet and its logo were loaded from the folder, and dark mode is the page's dark: the stylesheet
	// reads data-theme only. The logo's circle is at 40, 32: the file of light mode, and the file of dark mode in dark.
	for name, want := range map[string][2][3]uint8{
		renderName("home", "", "light", 390): {{255, 255, 255}, {0x24, 0x50, 0x6b}},
		renderName("home", "", "dark", 390):  {{0x12, 0x14, 0x16}, {0x9c, 0xc7, 0xe0}},
	} {
		img := readPicture(t, out, name)
		if ground, logo := pixel(img, 385, 5), pixel(img, 40, 32); ground != want[0] || logo != want[1] {
			t.Errorf("%s: the page's ground is %v and its logo %v, want %v and %v", name, ground, logo, want[0], want[1])
		}
	}
}

// renderProbe is the rules of a test. It holds no rule: it says what the test asks of the drawn page, each answer as a
// finding, and it returns a plain list, where Odin's function returns an object that holds one. cfg.styles is a list
// of [selector, property]: the finding's words are the computed value, and its value the left side of the element.
const renderProbe = `// A header of comments, as Odin's file has one.
(cfg) => {
  const root = document.documentElement;
  const out = [];
  const say = (key, what, value) => out.push({ rule: "probe", key: "probe " + key, element: "", what: String(what), value: Number(value) || 0 });
  say("echo", cfg.echo, 0);
  say("theme", root.getAttribute("data-theme"), 0);
  say("scheme", matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light", 0);
  say("ran", root.getAttribute("data-ran") || "no", 0);
  say("window", "", window.innerWidth);
  say("fonts", document.fonts.status, Array.from(document.fonts).filter((f) => f.status === "loaded").length);
  say("pictures", "", Array.from(document.images).filter((i) => i.complete && i.naturalWidth > 0).length);
  for (const [selector, property] of cfg.styles || []) {
    const e = document.querySelector(selector);
    say("style " + selector + " " + property, e ? getComputedStyle(e).getPropertyValue(property).trim() : "no element", e ? e.getBoundingClientRect().left : -1);
  }
  return out;
}
`

// probed is the answer of the probe to one question in one draw: its words and its number.
func probed(t *testing.T, m renderMeasure, draw int, key string) (string, float64) {
	t.Helper()
	for _, f := range m.Draws[draw].Findings {
		if f.Key == "probe "+key {
			return f.What, f.Value
		}
	}
	t.Fatalf("%s: the probe did not answer %q: %+v", m.Draws[draw].Name, key, m.Draws[draw].Findings)
	return "", 0
}

// odinsPage is a page as Odin writes one (odin internal/uipage): its head names the four stylesheets beside it.
func odinsPage(body string) string {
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

// The command draws in the browser what the folder holds and nothing else, and runs no script but the rules. A
// stand-in for the rules asks the page what a test needs to know.
func TestRenderLoadsThePagesFolderOnlyAndRunsNoScriptOfThePage(t *testing.T) {
	t.Parallel()
	script := renderImage(t)

	// The pages folder as Odin writes it from a design input (the first fixture input): the page's stylesheets, the
	// fonts they name, the logo of each mode. A computed style is the stylesheets', not the browser's own; the faces
	// are loaded before the rules run; the mode is set both ways, as the system's and as data-theme on the root.
	t.Run("the stylesheets, the fonts and the pictures of the folder load, in the mode asked for", func(t *testing.T) {
		files := map[string]string{
			"home.html": odinsPage(`<header class="ds-nav"><img src="logo/logo.svg" alt="Example Studio" data-logo="light"><img src="logo/logo-dark.svg" alt="Example Studio" data-logo="dark"></header>
<main><div class="ds-page"><h1>Example Studio</h1><p>A small room with good light.</p><button class="ds-btn" data-variant="filled" type="button">Book a session</button></div></main>`),
			"recipes.css": `:root[data-theme="dark"] [data-logo="light"], :root[data-theme="light"] [data-logo="dark"] { display: none !important; }
`,
			"placeholder.svg": `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 4 3"/>`,
		}
		for name, from := range map[string]string{"tokens.css": "tokens.css", "fonts.css": "fonts.css", "components.css": "reference/components.css",
			"logo/logo.svg": "logo/logo.svg", "logo/logo-dark.svg": "logo/logo-dark.svg",
			"fonts/figtree/web/Figtree[wght].woff2":         "fonts/figtree/web/Figtree[wght].woff2",
			"fonts/figtree/web/Figtree-Italic[wght].woff2":  "fonts/figtree/web/Figtree-Italic[wght].woff2",
			"fonts/youngserif/web/YoungSerif-Regular.woff2": "fonts/youngserif/web/YoungSerif-Regular.woff2"} {
			b, err := os.ReadFile(filepath.Join("testdata", "design-input", from))
			if err != nil {
				t.Fatal(err)
			}
			files[name] = string(b)
		}
		dir := renderWork(t, renderProbe, files)
		draws := []renderDraw{
			{"home.html", renderName("home", "", "light", 390), 390, "light", true},
			{"home.html", renderName("home", "", "dark", 390), 390, "dark", true},
			{"home.html", renderName("home", "", "light", 1280), 1280, "light", false},
		}
		config := map[string]any{"echo": "the config reached the rules", "styles": [][2]string{{".ds-btn", "min-height"}, {".ds-btn", "background-color"},
			{".ds-btn", "font-family"}, {".ds-nav", "background-color"}, {`[data-logo="light"]`, "display"}, {`[data-logo="dark"]`, "display"}}}
		out := renderOut(t)
		code, stdout, stderr := runRender(t, script, dir, out, renderJob(config, draws...))
		rendered(t, code, stdout, stderr)
		m := readMeasure(t, out, draws, false)
		for i, mode := range []string{"light", "dark"} {
			name := draws[i].Name
			if got, _ := probed(t, m, i, "echo"); got != "the config reached the rules" {
				t.Errorf("%s: the rules got the config's echo as %q", name, got)
			}
			if _, width := probed(t, m, i, "window"); width != 390 {
				t.Errorf("%s: the window is %v wide, want 390", name, width)
			}
			theme, _ := probed(t, m, i, "theme")
			scheme, _ := probed(t, m, i, "scheme")
			if theme != mode || scheme != mode {
				t.Errorf("%s: data-theme is %q and the system's mode %q, want both %s", name, theme, scheme, mode)
			}
			// The browser's own button has no least height and no face of the company.
			if got, _ := probed(t, m, i, "style .ds-btn min-height"); got != "44px" {
				t.Errorf("%s: the button's least height is %q, want the 44px of tokens.css through components.css", name, got)
			}
			if got, _ := probed(t, m, i, "style .ds-btn font-family"); !strings.Contains(got, "Figtree") {
				t.Errorf("%s: the button's face is %q, want Figtree", name, got)
			}
			if status, loaded := probed(t, m, i, "fonts"); status != "loaded" || loaded < 1 {
				t.Errorf("%s: the faces are %q with %v loaded when the rules ran, want them loaded", name, status, loaded)
			}
			if _, n := probed(t, m, i, "pictures"); n != 2 {
				t.Errorf("%s: %v pictures are loaded, want the logo of each mode", name, n)
			}
			shown, _ := probed(t, m, i, `style [data-logo="`+mode+`"] display`)
			other := map[string]string{"light": "dark", "dark": "light"}[mode]
			hidden, _ := probed(t, m, i, `style [data-logo="`+other+`"] display`)
			if shown == "none" || hidden != "none" {
				t.Errorf("%s: the logo of %s mode has display %q and the other %q: the page shows the file of the mode", name, mode, shown, hidden)
			}
		}
		light, _ := probed(t, m, 0, "style .ds-btn background-color")
		dark, _ := probed(t, m, 1, "style .ds-btn background-color")
		if light != "rgb(31, 111, 92)" || dark == light {
			t.Errorf("the filled button is %q in light mode and %q in dark, want the accent of tokens.css in each", light, dark)
		}
		// The pictures are of the styled page: the navigation's ground is the token's, in each mode. The navigation
		// starts 8 pixels in, after the margin the browser gives a body.
		for i := range draws {
			ground, _ := probed(t, m, i&1, "style .ds-nav background-color")
			var r, g, b uint8
			if _, err := fmt.Sscanf(ground, "rgb(%d, %d, %d)", &r, &g, &b); err != nil {
				t.Fatalf("the navigation's ground is %q", ground)
			}
			img := readPicture(t, out, draws[i].Name)
			if got := pixel(img, draws[i].Width-16, 20); got != [3]uint8{r, g, b} {
				t.Errorf("%s: the navigation's ground is %v in the picture and %s in the page", draws[i].Name, got, ground)
			}
		}
	})

	// Page JavaScript is off: a script in the page, a script file of the folder, an event handler and a module do not
	// run, and what a page keeps for a browser with no script (noscript) is shown. The rules still run, in that page,
	// and in a page whose own policy allows no script at all.
	t.Run("no script of the page runs, and the rules do", func(t *testing.T) {
		dir := renderWork(t, renderProbe, map[string]string{
			"home.html": `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>Example Studio</title>
<style>body{margin:0}.p{width:100px;height:100px;background:#00f}</style>
<noscript><style>.p{background:#0a0}</style></noscript>
<script src="ran.js"></script>
<script>document.documentElement.setAttribute("data-ran", "a script of the page"); document.querySelector("style").textContent += ".p{background:#f00}";</script>
</head><body onload="document.documentElement.setAttribute('data-ran', 'onload')"><div class="p"></div>
<img src="gone.png" alt="" onerror="document.documentElement.setAttribute('data-ran', 'onerror')">
<script type="module">document.documentElement.setAttribute("data-ran", "a module");</script>
</body></html>
`,
			"ran.js": `document.documentElement.setAttribute("data-ran", "a script file of the folder");` + "\n",
			"strict.html": `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>Example Studio</title>
<meta http-equiv="Content-Security-Policy" content="script-src 'none'">
</head><body><p>Example Studio</p></body></html>
`,
		})
		draws := []renderDraw{{"home.html", renderName("home", "", "light", 390), 390, "light", true}, {"strict.html", renderName("strict", "", "light", 390), 390, "light", true}}
		out := renderOut(t)
		code, stdout, stderr := runRender(t, script, dir, out, renderJob(map[string]any{"echo": "ok"}, draws...))
		rendered(t, code, stdout, stderr)
		m := readMeasure(t, out, draws, false)
		if ran, _ := probed(t, m, 0, "ran"); ran != "no" {
			t.Errorf("%s ran", ran)
		}
		for i, d := range draws {
			if echo, _ := probed(t, m, i, "echo"); echo != "ok" {
				t.Errorf("%s: the rules did not run with the config: echo %q", d.Name, echo)
			}
		}
		if got := pixel(readPicture(t, out, draws[0].Name), 50, 50); got != [3]uint8{0, 170, 0} {
			t.Errorf("the block is %v, want the green of the page's noscript: blue says scripts were on, red that one ran", got)
		}
	})

	// The page names a server, files beside the pages folder and files that a link of the folder points to, in every
	// way a page without script can: none is loaded and the server is never reached. What the folder holds is loaded.
	// The pinned browser has a refusal of its own for a request from a page of the network to this machine (Local
	// Network Access), which would keep the test's server unreached whatever the command did. So this run starts the
	// same browser with that refusal off (a module around the baked Playwright, named in YGG_PLAYWRIGHT): the
	// command's own guard is then all that stands before the server.
	t.Run("nothing outside the folder loads", func(t *testing.T) {
		around := filepath.Join(t.TempDir(), "playwright.cjs")
		baked := filepath.Join(filepath.Dir(filepath.Dir(script)), "a11y", "node_modules", "playwright-core")
		put(t, filepath.Dir(around), map[string]string{"playwright.cjs": `const baked = require(` + strconv.Quote(baked) + `);
module.exports = { chromium: { launch: (options = {}) => baked.chromium.launch({ ...options, args: [...(options.args ?? []), "--disable-features=LocalNetworkAccessChecks"] }) } };
`})
		port, hits := listener(t)
		server := "http://127.0.0.1:" + strconv.Itoa(port)
		root := t.TempDir()
		dir := filepath.Join(root, "work")
		leak := func(name string) string { return ":root { --leak-" + name + ": yes; }\n" }
		put(t, root, map[string]string{"above.css": leak("above")})
		put(t, dir, map[string]string{
			"rules.js": renderProbe,
			// Beside the pages: a page reaches them with ../, with an encoded ../, with a file address, and through a link.
			"outside.css": leak("outside"), "encoded.css": leak("encoded"), "file.css": leak("file"), "linked.css": leak("linked"), "imported.css": leak("imported"),
			"outside.svg": `<svg xmlns="http://www.w3.org/2000/svg" width="8" height="8"/>`,
			"pages/inside.css": `@import url("` + server + `/import.css");
@import url("../imported.css");
@font-face { font-family: "Leak"; src: url("` + server + `/face.woff2") format("woff2"); }
:root { --inside: yes; }
body { margin: 0; font-family: "Leak", sans-serif; background: url("` + server + `/ground.png"); }
.p { width: 100px; height: 100px; background: #00f; }
`,
			"pages/inside.svg": `<svg xmlns="http://www.w3.org/2000/svg" width="8" height="8"><rect width="8" height="8" fill="#0a0"/></svg>`,
			"pages/other.html": `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>Example Studio</title></head><body style="margin:0;background:#f00"></body></html>`,
			"pages/leak.html": `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>Example Studio</title>
<meta http-equiv="refresh" content="0; url=other.html">
<link rel="stylesheet" href="inside.css">
<link rel="stylesheet" href="` + server + `/sheet.css">
<link rel="stylesheet" href="../outside.css">
<link rel="stylesheet" href="../../above.css">
<link rel="stylesheet" href="..%2fencoded.css">
<link rel="stylesheet" href="file://` + filepath.Join(dir, "file.css") + `">
<link rel="stylesheet" href="link.css">
<link rel="preload" as="image" href="` + server + `/preload.png">
<link rel="icon" href="` + server + `/icon.png">
</head><body><div class="p"></div><p>Example Studio</p>
<img src="inside.svg" alt=""><img src="` + server + `/picture.png" alt=""><img src="../outside.svg" alt=""><img src="file://` + filepath.Join(dir, "outside.svg") + `" alt="">
<img srcset="` + server + `/set.png 2x" alt=""><picture><source srcset="` + server + `/source.png"><img alt=""></picture>
<iframe src="` + server + `/frame"></iframe><iframe src="other.html"></iframe>
<object data="` + server + `/object"></object><embed src="` + server + `/embed">
<video poster="` + server + `/poster.png" src="` + server + `/video.mp4" autoplay></video><audio src="` + server + `/audio.mp3" autoplay></audio>
<form action="` + server + `/form"><input name="q"></form><a href="` + server + `/link" ping="` + server + `/ping">Example Studio</a>
</body></html>
`,
		})
		if err := os.Symlink(filepath.Join(dir, "linked.css"), filepath.Join(dir, "pages", "link.css")); err != nil {
			t.Fatal(err)
		}
		draws := []renderDraw{{"leak.html", renderName("leak", "", "light", 390), 390, "light", true}, {"leak.html", renderName("leak", "", "dark", 390), 390, "dark", true}}
		leaks := []string{"outside", "above", "encoded", "file", "linked", "imported"}
		styles := [][2]string{{":root", "--inside"}}
		for _, name := range leaks {
			styles = append(styles, [2]string{":root", "--leak-" + name})
		}
		out := renderOut(t)
		code, stdout, stderr := runRender(t, script, dir, out, renderJob(map[string]any{"styles": styles}, draws...), "YGG_PLAYWRIGHT="+around)
		rendered(t, code, stdout, stderr)
		m := readMeasure(t, out, draws, false)
		if n := hits.Load(); n != 0 {
			t.Errorf("%d requests reached a server outside the folder", n)
		}
		for i, d := range draws {
			if inside, _ := probed(t, m, i, "style :root --inside"); inside != "yes" {
				t.Errorf("%s: the stylesheet of the folder was not loaded: --inside is %q", d.Name, inside)
			}
			for _, name := range leaks {
				if got, _ := probed(t, m, i, "style :root --leak-"+name); got != "" {
					t.Errorf("%s: the stylesheet %s.css, outside the pages folder, was loaded", d.Name, name)
				}
			}
			if _, n := probed(t, m, i, "pictures"); n != 1 {
				t.Errorf("%s: %v pictures are loaded, want the one of the folder", d.Name, n)
			}
			// The page stayed: it asked to go to another page, and the picture is still its own.
			if got := pixel(readPicture(t, out, d.Name), 50, 50); got != [3]uint8{0, 0, 255} {
				t.Errorf("%s: the block is %v, want blue: the picture is not of the page asked for", d.Name, got)
			}
		}
	})

	// The picture is the full page at the window's width, cut at 1600 pixels, and never shorter than the window of 900,
	// as the capture rung's. What the mode starts is over before the rules measure: a transition is at its end, and a
	// face that only the page's dark mode names is loaded.
	t.Run("the width, the cut and a page that moves with its mode", func(t *testing.T) {
		page := func(height int) string {
			return `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>Example Studio</title>
<style>@font-face{font-family:"Late";src:url("/late.woff2") format("woff2")}
html{background:#fff}@media (prefers-color-scheme: dark){html{background:#000}}
body{margin:0;height:` + strconv.Itoa(height) + `px}
main{width:100px;height:100px;background:#00f;margin-left:0;transition:margin-left 30s linear}
html[data-theme="dark"] main{margin-left:200px}
h1{margin:0;font-size:20px}html[data-theme="dark"] h1{font-family:"Late",serif}</style></head><body><main></main><h1>Example Studio</h1></body></html>
`
		}
		face, err := os.ReadFile(filepath.Join("testdata", "design-input", "fonts", "youngserif", "web", "YoungSerif-Regular.woff2"))
		if err != nil {
			t.Fatal(err)
		}
		dir := renderWork(t, renderProbe, map[string]string{"short.html": page(300), "tall.html": page(3000), "sub/deep.html": page(1000), "late.woff2": string(face)})
		draws := []renderDraw{
			{"short.html", renderName("short", "", "light", 320), 320, "light", true},
			{"short.html", renderName("short", "", "dark", 1280), 1280, "dark", true},
			{"tall.html", renderName("tall", "", "light", 390), 390, "light", false},
			{"tall.html", renderName("tall", "", "dark", 390), 390, "dark", true},
			{"sub/deep.html", renderName("deep", "", "light", 820), 820, "light", true},
		}
		heights := []int{900, 900, 1600, 1600, 1000}
		out := renderOut(t)
		code, stdout, stderr := runRender(t, script, dir, out, renderJob(map[string]any{"styles": [][2]string{{"main", "margin-left"}}}, draws...))
		rendered(t, code, stdout, stderr)
		m := readMeasure(t, out, draws, false)
		entries, _ := os.ReadDir(out)
		if len(entries) != len(draws)+1 {
			t.Errorf("%d files in the folder, want the %d pictures and measure.json: %v", len(entries), len(draws), entries)
		}
		for i, d := range draws {
			img := readPicture(t, out, d.Name)
			if b := img.Bounds(); b.Dx() != d.Width || b.Dy() != heights[i] {
				t.Errorf("%s is %dx%d, want %dx%d", d.Name, b.Dx(), b.Dy(), d.Width, heights[i])
			}
			ground, left := [3]uint8{255, 255, 255}, 0
			if d.Mode == "dark" {
				ground, left = [3]uint8{0, 0, 0}, 200
			}
			if got, block := pixel(img, d.Width-5, 500), pixel(img, left+50, 50); got != ground || block != [3]uint8{0, 0, 255} {
				t.Errorf("%s: the ground is %v and the block at %d is %v, want %v and blue", d.Name, got, left+50, block, ground)
			}
			if !d.Measure {
				continue
			}
			if _, width := probed(t, m, i, "window"); int(width) != d.Width {
				t.Errorf("%s: the window is %v wide", d.Name, width)
			}
			if margin, at := probed(t, m, i, "style main margin-left"); int(at) != left {
				t.Errorf("%s: the rules measured the block at %v (margin %s), want %d: the change of the mode was not over", d.Name, at, margin, left)
			}
			faces := map[string]float64{"light": 0, "dark": 1}[d.Mode]
			if status, loaded := probed(t, m, i, "fonts"); status != "loaded" || loaded != faces {
				t.Errorf("%s: the faces are %q with %v loaded when the rules ran, want %v loaded: only the page's dark mode names the face", d.Name, status, loaded, faces)
			}
		}
	})

	// The rules' own error is a failure of the run: one line that names the draw, a non-zero exit and no measure.json,
	// never an empty list of findings.
	t.Run("rules that fail", func(t *testing.T) {
		for name, c := range map[string]struct{ rules, want string }{
			"rules that throw":                   {"(cfg) => { throw new Error(\"boom, said the rules\"); }\n", "boom, said the rules"},
			"rules that return a number":         {"(cfg) => 5\n", "no list of findings"},
			"rules that return no list":          {"(cfg) => ({ findings: \"none\" })\n", "no list of findings"},
			"rules that are no function":         {"// only a number\n42\n", "not a function"},
			"rules that are no script":           {"(cfg) => {\n", "the rules"},
			"rules that return what is not data": {"(cfg) => [{ rule: \"probe\", key: \"probe\", element: \"\", what: \"\", value: 1n }]\n", "the rules"},
		} {
			dir := renderWork(t, c.rules, map[string]string{"home.html": "<!doctype html><html lang=\"en\"><head><meta charset=\"utf-8\"><title>Example Studio</title></head><body></body></html>\n"})
			draws := []renderDraw{{"home.html", renderName("home", "", "dark", 390), 390, "dark", false}, {"home.html", renderName("home", "", "light", 390), 390, "light", true}}
			out := renderOut(t)
			code, stdout, stderr := runRender(t, script, dir, out, renderJob(map[string]any{}, draws...))
			if code == 3 {
				rendered(t, code, stdout, stderr)
			}
			if code != 1 || !oneLine(stderr, "render: "+draws[1].Name+": ") || !strings.Contains(stderr, c.want) {
				t.Errorf("%s: exit %d, want 1 and one line on stderr that names the draw and %q\nstderr: %s\nstdout: %s", name, code, c.want, stderr, stdout)
			}
			if _, err := os.Stat(filepath.Join(out, "measure.json")); err == nil {
				t.Errorf("%s: a run that failed wrote a measure.json", name)
			}
		}
	})

	// A page has a time to settle in (20 seconds; YGG_RENDER_PAGE_MS sets another). A page that takes longer fails its
	// draw: the run does not wait for it.
	t.Run("a page that does not settle in its time", func(t *testing.T) {
		dir := renderWork(t, renderProbe, map[string]string{"home.html": "<!doctype html><html lang=\"en\"><head><meta charset=\"utf-8\"><title>Example Studio</title></head><body></body></html>\n"})
		draws := []renderDraw{{"home.html", renderName("home", "", "light", 390), 390, "light", true}}
		out := renderOut(t)
		code, stdout, stderr := runRender(t, script, dir, out, renderJob(map[string]any{}, draws...), "YGG_RENDER_PAGE_MS=1")
		if code == 3 {
			rendered(t, code, stdout, stderr)
		}
		if code != 1 || !oneLine(stderr, "render: "+draws[0].Name+": the page did not settle") {
			t.Errorf("exit %d, want 1 and one line on stderr that names the draw and says the page did not settle\nstderr: %s\nstdout: %s", code, stderr, stdout)
		}
		if entries, _ := os.ReadDir(out); len(entries) != 0 {
			t.Errorf("the folder holds %v, want neither a picture nor a measure.json", entries)
		}
	})

	// A picture over 2 MiB is a failure, as it is a finding of the capture rung: the picture is not kept.
	t.Run("a picture over 2 MiB", func(t *testing.T) {
		dir := renderWork(t, renderProbe, map[string]string{"noise.html": `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>Example Studio</title>
<style>body{margin:0}svg{display:block}</style></head><body>
<svg width="1280" height="1600"><filter id="n"><feTurbulence type="fractalNoise" baseFrequency="0.9" numOctaves="4"/></filter><rect width="100%" height="100%" filter="url(#n)"/></svg>
</body></html>
`})
		draws := []renderDraw{{"noise.html", renderName("noise", "", "light", 1280), 1280, "light", true}}
		out := renderOut(t)
		code, stdout, stderr := runRender(t, script, dir, out, renderJob(map[string]any{}, draws...))
		if code == 3 {
			rendered(t, code, stdout, stderr)
		}
		if code != 1 || !oneLine(stderr, "render: "+draws[0].Name+": ") || !strings.Contains(stderr, "over the 2 MiB") {
			t.Errorf("exit %d, want 1 and one line on stderr that names the draw and the 2 MiB\nstderr: %s\nstdout: %s", code, stderr, stdout)
		}
		entries, _ := os.ReadDir(out)
		if len(entries) != 0 {
			t.Errorf("the folder holds %v, want neither the picture nor a measure.json", entries)
		}
	})
}
