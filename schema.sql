CREATE SEQUENCE IF NOT EXISTS patient_seq START 3;
CREATE SEQUENCE IF NOT EXISTS observation_seq;
CREATE SEQUENCE IF NOT EXISTS alert_seq;
CREATE SEQUENCE IF NOT EXISTS device_reading_seq;

CREATE TABLE IF NOT EXISTS patients (
    id         TEXT PRIMARY KEY,
    first_name TEXT    NOT NULL,
    age        INTEGER NOT NULL CHECK (age > 0),
    ward       TEXT    NOT NULL
);

CREATE TABLE IF NOT EXISTS observations (
    id                TEXT PRIMARY KEY,
    patient_id        TEXT        NOT NULL REFERENCES patients (id),
    source            TEXT        NOT NULL,
    recorded_by       TEXT        NOT NULL DEFAULT '',
    respiratory_rate  INTEGER,
    oxygen_saturation INTEGER,
    spo2_scale        INTEGER     NOT NULL DEFAULT 0,
    on_oxygen         BOOLEAN,
    systolic_bp       INTEGER,
    heart_rate        INTEGER,
    consciousness     TEXT,
    temperature       DOUBLE PRECISION,
    recorded_at       TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS observations_patient_idx
    ON observations (patient_id, recorded_at DESC);

CREATE TABLE IF NOT EXISTS alerts (
    id              TEXT PRIMARY KEY,
    patient_id      TEXT        NOT NULL REFERENCES patients (id),
    observation_id  TEXT REFERENCES observations (id),
    risk            TEXT        NOT NULL DEFAULT '',
    reason          TEXT        NOT NULL,
    status          TEXT        NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL,
    escalated       BOOLEAN     NOT NULL DEFAULT FALSE,
    escalated_at    TIMESTAMPTZ,
    acknowledged_by TEXT        NOT NULL DEFAULT '',
    acknowledged_at TIMESTAMPTZ,
    action_taken    TEXT        NOT NULL DEFAULT '',
    action_at       TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS device_readings (
    id                TEXT PRIMARY KEY,
    patient_id        TEXT        NOT NULL REFERENCES patients (id),
    device_id         TEXT        NOT NULL,
    measured_at       TIMESTAMPTZ NOT NULL,
    received_at       TIMESTAMPTZ NOT NULL,
    signal_quality    TEXT        NOT NULL,
    respiratory_rate  INTEGER,
    oxygen_saturation INTEGER,
    systolic_bp       INTEGER,
    heart_rate        INTEGER,
    temperature       DOUBLE PRECISION,
    status            TEXT        NOT NULL,
    observation_id    TEXT REFERENCES observations (id),
    reviewed_by       TEXT        NOT NULL DEFAULT '',
    reviewed_at       TIMESTAMPTZ
);

INSERT INTO patients (id, first_name, age, ward) VALUES
    ('P001', 'Amara', 35, 'Ward A'),
    ('P002', 'Daniel', 42, 'Ward B')
ON CONFLICT (id) DO NOTHING;


CREATE UNIQUE INDEX IF NOT EXISTS alerts_one_open_per_risk
    ON alerts (patient_id, risk)
    WHERE status = 'open' AND risk <> '';
    

CREATE TABLE IF NOT EXISTS devices (
    id           TEXT PRIMARY KEY,
    name         TEXT        NOT NULL,
    key_hash     TEXT        NOT NULL UNIQUE,
    active       BOOLEAN     NOT NULL DEFAULT TRUE,
    created_at   TIMESTAMPTZ NOT NULL,
    last_seen_at TIMESTAMPTZ
);