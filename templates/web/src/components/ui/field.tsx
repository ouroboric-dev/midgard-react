import { Slot } from "@radix-ui/react-slot";
import * as React from "react";
import { cn } from "@/lib/utils";

export interface FieldProps extends React.InputHTMLAttributes<HTMLInputElement> {
  label: React.ReactNode;
  /** Shown beneath the control, which is then marked invalid. */
  error?: React.ReactNode;
  /** Another control than an input: a textarea or a select. The other props go to it. */
  children?: React.ReactElement;
  /** Set on the field, not the control. */
  "data-state"?: string;
}

/** A label above, a control, an error beneath; a checkbox or a radio button stands before its label, beside it.
 *  className is the field's. */
export const Field = React.forwardRef<HTMLInputElement, FieldProps>(({ label, error, children, className, id, "data-state": state, ...props }, ref) => {
  const own = React.useId();
  const controlId = id ?? own;
  const errorId = `${controlId}-error`;
  const control = {
    ...props,
    id: controlId,
    "data-part": "control",
    "aria-invalid": error ? true : props["aria-invalid"],
    "aria-describedby": [props["aria-describedby"], error ? errorId : null].filter(Boolean).join(" ") || undefined,
  };
  const beside = !children && (props.type === "checkbox" || props.type === "radio");
  const labelled = <label htmlFor={controlId}>{label}</label>;
  return (
    <div data-component="field" data-state={state} className={cn("ui-field", className)}>
      {beside ? null : labelled}
      {children ? (
        <Slot ref={ref} {...control}>
          {children}
        </Slot>
      ) : (
        <input ref={ref} {...control} />
      )}
      {beside ? labelled : null}
      {error ? (
        <span id={errorId} data-part="error">
          {error}
        </span>
      ) : null}
    </div>
  );
});
Field.displayName = "Field";
