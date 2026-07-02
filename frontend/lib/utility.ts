import type { MeterView } from "@/lib/api";

/** Shared per-utility label + concrete colors (hex so SVG/charts resolve them). */
export const utilityMeta: Record<MeterView["utility_type"], { label: string; color: string }> = {
  electricity: { label: "Elektrik", color: "#e8930c" },
  water: { label: "Su", color: "#0ea5a4" },
  natural_gas: { label: "Doğalgaz", color: "#ec5b2e" },
};
