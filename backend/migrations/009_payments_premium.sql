-- Migration: 009_payments_premium
-- Generalise the payments table so it can also record a premium-subscription
-- purchase (İyzico Checkout Form), not just an invoice payment. A premium
-- payment has no invoice, so invoice_id becomes nullable; a purpose column
-- distinguishes the two flows in the shared callback.

ALTER TABLE payments ALTER COLUMN invoice_id DROP NOT NULL;
ALTER TABLE payments ADD COLUMN IF NOT EXISTS purpose VARCHAR(16) NOT NULL DEFAULT 'invoice';
