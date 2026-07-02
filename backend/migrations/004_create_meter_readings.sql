-- Migration: 004_create_meter_readings
-- Time-series store for meter readings (15-min interval, manual or simulated).
-- Uses a TimescaleDB hypertable for efficient time-range queries.

CREATE EXTENSION IF NOT EXISTS timescaledb;

CREATE TABLE meter_readings (
    time     TIMESTAMPTZ NOT NULL,
    meter_id UUID NOT NULL REFERENCES meters(id) ON DELETE CASCADE,
    user_id  UUID,
    value    DOUBLE PRECISION NOT NULL,  -- consumption in the interval (kWh or m3)
    unit     VARCHAR(10) NOT NULL,
    source   VARCHAR(16) NOT NULL DEFAULT 'simulated'  -- 'manual' | 'simulated'
);

SELECT create_hypertable('meter_readings', 'time', if_not_exists => TRUE);

CREATE INDEX idx_meter_readings_meter_time ON meter_readings (meter_id, time DESC);
