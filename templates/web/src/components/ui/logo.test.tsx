import { render } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { Logo } from "@/components/ui/logo";

// The files a design input gives, as src/lib/design.ts reads them. Each test says what its company has.
type Files = { light?: string; dark?: string };
const files = vi.hoisted(() => ({ logo: {} as Files, mark: {} as Files }));
vi.mock("@/lib/design", async (original) => ({ ...(await original<typeof import("@/lib/design")>()), ...files }));
const has = (picture: Files, its: Files) => {
  delete picture.light;
  delete picture.dark;
  Object.assign(picture, its);
};

/** The pictures drawn: each file with the mode it is shown in ("" for both). */
const drawn = () =>
  [...document.querySelectorAll("img")].map((img) => [
    img.getAttribute("src"),
    img.classList.contains("dark:hidden") ? "light" : img.classList.contains("dark:block") && img.classList.contains("hidden") ? "dark" : "",
    img.alt,
  ]);

describe("the logo", () => {
  beforeEach(() => {
    has(files.logo, { light: "/logo.svg", dark: "/logo-dark.svg" });
    has(files.mark, { light: "/mark.svg", dark: "/mark-dark.svg" });
  });

  it("shows the file of the mode: the light file, and the dark one in dark mode", () => {
    render(<Logo name="Example Studio" />);
    expect(drawn()).toEqual([
      ["/logo.svg", "light", "Example Studio"],
      ["/logo-dark.svg", "dark", "Example Studio"],
    ]);
  });

  it("shows the mark in the file of the mode", () => {
    render(<Logo name="Example Studio" mark />);
    expect(drawn()).toEqual([
      ["/mark.svg", "light", "Example Studio"],
      ["/mark-dark.svg", "dark", "Example Studio"],
    ]);
  });

  it("shows the logo where a company has no mark", () => {
    has(files.mark, {});
    render(<Logo name="Example Studio" mark />);
    expect(drawn()).toEqual([
      ["/logo.svg", "light", "Example Studio"],
      ["/logo-dark.svg", "dark", "Example Studio"],
    ]);
  });

  it("shows the one file in both modes while there is no dark one", () => {
    has(files.logo, { light: "/logo.svg" });
    render(<Logo name="Example Studio" />);
    expect(drawn()).toEqual([["/logo.svg", "", "Example Studio"]]);
  });

  it("shows the name while there is no logo", () => {
    has(files.logo, {});
    has(files.mark, {});
    const { container } = render(<Logo name="Example Studio" mark />);
    expect(drawn()).toEqual([]);
    expect(container).toHaveTextContent("Example Studio");
  });
});
