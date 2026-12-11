package midgard

import (
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The contract probe of the acceptance run (change 2026-12-10-api-seam): every operation of the API's contract,
// called through the web server's port with no session, gets an answer its contract declares, and not the answer a
// path with no route gets. These tests run lib/probe.mjs with the real node and the parser baked beside the checks,
// against an API and a web server made here.

// probeContract is a small API contract: two operations under /api, one with a path variable, one that takes a body.
const probeContract = `openapi: 3.1.0
info: {title: API, version: 0.1.0}
paths:
  /api/healthz:
    get:
      operationId: getHealth
      responses: {"200": {description: up}}
  /api/things:
    post:
      operationId: createThing
      requestBody:
        required: true
        content: {application/json: {schema: {type: object}}}
      responses: {"201": {description: made}, "401": {description: no session}}
  /api/things/{id}:
    get:
      operationId: getThing
      responses: {"200": {description: the thing}, "401": {description: no session}, "404": {description: no such thing}}
`

// probeAPI is an API as the Go template makes one: its routes, and a catch-all that answers 404 {"error":"not found"}.
// The handler of a route answers what routes says for its pattern, the status first.
func probeAPI(t *testing.T, routes map[string]int) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	for pattern, status := range routes {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"error":{"code":"x","message":"from the handler"}}`))
		})
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"not found"}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// probeWeb is a web server in front of api: it forwards /api/ with the path changed by rewrite, and answers any
// other path with the bundle's index.html, as serve.mjs does.
func probeWeb(t *testing.T, api *httptest.Server, rewrite func(string) string) *httptest.Server {
	t.Helper()
	target, _ := url.Parse(api.URL)
	proxy := httputil.NewSingleHostReverseProxy(target)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			r.URL.Path = rewrite(r.URL.Path)
			proxy.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<p>INDEX</p>"))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func unchanged(p string) string { return p }

// runProbe runs the probe on the contract through the web server, with the given extra environment (KEY=value), and
// returns its exit code and output.
func runProbe(t *testing.T, probe, contract, web string, env ...string) (int, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "openapi.yaml")
	if err := os.WriteFile(path, []byte(contract), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("node", probe, path, web)
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode(), string(out)
		}
		t.Fatal(err)
	}
	return 0, string(out)
}

var probeRoutes = map[string]int{"GET /api/healthz": 200, "POST /api/things": 401, "GET /api/things/{id}": 401}

// The probe runs with the real node and the parser baked beside the checks, laid out as the image does (a11yImage);
// the subtests share that one layout.
func TestTheContractProbe(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	probe := filepath.Join(filepath.Dir(a11yImage(t)), "lib", "probe.mjs")
	t.Run("passes an API that answers every operation through the web server", func(t *testing.T) {
		t.Parallel()
		web := probeWeb(t, probeAPI(t, probeRoutes), unchanged)
		if code, out := runProbe(t, probe, probeContract, web.URL); code != 0 || !strings.Contains(out, "the 3 operations") {
			t.Errorf("exit %d\n%s", code, out)
		}
	})

	// The failure of the rebuild of 2026-12-09: the web server took /api off, the API serves its routes with it, and
	// every call got the catch-all's 404. Each operation is a line of its own, named by method and path.
	t.Run("fails every operation a web server that strips the API prefix loses", func(t *testing.T) {
		t.Parallel()
		web := probeWeb(t, probeAPI(t, probeRoutes), func(p string) string { return strings.TrimPrefix(p, "/api") })
		code, out := runProbe(t, probe, probeContract, web.URL)
		if code != 1 {
			t.Fatalf("exit %d, want 1\n%s", code, out)
		}
		for _, op := range []string{"GET /api/healthz", "POST /api/things", "GET /api/things/{id}"} {
			if !strings.Contains(out, "probe: "+op+": answered 404, the same answer as a path with no route") {
				t.Errorf("no line for %s\n%s", op, out)
			}
		}
		if n := strings.Count(out, "\n"); n != 3 {
			t.Errorf("%d lines, want one per operation\n%s", n, out)
		}
	})

	// A route of the contract that the API never registered fails, even when the contract declares 404 for it: its
	// answer is the catch-all's, byte for byte.
	t.Run("fails a route the API never registered", func(t *testing.T) {
		t.Parallel()
		routes := map[string]int{"GET /api/healthz": 200, "POST /api/things": 401}
		web := probeWeb(t, probeAPI(t, routes), unchanged)
		code, out := runProbe(t, probe, probeContract, web.URL)
		if code != 1 || !strings.Contains(out, "probe: GET /api/things/{id}: answered 404, the same answer as a path with no route") || strings.Count(out, "\n") != 1 {
			t.Errorf("exit %d\n%s", code, out)
		}
	})

	// A path outside /api cannot be reached from the browser: the web server answers it with the bundle.
	t.Run("fails a contract path outside the API prefix", func(t *testing.T) {
		t.Parallel()
		contract := strings.Replace(probeContract, "/api/healthz:", "/healthz:", 1)
		web := probeWeb(t, probeAPI(t, probeRoutes), unchanged)
		code, out := runProbe(t, probe, contract, web.URL)
		if code != 1 || !strings.Contains(out, "probe: GET /healthz: the path does not start with /api/") {
			t.Errorf("exit %d\n%s", code, out)
		}
	})

	// An answer the contract does not declare fails, but for those the probe's own request explains: no session, a
	// placeholder value, an empty body, too many calls.
	t.Run("fails an undeclared answer but not one its own request explains", func(t *testing.T) {
		t.Parallel()
		routes := map[string]int{"GET /api/healthz": 500, "POST /api/things": 400, "GET /api/things/{id}": 403}
		web := probeWeb(t, probeAPI(t, routes), unchanged)
		code, out := runProbe(t, probe, probeContract, web.URL)
		if code != 1 || !strings.Contains(out, "probe: GET /api/healthz: answered 500 through the web server; the contract declares 200") || strings.Count(out, "\n") != 1 {
			t.Errorf("exit %d\n%s", code, out)
		}
	})

	// A web server that forwards nothing answers every path with the bundle: a path with no route does not get a 404,
	// and the probe cannot tell an answer of the API from it, so it fails.
	t.Run("fails when a path with no route does not get a 404", func(t *testing.T) {
		t.Parallel()
		web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<p>INDEX</p>")) }))
		t.Cleanup(web.Close)
		code, out := runProbe(t, probe, probeContract, web.URL)
		if code != 1 || !strings.Contains(out, "probe: a path with no route, GET /api/ygg-probe-no-route, answered 200, not 404") {
			t.Errorf("exit %d\n%s", code, out)
		}
	})

	// A binding contract (change 2026-12-12-binding-contract-and-scenarios, CS-T06): the whole contract is there from
	// the first task, and Odin gives the operations built so far in YGG_OPERATIONS. The probe calls only those, so an
	// operation that no task has built yet, and that has no route, does not fail the move.
	t.Run("with the built operations, passes an operation with no route that is not built yet", func(t *testing.T) {
		t.Parallel()
		routes := map[string]int{"GET /api/healthz": 200, "POST /api/things": 401}
		web := probeWeb(t, probeAPI(t, routes), unchanged)
		for _, list := range []string{"getHealth,createThing", "getHealth, createThing", "createThing getHealth"} {
			code, out := runProbe(t, probe, probeContract, web.URL, "YGG_OPERATIONS="+list)
			if code != 0 || !strings.Contains(out, "the 2 built operations of the contract answered as it declares") ||
				!strings.Contains(out, "1 not built yet was not called: getThing") || strings.Contains(out, "GET /api/things/{id}:") {
				t.Errorf("list %q: exit %d\n%s", list, code, out)
			}
		}
		// Without the list, or with an empty one, the same API fails, as before.
		for _, env := range [][]string{nil, {"YGG_OPERATIONS="}} {
			if code, out := runProbe(t, probe, probeContract, web.URL, env...); code != 1 || !strings.Contains(out, "probe: GET /api/things/{id}: answered 404, the same answer as a path with no route") {
				t.Errorf("env %q: exit %d\n%s", env, code, out)
			}
		}
	})

	t.Run("with the built operations, still fails a built one with no route", func(t *testing.T) {
		t.Parallel()
		routes := map[string]int{"GET /api/healthz": 200, "POST /api/things": 401}
		web := probeWeb(t, probeAPI(t, routes), unchanged)
		code, out := runProbe(t, probe, probeContract, web.URL, "YGG_OPERATIONS=getHealth,getThing")
		if code != 1 || !strings.Contains(out, "probe: GET /api/things/{id}: answered 404, the same answer as a path with no route") || strings.Count(out, "\n") != 1 {
			t.Errorf("exit %d\n%s", code, out)
		}
	})

	t.Run("with the built operations, fails one the contract lacks", func(t *testing.T) {
		t.Parallel()
		web := probeWeb(t, probeAPI(t, probeRoutes), unchanged)
		code, out := runProbe(t, probe, probeContract, web.URL, "YGG_OPERATIONS=getHealth,createThing,getThing,deleteThing")
		if code != 1 || !strings.Contains(out, "probe: the run built deleteThing, which is no operation of the API's contract") || strings.Count(out, "\n") != 1 {
			t.Errorf("exit %d\n%s", code, out)
		}
	})

	t.Run("says when it cannot read the contract", func(t *testing.T) {
		t.Parallel()
		web := probeWeb(t, probeAPI(t, probeRoutes), unchanged)
		if code, out := runProbe(t, probe, "openapi: [", web.URL); code != 3 || !strings.Contains(out, "probe: the contract could not be read") {
			t.Errorf("exit %d\n%s", code, out)
		}
	})
}
