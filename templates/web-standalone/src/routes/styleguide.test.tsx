import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Home } from "@/routes";
import { Styleguide } from "@/routes/styleguide";
import { design, gaps, icons, variants } from "@/lib/design";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { router } from "@/router";

const pressable = ["default", "hover", "active", "focus", "disabled"];

/** Every specimen the styleguide shows: component, variant, tone (messages only) and state. */
const specimens = [
  ...variants.button.flatMap((v) => pressable.map((s) => ["button", v, "", s])),
  ...variants.link.flatMap((v) => pressable.map((s) => ["link", v, "", s])),
  ...["default", "focus", "error", "disabled"].map((s) => ["field", "", "", s]),
  ...variants.card.map((v) => ["card", v, "", "default"]),
  ...variants.message.flatMap((v) => ["ok", "warn", "crit"].map((t) => ["message", v, t, "default"])),
  ...variants.nav.map((v) => ["navigation", v, "", "default"]),
  ...variants.image.map((v) => ["image", v, "", "default"]),
  // The company's icons, by name; before it chooses a set, the drawn star in each variant.
  ...(Object.keys(icons).length > 0
    ? Object.keys(icons).map((name) => ["icon", design.icons, "", "default", name])
    : variants.icons.map((v) => ["icon", v, "", "default"])),
] as [string, string, string, string, string?][];

describe("the styleguide", () => {
  it("shows every base component, variant and state once", () => {
    render(<Styleguide />);
    for (const [component, variant, tone, state, icon] of specimens) {
      const selector =
        `[data-component="${component}"][data-state="${state}"]` +
        (variant ? `[data-variant="${variant}"]` : "") +
        (tone ? `[data-tone="${tone}"]` : "") +
        (icon ? `[data-icon="${icon}"]` : "");
      expect(document.querySelectorAll(selector), selector).toHaveLength(1);
    }
    expect(document.querySelectorAll("[data-component][data-state]")).toHaveLength(specimens.length);
    for (const nav of variants.nav) {
      for (const state of ["current", "default", "hover", "active", "focus"]) {
        const selector = `[data-component="navigation"][data-variant="${nav}"] [data-part="link"][data-state="${state}"]`;
        expect(document.querySelectorAll(selector), selector).toHaveLength(1);
      }
    }
  });

  it("is laid out with the layout classes, and shows each with its default gap and with each step of data-gap", () => {
    render(<Styleguide />);
    expect(screen.getByRole("main")).toHaveClass("ds-page");
    const layout = screen.getByRole("region", { name: "Layout" });
    expect(layout).toHaveClass("ds-stack");
    for (const name of ["ds-stack", "ds-row", "ds-grid"]) {
      expect(layout.querySelectorAll(`.${name}:not([data-gap])`).length, name).toBeGreaterThan(0);
      for (const step of gaps) expect(layout.querySelectorAll(`.${name}[data-gap="${step}"]`), `${name} ${step}`).toHaveLength(1);
      expect(layout.querySelectorAll(`.${name}[data-gap]`), name).toHaveLength(gaps.length);
    }
    expect(layout.querySelectorAll('.ds-page[data-width="narrow"]')).toHaveLength(1);
    // A link that stands alone in a row.
    expect(layout.querySelectorAll('.ds-row > a[data-component="link"]')).toHaveLength(1);
  });

  it("shows the logo and the mark, and a checkbox and a radio button in a field", () => {
    render(<Styleguide />);
    const logo = screen.getByRole("region", { name: "Logo" });
    expect(logo.querySelectorAll('[data-part="logo"]')).toHaveLength(1);
    expect(logo.querySelectorAll('[data-part="mark"]')).toHaveLength(1);
    for (const type of ["checkbox", "radio"]) {
      expect(document.querySelectorAll(`[data-component="field"] > [data-part="control"][type="${type}"]`), type).toHaveLength(1);
    }
  });

  it("shows each component as the company chose it", () => {
    render(<Styleguide />);
    const chosen = screen.getByRole("region", { name: "As chosen" });
    expect(chosen.querySelector('[data-component="button"]')).toHaveAttribute("data-variant", design.button);
    expect(chosen.querySelector('[data-component="navigation"]')).toHaveAttribute("data-variant", design.nav);
  });

  it("switches between the device's mode, light and dark", () => {
    const { unmount } = render(<Styleguide />);
    fireEvent.click(screen.getByRole("button", { name: "Dark" }));
    expect(document.documentElement.dataset.theme).toBe("dark");
    expect(screen.getByRole("button", { name: "Dark" })).toHaveAttribute("aria-pressed", "true");
    fireEvent.click(screen.getByRole("button", { name: "Light" }));
    expect(document.documentElement.dataset.theme).toBe("light");
    fireEvent.click(screen.getByRole("button", { name: "As the device" }));
    expect(document.documentElement.dataset.theme).toBeUndefined();
    fireEvent.click(screen.getByRole("button", { name: "Dark" }));
    unmount();
    expect(document.documentElement.dataset.theme).toBeUndefined();
  });

  it("is a route of the product, and the product's pages do not link to it", () => {
    expect(Object.keys(router.routesByPath)).toContain("/styleguide");
    render(
      <QueryClientProvider client={new QueryClient()}>
        <Home />
      </QueryClientProvider>,
    );
    expect(document.querySelector('a[href*="styleguide"]')).toBeNull();
  });
});
