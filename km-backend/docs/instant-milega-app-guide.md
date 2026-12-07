# Instant Milega app guide (for the app developer)

What to build in the KaamMilega app for Instant Milega: the screens, how each one should look and
behave, which API to call, and how maps and Route Matrix fit in. The exact request and response
shapes are in two other docs; this guide tells you where to use them:

- `instant-gig-api.md`: rate card, booking, offers, codes, payment, rating
- `maps-api.md`: address search, map pins, routes and arrival times

Instant Milega lives **only in the app**. The website page (`/instant-milega`) explains it and sends
people to download the app.

---

## 1. The basics

**What it is:** house help in minutes, booked by the hour. A hirer books a service, the nearest
good worker accepts, comes over, and the time is billed from start code to finish code.

**Two sides in one app:**

| Side | Who | Words on screen |
|---|---|---|
| Hirer | a family that books help | "booking" |
| Worker | the person who does the work | "kaam" (काम) |

Never show the word "gig" anywhere. API codes like `GIG_UNAVAILABLE` stay; only the screen words
change.

**Where it starts:** Mumbai and Pune. Outside these cities show a "not in your area yet" screen with
a "notify me" button (section 6).

**Services and prices:** 15 services at launch, each with its own hourly rate (₹119 to ₹199). Load
them from `GET /api/instant-work/services`. Never hard-code names or prices: KaamMilega changes them
on the server.

| Code | Name | ₹ per hour |
|---|---|---|
| `dishwashing` | Dishwashing | 119 |
| `laundry_ironing` | Laundry and ironing | 129 |
| `plant_care` | Plant care | 129 |
| `house_cleaning` | House cleaning | 149 |
| `kitchen_cleaning` | Kitchen cleaning | 149 |
| `balcony_window` | Balcony and window cleaning | 149 |
| `fridge_cupboard` | Fridge and cupboard cleaning | 149 |
| `fan_light` | Fan and light cleaning | 149 |
| `car_wash` | Car washing | 149 |
| `packing_help` | Packing and unpacking | 149 |
| `kitchen_prep` | Kitchen prep | 169 |
| `bathroom_cleaning` | Bathroom cleaning | 169 |
| `party_help` | Party help | 169 |
| `cooking_help` | Cooking help | 189 |
| `deep_cleaning` | Deep cleaning | 199 |

**Billing:** at least 1 hour, then 15-minute steps, at most 12 hours. No KaamMilega fee at launch:
the worker gets the full amount. Workers need the ₹99 InstantPass to take kaam.

---

## 2. Maps and Route Matrix: what the app does and does not do

### Route Matrix runs on our server, not in the app

Route Matrix is Google's "arrival times for many workers at once" service. **Our backend calls it**
with the server key. The app must **not** call Google Route Matrix, Routes, Places or Geocoding
directly, and must never contain the server key. If the server key were in the app, anyone could
copy it and run up the Google bill.

So there is **nothing to add for Route Matrix in the app**. You get its results in normal API
answers:

| Where | Field | Show |
|---|---|---|
| `GET /api/instant-work/recruiter/radar` (hirer, workers nearby) | `eta_minutes`, `road_distance_km` on the closest 5 workers | "9 min away". If `eta_minutes` is missing, show `distance_km` ("2.1 km away") |
| `GET /api/instant-work/recruiter/active-job` (hirer, worker on the way) | `worker_eta.eta_minutes` | "Arriving in 11 min" |
| `GET /api/instant-work/candidate/active-job` (worker) | `worker_eta` | "11 min to the customer" |

`worker_eta` only exists while the worker's phone keeps sending its location. **The worker app
must send `POST /api/instant-work/location` every 30 to 60 seconds** while a booking is accepted
and the worker is travelling. Without those pings the hirer sees no arrival time.

If Google is down, the server falls back to straight-line distance on its own. The app needs no
special handling: just show what the API returns.

### What the app does need: the Maps SDK key

To **draw** the map (tiles, pins, the route line), the app uses the Google Maps SDK with its own
keys. These are separate from the server key:

| Key | Lock it to | APIs |
|---|---|---|
| Android key | Android apps: package name + SHA-1 of the signing key (debug and release) | Maps SDK for Android |
| iOS key | iOS apps: the bundle id | Maps SDK for iOS |
| Server key (backend only) | IP address of our server | Geocoding, Places (New), Routes |

Route Matrix is part of the **Routes API**, so it doesn't appear as its own option in the key
settings. As of 7 Dec 2026 all server-side calls work, including Route Matrix.

Checklist:
1. In Google Cloud, enable "Maps SDK for Android" and "Maps SDK for iOS".
2. Add the release SHA-1 (from Play Console, App signing) to the Android key, not only the debug one.
   A missing release SHA-1 is the most common reason the map shows grey tiles after publishing.
3. Draw the route line between the worker and the home with the SDK (a polyline from the two
   points). Our `POST /api/maps/route` gives the numbers (km, minutes), not the line.

### Address entry (hirer)

Follow `maps-api.md`:
1. Address field with search: new session token (UUID) per search, wait 300 ms and 3 letters, call
   `/api/maps/autocomplete`, show `main_text` bold and `secondary_text` below.
2. On pick: `/api/maps/place/{id}`, move the map pin there.
3. "Use my location" button: `/api/maps/reverse` with the phone's location.
4. A second box for flat number and landmark, sent as `address`.
5. If `GET /api/maps/config` says `enabled: false`, or any maps call answers 503, show a plain text
   box instead. Booking must still work.

---

## 3. Hirer screens

Order of the flow, with what each screen shows and calls.

### 3.1 Instant Milega home
- Top: delivery-style address bar ("Home, Andheri West") that opens the address picker.
- Big headline: "House help in minutes".
- Services grid from `GET /services`: photo or illustration, name, "₹149/hour". Two columns on a
  phone, most-booked first (the server's order).
- A strip "Book again" with the last 3 services (once repeat booking exists, section 7).
- Bottom: "How it works" in 4 short steps and the safety points (verified workers, start and finish
  codes, live map, help).

### 3.2 Service screen
- Photo, name, what's included (the `description`), price per hour, "1 hour minimum, then 15-minute
  steps".
- Hours picker (1 to 4, default 1): this is only an estimate; billing uses real time. Show the
  estimate: "About ₹149 for 1 hour".
- Button: "Choose address".

### 3.3 Address and confirm
- Map with a draggable pin, search box, "Use my location", flat/landmark box.
- Summary card: service, address, estimate, payment from KaamMilega wallet.
- Wallet check before posting: the main balance must cover one hour. If not, the API answers
  `400 INSTANT_WALLET_LOW`: show "Add ₹X to your wallet" with a top-up button, then come back.
- Button: "Book now" → `POST /api/instant-work/dispatch`.

### 3.4 Finding a worker
- Map with the home pin and a soft pulse around it, and the text "Finding a worker near you".
- Line under it: "Asking the nearest well-rated worker first".
- Cancel button → `PUT /jobs/{id}/cancel`.
- Poll `GET /recruiter/active-job` every 3 to 5 seconds until `status` is `ACCEPTED`. If it expires
  (8 minutes), show "No worker free right now" with "Try again".

### 3.5 Worker on the way
- Map: home pin, worker marker (scooter), route line.
- Worker card: photo or first letter, name, stars, "Verified" badge, call and chat buttons.
- Big line: "Arriving in 9 min" from `worker_eta`.
- **Start code** in 4 large digit boxes (from `codes.start_code`): "Give this code to the worker
  when they arrive".

### 3.6 Work in progress
- Running timer from `started_at` and the running bill (rate × time, rounded the billing way).
- **Finish code** in 4 large boxes (`codes.end_code`): "Give this code when the work is done".
- "Finish" button for the hirer if the worker can't enter the code → `PUT /jobs/{id}/finish`.
- Help button.

### 3.7 Paid, or payment due
- Paid (`status: CLOSED`): green tick, time worked, amount, "Paid from your wallet".
- Due (`status: COMPLETED`, no `paid_at`): "Top up and pay ₹X", then `PUT /jobs/{id}/close`.

### 3.8 Rate the worker
- 5 large stars and an optional comment → `PUT /jobs/{id}/rate`. Ask right after payment; allow
  "Skip".

### 3.9 My bookings
- List of past bookings: service, date, time worked, amount, rating. Tap for the bill.

---

## 4. Worker screens

### 4.1 Join Instant Milega
- Step list with progress: profile photo, Aadhaar, PAN, bank account, police certificate (upload),
  pick services (up to 5).
- Status after sending: "Our team checks your details, usually the same day".

### 4.2 InstantPass
- ₹99 pass card: what it covers (number of kaam, 90 days for other benefits, refund rule). Pay from
  wallet.

### 4.3 Home: go free
- One big toggle: "I'm free for kaam" → `POST /api/instant-work/availability` with the service code.
- While free: send location pings and poll `GET /candidate/status` every 3 to 5 seconds.
- Today's earnings and kaam done.

### 4.4 New kaam offer (the most important worker screen)
- Full screen, loud sound and vibration, shown from the push `instant_job_offer` **and** from
  `current_offer` in the status poll (pushes can be missed).
- Service, area, distance, "₹149/hour", and a ring counting down 60 seconds to `offer_expires_at`.
- Two big buttons: "Decline" (`PUT /jobs/{id}/decline`) and "Accept" (`POST /claim`). Accept is
  the larger, green button.
- After the countdown: close the screen and show "Offer passed to the next worker".

### 4.5 Go to the customer
- Map with the route, address and landmark, "Open in Google Maps" (navigation intent).
- Call and chat buttons.
- Keep sending location every 30 to 60 seconds.
- "I've arrived" → code entry.

### 4.6 Enter start code, work, enter finish code
- 4-digit code entry with a large number keypad → `PUT /jobs/{id}/start`. Show "Wrong code, ask the
  customer again" on `INSTANT_CODE_WRONG`.
- Working screen: timer and running amount.
- Finish: code entry again → `PUT /jobs/{id}/complete`.
- Paid screen: "₹186.25 added to your earnings" when the push `instant_job_paid` arrives.

### 4.7 Earnings and payouts
- Earnings balance, list of paid kaam, withdraw to bank (wallet rules: 25% stays in the wallet).
- Rating and the last comments from customers.

---

## 5. Design rules (match the website and design.md)

- **Colours:** navy `#071A4D` (text, headers), orange `#FF6B00` (Instant Milega accent, main
  buttons), green `#16A34A` (accepted, paid, verified), light surface `#F4F7FB`.
- **Type:** one clear scale; headline 28 to 32, section title 20, body 16, small 13. No all-caps,
  no extra-heavy weights.
- **Icons:** Phosphor icons only, placed straight next to text. No coloured squares or circles
  behind icons.
- **No** glass or blur effects, glows, blinking dots, emojis or sparkle icons.
- **Big and simple:** most of our users are ordinary and blue-collar people, often on cheap
  phones. Touch targets at least 48 dp, the main action at the bottom within thumb reach, one main
  button per screen, short words.
- **Languages:** English, Hindi, Marathi, Gujarati, Bengali. Every screen text must come from
  translations; test Hindi and Marathi first (Mumbai and Pune).
- **Bad network:** keep the last screen visible with "Reconnecting…", retry quietly, never lose a
  code the worker typed.
- **Permissions:** ask for location and notifications with a one-line reason first ("So the
  customer can see you arriving").
- **Motion:** only where it explains something (the offer countdown, a worker marker moving). No
  decorative animation.

---

## 6. Cities and "not in your area"

- At launch, bookings are for Mumbai (40 km from the centre: Thane, Navi Mumbai, Mira-Bhayandar)
  and Pune (25 km: Pimpri-Chinchwad, Hinjewadi). The server keeps the list; don't hard-code it.
- On the Instant Milega home, call `GET /api/instant-work/areas?lat=…&lng=…` with the phone's
  location, and again after the hirer picks an address (`instant-gig-api.md`, section 1a).
- When `served` is false, show: "Instant Milega isn't in your area yet" with a city box and
  "Notify me" → `POST /api/app-waitlist` with `{"mobile": "...", "interest": "hire", "city":
  "Nagpur"}` (`interest` is `work` for workers). The website's form saves the same way.
- The server also refuses a booking outside the areas with `400 INSTANT_AREA_NOT_SERVED`: show the
  same "not in your area" screen.

---

## 7. Features the client wants that the server doesn't have yet

Design these screens, but build them only once the API exists. Ask the backend team first.

| Feature | Client's answer | Server today |
|---|---|---|
| Cash payment | Allowed; 3 kaam per pass via cash, 10 via wallet | Wallet only |
| Schedule for later | Wanted | Book now only |
| Repeat booking | Wanted | Not yet ("Book again" can prefill the form meanwhile) |
| More than one worker | Wanted | One worker per booking |
| Cancellation fee | ₹10 to ₹20 | Free cancel |
| Police-checked badge | Upload + admin approval + badge | Not yet |

---

## 8. Testing checklist

1. Book as a hirer with a low wallet: the top-up message appears with the right amount.
2. Two test workers free nearby: the first gets the offer, declines; the second gets it within a
   second.
3. Let an offer run out: it moves to the next worker after 60 seconds.
4. Worker accepts: the hirer sees the worker card, the start code and "Arriving in N min" once the
   worker's pings arrive.
5. Wrong start code: the error shows, and the 11th try in 10 minutes is refused.
6. Finish with the code: the bill matches the billing rule; the worker sees the earnings.
7. Finish with a short wallet: "Top up and pay" appears, and paying closes it.
8. Rate, then check the worker's rating changes.
9. Turn mobile data off and on during each step: nothing is lost.
10. Repeat 1 to 8 in Hindi and Marathi.
