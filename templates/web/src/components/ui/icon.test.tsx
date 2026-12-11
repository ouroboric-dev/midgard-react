import { render } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { Icon } from "@/components/ui/icon";
import { iconsOf } from "@/lib/design";

// The icons a design input gives (design/icons/<name>.svg), as src/lib/design.ts reads them. Each test says what its
// company has.
const files = vi.hoisted(() => ({ icons: {} as Record<string, { viewBox: string; body: string }> }));
vi.mock("@/lib/design", async (original) => ({ ...(await original<typeof import("@/lib/design")>()), ...files }));
const check = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 -960 960 960" fill="currentColor"><path d="M382-240 154-468l57-57z"/></svg>';

describe("an icon", () => {
  beforeEach(() => {
    for (const k of Object.keys(files.icons)) delete files.icons[k];
    Object.assign(files.icons, iconsOf({ "../../design/icons/check.svg": check }));
  });

  it("draws the company's icon by name, its viewBox and shapes, with the name on the svg", () => {
    render(<Icon name="check" />);
    const svg = document.querySelector("svg")!;
    expect(svg).toHaveAttribute("data-icon", "check");
    expect(svg).toHaveAttribute("viewBox", "0 -960 960 960");
    expect(svg.querySelector("path")).toHaveAttribute("d", "M382-240 154-468l57-57z");
    expect(svg).toHaveAttribute("aria-hidden", "true");
  });

  it("keeps the presentation of a line icon's svg: no fill, the stroke in the text colour, its width and ends", () => {
    const line =
      '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" ' +
      'stroke-linecap="round" stroke-linejoin="round"><path d="M5 13l4 4L19 7"/></svg>';
    Object.assign(files.icons, iconsOf({ "../../design/icons/check.svg": line }));
    render(<Icon name="check" />);
    const svg = document.querySelector("svg")!;
    expect(svg).toHaveAttribute("fill", "none");
    expect(svg).toHaveAttribute("stroke", "currentColor");
    expect(svg).toHaveAttribute("stroke-width", "1.5");
    expect(svg).toHaveAttribute("stroke-linecap", "round");
    expect(svg).toHaveAttribute("stroke-linejoin", "round");
  });

  it("names itself to readers when it has a label", () => {
    render(<Icon name="check" label="Uploaded" />);
    expect(document.querySelector("svg")).toHaveAttribute("aria-label", "Uploaded");
    expect(document.querySelector("svg")).toHaveAttribute("role", "img");
  });

  it("draws nothing visible for a name the company has no file for, and keeps the name", () => {
    render(<Icon name="star" />);
    const svg = document.querySelector("svg")!;
    expect(svg).toHaveAttribute("data-icon", "star");
    expect(svg.childNodes.length).toBe(0);
  });
});

describe("the icon files", () => {
  it("are read by their file name", () => {
    expect(Object.keys(iconsOf({ "../../design/icons/eye-off.svg": check }))).toEqual(["eye-off"]);
  });

  it("refuse a file that could run code or has no viewBox", () => {
    for (const bad of [
      '<svg viewBox="0 0 1 1"><script>x()</script></svg>',
      '<svg viewBox="0 0 1 1"><path onload="x()" d="M0 0"/></svg>',
      '<svg viewBox="0 0 1 1"><foreignObject/></svg>',
      '<svg><path d="M0 0"/></svg>',
    ]) {
      expect(() => iconsOf({ "../../design/icons/bad.svg": bad })).toThrow(/design\/icons\/bad\.svg/);
    }
  });
});
