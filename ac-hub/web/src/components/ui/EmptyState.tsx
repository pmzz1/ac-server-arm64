import type { LucideIcon } from "lucide-react";
import { cn } from "@/lib/cn";

interface EmptyStateProps {
  icon: LucideIcon;
  title: string;
  description?: string;
  className?: string;
}

export function EmptyState({ icon: Icon, title, description, className }: EmptyStateProps) {
  return (
    <div
      className={cn(
        "flex flex-col items-center justify-center gap-2 px-4 py-10 text-center",
        className
      )}
    >
      <Icon className="size-8 text-zinc-500" />
      <p className="text-base font-medium text-zinc-300">{title}</p>
      {description && (
        <p className="max-w-md text-sm text-zinc-400 leading-relaxed">{description}</p>
      )}
    </div>
  );
}
