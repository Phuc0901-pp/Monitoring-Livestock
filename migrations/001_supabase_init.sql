-- TBSG Monitoring Livestock · Supabase PostgreSQL Schema (Zero TimescaleDB)
-- Run this script once inside Supabase Dashboard -> SQL Editor -> New Query.

CREATE TABLE IF NOT EXISTS tenants (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO tenants (id, name)
VALUES ('tbsg-vn', 'TBSG Livestock Vietnam')
ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS app_users (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id),
    email TEXT NOT NULL UNIQUE,
    display_name TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    role TEXT NOT NULL,
    allowed_farm_ids TEXT[] NOT NULL DEFAULT '{}',
    active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS farms (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id),
    name TEXT NOT NULL,
    timezone TEXT NOT NULL DEFAULT 'Asia/Ho_Chi_Minh',
    total_animals INT NOT NULL DEFAULT 0,
    gateway_online BOOLEAN NOT NULL DEFAULT TRUE,
    tag_total INT NOT NULL DEFAULT 0,
    last_sync_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS gateways (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id),
    farm_id TEXT NOT NULL REFERENCES farms(id),
    farm_name TEXT NOT NULL,
    mac TEXT NOT NULL UNIQUE,
    serial_number TEXT NOT NULL,
    name TEXT NOT NULL,
    location TEXT NOT NULL DEFAULT '',
    firmware_version TEXT NOT NULL DEFAULT '',
    battery_voltage_v DOUBLE PRECISION NOT NULL DEFAULT 0,
    supply_voltage_v DOUBLE PRECISION NOT NULL DEFAULT 0,
    online BOOLEAN NOT NULL DEFAULT TRUE,
    connected_tags INT NOT NULL DEFAULT 0,
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    uptime_pct_30d DOUBLE PRECISION NOT NULL DEFAULT 100
);

CREATE TABLE IF NOT EXISTS readers (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id),
    farm_id TEXT NOT NULL REFERENCES farms(id),
    farm_name TEXT NOT NULL,
    device_model TEXT NOT NULL,
    device_category TEXT NOT NULL,
    serial_number TEXT NOT NULL,
    firmware_version TEXT NOT NULL DEFAULT '',
    last_user TEXT NOT NULL DEFAULT '',
    sync_stale BOOLEAN NOT NULL DEFAULT FALSE,
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS active_tags (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id),
    farm_id TEXT NOT NULL REFERENCES farms(id),
    farm_name TEXT NOT NULL,
    type TEXT NOT NULL,
    animal_vid TEXT NOT NULL DEFAULT '',
    animal_eid TEXT NOT NULL DEFAULT '',
    state TEXT NOT NULL,
    battery_pct DOUBLE PRECISION NOT NULL DEFAULT 100,
    temperature_c DOUBLE PRECISION NOT NULL DEFAULT 38.5,
    rssi_dbm DOUBLE PRECISION NOT NULL DEFAULT -65,
    last_gateway_mac TEXT NOT NULL DEFAULT '',
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS animals (
    id TEXT PRIMARY KEY,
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

CREATE TABLE IF NOT EXISTS heat_alerts (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id),
    farm_id TEXT NOT NULL REFERENCES farms(id),
    vid TEXT NOT NULL,
    eid TEXT NOT NULL,
    heat_intensity INT NOT NULL,
    urgency TEXT NOT NULL,
    is_inseminated BOOLEAN NOT NULL DEFAULT FALSE,
    heat_start_at TIMESTAMPTZ NOT NULL,
    ai_window_end_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS repro_issues (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id),
    farm_id TEXT NOT NULL REFERENCES farms(id),
    vid TEXT NOT NULL,
    eid TEXT NOT NULL,
    issue_type TEXT NOT NULL,
    detected_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS health_alerts (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id),
    farm_id TEXT NOT NULL REFERENCES farms(id),
    farm_name TEXT NOT NULL,
    vid TEXT NOT NULL,
    eid TEXT NOT NULL,
    active_tag_id TEXT NOT NULL DEFAULT '',
    health_index_pct INT NOT NULL,
    suspected_injury BOOLEAN NOT NULL DEFAULT FALSE,
    triage_state TEXT NOT NULL,
    clinical_category TEXT NOT NULL DEFAULT '',
    vet_note TEXT NOT NULL DEFAULT '',
    withdrawal_days INT NOT NULL DEFAULT 0,
    verified_by TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS maintenance_tickets (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id),
    farm_id TEXT NOT NULL REFERENCES farms(id),
    farm_name TEXT NOT NULL,
    device_id TEXT NOT NULL,
    device_kind TEXT NOT NULL,
    issue_type TEXT NOT NULL,
    status TEXT NOT NULL,
    assigned_to TEXT NOT NULL,
    notes TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    resolved_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS animal_events (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id),
    farm_id TEXT NOT NULL REFERENCES farms(id),
    farm_name TEXT NOT NULL,
    vid TEXT NOT NULL,
    event_type TEXT NOT NULL,
    note TEXT NOT NULL DEFAULT '',
    created_by TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS priority_alerts (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id),
    farm_id TEXT NOT NULL REFERENCES farms(id),
    farm_name TEXT NOT NULL,
    category TEXT NOT NULL,
    severity TEXT NOT NULL,
    title TEXT NOT NULL,
    entity_id TEXT NOT NULL,
    acknowledged BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS telemetry_6h (
    id BIGSERIAL PRIMARY KEY,
    ts_utc TIMESTAMPTZ NOT NULL,
    tenant_id TEXT NOT NULL REFERENCES tenants(id),
    farm_id TEXT NOT NULL REFERENCES farms(id),
    vid TEXT NOT NULL,
    heat_intensity INT NOT NULL DEFAULT 0,
    health_index INT NOT NULL DEFAULT 100,
    rumination_min INT NOT NULL DEFAULT 0,
    feeding_min INT NOT NULL DEFAULT 0,
    resting_min INT NOT NULL DEFAULT 0,
    other_min INT NOT NULL DEFAULT 0,
    standing_min INT NOT NULL DEFAULT 0,
    lying_min INT NOT NULL DEFAULT 0,
    battery_pct DOUBLE PRECISION,
    rssi_dbm DOUBLE PRECISION,
    temperature_c DOUBLE PRECISION
);

CREATE TABLE IF NOT EXISTS audit_logs (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id),
    farm_id TEXT NOT NULL,
    actor_id TEXT NOT NULL,
    actor_role TEXT NOT NULL,
    action TEXT NOT NULL,
    target_id TEXT NOT NULL,
    pre_state_json JSONB NOT NULL,
    post_state_json JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Composite indexes replacing TimescaleDB hypertable scans on standard PostgreSQL.
CREATE INDEX IF NOT EXISTS idx_telemetry_6h_farm_vid_ts ON telemetry_6h (farm_id, vid, ts_utc DESC);
CREATE INDEX IF NOT EXISTS idx_health_alerts_farm_state ON health_alerts (farm_id, triage_state, updated_at DESC);
CREATE INDEX IF NOT EXISTS idx_active_tags_farm_state ON active_tags (farm_id, state, last_seen_at DESC);
CREATE INDEX IF NOT EXISTS idx_animal_events_farm_created ON animal_events (farm_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_audit_logs_tenant_created ON audit_logs (tenant_id, created_at DESC);

-- Append-only WORM trigger on audit_logs.
CREATE OR REPLACE FUNCTION deny_audit_mutation() RETURNS TRIGGER AS $$
BEGIN
    RAISE EXCEPTION 'audit_logs is append-only (WORM policy)';
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_audit_worm_update ON audit_logs;
CREATE TRIGGER trg_audit_worm_update
    BEFORE UPDATE OR DELETE ON audit_logs
    FOR EACH ROW EXECUTE FUNCTION deny_audit_mutation();

-- Lock public PostgREST anon access with Row Level Security (backend uses secret key).
ALTER TABLE tenants ENABLE ROW LEVEL SECURITY;
ALTER TABLE app_users ENABLE ROW LEVEL SECURITY;
ALTER TABLE farms ENABLE ROW LEVEL SECURITY;
ALTER TABLE gateways ENABLE ROW LEVEL SECURITY;
ALTER TABLE readers ENABLE ROW LEVEL SECURITY;
ALTER TABLE active_tags ENABLE ROW LEVEL SECURITY;
ALTER TABLE animals ENABLE ROW LEVEL SECURITY;
ALTER TABLE heat_alerts ENABLE ROW LEVEL SECURITY;
ALTER TABLE repro_issues ENABLE ROW LEVEL SECURITY;
ALTER TABLE health_alerts ENABLE ROW LEVEL SECURITY;
ALTER TABLE maintenance_tickets ENABLE ROW LEVEL SECURITY;
ALTER TABLE animal_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE priority_alerts ENABLE ROW LEVEL SECURITY;
ALTER TABLE telemetry_6h ENABLE ROW LEVEL SECURITY;
ALTER TABLE audit_logs ENABLE ROW LEVEL SECURITY;

-- Grant privileges to Supabase service_role (used by backend SUPABASE_SECRET_KEY)
GRANT USAGE ON SCHEMA public TO service_role;
GRANT ALL PRIVILEGES ON ALL TABLES IN SCHEMA public TO service_role;
GRANT ALL PRIVILEGES ON ALL SEQUENCES IN SCHEMA public TO service_role;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT ALL ON TABLES TO service_role;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT ALL ON SEQUENCES TO service_role;
