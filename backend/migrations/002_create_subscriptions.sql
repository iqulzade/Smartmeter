-- Migration: 002_create_subscriptions
-- Billing/feature axis. One active subscription per user; history is kept by
-- inserting new rows and updating status, ready for the İyzico billing phase.

CREATE TYPE subscription_plan AS ENUM (
    'free',
    'premium',
    'site',
    'business',
    'enterprise'
);

CREATE TYPE subscription_status AS ENUM (
    'trialing',
    'active',
    'past_due',
    'canceled'
);

CREATE TABLE subscriptions (
    id                       UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id                  UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    plan                     subscription_plan NOT NULL DEFAULT 'free',
    status                   subscription_status NOT NULL DEFAULT 'active',
    current_period_start     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    current_period_end       TIMESTAMPTZ NOT NULL DEFAULT (NOW() + INTERVAL '100 years'),
    iyzico_subscription_ref  VARCHAR(255),
    iyzico_customer_ref      VARCHAR(255),
    created_at               TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at               TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- One active/trialing subscription per user; canceled rows may accumulate.
CREATE UNIQUE INDEX idx_subscriptions_one_active
    ON subscriptions(user_id)
    WHERE status IN ('trialing', 'active', 'past_due');

CREATE INDEX idx_subscriptions_user_id ON subscriptions(user_id);
CREATE INDEX idx_subscriptions_status ON subscriptions(status);
