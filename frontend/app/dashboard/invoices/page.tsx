"use client";

import { useEffect, useMemo, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { AppHeader } from "@/components/app-header";
import { BoltIcon, DropIcon, FlameIcon } from "@/components/icons";
import { api, ApiError, type Invoice } from "@/lib/api";
import { getAccessToken, clearTokens } from "@/lib/auth";
import { tl, statusMeta, periodLabel } from "@/lib/invoice";

const ICONS = {
  electricity: BoltIcon,
  water: DropIcon,
  natural_gas: FlameIcon,
} as const;

const LABELS = {
  electricity: "Elektrik",
  water: "Su",
  natural_gas: "Doğalgaz",
} as const;

export default function InvoicesPage() {
  const router = useRouter();
  const [invoices, setInvoices] = useState<Invoice[] | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    const token = getAccessToken();
    if (!token) {
      router.replace("/login");
      return;
    }
    (async () => {
      try {
        const res = await api.invoices(token);
        setInvoices(res.invoices);
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) {
          clearTokens();
          router.replace("/login");
          return;
        }
        setError(err instanceof ApiError ? err.message : "Faturalar yüklenemedi.");
        setInvoices([]);
      }
    })();
  }, [router]);

  const outstanding = useMemo(
    () =>
      (invoices ?? [])
        .filter((i) => i.status !== "paid")
        .reduce((sum, i) => sum + i.total, 0),
    [invoices],
  );

  return (
    <div className="flex min-h-dvh flex-col">
      <AppHeader width="max-w-5xl">
        <Link href="/dashboard" className="text-sm text-ink-soft transition-colors hover:text-ink">
          ← Panel
        </Link>
      </AppHeader>

      <main className="mx-auto w-full max-w-5xl flex-1 px-5 py-10">
        <p className="eyebrow">Faturalar</p>
        <h1 className="mt-2 font-display text-3xl font-bold tracking-tight text-ink">
          Faturalarınız
        </h1>
        <p className="mt-2 text-ink-soft">Aylık elektrik, su ve doğalgaz faturaları.</p>

        {error && (
          <div role="alert" className="mt-6 rounded-xl border border-danger/30 bg-danger/8 px-4 py-3 text-sm text-danger">
            {error}
          </div>
        )}

        {/* Outstanding banner */}
        {invoices && invoices.length > 0 && (
          <div className="mt-7 flex flex-wrap items-end justify-between gap-3 rounded-2xl border border-line bg-surface p-5">
            <div>
              <div className="eyebrow">Ödenmemiş toplam</div>
              <div className="mt-2 font-mono text-3xl font-semibold tabular-nums text-ink">
                {tl.format(outstanding)}
              </div>
            </div>
            <div className="text-sm text-muted">
              {invoices.filter((i) => i.status !== "paid").length} fatura bekliyor
            </div>
          </div>
        )}

        {invoices === null ? (
          <SkeletonList />
        ) : invoices.length === 0 ? (
          <EmptyState />
        ) : (
          <ul className="mt-5 space-y-3">
            {invoices.map((inv) => (
              <InvoiceRow key={inv.id} invoice={inv} />
            ))}
          </ul>
        )}
      </main>
    </div>
  );
}

function InvoiceRow({ invoice: inv }: { invoice: Invoice }) {
  const Icon = ICONS[inv.utility_type];
  const meta = statusMeta[inv.status];
  return (
    <li>
      <Link
        href={`/dashboard/invoices/${inv.id}`}
        className="flex items-center gap-4 rounded-2xl border border-line bg-surface p-4 transition-colors duration-200 hover:border-line-strong"
      >
        <span className="inline-flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-surface-2 text-ink-soft">
          <Icon className="h-5 w-5" />
        </span>
        <div className="min-w-0 flex-1">
          <div className="font-medium text-ink">
            {LABELS[inv.utility_type]} · {periodLabel(inv.period_start)}
          </div>
          <div className="truncate font-mono text-xs text-muted">{inv.invoice_number}</div>
        </div>
        <span
          className="shrink-0 rounded-full px-2.5 py-1 text-xs font-medium"
          style={{ color: meta.color, background: meta.bg }}
        >
          {meta.label}
        </span>
        <div className="shrink-0 text-right font-mono text-lg font-semibold tabular-nums text-ink">
          {tl.format(inv.total)}
        </div>
      </Link>
    </li>
  );
}

function SkeletonList() {
  return (
    <div className="mt-5 space-y-3">
      {[0, 1, 2, 3].map((i) => (
        <div key={i} className="h-[72px] animate-pulse rounded-2xl border border-line bg-surface-2" />
      ))}
    </div>
  );
}

function EmptyState() {
  return (
    <div className="mt-8 rounded-2xl border border-dashed border-line-strong bg-surface p-10 text-center">
      <h2 className="font-display text-lg font-semibold text-ink">Henüz faturanız yok</h2>
      <p className="mx-auto mt-2 max-w-md text-sm text-ink-soft">
        Faturalar tüketim verinizden aylık olarak üretilir. Demo verisi için
        generator&rsquo;ı çalıştırın.
      </p>
    </div>
  );
}
