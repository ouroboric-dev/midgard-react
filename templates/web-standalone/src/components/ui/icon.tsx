import * as React from "react";
import { design, icons, type Variant } from "@/lib/design";
import { cn } from "@/lib/utils";

/** The icons a product may name: the minimum list of the company's icon set (brand tools spec §5.10). */
export type IconName =
  | "check" | "lock" | "sun" | "moon" | "heart" | "trash" | "pencil" | "upload" | "download" | "eye" | "eye-off"
  | "search" | "menu" | "close" | "plus" | "chevron-left" | "chevron-right" | "chevron-down" | "user" | "settings"
  | "image" | "link" | "share" | "calendar" | "star" | "alert" | "info";

export interface IconProps extends Omit<React.SVGAttributes<SVGSVGElement>, "children" | "viewBox"> {
  /** Which of the company's icons: its file is design/icons/<name>.svg. */
  name: IconName;
  variant?: Variant<"icons">;
  /** What the icon says, when no text beside it says it. */
  label?: string;
  /** An icon that stands by itself takes at least the touch target's room. */
  alone?: boolean;
}

/** One of the company's icons, by name, drawn in the text colour from design/icons/. A name the company has no file
 *  for draws nothing: ask for the icon (the company adds it to its set), never draw one by hand. */
export const Icon = React.forwardRef<SVGSVGElement, IconProps>(({ name, className, variant = design.icons, label, alone = false, ...props }, ref) => {
  const shape = icons[name];
  const svg = (
    <svg
      ref={ref}
      viewBox={shape?.viewBox ?? "0 0 22 22"}
      fill="currentColor"
      {...shape?.paint}
      role={label ? "img" : undefined}
      aria-label={label}
      aria-hidden={label ? undefined : true}
      data-component="icon"
      data-variant={variant}
      data-icon={name}
      className={cn("ui-icon", className)}
      {...props}
      // The company's own file, read when the product is built and refused if it could run code (iconsOf).
      dangerouslySetInnerHTML={shape ? { __html: shape.body } : undefined}
    />
  );
  return alone ? <span className="ui-icon-alone">{svg}</span> : svg;
});
Icon.displayName = "Icon";
