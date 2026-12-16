-- Instant Milega opens in the client's 13 markets (list of 16 Dec 2026), all switched on.
-- Mumbai keeps its 50 km (it takes in Thane, Virar, Badlapur and Panvel). Pune goes from 25 to
-- 30 km to take in Chakan and Talegaon. Where areas overlap (Delhi NCR and Noida), a booking
-- belongs to the one it is deepest inside.
INSERT INTO app.instant_service_areas (code, name, lat, lng, radius_km, sort_order) VALUES
    ('delhi_ncr',     'Delhi NCR',     28.613900, 77.209000, 40, 3),
    ('noida',         'Noida',         28.535500, 77.391000, 30, 4),
    ('greater_noida', 'Greater Noida', 28.467100, 77.513800, 25, 5),
    ('gurugram',      'Gurugram',      28.464600, 77.029900, 25, 6),
    ('manesar',       'Manesar',       28.358800, 76.938700, 15, 7),
    ('faridabad',     'Faridabad',     28.403100, 77.310600, 25, 8),
    ('bhiwadi',       'Bhiwadi',       28.203900, 76.837400, 20, 9),
    ('neemrana',      'Neemrana',      27.992200, 76.385700, 20, 10),
    ('bhiwandi',      'Bhiwandi',      19.302600, 73.058800, 20, 11),
    ('ahmedabad',     'Ahmedabad',     23.021500, 72.580100, 30, 12),
    ('vadodara',      'Vadodara',      22.297300, 73.194300, 20, 13)
ON CONFLICT (code) DO NOTHING;

UPDATE app.instant_service_areas SET radius_km = 30 WHERE code = 'pune' AND radius_km < 30;
