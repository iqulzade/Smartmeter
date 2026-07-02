-- Migration: 006_create_payments
-- One row per invoice payment attempt via a provider (İyzico Checkout Form).
-- Card data never reaches this platform; we only store provider references and
-- the result. The invoice's status is updated to 'paid' on a confirmed success.

CREATE TABLE payments (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    invoice_id      UUID NOT NULL REFERENCES invoices(id) ON DELETE CASCADE,
    user_id         UUID REFERENCES users(id),
    provider        VARCHAR(16) NOT NULL DEFAULT 'iyzico',
    -- conversation_id is our correlation id sent to the provider; provider_token
    -- is the Checkout Form token used to retrieve the final result.
    conversation_id UUID NOT NULL,
    provider_token  VARCHAR(255),
    provider_ref    VARCHAR(255),            -- İyzico paymentId on success
    status          VARCHAR(16) NOT NULL DEFAULT 'pending',  -- pending | success | failed
    price           DOUBLE PRECISION NOT NULL,
    currency        VARCHAR(8) NOT NULL DEFAULT '₺',
    error_code      VARCHAR(64),
    error_message   TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_payments_invoice ON payments (invoice_id);
CREATE INDEX idx_payments_user ON payments (user_id);
-- Look up the pending payment by its Checkout Form token in the callback.
CREATE UNIQUE INDEX idx_payments_token ON payments (provider_token) WHERE provider_token IS NOT NULL;
