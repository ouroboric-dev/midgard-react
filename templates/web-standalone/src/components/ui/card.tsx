import * as React from "react";
import { design, type Variant } from "@/lib/design";
import { cn } from "@/lib/utils";

export interface CardProps extends React.HTMLAttributes<HTMLDivElement> {
  variant?: Variant<"card">;
}

export const Card = React.forwardRef<HTMLDivElement, CardProps>(({ className, variant = design.card, ...props }, ref) => (
  <div ref={ref} data-component="card" data-variant={variant} className={cn("ui-card", className)} {...props} />
));
Card.displayName = "Card";

/** The card's heading. Its text is plain paragraphs. */
export const CardTitle = React.forwardRef<HTMLHeadingElement, React.HTMLAttributes<HTMLHeadingElement>>(({ children, ...props }, ref) => (
  <h3 ref={ref} data-part="title" {...props}>
    {children}
  </h3>
));
CardTitle.displayName = "CardTitle";
