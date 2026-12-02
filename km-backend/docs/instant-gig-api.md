# Instant Milega gig flow API (app)

How a gig runs from booking to payment and rating. Instant Milega is used only in the app; the
website is an introduction page that sends people to the app. All routes need the usual
`Authorization: Bearer` token and live under `/api/instant-work`. Errors use the normal shape
`{"error": "<English message>", "code": "<CODE>"}`. Maps (address search, ETA) are in
`maps-api.md`.

## The flow

```
Hirer books a service ──► nearby free workers get a push ──► a worker accepts
      │                                                          │
      │  hirer's app shows START code                            ▼
      └──────────────────────────────────────────► worker arrives, types START code
                                                                 │ billing starts
         hirer's app shows END code                              ▼
      ┌──────────────────────────────────────────── work done, worker types END code
      ▼                                                          (or hirer taps "Finish")
  billed time × hourly rate is paid from the hirer's wallet to the worker's earnings
      │
      ▼
  hirer rates the worker (1 to 5 stars)
```

## 1. Rate card

`GET /api/instant-work/services`

```json
{
  "services": [
    { "code": "house_cleaning", "name": "House cleaning", "description": "Sweeping, mopping, dusting and tidying", "hourly_rate": 149, "active": true },
    { "code": "dishwashing", "name": "Dishwashing", "description": "Washing and drying dishes, cleaning the sink", "hourly_rate": 149, "active": true },
    { "code": "laundry_ironing", "name": "Laundry and ironing", "description": "Washing, drying, folding and ironing clothes", "hourly_rate": 149, "active": true },
    { "code": "kitchen_prep", "name": "Kitchen prep", "description": "Cutting, chopping and meal preparation help", "hourly_rate": 149, "active": true }
  ]
}
```

KaamMilega sets the prices, so neither side types a rate. Use `code` everywhere a skill is sent
(booking, going free now, radar and feed filters) and show `name` to people. Load the list from
the server; don't hard-code it, because services and prices will change.

**Billing:** at least 1 hour, then in 15-minute steps (rounded up), at most 12 hours.
Examples at ₹149/hour: 40 min = ₹149, 1 h 10 min = ₹186.25, 1 h 35 min = ₹260.75.
No KaamMilega fee at launch: the worker gets the full amount.

## 2. Worker goes free now

`POST /api/instant-work/availability` as before, but `skill` must be a service `code`
(`400 INSTANT_SERVICE_UNKNOWN` otherwise). `hourly_rate` is ignored.

## 3. Hirer books

`POST /api/instant-work/dispatch` as before (see `maps-api.md` for `place_id`), with:
- `skill`: a service `code` (required).
- `pay_rate` and `rate_type` are ignored: the server uses the rate card (hourly).
- `duration_hours`: optional estimate (default 1). Billing uses the real time.

Before posting, the hirer's wallet **main balance** must cover **one hour** of the service (bonus credit from cashback, coupons or referrals can't pay a worker):
`400 INSTANT_WALLET_LOW` "add money to your wallet first: one hour of this service is ₹149".
Show a "Top up wallet" button.

When the job is posted, free workers within the radius with that service get a push
notification (type `instant_job_nearby`, `metadata.job_id`). Open the job from it.

## 4. Codes (hirer side)

`GET /api/instant-work/recruiter/active-job` now includes `codes`:

| Job status | `codes` | Show to the hirer |
|---|---|---|
| `ACCEPTED` (worker on the way) | `{"start_code": "4821"}` | "Give this code to the worker when they arrive" |
| `IN_PROGRESS` (working) | `{"end_code": "9137"}` | "Give this code when the work is done" |
| other | absent | nothing |

The worker never receives the codes from the server; they must get them from the hirer.

## 5. Worker starts

`PUT /api/instant-work/jobs/{id}/start` with `{"code": "4821"}`
→ the job with `status: "IN_PROGRESS"` and `started_at`. Billing starts now.

| Error | Meaning |
|---|---|
| `400 INSTANT_CODE_WRONG` | Wrong code |
| `409 INSTANT_JOB_WRONG_STATE` | Not an accepted job (already started, cancelled…) |
| `404 INSTANT_JOB_NOT_FOUND` | Not this worker's job |
| `429 TOO_MANY_REQUESTS` | More than 10 code tries in 10 minutes |

The hirer gets a push `instant_job_started`.

## 6. Finishing and payment

Worker: `PUT /api/instant-work/jobs/{id}/complete` with `{"code": "9137"}`.
Hirer (if the worker can't enter the code, or left): `PUT /api/instant-work/jobs/{id}/finish`
(no body). Both bill and pay the same way.

The response is the job with `ended_at`, `billed_minutes`, `amount` (rupees) and:

- **Paid** (normal case): `status: "CLOSED"`, `paid_at` set. The money has moved from the hirer's
  wallet main balance to the worker's **earnings**. The worker gets a
  push `instant_job_paid`.
- **Hirer's wallet short:** `status: "COMPLETED"`, `paid_at` absent, `amount` is due. The hirer
  gets a push `instant_job_payment_due`. Show "Top up and pay ₹X"; after topping up call
  `PUT /api/instant-work/jobs/{id}/close`. Until it's paid the hirer can't post another job
  (`409 INSTANT_OPEN_JOB_EXISTS`).

`PUT /jobs/{id}/close` errors: `400 WALLET_INSUFFICIENT` (still short), `409 INSTANT_JOB_NOT_COMPLETED`
(not finished, or already paid).

Finishing before starting: `400 INSTANT_NOT_STARTED`. Wrong code: `400 INSTANT_CODE_WRONG`.

## 7. Rating

`PUT /api/instant-work/jobs/{id}/rate` (hirer) with `{"rating": 4, "comment": "On time, good work"}`

- `rating` 1 to 5, `comment` optional, up to 500 characters.
- Once per job, after it's finished (`COMPLETED` or `CLOSED`): otherwise
  `409 INSTANT_RATING_NOT_ALLOWED`. Bad stars: `400 INSTANT_RATING_INVALID`.
- The worker's `rating` (shown on the radar, which is sorted by rating) becomes the average of
  their rated gigs.
- Ask for the rating right after payment; the job stays readable from the response.

## 8. New job fields

| Field | When |
|---|---|
| `started_at`, `ended_at` | after start / end |
| `billed_minutes`, `amount` | after end |
| `paid_at` | after payment |
| `rating`, `rating_comment`, `rated_at` | after rating |
| `codes` | hirer's active job only (see 4) |

## Push notification types

`instant_job_nearby` (worker), `instant_job_claimed`, `instant_job_started`,
`instant_job_payment_due` (hirer), `instant_job_paid` (worker). Each has `metadata.job_id`.
