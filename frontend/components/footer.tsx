import Link from "next/link";
import { Logo } from "@/components/logo";

export function Footer() {
  return (
    <footer className="border-t border-line bg-surface">
      <div className="mx-auto max-w-6xl px-5 py-12">
        <div className="flex flex-col gap-8 md:flex-row md:items-start md:justify-between">
          <div className="max-w-xs">
            <Logo />
            <p className="mt-3 text-sm text-muted">
              Elektrik, su ve doğalgaz tüketimini tek arayüzden, gerçek zamanlı izleyin.
            </p>
          </div>

          <div className="grid grid-cols-2 gap-10 sm:grid-cols-3">
            <FooterCol
              title="Ürün"
              links={[
                ["#features", "Özellikler"],
                ["#how", "Nasıl çalışır"],
                ["#security", "Güvenlik"],
              ]}
            />
            <FooterCol
              title="Hesap"
              links={[
                ["/login", "Giriş yap"],
                ["/register", "Kayıt ol"],
              ]}
            />
            <FooterCol
              title="Yasal"
              links={[
                ["#", "KVKK"],
                ["#", "Gizlilik"],
                ["#", "Şartlar"],
              ]}
            />
          </div>
        </div>

        <div className="mt-10 flex flex-col gap-2 border-t border-line pt-6 text-xs text-muted sm:flex-row sm:items-center sm:justify-between">
          <span>© {new Date().getFullYear()} SmartMeter. Türkiye için tasarlandı.</span>
          <span className="font-mono">KVKK uyumlu · TLS 1.3 · AES-256</span>
        </div>
      </div>
    </footer>
  );
}

function FooterCol({ title, links }: { title: string; links: [string, string][] }) {
  return (
    <div>
      <h3 className="eyebrow mb-3">{title}</h3>
      <ul className="space-y-2">
        {links.map(([href, label]) => (
          <li key={label}>
            <Link href={href} className="text-sm text-ink-soft transition-colors hover:text-ink">
              {label}
            </Link>
          </li>
        ))}
      </ul>
    </div>
  );
}
