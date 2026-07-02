-- Migration: 008_create_notifications
-- In-app notification centre plus registered push devices.
--
-- Every user-facing event (payment result, ownership verification, ...) writes
-- one notification row so the user sees it in the app; the notification service
-- additionally fans out to email/push best-effort. push_devices holds the FCM
-- tokens a client (mobile app in Faz 2) registers as push targets.

CREATE TABLE notifications (
    id         UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    type       VARCHAR(32) NOT NULL,   -- payment_success | payment_failed | ownership_verified | ...
    title      VARCHAR(160) NOT NULL,
    body       TEXT NOT NULL,
    is_read    BOOLEAN NOT NULL DEFAULT FALSE,
    read_at    TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- List a user's notifications newest-first; the partial index speeds the
-- unread-count badge.
CREATE INDEX idx_notifications_user_created ON notifications (user_id, created_at DESC);
CREATE INDEX idx_notifications_user_unread ON notifications (user_id) WHERE is_read = FALSE;

CREATE TABLE push_devices (
    id           UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token        VARCHAR(512) NOT NULL,
    platform     VARCHAR(16) NOT NULL DEFAULT 'web',  -- web | android | ios
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- A device token is globally unique; re-registering updates the owner/last_seen.
CREATE UNIQUE INDEX idx_push_devices_token ON push_devices (token);
CREATE INDEX idx_push_devices_user ON push_devices (user_id);
