"use client";

import { useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { AuthShell } from "@/components/auth-shell";
import { Field, Input, PasswordInput } from "@/components/ui/field";
import { Button } from "@/components/ui/button";
import { api, ApiError, isTOTPChallenge } from "@/lib/api";
import { saveTokens } from "@/lib/auth";
import { loginSchema, fieldErrors } from "@/lib/validation";

export default function LoginPage() {
  const router = useRouter();
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [formError, setFormError] = useState("");
  const [loading, setLoading] = useState(false);

  // MFA second step.
  const [partialToken, setPartialToken] = useState<string | null>(null);
  const [code, setCode] = useState("");

  async function onSubmit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setFormError("");
    setErrors({});

    const form = new FormData(e.currentTarget);
    const values = { email: String(form.get("email") ?? ""), password: String(form.get("password") ?? "") };

    const parsed = loginSchema.safeParse(values);
    if (!parsed.success) {
      setErrors(fieldErrors(parsed.error));
      return;
    }

    setLoading(true);
    try {
      const res = await api.login(parsed.data);
      if (isTOTPChallenge(res)) {
        setPartialToken(res.partial_token);
      } else {
        saveTokens(res);
        router.push("/dashboard");
      }
    } catch (err) {
      setFormError(err instanceof ApiError ? err.message : "Giriş yapılamadı.");
    } finally {
      setLoading(false);
    }
  }

  async function onVerify(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (!partialToken) return;
    setFormError("");
    setLoading(true);
    try {
      const res = await api.verifyLoginTOTP(code.trim(), partialToken);
      saveTokens(res);
      router.push("/dashboard");
    } catch (err) {
      setFormError(err instanceof ApiError ? err.message : "Kod doğrulanamadı.");
    } finally {
      setLoading(false);
    }
  }

  if (partialToken) {
    return (
      <AuthShell
        title="İki adımlı doğrulama"
        subtitle="Kimlik doğrulama uygulamanızdaki 6 haneli kodu girin."
        footer={
          <button onClick={() => setPartialToken(null)} className="text-ink underline-offset-2 hover:underline">
            Girişe geri dön
          </button>
        }
      >
        <form onSubmit={onVerify} className="space-y-4" noValidate>
          {formError && <Alert>{formError}</Alert>}
          <Field label="Doğrulama kodu" htmlFor="code">
            <Input
              id="code"
              inputMode="numeric"
              autoComplete="one-time-code"
              placeholder="123456"
              maxLength={6}
              value={code}
              onChange={(e) => setCode(e.target.value)}
              className="font-mono tracking-[0.3em]"
              autoFocus
            />
          </Field>
          <Button type="submit" disabled={loading} className="w-full">
            {loading ? "Doğrulanıyor…" : "Doğrula ve gir"}
          </Button>
        </form>
      </AuthShell>
    );
  }

  return (
    <AuthShell
      title="Tekrar hoş geldiniz"
      subtitle="Tüketiminizi görmek için giriş yapın."
      footer={
        <>
          Hesabınız yok mu?{" "}
          <Link href="/register" className="font-medium text-ink underline-offset-2 hover:underline">
            Kayıt olun
          </Link>
        </>
      }
    >
      <form onSubmit={onSubmit} className="space-y-4" noValidate>
        {formError && <Alert>{formError}</Alert>}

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

        <Field label="Şifre" htmlFor="password" error={errors.password}>
          <PasswordInput
            id="password"
            name="password"
            autoComplete="current-password"
            placeholder="••••••••"
            aria-invalid={!!errors.password}
          />
        </Field>

        <Button type="submit" disabled={loading} className="w-full">
          {loading ? "Giriş yapılıyor…" : "Giriş yap"}
        </Button>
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
