import { cn } from "@/lib/utils";
import type { ButtonHTMLAttributes } from "react";

type Variant = "primary" | "secondary" | "ghost";
type Size = "md" | "lg";

const variants: Record<Variant, string> = {
  // Generic CTAs use the solid contrasting surface (ink in light, light in
  // dark) so they stay legible in both themes — accents stay reserved for data.
  primary:
    "bg-solid text-on-solid hover:opacity-90 active:translate-y-px shadow-[0_1px_2px_var(--shadow-color)]",
  secondary:
    "bg-surface text-ink border border-line-strong hover:border-ink hover:bg-surface-2",
  ghost: "text-ink hover:bg-surface-2",
};

const sizes: Record<Size, string> = {
  md: "h-10 px-4 text-[0.92rem]",
  lg: "h-12 px-6 text-[1rem]",
};

/** Shared button styling, usable on <button> or <Link className={...}>. */
export function buttonStyles(variant: Variant = "primary", size: Size = "md") {
  return cn(
    "inline-flex items-center justify-center gap-2 rounded-full font-medium",
    "transition-all duration-200 ease-out select-none cursor-pointer",
    "disabled:opacity-50 disabled:pointer-events-none whitespace-nowrap",
    variants[variant],
    sizes[size],
  );
}

interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: Variant;
  size?: Size;
}

export function Button({
  variant = "primary",
  size = "md",
  className,
  ...props
}: ButtonProps) {
  return <button className={cn(buttonStyles(variant, size), className)} {...props} />;
}
