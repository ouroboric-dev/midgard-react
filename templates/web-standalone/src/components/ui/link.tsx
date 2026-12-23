import { Slot } from "@radix-ui/react-slot";
import * as React from "react";
import { design, type Variant } from "@/lib/design";
import { cn } from "@/lib/utils";

export interface LinkProps extends React.AnchorHTMLAttributes<HTMLAnchorElement> {
  variant?: Variant<"link">;
  /** Draws the child (the router's Link, for a page of the product) as the link. */
  asChild?: boolean;
  /** A link that leads nowhere for now. */
  disabled?: boolean;
}

export const Link = React.forwardRef<HTMLAnchorElement, LinkProps>(({ className, variant = design.link, asChild = false, disabled, href, onClickCapture, ...props }, ref) => {
  const Comp = asChild ? Slot : "a";
  return (
    <Comp
      ref={ref}
      data-component="link"
      data-variant={variant}
      className={cn("ui-link", className)}
      href={disabled ? undefined : href}
      role={disabled ? "link" : undefined}
      aria-disabled={disabled || undefined}
      onClickCapture={
        disabled
          ? (e: React.MouseEvent) => {
              e.preventDefault();
              e.stopPropagation();
            }
          : onClickCapture
      }
      {...props}
    />
  );
});
Link.displayName = "Link";
