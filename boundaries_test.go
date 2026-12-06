package midgard

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// devcontainer/screen-model/check.mjs holds a web leaf to the screen model (spec §9.4, §9.5): every script of src/
// is in one zone by its path, and a zone imports only what the import table gives it. These tests run the checker
// on small leaves, with the checker's own project installed in a temporary copy: the source tree is the stack's
// build context, so nothing is installed into it.

// boundariesChecker copies the checker's project into a new folder, installs its package as its lock file says,
// and returns the path of check.mjs there.
func boundariesChecker(t *testing.T) string {
	t.Helper()
	needNode(t)
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(filepath.Join("devcontainer", "screen-model"))); err != nil {
		t.Fatalf("the checker's project: %v", err)
	}
	needPackages(t, dir)
	return filepath.Join(dir, "check.mjs")
}

// checkBoundaries runs the checker in a new leaf with the files, and returns its exit code and its output.
func checkBoundaries(t *testing.T, check string, files map[string]string) (int, string) {
	t.Helper()
	return checkBoundariesIn(t, check, leaf(t, files))
}

func checkBoundariesIn(t *testing.T, check, dir string) (int, string) {
	t.Helper()
	cmd := exec.Command("node", check)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode(), string(out)
	}
	if err != nil {
		t.Fatalf("node %s: %v", check, err)
	}
	return 0, string(out)
}

var boundaryFinding = regexp.MustCompile(`(?m)^[^\n:]+:\d+: screen-model/[a-z-]+: .+$`)

// oneFinding fails unless the check failed with exactly the one finding that starts with want ("file:line: rule:").
func oneFinding(t *testing.T, code int, out, want string) {
	t.Helper()
	got := boundaryFinding.FindAllString(out, -1)
	if code != 1 || len(got) != 1 || !strings.HasPrefix(got[0], want+" ") {
		t.Errorf("exit %d, want the one finding %q\n%s", code, want, out)
	}
}

// screenLeaf is a leaf of the screen model with two screens and a file in every zone, which crosses no line.
// Every cell the table allows is in it.
func screenLeaf() map[string]string {
	return map[string]string{
		"src/screens/home/screen.ts": `// The port: types only. import { api } from "@/lib/api" in a comment is no import.
import type { Money } from "@/lib/ui";
import { type Money as Cash } from "../../lib/ui";
export type { Money } from "@/lib/ui";
export type * from "@/lib/ui";
export type Total = import("@/lib/ui").Money;
export interface Row {
  price: Money | Cash;
}
export default interface HomeScreen {
  rows: Row[];
}
export {};
`,
		"src/screens/home/hook.ts": `import { useQuery } from "@tanstack/react-query";
import { useState, type Dispatch } from "react";
import createClient from "openapi-fetch";
import type { paths } from "@/api/schema";
import { session } from "@/data/session";
import { api } from "@/lib/api";
import { money } from "@/lib/ui";
import type HomeScreen from "./screen";
import { useList } from "./list.hook";
export const useHome = () => import("./list.hook");
`,
		"src/screens/home/list.hook.ts": "import type { Row } from \"./screen\";\nimport { api } from \"../../lib/api\";\nexport const useList = () => null;\n",
		"src/screens/home/view.tsx": `import { Slot } from "@radix-ui/react-slot";
import { cva } from "class-variance-authority";
import { clsx } from "clsx";
import * as React from "react";
import { createPortal } from "react-dom";
import { jsx } from "react/jsx-runtime";
import { twMerge } from "tailwind-merge";
import { Link, type LinkProps, type LinkOptions } from "@tanstack/react-router";
import type { LinkComponentProps } from "@tanstack/react-router";
export { Link as Anchor } from "@tanstack/react-router";
export type To = import("@tanstack/react-router").LinkProps;
export type L = typeof import("@tanstack/react-router").Link;
import { Card } from "@/components/card";
import { money } from "@/lib/ui";
import logo from "@/lib/logo.svg";
import url from "../../lib/logo.svg?url";
import "./view.css";
import type HomeScreen from "./screen";
import { List } from "./list.view";
export const picture = new URL("../../lib/logo.svg", import.meta.url);
export const elsewhere = new URL("/healthz", "https://example.invalid");
export const HomeView = () => <p>Example Studio</p>;
`,
		"src/screens/home/list.view.tsx":  "import type { Row } from \"@/screens/home/screen\";\nexport const List = () => <ul />;\n",
		"src/screens/home/view.css":       "p { margin: 0; }\n",
		"src/screens/home/hook.test.tsx":  "import { useHome } from \"./hook\";\nimport \"../other/view\";\nimport \"openapi-fetch\";\nimport \"../../test/render\";\n",
		"src/screens/other/screen.ts":     "export type Other = { state: \"ready\" };\n",
		"src/screens/other/hook.ts":       "export const useOther = () => null;\n",
		"src/screens/other/view.tsx":      "export const OtherView = () => <p />;\n",
		"src/components/card.tsx":         "import * as React from \"react\";\nimport { cn } from \"@/lib/ui\";\nimport { Icon } from \"./icon\";\nimport logo from \"../lib/logo.svg\";\nimport \"./card.css\";\nexport const Card = () => <div />;\n",
		"src/components/icon.tsx":         "export const Icon = () => <svg />;\n",
		"src/components/card.css":         "div { margin: 0; }\n",
		"src/lib/ui.ts":                   "import { clsx } from \"clsx\";\nimport { Link } from \"@tanstack/react-router\";\nimport { more } from \"./more\";\nimport logo from \"./logo.svg\";\nexport type Money = { cents: number };\nexport const money = 1;\nexport const cn = clsx;\n",
		"src/lib/more.ts":                 "export const more = 1;\n",
		"src/lib/logo.svg":                "<svg/>\n",
		"src/lib/api.ts":                  "import createClient from \"openapi-fetch\";\nimport type { paths } from \"@/api/schema\";\nimport { money } from \"./ui\";\nexport type Api = paths;\nexport const api = createClient<paths>({ baseUrl: new URL(\"/api\", window.location.origin).href });\nexport const base = new URL(\"/api\", import.meta.env.BASE_URL);\n",
		"src/api/schema.d.ts":             "export interface paths {}\n",
		"src/data/session.ts":             "import { useQuery } from \"@tanstack/react-query\";\nimport type { paths } from \"../api/schema\";\nimport { api } from \"@/lib/api\";\nimport { money } from \"@/lib/ui\";\nimport { keys } from \"./keys\";\nexport const session = 1;\n",
		"src/data/keys.ts":                "export const keys = [];\n",
		"src/main.tsx":                    "import { QueryClient } from \"@tanstack/react-query\";\nimport { createRoot } from \"react-dom/client\";\nimport \"./index.css\";\nimport { router } from \"./router\";\n",
		"src/index.css":                   "body { margin: 0; }\n",
		"src/router.tsx":                  "import { createRouter } from \"@tanstack/react-router\";\nimport { Home } from \"@/routes\";\nimport { session } from \"@/data/session\";\nexport const router = createRouter({});\n",
		"src/routes/index.tsx":            "import { Card } from \"@/components/card\";\nimport { money } from \"@/lib/ui\";\nimport logo from \"@/lib/logo.svg\";\nimport type HomeScreen from \"@/screens/home/screen\";\nimport { useHome } from \"@/screens/home/hook\";\nimport { HomeView } from \"@/screens/home/view\";\nimport { useOther } from \"@/screens/other/hook\";\nimport { OtherView } from \"@/screens/other/view\";\nimport type { Other } from \"@/screens/other/screen\";\nimport { About } from \"./about\";\nimport { router } from \"../router\";\nimport openapi from \"openapi-fetch\";\nexport const Home = () => <HomeView />;\n",
		"src/routes/about.tsx":            "export const About = () => <p />;\n",
		"src/test-setup.ts":               "import \"@testing-library/jest-dom/vitest\";\nimport \"./test/render\";\n",
		"src/test/render.ts":              "import \"../screens/home/view\";\nimport \"@/lib/api\";\nexport const render = 1;\n",
		"src/test/fixtures/old.js":        "require(\"x\");\n",
		"src/screens/home/screen.test.ts": "import \"@/test-setup\";\n",
	}
}

func TestEveryCrossingOfTheImportTableIsAFindingWithItsLine(t *testing.T) {
	check := boundariesChecker(t)
	// run puts body at file in the passing leaf and wants the one finding of rule on line.
	run := func(name, file, body string, line, rule string, more ...map[string]string) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := screenLeaf()
			for _, m := range more {
				maps.Copy(files, m)
			}
			files[file] = body
			code, out := checkBoundaries(t, check, files)
			oneFinding(t, code, out, file+":"+line+": screen-model/"+rule+":")
		})
	}
	// second is a script whose second line is stmt.
	second := func(stmt string) string { return "// Example Studio\n" + stmt + "\n" }

	t.Run("a leaf that keeps the table passes", func(t *testing.T) {
		t.Parallel()
		code, out := checkBoundaries(t, check, screenLeaf())
		if code != 0 || boundaryFinding.MatchString(out) {
			t.Errorf("exit %d\n%s", code, out)
		}
	})

	// The importers of the table, each in a file of its zone, and every thing of the product it could name.
	importers := map[string]string{
		"screen type": "src/screens/home/screen.ts",
		"hook":        "src/screens/home/bad.hook.ts",
		"view":        "src/screens/home/bad.view.tsx",
		"component":   "src/components/bad.tsx",
		"lib":         "src/lib/bad.ts",
		"API client":  "src/lib/api.ts",
		"schema":      "src/api/schema.d.ts",
		"data":        "src/data/bad.ts",
		"wiring":      "src/routes/bad.tsx",
	}
	targets := map[string]string{
		"own screen type":      "@/screens/home/screen",
		"own hook":             "@/screens/home/hook",
		"own view":             "@/screens/home/view",
		"another screen type":  "@/screens/other/screen",
		"another hook":         "@/screens/other/hook",
		"another view":         "@/screens/other/view",
		"another screen asset": "@/screens/other/pic.svg",
		"component":            "@/components/card",
		"lib":                  "@/lib/ui",
		"API client":           "@/lib/api",
		"schema":               "@/api/schema",
		"data":                 "@/data/session",
		"wiring: router":       "@/router",
		"wiring: route":        "@/routes",
		"wiring: main":         "@/main",
		"test: beside code":    "@/screens/home/hook.test",
		"test: setup":          "@/test-setup",
		"test: folder":         "@/test/render",
		"asset":                "@/lib/logo.svg",
		"a JSON file":          "@/lib/words.json",
		"a file outside src":   "../../../package.json",
	}
	screens := []string{"own screen type", "own hook", "own view", "another screen type", "another hook", "another view", "another screen asset"}
	wiring := []string{"wiring: router", "wiring: route", "wiring: main"}
	allowed := map[string][]string{
		"screen type": {"lib"},
		"hook":        {"own screen type", "own hook", "lib", "data", "API client", "schema"},
		"view":        {"own screen type", "own view", "component", "lib", "asset"},
		"component":   {"component", "lib", "asset"},
		"lib":         {"lib", "asset"},
		"API client":  {"schema", "lib"},
		"schema":      {},
		"data":        {"data", "API client", "schema", "lib"},
		"wiring":      slices.Concat(screens, wiring, []string{"component", "lib", "data", "asset"}),
	}
	extra := map[string]string{"src/screens/other/pic.svg": "<svg/>\n", "src/lib/words.json": "{}\n", "package.json": "{}\n"}
	for _, from := range slices.Sorted(maps.Keys(importers)) {
		for _, to := range slices.Sorted(maps.Keys(targets)) {
			file := importers[from]
			if slices.Contains(allowed[from], to) || from == to {
				continue
			}
			spec := targets[to]
			if to == "a file outside src" {
				spec = strings.Repeat("../", strings.Count(file, "/")) + "package.json"
			}
			run(from+" may not import "+to, file, second(`import type X from "`+spec+`";`), "2", "import", extra)
		}
	}

	// Each written form of an import, by the alias, a relative path and a leading slash.
	forms := map[string]string{
		"static":             `import { api } from "SPEC";`,
		"static default":     `import api from "SPEC";`,
		"namespace":          `import * as client from "SPEC";`,
		"side effect":        `import "SPEC";`,
		"type":               `import type { Api } from "SPEC";`,
		"type specifier":     `import { type Api } from "SPEC";`,
		"import()":           `export const load = () => import("SPEC");`,
		"import() template":  "export const load = () => import(`SPEC`);",
		"import() in a type": `export type A = import("SPEC").Api;`,
		"typeof import()":    `export type A = typeof import("SPEC");`,
		"re-export":          `export { api } from "SPEC";`,
		"re-export all":      `export * from "SPEC";`,
		"re-export as":       `export * as client from "SPEC";`,
		"re-export of types": `export type { Api } from "SPEC";`,
		"import equals":      `import client = require("SPEC");`,
		"module declaration": `declare module "SPEC" { interface Api {} }`,
		"new URL":            `export const u = new URL("SPEC", import.meta.url);`,
	}
	spellings := map[string]string{
		"the alias":       "@/lib/api",
		"a relative path": "../../lib/api",
		"a leading slash": "/src/lib/api",
		"a suffix":        "@/lib/api.ts",
		"a .js suffix":    "../../lib/api.js",
		"a query":         "@/lib/api?raw",
	}
	for _, form := range slices.Sorted(maps.Keys(forms)) {
		for _, spelling := range slices.Sorted(maps.Keys(spellings)) {
			body := second(strings.ReplaceAll(forms[form], "SPEC", spellings[spelling]))
			run(form+" by "+spelling, "src/screens/home/bad.view.tsx", body, "2", "import")
		}
	}
	run("new URL with the module's address in an expression", "src/components/bad.tsx", second(`export const u = new window.URL("@/lib/api", "" + import.meta["url"]);`), "2", "import")
	run("new URL without ./ is the file beside", "src/components/bad.tsx", second(`export const u = new URL("../lib/api.ts", import.meta.url, );`), "2", "import")
	run("an import over several lines", "src/components/bad.tsx", "import {\n  api,\n} from \"@/lib/api\";\n", "3", "import")
	run("an import deep in a function", "src/components/bad.tsx", "export function f() {\n  return async () => [await import(\"@/lib/api\")];\n}\n", "2", "import")
	run("an import in JSX", "src/components/bad.tsx", "export const A = () => (\n  <p onClick={() => import(\"@/lib/api\")} />\n);\n", "2", "import")
	run("a folder that holds an index", "src/components/bad.tsx", second(`import { x } from "@/data/user";`), "2", "import",
		map[string]string{"src/data/user/index.ts": "export const x = 1;\n"})
	run("a relative path that walks around", "src/components/bad.tsx", second(`import { x } from "./ui/../../data/./session";`), "2", "import")
	run("the alias that walks around", "src/components/bad.tsx", second(`import { x } from "@/lib/../data/session";`), "2", "import")
	run("an address with a slash at its end", "src/components/bad.tsx", second(`import { x } from "@/lib/api.ts/";`), "2", "import")
	run("a file beside a folder of its name", "src/components/bad.tsx", second(`import { x } from "@/lib/api";`), "2", "import",
		map[string]string{"src/lib/api/index.ts": "export const x = 1;\n"})

	// The packages.
	packages := []struct{ name, file, stmt, rule string }{
		{"a screen type imports a package", "src/screens/home/screen.ts", `import type { ReactNode } from "react";`, "package"},
		{"a screen type names a package in a type", "src/screens/home/screen.ts", `export type N = import("react").ReactNode;`, "package"},
		{"the schema imports a package", "src/api/schema.d.ts", `import type { X } from "openapi-fetch";`, "package"},
		{"a view imports the API client's package", "src/screens/home/bad.view.tsx", `import createClient from "openapi-fetch";`, "package"},
		{"a view imports the query library", "src/screens/home/bad.view.tsx", `import { useQuery } from "@tanstack/react-query";`, "package"},
		{"a view imports a type of another package", "src/screens/home/bad.view.tsx", `import type { Client } from "openapi-fetch";`, "package"},
		{"a view loads another package", "src/screens/home/bad.view.tsx", `export const f = () => import("openapi-fetch");`, "package"},
		{"a view re-exports another package", "src/screens/home/bad.view.tsx", `export * from "axios";`, "package"},
		{"a view imports a package named like a listed one", "src/screens/home/bad.view.tsx", `import x from "react-query";`, "package"},
		{"a view imports a scope named like a listed one", "src/screens/home/bad.view.tsx", `import x from "@radix-uix/react-slot";`, "package"},
		{"a view imports node's", "src/screens/home/bad.view.tsx", `import fs from "node:fs";`, "unresolved"},
		{"a component imports another package", "src/components/bad.tsx", `import createClient from "openapi-fetch";`, "package"},
		{"lib imports another package", "src/lib/bad.ts", `import createClient from "openapi-fetch";`, "package"},
		{"a view takes another name of the router", "src/screens/home/bad.view.tsx", `import { useNavigate } from "@tanstack/react-router";`, "package"},
		{"a view takes a hook beside Link", "src/screens/home/bad.view.tsx", `import { Link, useRouter } from "@tanstack/react-router";`, "package"},
		{"a view renames another name to Link", "src/screens/home/bad.view.tsx", `import { useRouter as Link } from "@tanstack/react-router";`, "package"},
		{"a view takes a type that is not Link's", "src/screens/home/bad.view.tsx", `import type { AnyRouter } from "@tanstack/react-router";`, "package"},
		{"a view takes a type of Link as a value", "src/screens/home/bad.view.tsx", `import { LinkProps } from "@tanstack/react-router";`, "package"},
		{"a view takes the whole router", "src/screens/home/bad.view.tsx", `import * as router from "@tanstack/react-router";`, "package"},
		{"a view takes the router's default", "src/screens/home/bad.view.tsx", `import router from "@tanstack/react-router";`, "package"},
		{"a view imports the router for its effect", "src/screens/home/bad.view.tsx", `import "@tanstack/react-router";`, "package"},
		{"a view loads the router", "src/screens/home/bad.view.tsx", `export const f = () => import("@tanstack/react-router");`, "package"},
		{"a view re-exports the router", "src/screens/home/bad.view.tsx", `export * from "@tanstack/react-router";`, "package"},
		{"a view re-exports another name of the router", "src/screens/home/bad.view.tsx", `export { useNavigate } from "@tanstack/react-router";`, "package"},
		{"a view names the router in a type", "src/screens/home/bad.view.tsx", `export type R = import("@tanstack/react-router").AnyRouter;`, "package"},
		{"a view names the whole router in a type", "src/screens/home/bad.view.tsx", `export type R = typeof import("@tanstack/react-router");`, "package"},
		{"a view augments the router", "src/screens/home/bad.view.tsx", `declare module "@tanstack/react-router" { interface Register {} }`, "package"},
		{"a view imports a part of the router", "src/screens/home/bad.view.tsx", `import { Link } from "@tanstack/react-router/ssr";`, "package"},
		{"a component takes another name of the router", "src/components/bad.tsx", `import { useRouter } from "@tanstack/react-router";`, "package"},
		{"lib takes another name of the router", "src/lib/bad.ts", `import { redirect } from "@tanstack/react-router";`, "package"},
		{"a route imports the query library", "src/routes/bad.tsx", `import { useQuery } from "@tanstack/react-query";`, "package"},
		{"the router file imports the query library", "src/router.tsx", `import type { QueryClient } from "@tanstack/react-query";`, "package"},

		{"a hook imports react-dom", "src/screens/home/bad.hook.ts", `import { createPortal } from "react-dom";`, "draw"},
		{"a hook imports a type of react-dom", "src/screens/home/bad.hook.ts", `import type { Root } from "react-dom/client";`, "draw"},
		{"a hook imports createElement", "src/screens/home/bad.hook.ts", `import { useState, createElement } from "react";`, "draw"},
		{"a hook imports createElement by another name", "src/screens/home/bad.hook.ts", `import { createElement as h } from "react";`, "draw"},
		{"a hook re-exports createElement", "src/screens/home/bad.hook.ts", `export { createElement } from "react";`, "draw"},
		{"a hook imports all of React", "src/screens/home/bad.hook.ts", `import * as React from "react";`, "draw"},
		{"a hook imports React's default", "src/screens/home/bad.hook.ts", `import React from "react";`, "draw"},
		{"a hook imports React's default by name", "src/screens/home/bad.hook.ts", `import { default as R } from "react";`, "draw"},
		{"a hook re-exports all of React", "src/screens/home/bad.hook.ts", `export * from "react";`, "draw"},
		{"a hook loads React", "src/screens/home/bad.hook.ts", `export const f = () => import("react");`, "draw"},
		{"a hook names createElement in a type", "src/screens/home/bad.hook.ts", `export type H = typeof import("react").createElement;`, "draw"},
		{"a hook imports the JSX runtime", "src/screens/home/bad.hook.ts", `import { jsx } from "react/jsx-runtime";`, "draw"},
		{"data imports react-dom", "src/data/bad.ts", `import { createRoot } from "react-dom/client";`, "draw"},
		{"data imports createElement", "src/data/bad.ts", `import { createElement } from "react";`, "draw"},
		{"data takes createElement from elsewhere", "src/data/bad.ts", `import { createElement } from "preact";`, "draw"},
	}
	for _, p := range packages {
		run(p.name, p.file, second(p.stmt), "2", p.rule)
	}
	run("the line of the name the router's list refuses", "src/screens/home/bad.view.tsx", "import {\n  Link,\n  useRouter,\n} from \"@tanstack/react-router\";\n", "3", "package")

	// A hook and data are .ts.
	for _, file := range []string{"src/screens/home/hook.tsx", "src/screens/home/bad.hook.tsx", "src/data/bad.tsx"} {
		t.Run("not .ts: "+file, func(t *testing.T) {
			t.Parallel()
			files := screenLeaf()
			files[file] = "export const x = 1;\n"
			code, out := checkBoundaries(t, check, files)
			oneFinding(t, code, out, file+":1: screen-model/draw:")
		})
	}

	// A screen type holds only types.
	for name, stmt := range map[string]string{
		"a constant":               `export const empty = 1;`,
		"a function":               `export function f() {}`,
		"a class":                  `export class C {}`,
		"an enum":                  `export enum State { Loading }`,
		"a const enum":             `export const enum State { Loading }`,
		"a declared value":         `declare const version: string;`,
		"a namespace":              `export namespace N { export const x = 1; }`,
		"a global augmentation":    `declare global { interface Window { x: string } }`,
		"a statement":              `console.log(1);`,
		"a default value":          `export default 1;`,
		"a value import":           `import { money } from "@/lib/ui";`,
		"an import for its effect": `import "@/lib/ui";`,
		"a mixed import":           `import { money, type Money } from "@/lib/ui";`,
		"a value re-export":        `export { money } from "@/lib/ui";`,
		"a re-export of all":       `export * from "@/lib/ui";`,
		"a local value export":     `export { Money };`,
		"a loaded module":          `type A = number; export const l = () => import("@/lib/ui");`,
		"an import equals":         `import ui = require("@/lib/ui");`,
	} {
		run("a screen type holds "+name, "src/screens/home/screen.ts", second(stmt), "2", "types-only")
	}

	// Every script of src/ is in a zone.
	for _, file := range []string{
		"src/extra/a.ts", "src/helpers.ts", "src/vite-env.d.ts", "src/app.tsx", "src/store.ts", "src/screens/a.ts",
		"src/screens/home/format.ts", "src/screens/home/deep/hook.ts", "src/screens/new/screen.tsx",
		"src/screens/new/view.ts", "src/screens/home/index.ts", "src/api/client.ts", "src/api/other.d.ts",
		"src/lib/x.js", "src/components/x.jsx", "src/routes/x.mjs", "src/data/x.cjs", "src/lib/x.mts", "src/lib/x.cts",
		"src/lib/X.TS", "src/node_modules/x/index.js", "src/testing/render.ts",
	} {
		t.Run("no zone: "+file, func(t *testing.T) {
			t.Parallel()
			files := screenLeaf()
			files[file] = "export {};\n"
			code, out := checkBoundaries(t, check, files)
			oneFinding(t, code, out, file+":1: screen-model/zone:")
		})
	}
	t.Run("a link in src is in no zone", func(t *testing.T) {
		t.Parallel()
		dir := leaf(t, screenLeaf())
		if err := os.Symlink("../data", filepath.Join(dir, "src", "lib", "shared")); err != nil {
			t.Fatal(err)
		}
		code, out := checkBoundariesIn(t, check, dir)
		oneFinding(t, code, out, "src/lib/shared:1: screen-model/zone:")
	})
	for name, files := range map[string]map[string]string{
		"a leaf with no src": {"package.json": "{}"},
		"src is a file":      {"src": ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			code, out := checkBoundaries(t, check, files)
			oneFinding(t, code, out, "src:1: screen-model/zone:")
		})
	}

	// What cannot be followed to a file fails: it never passes unread.
	unread := []struct{ name, stmt string }{
		{"a file that is not there", `import x from "@/lib/nothing";`},
		{"a file taken as a folder", `import x from "@/lib/ui.ts/x";`},
		{"a package's import map", `import x from "#api";`},
		{"an address with a scheme", `import x from "https://example.invalid/x.js";`},
		{"a path from the leaf's top, as tsconfig's baseUrl reads it", `import type { x } from "src/lib/api";`},
		{"another folder of the leaf, as tsconfig's baseUrl reads it", `import type { x } from "contracts/types";`},
		{"a package name that walks", `import x from "clsx/../openapi-fetch";`},
		{"a folder with a package.json", `import x from "@/lib/pkg";`},
		{"a new URL with a computed address", "export const u = (n: string) => new URL(`../../lib/${n}.ts`, import.meta.url);"},
		{"a new URL of a name that is no file", `export const u = new URL("openapi-fetch", import.meta.url);`},
	}
	for _, u := range unread {
		run(u.name, "src/screens/home/bad.view.tsx", second(u.stmt), "2", "unresolved", map[string]string{
			"src/lib/pkg/package.json": `{"main":"../api.ts"}`, "src/lib/pkg/index.ts": "export {};\n", "contracts/types.ts": "export {};\n",
		})
	}
	run("a script that does not parse", "src/components/bad.tsx", second(`export const = ;`), "2", "parse")

	t.Run("every finding is reported, in order", func(t *testing.T) {
		t.Parallel()
		files := screenLeaf()
		files["src/components/bad.tsx"] = "import \"@/lib/api\";\nimport \"axios\";\n"
		files["src/extra/a.ts"] = ""
		code, out := checkBoundaries(t, check, files)
		got := boundaryFinding.FindAllString(out, -1)
		want := []string{"src/components/bad.tsx:1: screen-model/import:", "src/components/bad.tsx:2: screen-model/package:", "src/extra/a.ts:1: screen-model/zone:"}
		if code != 1 || len(got) != len(want) {
			t.Fatalf("exit %d, want %d findings\n%s", code, len(want), out)
		}
		for i := range want {
			if !strings.HasPrefix(got[i], want[i]) {
				t.Errorf("finding %d is %q, want %q", i, got[i], want[i])
			}
		}
	})
}

// The globals and the ways out of the table (spec §9.5). Nothing a leaf holds turns a finding off: no comment, no
// setting of its tools and no setting planted for the checker.
func TestNoCommentOrConfigOfTheLeafTurnsTheBoundariesOff(t *testing.T) {
	check := boundariesChecker(t)
	// run puts body at file in the passing leaf and wants the one finding of rule on line.
	run := func(name, file, body string, line, rule string, more ...map[string]string) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := screenLeaf()
			for _, m := range more {
				maps.Copy(files, m)
			}
			files[file] = body
			code, out := checkBoundaries(t, check, files)
			oneFinding(t, code, out, file+":"+line+": screen-model/"+rule+":")
		})
	}
	second := func(stmt string) string { return "// Example Studio\n" + stmt + "\n" }
	// passes puts the files in the passing leaf and wants no finding.
	passes := func(name string, more map[string]string) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := screenLeaf()
			maps.Copy(files, more)
			code, out := checkBoundaries(t, check, files)
			if code != 0 || boundaryFinding.MatchString(out) {
				t.Errorf("exit %d\n%s", code, out)
			}
		})
	}

	// One crossing a line, under every comment that silences some tool, beside settings that would move the lines.
	crossings := []struct{ stmt, rule string }{
		{`import { api } from "@/lib/api";`, "import"},
		{`export const a = () => fetch("healthz");`, "global"},
		{`export const b = "/api/healthz";`, "api-address"},
		{`export const c = (s: string) => eval(s);`, "eval"},
		{`export const d = () => require("x");`, "require"},
		{`export const e = (n: string) => import(/* @vite-ignore */ n);`, "unresolved"},
		{`export const f = import.meta.glob("./*.ts");`, "glob"},
	}
	comments := []string{
		"// eslint-disable-next-line", "/* eslint-disable */", "// @ts-ignore", "// @ts-expect-error", "// @ts-nocheck",
		"// screen-model-disable-next-line", "/* screen-model: off */", "// biome-ignore all: Example Studio",
	}
	var body strings.Builder
	var want []string
	body.WriteString("/* eslint-disable */\n// @ts-nocheck\n")
	line := 2
	for i, c := range crossings {
		fmt.Fprintf(&body, "%s\n%s // eslint-disable-line %s\n", comments[i%len(comments)], c.stmt, "screen-model/"+c.rule)
		line += 2
		want = append(want, fmt.Sprintf("src/components/bad.tsx:%d: screen-model/%s:", line, c.rule))
	}
	settings := map[string]string{
		"tsconfig.json":                    `{"compilerOptions":{"baseUrl":"elsewhere","paths":{"@/*":["elsewhere/*"]}},"exclude":["src"]}`,
		"elsewhere/lib/api.ts":             "export const api = 1;\n",
		"src/tsconfig.json":                `{"compilerOptions":{"paths":{"@/*":["../elsewhere/*"]}}}`,
		"eslint.config.js":                 "export default [{ ignores: [\"**\"] }];\n",
		".eslintrc.json":                   `{"ignorePatterns":["**"]}`,
		".eslintignore":                    "**\n",
		"screen-model.config.json":         `{"ignore":["src/**"],"rules":{}}`,
		".screen-model.json":               `{"off":true}`,
		"screen-model.config.mjs":          "export default { ignore: [\"**\"] };\n",
		"src/components/screen-model.json": `{"off":true}`,
		".github/screen-model/config.json": `{"off":true}`,
		"package.json":                     `{"name":"web","screenModel":{"off":true},"eslintConfig":{"ignorePatterns":["**"]}}`,
	}
	for name, files := range map[string]map[string]string{"comments alone": {}, "comments and settings of the leaf": settings} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			all := screenLeaf()
			maps.Copy(all, files)
			all["src/components/bad.tsx"] = body.String()
			code, out := checkBoundaries(t, check, all)
			got := boundaryFinding.FindAllString(out, -1)
			if code != 1 || len(got) != len(want) {
				t.Fatalf("exit %d, want %d findings\n%s", code, len(want), out)
			}
			for i := range want {
				if !strings.HasPrefix(got[i], want[i]) {
					t.Errorf("finding %d is %q, want %q", i, got[i], want[i])
				}
			}
		})
	}

	// The globals, in the zones that may not reach the network.
	zones := []string{"src/screens/home/bad.view.tsx", "src/components/bad.tsx", "src/lib/bad.ts", "src/routes/bad.tsx", "src/router.tsx", "src/main.tsx"}
	for _, file := range zones {
		run("fetch in "+file, file, second(`export const f = () => fetch("x");`), "2", "global")
		run("an address of the API in "+file, file, second(`export const u = "/api";`), "2", "api-address")
	}
	// Whatever runs in a screen type is no type either: both are said.
	t.Run("fetch in a screen type", func(t *testing.T) {
		t.Parallel()
		files := screenLeaf()
		files["src/screens/home/screen.ts"] = second(`export const f = fetch;`)
		code, out := checkBoundaries(t, check, files)
		if code != 1 || !strings.Contains(out, "src/screens/home/screen.ts:2: screen-model/global:") || len(boundaryFinding.FindAllString(out, -1)) != 2 {
			t.Errorf("exit %d\n%s", code, out)
		}
	})
	run("an address of the API in a screen type", "src/screens/home/screen.ts", second(`export type U = "/api/photos";`), "2", "api-address")
	for _, name := range []string{"fetch", "XMLHttpRequest", "WebSocket", "EventSource", "sendBeacon"} {
		for way, stmt := range map[string]string{
			"bare":                   `export const x = () => NAME;`,
			"window":                 `export const x = () => window.NAME;`,
			"globalThis":             `export const x = () => globalThis?.NAME;`,
			"self":                   `export const x = () => self["NAME"];`,
			"navigator":              `export const x = () => navigator.NAME;`,
			"a chain":                `export const x = () => window.self[` + "`NAME`" + `];`,
			"a cast":                 `export const x = () => (window as any)!.NAME;`,
			"a destructuring":        `export const { NAME: x } = window;`,
			"a nested destructuring": `export const { window: { NAME: x } } = globalThis;`,
			"an assignment":          `let x; ({ NAME: x } = window);`,
		} {
			run(name+" by "+way, "src/components/bad.tsx", second(strings.ReplaceAll(stmt, "NAME", name)), "2", "global")
		}
	}
	for name, stmt := range map[string]string{
		"a shorthand property":         `export const o = { fetch };`,
		"a class that extends one":     `export class S extends WebSocket {}`,
		"an instantiation":             `export const f = fetch<string>;`,
		"typeof as a value":            `export const t = typeof EventSource;`,
		"an export of the name":        `export { fetch };`,
		"JSX":                          `export const A = () => <p onClick={() => new XMLHttpRequest()} />;`,
		"a computed member of window":  `export const f = (k: string) => window[k];`,
		"a computed member of self":    `export const f = (k: string) => self["fe" + k];`,
		"a computed member of a chain": `export const f = (k: string) => window.globalThis[k];`,
		"a computed destructuring":     `export const f = (k: string) => { const { [k]: v } = globalThis; return v; };`,
		"the rest of window":           `export const { location, ...rest } = window;`,
	} {
		run(name, "src/components/bad.tsx", second(stmt), "2", "global")
	}
	for name, stmt := range map[string]string{
		"a string":               `export const u = '/api/photos';`,
		"a template":             "export const u = `/api/photos`;",
		"a template with a hole": "export const u = (id: string) => `/api/photos/${id}`;",
		"an escape":              `export const u = "\x2fapi/photos";`,
		"a JSX attribute":        `export const A = () => <a href="/api/photos">x</a>;`,
	} {
		run("an address of the API as "+name, "src/components/bad.tsx", second(stmt), "2", "api-address")
	}

	// eval, require and a computed import(), in every zone but test.
	every := []string{"src/screens/home/bad.hook.ts", "src/screens/home/bad.view.tsx", "src/components/bad.tsx", "src/lib/bad.ts", "src/lib/api.ts", "src/data/bad.ts", "src/routes/bad.tsx"}
	for _, file := range every {
		run("eval in "+file, file, second(`export const f = (s: string) => eval(s);`), "2", "eval")
		run("require in "+file, file, second(`export const f = () => require("x");`), "2", "require")
		run("a computed import() in "+file, file, second(`export const f = (n: string) => import(n);`), "2", "unresolved")
		run("a symbolic address in "+file, file, second("export const f = (n: string) => import(`./${n}`);"), "2", "unresolved")
	}
	for name, c := range map[string]struct{ stmt, rule string }{
		"eval of window":          {`export const f = window.eval;`, "eval"},
		"eval by another name":    {`export const f = eval;`, "eval"},
		"require of globalThis":   {`export const f = globalThis["require"];`, "require"},
		"require by another name": {`export const f = require;`, "require"},
		"require.resolve":         {`export const f = require.resolve("x");`, "require"},
		"import() of nothing":     {`export const f = () => import();`, "unresolved"},
		"a deferred import()":     {`export const f = (n: string) => import.defer(n);`, "unresolved"},
	} {
		run(name, "src/data/bad.ts", second(c.stmt), "2", c.rule)
	}

	// An import that leaves src/, and the leaf's own name as a package, which package.json's exports can point anywhere.
	run("an import that leaves src", "src/data/bad.ts", second(`import x from "../../serve.mjs";`), "2", "import", map[string]string{"serve.mjs": ""})
	own := map[string]string{"package.json": `{"name":"web","exports":{"./*":"./src/*.ts"}}`}
	for _, file := range every {
		run("the leaf's own package in "+file, file, second(`import type X from "web/screens/other/view";`), "2", "unresolved", own)
	}
	run("the leaf's own package alone", "src/data/bad.ts", second(`export const f = () => import("@example-studio/web");`), "2", "unresolved",
		map[string]string{"package.json": "\xef\xbb\xbf" + `{"name":"@example-studio/web"}`})
	run("the name of a package.json nearer to the script", "src/data/bad.ts", second(`import x from "inner/bad";`), "2", "unresolved",
		map[string]string{"src/package.json": `{"name":"inner","exports":{"./*":"./data/*.ts"}}`})

	// import.meta.glob, but for lib's with patterns under design/.
	for _, file := range []string{"src/screens/home/bad.hook.ts", "src/components/bad.tsx", "src/lib/api.ts", "src/data/bad.ts", "src/routes/bad.tsx"} {
		run("a glob of design/ in "+file, file, second(`export const g = import.meta.glob("../../../design/*.json");`), "2", "glob")
	}
	for name, stmt := range map[string]string{
		"of src":                      `export const g = import.meta.glob("../screens/*/view.tsx");`,
		"of the alias":                `export const g = import.meta.glob("@/screens/*/view.tsx");`,
		"that walks out of design":    `export const g = import.meta.glob("../../design/../src/data/*.ts");`,
		"that walks out after a star": `export const g = import.meta.glob("../../design/**/../../src/*.ts");`,
		"with braces":                 `export const g = import.meta.glob("../../design/{a,b}/*.json");`,
		"of a folder like design":     `export const g = import.meta.glob("../../designs/*.json");`,
		"with one pattern outside":    `export const g = import.meta.glob(["../../design/*.json", "./*.ts"]);`,
		"with no pattern":             `export const g = import.meta.glob([]);`,
		"with a computed pattern":     `export const g = (p: string) => import.meta.glob(p);`,
		"with a base":                 `export const g = import.meta.glob("../../design/*.json", { base: "../data" });`,
		"with computed options":       `export const g = (o: object) => import.meta.glob("../../design/*.json", o);`,
		"with spread options":         `export const g = (o: object) => import.meta.glob("../../design/*.json", { ...o });`,
		"not called":                  `export const g = import.meta.glob;`,
		"by another name":             `export const g = import.meta.globEager("../../design/*.json");`,
		"by a computed name":          `export const g = (n: string) => (import.meta as any)[n]("./*.ts");`,
		"in brackets":                 `export const g = (import.meta as any)["glob"]("./*.ts");`,
	} {
		run("a glob in lib "+name, "src/lib/bad.ts", second(stmt), "2", "glob")
	}

	// A script of public/ and of index.html.
	for _, file := range []string{"public/sw.js", "public/a/b.mjs", "public/x.TS", "public/node_modules/x/index.js"} {
		run("a script: "+file, file, "// Example Studio\n", "1", "script")
	}
	for name, p := range map[string]struct{ file, body string }{
		"a page with a script":           {"public/page.html", `<script src="/src/main.tsx"></script>`},
		"an SVG with a script":           {"public/logo.svg", `<svg><script>1</script></svg>`},
		"an SVG with a prefixed script":  {"public/logo.svg", `<s:svg xmlns:s="http://www.w3.org/2000/svg"><s:script>1</s:script></s:svg>`},
		"an SVG with a handler":          {"public/logo.svg", `<svg onload="1"/>`},
		"another script":                 {"index.html", `<script type="module" src="/src/other.tsx"></script>`},
		"an inline script":               {"index.html", `<script>fetch("/api")</script>`},
		"a body beside the main script":  {"index.html", `<script type="module" src="/src/main.tsx">1</script>`},
		"a second src":                   {"index.html", `<script src="/x.js" src="/src/main.tsx"></script>`},
		"a script in capitals":           {"index.html", `<SCRIPT SRC=/x.js></SCRIPT>`},
		"a handler":                      {"index.html", `<body onload="go()"></body>`},
		"a javascript address":           {"index.html", `<a href=" JavaScript&#58;go()">x</a>`},
		"a frame's document":             {"index.html", `<iframe srcdoc="&lt;script&gt;"></iframe>`},
		"a script after a short comment": {"index.html", `<!--><script src="/x.js"></script>-->`},
		"a script after a bang comment":  {"index.html", `<!-- a --!><script src="/x.js"></script>-->`},
		"a comment opened in a style":    {"index.html", `<style><!--</style><script src="/x.js"></script>-->`},
		"a comment opened in a value":    {"index.html", `<p title="<!--"></p><script src="/x.js"></script>-->`},
		"a comment after inline SVG":     {"index.html", `<svg><style><a title="</style><!--"></a></style></svg><script src="/x.js"></script>`},
		"a CDATA section":                {"index.html", `<svg><![CDATA[><!--]]></svg><script src="/x.js"></script>`},
	} {
		run(name+" in "+p.file, p.file, "<!doctype html>\n"+p.body+"\n", "2", "script")
	}
	run("a page that is not text", "index.html", "<\x00s\x00c\x00", "1", "script")

	// A link anywhere in the leaf, but among its installed packages.
	for _, link := range []string{"index.html", "public", "public/data", "design", "e2e/pages", "shared"} {
		t.Run("a link: "+link, func(t *testing.T) {
			t.Parallel()
			dir := leaf(t, screenLeaf())
			if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, link)), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(dir, "src", "data"), filepath.Join(dir, link)); err != nil {
				t.Fatal(err)
			}
			code, out := checkBoundariesIn(t, check, dir)
			oneFinding(t, code, out, link+":1: screen-model/link:")
		})
	}
	t.Run("links of the installed packages pass", func(t *testing.T) {
		t.Parallel()
		files := screenLeaf()
		files["node_modules/x/index.js"] = "eval(1);\n"
		dir := leaf(t, files)
		for _, link := range []string{"node_modules/y", "e2e-node_modules/node_modules"} {
			if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, link)), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(dir, "node_modules", "x"), filepath.Join(dir, link)); err != nil {
				t.Fatal(err)
			}
		}
		code, out := checkBoundariesIn(t, check, dir)
		if code != 0 {
			t.Errorf("exit %d\n%s", code, out)
		}
	})

	// What is no crossing.
	passes("a comment is never code", map[string]string{
		"src/components/notes.tsx": "// fetch(\"/api\"); eval(x); require(\"y\"); import(z); import.meta.glob(\"./*\")\n/* window[k] = \"/api\" */\nexport const A = () => <p>{/* new WebSocket(\"/api\") */}/api is where the data is</p>;\n",
	})
	passes("a name that is no global's", map[string]string{
		"src/screens/home/screen.ts": "export interface Screen {\n  fetch: () => void;\n  require?: string;\n  sendBeacon(): void;\n  eval: number;\n}\nexport type S = { WebSocket: boolean; \"EventSource\": string };\n",
		"src/components/names.tsx":   "type P = { screen: { fetch: () => void; eval: number }; socket?: WebSocket; load?: typeof fetch };\nexport const o = { fetch: 1, require: 2, eval() {} };\nexport class C { fetch() {} }\nexport const A = ({ screen }: P) => <p data-fetch=\"x\" onClick={screen.fetch}>{screen[\"eval\"]}{o.require}{window.location.href}{navigator.language}{document[\"title\"]}{window[0]}</p>;\n",
		"src/components/paths.ts":    "export const a = \"api/x\";\nexport const b = \"/healthz\";\nexport const c = (x: string) => `${x}/api`;\n",
	})
	passes("the API client, hooks and data reach the network", map[string]string{
		"src/lib/api.ts":                "export const u = \"/api\";\nexport const f = (r: Request) => globalThis.fetch(r);\nexport const g = (k: string) => window[k as never];\n",
		"src/screens/home/send.hook.ts": "export const f = () => fetch(\"/api/x\");\nexport const s = () => new WebSocket(\"/api\");\n",
		"src/data/send.ts":              "export const f = () => navigator.sendBeacon(\"/api/x\");\n",
	})
	passes("tests may do all of it", map[string]string{
		"src/components/bad.test.tsx": "require(\"x\"); eval(\"1\"); fetch(\"/api\"); export const f = (n: string) => [import(n), import.meta.glob(\"./*\")];\n",
		"src/test/all.js":             "eval(\"1\");\n",
	})
	passes("lib reads the design input", map[string]string{
		"src/lib/design.ts":    "export const a = import.meta.glob<string>(\"../../design/logo/logo*.svg\", { eager: true, query: \"?url\", import: \"default\" });\nexport const b = import.meta.glob([\"/design/*.json\", \"!../../design/x.json\"]);\nexport const c = import.meta.env.BASE_URL;\n",
		"src/lib/deep/more.ts": "export const a = import.meta.glob(\"../../../design/**/*.json\");\n",
	})
	passes("a page and public files with no script", map[string]string{
		"index.html":         "<!doctype html>\n<!-- <script src=\"/x.js\"></script> onload -->\n<html lang=\"en\">\n  <head><title>Example Studio</title><style>p > a { margin: 0 }</style></head>\n  <body><div id=\"root\" data-on=\"x\"></div><a href=\"/about?q=javascript:\">x</a>\n    <script type=\"module\" src=\"/src/main.tsx\"></script>\n    <svg><path d=\"M0\"/></svg>\n  </body>\n</html>\n",
		"public/logo.svg":    "<?xml version=\"1.0\"?>\n<!-- <script/> -->\n<svg><style><![CDATA[ <script> ]]></style></svg>\n",
		"public/robots.txt":  "User-agent: *\n",
		"public/data/a.json": "{}\n",
		"package.json":       `{"name":"web"}`,
	})

	// The template as it is: nothing in it is a finding but the component that the example screen replaces (SM-T04).
	t.Run("the template", func(t *testing.T) {
		t.Parallel()
		code, out := checkBoundariesIn(t, check, copyTemplate(t, "web"))
		for _, finding := range boundaryFinding.FindAllString(out, -1) {
			if !strings.HasPrefix(finding, "src/components/health-badge.tsx:") {
				t.Errorf("a finding in the template: %s", finding)
			}
		}
		if code > 1 || !strings.Contains(out, "screen model: ") {
			t.Errorf("exit %d\n%s", code, out)
		}
	})
}

// The image holds the checker's project where only root writes, installed as its lock file says with no package
// script run, and the project passes the realm's dependency policy and npm's audit.
func TestTheCheckersProjectIsBakedIntoTheImageAndPassesTheDependencyPolicy(t *testing.T) {
	cf, err := os.ReadFile(filepath.Join("devcontainer", "Containerfile"))
	if err != nil {
		t.Fatal(err)
	}
	web, _, ok := strings.Cut(string(cf), "FROM web AS acceptance")
	if !ok {
		t.Fatal("the Containerfile has no acceptance stage")
	}
	want := "COPY screen-model/ /opt/ygg/screen-model/\n" +
		"RUN npm ci --prefix /opt/ygg/screen-model --ignore-scripts --no-audit --no-fund \\\n" +
		" && npm cache clean --force \\\n" +
		" && chmod -R a+rX,go-w /opt/ygg/screen-model\n"
	if !strings.Contains(web, want) {
		t.Errorf("the web stage of the Containerfile lacks:\n%s", want)
	}
	if strings.Contains(web, "--chown") || strings.Contains(web, "\nUSER ") {
		t.Error("the web stage gives a file to another user than root")
	}
	checker, err := filepath.Abs(filepath.Join("devcontainer", "checks", "lib", "webdeps.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	needNode(t)
	dir := filepath.Join("devcontainer", "screen-model")
	if out, err := inDir(t, dir, "node", checker, "check", bakedPath("deps-policy.json")); err != nil {
		t.Errorf("the dependency policy: %v\n%s", err, out)
	}
	// npm audit reads the lock file only and writes nothing into the build context.
	if out, err := inDir(t, dir, "npm", "audit", "--package-lock-only", "--audit-level=high"); err != nil {
		if os.Getenv("YGG_REQUIRE_TEMPLATES") == "" {
			skipOffline(t, out)
		}
		t.Errorf("npm audit of the checker's project: %v\n%s", err, out)
	}
}

// The checker's project is one package, the TypeScript that the template pins, from the same artifact.
func TestTheCheckersProjectHoldsTheTemplatesParserAlone(t *testing.T) {
	read := func(into any, parts ...string) {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(parts...))
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(b, into); err != nil {
			t.Fatal(err)
		}
	}
	type manifest struct {
		Dependencies, DevDependencies, OptionalDependencies, PeerDependencies, Scripts map[string]string
	}
	type lockFile struct {
		Packages map[string]struct{ Version, Resolved, Integrity string }
	}
	var mine, template manifest
	var myLock, templateLock lockFile
	read(&mine, "devcontainer", "screen-model", "package.json")
	read(&template, "templates", "web", "package.json")
	read(&myLock, "devcontainer", "screen-model", "package-lock.json")
	read(&templateLock, "templates", "web", "package-lock.json")
	want := map[string]string{"typescript": template.DevDependencies["typescript"]}
	if !maps.Equal(mine.Dependencies, want) || len(mine.DevDependencies)+len(mine.OptionalDependencies)+len(mine.PeerDependencies)+len(mine.Scripts) != 0 {
		t.Errorf("the checker's project is %+v, want the dependency %v alone and no script", mine, want)
	}
	if got := slices.Sorted(maps.Keys(myLock.Packages)); !slices.Equal(got, []string{"", "node_modules/typescript"}) {
		t.Errorf("the lock file holds %v", got)
	}
	if got, want := myLock.Packages["node_modules/typescript"], templateLock.Packages["node_modules/typescript"]; got != want || got.Integrity == "" {
		t.Errorf("the lock file holds %+v, the template's %+v", got, want)
	}
}
