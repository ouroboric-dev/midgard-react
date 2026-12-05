import { describe, expect, it } from "vitest";
import { chosenVariant, design, variants } from "@/lib/design";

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
