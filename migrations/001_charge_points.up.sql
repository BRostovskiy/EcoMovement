CREATE TABLE IF NOT EXISTS charge_points (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    external_id TEXT UNIQUE,
    name        TEXT NOT NULL,
    latitude    DOUBLE PRECISION NOT NULL CHECK (latitude  BETWEEN -90  AND 90),
    longitude   DOUBLE PRECISION NOT NULL CHECK (longitude BETWEEN -180 AND 180),
    status      TEXT NOT NULL CHECK (status IN ('AVAILABLE', 'OCCUPIED', 'OFFLINE')),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Backs the bounding-box prefilter in Nearby.
CREATE INDEX IF NOT EXISTS charge_points_lat_lon_idx
    ON charge_points (latitude, longitude);
