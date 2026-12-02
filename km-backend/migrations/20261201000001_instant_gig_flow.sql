-- Instant Milega gig flow (1 Dec 2026): a rate card set by KaamMilega (modelled on Urban Company
-- Insta Help), start and end codes the hirer gives the worker, billed time, payment from the
-- hirer's wallet to the worker's earnings when the job ends, and a rating afterwards.

-- The services a hirer can book and their hourly price. Jobs and workers use the code as their skill.
CREATE TABLE app.instant_services (
    code              text        PRIMARY KEY CHECK (code ~ '^[a-z][a-z0-9_]{1,40}$'),
    name              text        NOT NULL,
    description       text        NOT NULL DEFAULT '',
    hourly_rate_paise bigint      NOT NULL CHECK (hourly_rate_paise > 0),
    active            boolean     NOT NULL DEFAULT true,
    sort_order        integer     NOT NULL DEFAULT 0,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now()
);
CREATE TRIGGER instant_services_touch_updated_at BEFORE UPDATE ON app.instant_services
    FOR EACH ROW EXECUTE FUNCTION app.touch_updated_at();

-- Household services at ₹149 an hour: about 2.2 times the Maharashtra minimum wage (₹68 an
-- hour, unskilled, Zone I, Jul-Dec 2026) and in line with Insta Help partner pay (₹150-180)
INSERT INTO app.instant_services (code, name, description, hourly_rate_paise, sort_order) VALUES
    ('house_cleaning', 'House cleaning', 'Sweeping, mopping, dusting and tidying', 14900, 1),
    ('dishwashing', 'Dishwashing', 'Washing and drying dishes, cleaning the sink', 14900, 2),
    ('laundry_ironing', 'Laundry and ironing', 'Washing, drying, folding and ironing clothes', 14900, 3),
    ('kitchen_prep', 'Kitchen prep', 'Cutting, chopping and meal preparation help', 14900, 4);

-- The gig itself: codes, times, the amount billed and paid, and the hirer's rating
ALTER TABLE app.instant_jobs
    ADD COLUMN start_code     text        CHECK (start_code IS NULL OR start_code ~ '^[0-9]{4}$'),
    ADD COLUMN end_code       text        CHECK (end_code IS NULL OR end_code ~ '^[0-9]{4}$'),
    ADD COLUMN started_at     timestamptz,
    ADD COLUMN ended_at       timestamptz,
    ADD COLUMN billed_minutes integer     CHECK (billed_minutes IS NULL OR billed_minutes > 0),
    ADD COLUMN amount_paise   bigint      CHECK (amount_paise IS NULL OR amount_paise >= 0),
    ADD COLUMN paid_at        timestamptz,
    ADD COLUMN rating         smallint    CHECK (rating IS NULL OR rating BETWEEN 1 AND 5),
    ADD COLUMN rating_comment text        NOT NULL DEFAULT '',
    ADD COLUMN rated_at       timestamptz;

-- Jobs already accepted when this runs get a start code too, so they can still be started
UPDATE app.instant_jobs SET start_code = lpad(floor(random() * 10000)::int::text, 4, '0')
    WHERE status = 'ACCEPTED' AND start_code IS NULL;

-- The hirer's payment for a gig is its own kind of wallet debit
ALTER TABLE app.wallet_transactions DROP CONSTRAINT wallet_transactions_category_check;
ALTER TABLE app.wallet_transactions ADD CONSTRAINT wallet_transactions_category_check
    CHECK (category IN ('topup', 'pass_purchase', 'session_booking', 'session_payout', 'gig_payout',
                        'withdrawal', 'bonus_reward', 'refund', 'event_ticket', 'recruiter_plan',
                        'cashback', 'recruiter_ad', 'referral_reward', 'gig_payment'));
