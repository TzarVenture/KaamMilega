# Instant Milega booking flow API (app)

How a booking runs from posting to payment and rating. Instant Milega is used only in the app; the
website is an introduction page that sends people to the app. All routes need the usual
`Authorization: Bearer` token and live under `/api/instant-work`. Errors use the normal shape
`{"error": "<English message>", "code": "<CODE>"}`. Maps (address search, ETA) are in
`maps-api.md`.

**Words in the app:** never show the word "gig". Most of our users are ordinary and blue-collar
people, so the hirer sees **"booking"** and the worker sees **"kaam"** (Hindi काम) in every
language: "New kaam for you", "10 kaam credits", "Your booking has started". Codes and field names
below (`GIG_UNAVAILABLE`, `gig_payout`) stay as they are; only the words on screen change.

## The flow

```
Hirer books a service ──► offered to one worker at a time (60 s each) ──► a worker accepts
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
    { "code": "dishwashing", "name": "Dishwashing", "description": "Washing and drying dishes, cleaning the sink", "hourly_rate": 119, "active": true },
    { "code": "laundry_ironing", "name": "Laundry and ironing", "description": "Washing, drying, folding and ironing clothes", "hourly_rate": 129, "active": true },
    { "code": "kitchen_prep", "name": "Kitchen prep", "description": "Cutting, chopping and meal preparation help", "hourly_rate": 169, "active": true },
    { "code": "bathroom_cleaning", "name": "Bathroom cleaning", "description": "Toilet, basin, tiles, mirror and floor", "hourly_rate": 169, "active": true }
  ]
}
```

(Shortened. There are 15 services from migration 20261207000001: the full list with prices is in
`instant-milega-app-guide.md`, section 1.)

KaamMilega sets the prices, so neither side types a rate. Use `code` everywhere a skill is sent
(booking, going free now, radar and feed filters) and show `name` to people. Load the list from
the server; don't hard-code it, because services and prices will change.

**Billing:** at least 1 hour, then in 15-minute steps (rounded up), at most 12 hours.
Examples for house cleaning at ₹149/hour: 40 min = ₹149, 1 h 10 min = ₹186.25, 1 h 35 min = ₹260.75.
No KaamMilega fee at launch: the worker gets the full amount.

## 1a. Service areas (cities)

Bookings are taken only inside the launch cities: Mumbai (40 km from the centre, takes in Thane,
Navi Mumbai and Mira-Bhayandar) and Pune (25 km, takes in Pimpri-Chinchwad and Hinjewadi). The team
adds or switches off cities in the database (`app.instant_service_areas`); no app update needed.

`GET /api/instant-work/areas?lat=19.1197&lng=72.8468`

```json
{
  "areas": [
    { "code": "mumbai", "name": "Mumbai", "lat": 19.076, "lng": 72.8777, "radius_km": 40 },
    { "code": "pune", "name": "Pune", "lat": 18.5204, "lng": 73.8567, "radius_km": 25 }
  ],
  "served": true,
  "area": "mumbai"
}
```

- Call it with the hirer's location (or the picked address) **before** the booking form. When
  `served` is false, show "Instant Milega isn't in your area yet" and the notify-me form
  (`POST /api/app-waitlist` with `city`).
- Without `lat`/`lng` it only lists `areas` (to draw them on a map).
- `POST /dispatch` checks the same thing: outside every area it answers
  `400 INSTANT_AREA_NOT_SERVED` "Instant Milega isn't in this area yet…" (before the wallet check).
- If no areas are set up at all, bookings are taken everywhere and `served` is always true.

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

The booking is then offered to workers **one at a time**, like Urban Company and Snabbit
(section 3a). The response and `GET /recruiter/active-job` show where it is:

| Field | Meaning |
|---|---|
| `status: "DISPATCHING"` | still looking for a worker |
| `offer_mode: "queue"` | being offered to one worker at a time |
| `offer_mode: "open"` | open to every free worker nearby |
| `offers_made` | how many workers it has been offered to |
| `expires_at` | the booking ends unaccepted at this time (8 minutes after posting) |

Show a "Finding a worker" screen with a cancel button (`PUT /jobs/{id}/cancel`) until
`status` is `ACCEPTED`. Refresh it every few seconds. While a booking is looking for a worker,
the hirer can't post another one (`409 INSTANT_OPEN_JOB_EXISTS`).

## 3a. Offers (worker side)

1. The nearest free worker with that service gets the booking first, and has **60 seconds** to
   accept or decline. Workers rated below 3 stars come after everyone else; new workers count as
   good.
2. If they decline or the 60 seconds run out, the next worker gets it. A worker never gets the
   same booking twice, and holds at most one offer at a time.
3. After 3 workers, or when no other worker is free, the booking opens to every free worker
   nearby (push `instant_job_nearby`), except those who declined it. The first to accept gets it.

The offered worker gets a notification `instant_job_offer` whose `metadata` has `job_id` and
`offer_expires_at` (the deadline, RFC 3339) in the in-app list and WebSocket. The phone push (FCM)
carries `job_id` and `offer_expires_at` in its data too. Pushes can be missed, so always show the
offer from `GET /api/instant-work/candidate/status`, which now has `current_offer`:

```json
{
  "is_free_now": true,
  "current_offer": {
    "id": "6566c2f1a1b2c3d4e5f60718", "skill": "house_cleaning", "address": "Andheri East",
    "pay_rate": 149, "offer_mode": "queue", "offer_expires_at": "2026-12-02T10:15:30Z"
  }
}
```

Poll it every few seconds while the worker is free. Show a full-screen offer with a countdown
to `offer_expires_at`, and two buttons:

- **Accept:** `POST /api/instant-work/claim` with `{"job_id": "…"}` (as before). After the
  deadline: `409 GIG_UNAVAILABLE`, "this kaam has already been taken by another worker or has
  expired".
- **Decline:** `PUT /api/instant-work/jobs/{id}/decline` (no body) → `{"declined": true}`.
  It goes to the next worker at once. `409 INSTANT_OFFER_GONE` if the offer already ran out, was
  taken or was cancelled. Limit: 30 declines in 10 minutes.

A worker who turns off "free now" while holding an offer passes it on at once. The feed
(`GET /candidate/feed`) shows a booking in the one-at-a-time stage only to the worker holding the
offer, and open bookings to everyone.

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
  their rated bookings.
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

`instant_job_offer` (worker, one-at-a-time offer), `instant_job_nearby` (worker), `instant_job_claimed`, `instant_job_started`,
`instant_job_payment_due` (hirer), `instant_job_paid` (worker). Each has `metadata.job_id` in the
in-app list and WebSocket, and `job_id` in the phone push's data (branch `feat/instant-live-tracking`, once deployed); the
offer push also has `offer_expires_at`. With the server switch `ENABLE_INSTANT_OFFER_RING=true`,
offer pushes are data-only on Android (the app rings them full screen itself, with `title` and
`body` from data); with it off (default) they are normal alerts. Either way they are high priority, and expire at the offer deadline; on
iOS they are time-sensitive alerts. The other Instant pushes are high priority on the Android
channel `instant_updates`. Full app guide: `instant-milega-app-guide.md`.
