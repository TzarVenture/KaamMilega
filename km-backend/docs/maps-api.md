# Maps API (Instant Milega)

Address search, map pins, routes and arrival times. Google is called only by our backend: the
app never holds the server key. (For drawing the map itself the app uses its own app-locked
Google Maps SDK key; that is separate from these endpoints.)

All routes need the usual `Authorization: Bearer` token. Errors use the normal shape
`{"error": "<English message>", "code": "<CODE>"}`.

## Is it on?

`GET /api/maps/config` → `{"enabled": true}`

When `enabled` is false (or any maps call answers `503`), show a plain address text box and the
straight-line distance, exactly as today. Nothing in Instant Milega depends on maps being on.

## Address search (job form)

1. When the hirer starts typing an address, make a **session token**: a new UUID v4
   (36 characters). Use the same token for every search call while they type, and for the
   place call when they pick a suggestion. Then throw it away and make a new one for the next
   search. This makes Google bill one search instead of one per letter.
2. Wait for a pause in typing (about 300 ms) and at least 3 characters, then call:

`GET /api/maps/autocomplete?q=andheri%20sta&session=<uuid>&lat=19.07&lng=72.87&lang=hi`

| Param | Required | Notes |
|---|---|---|
| `q` | yes | 3 to 120 characters |
| `session` | recommended | the UUID from step 1 |
| `lat`, `lng` | no | the phone's location; nearby places come first |
| `lang` | no | `en`, `hi`, `bn`, `gu`, `mr` (else the `Accept-Language` header, else English) |

```json
{
  "suggestions": [
    {
      "place_id": "ChIJD3Zj-9PJ5zsRPXoYeDzhiNw",
      "text": "Andheri Station (W), Andheri West, Mumbai, Maharashtra, India",
      "main_text": "Andheri Station (W)",
      "secondary_text": "Andheri West, Mumbai, Maharashtra, India"
    }
  ]
}
```

Show `main_text` in bold with `secondary_text` under it.

3. When they pick one, get its pin to show on the map:

`GET /api/maps/place/ChIJD3Zj-9PJ5zsRPXoYeDzhiNw?session=<uuid>`

```json
{
  "place_id": "ChIJD3Zj-9PJ5zsRPXoYeDzhiNw",
  "address": "Andheri West, Mumbai, Maharashtra 400058, India",
  "lat": 19.120523,
  "lng": 72.845693
}
```

## Posting the job with the picked place

`POST /api/instant-work/dispatch` takes two new optional fields:

```json
{
  "skill": "plumber",
  "place_id": "ChIJD3Zj-9PJ5zsRPXoYeDzhiNw",
  "session_token": "<the same uuid>",
  "address": "Flat 4, Sai Niwas, near Andheri station",
  "lat": 19.120523,
  "lng": 72.845693,
  "pay_rate": 500,
  "rate_type": "flat"
}
```

- With `place_id` (and maps on) the server takes the pin from Google, not from the app.
- Send the same `?lang=` (or `Accept-Language`) as the search used, so the server reuses the place
  it already looked up instead of asking Google again.
- `address` is what the hirer typed for the worker (flat number, landmark). If it's empty, the
  place's address is used.
- Still send `lat` and `lng`: if Google is down for a moment, the server uses them instead.
- Without `place_id` everything works as before (`lat`, `lng`, `address` required).
- `400 INSTANT_JOB_INVALID` "we couldn't find that address" means the place id was not
  accepted: ask the hirer to pick the address again.

## "Use my location"

`GET /api/maps/reverse?lat=19.076&lng=72.8777&lang=en`

```json
{
  "place_id": "ChIJMQB_kG3J5zsR8PS8LDdCxDc",
  "address": "1777, near DCB Bank, Kurla West, Mumbai, Maharashtra 400070, India",
  "lat": 19.076,
  "lng": 72.8777,
  "locality": "Mumbai",
  "postal_code": "400070"
}
```

Use it to fill the address box. The hirer can then edit the text before posting (send it as
`address`, with `lat`, `lng` and no `place_id`).

## Typed address to pin

`GET /api/maps/geocode?address=Thane%20station&lang=en` answers the same shape as reverse.
Prefer autocomplete for the job form; this is for an address that was typed in full.

## Route and arrival time

`POST /api/maps/route`

```json
{ "from": { "lat": 19.076, "lng": 72.8777 }, "to": { "lat": 19.2183, "lng": 72.9781 }, "mode": "TWO_WHEELER" }
```

```json
{ "distance_meters": 22735, "duration_seconds": 2172, "distance_km": 22.7, "eta_minutes": 37, "mode": "TWO_WHEELER",
  "polyline": "kxpsBkkb{L..." }
```

`mode` is `TWO_WHEELER` (default) or `DRIVE`. The time is without live traffic. `polyline` (new on
branch `feat/instant-live-tracking`, live once deployed) is
the road line in Google's encoded polyline format (overview quality): decode it in the app (for
Flutter, `flutter_polyline_points`) and draw it with the Maps SDK. It can be absent; then draw a
dashed straight line instead.

## Drive times on the radar

`GET /api/instant-work/recruiter/radar` now has two extra fields on the **closest 5 workers**
when maps are on:

```json
{ "distance_km": 2.1, "eta_minutes": 9, "road_distance_km": 2.8, "is_masked": true }
```

Show "9 min away" when `eta_minutes` is there, else "2.1 km away" from `distance_km` as today.
Times are worked out from the worker's real location before the pin is moved for privacy, and
rounded, so they don't give the exact spot away.

## Worker's ETA on the active job

`GET /api/instant-work/recruiter/active-job` and `GET /api/instant-work/candidate/active-job`
include `worker_eta` while the job is `ACCEPTED` (the worker is on the way) and the worker's
phone has sent a location in the last 5 minutes:

```json
{
  "status": "ACCEPTED",
  "worker_eta": { "eta_minutes": 11, "road_distance_km": 4.3, "mode": "TWO_WHEELER",
                  "polyline": "kxpsBkkb{L...", "updated_at": "2026-11-30T11:20:00Z" },
  "worker_location": { "lat": 19.1052, "lng": 72.8481, "updated_at": "2026-11-30T11:20:32Z" }
}
```

`polyline` and `worker_location` are new on branch `feat/instant-live-tracking` (live once
deployed). `worker_eta` (with the road line `polyline`) updates at most once a minute, from the worker's
location pings (`POST /api/instant-work/location`). `worker_location` is on the **hirer's**
active job only: the worker's last ping, exact, refreshed with every ping, so the hirer's map can
show the worker riding over. Both stop once the worker starts (`IN_PROGRESS`) and are absent when
the last ping is over 5 minutes old (`worker_location` also works with maps off). While travelling,
the worker's phone should ping when it has moved 25 m, at most every 8 s and at least every 30 s.
No `worker_eta` means show nothing (or the straight-line distance from `worker_location`).

## Errors and limits

| Status | Code | Meaning | What to do |
|---|---|---|---|
| 400 | `MAPS_INVALID` | Text too short or long, bad point or token | Fix the request |
| 404 | `MAPS_NOT_FOUND` | No such place or address | "We couldn't find that place" |
| 503 | `MAPS_DISABLED` | Maps are switched off | Fall back to the plain text box |
| 503 | `MAPS_UNAVAILABLE` | Google slow or down, or today's cap reached | Fall back; try again later |
| 429 | `TOO_MANY_REQUESTS` | Too many calls | Slow down (debounce typing) |

Per member: 60 searches a minute, 30 place/geocode/reverse calls a minute, 20 routes a minute,
1,500 maps calls a day. The radar: 20 refreshes a minute and 500 a day, so refresh it every
10 to 15 seconds while the hirer is on that screen, not faster.
