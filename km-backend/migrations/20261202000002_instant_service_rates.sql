-- Different hourly rate per Instant Milega service (decided 2 Dec 2026). The worker gets the full
-- amount at launch; every rate is well above the Maharashtra minimum wage (about ₹68-76 an hour).
UPDATE app.instant_services SET hourly_rate_paise = 11900 WHERE code = 'dishwashing';
UPDATE app.instant_services SET hourly_rate_paise = 12900 WHERE code = 'laundry_ironing';
UPDATE app.instant_services SET hourly_rate_paise = 14900 WHERE code = 'house_cleaning';
UPDATE app.instant_services SET hourly_rate_paise = 16900 WHERE code = 'kitchen_prep';
