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
        "bg-[#1c1c21] text-zinc-100 hover:bg-[#26262d] border border-[#2c2c34]",
      outline:
        "bg-transparent text-zinc-200 hover:bg-[#1a1a1f] border border-[#26262b]",
      ghost: "bg-transparent text-zinc-300 hover:bg-[#1a1a1f] hover:text-white border border-transparent",
      danger:
        "bg-red-950/60 text-red-300 hover:bg-red-900/70 border border-red-800/60",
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
          "inline-flex items-center justify-center gap-1.5 font-medium transition-colors cursor-pointer disabled:opacity-75 disabled:cursor-not-allowed focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#e10600]/60",
          variants[variant],
          sizes[size],
          className
        )}
        {...props}
      />
    );
  }
);
Button.displayName = "Button";
