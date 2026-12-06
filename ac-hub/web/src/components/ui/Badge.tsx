import * as React from "react";
import { cn } from "@/lib/cn";

export interface BadgeProps extends React.HTMLAttributes<HTMLSpanElement> {
  variant?: "default" | "accent" | "purple" | "green" | "yellow" | "red" | "outline";
}

export function Badge({ className, variant = "default", ...props }: BadgeProps) {
  const styles: Record<NonNullable<BadgeProps["variant"]>, string> = {
    default:
      "bg-[var(--badge-default-bg)] text-[var(--badge-default-text)] border-[var(--badge-default-border)]",
    accent:
      "bg-[var(--badge-accent-bg)] text-[var(--badge-accent-text)] border-[var(--badge-accent-border)]",
    purple:
      "bg-[var(--badge-purple-bg)] text-[var(--badge-purple-text)] border-[var(--badge-purple-border)]",
    green:
      "bg-[var(--badge-green-bg)] text-[var(--badge-green-text)] border-[var(--badge-green-border)]",
    yellow:
      "bg-[var(--badge-yellow-bg)] text-[var(--badge-yellow-text)] border-[var(--badge-yellow-border)]",
    red:
      "bg-[var(--badge-red-bg)] text-[var(--badge-red-text)] border-[var(--badge-red-border)]",
    outline: "bg-transparent text-[var(--text-secondary)] border-[var(--border-strong)]",
  };

  return (
    <span
      className={cn(
        "inline-flex items-center gap-1 rounded border px-2 py-0.5 text-xs font-medium leading-4",
        styles[variant],
        className
      )}
      {...props}
    />
  );
}
