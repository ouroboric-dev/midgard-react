package midgard

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func prompt(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("prompts", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// sensible checks a prompt is a page or two and keeps the benchmark out of an agent's reach.
func sensible(t *testing.T, names []string) {
	t.Helper()
	for _, name := range names {
		text := prompt(t, name)
		if len(text) < 600 || len(text) > 12<<10 {
			t.Errorf("%s is %d bytes; a prompt is a page or two", name, len(text))
		}
		for _, bad := range []string{"huldra", "hidden suite", "ouroboric-private", "benchmark"} {
			if strings.Contains(strings.ToLower(text), bad) {
				t.Errorf("%s mentions %q; an agent that builds a product never learns what scores it", name, bad)
			}
		}
	}
}

// The release (gallery-runtime T17): the implementer prompt and the web template's AGENTS.md name release.sh and
// say to keep it working, as they do for run.sh.
func TestPromptNamesTheRelease(t *testing.T) {
	t.Parallel()
	agents, err := os.ReadFile(filepath.Join("templates", "web", "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"prompts/implementer.md": prompt(t, "implementer.md"), "templates/web/AGENTS.md": string(agents)} {
		if !strings.Contains(text, "release.sh") {
			t.Errorf("%s does not name release.sh", name)
		}
		if !strings.Contains(strings.Join(strings.Fields(text), " "), "Keep `run.sh`, `serve.mjs` and `release.sh` working") {
			t.Errorf("%s does not say to keep run.sh, serve.mjs and release.sh working", name)
		}
	}
}

// The store in a spec (gallery-runtime T18): the rung has no store, the acceptance run has the real one. The
// implementer prompt and the web template's AGENTS.md say when a spec stubs it.
func TestPromptSaysWhenToStubTheStore(t *testing.T) {
	t.Parallel()
	agents, err := os.ReadFile(filepath.Join("templates", "web", "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"prompts/implementer.md": prompt(t, "implementer.md"), "templates/web/AGENTS.md": string(agents)} {
		flat := strings.Join(strings.Fields(text), " ")
		for _, want := range []string{"YGG_E2E_STORE", "unset", "`page.route`", "/<bucket>/", "`1`", "ygg-store"} {
			if !strings.Contains(flat, want) {
				t.Errorf("%s does not mention %s", name, want)
			}
		}
		if !strings.Contains(flat, "only when `YGG_E2E_STORE` is unset") {
			t.Errorf("%s does not say a spec stubs the store only when YGG_E2E_STORE is unset", name)
		}
	}
}

// The typed answer (typed-boundaries T27): the implementer hands its answer back through submit, or as one
// ygg.implement/v1 document, and finds its task's contract in its input task.
func TestPromptAsksForTheTypedAnswer(t *testing.T) {
	t.Parallel()
	flat := strings.Join(strings.Fields(prompt(t, "implementer.md")), " ")
	for _, want := range []string{"`submit`", "ygg.implement/v1", "`blocked`", "only when the work cannot be done",
		"Your task's contract is in your input `task`, under The contract", "copy your task's contract exactly"} {
		if !strings.Contains(flat, want) {
			t.Errorf("prompts/implementer.md does not say %q", want)
		}
	}
}

// The UI design (UI-T08, spec §9.4): the implementer reads ui.md, the screen's prototype, the reference's screenshots
// and components.css, and builds only from theme tokens and base components. A component of the product's own is
// built from its recipe in ui.md; the design is the owner's, so a missing recipe or screen goes back to a person and
// is never made up or written into the design by the implementer (spec §7.1).
func TestPromptNamesTheUIDesign(t *testing.T) {
	t.Parallel()
	flat := strings.Join(strings.Fields(prompt(t, "implementer.md")), " ")
	for _, want := range []string{
		"input `ui-design`",
		".ygg-inputs/ui-design/ui.md",
		"the prototype of each screen your task names",
		"design/reference/screenshots/",
		"design/reference/components.css",
		"only from theme tokens and the base components",
		"no colour, font family, font size, radius, shadow or duration of your own",
		"light and dark",
		"from its recipe in ui.md",
		"`data-component`", "`data-part`",
		"src/routes/styleguide.tsx", "src/routes/styleguide.test.tsx",
		"has no recipe for", "answer `blocked`", "the UI gate",
		"Never change the UI design",
	} {
		if !strings.Contains(flat, want) {
			t.Errorf("prompts/implementer.md does not say %q", want)
		}
	}
	for _, file := range []string{"styleguide.tsx", "styleguide.test.tsx"} {
		if _, err := os.Stat(filepath.Join("templates", "web", "src", "routes", file)); err != nil {
			t.Errorf("the prompt names a file the template lacks: %v", err)
		}
	}
}

// The screen model (SM-T04, spec §9.4): the implementer reads screen-model.md and follows it when the leaf holds it,
// and skips it when it does not, so a leaf made from an earlier template needs no change. What the prompt says of the
// model's shape and its check is all in that one section.
func TestPromptNamesTheScreenModelOnlyForALeafThatHasIt(t *testing.T) {
	t.Parallel()
	text := prompt(t, "implementer.md")
	before, rest, ok := strings.Cut(text, "\n## The screen model\n")
	if !ok {
		t.Fatal(`prompts/implementer.md has no section "## The screen model"`)
	}
	section, after, _ := strings.Cut(rest, "\n## ")
	flat := strings.Join(strings.Fields(section), " ")
	// The condition comes first.
	if !strings.HasPrefix(flat, "This section is only for a leaf that holds `screen-model.md` at its root. If yours does not, skip it") {
		t.Errorf("the section does not open with its condition:\n%s", section)
	}
	for _, want := range []string{
		"read `screen-model.md` before you write code, and follow it",
		"screen type", "hook", "view", "`src/screens/<screen>/`", "a route only joins them",
		"`/opt/ygg/checks/web-boundaries.sh`", "in the leaf's top folder", "fix every finding", "answer `blocked`",
	} {
		if !strings.Contains(flat, want) {
			t.Errorf("the section does not say %q", want)
		}
	}
	outside := regexp.MustCompile(`src/screens|src/data|screen type|\bhooks?\b|web-boundaries`)
	if found := outside.FindString(before + "\n" + after); found != "" {
		t.Errorf("the prompt speaks of %q outside the section, where a leaf without screen-model.md reads it too", found)
	}
	// The command the section names is the rung's script, where the image holds the checks.
	if _, err := os.Stat(filepath.Join("devcontainer", "checks", "web-boundaries.sh")); err != nil {
		t.Errorf("the prompt names a script the realm lacks: %v", err)
	}
}

// Each screen at its address (RS-T08, spec §9.4): the implementer builds a screen of its task at the address that
// ui.md gives it, since the capture rung photographs that address.
func TestPromptSaysToBuildEachScreenAtItsAddress(t *testing.T) {
	t.Parallel()
	text := strings.Join(strings.Fields(prompt(t, "implementer.md")), " ")
	for _, want := range []string{"at the address that `ui.md` gives", "photographs"} {
		if !strings.Contains(text, want) {
			t.Errorf("the implementer prompt lacks %q", want)
		}
	}
}

// Signed-in screens (RS-T18): the capture rung sends no credentials, so a guard that asks the API shows its screen
// and a guard that reads the browser shows the sign-in page. The implementer prompt makes the first the rule.
func TestPromptGuardsAskTheAPI(t *testing.T) {
	t.Parallel()
	flat := strings.Join(strings.Fields(prompt(t, "implementer.md")), " ")
	for _, want := range []string{
		"guard of a screen asks the API (for example `GET /me`)",
		"never reads a token from the browser",
		"the token goes in a request header",
		"a private link carries its secret in the address and the API checks it",
	} {
		if !strings.Contains(flat, want) {
			t.Errorf("prompts/implementer.md does not say %q", want)
		}
	}
}

// The layout and the logo (change 2026-12-07-ui-design-quality, UI-Q07): a prototype is laid out with the design
// system's layout classes and names a logo by its light file. The implementer keeps those classes, which the leaf's
// recipes hold, and places a logo only with the component that shows the file of the mode.
func TestPromptNamesTheLayoutClassesAndTheLogo(t *testing.T) {
	t.Parallel()
	flat := strings.Join(strings.Fields(prompt(t, "implementer.md")), " ")
	for _, want := range []string{
		"`ds-page`", "`ds-stack`", "`ds-row`", "`ds-grid`", "`data-gap`", `data-width="narrow"`,
		"`Logo`", "src/components/ui/logo.tsx", "the file of the mode", "Never write an `<img>` of a logo file",
	} {
		if !strings.Contains(flat, want) {
			t.Errorf("prompts/implementer.md does not say %q", want)
		}
	}
	agents, err := os.ReadFile(filepath.Join("templates", "web", "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"`ds-page`", "`ds-stack`", "`ds-row`", "`ds-grid`", "`data-gap`", "`<Logo name=\"...\" />`", "src/components/ui/logo.tsx", "the file of the mode"} {
		if !strings.Contains(string(agents), want) {
			t.Errorf("templates/web/AGENTS.md does not say %q", want)
		}
	}
	if _, err := os.Stat(filepath.Join("templates", "web", "src", "components", "ui", "logo.tsx")); err != nil {
		t.Errorf("the prompt names a file the template lacks: %v", err)
	}
}

// The icons (change product-icons): a prototype names the company's icon with <svg data-icon>, and the implementer
// draws it with Icon by the same name, never by hand and never from a library; a missing icon is asked for.
func TestPromptNamesTheCompanysIcons(t *testing.T) {
	t.Parallel()
	flat := strings.Join(strings.Fields(prompt(t, "implementer.md")), " ")
	for _, want := range []string{"`data-icon`", "`<Icon name=", "src/components/ui/icon.tsx", "design/icons/", "never draw an icon by hand", "icon library", "ask for"} {
		if !strings.Contains(flat, want) {
			t.Errorf("prompts/implementer.md does not say %q", want)
		}
	}
	agents, err := os.ReadFile(filepath.Join("templates", "web", "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	flat = strings.Join(strings.Fields(string(agents)), " ")
	for _, want := range []string{"`<Icon name=", "design/icons/", "icon library", "ask for"} {
		if !strings.Contains(flat, want) {
			t.Errorf("templates/web/AGENTS.md does not say %q", want)
		}
	}
}

// A task that disagrees with the leaf's rules (given-up-tasks GU-T04b, spec §9.4): the rules win, and the
// implementer names the disagreement in its answer, so a reviewer and the operator can see it.
func TestPromptSaysTheLeafsRulesWinOverTheTask(t *testing.T) {
	t.Parallel()
	flat := strings.Join(strings.Fields(prompt(t, "implementer.md")), " ")
	if want := "Where the task and `AGENTS.md` disagree, follow `AGENTS.md` and name the disagreement in your summary."; !strings.Contains(flat, want) {
		t.Errorf("implementer.md lacks %q", want)
	}
}

// A task whose contract text and words disagree (review-loop RL-T15b, spec §9.4): the contract text wins, after the
// leaf's rules, and the implementer names the disagreement, so the order reads in one place: AGENTS.md, the task's
// contract text, the task's words.
func TestPromptSaysTheContractTextWinsOverTheTasksWords(t *testing.T) {
	t.Parallel()
	flat := strings.Join(strings.Fields(prompt(t, "implementer.md")), " ")
	rules := "Where the task and `AGENTS.md` disagree, follow `AGENTS.md` and name the disagreement in your summary."
	want := "Where the task's contract text and its words disagree, follow the contract text and name the disagreement in your summary."
	if !strings.Contains(flat, rules+" "+want) {
		t.Errorf("implementer.md lacks %q right after the rule on AGENTS.md", want)
	}
}

// The API's contract (change contract-input): the implementer copies the file Odin gives in its input api_contract,
// whole, over its copy, and never retypes it; the contract rung compares the two.
func TestPromptSaysToCopyTheAPIContractFromItsInput(t *testing.T) {
	t.Parallel()
	flat := strings.Join(strings.Fields(prompt(t, "implementer.md")), " ")
	for _, want := range []string{"your input `api_contract`", "copy that file whole over `contracts/api.openapi.yaml`", "never retype",
		"The factory's contract check compares your copy with that file"} {
		if !strings.Contains(flat, want) {
			t.Errorf("implementer.md lacks %q", want)
		}
	}
}

// The rules both web templates share hold in the standalone one too: the release, the layout classes, the logo and
// the icons.
func TestTheStandaloneRulesKeepTheSharedOnes(t *testing.T) {
	t.Parallel()
	flat := strings.Join(strings.Fields(templateFiles(t, standaloneTemplate)["AGENTS.md"]), " ")
	for _, want := range []string{"Keep `run.sh`, `serve.mjs` and `release.sh` working", "`ds-page`", "`ds-stack`", "`ds-row`", "`ds-grid`", "`data-gap`",
		"`<Logo name=\"...\" />`", "the file of the mode", "`<Icon name=", "design/icons/", "icon library", "ask for"} {
		if !strings.Contains(flat, want) {
			t.Errorf("templates/%s/AGENTS.md does not say %q", standaloneTemplate, want)
		}
	}
}
