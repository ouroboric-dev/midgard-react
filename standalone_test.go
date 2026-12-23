package midgard

import (
	"bytes"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

const standaloneTemplate = "web-standalone"

// The two web templates are two whole copies, because a pack names one folder for each. These are the only files
// that may differ between them; every other file of both has the same bytes, so a fix cannot be made in one only.
var (
	ownInBoth = []string{
		"AGENTS.md", "e2e/smoke.spec.ts", "release.sh", "run.sh", "serve.mjs", "src/main.tsx", "src/router.tsx",
		"src/screens/home/hook.ts", "src/screens/home/screen.ts", "src/screens/home/view.test.tsx",
		"src/screens/home/view.tsx", "vite.config.ts",
	}
	onlyWeb        = []string{"contracts/api.openapi.yaml", "src/api/schema.d.ts", "src/lib/api.ts", "src/screens/home/hook.test.tsx"}
	onlyStandalone = []string{"src/routes/not-found.tsx", "src/routes/pages.ts"}
)

func templateFiles(t *testing.T, name string) map[string]string {
	t.Helper()
	root := filepath.Join("templates", name)
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "node_modules" || d.Name() == "dist" {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		if rel == filepath.Join("src", "theme.css") || strings.HasSuffix(rel, ".tsbuildinfo") {
			return nil
		}
		b, err := os.ReadFile(p)
		out[filepath.ToSlash(rel)] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestTheStandaloneTemplateSharesItsFilesWithTheWebTemplate(t *testing.T) {
	t.Parallel()
	web, alone := templateFiles(t, "web"), templateFiles(t, standaloneTemplate)
	for name, body := range web {
		other, ok := alone[name]
		switch {
		case !ok && !slices.Contains(onlyWeb, name):
			t.Errorf("%s is in templates/web and not in templates/%s", name, standaloneTemplate)
		case ok && other != body && !slices.Contains(ownInBoth, name):
			t.Errorf("%s differs between the two templates", name)
		}
	}
	for name := range alone {
		if _, ok := web[name]; !ok && !slices.Contains(onlyStandalone, name) {
			t.Errorf("%s is in templates/%s and not in templates/web", name, standaloneTemplate)
		}
	}
	for _, name := range onlyWeb {
		if _, ok := alone[name]; ok {
			t.Errorf("templates/%s holds %s, which belongs to an app with an API leaf", standaloneTemplate, name)
		}
	}
}

// builtStandalone copies the standalone template, puts files over it, installs and builds it. It returns the folder
// and the build's error and output.
func builtStandalone(t *testing.T, over map[string]string) (string, error, string) {
	t.Helper()
	if _, err := exec.LookPath("npm"); err != nil {
		if os.Getenv("YGG_REQUIRE_TEMPLATES") != "" {
			t.Fatal("npm is not installed")
		}
		t.Skip("npm is not installed (set YGG_REQUIRE_TEMPLATES to fail instead)")
	}
	dir := copyTemplate(t, standaloneTemplate)
	put(t, dir, over)
	var out bytes.Buffer
	for _, args := range [][]string{{"ci", "--ignore-scripts", "--no-audit", "--no-fund"}, {"run", "build"}} {
		cmd := exec.Command("npm", args...)
		cmd.Dir, cmd.Stdout, cmd.Stderr = dir, &out, &out
		if err := cmd.Run(); err != nil {
			if args[0] == "ci" {
				if os.Getenv("YGG_REQUIRE_TEMPLATES") != "" {
					t.Fatalf("npm ci: %v\n%s", err, out.String())
				}
				t.Skipf("the template's packages can't be installed: %v", err)
			}
			return dir, err, out.String()
		}
	}
	return dir, nil, out.String()
}

func built(t *testing.T, dir, file string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "dist", file))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestTheStandaloneBuildWritesAPageForEachAddress(t *testing.T) {
	t.Parallel()
	about := `export function About() {
  return (
    <main className="ds-page">
      <h1>About us</h1>
      <p>We photograph the coast.</p>
    </main>
  );
}
`
	template := templateFiles(t, standaloneTemplate)
	dir, err, out := builtStandalone(t, map[string]string{
		"src/routes/about.tsx": about,
		"src/router.tsx": strings.NewReplacer(
			`import { Home } from "@/routes";`, "import { Home } from \"@/routes\";\nimport { About } from \"@/routes/about\";",
			`const routeTree = root.addChildren([index, styleguide]);`, `const about = createRoute({ getParentRoute: () => root, path: "/about", component: About });
const routeTree = root.addChildren([index, about, styleguide]);`,
		).Replace(template["src/router.tsx"]),
		"src/routes/pages.ts": `export const pages = [
  { path: "/", title: "Gallery" },
  { path: "/about", title: "About <us> & you", description: "Say \"hello\"", lang: "pt" },
  { path: "/styleguide", title: "Styleguide" },
] as const;
`,
	})
	if err != nil {
		t.Fatalf("npm run build: %v\n%s", err, out)
	}
	for file, want := range map[string][]string{
		"index.html":       {"<title>Gallery</title>", "<h1>Gallery</h1>", "What this site is about, in one sentence.", `<html lang="en">`},
		"about/index.html": {"<title>About &#60;us&#62; &#38; you</title>", `content="Say &#34;hello&#34;"`, "<h1>About us</h1>", "We photograph the coast.", `<html lang="pt">`, `<script type="module"`},
		"404.html":         {"<h1>Page not found</h1>", "<title>Page not found</title>"},
	} {
		page := built(t, dir, file)
		for _, w := range want {
			if !strings.Contains(page, w) {
				t.Errorf("dist/%s lacks %q:\n%s", file, w, page)
			}
		}
	}
}

func TestTheStandaloneBuildFailsWhenTheListAndTheRoutesDiffer(t *testing.T) {
	t.Parallel()
	template := templateFiles(t, standaloneTemplate)
	pages := func(paths ...string) string {
		var b strings.Builder
		b.WriteString("export const pages = [\n")
		for _, p := range paths {
			b.WriteString("  { path: " + strconv.Quote(p) + ", title: \"T\" },\n")
		}
		return b.String() + "] as const;\n"
	}
	parameter := strings.Replace(template["src/router.tsx"], `path: "/styleguide"`, `path: "/story/$id"`, 1)
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"a route the list lacks":    {map[string]string{"src/routes/pages.ts": pages("/")}, "lacks the route /styleguide"},
		"an address with no route":  {map[string]string{"src/routes/pages.ts": pages("/", "/styleguide", "/gone")}, "names /gone, which no route serves"},
		"an address twice":          {map[string]string{"src/routes/pages.ts": pages("/", "/", "/styleguide")}, "twice"},
		"an address with parameter": {map[string]string{"src/router.tsx": parameter}, "takes no parameter"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err, out := builtStandalone(t, c.files)
			if err == nil || !strings.Contains(out, c.want) {
				t.Errorf("the build: %v, want a failure that says %q:\n%s", err, c.want, out)
			}
		})
	}
}

// standaloneServe is the standalone template's server over a small built bundle.
func standaloneServe(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := copyTemplate(t, standaloneTemplate)
	put(t, dir, map[string]string{
		"dist/index.html":       "HOME",
		"dist/about/index.html": "ABOUT",
		"dist/404.html":         "GONE",
		"dist/assets/app.js":    "console.log(1)",
	})
	put(t, dir, files)
	return dir
}

func get(t *testing.T, port int, path string) (int, string) {
	t.Helper()
	resp, body := fetch(t, mustGet(t, "http://127.0.0.1:"+strconv.Itoa(port)+path))
	return resp.StatusCode, body
}

func TestTheStandaloneServerAnswersAnAddressWithItsPage(t *testing.T) {
	t.Parallel()
	port := startServe(t, standaloneServe(t, nil))
	for path, want := range map[string]struct {
		status int
		body   string
	}{
		"/":               {200, "HOME"},
		"/about":          {200, "ABOUT"},
		"/about/":         {200, "ABOUT"},
		"/about?x=1":      {200, "ABOUT"},
		"/assets/app.js":  {200, "console.log(1)"},
		"/nothing":        {404, "GONE"},
		"/api/stories":    {404, "GONE"}, // no outside API: nothing is forwarded
		"/%2e%2e/secrets": {404, "GONE"},
	} {
		if status, body := get(t, port, path); status != want.status || body != want.body {
			t.Errorf("GET %s = %d %q, want %d %q", path, status, body, want.status, want.body)
		}
	}
}

func TestTheStandaloneServerForwardsAPIReadsToTheOutsideService(t *testing.T) {
	t.Parallel()
	var api, other seen
	apiSrv := httptest.NewServer(api.handler("from-the-file"))
	defer apiSrv.Close()
	otherSrv := httptest.NewServer(other.handler("from-API_URL"))
	defer otherSrv.Close()

	dir := standaloneServe(t, map[string]string{"outside-api.url": apiSrv.URL + "\n"})
	port := startServe(t, dir)
	req := mustGet(t, "http://127.0.0.1:"+strconv.Itoa(port)+"/api/stories?lang=pt")
	req.Header.Set("Cookie", "session=1")
	req.Header.Set("Authorization", "Bearer x")
	if resp, body := fetch(t, req); resp.StatusCode != 200 || body != "from-the-file" {
		t.Fatalf("GET /api/stories = %d %q", resp.StatusCode, body)
	}
	got := api.get()
	if got.uri != "/api/stories?lang=pt" || got.header.Get("Cookie") != "" || got.header.Get("Authorization") != "" {
		t.Errorf("the service saw %s with headers %v; want the path unchanged, no cookie and no authorization", got.uri, got.header)
	}
	post, err := http.NewRequest(http.MethodPost, "http://127.0.0.1:"+strconv.Itoa(port)+"/api/stories", strings.NewReader("x"))
	if err != nil {
		t.Fatal(err)
	}
	if resp, _ := fetch(t, post); resp.StatusCode != 405 {
		t.Errorf("POST /api/stories = %d, want 405: the outside API is read only", resp.StatusCode)
	}

	// API_URL takes the file's place; empty, it forwards nothing, which is how a check keeps off the real service.
	port = startServe(t, dir, "API_URL="+otherSrv.URL)
	if _, body := get(t, port, "/api/stories"); body != "from-API_URL" {
		t.Errorf("with API_URL: %q", body)
	}
	port = startServe(t, dir, "API_URL=")
	if status, _ := get(t, port, "/api/stories"); status != 404 {
		t.Errorf("with an empty API_URL: %d, want 404", status)
	}
}

func TestTheStandaloneServerDoesNotFollowARedirectToAnotherHost(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		to := "http://elsewhere.invalid/x"
		if r.URL.Path == "/api/near" {
			to = "/api/there"
		}
		http.Redirect(w, r, to, http.StatusFound)
	}))
	defer srv.Close()
	port := startServe(t, standaloneServe(t, map[string]string{"outside-api.url": srv.URL}))
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for path, want := range map[string]int{"/api/far": 502, "/api/near": 302} {
		resp, err := client.Get("http://127.0.0.1:" + strconv.Itoa(port) + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != want || (want == 502 && resp.Header.Get("Location") != "") {
			t.Errorf("GET %s = %d Location %q, want %d", path, resp.StatusCode, resp.Header.Get("Location"), want)
		}
	}
}

func TestTheStandaloneServerStartsOnOneOriginOnly(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	for _, value := range []string{
		"ftp://example.org", "https://user:pw@example.org", "https://example.org/api", "https://example.org?x=1",
		"https://example.org#x", "example.org", "https://a.example\nhttps://b.example", "",
	} {
		for where, env := range map[string][]string{"the file": nil, "API_URL": {"API_URL=" + value}} {
			if where == "API_URL" && value == "" {
				continue
			}
			files := map[string]string{}
			if where == "the file" {
				files["outside-api.url"] = value
			}
			cmd := exec.Command("timeout", "5", "node", "serve.mjs")
			cmd.Dir = standaloneServe(t, files)
			cmd.Env = append(os.Environ(), append([]string{"PORT=" + strconv.Itoa(freePort(t))}, env...)...)
			out, err := cmd.CombinedOutput()
			exit, _ := err.(*exec.ExitError)
			if exit == nil || exit.ExitCode() != 1 {
				t.Errorf("%s = %q: serve.mjs ended with %v, want exit 1:\n%s", where, value, err, out)
			}
		}
	}
}

func TestTheStandaloneReleaseHoldsThePagesAndTheOutsideAPI(t *testing.T) {
	t.Parallel()
	dir, err, out := builtStandalone(t, map[string]string{"outside-api.url": "https://stories.example.org\n"})
	if err != nil {
		t.Fatalf("npm run build: %v\n%s", err, out)
	}
	release := filepath.Join(t.TempDir(), "release")
	cmd := exec.Command(filepath.Join(dir, "release.sh"))
	cmd.Env = append(os.Environ(), "OUT="+release)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("release.sh: %v\n%s", err, b)
	}
	for _, name := range []string{"run.sh", "serve.mjs", "outside-api.url", "dist/index.html", "dist/styleguide/index.html", "dist/404.html"} {
		if st, err := os.Lstat(filepath.Join(release, name)); err != nil || !st.Mode().IsRegular() {
			t.Errorf("the release lacks %s: %v", name, err)
		}
	}
}

// The agents of a standalone leaf work by its AGENTS.md: it says where content lives, how a page is added so that
// the build writes it, and where the outside API's address is (web-spec and the plan take the path from there).
func TestTheStandaloneRulesSayHowPagesAndTheOutsideAPIWork(t *testing.T) {
	t.Parallel()
	rules := templateFiles(t, standaloneTemplate)["AGENTS.md"]
	for _, want := range []string{"src/routes/pages.ts", "outside-api.url", "API_URL", "contracts/api.openapi.yaml", "serve.mjs", "src/screens/", "/api/"} {
		if !strings.Contains(rules, want) {
			t.Errorf("AGENTS.md does not mention %s", want)
		}
	}
	for _, not := range []string{"S3_BUCKET", "ygg-store", "presigned", "healthz"} {
		if strings.Contains(rules, not) {
			t.Errorf("AGENTS.md mentions %s, which a standalone app has not", not)
		}
	}
}

// The leaf run contract and the release, as for the web template: run.sh serves the leaf on PORT, and the release
// starts with Node alone, no npm and no node_modules.
func TestTheStandaloneRunScriptAndReleaseStart(t *testing.T) {
	t.Parallel()
	dir, err, out := builtStandalone(t, nil)
	if err != nil {
		t.Fatalf("npm run build: %v\n%s", err, out)
	}
	release := filepath.Join(t.TempDir(), "release")
	cmd := exec.Command(filepath.Join(dir, "release.sh"))
	cmd.Env = append(os.Environ(), "OUT="+release)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("release.sh: %v\n%s", err, b)
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	nodeOnly := t.TempDir()
	if err := os.Symlink(node, filepath.Join(nodeOnly, "node")); err != nil {
		t.Fatal(err)
	}
	for name, at := range map[string]struct {
		dir string
		env []string
	}{"run.sh": {dir, nil}, "the release's run.sh": {release, []string{"PATH=" + nodeOnly}}} {
		port := strconv.Itoa(freePort(t))
		cmd, out, exited := startRunScript(t, at.dir, append(at.env, "PORT="+port)...)
		ok := false
		for deadline := time.Now().Add(60 * time.Second); !ok && time.Now().Before(deadline); time.Sleep(250 * time.Millisecond) {
			resp, err := http.Get("http://127.0.0.1:" + port + "/styleguide")
			if err != nil {
				continue
			}
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			ok = resp.StatusCode == 200 && strings.Contains(string(body), "<h1")
		}
		stopGroup(cmd, exited)
		if !ok {
			t.Errorf("%s did not serve the page of /styleguide\n%s", name, out)
		}
	}
}
