"use client";

import {
  Area,
  AreaChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import type { ChartRange, SeriesPoint } from "@/lib/api";

function tickLabel(iso: string, range: ChartRange) {
  const d = new Date(iso);
  if (range === "day") return d.toLocaleTimeString("tr-TR", { hour: "2-digit", minute: "2-digit" });
  if (range === "year") return d.toLocaleDateString("tr-TR", { month: "short" });
  return d.toLocaleDateString("tr-TR", { day: "2-digit", month: "2-digit" });
}

function fullLabel(iso: string, range: ChartRange) {
  const d = new Date(iso);
  if (range === "day") return d.toLocaleString("tr-TR", { hour: "2-digit", minute: "2-digit", day: "2-digit", month: "long" });
  if (range === "year") return d.toLocaleDateString("tr-TR", { month: "long", year: "numeric" });
  return d.toLocaleDateString("tr-TR", { day: "2-digit", month: "long", year: "numeric" });
}

const tl = new Intl.NumberFormat("tr-TR", {
  style: "currency",
  currency: "TRY",
  maximumFractionDigits: 0,
});

export function ConsumptionChart({
  points,
  unit,
  range,
  color,
  unitPrice = 0,
}: {
  points: SeriesPoint[];
  unit: string;
  range: ChartRange;
  color: string;
  unitPrice?: number;
}) {
  if (points.length === 0) {
    return (
      <div className="flex h-[320px] items-center justify-center rounded-xl border border-dashed border-line-strong text-sm text-muted">
        Bu dönem için veri yok
      </div>
    );
  }

  return (
    <div className="h-[320px] w-full">
      <ResponsiveContainer width="100%" height="100%">
        <AreaChart data={points} margin={{ top: 8, right: 12, bottom: 0, left: -8 }}>
          <defs>
            <linearGradient id="fill" x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor={color} stopOpacity={0.28} />
              <stop offset="100%" stopColor={color} stopOpacity={0.02} />
            </linearGradient>
          </defs>
          <CartesianGrid stroke="var(--line)" vertical={false} />
          <XAxis
            dataKey="bucket"
            tickFormatter={(v) => tickLabel(v, range)}
            tick={{ fill: "var(--muted)", fontSize: 12 }}
            tickLine={false}
            axisLine={{ stroke: "var(--line)" }}
            minTickGap={24}
          />
          <YAxis
            tick={{ fill: "var(--muted)", fontSize: 12 }}
            tickLine={false}
            axisLine={false}
            width={48}
          />
          <Tooltip
            cursor={{ stroke: "var(--line-strong)" }}
            contentStyle={{
              borderRadius: 12,
              border: "1px solid var(--line)",
              background: "var(--surface)",
              color: "var(--ink)",
              fontSize: 13,
              boxShadow: "0 8px 24px -12px var(--shadow-color)",
            }}
            labelStyle={{ color: "var(--muted)" }}
            itemStyle={{ color: "var(--ink)" }}
            labelFormatter={(v) => fullLabel(String(v), range)}
            formatter={(value) => {
              const n = Number(value);
              const cost = unitPrice > 0 ? ` · ${tl.format(n * unitPrice)}` : "";
              return [`${n.toFixed(3)} ${unit}${cost}`, "Tüketim"];
            }}
          />
          <Area
            type="monotone"
            dataKey="value"
            stroke={color}
            strokeWidth={2}
            fill="url(#fill)"
            animationDuration={400}
          />
        </AreaChart>
      </ResponsiveContainer>
    </div>
  );
}
