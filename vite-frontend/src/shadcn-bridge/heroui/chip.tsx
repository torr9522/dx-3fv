import * as React from "react";

import { Badge } from "@/components/ui/badge";
import { cn } from "@/lib/utils";

type ChipColor =
  | "default"
  | "primary"
  | "secondary"
  | "success"
  | "warning"
  | "danger";
type ChipVariant = "solid" | "flat" | "light" | "bordered";
type ChipSize = "sm" | "md" | "lg";

export interface ChipProps extends React.ComponentProps<"span"> {
  color?: ChipColor;
  size?: ChipSize;
  variant?: ChipVariant;
}

function colorVariant(color: ChipColor) {
  if (color === "danger") {
    return "destructive" as const;
  }
  if (color === "success") {
    return "success" as const;
  }
  if (color === "warning") {
    return "warning" as const;
  }
  if (color === "secondary") {
    return "secondary" as const;
  }

  return "default" as const;
}

function borderedToneClass(color: ChipColor): string {
  switch (color) {
    case "primary":
      return "border-primary/50 text-primary bg-transparent";
    case "secondary":
      return "border-secondary/50 text-secondary bg-transparent";
    case "success":
      return "border-success/50 text-success bg-transparent";
    case "warning":
      return "border-warning/50 text-warning bg-transparent";
    case "danger":
      return "border-danger/50 text-danger bg-transparent";
    default:
      return "border-default-300 text-default-700 dark:border-default-600 dark:text-default-200 bg-transparent";
  }
}

export function Chip({
  children,
  className,
  color = "default",
  size = "md",
  variant = "solid",
  ...props
}: ChipProps) {
  const isBordered = variant === "bordered";

  return (
    <Badge
      className={cn(
        variant === "flat" || variant === "light" ? "bg-opacity-15" : "",
        isBordered ? borderedToneClass(color) : "",
        size === "sm" ? "px-2 py-0 text-[10px]" : "",
        size === "lg" ? "px-3 py-1 text-sm" : "",
        className,
      )}
      variant={isBordered ? "outline" : colorVariant(color)}
      {...props}
    >
      {children}
    </Badge>
  );
}
