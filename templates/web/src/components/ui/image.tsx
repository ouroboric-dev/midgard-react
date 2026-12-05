import * as React from "react";
import { design, type Variant } from "@/lib/design";
import { cn } from "@/lib/utils";

export interface ImageProps extends React.ImgHTMLAttributes<HTMLImageElement> {
  variant?: Variant<"image">;
  /** What the picture shows; "" for decoration only. */
  alt: string;
}

export const Image = React.forwardRef<HTMLImageElement, ImageProps>(({ className, variant = design.image, alt, ...props }, ref) => (
  <img ref={ref} alt={alt} data-component="image" data-variant={variant} className={cn("ui-image", className)} {...props} />
));
Image.displayName = "Image";
