import Link from "next/link";
import { SiteNav } from "@/components/site-nav";
import { Footer } from "@/components/footer";
import { LivePanel } from "@/components/live-panel";
import { buttonStyles } from "@/components/ui/button";
import {
  ArrowRightIcon,
  BoltIcon,
  DropIcon,
  FlameIcon,
  GaugeIcon,
  SparkIcon,
  ShieldIcon,
  CheckIcon,
} from "@/components/icons";

export default function Home() {
  return (
    <>
      <SiteNav />
      <main className="flex-1">
        <Hero />
        <Utilities />
        <Features />
        <HowItWorks />
        <Security />
        <CTA />
      </main>
      <Footer />
    </>
  );
}

/* ----------------------------------------------------------------- Hero */

function Hero() {
  return (
    <section className="relative overflow-hidden">
      <div className="pointer-events-none absolute inset-0 -z-10">
        <div className="absolute left-1/2 top-[-10%] h-[420px] w-[820px] -translate-x-1/2 rounded-full bg-[radial-gradient(closest-side,rgba(14,165,164,0.10),transparent)]" />
      </div>

      <div className="mx-auto grid max-w-6xl items-center gap-12 px-5 py-16 md:grid-cols-[1.05fr_0.95fr] md:py-24">
        <div>
          <span className="inline-flex items-center gap-2 rounded-full border border-line bg-surface px-3 py-1">
            <span className="h-1.5 w-1.5 rounded-full bg-success" />
            <span className="font-mono text-xs text-ink-soft">15 dakikada bir, gerçek zamanlı</span>
          </span>

          <h1 className="mt-5 font-display text-[2.6rem] font-bold leading-[1.05] tracking-tight text-ink sm:text-[3.4rem]">
            Elektrik, su ve doğalgaz.
            <br />
            <span className="text-muted">Tek ekranda, anlık.</span>
          </h1>

          <p className="mt-5 max-w-md text-[1.05rem] leading-relaxed text-ink-soft">
            Üç ayrı faturayı, üç ayrı sayacı kovalamayı bırakın. SmartMeter
            tüketiminizi canlı izler, fatura öngörür ve olağandışı kullanımı
            siz fark etmeden yakalar.
          </p>

          <div className="mt-8 flex flex-wrap items-center gap-3">
            <Link href="/register" className={buttonStyles("primary", "lg")}>
              Ücretsiz başla
              <ArrowRightIcon className="h-[18px] w-[18px]" />
            </Link>
            <a href="#how" className={buttonStyles("secondary", "lg")}>
              Nasıl çalışır?
            </a>
          </div>

          <p className="mt-4 font-mono text-xs text-muted">
            Kredi kartı gerekmez · Free plan kalıcı ücretsiz
          </p>
        </div>

        <div className="md:pl-4">
          <LivePanel />
        </div>
      </div>
    </section>
  );
}

/* ------------------------------------------------------------- Utilities */

const UTILS = [
  { Icon: BoltIcon, name: "Elektrik", unit: "kWh", color: "var(--elec)", note: "Saatlik yük profili" },
  { Icon: DropIcon, name: "Su", unit: "m³", color: "var(--water)", note: "Sızıntı erken uyarı" },
  { Icon: FlameIcon, name: "Doğalgaz", unit: "m³", color: "var(--gas)", note: "Mevsimsel ısınma" },
];

function Utilities() {
  return (
    <section className="border-y border-line bg-surface">
      <div className="mx-auto grid max-w-6xl gap-px overflow-hidden border-x border-line bg-line sm:grid-cols-3">
        {UTILS.map((u) => (
          <div key={u.name} className="bg-surface px-6 py-7">
            <div className="flex items-center gap-3">
              <span
                className="inline-flex h-10 w-10 items-center justify-center rounded-xl"
                style={{ background: `color-mix(in srgb, ${u.color} 14%, transparent)`, color: u.color }}
              >
                <u.Icon className="h-5 w-5" />
              </span>
              <div>
                <div className="font-medium text-ink">{u.name}</div>
                <div className="font-mono text-xs text-muted">{u.note}</div>
              </div>
              <span className="ml-auto font-mono text-xs text-muted">{u.unit}</span>
            </div>
          </div>
        ))}
      </div>
    </section>
  );
}

/* -------------------------------------------------------------- Features */

const FEATURES = [
  {
    Icon: GaugeIcon,
    title: "Canlı izleme",
    body: "Sayaçlarınız 15 dakikada bir rapor eder. Grafikler anlık akar; son okuma her zaman bir dokunuş uzakta.",
    tag: "Free",
  },
  {
    Icon: SparkIcon,
    title: "AI tahmin & anomali",
    body: "Geçmiş tüketimden ay sonu faturanızı öngörür; kaçak, sızıntı veya gece anormalliğini işaretler.",
    tag: "Premium",
  },
  {
    Icon: ShieldIcon,
    title: "Fatura & güven",
    body: "Tüm faturalar tek yerde, İyzico ile güvenli ödeme. Kart bilgisi bize hiç gelmez.",
    tag: "Free",
  },
];

function Features() {
  return (
    <section id="features" className="mx-auto max-w-6xl px-5 py-20 md:py-28">
      <header className="max-w-2xl">
        <p className="eyebrow">Neden SmartMeter</p>
        <h2 className="mt-3 font-display text-3xl font-bold tracking-tight text-ink sm:text-4xl">
          İzlemekten öngörmeye
        </h2>
        <p className="mt-3 text-ink-soft">
          Temel izleme herkese ücretsiz. Hazır olduğunuzda AI tahmin ve anomali
          tespitiyle bir adım öteye geçin.
        </p>
      </header>

      <div className="mt-12 grid gap-5 md:grid-cols-3">
        {FEATURES.map((f) => (
          <article
            key={f.title}
            className="group rounded-2xl border border-line bg-surface p-6 transition-colors duration-200 hover:border-line-strong"
          >
            <div className="flex items-center justify-between">
              <span className="inline-flex h-11 w-11 items-center justify-center rounded-xl bg-surface-2 text-ink">
                <f.Icon className="h-[22px] w-[22px]" />
              </span>
              <span className="font-mono text-[0.7rem] uppercase tracking-wider text-muted">
                {f.tag}
              </span>
            </div>
            <h3 className="mt-5 text-lg font-semibold text-ink">{f.title}</h3>
            <p className="mt-2 text-sm leading-relaxed text-ink-soft">{f.body}</p>
          </article>
        ))}
      </div>
    </section>
  );
}

/* ------------------------------------------------------------ How it works */

const STEPS = [
  { n: "01", title: "Sayacını bağla", body: "Sayaç sahipliğini doğrula; elektrik, su ve doğalgaz hesabına eklensin." },
  { n: "02", title: "Canlı veriyi izle", body: "Okumalar 15 dakikada bir akmaya başlar. Grafikler ve son durum anında görünür." },
  { n: "03", title: "Öngör ve tasarruf et", body: "Fatura tahmini ve anomali uyarılarıyla sürprizleri önceden gör." },
];

function HowItWorks() {
  return (
    <section id="how" className="border-y border-line bg-surface">
      <div className="mx-auto max-w-6xl px-5 py-20 md:py-28">
        <header className="max-w-2xl">
          <p className="eyebrow">Nasıl çalışır</p>
          <h2 className="mt-3 font-display text-3xl font-bold tracking-tight text-ink sm:text-4xl">
            Üç adımda kuruluma hazır
          </h2>
        </header>

        <ol className="mt-12 grid gap-px overflow-hidden rounded-2xl border border-line bg-line md:grid-cols-3">
          {STEPS.map((s) => (
            <li key={s.n} className="bg-surface p-7">
              <span className="font-mono text-sm text-muted">{s.n}</span>
              <h3 className="mt-3 text-lg font-semibold text-ink">{s.title}</h3>
              <p className="mt-2 text-sm leading-relaxed text-ink-soft">{s.body}</p>
            </li>
          ))}
        </ol>
      </div>
    </section>
  );
}

/* -------------------------------------------------------------- Security */

const GUARDS = [
  "OAuth 2.0 + TOTP iki adımlı doğrulama (SMS değil)",
  "AES-256 şifreleme, TLS 1.3 ile aktarım",
  "Kart bilgisi platforma gelmez — İyzico/PayU",
  "KVKK uyumu: 30 gün içinde tam veri silme",
];

function Security() {
  return (
    <section id="security" className="mx-auto max-w-6xl px-5 py-20 md:py-28">
      <div className="grid gap-12 md:grid-cols-2 md:items-center">
        <div>
          <p className="eyebrow">Güvenlik</p>
          <h2 className="mt-3 font-display text-3xl font-bold tracking-tight text-ink sm:text-4xl">
            Verileriniz, sizin kontrolünüzde
          </h2>
          <p className="mt-3 max-w-md text-ink-soft">
            Enerji veriniz hassastır. Bireysel hiçbir veri dışarı çıkmaz;
            karşılaştırmalar yalnızca anonim ve toplu yapılır.
          </p>
        </div>

        <ul className="space-y-3">
          {GUARDS.map((g) => (
            <li
              key={g}
              className="flex items-start gap-3 rounded-xl border border-line bg-surface px-4 py-3.5"
            >
              <span className="mt-0.5 inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-success/15 text-success">
                <CheckIcon className="h-4 w-4" />
              </span>
              <span className="text-sm text-ink-soft">{g}</span>
            </li>
          ))}
        </ul>
      </div>
    </section>
  );
}

/* ------------------------------------------------------------------- CTA */

function CTA() {
  return (
    <section className="mx-auto max-w-6xl px-5 pb-24">
      <div className="relative overflow-hidden rounded-3xl border border-line bg-solid px-8 py-14 text-center md:py-20">
        <div className="pointer-events-none absolute inset-x-0 bottom-0 h-px bg-gradient-to-r from-elec via-water to-gas" />
        <h2 className="mx-auto max-w-xl font-display text-3xl font-bold tracking-tight text-on-solid sm:text-4xl">
          Tüketiminizi bugün görmeye başlayın
        </h2>
        <p className="mx-auto mt-4 max-w-md text-on-solid/70">
          Free plan kalıcı ücretsiz. Dakikalar içinde ilk grafiğinizi görün.
        </p>
        <div className="mt-8 flex justify-center">
          <Link
            href="/register"
            className="inline-flex h-12 items-center justify-center gap-2 rounded-full bg-on-solid px-7 font-medium text-solid transition-transform duration-200 hover:-translate-y-0.5"
          >
            Hesap oluştur
            <ArrowRightIcon className="h-[18px] w-[18px]" />
          </Link>
        </div>
      </div>
    </section>
  );
}
