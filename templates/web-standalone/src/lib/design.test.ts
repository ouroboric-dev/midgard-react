import { describe, expect, it } from "vitest";
import { chosenVariant, design, gapSteps, pictureOf, variants } from "@/lib/design";

describe("the variants the design input names", () => {
  it("takes the named variant", () => {
    expect(chosenVariant("button", "soft")).toBe("soft");
    expect(chosenVariant("nav", "centre")).toBe("centre");
  });

  it("takes the first variant while none is named", () => {
    expect(chosenVariant("card", undefined)).toBe("bordered");
    expect(chosenVariant("icons", null)).toBe("outline");
  });

  it("refuses a variant the token contract does not have", () => {
    expect(() => chosenVariant("link", "wavy")).toThrow(/design\/tokens\.json.*link.*"wavy".*underlined, colour/);
  });

  it("names one variant for every component", () => {
    for (const [component, known] of Object.entries(variants)) {
      expect(known).toContain(design[component as keyof typeof variants]);
    }
  });
});

describe("the logo and the mark of the design input", () => {
  const found = {
    "../../design/logo/logo.svg": "/assets/logo.svg",
    "../../design/logo/logo-dark.svg": "/assets/logo-dark.svg",
    "../../design/logo/logo-mono.svg": "/assets/logo-mono.svg",
  };

  it("takes the file of dark mode by its name: the light file's, with -dark before .svg", () => {
    expect(pictureOf(found, "logo")).toEqual({ light: "/assets/logo.svg", dark: "/assets/logo-dark.svg" });
  });

  it("has no mark while the company has none", () => {
    expect(pictureOf(found, "mark")).toEqual({ light: undefined, dark: undefined });
    expect(pictureOf({ ...found, "../../design/logo/mark.svg": "/assets/mark.svg" }, "mark").light).toBe("/assets/mark.svg");
  });
});

describe("the steps data-gap takes", () => {
  it("are the steps of the company's spacing scale, from 1", () => {
    expect(gapSteps([8, 12, 16])).toEqual([1, 2, 3]);
  });

  it("are none while there is no design input", () => {
    expect(gapSteps(undefined)).toEqual([]);
  });
});
