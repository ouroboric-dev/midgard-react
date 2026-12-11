// What the base components take from the leaf's design input besides the theme: the variant the company chose for
// each component (design/tokens.json, "components"), the steps of its spacing scale ("space") and its logo and mark
// (design/logo/). A leaf with no design/ yet (the template as scaffolded) has each component's first variant, no step
// and no logo. To change any of them, the design input changes.

/** The variants of the token contract. */
export const variants = {
  button: ["filled", "outlined", "soft"],
  link: ["underlined", "colour"],
  card: ["bordered", "surface", "raised"],
  message: ["tint", "bar"],
  nav: ["left", "centre"],
  image: ["borderless", "rounded", "framed"],
  icons: ["outline", "filled"],
} as const;

export type Component = keyof typeof variants;
export type Variant<C extends Component> = (typeof variants)[C][number];

/** The variant a design input names for a component, or the first one while it names none. */
export function chosenVariant<C extends Component>(component: C, named: unknown): Variant<C> {
  const known: readonly Variant<C>[] = variants[component];
  const found = named == null ? known[0] : known.find((v) => v === named);
  if (!found) throw new Error(`design/tokens.json names the ${component} variant ${JSON.stringify(named)}; it is one of ${known.join(", ")}`);
  return found;
}

// A glob matches nothing, and is no error, while there is no design/. Only "components" is imported: the rest of
// tokens.json (the founder's reasons, say) stays out of the product.
const input =
  Object.values(import.meta.glob<Partial<Record<Component, unknown>>>("../../design/tokens.json", { eager: true, import: "components" }))[0] ?? {};

/** The company's choice for each component. */
export const design: { [C in Component]: Variant<C> } = {
  button: chosenVariant("button", input.button),
  link: chosenVariant("link", input.link),
  card: chosenVariant("card", input.card),
  message: chosenVariant("message", input.message),
  nav: chosenVariant("nav", input.nav),
  image: chosenVariant("image", input.image),
  icons: chosenVariant("icons", input.icons),
};

/** The steps data-gap takes on a stack, a row or a grid: one for each step of a spacing scale, from 1. */
export function gapSteps(scale: unknown): number[] {
  return Array.isArray(scale) ? scale.map((_, i) => i + 1) : [];
}

/** The steps of the company's spacing scale; none while there is no design input. */
export const gaps = gapSteps(Object.values(import.meta.glob<unknown>("../../design/tokens.json", { eager: true, import: "space" }))[0]);

/** A picture of the company: its file for the light mode and its file for the dark mode. */
export interface Picture {
  light?: string;
  dark?: string;
}

/** The files of a picture among those found in design/logo/. The file of dark mode is the light file's name with
 *  -dark before .svg. */
export function pictureOf(found: Record<string, string>, name: "logo" | "mark"): Picture {
  return { light: found[`../../design/logo/${name}.svg`], dark: found[`../../design/logo/${name}-dark.svg`] };
}

const pictures = import.meta.glob<string>(["../../design/logo/logo*.svg", "../../design/logo/mark*.svg"], { eager: true, query: "?url", import: "default" });

/** The company's logo; it has no file while the design input has none. Show it with Logo (src/components/ui/logo.tsx). */
export const logo = pictureOf(pictures, "logo");
/** The company's mark, the small square form of its logo. A company may have none. */
export const mark = pictureOf(pictures, "mark");

/** An icon of the company: its file's viewBox and the shapes inside its svg, drawn in the text colour. */
export interface IconShape {
  viewBox: string;
  body: string;
  /** The presentation its svg gives its shapes (fill, stroke and the stroke's width, ends and joins), as React props. */
  paint: Record<string, string>;
}

// The attributes of an icon's svg that its shapes inherit, with their React names. A line set draws with
// fill="none" stroke="currentColor" on the svg, a solid one with fill="currentColor" or none.
const paints: Record<string, string> = {
  fill: "fill", stroke: "stroke", "stroke-width": "strokeWidth", "stroke-linecap": "strokeLinecap", "stroke-linejoin": "strokeLinejoin",
  "fill-rule": "fillRule", "clip-rule": "clipRule",
};

/** The icons among the files found in design/icons/, by name (the file's name without .svg). A file that could run
 *  code (a script, an event handler, a foreignObject) or has no viewBox is refused when the product is built: the
 *  company's check holds the same rules, and a design input can be any folder. */
export function iconsOf(found: Record<string, string>): Record<string, IconShape> {
  const out: Record<string, IconShape> = {};
  for (const [path, text] of Object.entries(found)) {
    const name = path.slice(path.lastIndexOf("/") + 1).replace(/\.svg$/, "");
    const file = `design/icons/${name}.svg`;
    const open = /<svg\b[^>]*>/i.exec(text);
    const close = text.lastIndexOf("</svg>");
    const viewBox = open ? /\sviewBox\s*=\s*"([^"]+)"/i.exec(open[0])?.[1] : undefined;
    if (!open || close < 0 || !viewBox) throw new Error(`${file} has no svg with a viewBox; the company's icon set must give one`);
    const body = text.slice(open.index + open[0].length, close).trim();
    if (/<script\b|<foreignObject\b|\son[a-z]+\s*=|javascript:/i.test(body)) {
      throw new Error(`${file} holds a script, an event handler or a foreignObject; an icon is shapes only`);
    }
    const paint: Record<string, string> = { fill: "currentColor" };
    for (const [attr, prop] of Object.entries(paints)) {
      const value = new RegExp(`\\s${attr}\\s*=\\s*"([^"]*)"`, "i").exec(open[0])?.[1];
      if (value !== undefined) paint[prop] = value;
    }
    out[name] = { viewBox, body, paint };
  }
  return out;
}

/** The company's icons, by name; none while the design input has no icons/ (a company that chose no set). Draw one
 *  with Icon (src/components/ui/icon.tsx); never draw an icon by hand or take one from a library. */
export const icons = iconsOf(import.meta.glob<string>("../../design/icons/*.svg", { eager: true, query: "?raw", import: "default" }));
