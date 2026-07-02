import type { InvoiceStatus } from "@/lib/api";

/** Turkish lira formatter (with kuruş) shared across invoice views. */
export const tl = new Intl.NumberFormat("tr-TR", {
  style: "currency",
  currency: "TRY",
});

/** Per-status label + token-based colors for badges. */
export const statusMeta: Record<InvoiceStatus, { label: string; color: string; bg: string }> = {
  paid: { label: "Ödendi", color: "var(--success)", bg: "color-mix(in srgb, var(--success) 12%, transparent)" },
  unpaid: { label: "Bekliyor", color: "var(--ink-soft)", bg: "var(--surface-2)" },
  overdue: { label: "Gecikti", color: "var(--danger)", bg: "color-mix(in srgb, var(--danger) 12%, transparent)" },
};

/** Format a billing period (period_start) as e.g. "Mayıs 2026". */
export function periodLabel(iso: string): string {
  return new Date(iso).toLocaleDateString("tr-TR", { month: "long", year: "numeric" });
}
