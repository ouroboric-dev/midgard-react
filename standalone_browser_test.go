package midgard

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/ouroboric-dev/gungnir/schema"
)

// The standalone rungs with their real tools and a real browser, on the template as a product starts.

// standaloneLeaf is the standalone template as a product's first leaf, with a design input and its packages.
func standaloneLeaf(t *testing.T) string {
	t.Helper()
	dir := copyTemplate(t, standaloneTemplate)
	needPackages(t, dir)
	if out, err := inDir(t, dir, "./init.sh"); err != nil {
		t.Fatalf("init.sh: %v\n%s", err, out)
	}
	git(t, dir, "init", "-q", "-b", "main")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "template")
	addDesign(t, dir, designInputs[0])
	git(t, dir, "add", "-f", "--", "design")
	git(t, dir, "commit", "-q", "-m", "design input")
	return dir
}

// browserRung runs a standalone rung of an image laid out as the Containerfile lays it out, with a typed result.
func browserRung(t *testing.T, image, dir, rung string) (int, string, schema.CheckResult) {
	t.Helper()
	needPython(t)
	conv := converterBin(t)
	bin := t.TempDir()
	stub(t, bin, "prism", serve("--port"))
	result := filepath.Join(t.TempDir(), "result.json")
	wrapper := filepath.Join(t.TempDir(), rung)
	if err := os.WriteFile(wrapper, []byte("exec bash "+filepath.Join(filepath.Dir(image), rung)+" standalone\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	code, out := runScript(t, wrapper, dir, bin, "YGG_MOCK_PORT="+strconv.Itoa(freePort(t)), "YGG_APP_PORT="+strconv.Itoa(freePort(t)),
		"YGG_CHECK_RESULT="+result, "PATH="+conv+":"+bin+":"+os.Getenv("PATH"))
	if strings.Contains(out, "no browser") && os.Getenv("YGG_REQUIRE_BROWSER") == "" {
		t.Skipf("no browser for the check's Playwright (set YGG_REQUIRE_BROWSER to fail instead):\n%.1500s", out)
	}
	b, err := os.ReadFile(result)
	if err != nil {
		t.Fatalf("the check wrote no result: %v\n%s", err, out)
	}
	var r schema.CheckResult
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatalf("the result: %v\n%s", err, b)
	}
	return code, out, r
}

func TestTheStandaloneTemplatePassesItsBrowserRungs(t *testing.T) {
	t.Parallel()
	image := a11yImage(t)
	dir := standaloneLeaf(t)
	for _, rung := range []string{"web-static.sh", "web-contract.sh", "web-a11y.sh", "web-pages.sh", "web-fidelity.sh"} {
		code, out, r := browserRung(t, image, dir, rung)
		if code != 0 || !r.Passed {
			t.Errorf("%s: exit %d\n%s\n%s", rung, code, messages(r), out)
		}
		if rung == "web-pages.sh" {
			for _, page := range []string{"/", "/styleguide", "/404.html"} {
				if !strings.Contains(out, "pages: checked "+page+"\n") {
					t.Errorf("the pages rung did not say it checked %s:\n%s", page, out)
				}
			}
		}
	}
}

// A page whose words only a script draws, or that has no heading, fails the pages rung and is named.
func TestThePagesRungFailsAPageThatDoesNotReadWithoutScripts(t *testing.T) {
	t.Parallel()
	image := a11yImage(t)
	dir := standaloneLeaf(t)
	put(t, dir, map[string]string{"src/screens/home/view.tsx": `import { useEffect, useState } from "react";

export function HomeView() {
  const [drawn, setDrawn] = useState(false);
  useEffect(() => setDrawn(true), []);
  return <main>{drawn && <h1>Gallery</h1>}{drawn && <p>Words.</p>}</main>;
}
`})
	code, out, r := browserRung(t, image, dir, "web-pages.sh")
	if code == 0 || r.Passed {
		t.Fatalf("a page with nothing in its HTML passed: exit %d\n%s", code, out)
	}
	got := messages(r)
	for _, want := range []string{"/: pages/heading", "/: pages/text"} {
		if !strings.Contains(got, want) {
			t.Errorf("the findings lack %q:\n%s\n%s", want, got, out)
		}
	}
	if strings.Contains(got, "/styleguide: pages/") {
		t.Errorf("a page that reads was named:\n%s", got)
	}
}

// A standalone build has a file for each address, so fidelity answers /styleguide with that page, as the product's
// server does, and not with the home page's. A leaf with an API leaf has one page: a file that its task puts at
// dist/styleguide/index.html (from public/) is not compared in place of the app.
func TestFidelityAnswersAnAddressWithItsOwnPageInTheStandaloneShapeOnly(t *testing.T) {
	t.Parallel()
	image := a11yImage(t)
	dir := standaloneLeaf(t)
	put(t, dir, map[string]string{
		"dist/index.html":            "<!doctype html><html><body><p>home</p></body></html>",
		"dist/styleguide/index.html": `<!doctype html><html><body><div data-component="button" data-state="default">x</div></body></html>`,
	})
	for shape, args := range map[string][]string{"standalone": {"none", "standalone"}, "with an API leaf": {"none"}} {
		findings := filepath.Join(t.TempDir(), "findings")
		out, _ := inDir(t, dir, "node", append([]string{filepath.Join(filepath.Dir(image), "lib", "fidelity.mjs"), dir, findings}, args...)...)
		if strings.Contains(out, "no browser") && os.Getenv("YGG_REQUIRE_BROWSER") == "" {
			t.Skipf("no browser (set YGG_REQUIRE_BROWSER to fail instead):\n%.1500s", out)
		}
		if got := !strings.Contains(out, "expected specimens marked"); got != (shape == "standalone") {
			t.Errorf("%s: fidelity read the folder's page: %v\n%.800s", shape, got, out)
		}
	}
}
