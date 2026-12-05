package midgard

import (
	"os"
	"path/filepath"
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
	flat := strings.Join(strings.Fields(prompt(t, "implementer.md")), " ")
	for _, want := range []string{"`submit`", "ygg.implement/v1", "`blocked`", "only when the work cannot be done",
		"Your task's contract is in your input `task`, under The contract: copy it exactly"} {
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
