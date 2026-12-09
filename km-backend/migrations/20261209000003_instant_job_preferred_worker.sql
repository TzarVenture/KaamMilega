-- Instant Milega G9: "Book again" offers the new booking first to the worker of the old one
ALTER TABLE app.instant_jobs ADD COLUMN preferred_worker_id app.object_id;
