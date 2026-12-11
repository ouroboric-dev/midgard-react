package midgard

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ouroboric-dev/gungnir/schema"
)

// A binding contract (change 2026-12-12-binding-contract-and-scenarios, CS-T06): in a run whose graph writes the API's
// whole contract before any code, Odin gives every check of the leaf the contract's hash in YGG_CONTRACT_SHA256 and the
// operations built so far in YGG_OPERATIONS. With the hash, the contract rung fails a copy of other bytes with a policy
// failure; with the operations, the contract probe calls only those (probe_test.go). Without either variable, both are
// as they were: the other tests of this package run without them.

// bindingCopy is the web leaf's copy of the contract in these tests.
const bindingCopy = "openapi: 3.1.0\ninfo: {title: API, version: 0.1.0}\npaths:\n  /api/version:\n    get:\n      operationId: getVersion\n      responses: {\"200\": {description: ok}}\n"

func sha(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// bindingLeaf is a web leaf whose copy of the contract is bindingCopy on main, with types that match it.
func bindingLeaf(t *testing.T) string {
	t.Helper()
	return repo(t, map[string]string{"package.json": "{}", "node_modules/.keep": "", ".gitignore": "node_modules/\n",
		"contracts/api.openapi.yaml": bindingCopy, "src/api/schema.d.ts": "types\n"})
}

// contractTools are the stand-ins of the contract rung: vacuum and oasdiff log their calls and pass, and the generator
// writes the committed types.
func contractTools(t *testing.T) string {
	t.Helper()
	bin := stubs(t, "vacuum", "oasdiff")
	webTools(t, bin, map[string]string{"openapi-typescript": `out=""; while [ $# -gt 0 ]; do [ "$1" = -o ] && out="$2"; shift; done
printf 'types\n' > "$out"
`})
	return bin
}

func TestContractHoldsTheCopyToABindingContractOnlyWhenTheRunGivesItsHash(t *testing.T) {
	t.Parallel()
	// Without the hash the rung does not compare the copy with one: a changed copy passes, as it always did.
	changed := bindingCopy + "  /api/more:\n    get: {operationId: getMore, responses: {\"200\": {description: ok}}}\n"
	for _, env := range [][]string{{"STUB_OASDIFF_OUT=[]"}, {"STUB_OASDIFF_OUT=[]", "YGG_CONTRACT_SHA256="}} {
		dir := bindingLeaf(t)
		put(t, dir, map[string]string{"contracts/api.openapi.yaml": changed})
		if code, out := script(t, dir, contractTools(t), "web-contract.sh", env...); code != 0 || strings.Contains(out, "binding") {
			t.Errorf("env %q, a changed copy: exit %d\n%s", env, code, out)
		}
	}
	// With the hash of the copy as it is, the rung passes, says so and goes on.
	bin := contractTools(t)
	code, out := script(t, bindingLeaf(t), bin, "web-contract.sh", "STUB_OASDIFF_OUT=[]", "YGG_CONTRACT_SHA256="+sha(bindingCopy))
	if code != 0 || !strings.Contains(out, "contracts/api.openapi.yaml is the binding contract") || !strings.Contains(calls(bin), "vacuum lint") {
		t.Errorf("the binding contract as it is: exit %d, calls %q\n%s", code, calls(bin), out)
	}
}

func TestContractFailsACopyOfAnotherHashWithAPolicyFailure(t *testing.T) {
	t.Parallel()
	changed := bindingCopy + "  /api/more:\n    get: {operationId: getMore, responses: {\"200\": {description: ok}}}\n"
	cases := map[string]struct {
		hash  string
		edit  func(t *testing.T, dir string)
		wants string
	}{
		"a copy with other bytes": {sha(bindingCopy), func(t *testing.T, dir string) {
			put(t, dir, map[string]string{"contracts/api.openapi.yaml": changed})
		}, "contracts/api.openapi.yaml is not the binding contract"},
		"a copy changed and committed": {sha(bindingCopy), func(t *testing.T, dir string) {
			work(t, dir, map[string]string{"contracts/api.openapi.yaml": changed})
		}, "contracts/api.openapi.yaml is not the binding contract"},
		"a copy that is gone": {sha(bindingCopy), func(t *testing.T, dir string) {
			if err := os.Remove(filepath.Join(dir, "contracts", "api.openapi.yaml")); err != nil {
				t.Fatal(err)
			}
		}, "contracts/api.openapi.yaml is missing"},
		"a copy swapped for a link to the same bytes": {sha(bindingCopy), func(t *testing.T, dir string) {
			put(t, dir, map[string]string{"elsewhere.yaml": bindingCopy})
			if err := os.Remove(filepath.Join(dir, "contracts", "api.openapi.yaml")); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("../elsewhere.yaml", filepath.Join(dir, "contracts", "api.openapi.yaml")); err != nil {
				t.Fatal(err)
			}
		}, "contracts/api.openapi.yaml is not a regular file"},
		"a hash that is not one": {"not-a-hash", func(*testing.T, string) {}, "YGG_CONTRACT_SHA256"},
	}
	conv := converterBin(t)
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := bindingLeaf(t)
			c.edit(t, dir)
			bin := contractTools(t)
			result := filepath.Join(t.TempDir(), "result.json")
			code, out := script(t, dir, "", "web-contract.sh", "STUB_OASDIFF_OUT=[]", "YGG_CONTRACT_SHA256="+c.hash,
				"YGG_CHECK_RESULT="+result, "PATH="+conv+":"+bin+":"+os.Getenv("PATH"))
			if code == 0 || !strings.Contains(out, c.wants) {
				t.Fatalf("exit %d, want a failure that says %q\n%s", code, c.wants, out)
			}
			b, err := os.ReadFile(result)
			if err != nil {
				t.Fatalf("no result: %v\n%s", err, out)
			}
			r, err := schema.Decode[schema.CheckResult](schema.ContractCheck, b)
			if err != nil || r.Passed || len(r.Failures) != 1 || r.Failures[0].Kind != "policy" || !strings.Contains(r.Failures[0].Message, c.wants) {
				t.Errorf("result %+v (%v), want one policy failure that says %q", r, err, c.wants)
			}
			if got := calls(bin); strings.Contains(got, "npm") || strings.Contains(got, "vacuum") {
				t.Errorf("the rung went on after the copy failed: %q", got)
			}
		})
	}
}

// The paragraph both build realms' implementer prompts hold, word for word (CS-T05, CS-T06).
const bindingParagraph = "**A binding contract.** When your task says that the API's contract is binding, the contract was " +
	"written whole and approved before any code, and every task builds it as written. Never change it: not " +
	"`openapi.yaml` in the API leaf, and not its copy `contracts/api.openapi.yaml` in the web leaf. A check refuses a " +
	"contract file whose bytes changed. If your task cannot be built as the contract says, do not work around it: " +
	"answer `blocked`, and say in its reason which operation is wrong and what is wrong with it."

func TestPromptSaysABindingContractIsNeverChanged(t *testing.T) {
	t.Parallel()
	flat := strings.Join(strings.Fields(prompt(t, "implementer.md")), " ")
	if !strings.Contains(flat, bindingParagraph) {
		t.Errorf("implementer.md lacks the paragraph on a binding contract:\n%s", bindingParagraph)
	}
}
