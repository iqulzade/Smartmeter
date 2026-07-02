"use client";

import { Suspense, useEffect, useRef, useState } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { AppHeader } from "@/components/app-header";
import { buttonStyles } from "@/components/ui/button";
import { CheckIcon, SparkIcon } from "@/components/icons";
import { api, ApiError, type Plan, type SubscriptionResponse } from "@/lib/api";
import { getAccessToken, getRefreshToken, saveTokens, clearTokens } from "@/lib/auth";

const PLAN_LABELS: Record<Plan, string> = {
  free: "Free",
  premium: "Premium",
  site: "Site",
  business: "İşletme",
  enterprise: "Kurumsal",
};

const FEATURE_LABELS: Record<string, string> = {
  lstm_forecast: "LSTM tüketim tahmini",
  anomaly_detection: "Anomali tespiti (kaçak/sızıntı)",
  pdf_report: "PDF tüketim raporu",
  renewable_module: "Yenilenebilir enerji modülü",
  multi_meter: "Çoklu sayaç yönetimi",
};

const PREMIUM_PERKS = [
  "LSTM ile 7/30/90 günlük tüketim ve fatura tahmini",
  "Anomali tespiti: kaçak kullanım, su sızıntısı, gaz kaçağı",
  "PDF tüketim raporu indirme",
  "Yenilenebilir enerji modülü",
];

/** Inject provider HTML and execute its <script> tags (İyzico Checkout Form). */
function injectWithScripts(container: HTMLElement, html: string) {
  container.innerHTML = `<div id="iyzipay-checkout-form" class="responsive"></div>${html}`;
  container.querySelectorAll("script").forEach((old) => {
    const s = document.createElement("script");
    for (const attr of Array.from(old.attributes)) s.setAttribute(attr.name, attr.value);
    s.text = old.textContent ?? "";
    old.replaceWith(s);
  });
}

export default function SubscriptionPage() {
  return (
    <Suspense fallback={null}>
      <SubscriptionInner />
    </Suspense>
  );
}

function SubscriptionInner() {
  const router = useRouter();
  const params = useSearchParams();
  const paymentResult = params.get("payment"); // success | failed | error
  const formRef = useRef<HTMLDivElement>(null);

  const [sub, setSub] = useState<SubscriptionResponse | null>(null);
  const [accountType, setAccountType] = useState<string>("");
  const [error, setError] = useState("");
  const [checkoutOpen, setCheckoutOpen] = useState(false);
  const [checkoutLoading, setCheckoutLoading] = useState(false);
  const [checkoutErr, setCheckoutErr] = useState("");

  function handleErr(err: unknown) {
    if (err instanceof ApiError && err.status === 401) {
      clearTokens();
      router.replace("/login");
      return;
    }
    setError(err instanceof ApiError ? err.message : "Abonelik bilgisi yüklenemedi.");
  }

  async function load() {
    const token = getAccessToken();
    if (!token) {
      router.replace("/login");
      return;
    }
    try {
      const me = await api.me(token);
      setAccountType(String(me.account_type ?? ""));
      const s = await api.subscription(token);
      setSub(s);
    } catch (err) {
      handleErr(err);
    }
  }

  useEffect(() => {
    // On a successful return from checkout, refresh tokens so the new plan
    // (embedded in the JWT) unlocks premium features immediately.
    (async () => {
      if (paymentResult === "success") {
        const rt = getRefreshToken();
        if (rt) {
          try {
            const fresh = await api.refresh(rt);
            saveTokens(fresh);
          } catch {
            /* non-fatal; user can re-login to refresh the plan */
          }
        }
      }
      await load();
    })();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  async function startCheckout() {
    const token = getAccessToken();
    if (!token) return;
    setCheckoutErr("");
    setCheckoutLoading(true);
    setCheckoutOpen(true);
    try {
      const res = await api.startPremiumCheckout(token);
      // Preferred: redirect to İyzico's hosted payment page (most reliable).
      if (res.page_url) {
        window.location.href = res.page_url;
        return;
      }
      // Fallback: embed the checkout form inline.
      if (formRef.current) injectWithScripts(formRef.current, res.form_content);
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        clearTokens();
        router.replace("/login");
        return;
      }
      if (err instanceof ApiError && err.status === 409) {
        setCheckoutErr("Zaten Premium aboneliğiniz var.");
        setCheckoutOpen(false);
        await load();
        return;
      }
      if (err instanceof ApiError && err.status === 403) {
        setCheckoutErr("Premium yalnızca bireysel (daire) hesaplar içindir.");
        setCheckoutOpen(false);
        return;
      }
      setCheckoutErr(err instanceof ApiError ? err.message : "Ödeme başlatılamadı.");
      setCheckoutOpen(false);
    } finally {
      setCheckoutLoading(false);
    }
  }

  const plan = sub?.subscription.plan;
  const isPremium = plan === "premium";
  const isIndividual = accountType === "individual";
  const canBuyPremium = isIndividual && plan === "free";

  return (
    <div className="flex min-h-dvh flex-col">
      <AppHeader width="max-w-3xl">
        <Link href="/dashboard" className="text-sm text-ink-soft transition-colors hover:text-ink">
          ← Panel
        </Link>
      </AppHeader>

      <main className="mx-auto w-full max-w-3xl flex-1 px-5 py-10">
        <p className="eyebrow">Abonelik</p>
        <h1 className="mt-2 font-display text-3xl font-bold tracking-tight text-ink">Aboneliğiniz</h1>

        {/* Payment result banners */}
        {paymentResult === "success" && (
          <Banner tone="success">Ödeme alındı — Premium aboneliğiniz etkinleştirildi.</Banner>
        )}
        {paymentResult === "failed" && (
          <Banner tone="danger">Ödeme tamamlanamadı. Lütfen tekrar deneyin.</Banner>
        )}
        {paymentResult === "error" && (
          <Banner tone="danger">Ödeme sırasında bir sorun oluştu.</Banner>
        )}

        {error && <Banner tone="danger">{error}</Banner>}

        {/* Current plan */}
        <div className="mt-6 flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-line bg-surface p-5">
          <div>
            <div className="eyebrow">Mevcut plan</div>
            <div className="mt-1 flex items-center gap-2">
              <span className="font-display text-2xl font-bold text-ink">
                {plan ? PLAN_LABELS[plan] : "—"}
              </span>
              {isPremium && (
                <span className="inline-flex items-center gap-1 rounded-full bg-success/15 px-2.5 py-1 text-xs font-medium text-success">
                  <CheckIcon className="h-3.5 w-3.5" /> Aktif
                </span>
              )}
            </div>
          </div>
          {sub?.subscription.current_period_end && isPremium && (
            <div className="text-right text-sm text-muted">
              Dönem bitişi
              <div className="font-mono text-ink-soft">
                {new Date(sub.subscription.current_period_end).toLocaleDateString("tr-TR")}
              </div>
            </div>
          )}
        </div>

        {/* Active features */}
        {sub && sub.features.length > 0 && (
          <div className="mt-4 rounded-2xl border border-line bg-surface p-5">
            <div className="eyebrow">Dahil özellikler</div>
            <ul className="mt-3 space-y-2">
              {sub.features.map((f) => (
                <li key={f} className="flex items-center gap-2 text-sm text-ink-soft">
                  <CheckIcon className="h-4 w-4 text-success" />
                  {FEATURE_LABELS[f] ?? f}
                </li>
              ))}
            </ul>
          </div>
        )}

        {/* Premium upsell (individual + free only) */}
        {canBuyPremium && !checkoutOpen && (
          <div className="mt-6 overflow-hidden rounded-2xl border border-line-strong bg-surface-2 p-6">
            <div className="flex items-center gap-2">
              <SparkIcon className="h-5 w-5 text-elec" />
              <h2 className="font-display text-xl font-bold text-ink">Premium&rsquo;a geçin</h2>
            </div>
            <p className="mt-2 text-sm text-ink-soft">
              Aylık <span className="font-mono font-semibold text-ink">₺49</span> ile tahmin, anomali
              tespiti ve raporların tamamı.
            </p>
            <ul className="mt-4 space-y-2">
              {PREMIUM_PERKS.map((p) => (
                <li key={p} className="flex items-start gap-2 text-sm text-ink-soft">
                  <CheckIcon className="mt-0.5 h-4 w-4 shrink-0 text-success" />
                  {p}
                </li>
              ))}
            </ul>
            {checkoutErr && <p className="mt-3 text-xs text-danger">{checkoutErr}</p>}
            <button onClick={startCheckout} className={`${buttonStyles("primary")} mt-5`}>
              Premium&rsquo;a geç · ₺49/ay
            </button>
            <p className="mt-3 text-xs text-muted">
              Kart bilgileriniz İyzico tarafından işlenir; platforma iletilmez.
            </p>
          </div>
        )}

        {/* Checkout form (İyzico) */}
        {checkoutOpen && (
          <div className="mt-6">
            <h2 className="font-display text-lg font-semibold text-ink">Güvenli Ödeme</h2>
            {checkoutLoading && (
              <div className="mt-4 h-64 animate-pulse rounded-2xl border border-line bg-surface-2" />
            )}
            {checkoutErr && <p className="mt-2 text-xs text-danger">{checkoutErr}</p>}
            <div ref={formRef} className="mt-4 rounded-2xl border border-line bg-surface p-5" />
          </div>
        )}

        {/* Non-individual note */}
        {!isIndividual && accountType && plan === "free" && (
          <p className="mt-6 text-sm text-muted">
            Premium bireysel (daire) hesaplara özeldir. İşletme ve site planları için satış ekibiyle
            iletişime geçin.
          </p>
        )}
      </main>
    </div>
  );
}

function Banner({ tone, children }: { tone: "success" | "danger"; children: React.ReactNode }) {
  const cls =
    tone === "success"
      ? "border-success/30 bg-success/10 text-success"
      : "border-danger/30 bg-danger/8 text-danger";
  return (
    <div role="alert" className={`mt-6 rounded-xl border px-4 py-3 text-sm ${cls}`}>
      {children}
    </div>
  );
}
