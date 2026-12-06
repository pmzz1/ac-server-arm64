import * as React from "react";
import { cn } from "@/lib/cn";

export interface BadgeProps extends React.HTMLAttributes<HTMLSpanElement> {
  variant?: "default" | "accent" | "purple" | "green" | "yellow" | "red" | "outline";
}

export function Badge({ className, variant = "default", ...props }: BadgeProps) {
  const styles: Record<NonNullable<BadgeProps["variant"]>, string> = {
    default: "bg-zinc-800/90 text-zinc-200 border-zinc-700/80",
    accent: "bg-[#e10600]/15 text-[#ff4b45] border-[#e10600]/40",
    purple: "bg-[#a855f7]/15 text-[#c084fc] border-[#a855f7]/40",
    green: "bg-[#22c55e]/15 text-[#4ade80] border-[#22c55e]/40",
    yellow: "bg-[#eab308]/15 text-[#facc15] border-[#eab308]/40",
    red: "bg-red-500/15 text-red-400 border-red-500/40",
    outline: "bg-transparent text-zinc-300 border-[#2e2e36]",
  };

  return (
    <span
      className={cn(
        "inline-flex items-center gap-1 rounded border px-2 py-0.5 text-[11px] font-medium leading-4",
        styles[variant],
        className
      )}
      {...props}
    />
  );
}
