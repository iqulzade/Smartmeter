"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { AppHeader } from "@/components/app-header";
import { buttonStyles } from "@/components/ui/button";
import { BellIcon, CheckIcon, ShieldIcon, SparkIcon } from "@/components/icons";
import { cn } from "@/lib/utils";
import { api, ApiError, type Notification, type NotificationType } from "@/lib/api";
import { getAccessToken, clearTokens } from "@/lib/auth";

const TYPE_META: Record<NotificationType, { color: string; Icon: typeof BellIcon }> = {
  payment_success: { color: "var(--success)", Icon: CheckIcon },
  payment_failed: { color: "var(--danger)", Icon: BellIcon },
  ownership_verified: { color: "var(--success)", Icon: ShieldIcon },
  invoice_issued: { color: "var(--elec)", Icon: BellIcon },
  premium_activated: { color: "var(--elec)", Icon: SparkIcon },
};

/** Turkish relative time: "az önce", "5 dk önce", "3 sa önce", "2 gün önce". */
function relativeTime(iso: string): string {
  const diff = Date.now() - new Date(iso).getTime();
  const min = Math.floor(diff / 60_000);
  if (min < 1) return "az önce";
  if (min < 60) return `${min} dk önce`;
  const hr = Math.floor(min / 60);
  if (hr < 24) return `${hr} sa önce`;
  const day = Math.floor(hr / 24);
  if (day < 30) return `${day} gün önce`;
  return new Date(iso).toLocaleDateString("tr-TR");
}

export default function NotificationsPage() {
  const router = useRouter();
  const [items, setItems] = useState<Notification[] | null>(null);
  const [error, setError] = useState("");

  function handleErr(err: unknown) {
    if (err instanceof ApiError && err.status === 401) {
      clearTokens();
      router.replace("/login");
      return;
    }
    setError(err instanceof ApiError ? err.message : "Bildirimler yüklenemedi.");
    setItems([]);
  }

  useEffect(() => {
    const token = getAccessToken();
    if (!token) {
      router.replace("/login");
      return;
    }
    (async () => {
      try {
        const res = await api.notifications(token);
        setItems(res.notifications);
      } catch (err) {
        handleErr(err);
      }
    })();
  }, [router]);

  const unread = (items ?? []).filter((n) => !n.is_read).length;

  async function markRead(n: Notification) {
    if (n.is_read) return;
    const token = getAccessToken();
    if (!token) return;
    // Optimistic update.
    setItems((prev) => prev?.map((x) => (x.id === n.id ? { ...x, is_read: true } : x)) ?? prev);
    try {
      await api.markNotificationRead(n.id, token);
    } catch {
      /* best-effort; revert kept simple by next reload */
    }
  }

  async function markAll() {
    const token = getAccessToken();
    if (!token) return;
    setItems((prev) => prev?.map((x) => ({ ...x, is_read: true })) ?? prev);
    try {
      await api.markAllNotificationsRead(token);
    } catch {
      /* best-effort */
    }
  }

  return (
    <div className="flex min-h-dvh flex-col">
      <AppHeader width="max-w-3xl">
        <Link href="/dashboard" className="text-sm text-ink-soft transition-colors hover:text-ink">
          ← Panel
        </Link>
      </AppHeader>

      <main className="mx-auto w-full max-w-3xl flex-1 px-5 py-10">
        <div className="flex flex-wrap items-end justify-between gap-3">
          <div>
            <p className="eyebrow">Bildirimler</p>
            <h1 className="mt-2 font-display text-3xl font-bold tracking-tight text-ink">
              Bildirimleriniz
            </h1>
            <p className="mt-2 text-ink-soft">
              {unread > 0 ? `${unread} okunmamış bildirim` : "Tüm bildirimler okundu"}
            </p>
          </div>
          {unread > 0 && (
            <button onClick={markAll} className={buttonStyles("secondary")}>
              Tümünü okundu işaretle
            </button>
          )}
        </div>

        {error && (
          <div role="alert" className="mt-6 rounded-xl border border-danger/30 bg-danger/8 px-4 py-3 text-sm text-danger">
            {error}
          </div>
        )}

        {items === null ? (
          <SkeletonList />
        ) : items.length === 0 ? (
          <EmptyState />
        ) : (
          <ul className="mt-6 space-y-3">
            {items.map((n) => (
              <NotificationRow key={n.id} n={n} onRead={() => markRead(n)} />
            ))}
          </ul>
        )}
      </main>
    </div>
  );
}

function NotificationRow({ n, onRead }: { n: Notification; onRead: () => void }) {
  const meta = TYPE_META[n.type] ?? { color: "var(--ink-soft)", Icon: BellIcon };
  const { Icon } = meta;
  return (
    <li>
      <button
        onClick={onRead}
        className={cn(
          "flex w-full items-start gap-4 rounded-2xl border p-4 text-left transition-colors",
          n.is_read
            ? "border-line bg-surface"
            : "border-line-strong bg-surface-2",
        )}
      >
        <span
          className="mt-0.5 inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-xl"
          style={{ background: `color-mix(in srgb, ${meta.color} 15%, transparent)`, color: meta.color }}
        >
          <Icon className="h-5 w-5" />
        </span>
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-2">
            <span className="font-medium text-ink">{n.title}</span>
            {!n.is_read && <span className="h-2 w-2 shrink-0 rounded-full bg-solid" />}
          </div>
          <p className="mt-0.5 text-sm text-ink-soft">{n.body}</p>
          <p className="mt-1 font-mono text-xs text-muted">{relativeTime(n.created_at)}</p>
        </div>
      </button>
    </li>
  );
}

function SkeletonList() {
  return (
    <div className="mt-6 space-y-3">
      {[0, 1, 2].map((i) => (
        <div key={i} className="h-[84px] animate-pulse rounded-2xl border border-line bg-surface-2" />
      ))}
    </div>
  );
}

function EmptyState() {
  return (
    <div className="mt-8 rounded-2xl border border-dashed border-line-strong bg-surface p-10 text-center">
      <h2 className="font-display text-lg font-semibold text-ink">Henüz bildiriminiz yok</h2>
      <p className="mx-auto mt-2 max-w-md text-sm text-ink-soft">
        Ödeme, sahiplik doğrulama ve fatura olayları burada görünür.
      </p>
    </div>
  );
}
