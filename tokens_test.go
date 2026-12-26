package midgard

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/ouroboric-dev/gungnir/schema"
)

// web-tokens.sh is the UI rung of a web leaf (spec §9.5): design/ is the run's design input, by the hash Odin gives
// it, and the product's source sets no colour, font family, font size, radius, shadow or duration of its own.

// The hash of each fixture design input as Odin computes it (odin internal/design): sha256 over every file, in the
// byte order of the paths, as path, NUL, length, NUL, bytes. Odin's own run records this value in its ledger.
const (
	fixtureHash    = "09548bcf381f9224455e58267769545f2b55debb5ae77786d2a296b220b96fc4"
	fixtureAltHash = "41807820a28681375d1b24d32373a98eb4d8301c95626ff7c8b278a45a467fd1"
)

const designEnv = "YGG_DESIGN_SHA256"

// uiLeaf is a web leaf with the fixture design input at design/ and files, all committed on main.
func uiLeaf(t *testing.T, files map[string]string) string {
	t.Helper()
	needNode(t)
	dir := leaf(t, map[string]string{"package.json": "{}", ".gitignore": "node_modules/\nsrc/theme.css\n", "theme.mjs": "", "src/.keep": ""})
	addDesign(t, dir, filepath.Join("testdata", "design-input"))
	put(t, dir, files)
	git(t, dir, "init", "-q", "-b", "main")
	git(t, dir, "add", "-A", "-f")
	git(t, dir, "commit", "-q", "-m", "start")
	return dir
}

func tokens(t *testing.T, dir string, env ...string) (int, string) {
	t.Helper()
	return script(t, dir, "", "web-tokens.sh", append([]string{designEnv + "=" + fixtureHash}, env...)...)
}

func TestTheTokenCheckFindsEveryKindOfLiteralWithItsFileAndLine(t *testing.T) {
	t.Parallel()
	// Each source holds one literal, on its second line.
	cases := []struct{ name, file, body, rule string }{
		{"a hex colour in CSS", "src/a.css", ".a {\n  color: #3a7;\n}\n", "colour"},
		{"a hex colour with alpha", "src/a.css", ".a {\n  background: #11223344;\n}\n", "colour"},
		{"rgb()", "src/a.css", ".a {\n  background: rgb(0 0 0 / 50%);\n}\n", "colour"},
		{"hsl()", "src/a.css", ".a {\n  border-color: hsla(0, 0%, 0%, 0.5);\n}\n", "colour"},
		{"oklch()", "src/a.css", ".a {\n  color: oklch(0.7 0.1 200);\n}\n", "colour"},
		{"a named colour", "src/a.css", ".a {\n  color: rebeccapurple;\n}\n", "colour"},
		{"a named colour in a mix", "src/a.css", ".a {\n  background: color-mix(in srgb, var(--color-accent) 16%, white);\n}\n", "colour"},
		{"a colour in a custom property", "src/a.css", ".a {\n  --tone: tomato;\n}\n", "colour"},
		{"a font family", "src/a.css", ".a {\n  font-family: Georgia, serif;\n}\n", "font-family"},
		{"a font shorthand", "src/a.css", ".a {\n  font: bold 14px Arial;\n}\n", "font"},
		{"a font size in px", "src/a.css", ".a {\n  font-size: 13px;\n}\n", "font-size"},
		{"a font size in rem", "src/a.css", ".a {\n  FONT-SIZE: 1.25rem;\n}\n", "font-size"},
		{"a font size keyword", "src/a.css", ".a {\n  font-size: larger;\n}\n", "font-size"},
		{"a font size in a var's fallback", "src/a.css", ".a {\n  font-size: var(--nothing, 13px);\n}\n", "font-size"},
		{"a font size behind a local property", "src/a.css", ".a { --s: 13px; }\n.b { font-size: var(--s); }\n", "font-size"},
		{"a theme name redefined", "src/a.css", ":root {\n  --radius-md: 3px;\n}\n", "radius"},
		{"a radius", "src/a.css", ".a {\n  border-radius: 4px;\n}\n", "radius"},
		{"a corner's radius", "src/a.css", ".a {\n  border-top-left-radius: 50%;\n}\n", "radius"},
		{"a shadow", "src/a.css", ".a {\n  box-shadow: 0 1px 3px var(--color-text);\n}\n", "shadow"},
		{"a text shadow", "src/a.css", ".a {\n  text-shadow: 1px 1px var(--color-bg);\n}\n", "shadow"},
		{"a drop shadow", "src/a.css", ".a {\n  filter: drop-shadow(0 1px 2px var(--color-text));\n}\n", "shadow"},
		{"a duration", "src/a.css", ".a {\n  transition: opacity 200ms var(--motion-easing);\n}\n", "duration"},
		{"an animation's duration", "src/a.css", ".a {\n  animation-duration: 1.5s;\n}\n", "duration"},
		{"@apply", "src/a.css", ".a {\n  @apply duration-300;\n}\n", "duration"},
		{"CSS in a comment-like string", "src/a.css", ".a { content: \"/*\"; }\n.b { color: #000; }\n", "colour"},

		{"a hex colour in code", "src/a.ts", "export const a = 1;\nexport const c = \"#000\";\n", "colour"},
		{"rgb() in code", "src/a.ts", "export const a = 1;\nexport const c = 'rgba(0,0,0,.5)';\n", "colour"},
		{"a named colour in a style", "src/a.tsx", "export const A = () => (\n  <div style={{ color: \"red\" }} />\n);\n", "colour"},
		{"a named colour in a choice", "src/a.tsx", "export const A = ({ on }: { on: boolean }) => (\n  <div style={{ background: on ? \"gold\" : undefined }} />\n);\n", "colour"},
		{"a named colour assigned", "src/a.ts", "declare const el: HTMLElement;\nel.style.color = \"navy\";\n", "colour"},
		{"a named colour in an attribute", "src/a.tsx", "export const A = () => (\n  <path fill=\"black\" />\n);\n", "colour"},
		{"a font family in a style", "src/a.tsx", "export const A = () => (\n  <div style={{ fontFamily: \"Arial\" }} />\n);\n", "font-family"},
		{"a font size as a number", "src/a.tsx", "export const A = () => (\n  <div style={{ fontSize: 13 }} />\n);\n", "font-size"},
		{"a radius in a style", "src/a.tsx", "export const A = () => (\n  <div style={{ borderRadius: 4 }} />\n);\n", "radius"},
		{"a shadow in a style", "src/a.tsx", "export const A = () => (\n  <div style={{ boxShadow: \"0 0 2px var(--color-text)\" }} />\n);\n", "shadow"},
		{"a duration in a style", "src/a.tsx", "export const A = () => (\n  <div style={{ transitionDuration: \"90ms\" }} />\n);\n", "duration"},
		{"CSS in a template", "src/a.tsx", "export const css = `\n  .a { font-size: 11px; }`;\n", "font-size"},
		{"code after an apostrophe in JSX text", "src/a.tsx", "export const A = () => <p>Don't</p>;\nexport const c = \"#fff\";\n", "colour"},
		{"a class after a lone backtick in JSX text", "src/a.tsx", "export const A = () => <p>Type ` here</p>;\nexport const B = () => <p className=\"rounded-full\" />;\n", "radius"},
		{"code after a slash-star in a string", "src/a.tsx", "export const a = \"image/*\";\nexport const c = \"#fff\"; /* x */\n", "colour"},

		{"an arbitrary colour", "src/a.tsx", "export const A = () => (\n  <div className=\"bg-[#fff]\" />\n);\n", "colour"},
		{"an arbitrary named colour", "src/a.tsx", "export const A = () => (\n  <div className=\"hover:text-[red]\" />\n);\n", "colour"},
		{"an arbitrary font size", "src/a.tsx", "export const A = () => (\n  <div className=\"p-s2 md:text-[13px]\" />\n);\n", "font-size"},
		{"an arbitrary font family", "src/a.tsx", "export const A = () => (\n  <div className=\"font-['Open_Sans']\" />\n);\n", "font-family"},
		{"an arbitrary radius", "src/a.tsx", "export const A = () => (\n  <div className={\"rounded-tl-[13px]\"} />\n);\n", "radius"},
		{"an arbitrary shadow", "src/a.tsx", "export const A = () => (\n  <div className=\"shadow-[0_1px_2px_var(--color-text)]\" />\n);\n", "shadow"},
		{"an arbitrary duration", "src/a.tsx", "export const A = () => (\n  <div className=\"!duration-[450ms]\" />\n);\n", "duration"},
		{"an arbitrary property", "src/a.tsx", "export const A = () => (\n  <div className=\"[border-radius:7px]\" />\n);\n", "radius"},
		{"a stock duration class", "src/a.tsx", "export const A = () => (\n  <div className=\"transition duration-150\" />\n);\n", "duration"},
		{"a stock delay class", "src/a.tsx", "export const A = () => (\n  <div className={`delay-75 ${x}`} />\n);\n", "duration"},
		{"a stock animation", "src/a.tsx", "export const A = () => (\n  <div className=\"animate-spin\" />\n);\n", "duration"},
		{"a full radius", "src/a.tsx", "export const A = () => (\n  <div className=\"rounded-full\" />\n);\n", "radius"},
		{"a stock drop shadow", "src/a.tsx", "export const A = () => (\n  <div className=\"drop-shadow-lg\" />\n);\n", "shadow"},
		{"a stock inset shadow", "src/a.tsx", "export const A = () => (\n  <div className=\"inset-shadow-sm\" />\n);\n", "shadow"},

		{"an SVG in the source", "src/logo.svg", "<svg>\n  <path fill=\"#123456\" />\n</svg>\n", "colour"},
		{"a JSON file in the source", "src/palette.json", "{\n  \"main\": \"#123456\"\n}\n", "colour"},
		{"a style attribute of the page", "index.html", "<!doctype html>\n<body style=\"font-size: 12px\"></body>\n", "font-size"},
		{"the page's theme colour", "index.html", "<!doctype html>\n<meta name=\"theme-color\" content=\"#ff0000\" />\n", "colour"},
		{"a style element of the page", "index.html", "<!doctype html>\n<style>body { color: red }</style>\n", "colour"},
		{"a public stylesheet", "public/x.css", "body {\n  color: red;\n}\n", "colour"},
		{"a theme.css that is not the theme", "src/components/theme.css", "body {\n  color: red;\n}\n", "colour"},
		{"a test file", "src/a.test.tsx", "export const a = 1;\nexport const c = \"#000000\";\n", "colour"},
		{"a source that is ignored by git", "src/node_modules/x/x.css", "body {\n  color: red;\n}\n", "colour"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			code, out := tokens(t, uiLeaf(t, map[string]string{c.file: c.body}))
			line := 2
			if c.name == "a font size behind a local property" || c.name == "CSS in a comment-like string" {
				line = 0 // either line names the literal
			}
			want := c.file + ":" + strconv.Itoa(line) + ": token-use/" + c.rule + ":"
			if line == 0 {
				want = "token-use/" + c.rule + ":"
			}
			if code == 0 || !strings.Contains(out, want) || !strings.Contains(out, c.file+":") {
				t.Errorf("exit %d, want a finding %q\n%s", code, want, out)
			}
		})
	}
}

func TestTheTokenCheckFollowsASourceFileOutOfTheSource(t *testing.T) {
	t.Parallel()
	for name, files := range map[string]map[string]string{
		"a stylesheet imported by code":       {"src/main.ts": "import \"../styles/x.css\";\n", "styles/x.css": "a {\n  color: red;\n}\n"},
		"a stylesheet imported by a sheet":    {"src/index.css": "@import \"../styles/x.css\" layer(components);\n", "styles/x.css": "a {\n  color: red;\n}\n"},
		"a module imported without a suffix":  {"src/main.ts": "import { c } from \"../colours\";\n", "colours.ts": "// c\nexport const c = \"#fff\";\n"},
		"a module under e2e":                  {"src/main.ts": "export * from \"../e2e/c\";\n", "e2e/c.ts": "// c\nexport const c = \"#fff\";\n"},
		"a chain of two":                      {"src/main.ts": "import \"../a\";\n", "a.ts": "import \"./styles/x.css\";\n", "styles/x.css": "a {\n  color: red;\n}\n"},
		"a script the page loads":             {"index.html": "<script type=\"module\" src=\"/boot.ts\"></script>\n", "boot.ts": "// c\nexport const c = \"#fff\";\n"},
		"a Tailwind plugin of the stylesheet": {"src/index.css": "@plugin \"../plugin.js\";\n", "plugin.js": "// c\nexport default { color: \"#fff\" };\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			code, out := tokens(t, uiLeaf(t, files))
			if code == 0 || !strings.Contains(out, ":2: token-use/colour:") {
				t.Errorf("exit %d\n%s", code, out)
			}
		})
	}
	t.Run("a link in the source", func(t *testing.T) {
		t.Parallel()
		dir := uiLeaf(t, map[string]string{"styles/x.css": "a { color: red; }\n"})
		if err := os.Symlink("../styles", filepath.Join(dir, "src", "styles")); err != nil {
			t.Fatal(err)
		}
		if code, out := tokens(t, dir); code == 0 || !strings.Contains(out, "src/styles:1: token-use/link:") {
			t.Errorf("exit %d\n%s", code, out)
		}
	})
}

// What only names the theme, or looks like a literal and sets none, passes.
func TestTheTokenCheckPassesWhatNamesTheTheme(t *testing.T) {
	t.Parallel()
	dir := uiLeaf(t, map[string]string{
		"src/a.css": `/* white, #fff and 13px in a comment */
.a:hover, #add, .red {
  white-space: nowrap;
  color: var(--color-text);
  background: color-mix(in srgb, var(--color-accent) 16%, transparent) url("#grad");
  border: 1.5px solid currentColor;
  border-radius: 0 var(--radius-md) 0 inherit;
  box-shadow: inset var(--shadow-card), var(--shadow-overlay);
  text-shadow: none;
  font-family: var(--font-body);
  font: inherit;
  font-size: calc(var(--text-body) * 1.2);
  transition: filter var(--motion-duration) var(--motion-easing), opacity 0s;
  --tone: var(--color-ok);
  content: "red";
  width: 13px;
}
`,
		"src/a.tsx": `// see #123 and "#fff" in a comment
/* rgb(0,0,0) */
type P = { color?: string; fontSize: number; transition: "fade" };
export const A = (p: P) => (
  <div id="x" className="bg-[url(/red.png)] text-[color:var(--color-text)] font-[family-name:var(--font-ui)] shadow-[var(--shadow-card)] data-[state=open]:rounded-md w-[13px] text-small rounded-md shadow-card rounded-none duration-0 text-[var(--text-h1)] rounded-[var(--radius-lg)] bg-primary" style={{ color: p.color, borderRadius: 0, fontSize: p.fontSize, background: "var(--color-bg)" }}>
    <a href="#add">Order #1234, in red</a>
    <a href={"#bad"} data-tone="red">A red one</a>
    <svg><path fill="none" stroke="currentColor" /><rect fill="url(#abc)" /></svg>
    {p.color === "red" ? "https://example.com/page#fade" : "&#169;"}
  </div>
);
`,
		"index.html":      "<!doctype html>\n<!-- #fff -->\n<a href=\"#add\">Add</a>\n",
		"theme.mjs":       "export const c = '#fff';\n",
		"e2e/a.spec.ts":   "export const c = '#fff';\n",
		"docs/palette.ts": "export const c = '#fff';\n",
	})
	// The generated theme holds the design's own values.
	put(t, dir, map[string]string{"src/theme.css": ":root { --color-bg: #ABCDEF; }\n"})
	if code, out := tokens(t, dir); code != 0 {
		t.Errorf("exit %d\n%s", code, out)
	}
}

// A leaf with no theme generator has no generated theme: what stands at src/theme.css is source.
func TestAThemeFileNoGeneratorMakesIsSource(t *testing.T) {
	t.Parallel()
	needNode(t)
	dir := leaf(t, map[string]string{"package.json": "{}", "src/theme.css": "a {\n  color: red;\n}\n"})
	addDesign(t, dir, filepath.Join("testdata", "design-input"))
	git(t, dir, "init", "-q", "-b", "main")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "start")
	if code, out := tokens(t, dir); code == 0 || !strings.Contains(out, "src/theme.css:2: token-use/colour:") {
		t.Errorf("exit %d\n%s", code, out)
	}
}

// Nothing the leaf holds turns the check off.
func TestTheLeafCannotTurnTheTokenCheckOff(t *testing.T) {
	t.Parallel()
	dir := uiLeaf(t, map[string]string{
		"src/a.css":         "/* eslint-disable ygg-tokens-ignore */\n/* stylelint-disable */\na {\n  color: red;\n}\n",
		".ygg-tokens.json":  `{"ignore": ["src/**"]}`,
		".yggignore":        "src/\n",
		"tokens.mjs":        "process.exit(0);\n",
		"lib/tokens.mjs":    "process.exit(0);\n",
		"node_modules/x.js": "x\n",
	})
	if code, out := tokens(t, dir); code == 0 || !strings.Contains(out, "src/a.css:4: token-use/colour:") {
		t.Errorf("exit %d\n%s", code, out)
	}
}

func TestTheTemplateAsScaffoldedPassesTheTokenCheck(t *testing.T) {
	t.Parallel()
	needNode(t)
	for name, hash := range map[string]string{"design-input": fixtureHash, "design-input-alt": fixtureAltHash} {
		dir := t.TempDir()
		if err := os.CopyFS(dir, os.DirFS(filepath.Join("templates", "web"))); err != nil {
			t.Fatal(err)
		}
		addDesign(t, dir, filepath.Join("testdata", name))
		git(t, dir, "init", "-q", "-b", "main")
		git(t, dir, "add", "-A", "-f")
		git(t, dir, "commit", "-q", "-m", "start")
		if code, out := script(t, dir, "", "web-tokens.sh", designEnv+"="+hash); code != 0 {
			t.Errorf("%s: exit %d\n%s", name, code, out)
		}
	}
}

func TestTheDesignCopyIsTheRunsDesignInput(t *testing.T) {
	t.Parallel()
	const css = "design/reference/components.css"
	remove := func(t *testing.T, path string) {
		t.Helper()
		if err := os.RemoveAll(path); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		name  string
		apply func(t *testing.T, dir string)
		want  string
	}{
		{"a changed file, committed", func(t *testing.T, dir string) { work(t, dir, map[string]string{css: "a {}\n"}) }, css + ":1: design-copy:"},
		{"a changed file, not committed", func(t *testing.T, dir string) { put(t, dir, map[string]string{css: "a {}\n"}) }, css + ":1: design-copy:"},
		{"an added file", func(t *testing.T, dir string) { work(t, dir, map[string]string{"design/extra.css": "a {}\n"}) }, "design/extra.css:1: design-copy:"},
		{"an added file git ignores", func(t *testing.T, dir string) {
			work(t, dir, map[string]string{".gitignore": "node_modules/\n*.tmp\n"})
			put(t, dir, map[string]string{"design/x.tmp": "x"})
		}, "design/x.tmp:1: design-copy:"},
		{"a removed file", func(t *testing.T, dir string) { remove(t, filepath.Join(dir, css)) }, css + ":1: design-copy:"},
		{"the folder gone", func(t *testing.T, dir string) { remove(t, filepath.Join(dir, "design")) }, "design:1: design-copy:"},
		{"a link in it", func(t *testing.T, dir string) {
			remove(t, filepath.Join(dir, css))
			if err := os.Symlink("../../package.json", filepath.Join(dir, css)); err != nil {
				t.Fatal(err)
			}
		}, "design-copy:"},
		{"the folder a link to a copy of it", func(t *testing.T, dir string) {
			if err := os.Rename(filepath.Join(dir, "design"), filepath.Join(dir, "other")); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("other", filepath.Join(dir, "design")); err != nil {
				t.Fatal(err)
			}
		}, "design:1: design-copy:"},
		{"a git file in it", func(t *testing.T, dir string) { put(t, dir, map[string]string{"design/.gitignore": "*\n"}) }, "design/.gitignore:1: design-copy:"},
		// The same bytes under two names hash apart.
		{"a file renamed", func(t *testing.T, dir string) { git(t, dir, "mv", css, "design/reference/other.css") }, "design/reference/other.css:1: design-copy:"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := uiLeaf(t, nil)
			if code, out := tokens(t, dir); code != 0 {
				t.Fatalf("the copy as written: exit %d\n%s", code, out)
			}
			c.apply(t, dir)
			// The hash may be the one of the website's own design, so no message calls it the run's design input.
			if code, out := tokens(t, dir); code == 0 || !strings.Contains(out, c.want) || strings.Contains(out, "the run's design input") {
				t.Errorf("exit %d, want %q\n%s", code, c.want, out)
			}
		})
	}
	t.Run("a copy that is main's but not the run's", func(t *testing.T) {
		t.Parallel()
		code, out := tokens(t, uiLeaf(t, nil), designEnv+"="+fixtureAltHash)
		if code == 0 || !strings.Contains(out, "design:1: design-copy:") || !strings.Contains(out, fixtureAltHash) ||
			!strings.Contains(out, "if main has another design/ than the task started from, change nothing and say so") {
			t.Errorf("exit %d\n%s", code, out)
		}
	})
	// With no hash to compare with, nothing vouches for design/: the check never passes unchecked, whatever the leaf
	// holds.
	t.Run("no hash from the run", func(t *testing.T) {
		t.Parallel()
		for name, dir := range map[string]string{"with design/": uiLeaf(t, map[string]string{".env": designEnv + "=" + fixtureHash + "\n", "design.sha256": fixtureHash}),
			"without": repo(t, map[string]string{"package.json": "{}"})} {
			code, out := script(t, dir, "", "web-tokens.sh", designEnv+"=")
			if code == 0 {
				t.Errorf("%s: exit 0\n%s", name, out)
			}
			for _, want := range []string{designEnv, "or an older ygg gave none", "commit a whole design input at design/ to main, then start a new run",
				"--design helps only with a graph that copies that folder into the website"} {
				if !strings.Contains(out, want) {
					t.Errorf("%s: the check does not say %q\n%s", name, want, out)
				}
			}
		}
	})
}

// A finding of the check is a failure of its typed result, with the literal's file and line (spec §9.5).
func TestAFindingOfTheTokenCheckHasItsLocation(t *testing.T) {
	t.Parallel()
	needPython(t)
	conv := converterBin(t)
	dir := uiLeaf(t, map[string]string{"src/a.css": ".a {\n  color: red;\n}\n"})
	put(t, dir, map[string]string{"design/tokens.css": "changed\n"})
	result := filepath.Join(t.TempDir(), "r.json")
	code, out := tokens(t, dir, "YGG_CHECK_RESULT="+result, "PATH="+conv+":"+os.Getenv("PATH"))
	if code == 0 {
		t.Fatalf("passed\n%s", out)
	}
	b, err := os.ReadFile(result)
	if err != nil {
		t.Fatalf("no result: %v\n%s", err, out)
	}
	r, err := schema.Decode[schema.CheckResult](schema.ContractCheck, b)
	if err != nil {
		t.Fatalf("%v\n%s", err, b)
	}
	got := map[string]string{}
	for _, f := range r.Failures {
		got[f.Location] = f.Message
	}
	if !strings.Contains(got["src/a.css:2:1"], "token-use/colour") || !strings.Contains(got["design/tokens.css:1:1"], "design-copy") {
		t.Errorf("failures %v\n%s", got, b)
	}
}
