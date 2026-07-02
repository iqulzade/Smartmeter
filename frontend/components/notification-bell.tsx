"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { BellIcon } from "@/components/icons";
import { api } from "@/lib/api";
import { getAccessToken } from "@/lib/auth";

/**
 * Header bell linking to the notification centre, with an unread-count badge.
 * Polls the unread count every 30s. Renders nothing until a token is present so
 * it stays inert on unauthenticated pages.
 */
export function NotificationBell() {
  const [unread, setUnread] = useState(0);
  const [ready, setReady] = useState(false);

  useEffect(() => {
    const token = getAccessToken();
    if (!token) return;
    setReady(true);

    let active = true;
    const poll = async () => {
      try {
        const res = await api.unreadCount(token);
        if (active) setUnread(res.unread);
      } catch {
        /* ignore transient errors; the badge is non-critical */
      }
    };
    poll();
    const id = setInterval(poll, 30_000);
    return () => {
      active = false;
      clearInterval(id);
    };
  }, []);

  if (!ready) return null;

  return (
    <Link
      href="/dashboard/notifications"
      aria-label={unread > 0 ? `Bildirimler (${unread} okunmamış)` : "Bildirimler"}
      className="relative inline-flex h-9 w-9 items-center justify-center rounded-lg text-ink-soft transition-colors hover:bg-surface-2 hover:text-ink"
    >
      <BellIcon className="h-5 w-5" />
      {unread > 0 && (
        <span className="absolute -right-0.5 -top-0.5 inline-flex min-w-[18px] items-center justify-center rounded-full bg-solid px-1 text-[10px] font-semibold leading-[18px] text-on-solid">
          {unread > 99 ? "99+" : unread}
        </span>
      )}
    </Link>
  );
}
