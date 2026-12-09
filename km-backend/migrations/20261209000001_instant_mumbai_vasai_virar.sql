-- Mumbai Instant area: 40 km left out Vasai-Virar (Nalasopara is at the edge, Virar about 43 km
-- from the centre). 50 km takes in Vasai, Nalasopara, Virar and Arnala, plus Badlapur and Panvel.
UPDATE app.instant_service_areas SET radius_km = 50 WHERE code = 'mumbai';
