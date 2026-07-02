"use client";

import { useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { AuthShell } from "@/components/auth-shell";
import { Field, Input, PasswordInput } from "@/components/ui/field";
import { Button } from "@/components/ui/button";
import { api, ApiError } from "@/lib/api";
import { saveTokens } from "@/lib/auth";
import { registerSchema, fieldErrors, type AccountType } from "@/lib/validation";

const ACCOUNT_TYPES: { value: AccountType; label: string; hint: string }[] = [
  { value: "individual", label: "Daire", hint: "Bireysel kullanıcı" },
  { value: "business", label: "İşletme", hint: "Çoklu sayaç" },
  { value: "site", label: "Site", hint: "Site yönetimi" },
];

export default function RegisterPage() {
  const router = useRouter();
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [formError, setFormError] = useState("");
  const [loading, setLoading] = useState(false);
  const [accountType, setAccountType] = useState<AccountType>("individual");

  async function onSubmit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setFormError("");
    setErrors({});

    const form = new FormData(e.currentTarget);
    const values = {
      full_name: String(form.get("full_name") ?? ""),
      email: String(form.get("email") ?? ""),
      phone: String(form.get("phone") ?? ""),
      account_type: accountType,
      password: String(form.get("password") ?? ""),
    };

    const parsed = registerSchema.safeParse(values);
    if (!parsed.success) {
      setErrors(fieldErrors(parsed.error));
      return;
    }

    setLoading(true);
    try {
      const { full_name, email, password, phone, account_type } = parsed.data;
      const res = await api.register({ full_name, email, password, phone: phone || undefined, account_type });
      saveTokens(res);
      router.push("/dashboard");
    } catch (err) {
      setFormError(err instanceof ApiError ? err.message : "Kayıt oluşturulamadı.");
    } finally {
      setLoading(false);
    }
  }

  return (
    <AuthShell
      title="Hesabınızı oluşturun"
      subtitle="Free plan kalıcı ücretsiz. Kart bilgisi gerekmez."
      footer={
        <>
          Zaten hesabınız var mı?{" "}
          <Link href="/login" className="font-medium text-ink underline-offset-2 hover:underline">
            Giriş yapın
          </Link>
        </>
      }
    >
      <form onSubmit={onSubmit} className="space-y-4" noValidate>
        {formError && <Alert>{formError}</Alert>}

        <div>
          <span className="mb-1.5 block text-sm font-medium text-ink">Hesap tipi</span>
          <div className="grid grid-cols-3 gap-2" role="radiogroup" aria-label="Hesap tipi">
            {ACCOUNT_TYPES.map((t) => {
              const active = accountType === t.value;
              return (
                <button
                  key={t.value}
                  type="button"
                  role="radio"
                  aria-checked={active}
                  onClick={() => setAccountType(t.value)}
                  className={`rounded-xl border p-3 text-left transition-colors ${
                    active
                      ? "border-solid bg-solid text-on-solid"
                      : "border-line bg-surface text-ink-soft hover:border-line-strong"
                  }`}
                >
                  <span className="block text-sm font-semibold">{t.label}</span>
                  <span className={`mt-0.5 block text-xs ${active ? "text-on-solid/80" : "text-muted"}`}>
                    {t.hint}
                  </span>
                </button>
              );
            })}
          </div>
        </div>

        <Field label="Ad soyad" htmlFor="full_name" error={errors.full_name}>
          <Input
            id="full_name"
            name="full_name"
            autoComplete="name"
            placeholder="Ahmet Yılmaz"
            aria-invalid={!!errors.full_name}
          />
        </Field>

        <Field label="E-posta" htmlFor="email" error={errors.email}>
          <Input
            id="email"
            name="email"
            type="email"
            autoComplete="email"
            placeholder="ornek@eposta.com"
            aria-invalid={!!errors.email}
          />
        </Field>

        <Field label="Telefon" htmlFor="phone" error={errors.phone} hint="İsteğe bağlı">
          <Input
            id="phone"
            name="phone"
            type="tel"
            autoComplete="tel"
            placeholder="5551112233"
            aria-invalid={!!errors.phone}
          />
        </Field>

        <Field
          label="Şifre"
          htmlFor="password"
          error={errors.password}
          hint="En az 8 karakter, 1 büyük harf, 1 küçük harf ve 1 rakam"
        >
          <PasswordInput
            id="password"
            name="password"
            autoComplete="new-password"
            placeholder="••••••••"
            aria-invalid={!!errors.password}
          />
        </Field>

        <Button type="submit" disabled={loading} className="w-full">
          {loading ? "Hesap oluşturuluyor…" : "Hesap oluştur"}
        </Button>

        <p className="text-center text-xs text-muted">
          Kaydolarak KVKK aydınlatma metnini kabul etmiş olursunuz.
        </p>
      </form>
    </AuthShell>
  );
}

function Alert({ children }: { children: React.ReactNode }) {
  return (
    <div role="alert" className="rounded-xl border border-danger/30 bg-danger/8 px-3.5 py-2.5 text-sm text-danger">
      {children}
    </div>
  );
}
