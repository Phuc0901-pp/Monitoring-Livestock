-- Datamars Livestock Commercial SaaS Schema (PostgreSQL 16 + TimescaleDB)
-- Optional scale-up schema when migrating from Synology JSONL storage to TimescaleDB.

CREATE EXTENSION IF NOT EXISTS timescaledb;

CREATE TABLE IF NOT EXISTS tenants (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS farms (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id),
    name TEXT NOT NULL,
    gateway_mac TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS animals (
    id BIGSERIAL PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id),
    farm_id TEXT NOT NULL REFERENCES farms(id),
    vid TEXT NOT NULL,
    eid CHAR(15) NOT NULL CHECK (eid ~ '^[0-9]{15}$' AND LEFT(eid, 3) <> '000'),
    lid TEXT NOT NULL,
    herd_group TEXT NOT NULL,
    lactation INT NOT NULL DEFAULT 1,
    reproductive_status TEXT NOT NULL,
    active_tag_id TEXT NOT NULL,
    UNIQUE (farm_id, vid),
    UNIQUE (tenant_id, eid)
);

CREATE TABLE IF NOT EXISTS telemetry_6h (
    ts_utc TIMESTAMPTZ NOT NULL,
    tenant_id TEXT NOT NULL,
    farm_id TEXT NOT NULL,
    vid TEXT NOT NULL,
    heat_intensity INT NOT NULL,
    health_index INT NOT NULL,
    rumination_min INT NOT NULL,
    feeding_min INT NOT NULL,
    resting_min INT NOT NULL,
    other_min INT NOT NULL,
    standing_min INT NOT NULL,
    lying_min INT NOT NULL,
    battery_pct DOUBLE PRECISION,
    rssi_dbm DOUBLE PRECISION,
    temperature_c DOUBLE PRECISION
);

SELECT create_hypertable('telemetry_6h', 'ts_utc', if_not_exists => TRUE);
SELECT add_retention_policy('telemetry_6h', INTERVAL '730 days', if_not_exists => TRUE);

CREATE TABLE IF NOT EXISTS audit_logs (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL,
    farm_id TEXT NOT NULL,
    actor_id TEXT NOT NULL,
    actor_role TEXT NOT NULL,
    action TEXT NOT NULL,
    target_id TEXT NOT NULL,
    pre_state_json JSONB NOT NULL,
    post_state_json JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- NĐ 53/2022/NĐ-CP & ISO 27001: enforce append-only WORM audit trail.
CREATE OR REPLACE FUNCTION deny_audit_mutation() RETURNS TRIGGER AS $$
BEGIN
    RAISE EXCEPTION 'audit_logs is append-only (WORM policy)';
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_audit_worm_update ON audit_logs;
CREATE TRIGGER trg_audit_worm_update
    BEFORE UPDATE OR DELETE ON audit_logs
    FOR EACH ROW EXECUTE FUNCTION deny_audit_mutation();
