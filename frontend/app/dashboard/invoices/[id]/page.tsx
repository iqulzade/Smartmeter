"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useParams, useRouter, useSearchParams } from "next/navigation";
import { AppHeader } from "@/components/app-header";
import { buttonStyles } from "@/components/ui/button";
import { api, ApiError, type Invoice } from "@/lib/api";
import { getAccessToken, clearTokens } from "@/lib/auth";
import { utilityMeta } from "@/lib/utility";
import { tl, statusMeta, periodLabel } from "@/lib/invoice";

function dateLabel(iso: string) {
  return new Date(iso).toLocaleDateString("tr-TR", { day: "2-digit", month: "long", year: "numeric" });
}

export default function InvoiceDetailPage() {
  const router = useRouter();
  const { id } = useParams<{ id: string }>();
  const paymentResult = useSearchParams().get("payment");
  const [inv, setInv] = useState<Invoice | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  useEffect(() => {
    const token = getAccessToken();
    if (!token) {
      router.replace("/login");
      return;
    }
    (async () => {
      try {
        setInv(await api.invoice(id, token));
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) {
          clearTokens();
          router.replace("/login");
          return;
        }
        setError(err instanceof ApiError ? err.message : "Fatura yüklenemedi.");
      } finally {
        setLoading(false);
      }
    })();
  }, [id, router]);

  const meta = inv ? utilityMeta[inv.utility_type] : null;
  const status = inv ? statusMeta[inv.status] : null;

  return (
    <div className="flex min-h-dvh flex-col">
      <AppHeader width="max-w-3xl">
        <Link href="/dashboard/invoices" className="text-sm text-ink-soft transition-colors hover:text-ink">
          ← Faturalar
        </Link>
      </AppHeader>

      <main className="mx-auto w-full max-w-3xl flex-1 px-5 py-10">
        {error && (
          <div role="alert" className="rounded-xl border border-danger/30 bg-danger/8 px-4 py-3 text-sm text-danger">
            {error}
          </div>
        )}

        {paymentResult === "success" && (
          <div role="status" className="mb-5 rounded-xl border border-success/30 bg-success/8 px-4 py-3 text-sm text-success">
            Ödemeniz alındı. Teşekkür ederiz.
          </div>
        )}
        {(paymentResult === "failed" || paymentResult === "error") && (
          <div role="alert" className="mb-5 rounded-xl border border-danger/30 bg-danger/8 px-4 py-3 text-sm text-danger">
            Ödeme tamamlanamadı. Lütfen tekrar deneyin.
          </div>
        )}

        {loading ? (
          <div className="h-96 animate-pulse rounded-2xl border border-line bg-surface-2" />
        ) : inv && meta && status ? (
          <article className="overflow-hidden rounded-2xl border border-line bg-surface">
            {/* Header band */}
            <div className="flex flex-wrap items-start justify-between gap-4 border-b border-line p-6">
              <div className="flex items-center gap-3">
                <span
                  className="inline-flex h-11 w-11 items-center justify-center rounded-xl"
                  style={{ background: `color-mix(in srgb, ${meta.color} 16%, transparent)`, color: meta.color }}
                >
                  <span className="h-2.5 w-2.5 rounded-full" style={{ background: meta.color }} />
                </span>
                <div>
                  <h1 className="font-display text-xl font-bold tracking-tight text-ink">
                    {meta.label} — {periodLabel(inv.period_start)}
                  </h1>
                  <p className="font-mono text-xs text-muted">{inv.invoice_number}</p>
                </div>
              </div>
              <span
                className="rounded-full px-3 py-1 text-sm font-medium"
                style={{ color: status.color, background: status.bg }}
              >
                {status.label}
              </span>
            </div>

            {/* Meta */}
            <dl className="grid grid-cols-2 gap-x-6 gap-y-4 border-b border-line p-6 text-sm sm:grid-cols-3">
              <Meta label="Sayaç" value={inv.serial_number} mono />
              <Meta label="Düzenlenme" value={dateLabel(inv.issued_at)} />
              <Meta label="Son ödeme" value={dateLabel(inv.due_date)} />
              {(inv.site_name || inv.city_name) && (
                <Meta label="Konum" value={[inv.site_name, inv.city_name].filter(Boolean).join(" · ")} />
              )}
              {inv.paid_at && <Meta label="Ödenme" value={dateLabel(inv.paid_at)} />}
            </dl>

            {/* Breakdown */}
            <div className="p-6">
              <div className="eyebrow">Tutar dökümü</div>
              <table className="mt-4 w-full text-sm">
                <tbody className="[&_td]:py-2.5 [&_tr]:border-b [&_tr]:border-line">
                  <Line
                    label={`Tüketim (${inv.consumption.toFixed(2)} ${inv.unit} × ${tl.format(inv.unit_price)})`}
                    value={tl.format(inv.subtotal)}
                  />
                  <Line label="Sabit / dağıtım bedeli" value={tl.format(inv.fixed_charge)} />
                  <Line
                    label={`KDV (%${Math.round(inv.tax_rate * 100)})`}
                    value={tl.format(inv.tax_amount)}
                  />
                </tbody>
                <tfoot>
                  <tr>
                    <td className="pt-4 font-display text-base font-semibold text-ink">Genel toplam</td>
                    <td
                      className="pt-4 text-right font-mono text-2xl font-bold tabular-nums"
                      style={{ color: meta.color }}
                    >
                      {tl.format(inv.total)}
                    </td>
                  </tr>
                </tfoot>
              </table>

              {/* Pay via İyzico hosted checkout */}
              {inv.status !== "paid" && (
                <div className="mt-6 flex flex-wrap items-center justify-between gap-3 rounded-xl bg-surface-2 p-4">
                  <p className="text-sm text-ink-soft">İyzico ile güvenli online ödeme.</p>
                  <Link href={`/dashboard/invoices/${inv.id}/pay`} className={buttonStyles("primary")}>
                    Öde {tl.format(inv.total)}
                  </Link>
                </div>
              )}
            </div>
          </article>
        ) : null}
      </main>
    </div>
  );
}

function Meta({ label, value, mono }: { label: string; value: string; mono?: boolean }) {
  return (
    <div>
      <dt className="eyebrow">{label}</dt>
      <dd className={`mt-1 text-ink ${mono ? "font-mono text-xs" : ""}`}>{value}</dd>
    </div>
  );
}

function Line({ label, value }: { label: string; value: string }) {
  return (
    <tr>
      <td className="text-ink-soft">{label}</td>
      <td className="text-right font-mono tabular-nums text-ink">{value}</td>
    </tr>
  );
}
