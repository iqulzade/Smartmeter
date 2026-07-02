"use client";

import { useEffect, useMemo, useState } from "react";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { AppHeader } from "@/components/app-header";
import { ConsumptionChart } from "@/components/consumption-chart";
import { buttonStyles } from "@/components/ui/button";
import { Input } from "@/components/ui/field";
import { CheckIcon, ShieldIcon } from "@/components/icons";
import { cn } from "@/lib/utils";
import { api, ApiError, type ChartRange, type MeterView, type SeriesResponse } from "@/lib/api";
import { getAccessToken, clearTokens } from "@/lib/auth";
import { utilityMeta } from "@/lib/utility";

const RANGES: { key: ChartRange; label: string }[] = [
  { key: "day", label: "Gün" },
  { key: "week", label: "Hafta" },
  { key: "month", label: "Ay" },
  { key: "year", label: "Yıl" },
];

export default function MeterDetailPage() {
  const router = useRouter();
  const { id } = useParams<{ id: string }>();
  const [meter, setMeter] = useState<MeterView | null>(null);
  const [range, setRange] = useState<ChartRange>("week");
  const [series, setSeries] = useState<SeriesResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const [reportLoading, setReportLoading] = useState(false);
  const [reportErr, setReportErr] = useState("");

  const [verifyOpen, setVerifyOpen] = useState(false);
  const [identity, setIdentity] = useState("");
  const [subscriber, setSubscriber] = useState("");
  const [verifyLoading, setVerifyLoading] = useState(false);
  const [verifyMsg, setVerifyMsg] = useState("");

  function handleErr(err: unknown) {
    if (err instanceof ApiError && err.status === 401) {
      clearTokens();
      router.replace("/login");
      return;
    }
    setError(err instanceof ApiError ? err.message : "Veri yüklenemedi.");
  }

  useEffect(() => {
    const token = getAccessToken();
    if (!token) {
      router.replace("/login");
      return;
    }
    (async () => {
      try {
        const res = await api.meters(token);
        setMeter(res.meters.find((x) => x.id === id) ?? null);
      } catch (err) {
        handleErr(err);
      }
    })();
  }, [id, router]);

  useEffect(() => {
    const token = getAccessToken();
    if (!token) return;
    let active = true;
    setLoading(true);
    (async () => {
      try {
        const s = await api.series(id, range, token);
        if (active) setSeries(s);
      } catch (err) {
        handleErr(err);
      } finally {
        if (active) setLoading(false);
      }
    })();
    return () => {
      active = false;
    };
  }, [id, range]);

  async function downloadReport() {
    const token = getAccessToken();
    if (!token) return;
    setReportErr("");
    setReportLoading(true);
    try {
      const blob = await api.report(id, range, token);
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `rapor-${meter?.serial_number ?? id}-${range}.pdf`;
      a.click();
      URL.revokeObjectURL(url);
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        clearTokens();
        router.replace("/login");
        return;
      }
      if (err instanceof ApiError && err.status === 403) {
        setReportErr("PDF rapor Premium aboneliğe dahildir.");
      } else {
        setReportErr(err instanceof ApiError ? err.message : "Rapor indirilemedi.");
      }
    } finally {
      setReportLoading(false);
    }
  }

  async function submitVerify(e: React.FormEvent) {
    e.preventDefault();
    const token = getAccessToken();
    if (!token) return;
    setVerifyMsg("");
    setVerifyLoading(true);
    try {
      const res = await api.verifyOwnership(
        id,
        { identity_number: identity.trim(), subscriber_no: subscriber.trim() },
        token,
      );
      if (res.verified && meter) {
        setMeter({ ...meter, ownership_verified: true });
        setVerifyOpen(false);
      }
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        clearTokens();
        router.replace("/login");
        return;
      }
      setVerifyMsg(err instanceof ApiError ? err.message : "Doğrulama başarısız.");
    } finally {
      setVerifyLoading(false);
    }
  }

  const meta = meter ? utilityMeta[meter.utility_type] : null;
  const unit = series?.unit ?? meter?.unit ?? "";
  const total = useMemo(() => series?.points.reduce((a, p) => a + p.value, 0) ?? 0, [series]);
  const peak = useMemo(() => series?.points.reduce((a, p) => Math.max(a, p.value), 0) ?? 0, [series]);
  const cost = total * (series?.unit_price ?? 0);
  const tl = new Intl.NumberFormat("tr-TR", { style: "currency", currency: "TRY" });

  return (
    <div className="flex min-h-dvh flex-col">
      <AppHeader width="max-w-5xl">
        <Link href="/dashboard" className="text-sm text-ink-soft transition-colors hover:text-ink">
          ← Panel
        </Link>
      </AppHeader>

      <main className="mx-auto w-full max-w-5xl flex-1 px-5 py-10">
        {/* Title */}
        <div className="flex flex-wrap items-center gap-3">
          {meta && (
            <span
              className="inline-flex h-11 w-11 items-center justify-center rounded-xl"
              style={{ background: `color-mix(in srgb, ${meta.color} 16%, transparent)`, color: meta.color }}
            >
              <span className="h-2.5 w-2.5 rounded-full" style={{ background: meta.color }} />
            </span>
          )}
          <div>
            <h1 className="font-display text-2xl font-bold tracking-tight text-ink">
              {meta?.label ?? "Sayaç"}
            </h1>
            <p className="font-mono text-xs text-muted">
              {meter?.serial_number}
              {meter?.site_name ? ` · ${meter.site_name}` : ""}
              {meter?.city_name ? ` · ${meter.city_name}` : ""}
            </p>
          </div>
        </div>

        {error && (
          <div role="alert" className="mt-6 rounded-xl border border-danger/30 bg-danger/8 px-4 py-3 text-sm text-danger">
            {error}
          </div>
        )}

        {/* Ownership verification (E-Devlet) */}
        {meter && (
          <div className="mt-6 rounded-2xl border border-line bg-surface p-4">
            {meter.ownership_verified ? (
              <div className="flex items-center gap-2 text-sm font-medium text-success">
                <span className="inline-flex h-6 w-6 items-center justify-center rounded-full bg-success/15">
                  <CheckIcon className="h-4 w-4" />
                </span>
                E-Devlet ile sahiplik doğrulandı
              </div>
            ) : (
              <>
                <div className="flex flex-wrap items-center justify-between gap-3">
                  <div className="flex items-center gap-2 text-sm text-ink-soft">
                    <ShieldIcon className="h-5 w-5 text-muted" />
                    Sayaç sahipliği doğrulanmadı
                  </div>
                  <button
                    onClick={() => setVerifyOpen((v) => !v)}
                    className={buttonStyles("secondary")}
                  >
                    E-Devlet ile doğrula
                  </button>
                </div>

                {verifyOpen && (
                  <form onSubmit={submitVerify} className="mt-4 grid gap-3 border-t border-line pt-4 sm:grid-cols-[1fr_1fr_auto] sm:items-end">
                    <label className="block text-sm">
                      <span className="mb-1.5 block font-medium text-ink">T.C. Kimlik No</span>
                      <Input
                        inputMode="numeric"
                        maxLength={11}
                        value={identity}
                        onChange={(e) => setIdentity(e.target.value)}
                        placeholder="11 haneli"
                        required
                      />
                    </label>
                    <label className="block text-sm">
                      <span className="mb-1.5 block font-medium text-ink">Abone / Tesisat No</span>
                      <Input
                        value={subscriber}
                        onChange={(e) => setSubscriber(e.target.value)}
                        placeholder="Fatura üzerinde yazar"
                        required
                      />
                    </label>
                    <button type="submit" disabled={verifyLoading} className={buttonStyles("primary")}>
                      {verifyLoading ? "Doğrulanıyor…" : "Doğrula"}
                    </button>
                    {verifyMsg && (
                      <p role="alert" className="text-xs text-danger sm:col-span-3">
                        {verifyMsg}
                      </p>
                    )}
                    <p className="text-xs text-muted sm:col-span-3">
                      Bilgiler E-Devlet üzerinden doğrulanır; platformda saklanmaz.
                    </p>
                  </form>
                )}
              </>
            )}
          </div>
        )}

        {/* Range tabs + report */}
        <div className="mt-7 flex flex-wrap items-center justify-between gap-3">
          <div className="inline-flex rounded-full border border-line bg-surface p-1">
            {RANGES.map((r) => (
              <button
                key={r.key}
                onClick={() => setRange(r.key)}
                className={cn(
                  "rounded-full px-4 py-1.5 text-sm font-medium transition-colors",
                  range === r.key ? "bg-solid text-on-solid" : "text-ink-soft hover:text-ink",
                )}
              >
                {r.label}
              </button>
            ))}
          </div>
          <button onClick={downloadReport} disabled={reportLoading} className={buttonStyles("secondary")}>
            {reportLoading ? "Hazırlanıyor…" : "PDF rapor"}
          </button>
        </div>
        {reportErr && <p className="mt-2 text-xs text-danger">{reportErr}</p>}

        {/* Chart */}
        <div className="mt-5 rounded-2xl border border-line bg-surface p-5">
          {loading && !series ? (
            <div className="h-[320px] animate-pulse rounded-xl bg-surface-2" />
          ) : (
            <ConsumptionChart
              points={series?.points ?? []}
              unit={unit}
              range={range}
              color={meta?.color ?? "#0c1322"}
              unitPrice={series?.unit_price ?? 0}
            />
          )}
        </div>

        {/* Stats */}
        <div className="mt-5 grid gap-4 sm:grid-cols-3">
          <Stat label="Dönem toplamı" value={`${total.toFixed(1)} ${unit}`} />
          <Stat label="Dönem maliyeti" value={tl.format(cost)} accent={meta?.color} />
          <Stat label="En yüksek dilim" value={`${peak.toFixed(3)} ${unit}`} />
        </div>
      </main>
    </div>
  );
}

function Stat({ label, value, accent }: { label: string; value: string; accent?: string }) {
  return (
    <div className="rounded-2xl border border-line bg-surface p-5">
      <div className="eyebrow">{label}</div>
      <div
        className="mt-2 font-mono text-2xl font-semibold tabular-nums"
        style={{ color: accent ?? "var(--ink)" }}
      >
        {value}
      </div>
    </div>
  );
}
