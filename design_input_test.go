package midgard

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The fixture design inputs: a made-up company's identity folder, in the shape the brand tools spec's token
// contract (§5.5) and reference (§5.8) give it. The second one differs in colours, roles and variants, so a test
// can prove that a product follows its input.
var designInputs = []string{"testdata/design-input", "testdata/design-input-alt"}

type designTokens struct {
	Light map[string]string `json:"light"`
	Dark  map[string]string `json:"dark"`
	Type  struct {
		Fonts map[string]struct {
			Family  string `json:"family"`
			Weights []int  `json:"weights"`
			Weight  int    `json:"weight"`
			Strong  int    `json:"strong"`
			Files   string `json:"files"`
			Licence string `json:"licence"`
		} `json:"fonts"`
		Scale struct {
			Sizes map[string]float64 `json:"sizes"`
		} `json:"scale"`
	} `json:"type"`
	Space       []float64          `json:"space"`
	Radius      map[string]float64 `json:"radius"`
	Elevation   map[string]string  `json:"elevation"`
	Motion      map[string]any     `json:"motion"`
	Focus       map[string]any     `json:"focus"`
	Target      float64            `json:"target"`
	Breakpoints []float64          `json:"breakpoints"`
	Components  map[string]string  `json:"components"`
}

func readInput(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
	if err != nil {
		t.Fatalf("%v", err)
	}
	return string(b)
}

func loadDesignTokens(t *testing.T, dir string) designTokens {
	t.Helper()
	var tok designTokens
	if err := json.Unmarshal([]byte(readInput(t, dir, "tokens.json")), &tok); err != nil {
		t.Fatalf("%s/tokens.json: %v", dir, err)
	}
	return tok
}

func TestDesignInputHoldsTheTokenContract(t *testing.T) {
	t.Parallel()
	hex := regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
	for _, dir := range designInputs {
		tok := loadDesignTokens(t, dir)
		css := readInput(t, dir, "tokens.css")
		for mode, palette := range map[string]map[string]string{"light": tok.Light, "dark": tok.Dark} {
			for _, k := range []string{"bg", "surface", "border", "text", "muted", "accent", "accent-text", "on-accent", "ok", "warn", "crit"} {
				if !hex.MatchString(palette[k]) {
					t.Errorf("%s: %s.%s = %q, want #RRGGBB", dir, mode, k, palette[k])
				} else if !strings.Contains(css, "--color-"+k+": "+palette[k]+";") {
					t.Errorf("%s: tokens.css does not set --color-%s to the %s value %s", dir, k, mode, palette[k])
				}
			}
		}
		for _, role := range []string{"wordmark", "display", "heading", "body", "ui"} {
			f := tok.Type.Fonts[role]
			if f.Family == "" || f.Files == "" || f.Licence == "" || f.Weight == 0 || f.Strong < f.Weight || len(f.Weights) == 0 {
				t.Errorf("%s: type.fonts.%s is not complete: %+v", dir, role, f)
				continue
			}
			folder := filepath.Join(dir, filepath.FromSlash(f.Files))
			faces, _ := filepath.Glob(filepath.Join(folder, "*.ttf"))
			if _, err := os.Stat(filepath.Join(folder, "OFL.txt")); err != nil || len(faces) == 0 {
				t.Errorf("%s: %s needs a font file and its licence in %s", dir, role, f.Files)
			}
			if !strings.Contains(css, `--font-`+role+`: "`+f.Family+`"`) {
				t.Errorf("%s: tokens.css does not set --font-%s to %s", dir, role, f.Family)
			}
		}
		for _, size := range []string{"small", "body", "h3", "h2", "h1", "display"} {
			if tok.Type.Scale.Sizes[size] <= 0 {
				t.Errorf("%s: type.scale.sizes.%s is missing", dir, size)
			}
		}
		for _, r := range []string{"sm", "md", "lg", "button"} {
			if _, ok := tok.Radius[r]; !ok {
				t.Errorf("%s: radius.%s is missing", dir, r)
			}
		}
		if len(tok.Space) == 0 || tok.Elevation["card"] == "" || tok.Elevation["overlay"] == "" || len(tok.Motion) == 0 || len(tok.Focus) == 0 || tok.Target < 24 || len(tok.Breakpoints) == 0 {
			t.Errorf("%s: a foundation is missing", dir)
		}
		for _, c := range []string{"button", "link", "card", "message", "nav", "image", "icons"} {
			if tok.Components[c] == "" {
				t.Errorf("%s: components.%s is not chosen", dir, c)
			}
		}
	}
}

func TestDesignInputIsWholeAndSelfContained(t *testing.T) {
	t.Parallel()
	url := regexp.MustCompile(`url\("?([^")]+)"?\)`)
	for _, dir := range designInputs {
		faces := url.FindAllStringSubmatch(readInput(t, dir, "fonts.css"), -1)
		if len(faces) == 0 {
			t.Errorf("%s: fonts.css names no font file", dir)
		}
		for _, m := range faces {
			if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(m[1]))); err != nil {
				t.Errorf("%s: fonts.css names %s: %v", dir, m[1], err)
			}
		}
		for _, logo := range []string{"logo/logo.svg", "logo/logo-dark.svg"} {
			if !strings.Contains(readInput(t, dir, logo), "<svg") {
				t.Errorf("%s: %s is not an SVG", dir, logo)
			}
		}
		components := readInput(t, dir, "reference/components.css")
		for _, class := range []string{".ds-btn", ".ds-link", ".ds-field", ".ds-card", ".ds-message", ".ds-nav", ".ds-image", ".ds-icon",
			".ds-page", ".ds-stack", ".ds-row", ".ds-grid"} {
			if !strings.Contains(components, class) {
				t.Errorf("%s: reference/components.css has no %s", dir, class)
			}
		}
		// data-gap takes each step of the input's spacing scale, and the reference page is laid out with the classes.
		for n := range loadDesignTokens(t, dir).Space {
			if rule := `[data-gap="` + strconv.Itoa(n+1) + `"] { gap: var(--space-` + strconv.Itoa(n+1) + `); }`; !strings.Contains(components, rule) {
				t.Errorf("%s: reference/components.css has no %s", dir, rule)
			}
		}
		if !strings.Contains(readInput(t, dir, "reference/playground.html"), `<main class="ds-page">`) {
			t.Errorf("%s: reference/playground.html is not laid out in a ds-page", dir)
		}
		page := readInput(t, dir, "reference/playground.html")
		if regexp.MustCompile(`(?i)(src|href)="https?:|url\("?https?:`).MatchString(page) {
			t.Errorf("%s: reference/playground.html loads from the network", dir)
		}
		for _, mode := range []string{"light", "dark"} {
			for _, width := range []string{"390", "820", "1280"} {
				shot := "reference/screenshots/" + mode + "-" + width + ".png"
				if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(shot))); err != nil {
					t.Errorf("%s: %v", dir, err)
				}
			}
		}
	}
}

// A company may have no mark (the small square form of its logo): the first fixture has one, in the file of each
// mode, and the second has none. The file of dark mode is the light file's name with -dark before .svg.
func TestOnlyTheFirstDesignInputHasAMark(t *testing.T) {
	t.Parallel()
	for _, mark := range []string{"logo/mark.svg", "logo/mark-dark.svg"} {
		if !strings.Contains(readInput(t, designInputs[0], mark), "<svg") {
			t.Errorf("%s: %s is not an SVG", designInputs[0], mark)
		}
		if _, err := os.Stat(filepath.Join(designInputs[1], filepath.FromSlash(mark))); err == nil {
			t.Errorf("%s has %s; it is the fixture of a company with no mark", designInputs[1], mark)
		}
	}
	if readInput(t, designInputs[0], "logo/mark.svg") == readInput(t, designInputs[0], "logo/mark-dark.svg") {
		t.Errorf("%s: the mark is the same picture in both modes", designInputs[0])
	}
}

// iconList is the minimum list of a company's icon set (brand tools spec §5.10; gungnir schema.IconNames).
var iconList = []string{"check", "lock", "sun", "moon", "heart", "trash", "pencil", "upload", "download", "eye", "eye-off",
	"search", "menu", "close", "plus", "chevron-left", "chevron-right", "chevron-down", "user", "settings", "image",
	"link", "share", "calendar", "star", "alert", "info", "minus", "fit", "monitor", "pause", "file"}

// A company may have chosen no icon set yet (Asgard's step 6f): the first fixture has one, and the second has none
// (B-399). tokens.json and the reference page agree, as Asgard writes them: with a set, tokens.json's icons names it,
// icons/ holds the list and the set's licence, and the reference page shows the company's icons by name; with none,
// icons is null, there is no icons/, and the page shows a drawn star in each variant. Odin refuses a design input
// where the two disagree.
func TestOnlyTheFirstDesignInputHasAnIconSet(t *testing.T) {
	t.Parallel()
	type set struct {
		Icons *struct {
			Set, Path, Version, Style, Files, Licence, Source string
		} `json:"icons"`
		Components map[string]string `json:"components"`
	}
	read := func(dir string) set {
		var s set
		if err := json.Unmarshal([]byte(readInput(t, dir, "tokens.json")), &s); err != nil {
			t.Fatalf("%s/tokens.json: %v", dir, err)
		}
		return s
	}
	first, second := designInputs[0], designInputs[1]
	s := read(first)
	if s.Icons == nil || s.Icons.Set == "" || s.Icons.Files != "icons" || s.Icons.Licence == "" || s.Icons.Source == "" ||
		s.Icons.Style != s.Components["icons"] {
		t.Fatalf("%s: tokens.json's icons = %+v, want the set it holds in icons/, in the style components.icons names", first, s.Icons)
	}
	for _, name := range iconList {
		if svg := readInput(t, first, "icons/"+name+".svg"); !strings.Contains(svg, "<svg") || !strings.Contains(svg, "viewBox=") {
			t.Errorf("%s: icons/%s.svg is not an icon with a viewBox", first, name)
		}
	}
	if !strings.Contains(readInput(t, first, "icons/LICENSE"), "License") {
		t.Errorf("%s: icons/LICENSE is not the set's licence", first)
	}
	page := readInput(t, first, "reference/playground.html")
	shown := regexp.MustCompile(`class="ds-icon" data-icon="([a-z0-9-]+)"`).FindAllStringSubmatch(page, -1)
	if len(shown) == 0 {
		t.Errorf("%s: the reference page shows no icon by name, and tokens.json names a set", first)
	}
	for _, m := range shown {
		if !slices.Contains(iconList, m[1]) {
			t.Errorf("%s: the reference page shows the icon %s, which is not on the list", first, m[1])
		}
	}
	if strings.Contains(page, `data-variant="outline" viewBox`) {
		t.Errorf("%s: the reference page still shows the drawn star of a company with no set", first)
	}

	if s := read(second); s.Icons != nil {
		t.Errorf("%s: tokens.json's icons = %+v, want null: it is the fixture of a company with no set", second, s.Icons)
	}
	if _, err := os.Stat(filepath.Join(second, "icons")); err == nil {
		t.Errorf("%s has icons/, and tokens.json names no set", second)
	}
	page = readInput(t, second, "reference/playground.html")
	if strings.Contains(page, `data-icon="`) {
		t.Errorf("%s: the reference page shows icons by name, and tokens.json names no set", second)
	}
	for _, v := range []string{"outline", "filled"} {
		if !strings.Contains(page, `<svg class="ds-icon" data-variant="`+v+`"`) {
			t.Errorf("%s: the reference page has no drawn star in the %s variant", second, v)
		}
	}
}

func TestSecondDesignInputDiffers(t *testing.T) {
	t.Parallel()
	a, b := loadDesignTokens(t, designInputs[0]), loadDesignTokens(t, designInputs[1])
	for _, k := range []string{"bg", "accent"} {
		if a.Light[k] == b.Light[k] || a.Dark[k] == b.Dark[k] {
			t.Errorf("the two inputs share %s", k)
		}
	}
	if a.Type.Fonts["display"].Family == b.Type.Fonts["display"].Family {
		t.Error("the two inputs share the display face")
	}
	for c, v := range a.Components {
		if v == b.Components[c] {
			t.Errorf("the two inputs share the %s variant %s", c, v)
		}
	}
}

// A leaf of this realm has a user interface, so Odin copies the run's design input into it (v0 spec §4.1, §9.4).
func TestThePackSaysItsLeafHasAUserInterface(t *testing.T) {
	t.Parallel()
	if p := loadPack(t); p.Leaf == nil || !p.Leaf.UI {
		t.Errorf("pack.yaml does not set leaf.ui, so no leaf of this realm gets the design input")
	}
}
