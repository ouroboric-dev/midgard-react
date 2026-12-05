import * as React from "react";
import { design, type Variant } from "@/lib/design";
import { cn } from "@/lib/utils";

export interface IconProps extends React.SVGAttributes<SVGSVGElement> {
  variant?: Variant<"icons">;
  /** What the icon says, when no text beside it says it. */
  label?: string;
  /** An icon that stands by itself takes at least the touch target's room. */
  alone?: boolean;
}

/** An icon: its shapes are the children, drawn on a 22 by 22 square unless viewBox says otherwise. */
export const Icon = React.forwardRef<SVGSVGElement, IconProps>(({ className, variant = design.icons, label, alone = false, ...props }, ref) => {
  const svg = (
    <svg
      ref={ref}
      viewBox="0 0 22 22"
      role={label ? "img" : undefined}
      aria-label={label}
      aria-hidden={label ? undefined : true}
      data-component="icon"
      data-variant={variant}
      className={cn("ui-icon", className)}
      {...props}
    />
  );
  return alone ? <span className="ui-icon-alone">{svg}</span> : svg;
});
Icon.displayName = "Icon";
