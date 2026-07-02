"use client";

import { useEffect, useRef, useState } from "react";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { AppHeader } from "@/components/app-header";
import { api, ApiError } from "@/lib/api";
import { getAccessToken, clearTokens } from "@/lib/auth";

/**
 * Inject provider HTML and execute its <script> tags. Setting innerHTML alone
 * does not run scripts, so we recreate each script node.
 */
function injectWithScripts(container: HTMLElement, html: string) {
  container.innerHTML = `<div id="iyzipay-checkout-form" class="responsive"></div>${html}`;
  container.querySelectorAll("script").forEach((old) => {
    const s = document.createElement("script");
    for (const attr of Array.from(old.attributes)) s.setAttribute(attr.name, attr.value);
    s.text = old.textContent ?? "";
    old.replaceWith(s);
  });
}

export default function PayInvoicePage() {
  const router = useRouter();
  const { id } = useParams<{ id: string }>();
  const formRef = useRef<HTMLDivElement>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  useEffect(() => {
    const token = getAccessToken();
    if (!token) {
      router.replace("/login");
      return;
    }
    let active = true;
    (async () => {
      try {
        const res = await api.payInvoice(id, token);
        if (!active) return;
        if (formRef.current) injectWithScripts(formRef.current, res.form_content);
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) {
          clearTokens();
          router.replace("/login");
          return;
        }
        if (err instanceof ApiError && err.status === 409) {
          // Already paid — send the user back to the invoice.
          router.replace(`/dashboard/invoices/${id}?payment=success`);
          return;
        }
        setError(err instanceof ApiError ? err.message : "Ödeme başlatılamadı.");
      } finally {
        if (active) setLoading(false);
      }
    })();
    return () => {
      active = false;
    };
  }, [id, router]);

  return (
    <div className="flex min-h-dvh flex-col">
      <AppHeader width="max-w-2xl">
        <Link href={`/dashboard/invoices/${id}`} className="text-sm text-ink-soft transition-colors hover:text-ink">
          ← Fatura
        </Link>
      </AppHeader>

      <main className="mx-auto w-full max-w-2xl flex-1 px-5 py-10">
        <p className="eyebrow">Ödeme</p>
        <h1 className="mt-2 font-display text-2xl font-bold tracking-tight text-ink">Güvenli Ödeme</h1>
        <p className="mt-2 text-sm text-ink-soft">
          Kart bilgileriniz İyzico tarafından işlenir; platforma iletilmez.
        </p>

        {error && (
          <div role="alert" className="mt-6 rounded-xl border border-danger/30 bg-danger/8 px-4 py-3 text-sm text-danger">
            {error}
          </div>
        )}

        {loading && (
          <div className="mt-6 h-64 animate-pulse rounded-2xl border border-line bg-surface-2" />
        )}

        {/* Provider form renders here (İyzico Checkout Form / mock). */}
        <div ref={formRef} className="mt-6 rounded-2xl border border-line bg-surface p-5" />
      </main>
    </div>
  );
}
