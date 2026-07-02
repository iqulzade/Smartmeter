-- Migration: 003_create_meter_assets
-- Geography + physical asset hierarchy for meters:
--   city -> district -> site -> building -> meter
-- The existing `sites` table (RBAC scoping) is EXTENDED rather than duplicated,
-- so there is a single "site" concept shared by RBAC and geography.
-- external_ref holds the original SQLite integer id to make import idempotent.

CREATE TYPE utility_type AS ENUM ('electricity', 'water', 'natural_gas');

CREATE TABLE cities (
    id           UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    external_ref BIGINT UNIQUE,
    name         VARCHAR(100) NOT NULL,
    region       VARCHAR(100),
    latitude     DOUBLE PRECISION,
    longitude    DOUBLE PRECISION
);

CREATE TABLE districts (
    id           UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    external_ref BIGINT UNIQUE,
    city_id      UUID NOT NULL REFERENCES cities(id),
    name         VARCHAR(100) NOT NULL,
    latitude     DOUBLE PRECISION,
    longitude    DOUBLE PRECISION,
    population   INTEGER
);
CREATE INDEX idx_districts_city ON districts(city_id);

-- Extend the existing sites table with geography fields.
ALTER TABLE sites ALTER COLUMN address DROP NOT NULL;
ALTER TABLE sites ADD COLUMN external_ref   BIGINT UNIQUE;
ALTER TABLE sites ADD COLUMN district_id    UUID REFERENCES districts(id);
ALTER TABLE sites ADD COLUMN site_type      VARCHAR(30);
ALTER TABLE sites ADD COLUMN total_area_m2  INTEGER;
ALTER TABLE sites ADD COLUMN latitude       DOUBLE PRECISION;
ALTER TABLE sites ADD COLUMN longitude      DOUBLE PRECISION;
CREATE INDEX idx_sites_district ON sites(district_id);

CREATE TABLE buildings (
    id                UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    external_ref      BIGINT UNIQUE,
    site_id           UUID NOT NULL REFERENCES sites(id),
    name              VARCHAR(255) NOT NULL,
    building_type     VARCHAR(50),
    floor_count       INTEGER,
    unit_count        INTEGER,
    construction_year INTEGER,
    total_area_m2     INTEGER,
    business_size     VARCHAR(20),
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_buildings_site ON buildings(site_id);

CREATE TABLE meters (
    id                UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    external_ref      BIGINT UNIQUE,
    building_id       UUID REFERENCES buildings(id),
    site_id           UUID REFERENCES sites(id),
    user_id           UUID REFERENCES users(id),
    serial_number     VARCHAR(64) UNIQUE NOT NULL,
    utility_type      utility_type NOT NULL,
    installation_date DATE,
    is_smart          BOOLEAN NOT NULL DEFAULT TRUE,
    manufacturer      VARCHAR(100),
    -- Average per-interval magnitude used by the demo generator for realism.
    baseline          DOUBLE PRECISION NOT NULL DEFAULT 0,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_meters_user ON meters(user_id);
CREATE INDEX idx_meters_building ON meters(building_id);
CREATE INDEX idx_meters_site ON meters(site_id);
CREATE INDEX idx_meters_utility ON meters(utility_type);
