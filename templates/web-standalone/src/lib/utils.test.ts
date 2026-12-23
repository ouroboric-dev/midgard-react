import { describe, expect, it } from "vitest";
import { cn } from "@/lib/utils";

describe("cn with the theme's names", () => {
  it("keeps a text size beside a text colour", () => {
    expect(cn("text-small", "text-primary-foreground")).toBe("text-small text-primary-foreground");
  });

  it("lets the later size, corner, depth and spacing step win", () => {
    expect(cn("text-body", "text-h1")).toBe("text-h1");
    expect(cn("rounded-md", "rounded-button")).toBe("rounded-button");
    expect(cn("shadow-card", "shadow-overlay")).toBe("shadow-overlay");
    expect(cn("px-s4", "px-s2")).toBe("px-s2");
  });
});
