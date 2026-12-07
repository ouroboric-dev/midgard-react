import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { Button } from "@/components/ui/button";
import { Card, CardTitle } from "@/components/ui/card";
import { Field } from "@/components/ui/field";
import { Icon } from "@/components/ui/icon";
import { Image } from "@/components/ui/image";
import { Link } from "@/components/ui/link";
import { Message } from "@/components/ui/message";
import { Navigation } from "@/components/ui/navigation";
import { design } from "@/lib/design";

const one = (component: string) => {
  const found = document.querySelector(`[data-component="${component}"]`);
  if (!found) throw new Error(`no ${component}`);
  return found;
};

describe("the base components", () => {
  it("take the design input's variant, unless one is asked for", () => {
    render(
      <>
        <Button>Send</Button>
        <Link href="/a">A link</Link>
        <Card>
          <CardTitle>A card</CardTitle>
        </Card>
        <Message tone="ok">Sent.</Message>
        <Navigation name="Example Studio" aria-label="Main" />
        <Image src="/a.jpg" alt="A picture" />
        <Icon>
          <path d="M1 1h20" />
        </Icon>
      </>,
    );
    for (const [component, key] of [
      ["button", "button"], ["link", "link"], ["card", "card"], ["message", "message"],
      ["navigation", "nav"], ["image", "image"], ["icon", "icons"],
    ] as const) {
      expect(one(component)).toHaveAttribute("data-variant", design[key]);
    }
  });

  it("draw the variant asked for", () => {
    render(<Button variant="soft">Send</Button>);
    expect(screen.getByRole("button", { name: "Send" })).toHaveAttribute("data-variant", "soft");
  });

  it("make a link look like a button and disable it", () => {
    const click = vi.fn();
    render(
      <Button asChild disabled>
        <a href="/a" onClick={click}>
          Go
        </a>
      </Button>,
    );
    const link = screen.getByRole("link", { name: "Go" });
    expect(link).toHaveAttribute("aria-disabled", "true");
    expect(link).toHaveAttribute("data-component", "button");
    expect(fireEvent.click(link)).toBe(false);
    expect(click).not.toHaveBeenCalled();
  });

  it("disable a link: it leads nowhere and says so", () => {
    render(
      <Link href="/a" disabled>
        Away
      </Link>,
    );
    const link = screen.getByRole("link", { name: "Away" });
    expect(link).toHaveAttribute("aria-disabled", "true");
    expect(link).not.toHaveAttribute("href");
  });

  it("label a field and tie its error to the control", () => {
    render(<Field label="Your email" error="Check the address." data-state="error" />);
    const input = screen.getByRole("textbox", { name: "Your email" });
    expect(input).toHaveAttribute("aria-invalid", "true");
    expect(input).toHaveAccessibleDescription("Check the address.");
    expect(one("field")).toHaveAttribute("data-state", "error");
    expect(input).not.toHaveAttribute("data-state");
  });

  it("give a field another control", () => {
    render(
      <Field label="Your note">
        <textarea />
      </Field>,
    );
    const control = screen.getByRole("textbox", { name: "Your note" });
    expect(control.tagName).toBe("TEXTAREA");
    expect(control).not.toHaveAttribute("aria-invalid");
  });

  it("put a checkbox or a radio button before its label, and any other control after it", () => {
    render(
      <>
        <Field label="Remember me" type="checkbox" />
        <Field label="By email" type="radio" name="by" />
        <Field label="Your name" />
      </>,
    );
    const order = (control: HTMLElement) => [...(control.parentElement?.children ?? [])].map((el) => el.tagName);
    expect(order(screen.getByRole("checkbox", { name: "Remember me" }))).toEqual(["INPUT", "LABEL"]);
    expect(order(screen.getByRole("radio", { name: "By email" }))).toEqual(["INPUT", "LABEL"]);
    expect(order(screen.getByRole("textbox", { name: "Your name" }))).toEqual(["LABEL", "INPUT"]);
    expect(screen.getByRole("checkbox", { name: "Remember me" })).toHaveAttribute("data-part", "control");
  });

  it("announce an error at once and other messages politely", () => {
    render(
      <>
        <Message tone="crit">Something went wrong.</Message>
        <Message tone="warn">Two dates are left.</Message>
      </>,
    );
    expect(screen.getByRole("alert")).toHaveAttribute("data-tone", "crit");
    expect(screen.getByRole("status")).toHaveAttribute("data-tone", "warn");
  });

  it("hide an icon from readers unless it has a name", () => {
    render(
      <>
        <Icon>
          <path d="M1 1h20" />
        </Icon>
        <Icon label="Favourite" alone>
          <path d="M1 1h20" />
        </Icon>
      </>,
    );
    expect(document.querySelector('[data-component="icon"]')).toHaveAttribute("aria-hidden", "true");
    expect(screen.getByRole("img", { name: "Favourite" })).toHaveAttribute("data-component", "icon");
  });

  it("show the company's logo, or the product's name while there is none", () => {
    render(
      <Navigation name="Example Studio" aria-label="Main">
        <a href="/">Home</a>
      </Navigation>,
    );
    const nav = screen.getByRole("navigation", { name: "Main" });
    const logos = nav.querySelectorAll("img");
    if (logos.length === 0) expect(nav).toHaveTextContent("Example Studio");
    else for (const img of logos) expect(img).toHaveAttribute("alt", "Example Studio");
    expect(screen.getByRole("link", { name: "Home" })).toBeInTheDocument();
  });
});
