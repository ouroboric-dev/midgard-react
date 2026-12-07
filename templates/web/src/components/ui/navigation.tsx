import * as React from "react";
import { Logo } from "@/components/ui/logo";
import { design, type Variant } from "@/lib/design";
import { cn } from "@/lib/utils";

export interface NavigationProps extends React.HTMLAttributes<HTMLElement> {
  variant?: Variant<"nav">;
  /** The product's or the company's name: the logo's text, and what stands in its place while there is no logo. */
  name: string;
}

/** The logo and the links (the children: the router's Link marks the current page with aria-current="page"). */
export const Navigation = React.forwardRef<HTMLElement, NavigationProps>(({ className, variant = design.nav, name, children, ...props }, ref) => (
  <nav ref={ref} data-component="navigation" data-variant={variant} className={cn("ui-navigation", className)} {...props}>
    <Logo name={name} />
    <span data-part="links">{children}</span>
  </nav>
));
Navigation.displayName = "Navigation";
