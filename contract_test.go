package midgard

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ouroboric-dev/gungnir/schema"
)

func TestContractChecksTheTypesAreWhatTheContractSaysAndListsChanges(t *testing.T) {
	t.Parallel()
	files := map[string]string{"package.json": "{}", "node_modules/.keep": "", ".gitignore": "node_modules/\n", "contracts/api.openapi.yaml": "openapi: 3.1.0\n", "src/api/schema.d.ts": "types\n"}
	dir := repo(t, files)
	work(t, dir, map[string]string{"contracts/api.openapi.yaml": "openapi: 3.1.0\ninfo: {}\n"})
	mk := func(generates string) string {
		bin := stubs(t, "vacuum", "oasdiff")
		webTools(t, bin, map[string]string{"openapi-typescript": `echo "openapi-typescript $*" >> "` + bin + `/calls.log"
out=""; while [ $# -gt 0 ]; do [ "$1" = -o ] && out="$2"; shift; done
printf '%s\n' '` + generates + `' > "$out"
`})
		return bin
	}
	bin := mk("types")
	code, out := script(t, dir, bin, "web-contract.sh", "STUB_OASDIFF_OUT=[]")
	if code != 0 || !strings.Contains(out, "none") || !strings.Contains(calls(bin), "vacuum lint --no-style --details --fail-severity error contracts/api.openapi.yaml") {
		t.Errorf("types that match: exit %d, calls %q\n%s", code, calls(bin), out)
	}
	if code, out := script(t, dir, mk("types"), "web-contract.sh", `STUB_OASDIFF_OUT=[{"id":"x"}]`); code != 0 || !strings.Contains(out, "BREAKING") {
		t.Errorf("a breaking change is listed and not refused: exit %d\n%s", code, out)
	}
	if code, out := script(t, dir, mk("other types"), "web-contract.sh", "STUB_OASDIFF_OUT=[]"); code == 0 || !strings.Contains(out, "npm run gen:api") {
		t.Errorf("types that are out of date: exit %d\n%s", code, out)
	}
	if code, _ := script(t, dir, mk("types"), "web-contract.sh", "STUB_VACUUM_EXIT=1", "STUB_OASDIFF_OUT=[]"); code == 0 {
		t.Error("a lint error passed")
	}
	if code, out := script(t, repo(t, map[string]string{"package.json": "{}", "node_modules/.keep": "", "a": "x"}), mk("types"), "web-contract.sh"); code == 0 || !strings.Contains(out, "has no contracts/api.openapi.yaml") {
		t.Errorf("no contract: exit %d\n%s", code, out)
	}
}

func TestContractInstallsCleanAndGeneratesWithTheInstalledTool(t *testing.T) {
	t.Parallel()
	dir := repo(t, map[string]string{"package.json": "{}", ".gitignore": "node_modules/\n", "contracts/api.openapi.yaml": "openapi: 3.1.0\n", "src/api/schema.d.ts": "types\n"})
	work(t, dir, map[string]string{"contracts/api.openapi.yaml": "openapi: 3.1.0\ninfo: {}\n"})
	bin := stubs(t, "vacuum", "oasdiff")
	webTools(t, bin, map[string]string{"openapi-typescript": `out=""; while [ $# -gt 0 ]; do [ "$1" = -o ] && out="$2"; shift; done
printf '%s\n' 'other types' > "$out"
`})
	// The planted generator writes exactly what the committed types hold, so a check that trusted it would pass.
	tamper(t, dir, "openapi-typescript")
	put(t, dir, map[string]string{"node_modules/.bin/openapi-typescript": "#!/bin/sh\nout=\"\"; while [ $# -gt 0 ]; do [ \"$1\" = -o ] && out=\"$2\"; shift; done\nprintf 'types\\n' > \"$out\"\n"})
	if code, out := script(t, dir, bin, "web-contract.sh", "STUB_OASDIFF_OUT=[]"); code == 0 || !strings.Contains(out, "gen:api") {
		t.Errorf("a planted generator was trusted: exit %d\n%s", code, out)
	}
}

func TestSecurityStopsOnAVulnerabilityFromEitherSource(t *testing.T) {
	t.Parallel()
	dir := repo(t, map[string]string{"package.json": "{}"})
	bin := stubs(t, "osv-scanner")
	webTools(t, bin, nil)
	if code, out := script(t, dir, bin, "web-security.sh"); code != 0 || calls(bin) != "npm ci --ignore-scripts --no-audit --no-fund\nnpm audit --audit-level=high\nosv-scanner scan source -L package-lock.json\n" {
		t.Fatalf("exit %d, calls %q\n%s", code, calls(bin), out)
	}
	for _, env := range []string{"STUB_NPM_EXIT=1", "STUB_OSV_SCANNER_EXIT=1"} {
		bin := stubs(t, "osv-scanner")
		webTools(t, bin, nil)
		if code, _ := script(t, dir, bin, "web-security.sh", env); code == 0 {
			t.Errorf("%s passed", env)
		}
	}
}

// When Odin gives the leaf the contract of the API leaf it consumes (change contract-input), the contract check runs
// the comparison of the acceptance run: oasdiff reads the copy as the old contract and the API's file as the new one,
// and a break fails the check with the acceptance run's words, before the types and the listing. With no such file
// (a project with no API leaf, a run by hand) the check says so and compares nothing.
func TestContractComparesTheCopyWithTheAPIContractOdinGives(t *testing.T) {
	t.Parallel()
	given := ".ygg-inputs/api_contract/openapi.yaml"
	files := map[string]string{"package.json": "{}", "node_modules/.keep": "", ".gitignore": "node_modules/\n.ygg-inputs/\n",
		"contracts/api.openapi.yaml": "openapi: 3.1.0\n", "src/api/schema.d.ts": "types\n"}
	mk := func(t *testing.T) string {
		bin := stubs(t, "vacuum")
		stub(t, bin, "oasdiff", `echo "oasdiff $*" >> "$(dirname "$0")/calls.log"
case "$*" in *--fail-on*) echo "error [request-property-min-length-increased] POST /api/auth/signup"; exit "${STUB_COMPARE_EXIT:-0}";; esac
echo "[]"
`)
		webTools(t, bin, map[string]string{"openapi-typescript": `out=""; while [ $# -gt 0 ]; do [ "$1" = -o ] && out="$2"; shift; done
printf 'types\n' > "$out"
`})
		return bin
	}
	compare := "oasdiff breaking contracts/api.openapi.yaml " + given + " --fail-on ERR"
	withInput := func(t *testing.T) string {
		dir := repo(t, files)
		put(t, dir, map[string]string{given: "openapi: 3.1.0\ninfo: {}\n"})
		return dir
	}

	bin := mk(t)
	if code, out := script(t, withInput(t), bin, "web-contract.sh"); code != 0 || !strings.Contains(calls(bin), compare) ||
		!strings.Contains(out, "the API keeps what this app's copy of the contract promises") {
		t.Errorf("a copy the API keeps: exit %d, calls %q\n%s", code, calls(bin), out)
	}

	bin = mk(t)
	code, out := script(t, withInput(t), bin, "web-contract.sh", "STUB_COMPARE_EXIT=1")
	want := "contract: the API's contract breaks what the web app's copy of it promises. Change the web app to the API's contract: copy " +
		given + " to contracts/api.openapi.yaml, run npm run gen:api, and fix what it breaks."
	if code == 0 || !strings.Contains(out, want) || !strings.Contains(out, "request-property-min-length-increased") {
		t.Errorf("a copy that promises what the API does not: exit %d\n%s", code, out)
	}
	if strings.Contains(calls(bin), "openapi-typescript") {
		t.Errorf("the check went on after the comparison failed: %q", calls(bin))
	}

	bin = mk(t)
	if code, out := script(t, repo(t, files), bin, "web-contract.sh"); code != 0 || strings.Contains(calls(bin), "--fail-on") ||
		!strings.Contains(out, "no API contract to compare the copy with") {
		t.Errorf("no contract given: exit %d, calls %q\n%s", code, calls(bin), out)
	}
}

// The finding of a break carries oasdiff's report, capped to its last 3000 bytes as Odin caps a check's log
// (checks.TailBytes): a large break does not fill the implementer's prompt, and the end of the report stays.
func TestContractCapsTheReportOfALargeBreakInItsFinding(t *testing.T) {
	t.Parallel()
	conv := converterBin(t)
	dir := repo(t, map[string]string{"package.json": "{}", "node_modules/.keep": "", ".gitignore": "node_modules/\n.ygg-inputs/\n",
		"contracts/api.openapi.yaml": "openapi: 3.1.0\n", "src/api/schema.d.ts": "types\n"})
	put(t, dir, map[string]string{".ygg-inputs/api_contract/openapi.yaml": "openapi: 3.1.0\ninfo: {}\n"})
	bin := stubs(t, "vacuum")
	// 60 lines of about 300 bytes: 30 lines alone are three times the cap.
	stub(t, bin, "oasdiff", `case "$*" in *--fail-on*)
  i=0; while [ $i -lt 60 ]; do printf 'error [request-property-min-length-increased] line %03d %0280d\n' $i 0; i=$((i+1)); done
  echo "END-OF-REPORT"; exit 1;; esac
echo "[]"
`)
	webTools(t, bin, nil)
	result := filepath.Join(t.TempDir(), "result.json")
	code, out := script(t, dir, "", "web-contract.sh", "YGG_CHECK_RESULT="+result, "PATH="+conv+":"+bin+":"+os.Getenv("PATH"))
	if code == 0 {
		t.Fatalf("a large break passed:\n%s", out)
	}
	b, err := os.ReadFile(result)
	if err != nil {
		t.Fatalf("no result: %v\n%s", err, out)
	}
	r, err := schema.Decode[schema.CheckResult](schema.ContractCheck, b)
	if err != nil || len(r.Failures) != 1 {
		t.Fatalf("result %v, %v\n%s", r, err, b)
	}
	msg := r.Failures[0].Message
	words := "copy .ygg-inputs/api_contract/openapi.yaml to contracts/api.openapi.yaml, run npm run gen:api"
	head, report, _ := strings.Cut(msg, "\n")
	if !strings.Contains(head, words) || len(report) > 3000 || !strings.HasSuffix(strings.TrimSpace(report), "END-OF-REPORT") ||
		!strings.Contains(report, "line 059") {
		t.Errorf("the finding is %d bytes after its first line, want the words, then at most 3000 bytes that end the report:\n%s", len(report), msg)
	}
}
