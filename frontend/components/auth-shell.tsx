import Link from "next/link";
import { Logo } from "@/components/logo";
import { ThemeToggle } from "@/components/theme-toggle";

/** Centered card layout shared by login & register. */
export function AuthShell({
  title,
  subtitle,
  children,
  footer,
}: {
  title: string;
  subtitle: string;
  children: React.ReactNode;
  footer: React.ReactNode;
}) {
  return (
    <main className="relative flex min-h-dvh flex-col items-center justify-center px-5 py-10">
      <div className="pointer-events-none absolute inset-x-0 top-0 -z-10 h-72 bg-[radial-gradient(closest-side,rgba(14,165,164,0.10),transparent)]" />

      <div className="absolute right-4 top-4">
        <ThemeToggle />
      </div>

      <div className="mb-7">
        <Logo />
      </div>

      <div className="w-full max-w-[400px] overflow-hidden rounded-2xl border border-line bg-surface shadow-[0_24px_60px_-30px_var(--shadow-color)]">
        <div className="h-1 w-full bg-gradient-to-r from-elec via-water to-gas" />
        <div className="p-7 sm:p-8">
          <h1 className="font-display text-2xl font-bold tracking-tight text-ink">{title}</h1>
          <p className="mt-1.5 text-sm text-ink-soft">{subtitle}</p>
          <div className="mt-6">{children}</div>
        </div>
      </div>

      <div className="mt-5 text-sm text-muted">{footer}</div>

      <Link href="/" className="mt-8 text-xs text-muted transition-colors hover:text-ink">
        ← Ana sayfaya dön
      </Link>
    </main>
  );
}
