package midgard

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/ouroboric-dev/gungnir/schema"
)

// The names serve.mjs reads from the environment, as process.env.NAME.
func serveEnvNames(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("templates", "web", "serve.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, m := range regexp.MustCompile(`process\.env\.([A-Z][A-Z0-9_]*)`).FindAllStringSubmatch(string(b), -1) {
		seen[m[1]] = true
	}
	var names []string
	for n := range seen {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// Names serve.mjs reads that are no settings of the pack: DIST is the folder of the built bundle, which run.sh and
// the image lay out themselves, and a product never sets it.
var readButNotSettings = []string{"DIST"}

func TestThePackListsTheRuntimeSettingsOfTheLeaf(t *testing.T) {
	t.Parallel()
	p, err := schema.LoadPack(".")
	if err != nil {
		t.Fatal(err)
	}
	type want struct {
		form                     schema.SettingForm
		value, need, consumes, f string
	}
	wants := map[string]want{
		"PORT":        {schema.SettingValue, "3000", "", "", ""},
		"HOST":        {schema.SettingValue, "0.0.0.0", "", "", ""},
		"API_URL":     {schema.SettingConsumes, "", "", "api", "http://{host}:{port}"},
		"S3_ENDPOINT": {schema.SettingNeed, "", "s3", "", "http://{host}:{port}"},
		"S3_BUCKET":   {schema.SettingValue, "ygg-store", "", "", ""},
	}
	if len(p.Settings) != len(wants) {
		t.Errorf("%d settings, want %d", len(p.Settings), len(wants))
	}
	for name, w := range wants {
		s, ok := p.Settings[name]
		if !ok {
			t.Errorf("settings lacks %s", name)
			continue
		}
		if s.Form() != w.form || s.Value != w.value || s.Need != w.need || s.Consumes != w.consumes || s.Format != w.f {
			t.Errorf("settings.%s = %+v, want %+v", name, s, w)
		}
	}
	if !slices.Equal(p.Needs, []string{"s3"}) {
		t.Errorf("needs = %v, want [s3] (S3_ENDPOINT needs it)", p.Needs)
	}
}

func TestEverySettingIsReadByServeAndEveryNameServeReadsIsASetting(t *testing.T) {
	t.Parallel()
	p, err := schema.LoadPack(".")
	if err != nil {
		t.Fatal(err)
	}
	read := serveEnvNames(t)
	for name := range p.Settings {
		if !slices.Contains(read, name) {
			t.Errorf("setting %s is not read by templates/web/serve.mjs", name)
		}
	}
	for _, name := range read {
		if _, ok := p.Settings[name]; !ok && !slices.Contains(readButNotSettings, name) {
			t.Errorf("serve.mjs reads %s, which is neither a setting nor in readButNotSettings", name)
		}
	}
}

// ciStep returns the run line of the step called name in the template's ci.yml (a one-line run).
func ciStep(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("templates", "web", ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^      - name: ` + regexp.QuoteMeta(name) + `\n(?:        [^\n]*\n)*?        run: ([^\n>|][^\n]*)\n`).FindStringSubmatch(string(b))
	if m == nil {
		t.Fatalf("ci.yml has no step %q with a one-line run", name)
	}
	return strings.TrimSpace(m[1])
}

// leaf.make is the commands of the ci.yml steps that run in the plain Node image. The build step stays with CI and
// the checks image.
func TestLeafMakeEqualsTheCIRunLines(t *testing.T) {
	t.Parallel()
	p, err := schema.LoadPack(".")
	if err != nil {
		t.Fatal(err)
	}
	if p.Leaf == nil || p.Leaf.Make == nil {
		t.Fatal("the leaf recipe has no make")
	}
	lint := strings.Join([]string{ciStep(t, "install"), ciStep(t, "boundaries"), ciStep(t, "lint"), ciStep(t, "typecheck")}, " && ")
	if p.Leaf.Make.Lint != lint {
		t.Errorf("leaf.make.lint = %q, want the install, boundaries, lint and typecheck steps of ci.yml: %q", p.Leaf.Make.Lint, lint)
	}
	test := ciStep(t, "install") + " && " + ciStep(t, "test")
	if p.Leaf.Make.Test != test {
		t.Errorf("leaf.make.test = %q, want the install and test steps of ci.yml: %q", p.Leaf.Make.Test, test)
	}
}

func readWebFile(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("templates", "web", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestTheProductContainerfileIsTwoStagesPinnedByDigest(t *testing.T) {
	t.Parallel()
	text := readWebFile(t, "Containerfile")
	froms := fromLine.FindAllStringSubmatch(text, -1)
	if len(froms) != 2 {
		t.Fatalf("%d FROM lines, want two stages", len(froms))
	}
	for _, f := range froms {
		if !digestRef.MatchString(f[1]) {
			t.Errorf("FROM %s is not pinned by digest", f[1])
		}
	}
	dc := readWebFile(t, filepath.Join(".devcontainer", "devcontainer.json"))
	img := regexp.MustCompile(`"image":\s*"([^"]+)"`).FindStringSubmatch(dc)
	if img == nil || froms[0][1] != img[1] {
		t.Errorf("the first stage is %s, want the dev container's image %v", froms[0][1], img)
	}
	if froms[1][1] != froms[0][1] {
		t.Errorf("the second stage is %s, want the same Node image as the first, %s", froms[1][1], froms[0][1])
	}
	if froms[0][2] != "build" {
		t.Errorf("the first stage is named %q, want build", froms[0][2])
	}
	for _, want := range []string{
		"COPY . ./\nRUN OUT=/out ./release.sh",
		"WORKDIR /app",
		"COPY --from=build /out/ ./",
		"USER node",
		"ENV HOST=0.0.0.0 PORT=3000",
		"EXPOSE 3000",
		`CMD ["./run.sh"]`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the Containerfile lacks %q", want)
		}
	}
}

func TestTheDockerignoreKeepsTheContextSmall(t *testing.T) {
	t.Parallel()
	lines := strings.Fields(readWebFile(t, ".dockerignore"))
	for _, want := range []string{".git", "node_modules", "dist", "test-results", "playwright-report", "coverage", ".env"} {
		if !slices.Contains(lines, want) {
			t.Errorf(".dockerignore lacks %s", want)
		}
	}
	// The build needs these; ignoring them would break the image.
	for _, need := range []string{"package.json", "package-lock.json", "release.sh", "run.sh", "serve.mjs", "src", "index.html"} {
		if slices.Contains(lines, need) || slices.Contains(lines, need+"/") {
			t.Errorf(".dockerignore leaves out %s, which the build needs", need)
		}
	}
}

// init copies the template folder whole, so the Containerfile and .dockerignore reach a new leaf with it; they are
// not in first_commit, which names only the files the product's first commit adds beyond the template.
func TestTheTemplateFolderCarriesTheProductFilesAndFirstCommitDoesNotRepeatThem(t *testing.T) {
	t.Parallel()
	p, err := schema.LoadPack(".")
	if err != nil {
		t.Fatal(err)
	}
	dir := copyTemplate(t, "web")
	for _, name := range []string{"Containerfile", ".dockerignore"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("the copied template lacks %s: %v", name, err)
		}
		if slices.Contains(p.Leaf.FirstCommit, name) {
			t.Errorf("first_commit names %s, which the template copy already carries", name)
		}
	}
}
