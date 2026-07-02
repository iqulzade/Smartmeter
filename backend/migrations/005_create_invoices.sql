-- Migration: 005_create_invoices
-- Monthly utility consumption invoices, materialised from meter_readings.
-- One invoice per meter per billing month. Phase 1 has no real provider API, so
-- the generator computes these from seeded consumption; the schema/endpoints
-- stay the same when a real billing source replaces it (Faz 2).
--
-- Charge breakdown (snapshotted at issue time so historical bills never change
-- if tariffs move): subtotal = consumption * unit_price; total = subtotal +
-- fixed_charge + tax_amount.

CREATE TABLE invoices (
    id             UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    meter_id       UUID NOT NULL REFERENCES meters(id) ON DELETE CASCADE,
    -- Denormalised owner/scope for fast listing without joining meters.
    user_id        UUID REFERENCES users(id),
    site_id        UUID REFERENCES sites(id),
    utility_type   utility_type NOT NULL,
    invoice_number VARCHAR(32) UNIQUE NOT NULL,
    period_start   DATE NOT NULL,          -- first day of the billing month
    period_end     DATE NOT NULL,          -- exclusive (first day of next month)
    consumption    DOUBLE PRECISION NOT NULL,
    unit           VARCHAR(10) NOT NULL,
    unit_price     DOUBLE PRECISION NOT NULL,
    subtotal       DOUBLE PRECISION NOT NULL,
    fixed_charge   DOUBLE PRECISION NOT NULL,
    tax_rate       DOUBLE PRECISION NOT NULL,
    tax_amount     DOUBLE PRECISION NOT NULL,
    total          DOUBLE PRECISION NOT NULL,
    currency       VARCHAR(8) NOT NULL DEFAULT '₺',
    status         VARCHAR(16) NOT NULL DEFAULT 'unpaid',  -- 'paid' | 'unpaid' | 'overdue'
    issued_at      TIMESTAMPTZ NOT NULL,
    due_date       DATE NOT NULL,
    paid_at        TIMESTAMPTZ,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- One invoice per meter per month; makes generator re-runs idempotent.
    UNIQUE (meter_id, period_start)
);

CREATE INDEX idx_invoices_user ON invoices (user_id, period_start DESC);
CREATE INDEX idx_invoices_site ON invoices (site_id, period_start DESC);
CREATE INDEX idx_invoices_status ON invoices (status);
