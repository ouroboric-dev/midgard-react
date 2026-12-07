import { useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import { Card, CardTitle } from "@/components/ui/card";
import { Field } from "@/components/ui/field";
import { Icon } from "@/components/ui/icon";
import { Image } from "@/components/ui/image";
import { Link } from "@/components/ui/link";
import { Logo } from "@/components/ui/logo";
import { Message } from "@/components/ui/message";
import { Navigation } from "@/components/ui/navigation";
import { gaps, variants } from "@/lib/design";

// Every base component in every variant and state, the layout classes, the logo, and every component of the product's
// own (add each as a section here). The page is built with the product and no page of it links here. Each specimen
// names itself with data-component, data-variant and data-state: the factory compares them with the design input's
// reference page. The page is laid out with the layout classes, as the reference page is.

const states = ["default", "hover", "active", "focus", "disabled"] as const;
const fieldStates = ["default", "focus", "error", "disabled"] as const;
const tones = [
  ["ok", "Your message has been sent."],
  ["warn", "Two dates are left."],
  ["crit", "Something went wrong."],
] as const;
const modes = [
  ["", "As the device"],
  ["light", "Light"],
  ["dark", "Dark"],
] as const;
// One transparent pixel: the sample shows how a picture is framed, whatever it shows.
const picture = "data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7";
const star = "M11 1 L14 8 L21 8.5 L15.5 13 L17.5 20.5 L11 16.5 L4.5 20.5 L6.5 13 L1 8.5 L8 8 Z";

const title = (word: string) => word.charAt(0).toUpperCase() + word.slice(1);

function Section({ name, children }: { name: string; children: React.ReactNode }) {
  return (
    <section aria-label={name} className="ds-stack">
      <h2>{name}</h2>
      {children}
    </section>
  );
}

const row = "ds-row";
const grid = "ds-grid";
const layouts = ["ds-stack", "ds-row", "ds-grid"] as const;
const items = ["One", "Two", "Three"].map((item) => <span key={item}>{item}</span>);

export function Styleguide() {
  const [mode, setMode] = useState<(typeof modes)[number][0]>("");
  useEffect(() => {
    if (!mode) return;
    document.documentElement.dataset.theme = mode;
    return () => {
      delete document.documentElement.dataset.theme;
    };
  }, [mode]);

  return (
    <main className="ds-page">
      <header className="ds-stack">
        <h1>Styleguide</h1>
        <div role="group" aria-label="Mode" className={row}>
          {modes.map(([value, label]) => (
            <Button key={label} variant={mode === value ? "filled" : "outlined"} aria-pressed={mode === value} onClick={() => setMode(value)}>
              {label}
            </Button>
          ))}
        </div>
      </header>

      <Section name="As chosen">
        <Navigation name="Gallery" aria-label="Navigation as chosen">
          <a href="#top" aria-current="page">
            Home
          </a>
          <a href="#top">Work</a>
        </Navigation>
        <div className={row}>
          <Button>A button</Button>
          <Link href="#top">A link</Link>
          <Icon>
            <path d={star} />
          </Icon>
        </div>
        <div className={grid}>
          <Card>
            <CardTitle>A card</CardTitle>
            <p>As the company sets one apart.</p>
          </Card>
          <Message tone="ok">Your message has been sent.</Message>
          <Image src={picture} alt="A sample picture" className="ui-sample" />
        </div>
      </Section>

      <Section name="Buttons">
        {variants.button.map((variant) => (
          <div key={variant} className={row}>
            {states.map((state) => (
              <Button key={state} variant={variant} data-state={state} disabled={state === "disabled"}>
                {title(variant)}, {state}
              </Button>
            ))}
          </div>
        ))}
      </Section>

      <Section name="Links">
        {variants.link.map((variant) => (
          <div key={variant} className={row}>
            {states.map((state) => (
              <Link key={state} href="#top" variant={variant} data-state={state} disabled={state === "disabled"}>
                {title(variant)}, {state}
              </Link>
            ))}
          </div>
        ))}
      </Section>

      <Section name="Fields">
        <div className={grid}>
          {fieldStates.map((state) => (
            <Field
              key={state}
              label={`Your email, ${state}`}
              type="email"
              placeholder="name@example.com"
              data-state={state}
              disabled={state === "disabled"}
              error={state === "error" ? "Check the address." : undefined}
            />
          ))}
        </div>
        <div className={row}>
          <Field label="Remember me" type="checkbox" />
          <Field label="By email" type="radio" name="by" />
        </div>
      </Section>

      <Section name="Cards">
        <div className={grid}>
          {variants.card.map((variant) => (
            <Card key={variant} variant={variant} data-state="default">
              <CardTitle>{title(variant)}</CardTitle>
              <p>A card, as the company sets one apart.</p>
            </Card>
          ))}
        </div>
      </Section>

      <Section name="Messages">
        <div className={grid}>
          {variants.message.flatMap((variant) =>
            tones.map(([tone, text]) => (
              <Message key={variant + tone} variant={variant} tone={tone} data-state="default">
                {text}
              </Message>
            )),
          )}
        </div>
      </Section>

      <Section name="Navigation">
        {variants.nav.map((variant) => (
          <Navigation key={variant} variant={variant} name="Gallery" aria-label={`Navigation, ${variant}`} data-state="default">
            <a href="#top" aria-current="page" data-part="link" data-state="current">
              Current
            </a>
            {["default", "hover", "active", "focus"].map((state) => (
              <a key={state} href="#top" data-part="link" data-state={state}>
                {title(state)}
              </a>
            ))}
          </Navigation>
        ))}
      </Section>

      <Section name="Logo">
        <div className={row}>
          <span data-part="logo">
            <Logo name="Gallery" />
          </span>
          <span data-part="mark">
            <Logo name="Gallery" mark />
          </span>
        </div>
      </Section>

      <Section name="Layout">
        {layouts.map((layout) => (
          <div key={layout} className="ds-stack">
            <p>{layout}: its own gap, then each step of data-gap.</p>
            <div className={layout}>{items}</div>
            {gaps.map((gap) => (
              <div key={gap} className={layout} data-gap={gap}>
                {items}
              </div>
            ))}
          </div>
        ))}
        <div className={row}>
          <Link href="#top">A link that stands alone in a row</Link>
        </div>
        <div className="ds-page" data-width="narrow">
          <p>A narrow page, for a page of fields.</p>
        </div>
      </Section>

      <Section name="Images">
        <div className={grid}>
          {variants.image.map((variant) => (
            <Image key={variant} variant={variant} src={picture} alt={`A sample picture, ${variant}`} className="ui-sample" data-state="default" />
          ))}
        </div>
      </Section>

      <Section name="Icons">
        <div className={row}>
          {variants.icons.map((variant) => (
            <Icon key={variant} variant={variant} label={`A star, ${variant}`} data-state="default">
              <path d={star} />
            </Icon>
          ))}
          <Icon label="A star that stands alone" alone>
            <path d={star} />
          </Icon>
        </div>
      </Section>
    </main>
  );
}
