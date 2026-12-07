package midgard

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The layout in the realm (change 2026-12-07-ui-design-quality, UI-Q07): the template offers the four layout classes
// of the design input's reference stylesheet (ds-page, ds-stack, ds-row, ds-grid), with data-gap for each step of the
// spacing scale and the rhythm of plain content in a page, from the same tokens and with the same rules; a checkbox in
// a field keeps its size; and the logo a screen shows is the file of the mode.

var (
	cssComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	cssRule    = regexp.MustCompile(`([^{}]+)\{([^{}]*)\}`)
	layoutName = regexp.MustCompile(`\.ds-(page|stack|row|grid)\b`)
	gapRule    = regexp.MustCompile(`\[data-gap="(\d+)"\]`)
)

// oneSpace writes a selector or a declaration with one space wherever it has any, so that a rule written over several
// lines and the same rule on one line compare equal.
func oneSpace(s string) string { return strings.Join(strings.Fields(s), " ") }

// layoutRules are the rules of a stylesheet that name a layout class, outside any at-rule: each selector with its
// declarations.
func layoutRules(css string) map[string][]string {
	rules := map[string][]string{}
	for _, m := range cssRule.FindAllStringSubmatch(cssComment.ReplaceAllString(css, ""), -1) {
		selector := oneSpace(m[1])
		if !layoutName.MatchString(selector) {
			continue
		}
		for _, d := range strings.Split(m[2], ";") {
			if d = oneSpace(d); d != "" {
				rules[selector] = append(rules[selector], d)
			}
		}
	}
	return rules
}

// The template's stylesheet is a translation of the reference's, not a copy (a button is .ui-button there), so the
// layout rules are compared rule by rule: every layout rule of each fixture's reference/components.css, which the
// brand tools wrote, is in the template with every declaration. data-gap is the one rule the brand tools write for
// each step of a company's scale: theme.mjs writes it, from the same tokens, into the layer of the recipes.
func TestTheTemplateHoldsTheLayoutRulesOfTheReference(t *testing.T) {
	t.Parallel()
	needNode(t)
	recipes, err := os.ReadFile(filepath.Join("templates", "web", "src", "components", "ui", "recipes.css"))
	if err != nil {
		t.Fatal(err)
	}
	mine := layoutRules(string(recipes))
	for _, input := range designInputs {
		theirs := layoutRules(readInput(t, input, "reference/components.css"))
		for _, class := range []string{".ds-page", ".ds-stack", ".ds-row", ".ds-grid", `.ds-page[data-width="narrow"]`} {
			if len(theirs[class]) == 0 {
				t.Fatalf("%s: reference/components.css has no rule %s; make the fixture's reference again with the brand tools", input, class)
			}
		}
		dir := t.TempDir()
		addDesign(t, dir, input)
		if out, err := theme(t, dir); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		generated := themeCSS(t, dir)
		layer, _, _ := strings.Cut(afterCut(generated, "@layer components {"), "\n}")
		steps := 0
		for selector, declarations := range theirs {
			if gapRule.MatchString(selector) {
				steps++
				if rule := selector + " { " + strings.Join(declarations, "; ") + "; }"; !strings.Contains(oneSpace(layer), rule) {
					t.Errorf("%s: the theme lacks, in the components layer, the reference's rule %s", input, rule)
				}
				continue
			}
			// The one name the template translates: a button.
			selector = strings.ReplaceAll(selector, ".ds-btn", ".ui-button")
			for _, d := range declarations {
				if !slices.Contains(mine[selector], d) {
					t.Errorf("%s: recipes.css lacks %q in the rule %s (it has %q)", input, d, selector, mine[selector])
				}
			}
		}
		if scale := len(loadDesignTokens(t, input).Space); steps != scale || strings.Count(generated, "[data-gap=") != scale {
			t.Errorf("%s: the scale has %d steps; the reference has %d data-gap rules and the theme %d", input, scale, steps, strings.Count(generated, "[data-gap="))
		}
	}
	// The layout sets no colour, face, weight or size of text, and names the spacing scale and the target only.
	for selector, declarations := range mine {
		for _, d := range declarations {
			property, value, _ := strings.Cut(d, ":")
			if regexp.MustCompile(`color|background|font`).MatchString(property) {
				t.Errorf("recipes.css: the layout rule %s sets %s", selector, property)
			}
			for _, v := range regexp.MustCompile(`var\((--[a-z0-9-]+)`).FindAllStringSubmatch(value, -1) {
				if !regexp.MustCompile(`^--(space-\d+|target)$`).MatchString(v[1]) {
					t.Errorf("recipes.css: the layout rule %s names %s", selector, v[1])
				}
			}
		}
	}
}

func afterCut(s, sep string) string {
	_, after, _ := strings.Cut(s, sep)
	return after
}

// layoutProbe puts the same content, laid out with the layout classes only, into the built product's page and into the
// design input's reference page, and reads how each part of it is laid out, at a phone's and a desktop's width. On the
// product's /styleguide it also reads the checkbox and the radio button in a field beside bare ones, and which picture
// the logo and the mark show for the reader's mode and for a mode the page sets.
const layoutProbe = `import { chromium } from "@playwright/test";
let browser;
try {
  browser = await chromium.launch();
} catch (e) {
  console.error(String(e));
  process.exit(3);
}
const steps = Number(process.env.STEPS);
const long = "Example Studio makes pictures of people at work, and this sentence is long enough to need more than one line on a wide screen, so that its width can be measured there.";
let sample = '<div class="ds-page" data-probe="page">'
  + '<section data-probe="plain"><h2>Example Studio</h2><p data-probe="para">' + long + '</p><ul data-probe="list"><li data-probe="item">One</li><li>Two</li></ul>'
  + '<ol data-probe="steps"><li>One</li></ol><figure data-probe="figure"><span>A picture</span><figcaption>A caption</figcaption></figure>'
  + '<div data-probe="block"><p>First</p><p data-probe="second">Second</p></div>'
  + '<div data-probe="pressed"><a href="#a">One</a><a href="#a" data-probe="next-link">Two</a></div>'
  + '<div style="width: 200px"><input data-probe="control" size="80"></div></section>'
  + '<section data-probe="next"><h2>Prices</h2></section>'
  + '<div class="ds-stack" data-probe="stack"><p>First</p><p>Second</p><a href="#a" data-probe="stack-link">A link</a></div>'
  + '<div class="ds-row" data-probe="row"><a href="#a" data-probe="alone">Log in</a><span>Beside</span></div>'
  + '<div class="ds-grid" data-probe="grid"><div>One</div><div>Two</div><div>Three</div></div>'
  + '<ul class="ds-row" data-probe="list-row"><li>One</li></ul>'
  + '</div><div class="ds-page" data-width="narrow" data-probe="narrow"><p>A page of fields.</p></div>';
for (const c of ["stack", "row", "grid"]) for (let n = 1; n <= steps; n++) sample += '<div class="ds-' + c + '" data-gap="' + n + '" data-probe="' + c + '-' + n + '"></div>';
// How a part is laid out. A reset may count a box's padding inside its width or outside it (box-sizing), which moves
// nothing where no width is set: the width read is the box's own, as it is drawn.
const names = ["display", "max-width", "min-width", "min-height", "padding-top", "padding-right", "padding-bottom",
  "padding-left", "margin-top", "margin-right", "margin-bottom", "margin-left", "row-gap", "column-gap", "flex-wrap", "align-items",
  "align-content", "justify-self", "justify-items", "grid-template-columns", "list-style-type"];
// A page and a control set their own box-sizing. A bare control keeps the padding its page gives it: only what the
// layout sets on it is read.
const only = { page: [...names, "box-sizing"], narrow: [...names, "box-sizing"], control: ["box-sizing", "max-width", "min-width"] };
const laid = (page) => page.evaluate(async ([sample, names, only]) => {
  document.body.insertAdjacentHTML("beforeend", sample);
  await document.fonts.ready;
  const out = {};
  for (const el of document.querySelectorAll("[data-probe]")) {
    const s = getComputedStyle(el);
    const read = Object.fromEntries((only[el.dataset.probe] ?? names).map((n) => [n, s.getPropertyValue(n)]));
    // "auto" is how a flex or grid item says it has no minimum.
    for (const n of ["min-width", "min-height"]) if (read[n] === "auto") read[n] = "0px";
    read.width = Math.round(el.getBoundingClientRect().width * 100) / 100 + "px";
    out[el.dataset.probe] = read;
  }
  return out;
}, [sample, names, only]);
const box = (l) => l.evaluate((el) => { const b = el.getBoundingClientRect(); return [b.left, b.top, b.right, b.bottom]; });
const out = { laid: {}, boxes: {}, pictures: {}, errors: [] };
for (const width of [390, 1280]) {
  const context = await browser.newContext({ viewport: { width, height: 900 } });
  const product = await context.newPage();
  product.on("pageerror", (e) => out.errors.push(String(e)));
  await product.goto(process.env.APP + "styleguide");
  await product.getByRole("heading", { name: "Styleguide" }).waitFor();
  const reference = await context.newPage();
  await reference.goto(process.env.REFERENCE);
  out.laid[width] = { product: await laid(product), reference: await laid(reference) };
  if (width === 390) {
    await product.evaluate(() => document.body.insertAdjacentHTML("beforeend", '<p><input type="checkbox" id="bare-checkbox"><input type="radio" id="bare-radio"></p>'));
    for (const type of ["checkbox", "radio"]) {
      const field = product.locator('[data-component="field"]:has(> [type="' + type + '"])');
      out.boxes[type] = { field: await box(field), control: await box(field.locator("input")), label: await box(field.locator("label")), bare: await box(product.locator("#bare-" + type)) };
    }
  }
  await context.close();
}
// The picture a part of the page shows: the text of the file its one visible image loads.
const shown = (page, part) => page.evaluate(async (part) => {
  const seen = [...document.querySelectorAll(part + " img")].filter((i) => i.checkVisibility());
  return seen.length === 1 ? await (await fetch(seen[0].currentSrc)).text() : "shown: " + seen.length;
}, part);
for (const scheme of ["light", "dark"]) {
  const context = await browser.newContext({ colorScheme: scheme, viewport: { width: 1280, height: 900 } });
  const page = await context.newPage();
  await page.goto(process.env.APP + "styleguide");
  await page.getByRole("heading", { name: "Styleguide" }).waitFor();
  for (const set of ["", "light", "dark"]) {
    await page.evaluate((set) => { if (set) document.documentElement.dataset.theme = set; else delete document.documentElement.dataset.theme; }, set);
    out.pictures[scheme + "/" + set] = {
      navigation: await shown(page, '[data-component="navigation"][data-variant="left"][data-state="default"]'),
      logo: await shown(page, 'section[aria-label="Logo"] [data-part="logo"]'),
      mark: await shown(page, 'section[aria-label="Logo"] [data-part="mark"]'),
    };
  }
  await context.close();
}
await browser.close();
console.log(JSON.stringify(out));
`

type seenLayout struct {
	Laid     map[string]map[string]map[string]map[string]string
	Boxes    map[string]map[string][4]float64
	Pictures map[string]map[string]string
	Errors   []string
}

// samePicture writes an SVG as the build may have written it into the bundle: one kind of quote, and no space that
// says nothing.
func samePicture(svg string) string {
	svg = strings.ReplaceAll(svg, `"`, `'`)
	svg = regexp.MustCompile(`>\s+<`).ReplaceAllString(svg, "><")
	return oneSpace(svg)
}

// The built product in a real browser, beside the reference page of its design input: the same content in the layout
// classes is laid out the same in both, and from the tokens; a checkbox in a field keeps its size; and the logo is the
// file of the mode. It needs the Chromium of the template's Playwright and skips without it.
func TestTheLayoutAndTheLogoOfTheModeInABrowser(t *testing.T) {
	t.Parallel()
	for _, input := range designInputs {
		t.Run(filepath.Base(input), func(t *testing.T) {
			tok := loadDesignTokens(t, input)
			dir := scaffolded(t, input)
			reference, err := filepath.Abs(filepath.Join(input, "reference", "playground.html"))
			if err != nil {
				t.Fatal(err)
			}
			var got seenLayout
			probePage(t, dir, served(t, dir), layoutProbe, []string{"REFERENCE=file://" + reference, "STEPS=" + strconv.Itoa(len(tok.Space))}, &got)
			if len(got.Errors) != 0 {
				t.Errorf("page errors: %v", got.Errors)
			}
			px := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) + "px" }
			step := func(n int) string { return px(tok.Space[n-1]) }
			for width, sides := range got.Laid {
				mine, theirs := sides["product"], sides["reference"]
				if len(mine) < 16+3*len(tok.Space) {
					t.Fatalf("at %spx the probe read %d parts", width, len(mine))
				}
				for part, style := range mine {
					for name, value := range style {
						if other := theirs[part][name]; value != other {
							t.Errorf("at %spx, %s: %s is %q; the reference lays it out with %q", width, part, name, value, other)
						}
					}
				}
				// From the tokens: the page's padding, each default gap, each step of data-gap, and the rhythm of plain content.
				for _, c := range []struct{ part, name, want string }{
					{"page", "padding-top", step(5)}, {"page", "padding-left", step(4)}, {"page", "padding-right", step(4)}, {"page", "padding-bottom", step(6)},
					{"page", "max-width", "1152px"}, {"page", "box-sizing", "border-box"}, {"narrow", "max-width", "480px"}, {"narrow", "padding-left", step(4)},
					{"stack", "display", "grid"}, {"stack", "row-gap", step(3)}, {"stack-link", "justify-self", "start"},
					{"row", "display", "flex"}, {"row", "flex-wrap", "wrap"}, {"row", "column-gap", step(3)}, {"row", "row-gap", step(3)},
					{"alone", "min-height", px(tok.Target)}, {"alone", "display", "flex"},
					{"grid", "display", "grid"}, {"grid", "column-gap", step(4)}, {"grid", "row-gap", step(4)},
					{"next", "margin-top", step(6)}, {"second", "margin-top", step(3)}, {"next-link", "margin-left", step(3)},
					{"list", "display", "grid"}, {"list", "row-gap", step(1)}, {"list", "padding-left", step(4)}, {"list", "list-style-type", "disc"},
					{"steps", "list-style-type", "decimal"}, {"list-row", "list-style-type", "none"}, {"list-row", "padding-left", "0px"},
					{"figure", "display", "grid"}, {"figure", "row-gap", step(1)}, {"control", "max-width", "100%"}, {"control", "min-width", "0px"}, {"control", "box-sizing", "border-box"}, {"control", "width", "200px"},
				} {
					if got := mine[c.part][c.name]; got != c.want {
						t.Errorf("at %spx, %s: %s is %q, want %s", width, c.part, c.name, got, c.want)
					}
				}
				for _, class := range []string{"stack", "row", "grid"} {
					for n := range tok.Space {
						part := class + "-" + strconv.Itoa(n+1)
						if mine[part]["row-gap"] != step(n+1) || mine[part]["column-gap"] != step(n+1) {
							t.Errorf("at %spx, ds-%s with data-gap %d has the gaps %q and %q, want %s", width, class, n+1, mine[part]["row-gap"], mine[part]["column-gap"], step(n+1))
						}
					}
				}
				// Equal columns side by side on a desktop, and one below the other on a phone. A column with nothing in it
				// is 0px wide.
				columns := slices.DeleteFunc(strings.Fields(mine["grid"]["grid-template-columns"]), func(c string) bool { return c == "0px" })
				if len(columns) != map[string]int{"390": 1, "1280": 3}[width] || len(slices.Compact(slices.Clone(columns))) != 1 {
					t.Errorf("at %spx the grid has the columns %q", width, mine["grid"]["grid-template-columns"])
				}
			}
			// A checkbox or a radio button in a field keeps its own size, beside its label, in a row a finger can press.
			for _, kind := range []string{"checkbox", "radio"} {
				b := got.Boxes[kind]
				control, bare, label, field := b["control"], b["bare"], b["label"], b["field"]
				if w, h := control[2]-control[0], control[3]-control[1]; w <= 0 || w != bare[2]-bare[0] || h != bare[3]-bare[1] {
					t.Errorf("the %s in a field is %v by %v; a bare one is %v by %v", kind, w, h, bare[2]-bare[0], bare[3]-bare[1])
				}
				if label[0] < control[2] || label[1] >= control[3] || label[3] <= control[1] {
					t.Errorf("the label of the %s is at %v and its control at %v: the label is beside it", kind, label, control)
				}
				if field[3]-field[1] < tok.Target {
					t.Errorf("the row of the %s is %v high, under the target %v", kind, field[3]-field[1], tok.Target)
				}
			}
			// The logo, and the mark of a company that has one, are the file of the mode: the reader's, or the one the
			// page sets. A company with no mark shows its logo.
			file := func(name string) string { return samePicture(readInput(t, input, "logo/"+name)) }
			mark := "mark"
			if _, err := os.Stat(filepath.Join(input, "logo", "mark.svg")); err != nil {
				mark = "logo"
			}
			if len(got.Pictures) != 6 {
				t.Fatalf("the probe saw the logo in %d modes", len(got.Pictures))
			}
			for key, seen := range got.Pictures {
				scheme, set, _ := strings.Cut(key, "/")
				dark := ""
				if set == "dark" || set == "" && scheme == "dark" {
					dark = "-dark"
				}
				for part, name := range map[string]string{"navigation": "logo", "logo": "logo", "mark": mark} {
					if samePicture(seen[part]) != file(name+dark+".svg") {
						t.Errorf("reader %s, data-theme %q: the %s shows %.120q, want logo/%s%s.svg", scheme, set, part, seen[part], name, dark)
					}
				}
			}
			if file("logo.svg") == file("logo-dark.svg") {
				t.Error("the fixture's two logos are the same picture")
			}
		})
	}
}
