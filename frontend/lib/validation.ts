import { z } from "zod";

// Mirrors the backend password policy (min 8, upper + lower + digit).
const password = z
  .string()
  .min(8, "Şifre en az 8 karakter olmalı")
  .regex(/[A-Z]/, "En az 1 büyük harf gerekli")
  .regex(/[a-z]/, "En az 1 küçük harf gerekli")
  .regex(/[0-9]/, "En az 1 rakam gerekli");

export const accountTypeSchema = z.enum(["individual", "business", "site"]);
export type AccountType = z.infer<typeof accountTypeSchema>;

export const registerSchema = z.object({
  full_name: z.string().trim().min(2, "Ad soyad en az 2 karakter olmalı"),
  email: z.string().trim().toLowerCase().email("Geçerli bir e-posta girin"),
  phone: z
    .string()
    .trim()
    .regex(/^[0-9]{10,11}$/, "Telefon 10-11 rakam olmalı")
    .optional()
    .or(z.literal("")),
  account_type: accountTypeSchema,
  password,
});

export const loginSchema = z.object({
  email: z.string().trim().toLowerCase().email("Geçerli bir e-posta girin"),
  password: z.string().min(1, "Şifre gerekli"),
});

export type RegisterValues = z.infer<typeof registerSchema>;
export type LoginValues = z.infer<typeof loginSchema>;

/** Flatten Zod issues into a { field: message } map for the first error per field. */
export function fieldErrors(err: z.ZodError): Record<string, string> {
  const out: Record<string, string> = {};
  for (const issue of err.issues) {
    const key = String(issue.path[0] ?? "form");
    if (!out[key]) out[key] = issue.message;
  }
  return out;
}
