import * as React from "react";
import { design, type Variant } from "@/lib/design";
import { cn } from "@/lib/utils";

export interface MessageProps extends React.HTMLAttributes<HTMLDivElement> {
  variant?: Variant<"message">;
  /** A success, something to attend to, or an error. */
  tone: "ok" | "warn" | "crit";
}

/** Tells the reader what happened. An error is announced at once. */
export const Message = React.forwardRef<HTMLDivElement, MessageProps>(({ className, variant = design.message, tone, ...props }, ref) => (
  <div ref={ref} role={tone === "crit" ? "alert" : "status"} data-component="message" data-variant={variant} data-tone={tone} className={cn("ui-message", className)} {...props} />
));
Message.displayName = "Message";
