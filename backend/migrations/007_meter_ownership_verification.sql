-- Migration: 007_meter_ownership_verification
-- Tracks whether a meter's ownership has been verified against E-Devlet
-- (e-Devlet Kapısı). Faz 1 uses a mock verifier; the columns and flow stay the
-- same when a real provider is wired.

ALTER TABLE meters ADD COLUMN IF NOT EXISTS ownership_verified    BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE meters ADD COLUMN IF NOT EXISTS ownership_verified_at TIMESTAMPTZ;
