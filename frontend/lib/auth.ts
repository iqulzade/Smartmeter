/**
 * Minimal client-side token storage for the demo.
 * NOTE: localStorage is fine for a Phase-1 demo; a production build should move
 * to httpOnly cookies to mitigate XSS token theft.
 */
import type { TokenResponse } from "@/lib/api";

const ACCESS = "sm_access_token";
const REFRESH = "sm_refresh_token";

export function saveTokens(t: TokenResponse) {
  if (typeof window === "undefined") return;
  localStorage.setItem(ACCESS, t.access_token);
  localStorage.setItem(REFRESH, t.refresh_token);
}

export function getAccessToken(): string | null {
  if (typeof window === "undefined") return null;
  return localStorage.getItem(ACCESS);
}

export function getRefreshToken(): string | null {
  if (typeof window === "undefined") return null;
  return localStorage.getItem(REFRESH);
}

export function clearTokens() {
  if (typeof window === "undefined") return;
  localStorage.removeItem(ACCESS);
  localStorage.removeItem(REFRESH);
}

export function isAuthenticated(): boolean {
  return !!getAccessToken();
}
