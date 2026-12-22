import * as React from "react";

import { Checkbox as BaseCheckbox } from "@/components/ui/checkbox";
import { cn } from "@/lib/utils";

export interface CheckboxProps
  extends Omit<
    React.ComponentProps<typeof BaseCheckbox>,
    "checked" | "onCheckedChange"
  > {
  classNames?: Record<string, string>;
  color?: string;
  isDisabled?: boolean;
  isIndeterminate?: boolean;
  isSelected?: boolean;
  onValueChange?: (value: boolean) => void;
  size?: string;
}

export function Checkbox({
  children,
  className,
  classNames,
  id: idProp,
  isDisabled,
  isIndeterminate,
  isSelected,
  onValueChange,
  ...props
}: CheckboxProps & {
  children?: React.ReactNode;
}) {
  const autoId = React.useId();
  const checkboxId = idProp ?? autoId;

  const handleCheckedChange: React.ComponentProps<
    typeof BaseCheckbox
  >["onCheckedChange"] = (value: boolean | "indeterminate") => {
    if (isDisabled) return;
    onValueChange?.(value === true);
  };

  const checkedValue: boolean | "indeterminate" = isIndeterminate
    ? "indeterminate"
    : Boolean(isSelected);

  return (
    <div
      className={cn(
        "inline-flex items-center gap-2",
        isDisabled ? "opacity-50" : "",
        classNames?.base,
        className,
      )}
    >
      <BaseCheckbox
        checked={checkedValue}
        disabled={isDisabled}
        id={checkboxId}
        onCheckedChange={handleCheckedChange}
        {...props}
      />
      {children ? (
        <label
          className={cn(
            "text-sm select-none",
            isDisabled ? "cursor-not-allowed" : "cursor-pointer",
            classNames?.label,
          )}
          htmlFor={checkboxId}
          onClick={(event) => {
            if (isDisabled) {
              event.preventDefault();
              return;
            }
            const target = event.target as HTMLElement | null;
            if (target?.closest("a, button, input, select, textarea")) {
              event.preventDefault();
            }
          }}
        >
          {children}
        </label>
      ) : null}
    </div>
  );
}
