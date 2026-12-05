// What the base components take from the leaf's design input besides the theme: the variant the company chose for
// each component (design/tokens.json, "components") and its logo (design/logo/). A leaf with no design/ yet (the
// template as scaffolded) has each component's first variant and no logo. To change either, the design input changes.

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

const logos = import.meta.glob<string>("../../design/logo/logo*.svg", { eager: true, query: "?url", import: "default" });

/** The company's logo for the light and the dark mode; undefined while the design input has none. */
export const logo = { light: logos["../../design/logo/logo.svg"], dark: logos["../../design/logo/logo-dark.svg"] };
