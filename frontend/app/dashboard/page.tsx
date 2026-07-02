"use client";

import { useEffect, useState, useCallback } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { AppHeader } from "@/components/app-header";
import { Button } from "@/components/ui/button";
import { BoltIcon, DropIcon, FlameIcon, GaugeIcon } from "@/components/icons";
import { api, ApiError, type MeterView } from "@/lib/api";
import { getAccessToken, clearTokens } from "@/lib/auth";

const META: Record<MeterView["utility_type"], { label: string; color: string; Icon: typeof BoltIcon }> = {
  electricity: { label: "Elektrik", color: "var(--elec)", Icon: BoltIcon },
  water: { label: "Su", color: "var(--water)", Icon: DropIcon },
  natural_gas: { label: "Doğalgaz", color: "var(--gas)", Icon: FlameIcon },
};

export default function DashboardPage() {
  const router = useRouter();
  const [meters, setMeters] = useState<MeterView[] | null>(null);
  const [name, setName] = useState<string>("");
  const [error, setError] = useState("");

  useEffect(() => {
    const token = getAccessToken();
    if (!token) {
      router.replace("/login");
      return;
    }
    (async () => {
      try {
        const me = await api.me(token);
        setName(String(me.full_name ?? ""));
        const res = await api.meters(token);
        setMeters(res.meters);
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) {
          clearTokens();
          router.replace("/login");
          return;
        }
        setError(err instanceof ApiError ? err.message : "Veriler yüklenemedi.");
        setMeters([]);
      }
    })();
  }, [router]);

  function logout() {
    clearTokens();
    router.replace("/");
  }

  return (
    <div className="flex min-h-dvh flex-col">
      <AppHeader>
        <Link href="/dashboard/invoices" className="text-sm text-ink-soft transition-colors hover:text-ink">
          Faturalar
        </Link>
        <Link href="/dashboard/subscription" className="text-sm text-ink-soft transition-colors hover:text-ink">
          Abonelik
        </Link>
        {name && <span className="hidden text-sm text-ink-soft sm:inline">{name}</span>}
        <Button variant="secondary" onClick={logout}>
          Çıkış
        </Button>
      </AppHeader>

      <main className="mx-auto w-full max-w-6xl flex-1 px-5 py-10">
        <p className="eyebrow">Panel</p>
        <h1 className="mt-2 font-display text-3xl font-bold tracking-tight text-ink">
          Sayaçlarınız
        </h1>
        <p className="mt-2 text-ink-soft">Son okumalar her birkaç saniyede bir güncellenir.</p>

        {error && (
          <div role="alert" className="mt-6 rounded-xl border border-danger/30 bg-danger/8 px-4 py-3 text-sm text-danger">
            {error}
          </div>
        )}

        {meters === null ? (
          <SkeletonGrid />
        ) : meters.length === 0 ? (
          <EmptyState />
        ) : (
          <div className="mt-8 grid gap-5 sm:grid-cols-2 lg:grid-cols-3">
            {meters.map((m) => (
              <MeterCard key={m.id} meter={m} />
            ))}
          </div>
        )}
      </main>
    </div>
  );
}

function MeterCard({ meter }: { meter: MeterView }) {
  const meta = META[meter.utility_type];
  const [reading, setReading] = useState<{ value: number; time: string; source: string } | null>(null);
  const [stale, setStale] = useState(false);

  const poll = useCallback(async () => {
    const token = getAccessToken();
    if (!token) return;
    try {
      const r = await api.latest(meter.id, token);
      setReading({ value: r.value, time: r.time, source: r.source });
      setStale(false);
    } catch (err) {
      if (err instanceof ApiError && err.status === 404) setReading(null);
      else setStale(true);
    }
  }, [meter.id]);

  useEffect(() => {
    poll();
    const id = setInterval(poll, 5000);
    return () => clearInterval(id);
  }, [poll]);

  return (
    <Link
      href={`/dashboard/meters/${meter.id}`}
      className="block rounded-2xl border border-line bg-surface p-5 transition-colors duration-200 hover:border-line-strong"
    >
      <div className="flex items-center gap-3">
        <span
          className="inline-flex h-10 w-10 items-center justify-center rounded-xl"
          style={{ background: `color-mix(in srgb, ${meta.color} 14%, transparent)`, color: meta.color }}
        >
          <meta.Icon className="h-5 w-5" />
        </span>
        <div className="min-w-0">
          <div className="font-medium text-ink">{meta.label}</div>
          <div className="truncate font-mono text-xs text-muted">{meter.serial_number}</div>
        </div>
      </div>

      <div className="mt-5 flex items-end justify-between">
        <div>
          <div className="font-mono text-3xl font-semibold tabular-nums text-ink">
            {reading ? reading.value.toFixed(3) : "—"}
          </div>
          <div className="mt-1 font-mono text-xs text-muted">{meter.unit} / 15 dk</div>
        </div>
        {reading && (
          <span
            className="inline-flex items-center gap-1.5 rounded-full border border-line px-2.5 py-1 font-mono text-[0.7rem] text-ink-soft"
            title={new Date(reading.time).toLocaleString("tr-TR")}
          >
            <span className={`h-1.5 w-1.5 rounded-full ${stale ? "bg-muted" : "bg-success"}`} />
            {reading.source === "manual" ? "manuel" : "canlı"}
          </span>
        )}
      </div>

      {meter.site_name && (
        <div className="mt-4 flex items-center gap-1.5 border-t border-line pt-3 text-xs text-muted">
          <GaugeIcon className="h-4 w-4" />
          {[meter.site_name, meter.city_name].filter(Boolean).join(" · ")}
        </div>
      )}
    </Link>
  );
}

function SkeletonGrid() {
  return (
    <div className="mt-8 grid gap-5 sm:grid-cols-2 lg:grid-cols-3">
      {[0, 1, 2].map((i) => (
        <div key={i} className="h-44 animate-pulse rounded-2xl border border-line bg-surface-2" />
      ))}
    </div>
  );
}

function EmptyState() {
  return (
    <div className="mt-8 rounded-2xl border border-dashed border-line-strong bg-surface p-10 text-center">
      <h2 className="font-display text-lg font-semibold text-ink">Henüz sayacınız yok</h2>
      <p className="mx-auto mt-2 max-w-md text-sm text-ink-soft">
        Demo verisi için generator&rsquo;ı çalıştırın; bir binanın elektrik, su ve
        doğalgaz sayaçları hesabınıza atanır ve canlı okumalar akmaya başlar.
      </p>
      <code className="mt-4 inline-block rounded-lg bg-surface-2 px-3 py-2 font-mono text-xs text-ink-soft">
        docker compose --profile tools run --rm generator -mode=all
      </code>
    </div>
  );
}
