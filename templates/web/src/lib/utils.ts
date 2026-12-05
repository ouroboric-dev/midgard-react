import { type ClassValue, clsx } from "clsx";
import { extendTailwindMerge } from "tailwind-merge";

// The theme's names (theme.mjs). Without them tailwind-merge takes text-small for a colour and drops it beside one.
const twMerge = extendTailwindMerge({
  extend: {
    theme: {
      text: ["small", "body", "h3", "h2", "h1", "display"],
      font: ["wordmark", "display", "heading", "body", "ui"],
      "font-weight": [(name: string) => /^(wordmark|display|heading|body|ui)-(base|strong)$/.test(name)],
      leading: ["body", "heading", "display"],
      radius: ["button"],
      shadow: ["card", "overlay"],
      spacing: [(name: string) => /^s\d+$/.test(name), "target"],
      ease: ["motion"],
    },
  },
});

/** cn joins class names and lets the later Tailwind class win over an earlier one that conflicts. */
export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs));
}
