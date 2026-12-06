import * as React from "react";
import { cn } from "@/lib/cn";

export interface ButtonProps extends React.ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: "primary" | "secondary" | "outline" | "ghost" | "danger";
  size?: "sm" | "md" | "lg";
}

export const Button = React.forwardRef<HTMLButtonElement, ButtonProps>(
  ({ className, variant = "secondary", size = "md", type = "button", ...props }, ref) => {
    const variants: Record<NonNullable<ButtonProps["variant"]>, string> = {
      primary:
        "bg-[#e10600] text-white hover:bg-[#ff1e17] border border-[#e10600] shadow-sm shadow-[#e10600]/20",
      secondary:
        "bg-[var(--bg-elevated)] text-[color:var(--text-primary)] hover:bg-[var(--bg-hover)] border border-[var(--border-strong)]",
      outline:
        "bg-transparent text-[color:var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[color:var(--text-primary)] border border-[var(--border-subtle)]",
      ghost:
        "bg-transparent text-[color:var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[color:var(--text-primary)] border border-transparent",
      danger:
        "bg-[var(--btn-danger-bg)] text-[color:var(--btn-danger-text)] hover:bg-[var(--btn-danger-hover)] border border-[var(--btn-danger-border)]",
    };

    const sizes: Record<NonNullable<ButtonProps["size"]>, string> = {
      sm: "h-8 px-2.5 text-xs rounded-md",
      md: "h-9 px-3.5 text-sm rounded-md",
      lg: "h-10 px-4 text-sm rounded-md",
    };

    return (
      <button
        ref={ref}
        type={type}
        className={cn(
          "inline-flex items-center justify-center gap-1.5 font-medium whitespace-nowrap shrink-0 transition-colors cursor-pointer disabled:opacity-75 disabled:cursor-not-allowed focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#e10600]/60",
          sizes[size],
          variants[variant],
          className
        )}
        {...props}
      />
    );
  }
);
Button.displayName = "Button";
