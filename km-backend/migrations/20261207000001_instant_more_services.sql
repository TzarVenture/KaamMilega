-- More Instant Milega services, in line with what Pronto, Snabbit and Insta Help offer. The app
-- lists every active service; the website shows four with photos and the rest in a price list.
-- Heavier or more skilled work has a higher hourly rate.
INSERT INTO app.instant_services (code, name, description, hourly_rate_paise, sort_order) VALUES
    ('bathroom_cleaning', 'Bathroom cleaning', 'Toilet, basin, tiles, mirror and floor', 16900, 5),
    ('kitchen_cleaning', 'Kitchen cleaning', 'Slab, stove, tiles, sink and cabinet fronts', 14900, 6),
    ('balcony_window', 'Balcony and window cleaning', 'Windows, grills, balcony floor and railing', 14900, 7),
    ('fridge_cupboard', 'Fridge and cupboard cleaning', 'Fridge inside, cupboards and wardrobes cleaned and arranged', 14900, 8),
    ('cooking_help', 'Cooking help', 'Simple home meals: dal, sabzi, rice and rotis', 18900, 9),
    ('deep_cleaning', 'Deep cleaning', 'Corners, under furniture, doors, switches and skirting', 19900, 10),
    ('fan_light', 'Fan and light cleaning', 'Ceiling fans, lights and high shelves', 14900, 11),
    ('car_wash', 'Car washing', 'Outside wash and inside dusting at home', 14900, 12),
    ('plant_care', 'Plant care', 'Watering, trimming and cleaning pots and the garden', 12900, 13),
    ('packing_help', 'Packing and unpacking', 'Packing, unpacking and arranging for a move', 14900, 14),
    ('party_help', 'Party help', 'Serving, clearing and cleaning up after guests', 16900, 15)
ON CONFLICT (code) DO NOTHING;
