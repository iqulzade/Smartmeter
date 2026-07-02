"use client";

import { useEffect, useState } from "react";
import { LivePulse } from "@/components/live-pulse";
import { BoltIcon, DropIcon, FlameIcon } from "@/components/icons";

type Row = {
  key: string;
  label: string;
  unit: string;
  color: string;
  Icon: typeof BoltIcon;
  base: number;
};

const ROWS: Row[] = [
  { key: "e", label: "Elektrik", unit: "kWh", color: "var(--elec)", Icon: BoltIcon, base: 0.94 },
  { key: "w", label: "Su", unit: "m³", color: "var(--water)", Icon: DropIcon, base: 0.12 },
  { key: "g", label: "Doğalgaz", unit: "m³", color: "var(--gas)", Icon: FlameIcon, base: 0.21 },
];

function jitter(base: number) {
  return Math.max(0, base * (0.78 + Math.random() * 0.5));
}

/** The hero's signature: a live multi-utility feed (canvas pulse + ticking readouts). */
export function LivePanel() {
  const [vals, setVals] = useState(() => ROWS.map((r) => r.base));

  useEffect(() => {
    const reduce = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    if (reduce) return;
    const id = setInterval(() => setVals(ROWS.map((r) => jitter(r.base))), 2200);
    return () => clearInterval(id);
  }, []);

  return (
    <div className="overflow-hidden rounded-[20px] border border-line bg-surface shadow-[0_24px_60px_-30px_var(--shadow-color)]">
      <div className="flex items-center justify-between border-b border-line px-5 py-3">
        <span className="font-mono text-xs tracking-wider text-muted">SAYAÇ AKIŞI</span>
        <span className="inline-flex items-center gap-2 font-mono text-xs text-ink">
          <span className="relative flex h-2 w-2">
            <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-success opacity-70" />
            <span className="relative inline-flex h-2 w-2 rounded-full bg-success" />
          </span>
          CANLI
        </span>
      </div>

      <div className="h-44 px-2 pt-3 sm:h-52">
        <LivePulse />
      </div>

      <div className="divide-y divide-line border-t border-line">
        {ROWS.map((r, i) => (
          <div key={r.key} className="flex items-center gap-3 px-5 py-3">
            <span
              className="inline-flex h-8 w-8 items-center justify-center rounded-lg"
              style={{ background: `color-mix(in srgb, ${r.color} 14%, transparent)`, color: r.color }}
            >
              <r.Icon className="h-[18px] w-[18px]" />
            </span>
            <span className="flex-1 text-sm text-ink-soft">{r.label}</span>
            <span className="font-mono text-sm font-medium text-ink tabular-nums">
              {vals[i].toFixed(3)}
            </span>
            <span className="w-8 text-right font-mono text-xs text-muted">{r.unit}</span>
          </div>
        ))}
      </div>
    </div>
  );
}
