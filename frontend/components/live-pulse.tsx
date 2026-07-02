"use client";

import { useEffect, useRef } from "react";

type Series = { color: string; base: number; amp: number; freq: number; phase: number; speed: number };

// Three distinct consumption rhythms — the signature. Each line stands for a
// utility and moves at its own cadence, evoking the near-real-time data feed.
const SERIES: Series[] = [
  { color: "#e8930c", base: 0.36, amp: 0.13, freq: 1.7, phase: 0.0, speed: 0.45 }, // electricity
  { color: "#0ea5a4", base: 0.58, amp: 0.10, freq: 2.6, phase: 1.7, speed: 0.62 }, // water
  { color: "#ec5b2e", base: 0.78, amp: 0.11, freq: 1.2, phase: 3.4, speed: 0.35 }, // gas
];

function wave(x: number, t: number, s: Series) {
  // Sum of a few sines => organic, non-repeating-looking line.
  const a =
    Math.sin(x * s.freq + t * s.speed + s.phase) * 0.6 +
    Math.sin(x * s.freq * 2.3 + t * s.speed * 1.4 + s.phase) * 0.25 +
    Math.sin(x * s.freq * 0.5 - t * s.speed * 0.7) * 0.15;
  return s.base + a * s.amp;
}

export function LivePulse() {
  const ref = useRef<HTMLCanvasElement>(null);

  useEffect(() => {
    const canvas = ref.current;
    if (!canvas) return;
    const ctx = canvas.getContext("2d");
    if (!ctx) return;

    let raf = 0;
    let w = 0;
    let h = 0;
    const dpr = Math.min(window.devicePixelRatio || 1, 2);

    const resize = () => {
      const rect = canvas.getBoundingClientRect();
      w = rect.width;
      h = rect.height;
      canvas.width = Math.round(w * dpr);
      canvas.height = Math.round(h * dpr);
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    };
    resize();
    const ro = new ResizeObserver(resize);
    ro.observe(canvas);

    const reduce = window.matchMedia("(prefers-reduced-motion: reduce)").matches;

    const draw = (time: number) => {
      const t = time / 1000;
      ctx.clearRect(0, 0, w, h);

      // Faint horizontal grid — lighter in dark mode so it stays visible.
      const dark = document.documentElement.classList.contains("dark");
      ctx.strokeStyle = dark ? "rgba(255,255,255,0.06)" : "rgba(12,19,34,0.06)";
      ctx.lineWidth = 1;
      for (let i = 1; i < 5; i++) {
        const y = (h / 5) * i;
        ctx.beginPath();
        ctx.moveTo(0, y);
        ctx.lineTo(w, y);
        ctx.stroke();
      }

      const step = 6;
      for (const s of SERIES) {
        // Line.
        ctx.beginPath();
        let lastY = 0;
        for (let px = 0; px <= w; px += step) {
          const x = (px / w) * 6; // map to wave space
          const v = wave(x, t, s);
          const y = h - v * h;
          if (px === 0) ctx.moveTo(px, y);
          else ctx.lineTo(px, y);
          lastY = y;
        }
        ctx.strokeStyle = s.color;
        ctx.globalAlpha = 0.9;
        ctx.lineWidth = 2;
        ctx.lineJoin = "round";
        ctx.stroke();

        // Soft fill under the line.
        ctx.lineTo(w, h);
        ctx.lineTo(0, h);
        ctx.closePath();
        ctx.globalAlpha = 0.06;
        ctx.fillStyle = s.color;
        ctx.fill();

        // Leading "now" dot with glow.
        ctx.globalAlpha = 1;
        ctx.beginPath();
        ctx.arc(w - 1, lastY, 3.2, 0, Math.PI * 2);
        ctx.fillStyle = s.color;
        ctx.shadowColor = s.color;
        ctx.shadowBlur = 10;
        ctx.fill();
        ctx.shadowBlur = 0;
      }
      ctx.globalAlpha = 1;

      if (!reduce) raf = requestAnimationFrame(draw);
    };

    raf = requestAnimationFrame(draw);
    return () => {
      cancelAnimationFrame(raf);
      ro.disconnect();
    };
  }, []);

  return (
    <canvas
      ref={ref}
      className="h-full w-full"
      role="img"
      aria-label="Elektrik, su ve doğalgaz tüketiminin canlı akışını gösteren animasyon"
    />
  );
}
