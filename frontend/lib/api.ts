/**
 * Thin client for the SmartMeter backend API.
 * Base URL is configurable via NEXT_PUBLIC_API_URL (defaults to local backend).
 */
const BASE_URL =
  process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080/api/v1";

export interface TokenResponse {
  access_token: string;
  refresh_token: string;
  expires_in: number;
}

export interface TOTPChallenge {
  totp_required: true;
  partial_token: string;
  message: string;
}

/** Error carrying the backend's stable code + Turkish message. */
export class ApiError extends Error {
  code: string;
  status: number;
  constructor(status: number, code: string, message: string) {
    super(message || code);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
  }
}

async function request<T>(
  path: string,
  options: { method?: string; body?: unknown; token?: string } = {},
): Promise<T> {
  let res: Response;
  try {
    res = await fetch(`${BASE_URL}${path}`, {
      method: options.method ?? "GET",
      headers: {
        "Content-Type": "application/json",
        ...(options.token ? { Authorization: `Bearer ${options.token}` } : {}),
      },
      body: options.body ? JSON.stringify(options.body) : undefined,
    });
  } catch {
    throw new ApiError(0, "network", "Sunucuya ulaşılamadı. Bağlantınızı kontrol edin.");
  }

  const text = await res.text();
  const data = text ? JSON.parse(text) : {};

  if (!res.ok) {
    throw new ApiError(res.status, data.error ?? "error", data.message ?? "Bir hata oluştu.");
  }
  return data as T;
}

export interface MeterView {
  id: string;
  serial_number: string;
  utility_type: "electricity" | "water" | "natural_gas";
  unit: string;
  ownership_verified: boolean;
  site_name?: string;
  building_name?: string;
  city_name?: string;
}

export interface Reading {
  time: string;
  value: number;
  unit: string;
  source: string;
}

export type ChartRange = "day" | "week" | "month" | "year";

export interface SeriesPoint {
  bucket: string;
  value: number;
}

export interface SeriesResponse {
  meter_id: string;
  unit: string;
  unit_price: number;
  currency: string;
  bucket: string;
  from: string;
  to: string;
  points: SeriesPoint[];
}

export type InvoiceStatus = "paid" | "unpaid" | "overdue";

export interface Invoice {
  id: string;
  meter_id: string;
  utility_type: "electricity" | "water" | "natural_gas";
  invoice_number: string;
  period_start: string;
  period_end: string;
  consumption: number;
  unit: string;
  unit_price: number;
  subtotal: number;
  fixed_charge: number;
  tax_rate: number;
  tax_amount: number;
  total: number;
  currency: string;
  status: InvoiceStatus;
  issued_at: string;
  due_date: string;
  paid_at?: string;
  created_at: string;
  serial_number: string;
  building_name?: string;
  site_name?: string;
  city_name?: string;
}

export interface PaymentStart {
  payment_id: string;
  form_content: string;
  page_url?: string;
}

export type NotificationType =
  | "payment_success"
  | "payment_failed"
  | "ownership_verified"
  | "invoice_issued"
  | "premium_activated";

export type Plan = "free" | "premium" | "site" | "business" | "enterprise";

export interface Subscription {
  id: string;
  plan: Plan;
  status: string;
  current_period_start: string;
  current_period_end: string;
}

export interface SubscriptionResponse {
  subscription: Subscription;
  features: string[];
}

export interface Notification {
  id: string;
  type: NotificationType;
  title: string;
  body: string;
  is_read: boolean;
  read_at?: string;
  created_at: string;
}

export interface NotificationList {
  notifications: Notification[];
  unread: number;
}

export const api = {
  register: (body: {
    email: string;
    password: string;
    full_name: string;
    phone?: string;
    account_type?: "individual" | "business" | "site";
  }) => request<TokenResponse>("/auth/register", { method: "POST", body }),

  refresh: (refreshToken: string) =>
    request<TokenResponse>("/auth/refresh", { method: "POST", body: { refresh_token: refreshToken } }),

  meters: (token: string) => request<{ meters: MeterView[] }>("/meters", { token }),

  invoices: (token: string) => request<{ invoices: Invoice[] }>("/invoices", { token }),

  invoice: (id: string, token: string) => request<Invoice>(`/invoices/${id}`, { token }),

  payInvoice: (id: string, token: string) =>
    request<PaymentStart>(`/invoices/${id}/pay`, { method: "POST", token }),

  latest: (meterId: string, token: string) =>
    request<Reading>(`/meters/${meterId}/readings/latest`, { token }),

  series: (meterId: string, range: ChartRange, token: string) =>
    request<SeriesResponse>(`/meters/${meterId}/series?range=${range}`, { token }),

  verifyOwnership: (
    meterId: string,
    body: { identity_number: string; subscriber_no: string },
    token: string,
  ) =>
    request<{ verified: boolean; message: string }>(
      `/meters/${meterId}/verify-ownership`,
      { method: "POST", body, token },
    ),

  report: (meterId: string, range: ChartRange, token: string) =>
    downloadReport(meterId, range, token),

  login: (body: { email: string; password: string }) =>
    request<TokenResponse | TOTPChallenge>("/auth/login", { method: "POST", body }),

  verifyLoginTOTP: (code: string, partialToken: string) =>
    request<TokenResponse>("/auth/totp/verify-login", {
      method: "POST",
      body: { code },
      token: partialToken,
    }),

  me: (token: string) => request<Record<string, unknown>>("/me", { token }),

  notifications: (token: string) =>
    request<NotificationList>("/notifications", { token }),

  unreadCount: (token: string) =>
    request<{ unread: number }>("/notifications/unread-count", { token }),

  markNotificationRead: (id: string, token: string) =>
    request<{ message: string }>(`/notifications/${id}/read`, { method: "POST", token }),

  markAllNotificationsRead: (token: string) =>
    request<{ message: string }>("/notifications/read-all", { method: "POST", token }),

  subscription: (token: string) =>
    request<SubscriptionResponse>("/me/subscription", { token }),

  startPremiumCheckout: (token: string) =>
    request<PaymentStart>("/subscriptions/premium/checkout", { method: "POST", token }),
};

export function isTOTPChallenge(r: TokenResponse | TOTPChallenge): r is TOTPChallenge {
  return (r as TOTPChallenge).totp_required === true;
}

/** Downloads the PDF report as a Blob (binary; the JSON helper can't be used). */
async function downloadReport(meterId: string, range: ChartRange, token: string): Promise<Blob> {
  let res: Response;
  try {
    res = await fetch(`${BASE_URL}/meters/${meterId}/report.pdf?range=${range}`, {
      headers: { Authorization: `Bearer ${token}` },
    });
  } catch {
    throw new ApiError(0, "network", "Sunucuya ulaşılamadı.");
  }
  if (!res.ok) {
    const text = await res.text();
    let message = "Rapor indirilemedi.";
    try {
      message = JSON.parse(text).message ?? message;
    } catch {
      /* non-JSON error body */
    }
    throw new ApiError(res.status, "report", message);
  }
  return res.blob();
}
