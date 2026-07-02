import Link from "next/link";
import { cn } from "@/lib/utils";

/**
 * Brand mark: three ascending bars in the utility colors (electricity /
 * water / gas) — the identity is literally the three things we measure.
 */
export function Logo({ className }: { className?: string }) {
  return (
    <Link
      href="/"
      className={cn("group inline-flex items-center gap-2.5", className)}
      aria-label="SmartMeter ana sayfa"
    >
      <span
        aria-hidden
        className="grid grid-cols-3 items-end gap-[3px] h-6 w-6 transition-transform duration-300 group-hover:-translate-y-px"
      >
        <span className="rounded-[2px] bg-elec" style={{ height: "60%" }} />
        <span className="rounded-[2px] bg-water" style={{ height: "100%" }} />
        <span className="rounded-[2px] bg-gas" style={{ height: "78%" }} />
      </span>
      <span className="font-display text-[1.15rem] font-bold tracking-tight text-ink">
        Smart<span className="text-muted">Meter</span>
      </span>
    </Link>
  );
}
