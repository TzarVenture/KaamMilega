-- Where Instant Milega takes bookings. A booking whose address is outside every active area is
-- refused (INSTANT_AREA_NOT_SERVED). With no active areas at all, bookings are taken anywhere.
-- Add a city with one INSERT; switch one off with active = false.
CREATE TABLE app.instant_service_areas (
    code       text          PRIMARY KEY CHECK (code ~ '^[a-z][a-z0-9_]{1,40}$'),
    name       text          NOT NULL,
    lat        numeric(9, 6) NOT NULL CHECK (lat BETWEEN -90 AND 90),
    lng        numeric(9, 6) NOT NULL CHECK (lng BETWEEN -180 AND 180),
    radius_km  numeric(6, 2) NOT NULL CHECK (radius_km > 0 AND radius_km <= 200),
    active     boolean       NOT NULL DEFAULT true,
    sort_order integer       NOT NULL DEFAULT 0,
    created_at timestamptz   NOT NULL DEFAULT now(),
    updated_at timestamptz   NOT NULL DEFAULT now()
);
CREATE TRIGGER instant_service_areas_touch_updated_at BEFORE UPDATE ON app.instant_service_areas
    FOR EACH ROW EXECUTE FUNCTION app.touch_updated_at();

-- Keep Supabase's public API roles out, like every other table
ALTER TABLE app.instant_service_areas ENABLE ROW LEVEL SECURITY;

-- Launch cities. Mumbai: 40 km from the centre takes in Thane, Navi Mumbai and Mira-Bhayandar.
-- Pune: 25 km takes in Pimpri-Chinchwad, Hinjewadi, Hadapsar and Wagholi.
INSERT INTO app.instant_service_areas (code, name, lat, lng, radius_km, sort_order) VALUES
    ('mumbai', 'Mumbai', 19.076000, 72.877700, 40, 1),
    ('pune', 'Pune', 18.520400, 73.856700, 25, 2);
