import { Slot } from "@radix-ui/react-slot";
import * as React from "react";
import { design, type Variant } from "@/lib/design";
import { cn } from "@/lib/utils";

export interface ButtonProps extends React.ButtonHTMLAttributes<HTMLButtonElement> {
  /** The company's primary variant unless named. A secondary action is "outlined". */
  variant?: Variant<"button">;
  /** Draws the child (a link, say) as the button. */
  asChild?: boolean;
}

const Button = React.forwardRef<HTMLButtonElement, ButtonProps>(({ className, variant = design.button, asChild = false, disabled, onClickCapture, ...props }, ref) => {
  const Comp = asChild ? Slot : "button";
  // A child that is not a button has no "disabled": it says so, and a press does nothing.
  const inert = asChild && disabled;
  return (
    <Comp
      ref={ref}
      data-component="button"
      data-variant={variant}
      className={cn("ui-button", className)}
      disabled={asChild ? undefined : disabled}
      aria-disabled={inert || undefined}
      onClickCapture={
        inert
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
Button.displayName = "Button";

export { Button };
