# Instant Milega: complete app guide (Flutter)

The one document the app developer needs to build Instant Milega inside the KaamMilega Flutter app:
product rules, architecture, every API, every screen for the hirer and the worker, the
Uber/Rapido-style map and live tracking, design system, SVG and animation rules, Flutter code
patterns, error handling, testing and release.

Written 7 Dec 2026. Section 7.4 (worker position, road line) and 8.1 (offer pushes) describe
backend changes on branch `feat/instant-live-tracking`; available once that branch is merged and deployed. Ask the backend team whether they are live before testing them. If something here and the server
disagree, the server wins: tell the backend team so this doc is fixed.

Two older docs go deeper on single topics and stay valid: `instant-gig-api.md` (booking API in
detail) and `maps-api.md` (address search and routes). You should not need them to build the
feature; everything required is repeated here.

---

## Contents

1. Product in one page
2. Architecture: what runs where
3. Flutter project setup
4. Design system (design.md for Flutter)
5. SVG, illustrations and icons
6. Motion and animation
7. Maps, live tracking and ETA (the Uber/Rapido part)
8. Realtime: push, WebSocket and polling
9. Background location (worker)
10. API reference
11. Booking state machine
11a. Complete flows (happy paths and edge cases)
11b. UX rules for every screen
11c. The design prototype: what to keep, what to change
12. Hirer screens
13. Worker screens
14. Shared screens: wallet, pass, chat, police check, help
15. Errors and what to show
16. Rate limits
17. Languages and words
18. Performance rules
19. Accessibility
20. Offline and bad network
21. Security
22. Backend gaps (ask before building)
23. Testing checklist
24. Release checklist

---

## 1. Product in one page

**What it is:** house help in minutes, paid by the hour. A hirer books a service, the nearest
well-rated free worker accepts, rides over, starts with a code from the hirer, and finishes with a
second code. The time between the two codes is billed from the hirer's wallet straight to the
worker's earnings.

**One app, two sides.** Instant Milega lives inside the existing KaamMilega app. Any signed-in user
can **book** (hirer side). A user who has bought the ₹99 InstantPass can **take kaam** (worker
side). The first visit asks which one ("Book help" or "Find kaam"), the app remembers it, and
Profile has a "Switch to worker mode" / "Switch to hiring mode" row (section 12 intro).

**Words on screen (strict):** never show the word "gig" anywhere in any language.

| Side | Word | Examples |
|---|---|---|
| Hirer | booking | "Your booking", "Booking started" |
| Worker | kaam (काम) | "New kaam for you", "10 kaam credits", "Kaam done" |

API names like `GIG_UNAVAILABLE` or `total_gigs` stay in code only.

**Cities at launch:** Mumbai (40 km from the centre, includes Thane, Navi Mumbai, Mira-Bhayandar) and
Pune (25 km, includes Pimpri-Chinchwad, Hinjewadi). The server keeps the list
(`GET /areas`); never hard-code it.

**Services:** 15 at launch, ₹119 to ₹199 per hour. Always load from `GET /services`; names and
prices change on the server without an app update.

| Code | Name | ₹/hour |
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

**Billing:** at least 1 hour, then 15-minute steps rounded up, at most 12 hours. No KaamMilega fee
at launch; the worker gets the full amount. Examples at ₹149/hour: 40 min = ₹149,
1 h 10 min = ₹186.25, 1 h 35 min = ₹260.75.

```dart
/// Same rule as the server. Use it only for the live "running bill" display;
/// the real amount always comes from the server (`amount`).
double estimateBill({required int minutes, required double hourlyRate}) {
  final clamped = minutes.clamp(60, 12 * 60);
  final steps = ((clamped - 60) / 15).ceil();
  final billed = 60 + steps * 15;
  return (billed / 60) * hourlyRate;
}
```

**Money rules:**
- Hirer pays from the KaamMilega wallet **main balance**. Before booking, the main balance must
  cover one hour of the chosen service. Bonus credit (cashback, coupons, referrals) can't pay a
  worker.
- Worker needs the **InstantPass**: ₹99, 10 kaam credits, valid 90 days. Pay from wallet or by
  Razorpay. Refund only if unused and within 24 hours (through support, no app button yet).
- Worker earnings land in the wallet and are withdrawn to bank with the normal wallet withdraw.

**How a booking moves:**

```
Hirer books ──► offered to 1 worker at a time (60 s each, up to 3 workers)
                   │ nobody accepts
                   ▼
              open to every free worker nearby ──► first to accept wins
                   │ nobody in 8 minutes → EXPIRED
                   ▼
ACCEPTED: worker rides over, hirer sees START code and live ETA
                   ▼
worker types START code ──► IN_PROGRESS, billing starts, hirer sees END code
                   ▼
worker types END code (or hirer taps Finish) ──► billed, paid from wallet ──► CLOSED
                   ▼                                    (wallet short → COMPLETED, "pay now")
hirer rates 1 to 5 stars
```

---

## 2. Architecture: what runs where

```
┌──────────────── Flutter app (one codebase, Android + iOS) ────────────────┐
│  UI (widgets) ── state (Riverpod) ── repositories ── ApiClient (dio)      │
│        │                    │              │                               │
│  google_maps_flutter   RealtimeHub    LocationService (worker, foreground) │
│  (Maps SDK key, app)   (FCM + WS + polling)                                │
└───────┬───────────────────────┬─────────────────────┬─────────────────────┘
        │ HTTPS JSON + JWT      │ WSS ?token=         │ FCM push
        ▼                       ▼                     │
┌──────────────────────── KaamMilega backend (Go) ─────┴────────────────────┐
│ /api/instant-work  /api/maps  /api/wallet  /api/chats  /api/push  ...     │
│ offer queue sweep every 5 s, billing, codes, ratings, ETA cache           │
└───────┬──────────────────────┬──────────────────────┬─────────────────────┘
        ▼                      ▼                      ▼
  Google (server key):    Razorpay              Firebase Cloud
  Geocoding, Places,      (orders, verify)      Messaging
  Routes + Route Matrix
```

Rules that follow from this:

1. **The app never calls Google Places, Geocoding, Routes or Route Matrix directly** and never
   holds the server key. Address search, reverse geocode, ETAs and road distances all come from our
   backend (`/api/maps/*` and fields inside job answers). The app's own Google key is only for
   **drawing the map** (Maps SDK for Android / iOS).
2. **The server is the source of truth** for status, price, codes, timers and money. The app
   shows what the server says and refreshes; it never decides a booking's state on its own.
3. **Realtime is belt and braces:** push for waking the phone, WebSocket for instant updates while
   the app is open, polling as the guaranteed fallback. Any one of them alone is not enough.

### Keys

| Key | Lives in | Locked to | APIs |
|---|---|---|---|
| Android Maps key | app (`AndroidManifest.xml` via gradle placeholder) | package name + SHA-1 of debug **and** release (Play App Signing) | Maps SDK for Android |
| iOS Maps key | app (`AppDelegate`) | bundle id | Maps SDK for iOS |
| Server key | backend only | server IP | Geocoding, Places (New), Routes |
| Razorpay key id | from API answers (`key_id`) | - | - |

Missing the **release** SHA-1 is the most common cause of a grey map after publishing.

---

## 3. Flutter project setup

### 3.1 Packages

Use current stable versions. These are the ones this guide assumes:

| Need | Package |
|---|---|
| State | `flutter_riverpod` (+ `riverpod_annotation`, `riverpod_generator`) |
| Routing | `go_router` |
| HTTP | `dio` |
| Models | `freezed`, `json_serializable` |
| Map | `google_maps_flutter` |
| Location | `geolocator`, `permission_handler` |
| Background location | `flutter_foreground_task` (Android foreground service) or `flutter_background_service` |
| Push | `firebase_core`, `firebase_messaging` |
| Local notifications, full-screen offer | `flutter_local_notifications` |
| WebSocket | `web_socket_channel` |
| SVG | `flutter_svg` (+ `vector_graphics_compiler` for precompiled SVGs) |
| Icons | `phosphor_flutter` |
| Images | `cached_network_image` |
| Payments | `razorpay_flutter` |
| Calls, Google Maps navigation | `url_launcher` |
| Haptics, sound | `HapticFeedback` (built in), `audioplayers` for the offer ringtone |
| Voice search | `speech_to_text` |
| SMS code autofill | `smart_auth` (Android SMS Retriever / User Consent) |
| Camera (selfie) | `camera` |
| Wakelock on offer and work screens | `wakelock_plus` |
| Local storage | `shared_preferences` (settings), `flutter_secure_storage` (JWT) |
| Connectivity | `connectivity_plus` |
| i18n | `flutter_localizations`, `intl`, ARB files (`gen-l10n`) |
| Route line decode | `flutter_polyline_points` |
| Tests | `mocktail`, `golden_toolkit` or `alchemist` |

Don't add Lottie unless a designer delivers real Lottie files; the animations in this guide are all
built with Flutter's own animation classes.

### 3.2 Folder structure

Feature-first, so Instant Milega can be built and tested on its own:

```
lib/
  core/
    api/            api_client.dart, api_error.dart, interceptors.dart
    realtime/       realtime_hub.dart, push_service.dart, ws_client.dart
    location/       location_service.dart, foreground_task.dart
    theme/          km_colors.dart, km_type.dart, km_theme.dart, km_spacing.dart, km_motion.dart
    widgets/        km_button.dart, km_card.dart, code_boxes.dart, km_sheet.dart ...
    l10n/           app_en.arb, app_hi.arb, app_mr.arb, app_gu.arb, app_bn.arb
  features/
    instant/
      data/         instant_api.dart, maps_api.dart, models/ (freezed)
      domain/       booking_state.dart, billing.dart
      hirer/        screens/, widgets/, controllers/
      worker/       screens/, widgets/, controllers/
      map/          km_map.dart, marker_factory.dart, marker_animator.dart, map_style.json
    wallet/ pass/ chat/ police_check/ ...
assets/
  svg/              illustrations, map markers (precompiled .vec)
  map/              map_style.json
  sounds/           offer_ring.mp3
```

### 3.3 State management (Riverpod)

- One `AsyncNotifier` per live object: `hirerActiveJobProvider`, `workerStatusProvider`,
  `workerActiveJobProvider`, `servicesProvider`, `areaCheckProvider(lat,lng)`.
- Realtime events (push, WS) don't change state directly; they call `ref.invalidate(...)` or
  `notifier.refresh()`, which re-fetches from the server. This keeps one source of truth.
- Polling lives inside the notifier with a `Timer.periodic` started in `build()` and cancelled in
  `ref.onDispose`. Use `ref.keepAlive()` only for the active job while a booking is running.
- Screens watch narrow slices with `select` so a new ETA doesn't rebuild the whole screen:

```dart
final eta = ref.watch(hirerActiveJobProvider.select((j) => j.valueOrNull?.workerEta?.etaMinutes));
```

### 3.4 Routing (go_router)

```
/instant/start                 first visit: choose "Book help" or "Find kaam"
/instant                       hirer shell with tabs: Home | Bookings | Profile
/instant/book/:service         booking sheet over Home (H2)
/instant/address               address picker (H3)
/instant/booking/:id           hirer live booking (one screen, changes with status)
/instant/booking/:id/rate      rating
/instant/work                  worker shell with tabs: Home | Earnings | Kaam | Profile
/instant/work/join             worker onboarding, 4 steps (W1)
/instant/work/offer/:id        full-screen offer
/instant/work/job/:id          worker live kaam (one screen, changes with status)
/instant/pass                  InstantPass
/instant/not-served            not in your area + notify me
```

Use a `redirect` that sends the user to the live screen when there is an active booking or kaam
(checked once on app start from `/recruiter/active-job` and `/candidate/active-job`). Push
`link`s are deep links into these routes.

### 3.5 API client (dio)

```dart
class ApiClient {
  ApiClient(this._storage) {
    dio = Dio(BaseOptions(
      baseUrl: Env.apiBase,               // https://api.kaammilega.com (per flavor)
      connectTimeout: const Duration(seconds: 10),
      receiveTimeout: const Duration(seconds: 20),
    ));
    dio.interceptors.add(InterceptorsWrapper(
      onRequest: (o, h) async {
        final t = await _storage.read(key: 'jwt');
        if (t != null) o.headers['Authorization'] = 'Bearer $t';
        o.headers['Accept-Language'] = currentLocaleCode(); // en, hi, mr, gu, bn
        h.next(o);
      },
      onError: (e, h) => h.next(e.copyWith(error: ApiError.from(e))),
    ));
  }
  late final Dio dio;
  final FlutterSecureStorage _storage;
}

/// Every error from our API is {"error": "...", "code": "..."}.
class ApiError implements Exception {
  ApiError(this.status, this.code, this.message, [this.extra = const {}]);
  final int? status; final String code; final String message; final Map<String, dynamic> extra;

  factory ApiError.from(DioException e) {
    final d = e.response?.data;
    if (d is Map && d['code'] is String) {
      return ApiError(e.response?.statusCode, d['code'], d['error'] ?? '', Map.of(d.cast()));
    }
    if (e.type == DioExceptionType.connectionError || e.type == DioExceptionType.connectionTimeout) {
      return ApiError(null, 'NETWORK', 'No internet');
    }
    return ApiError(e.response?.statusCode, 'UNKNOWN', 'Something went wrong');
  }
}
```

- On `401`: clear the token and go to login.
- Map `code` to translated text in the app (section 15). Use the server's `error` text only as a
  last fallback.
- Retry only safe reads (GET) automatically, with backoff 1 s, 2 s, 4 s. Never auto-retry
  `dispatch`, `claim`, `start`, `complete`, pass or wallet calls; for those, re-read the active job
  to learn whether the call actually went through.

### 3.6 Models

Generate with `freezed` + `json_serializable`. Coordinates from the server are GeoJSON
`[lng, lat]`; convert once in the model:

```dart
@freezed
class GeoPoint with _$GeoPoint {
  const factory GeoPoint({required List<double> coordinates}) = _GeoPoint;
  const GeoPoint._();
  LatLng get latLng => LatLng(coordinates[1], coordinates[0]); // [lng, lat] → LatLng(lat, lng)
  factory GeoPoint.fromJson(Map<String, dynamic> j) => _$GeoPointFromJson(j);
}
```

Parse large lists (history, feed) off the main isolate with `compute()` or `Isolate.run`.

### 3.7 Flavors

`dev` (local backend), `staging`, `prod`. Each has its own API base, Maps keys and Firebase
project files. Never point a debug build at production payments.

---

## 4. Design system (design.md for Flutter)

The look must match the KaamMilega website and `docs/design.md` in the main repo. Premium here
means calm, clear and confident: lots of white, one strong accent, crisp type, real photos, no
gimmicks.

### 4.1 Colours

```dart
abstract final class KmColors {
  static const navy        = Color(0xFF071A4D); // primary text, headers, primary buttons
  static const navyDark    = Color(0xFF0B1F52); // dark surfaces, chips on dark
  static const blue        = Color(0xFF0B5ED7); // links, info
  static const orange      = Color(0xFFFF6B00); // Instant Milega accent, main CTA
  static const orangeLight = Color(0xFFFF8A00); // pressed/hover of orange
  static const green       = Color(0xFF16A34A); // accepted, paid, verified, success
  static const red         = Color(0xFFDC2626); // errors, decline, cancel
  static const surface     = Color(0xFFF4F7FB); // page background
  static const card        = Color(0xFFFFFFFF); // cards, sheets
  static const border      = Color(0xFFD9E0EA); // hairlines, card borders
  static const text        = Color(0xFF111827); // body text
  static const textMuted   = Color(0xFF5B6472); // secondary text
}
```

Use 60-30-10: 60% white/surface, 30% navy text and structure, 10% orange for the one action that
matters on the screen. Green only means "good/done". Red only means "error/stop".

### 4.2 Type

- **Poppins** for everything on screen (bundle it in `assets/fonts`, don't use `google_fonts`
  runtime fetching). **Noto Sans Devanagari** for Hindi and Marathi, **Noto Sans Gujarati**,
  **Noto Sans Bengali** for those languages (set as `fontFamilyFallback`).
- Inter is allowed for numbers in tables (bills, earnings) with tabular figures:
  `FontFeature.tabularFigures()`; timers and money that change live must use tabular figures so
  they don't jump.
- No all-caps text. No weight above 700 in the app. Sentence case everywhere.

| Token | Size / line height | Weight | Use |
|---|---|---|---|
| `display` | 32 / 38 | 700 | ETA ("9 min"), big money, code digits |
| `h1` | 24 / 30 | 700 | screen titles |
| `h2` | 20 / 26 | 600 | section titles, sheet titles |
| `h3` | 17 / 22 | 600 | card titles, worker name |
| `body` | 15 / 22 | 400 | body |
| `bodyStrong` | 15 / 22 | 600 | key values |
| `small` | 13 / 18 | 500 | meta, helper text |
| `micro` | 11 / 14 | 600 | tags (sentence case) |

Respect the phone's text size up to 1.3x (`MediaQuery.textScalerOf`), and test layouts at 1.3x.

### 4.3 Spacing, radius, elevation

- 4/8 grid. Tokens: 4, 8, 12, 16, 20, 24, 32, 40. Screen side padding 16 (20 on phones ≥ 400 dp
  wide).
- Radius: 12 buttons and inputs, 16 cards, 24 bottom sheets (top corners), full for avatars and
  pills.
- Elevation: first a 1 px `border` hairline; shadows only for floating things (bottom sheet over
  the map, floating map buttons): `BoxShadow(color: navy.withOpacity(.08), blurRadius: 24,
  offset: Offset(0, 8))`. No coloured glows.

### 4.4 Components

- **Primary button:** navy fill, white text, 52 dp tall, radius 12, full width at the bottom of the
  screen. **Accent button** (orange) only for the single most important action on Instant screens
  ("Book now", "Accept"). Pressed: scale 0.98 + darker shade, 100 ms. Loading: label replaced by a
  small white spinner, button keeps its size.
- **Outline button:** 1.5 px navy border, navy text.
- **Destructive:** red text button, never a big red filled button except "Decline" on the offer.
- **Card:** white, 1 px border, radius 16, padding 16.
- **Bottom sheet over map:** white, radius 24 top, drag handle 36×4 grey, snap points (collapsed
  / half / full) with `DraggableScrollableSheet`.
- **Inputs:** visible label above, 52 dp, radius 12, border grey, focused border navy 1.5 px, error
  text red under the field. Placeholders only for format hints.
- **Code boxes:** 4 boxes, 64×72 dp each, 12 dp apart, `display` digits, navy text on white with a
  border; current box navy 2 px. Used both to show codes (hirer) and enter them (worker).
- **Status pill:** small rounded pill with text + Phosphor icon in the same colour, no fill
  behind the icon.

### 4.5 Bans (from design.md, strict)

- No glassmorphism, no blur, no translucent cards over the map.
- No glows, neon, gradients as decoration, rainbow buttons.
- No emojis, no sparkle icons, no blinking or pulsing dots used as "live" decoration.
- No all-caps labels. No extra-heavy fonts.
- No coloured squares or circles behind icons (icons sit straight next to text).
- No cartoon "AI-looking" illustrations (section 5).

### 4.6 Theme in code

Build one `ThemeData` from the tokens (`colorScheme` seeded from navy with `primary: navy`,
`secondary: orange`, `surface: card`, `background/surface container: surface`), set
`textTheme` from the type tokens, `filledButtonTheme`, `outlinedButtonTheme`,
`inputDecorationTheme`, `bottomSheetTheme`, `cardTheme`. Screens never hard-code colours or sizes;
they read `KmColors`, `KmType`, `KmSpace`. Dark mode is not needed at launch; keep everything
through the theme so it can be added later.

---

## 5. SVG, illustrations and icons

### 5.1 Icons: Phosphor only

`phosphor_flutter`. Weights: regular for most, bold for small sizes on busy screens, fill for
selected states (selected tab, filled star), duotone only for large feature icons. Sizes: 16-18
inline with text, 20-22 navigation, 24-28 feature rows, 32-36 empty states. Never put an icon
inside a coloured square or circle.

Suggested icons: `house`, `broom`, `drop` (dishwashing), `t-shirt` (laundry), `plant`,
`oven`/`cooking-pot`, `bathtub`, `fan`, `car`, `package`, `users-three` (party help; not
`confetti`, which reads as sparkles); `map-pin`, `navigation-arrow`, `phone`, `chat-circle`,
`shield-check` (verified), `seal-check` (police checked), `clock`, `wallet`, `star`, `x`,
`check-circle`, `lifebuoy` (help), `crosshair` (my location).

### 5.2 Illustrations

- Prefer **real photos** for services (bright, real Indian homes, real people at work). Load from
  our CDN with `cached_network_image`, show a plain surface-colour placeholder while loading, fade
  in 200 ms. Source: same set as the website (Unsplash, licence allows app use).
- Where an illustration is needed (empty states, not-served city, pass card), use flat **line
  illustrations**: 1.5-2 px navy strokes, at most one orange accent shape, no gradients, no
  3D, no characters with huge heads, no stars or sparkles. Ask the designer for these; don't use
  AI-generated art.
- One illustration per screen at most.

### 5.3 SVG rules

1. Export from Figma with "outline text" off and IDs off; run through SVGO.
2. Use `currentColor` or a fixed palette from section 4.1 only.
3. **Precompile** SVGs to `.vec` with `vector_graphics_compiler` (much faster than parsing SVG at
   runtime):

```yaml
# pubspec.yaml
flutter:
  assets:
    - path: assets/svg/empty_bookings.svg
      transformers:
        - package: vector_graphics_compiler
```

```dart
SvgPicture.asset('assets/svg/empty_bookings.svg', width: 160, semanticsLabel: 'No bookings yet');
```

4. Keep each SVG under 10 KB, no embedded bitmaps, no filters/blur, no masks if avoidable.
5. Animated SVG is not supported by `flutter_svg`; animate with Flutter (section 6) by
   splitting the art into layers.

### 5.4 Map markers from SVG

Google Maps needs bitmaps. Draw the SVG once at the device pixel ratio and cache it:

```dart
class MarkerFactory {
  final _cache = <String, BitmapDescriptor>{};

  Future<BitmapDescriptor> fromSvg(String asset, {double size = 44, double dpr = 3}) async {
    final key = '$asset@$size@$dpr';
    if (_cache[key] case final d?) return d;
    final loader = SvgAssetLoader(asset);
    final info = await vg.loadPicture(loader, null);
    final px = (size * dpr).round();
    final recorder = ui.PictureRecorder();
    final canvas = Canvas(recorder);
    final scale = px / info.size.longestSide;
    canvas.scale(scale);
    canvas.drawPicture(info.picture);
    final img = await recorder.endRecording().toImage(px, px);
    final bytes = await img.toByteData(format: ui.ImageByteFormat.png);
    final d = BitmapDescriptor.bytes(bytes!.buffer.asUint8List(),
        imagePixelRatio: dpr, width: size, height: size);
    return _cache[key] = d;
  }
}
```

Markers needed (designer delivers SVGs, top-down, flat, navy + orange):

| Marker | Look |
|---|---|
| `home_pin` | navy pin with a white house glyph |
| `worker_scooter` | top-down scooter, orange body, pointing **up** (north) so rotation works |
| `worker_dot` | small orange dot with white ring (radar, many workers) |
| `area_label` | none; city names come from the map style |

Pre-warm all markers at app start (`MarkerFactory.fromSvg` in `main` after first frame).

---

## 6. Motion and animation

Motion explains what changed; it is never decoration.

### 6.1 Tokens

```dart
abstract final class KmMotion {
  static const fast = Duration(milliseconds: 120);   // press, toggle
  static const base = Duration(milliseconds: 220);   // most transitions
  static const slow = Duration(milliseconds: 360);   // sheets, screen-level change
  static const enter = Curves.easeOutCubic;
  static const exit = Curves.easeInCubic;
  static const move = Curves.easeInOutCubic;
}
```

Animate only `opacity`, `transform` (translate/scale/rotate) and size of things that the user
caused to open or close. Never animate layout of lists the user is reading.

### 6.2 Reduced motion

```dart
final reduce = MediaQuery.of(context).disableAnimations;
final d = reduce ? Duration.zero : KmMotion.base;
```

With reduced motion: no marker gliding (jump to position), no radar sweep, countdown ring still
counts but without easing, transitions become fades.

### 6.3 The animations this feature needs

| Where | Animation | How |
|---|---|---|
| Booking confirm → finding | the bottom sheet morphs from summary to "Finding a worker" | `AnimatedSwitcher` with fade + 16 dp slide inside the same sheet |
| Finding a worker | a slow radar sweep from the home pin (a thin orange arc rotating once every 2.4 s) and worker dots appearing | `Circle` overlays on the map are static; draw the sweep with a `CustomPainter` in a `Stack` above the map, centred on the home pin's screen point (`controller.getScreenCoordinate`) |
| Worker accepted | sheet changes to worker card; worker avatar scales from 0.9 to 1 with fade, 220 ms; one light haptic | `TweenAnimationBuilder` |
| Worker moving | scooter glides between location updates and rotates to its heading | section 7.4 |
| ETA changes | number rolls (old slides up, new slides in) | `AnimatedSwitcher` with `SlideTransition` |
| Offer (worker) | full-screen slides up 360 ms; countdown ring shrinks to zero over the real remaining time | `CustomPainter` arc driven by an `AnimationController` whose duration is `offer_expires_at - now` |
| Accept pressed | button fills green, check icon draws in, screen moves to the map | `AnimatedContainer` + path draw |
| Code typed right | boxes turn green one after another (40 ms stagger), then success | staggered `AnimatedContainer` |
| Code wrong | boxes shake horizontally 3 times, 300 ms, red border, `HapticFeedback.heavyImpact()` | `TweenSequence` on translate X |
| Work timer | digits tick each second; no animation besides the change | tabular figures |
| Paid | green check circle draws in (stroke animation 400 ms), amount counts up 600 ms | `CustomPainter` + `IntTween` |
| Service tapped | the booking sheet slides up over Home (360 ms, ease-out), the tapped card stays visible behind a 40% navy scrim | `showModalBottomSheet` / `DraggableScrollableSheet` |

Never: bouncing buttons, shimmer on real content, confetti, pulsing "live" dots, parallax.

Loading: under 300 ms show nothing; up to 1 s a small inline spinner; longer, skeletons in the
shape of the real content (service cards, history rows) with a flat grey, no shimmer sweep.

---

## 7. Maps, live tracking and ETA (the Uber/Rapido part)

### 7.1 Map setup

```dart
GoogleMap(
  initialCameraPosition: CameraPosition(target: start, zoom: 15),
  style: mapStyleJson,                // assets/map/map_style.json, loaded once
  myLocationEnabled: false,           // we draw our own markers
  myLocationButtonEnabled: false,     // our own floating button
  zoomControlsEnabled: false,
  mapToolbarEnabled: false,
  compassEnabled: false,
  buildingsEnabled: false,
  trafficEnabled: false,
  liteModeEnabled: false,             // true only for small static previews (history rows)
  padding: EdgeInsets.only(bottom: sheetHeight), // keeps pins above the bottom sheet
  markers: markers, polylines: polylines, circles: circles,
  onMapCreated: (c) => _controller.complete(c),
)
```

- On Android, use the latest renderer: call
  `AndroidGoogleMapsFlutter.useAndroidViewSurface = true` only if you see flicker; prefer the
  default Hybrid Composition settings of the current plugin version.
- Wrap the map in a `RepaintBoundary` and keep it out of rebuilds: the map widget should only get
  new `markers`/`polylines` sets, never be recreated.
- **Map style:** a quiet light style so our pins stand out: hide POI business labels and transit
  icons, light grey roads, white major roads with a thin border, soft blue water `#DCE8F5`,
  land `#F4F7FB`, labels `#5B6472`. Create it in Google Cloud's map styling tool (or JSON) and
  bundle the JSON. If you use cloud-based map IDs instead, set the same look there.

### 7.2 Address picking (hirer)

The "pin under a fixed centre" pattern used by Uber and Rapido:

1. Map full screen, a **fixed home pin in the centre of the map area** (a widget above the map,
   not a map marker). When the map is being dragged, the pin lifts 8 dp and a small shadow dot
   stays on the ground (150 ms).
2. `onCameraIdle` → read the camera target → debounce 400 ms → `GET /api/maps/reverse?lat&lng&lang`
   → show the address in the sheet ("Near Lokhandwala Market, Andheri West").
3. Search field in the sheet: on tap, open a full-screen search. New session token (UUID v4) per
   search; wait for 3 letters and 300 ms; `GET /api/maps/autocomplete?q&session&lat&lng&lang`;
   list `main_text` (bold) and `secondary_text` (muted). On pick, `GET /api/maps/place/{id}?session=`
   with the same token, close search, animate the camera there (`animateCamera` 500 ms).
4. "Use my location" floating button (`crosshair` icon): get the phone position, animate camera,
   reverse geocode.
5. A second field for flat / house no. and landmark (required, short). Send the full text as
   `address` in dispatch, plus `place_id` and `session_token` if the address came from search.
6. Call `GET /api/instant-work/areas?lat&lng` whenever the pin settles. If `served` is false, the
   sheet's button changes to "Not in your area yet" (disabled) with a link to "Notify me".
7. If `GET /api/maps/config` says `enabled: false`, or any maps call returns `503`, show a plain
   address text field instead of search and keep the pin with the phone's GPS position. Booking
   must still work.

### 7.3 Finding a worker (hirer)

- Camera centred on the home at zoom 15.
- Show nearby free workers as small `worker_dot` markers from `GET /recruiter/radar` (call once
  on entering, then every 30 s, not faster: limit 20/min, 500/day). Positions are already jittered
  100-180 m by the server for privacy; don't animate them as if they were live.
- The radar sweep overlay (section 6.3) and "Finding a worker near you" + "Asking the nearest
  well-rated worker first". Under it, the count: "Offered to 2 workers" from `offers_made`.
- When `offer_mode` becomes `open`: "Sent to all free workers nearby".
- Cancel button (`PUT /jobs/{id}/cancel`) with a confirm sheet.
- After `expires_at` (status `EXPIRED`): "No worker free right now" with "Try again" (re-dispatch
  with the same details) and "Change time" disabled until scheduling exists.

### 7.4 Worker on the way (hirer): live tracking

Target experience (like Rapido): the scooter moves smoothly along the road towards the home, turns
with the road, the road line shortens behind it, the ETA counts down, and the camera keeps both
points in view.

**Data** (new fields on branch `feat/instant-live-tracking`; available once that branch is merged and deployed). The worker's phone sends
`POST /api/instant-work/location` (section 9.1). The hirer's `GET /recruiter/active-job`, while
`status` is `ACCEPTED`, then carries:

```json
"worker_location": { "lat": 19.1052, "lng": 72.8481, "updated_at": "2026-12-08T10:14:32Z" },
"worker_eta": { "eta_minutes": 9, "road_distance_km": 2.4, "mode": "TWO_WHEELER",
                "polyline": "kxpsBkkb{L...", "updated_at": "2026-12-08T10:14:05Z" }
```

| Field | Comes from | Fresh how often | Missing when |
|---|---|---|---|
| `worker_location` | the worker's last location ping (exact, not jittered) | every ping (send every ~10 s while travelling) | worker's last ping is over 5 min old, or status isn't `ACCEPTED` |
| `worker_eta.eta_minutes`, `road_distance_km` | Google Routes, two-wheeler, from that ping to the home | at most once a minute per booking | maps off, Google failing, ping too old |
| `worker_eta.polyline` | same Google route, encoded polyline (overview quality) | with the ETA, once a minute | same as ETA |

`worker_location` is only on the **hirer's** active job (the worker's phone already knows where it
is). It stops the moment the worker types the start code (`IN_PROGRESS`), so the hirer never
tracks a worker who is already inside their home. Poll every **5 s** while `ACCEPTED` (section
8.3).

**There is no heading field.** Work out the scooter's direction on the phone from the last two
positions (`bearingBetween(prev, next)`); if it moved less than 8 m, keep the old direction so the
scooter doesn't spin while stopped at a signal.

**Smooth movement between updates.** Positions arrive every 5-10 s; jumping looks cheap. Glide
from the shown position to the new one over the **time since the previous update** (clamped 1-8 s),
so the scooter is always moving and arrives just as the next update lands:

```dart
class MarkerAnimator {
  MarkerAnimator(TickerProvider vsync, this.onFrame) : _c = AnimationController(vsync: vsync);
  final AnimationController _c;
  final void Function(LatLng pos, double bearing) onFrame;
  LatLng? _shown; double _bearing = 0; DateTime? _lastUpdate;

  void moveTo(LatLng to, {required bool reduceMotion}) {
    final from = _shown ?? to;
    final now = DateTime.now();
    final gap = _lastUpdate == null ? Duration.zero : now.difference(_lastUpdate!);
    _lastUpdate = now;
    final moved = distanceMeters(from, to);
    final target = moved < 8 ? _bearing : bearingBetween(from, to);
    final startBearing = _bearing;
    final turn = ((target - startBearing + 540) % 360) - 180; // shortest way round
    if (reduceMotion || moved > 2000 || gap == Duration.zero) { // first fix or big jump: no glide
      _shown = to; _bearing = target; onFrame(to, target); return;
    }
    final ms = gap.inMilliseconds.clamp(1000, 8000);
    _c..stop()..duration = Duration(milliseconds: ms)..reset();
    final anim = CurvedAnimation(parent: _c, curve: Curves.linear); // steady like a real ride
    void tick() {
      final t = anim.value;
      _shown = LatLng(from.latitude + (to.latitude - from.latitude) * t,
                      from.longitude + (to.longitude - from.longitude) * t);
      _bearing = startBearing + turn * Curves.easeOut.transform(t.clamp(0, .3) / .3); // turn early
      onFrame(_shown!, _bearing);
    }
    anim.addListener(tick);
    _c.forward().whenComplete(() => anim.removeListener(tick));
  }
  void dispose() => _c.dispose();
}
```

- Marker: `Marker(markerId: const MarkerId('worker'), position: p, rotation: bearing,
  anchor: const Offset(.5, .5), flat: true, icon: scooterIcon, zIndex: 2)`. `flat: true` keeps
  the scooter pointing the right way when the map rotates.
- `bearingBetween` is the standard great-circle initial bearing; `distanceMeters` is
  haversine. Both are in `map/geo.dart`, unit-tested.
- Update only the worker marker per frame; keep the home pin in a separate cached set.
- If `worker_location.updated_at` is older than 90 s, stop gliding, show the scooter at 50%
  opacity and the line "Waiting for the worker's location" under the ETA. When it is missing
  altogether (old ping), hide the scooter and keep the ETA text from the last answer muted.

**Route line.** Decode `worker_eta.polyline` with `flutter_polyline_points` (or a 20-line
decoder; the format is Google's standard encoded polyline). Draw it like Rapido:

```dart
Polyline(polylineId: const PolylineId('route-casing'), points: pts, width: 8,
         color: Colors.white, zIndex: 0, jointType: JointType.round,
         startCap: Cap.roundCap, endCap: Cap.roundCap),
Polyline(polylineId: const PolylineId('route'), points: pts, width: 5,
         color: KmColors.navy, zIndex: 1, jointType: JointType.round,
         startCap: Cap.roundCap, endCap: Cap.roundCap),
```

- The line starts where the worker was when the ETA was worked out (up to a minute ago). On every
  new position, **trim** it: find the closest point of the line to the scooter (search only a
  window ahead of the last match, so loops in the road don't confuse it) and draw from there.
- **Snap** the scooter to the line when it is within 30 m of it (project onto the nearest
  segment). GPS drift then never shows the scooter riding through buildings. Further than 30 m
  means the worker took another road: show the raw position and wait for the next ETA (within a
  minute) to bring a new line.
- When a new polyline arrives, swap it in without animation (the trim makes the swap invisible).
- No polyline (maps off, Google failing): draw a **dashed straight line** from scooter to home,
  navy 3 px, `patterns: [PatternItem.dash(10), PatternItem.gap(8)]`. It says "on the way" without
  pretending to be the road.

**Camera.** Fit scooter + home with padding for the sheet; re-fit only when either point leaves
the inner 80% of the visible area, not on every update (constant camera motion is tiring):

```dart
final bounds = boundsOf([home, worker]);
await c.animateCamera(CameraUpdate.newLatLngBounds(bounds, 72));
```

When the worker is under 300 m away, zoom to 17 centred between them. If the user drags or pinches
the map, stop auto-follow and show a "Re-centre" button (`crosshair` icon); tapping it resumes.

**ETA display.** Big `display` text "9 min" + small "2.4 km away". When `eta_minutes` ≤ 1:
"Arriving now". The ETA only changes once a minute on the server; between answers, don't count it
down on the phone (it would jump back up). When `worker_eta` is missing (no ping yet, or maps
off): "Worker is on the way", and if `worker_location` exists, the straight distance from it
("1.8 km away").

### 7.4a Worker's own map (worker side)

The worker's map uses the phone's own GPS stream (`Geolocator.getPositionStream`), not the
server, so their dot moves every second. Use the same scooter marker, `MarkerAnimator` with 1 s
steps, and the route line from `worker_eta.polyline` on `GET /candidate/active-job` (refreshed by
the server once a minute, trimmed on the phone exactly as above).

### 7.5 Worker navigation

Don't build turn-by-turn navigation. Show the route preview on our map and a big
"Navigate" button that opens Google Maps with two-wheeler mode:

```dart
final uri = Uri.parse('google.navigation:q=${lat},${lng}&mode=l'); // l = two-wheeler
if (!await launchUrl(uri)) {
  await launchUrl(Uri.parse(
      'https://www.google.com/maps/dir/?api=1&destination=$lat,$lng&travelmode=two-wheeler'),
      mode: LaunchMode.externalApplication);
}
```

The foreground location service keeps sending pings while Google Maps is in front (section 9).
On iOS use the `comgooglemaps://` scheme if installed, else Apple Maps
(`https://maps.apple.com/?daddr=lat,lng`).

### 7.6 Map performance

- One `GoogleMap` per screen; never inside a scrolling list. History rows use a static image or
  `liteModeEnabled` maps, not live maps.
- Keep `markers` as a `Set` built from cached `BitmapDescriptor`s; rebuilding descriptors each
  frame is the main cause of jank.
- Dispose the `GoogleMapController` with the screen.
- Pause polling and animations when the app is in the background (`AppLifecycleListener`).

---

## 8. Realtime: push, WebSocket and polling

Use all three. Wrap them in one `RealtimeHub` that exposes a single stream of "something changed"
events to the providers.

### 8.1 Push (FCM)

Register after login and on token refresh:

```
POST /api/push/tokens   {"token": "<fcm token>", "platform": "android" | "ios"}
DELETE /api/push/tokens {"token": "<fcm token>"}        (on logout)
```

Each push has a notification part (title, body) and data. Data on every push:
`notification_id`, `type`, `category`, `link` (for Instant this is `/instant-milega`).
**Instant pushes also carry `job_id`**, and an offer also carries `offer_expires_at` (RFC 3339)
(branch `feat/instant-live-tracking`; available once that branch is merged and deployed). The WebSocket and `GET /api/notifications` carry the same values in
`metadata`.

Still refresh from the API after any push before showing money, codes or status: the push says
"something happened to booking X", the API says what the booking looks like now.

Instant types:

| `type` | Who | How it arrives | What the app does |
|---|---|---|---|
| `instant_job_offer` | worker | high priority, expires at the offer deadline; iOS alert marked time-sensitive. Android: a normal alert on `instant_updates` until the server switch `ENABLE_INSTANT_OFFER_RING` is on, then **data only** (no tray alert from the system) | app raises the full-screen offer itself from `job_id` + `offer_expires_at` (+ `title`, `body` in data); then confirms with `/candidate/status` |
| `instant_job_nearby` | worker | normal alert, high priority, channel `instant_updates` | refresh the feed |
| `instant_job_claimed` | hirer | same | open/refresh the live booking → worker card |
| `instant_job_started` | hirer | same | refresh → work in progress |
| `instant_job_payment_due` | hirer | same | refresh → "Top up and pay ₹X" |
| `instant_job_paid` | worker | same | refresh → paid screen, earnings |

Android channels (create at app start with `flutter_local_notifications`; the ids must match
exactly, the server sends `instant_updates`):

| Channel id | Name shown in settings | Importance | Sound |
|---|---|---|---|
| `instant_offers` | New kaam offers | max, full-screen intent, category `call` | `offer_ring.mp3`, loud, vibrates in a pattern |
| `instant_updates` | Booking updates | high | default |
| `general` | Other notifications | default | default |

Until the app creates `instant_updates`, Android puts those alerts on the app's default channel,
so nothing is lost.

**The server switch `ENABLE_INSTANT_OFFER_RING`.** An app without the background handler below
shows nothing for a data-only push, so the server sends offers data-only only when this switch is
`true`. It is off by default: offers then arrive as normal alerts with `job_id` and
`offer_expires_at` in the data. Build the handler below from the start, release the app, then ask
the backend team to turn the switch on (a setting and a restart, no code change). Handle both
shapes: a notification-message offer opens the offer screen when tapped.

**Offer while the phone is locked or the app is closed (Android, switch on).** Because the offer
is data-only, Android shows nothing by itself: the app must. In
`FirebaseMessaging.onBackgroundMessage` (a top-level function, `@pragma('vm:entry-point')`):

```dart
@pragma('vm:entry-point')
Future<void> onBackgroundPush(RemoteMessage m) async {
  if (m.data['type'] != 'instant_job_offer') return;
  final deadline = DateTime.tryParse(m.data['offer_expires_at'] ?? '');
  if (deadline != null && deadline.isBefore(DateTime.now().toUtc())) return; // already over
  await localNotifications.show(
    offerNotificationId, m.data['title'] ?? 'New kaam for you', m.data['body'],
    NotificationDetails(android: AndroidNotificationDetails(
      'instant_offers', 'New kaam offers',
      importance: Importance.max, priority: Priority.max,
      category: AndroidNotificationCategory.call,
      fullScreenIntent: true, ongoing: true, autoCancel: false,
      timeoutAfter: deadline?.difference(DateTime.now().toUtc()).inMilliseconds,
      sound: const RawResourceAndroidNotificationSound('offer_ring'),
      audioAttributesUsage: AudioAttributesUsage.alarm, // rings through silent mode, like ride apps
      actions: const [AndroidNotificationAction('decline', 'Decline'),
                      AndroidNotificationAction('accept', 'Accept', showsUserInterface: true)],
    )),
    payload: '/instant/work/offer/${m.data['job_id']}',
  );
}
```

- Full-screen intent needs `USE_FULL_SCREEN_INTENT` in the manifest and, on Android 14+, the
  user's permission (`canUseFullScreenIntent` → open the settings page once, with the reason
  "So a new kaam can ring like a call, even when your phone is locked").
- In the foreground (`FirebaseMessaging.onMessage`), don't show a notification: go straight to
  the offer screen.
- The same handler must ignore a push whose deadline has passed (FCM may deliver late).
- **iOS:** the system shows the alert (time-sensitive, breaks through Focus). Enable the
  "Time Sensitive Notifications" capability; without it iOS shows it as a normal alert. Tapping
  opens the offer screen from `job_id`.
- The foreground service still checks `/candidate/status` every 15 s while the worker is free, so
  an offer is never missed even if the push never arrives.

Pushes can be late or lost. **Never rely on them alone.**

### 8.2 WebSocket

```
wss://<api>/api/ws/notifications?token=<jwt>
wss://<api>/api/ws/chats?token=<jwt>
```

The notifications socket sends the same notifications as push while the app is open. On each
Instant `type`, refresh the matching provider. Reconnect with backoff (1, 2, 4, 8, max 30 s) and
on `AppLifecycleState.resumed`. Close it when the app goes to background.

### 8.3 Polling (the guarantee)

| Screen | Call | Every |
|---|---|---|
| Hirer finding a worker | `GET /recruiter/active-job` | 3 s |
| Hirer, worker on the way (`ACCEPTED`) | `GET /recruiter/active-job` | 5 s (moving scooter; ETA and line change once a minute) |
| Hirer, work in progress | `GET /recruiter/active-job` | 15 s |
| Hirer radar dots | `GET /recruiter/radar` | 30 s |
| Worker free, no kaam | `GET /candidate/status` (has `current_offer`) | 4 s |
| Worker on a kaam | `GET /candidate/active-job` | 10 s |

Stop polling when the screen is not visible or the app is in background (the worker's foreground
service keeps only location pings and a 15 s status check for offers).

---

## 9. Background location (worker)

### 9.1 When to send location

| Worker state | Send `POST /api/instant-work/location {lat, lng}` |
|---|---|
| Free now, no kaam | every 60 s, or when moved more than 100 m (whichever first) |
| Kaam accepted, travelling | when moved 25 m or more, at most every 8 s, and at least every 30 s even when standing (the hirer's scooter and road line depend on it) |
| Working (`IN_PROGRESS`) | every 5 minutes (only for safety) |
| Not free | never |

The server needs these pings for: matching (nearest worker), the hirer's ETA, and the radar.
Without pings the worker drops down the list and the hirer sees no ETA.

### 9.2 Android

- Run an **Android foreground service** (`flutter_foreground_task`) while the worker is free or on
  a kaam, with a permanent notification: "You're free for kaam" / "On the way to Andheri".
  `foregroundServiceType="location"` in the manifest; Android 14 needs
  `FOREGROUND_SERVICE_LOCATION` permission.
- Permissions: `ACCESS_FINE_LOCATION` while in use is enough **when a foreground service runs**.
  Ask for "Allow all the time" only if testing proves pings stop on some phones; Play Store
  requires a strong justification video for background location, so try to avoid it.
- Battery: use `LocationSettings(accuracy: LocationAccuracy.high, distanceFilter: 50)` when
  travelling, `medium` + 100 m when free. Ask users on Xiaomi/Oppo/Vivo/Realme to remove battery
  limits for the app (one-time sheet with steps and a button to open settings).

### 9.3 iOS

- Enable Background Modes → Location updates; `NSLocationWhenInUseUsageDescription` and
  `NSLocationAlwaysAndWhenInUseUsageDescription` strings in all languages.
- Use `allowBackgroundLocationUpdates: true`, `showBackgroundLocationIndicator: true`,
  `pauseLocationUpdatesAutomatically: false` while on a kaam.

### 9.4 Permission flow

Before the system prompt, show our own one-screen explanation with an illustration and one line:
"So customers nearby can find you and see you arriving." Buttons: "Allow location" and "Not now".
If denied permanently, show "Location is off" with "Open settings". The worker can't go free
without location.

---

## 10. API reference

Base: `https://<api host>`. All routes need `Authorization: Bearer <jwt>` unless noted. Errors are
`{"error": "<message>", "code": "<CODE>"}`. Times are RFC 3339 UTC; show them in local time.
Money is rupees as numbers (except Razorpay `amount` in paise).

### 10.1 Login (existing)

| Call | Body | Answer |
|---|---|---|
| `POST /api/auth/otp/send` | `{"mobile": "9876543210", "role": "user"}` (`user` for everyone in the app; `recruiter` only for company accounts) | OTP sent |
| `POST /api/auth/otp/verify` | `{"mobile", "code", "role"}` | `{token, is_registered, user}` |
| `GET /api/user/profile` | - | the user |

Store the token in `flutter_secure_storage`. The Instant feature needs no special role; both sides
work for any logged-in user.

### 10.2 Common

**`GET /api/instant-work/services`**
```json
{ "services": [ { "code": "house_cleaning", "name": "House cleaning",
  "description": "Sweeping, mopping, dusting and tidying", "hourly_rate": 149, "active": true } ] }
```
Cache for 1 hour; refresh on pull-to-refresh. Use `code` in every call, show `name`.

**`GET /api/instant-work/areas?lat=19.1197&lng=72.8468`**
```json
{ "areas": [ { "code": "mumbai", "name": "Mumbai", "lat": 19.076, "lng": 72.8777, "radius_km": 40 },
             { "code": "pune", "name": "Pune", "lat": 18.5204, "lng": 73.8567, "radius_km": 25 } ],
  "served": true, "area": "mumbai" }
```
Without `lat`/`lng` it only lists `areas`. If no areas are set up, `served` is always true.

**Not served → waitlist (no login needed, 5 per 10 min per IP):** `POST /api/app-waitlist`
`{"mobile": "9876543210", "interest": "hire" | "work", "trade": "house_cleaning", "city": "Nagpur"}`.

### 10.3 Maps (`/api/maps`)

| Call | Answer |
|---|---|
| `GET /config` | `{enabled}` |
| `GET /autocomplete?q&session&lat&lng&lang` | `{suggestions: [{place_id, text, main_text, secondary_text}]}` |
| `GET /place/{place_id}?session=` | `{place_id, address, lat, lng}` |
| `GET /reverse?lat&lng&lang` | `{place_id, address, lat, lng, locality, postal_code}` |
| `GET /geocode?address=` | same as reverse |
| `POST /route` `{"from": {"lat","lng"}, "to": {"lat","lng"}, "mode": "TWO_WHEELER"}` | `{distance_meters, duration_seconds, distance_km, eta_minutes, mode, polyline}` (`polyline`: Google encoded road line, may be absent) |

`mode` is `TWO_WHEELER` or `DRIVE`. `503` means maps are off or Google failed: fall back as in
7.2.

### 10.4 Hirer

**Workers nearby:** `GET /api/instant-work/recruiter/radar?lat&lng&radius_km=5&skill=house_cleaning`
→ list of:
```json
{ "id": "...", "user_id": "...", "name": "Sunita P.", "avatar": "https://...",
  "active_skill": "house_cleaning", "hourly_rate": 149, "rating": 4.8, "total_gigs": 37,
  "location": { "type": "Point", "coordinates": [72.84, 19.12] },
  "distance_meters": 1450, "distance_km": 1.45, "is_masked": true,
  "eta_minutes": 7, "road_distance_km": 2.1 }
```
Pins are moved 100-180 m for privacy. `eta_minutes`/`road_distance_km` only on the closest 5. Show
"Rated workers nearby: 6" and the dots; don't show names before booking.

**Book:** `POST /api/instant-work/dispatch`
```json
{ "skill": "house_cleaning", "lat": 19.1197, "lng": 72.8468,
  "address": "Flat 302, Sai Krupa, near Lokhandwala Market, Andheri West",
  "place_id": "ChIJ...", "session_token": "uuid", "duration_hours": 2,
  "notes": "Two bedrooms, mop and dust", "radius_km": 5 }
```
→ `201` with the job (section 10.6). `duration_hours` is only an estimate (default 1). `pay_rate`
and `rate_type` are ignored (server rate card).

**Active booking:** `GET /api/instant-work/recruiter/active-job` → `200` with the job, or `200`
with `null` when there is none. It only returns open bookings: `DISPATCHING`, `ACCEPTED`,
`IN_PROGRESS` and `COMPLETED` (finished but unpaid). Once a booking is `CLOSED`, `EXPIRED` or
`CANCELLED` it answers `null` (see section 11 for how the app tells these apart). Includes `codes`
(`start_code` while `ACCEPTED`, `end_code` while `IN_PROGRESS`), `worker_eta` (with the road
`polyline`) and `worker_location` while the worker is on the way (section 7.4).

| Call | When | Result |
|---|---|---|
| `PUT /jobs/{id}/cancel` | only while `DISPATCHING` | `CANCELLED` |
| `PUT /jobs/{id}/finish` | `IN_PROGRESS`, worker can't type the end code | billed like complete |
| `PUT /jobs/{id}/close` | `COMPLETED` (unpaid) after top-up | `CLOSED` |
| `PUT /jobs/{id}/rate` `{"rating": 1-5, "comment": "≤500 chars"}` | once, after `COMPLETED`/`CLOSED` | job with rating |

### 10.5 Worker

**Status:** `GET /api/instant-work/candidate/status`
```json
{ "is_free_now": true, "active_skill": "house_cleaning", "hourly_rate": 149,
  "has_active_pass": true, "quota_total": 10, "quota_remaining": 7,
  "pass_expires_at": "2027-03-01T00:00:00Z",
  "current_location": { "type": "Point", "coordinates": [72.84, 19.12] },
  "last_ping_at": "2026-12-07T10:14:02Z",
  "current_offer": { "id": "...", "skill": "house_cleaning", "address": "Andheri East",
    "pay_rate": 149, "offer_mode": "queue", "offer_expires_at": "2026-12-07T10:15:30Z" } }
```

**Go free / stop:** `POST /api/instant-work/availability`
`{"is_free_now": true, "skill": "house_cleaning", "lat": 19.12, "lng": 72.84}` (`hourly_rate`
ignored). No pass → `402 PASS_REQUIRED` (or `PASS_QUOTA_EXHAUSTED`) with `requires_pass`,
`price_inr`, `quota_total`: open the pass screen. On a kaam → `INSTANT_ALREADY_ON_GIG`. Going off
while holding an offer passes the offer on.

**Location ping:** `POST /api/instant-work/location {"lat", "lng"}`.

**Feed:** `GET /api/instant-work/candidate/feed?lat&lng&radius_km=5&skill=` → open bookings
nearby (queued bookings only appear to the worker holding that offer).

**Accept:** `POST /api/instant-work/claim {"job_id": "..."}` → the job (`ACCEPTED`). Too late or
taken → `409 GIG_UNAVAILABLE`. Own booking → `INSTANT_JOB_SELF_CLAIM`.

**Decline:** `PUT /api/instant-work/jobs/{id}/decline` → `{"declined": true}`. Already gone →
`409 INSTANT_OFFER_GONE`.

**Active kaam:** `GET /api/instant-work/candidate/active-job` → job with `recruiter_name`,
`recruiter_mobile`, `address`, `location`, `notes`, `worker_eta`, or `null`. Only `ACCEPTED` and
`IN_PROGRESS` are returned; after `complete` it is `null`, so use the `complete` response for the
paid screen. Never has codes.

**Start:** `PUT /jobs/{id}/start {"code": "4821"}` → `IN_PROGRESS`, `started_at`.
**Complete:** `PUT /jobs/{id}/complete {"code": "9137"}` → `CLOSED` (paid) or `COMPLETED` (hirer's
wallet short; the worker is paid when the hirer tops up).

### 10.6 The job object

| Field | Meaning |
|---|---|
| `id` | booking id |
| `recruiter_id`, `recruiter_name`, `recruiter_mobile`, `company_name` | hirer (shown to the worker after accepting) |
| `skill` | service code |
| `location` | GeoJSON `[lng, lat]` of the home |
| `address`, `notes` | text from the hirer |
| `pay_rate`, `rate_type` | hourly rate from the rate card, `"hourly"` |
| `duration_hours` | hirer's estimate |
| `required_workers` | 1 today |
| `status` | section 11 |
| `candidate_id`, `candidate_name`, `candidate_mobile` | the worker (shown to the hirer after accepting) |
| `matched_at`, `started_at`, `ended_at`, `completed_at`, `closed_at`, `cancelled_at` | timestamps |
| `expires_at` | booking stops looking at this time (8 min after posting) |
| `offer_mode` | `queue` (one worker at a time) or `open` (all nearby) |
| `offer_expires_at` | current offer's deadline |
| `offers_made` | workers offered so far |
| `distance_km` | straight distance (feed) |
| `worker_eta` | `{eta_minutes, road_distance_km, mode, polyline, updated_at}` while `ACCEPTED` (both sides; section 7.4) |
| `worker_location` | hirer only, while `ACCEPTED`: `{lat, lng, updated_at}` of the worker's last ping (absent if older than 5 min) |
| `codes` | hirer only: `{start_code}` or `{end_code}` |
| `billed_minutes`, `amount` | after finishing |
| `paid_at` | when paid |
| `rating`, `rating_comment`, `rated_at` | after rating |
| `created_at`, `updated_at` | |

Unknown fields must be ignored (`@JsonKey(includeIfNull: false)`, no strict parsing), so the
backend can add fields without breaking old apps.

### 10.7 InstantPass

| Call | Body | Answer |
|---|---|---|
| `POST /api/instant-work/pass/pay-wallet` | `{"coupon_code": "OPTIONAL"}` | `{pass, wallet_summary, receipt, message}` |
| `POST /api/instant-work/pass/order` | - | `{key_id, order_id, amount: 9900, pass_inr: 99}` |
| `POST /api/instant-work/pass/verify` | `{razorpay_order_id, razorpay_payment_id, razorpay_signature}` | pass |

Already have one → `PASS_ALREADY_ACTIVE`.

### 10.8 Wallet (`/api/wallet`)

| Call | Use |
|---|---|
| `GET /balance` (or `/summary`) | main balance, bonus, earnings |
| `GET /transactions` | history (paginate) |
| `POST /topup/create-order {"amount": 500}` | `{order_id, amount, amount_paise, currency, key_id}` |
| `POST /topup/verify {razorpay_order_id, razorpay_payment_id, razorpay_signature}` | credited |
| `POST /withdraw {"amount": 800}` | worker payout request |
| `GET /withdrawals` | payout list |
| `GET /payout-account` | saved bank (masked) |
| `GET/POST /topup-refund` | refund unused top-up |
| `POST /disputes`, `GET /my/disputes` | payment problems |

**Razorpay in Flutter (same for top-up and pass):**

```dart
final order = await api.createTopupOrder(amountInr);   // or createPassOrder()
_razorpay.on(Razorpay.EVENT_PAYMENT_SUCCESS, (PaymentSuccessResponse r) async {
  await api.verifyTopup(orderId: r.orderId!, paymentId: r.paymentId!, signature: r.signature!);
  ref.invalidate(walletProvider);
});
_razorpay.on(Razorpay.EVENT_PAYMENT_ERROR, (PaymentFailureResponse r) => showPayFailed(r));
_razorpay.open({
  'key': order.keyId, 'order_id': order.orderId, 'amount': order.amountPaise,
  'currency': 'INR', 'name': 'KaamMilega', 'description': 'Wallet top-up',
  'prefill': {'contact': user.mobile}, 'theme': {'color': '#071A4D'},
});
```

Never mark a payment done on the client; only after `verify` succeeds. If the app is killed
after paying, `verify` on next launch is not possible without the ids, so also refresh the wallet
on resume: the server's Razorpay webhook (`/api/webhooks/razorpay`) settles the payment anyway.

### 10.9 Chat (`/api/chats`)

| Call | Use |
|---|---|
| `GET /api/chats` | conversations |
| `POST /api/chats/messages {receiver_id, content, attachments}` | send |
| `GET /api/chats/{id}/messages` | messages (paginate) |
| read, block, report | existing endpoints in the chat module |
| `GET /api/chats/entitlement` | whether this user may start a chat |
| `wss://…/api/ws/chats?token=` | live messages |

During an active booking, the chat button opens the conversation with the other person
(`candidate_id` / `recruiter_id`). Reuse the existing chat screens.

### 10.10 Police verification and files

- Upload: `POST /api/files/upload` multipart field `file` → file id. View: `GET /api/files/{id}/link`.
- `GET /api/police-verification` → `{verification, badge, valid_months, can_submit}`.
- `POST /api/police-verification {"file_id": "...", "issued_on": "2026-11-20"}` (date printed on the
  certificate). The team reviews it; when approved, `badge` is true: show a "Police checked" tag on
  the worker card (`seal-check` icon, green text).

### 10.11 Notifications (`/api/notifications`)

List, unread count and mark read (existing). The Instant notifications also appear here, so the
bell list shows "Your booking has started" etc.

---

## 11. Booking state machine

```
              dispatch
                 │
                 ▼
          ┌─ DISPATCHING ─┐ cancel        expires_at passed
          │   (queue→open)├──────► CANCELLED      │
          │               ├───────────────────► EXPIRED
          └──────┬────────┘
                 │ claim
                 ▼
             ACCEPTED ── start code ──► IN_PROGRESS ── end code / finish ──┬──► CLOSED (paid)
                                                                           └──► COMPLETED (unpaid)
                                                                                  │ close after top-up
                                                                                  ▼
                                                                                CLOSED
```

**Important: the active-job calls only return open bookings.** When a booking ends, they answer
`null`. So the app keeps the last job it saw (`lastJob`, in memory and on disk) and decides the
ending like this:

| You get | From | Show |
|---|---|---|
| job with `status` | any response | that state |
| `null`, and `lastJob` was `DISPATCHING`, now past `expires_at` | hirer poll | "No worker free right now" (expired) |
| `null`, and `lastJob` was `DISPATCHING`, the user cancelled | cancel response (`CANCELLED`) | cancelled |
| `null`, and `lastJob` was `IN_PROGRESS` or `COMPLETED` | hirer poll (worker finished, or hirer paid) | paid screen: "Booking finished and paid". The exact amount comes from the `finish`/`close` response when the hirer did it; otherwise from the latest wallet transaction (`GET /api/wallet/transactions`, newest Instant payment) |
| job `CLOSED` or `COMPLETED` | `complete` / `finish` / `close` response | paid / payment due |
| `null`, and `lastJob` was `ACCEPTED` | rare (admin action) | "This booking has ended" + help |

A `GET /jobs/{id}` endpoint would make this simpler; it is gap G14 in section 22.

Build both live screens as **one route each** whose body switches on `status`:

```dart
Widget build(BuildContext context, WidgetRef ref) {
  // hirerBookingViewProvider combines the active-job poll with lastJob and the rules above,
  // so `j` here is never null while a booking is being shown.
  final job = ref.watch(hirerBookingViewProvider);
  return job.when(
    loading: () => const BookingSkeleton(),
    error: (e, _) => ErrorRetry(onRetry: () => ref.invalidate(hirerActiveJobProvider)),
    data: (j) => AnimatedSwitcher(
      duration: KmMotion.slow,
      child: switch (j?.status) {
        'DISPATCHING' => FindingWorkerView(job: j!, key: const ValueKey('finding')),
        'ACCEPTED'    => WorkerOnTheWayView(job: j!, key: const ValueKey('otw')),
        'IN_PROGRESS' => WorkInProgressView(job: j!, key: const ValueKey('work')),
        'COMPLETED'   => PaymentDueView(job: j!, key: const ValueKey('due')),
        'CLOSED'      => PaidView(job: j!, key: const ValueKey('paid')),
        'EXPIRED'     => NoWorkerView(job: j!, key: const ValueKey('expired')),
        'CANCELLED'   => CancelledView(job: j!, key: const ValueKey('cancelled')),
        _             => const NoActiveBookingView(),
      },
    ),
  );
}
```

The map stays mounted underneath across states; only the bottom sheet content switches.

---

## 11a. Complete flows

This section is the end-to-end script of the feature: what each side sees, in order, with the call
behind each step. Sections 12 and 13 then describe each screen in detail.

### Opening Instant Milega

```
KaamMilega home ── "Instant Milega" tile ──► /instant
  in parallel: GET /recruiter/active-job, GET /candidate/active-job, GET /services (cached)
  ├─ hirer booking open (any status the call returns)  → /instant/booking/:id
  ├─ worker kaam open (ACCEPTED / IN_PROGRESS)          → /instant/work/job/:id
  ├─ worker free now (GET /candidate/status)            → /instant/work (worker home)
  └─ nothing open                                       → /instant or /instant/work, the mode used last
                                                          (first visit: /instant/start, the mode choice)
```

The same redirect runs when the app is opened from a push, from the launcher, or comes back from
the background after more than 30 s. A booking or kaam in progress is never more than one tap away
(see the booking bar in 11b).

### Hirer: happy path

| # | Screen | The hirer does | App calls | The hirer sees next | Usual time |
|---|---|---|---|---|---|
| 1 | H1 home | opens Instant Milega | areas check with phone location | services and prices, or "not in your area" | instant |
| 2 | H1 | taps a service (or says it with the mic) | - | H2 booking sheet slides up | instant |
| 3 | H2 sheet | picks hours, writes a note, checks the address row | radar (nearest ETA) | estimate on the button | 10-30 s |
| 4 | H3 (first time or "Change") | moves the map or searches, types flat no. | reverse / autocomplete / place, areas check | address line | 20-60 s |
| 5 | H2 sheet | taps "Book now" | `POST /dispatch` | H4 finding screen (map, sheet) | 1 s |
| 6 | H4 | waits | poll active-job every 3 s | "Asking the nearest well-rated worker", then "Sent to all free workers nearby" | 10 s - 3 min |
| 7 | H5 | sees worker card, keeps start code ready | poll every 5 s (scooter, line, ETA) | scooter riding along the road, "Arriving in 9 min" | 5-20 min |
| 8 | H5 | tells the start code at the door | - | (worker types it) | 1 min |
| 9 | H6 | waits while the work is done | push `instant_job_started`, poll every 15 s | timer and running bill, end code | 1-4 h |
| 10 | H6 | tells the end code | - | (worker types it) | 1 min |
| 11 | H7 | sees "Paid ₹186.25" | active-job turns `null` → paid (section 11) | bill details | instant |
| 12 | H8 | rates 1-5 stars | `PUT /rate` | "Thanks" and back to H1 | 10 s |

### Worker: happy path

| # | Screen | The worker does | App calls | The worker sees next |
|---|---|---|---|---|
| 1 | W3 home | picks a service, turns on "I'm free for kaam" | `POST /availability` (+ location) | navy "You're free" card; foreground notification starts |
| 2 | (any) | waits, phone may be locked | pings (9.1), status check | - |
| 3 | W4 offer | phone rings full screen; reads service, distance, rate | push (data) → `/candidate/status` | countdown ring |
| 4 | W4 | taps Accept | `POST /claim` (uses 1 pass credit) | W5 map with route, customer's address |
| 5 | W5 | taps Navigate, rides | Google Maps opens; pings every 8-30 s | ETA to customer |
| 6 | W5 | taps "I've arrived" | - | W6 code pad |
| 7 | W6 | types the start code from the hirer | `PUT /start` | W7 timer |
| 8 | W7 | taps "Work done", types end code | `PUT /complete` | W8 "₹186.25 added to your earnings" |
| 9 | W8 | taps "Go free again" | `POST /availability` | W3 free again |

### What happens when (edge cases)

Every case below must be designed and tested. "Help" means the help sheet (section 14).

| Situation | Hirer sees | Worker sees | Rule for the app |
|---|---|---|---|
| Nobody accepts in 8 min | "No worker free right now" + "Try again" | - | `null` after `DISPATCHING` past `expires_at` = expired (section 11). "Try again" re-sends the same booking. |
| Hirer cancels while finding | confirm sheet, then "Booking cancelled" | an offer they hold closes: "This offer has ended" | only possible in `DISPATCHING` |
| Hirer wants to cancel after accept | "Need to cancel? Contact help" | - | no API yet (gap G4) |
| Worker declines / lets 60 s pass | nothing changes ("Offered to 2 workers") | "Offer passed to the next worker" | - |
| Two workers tap Accept on an open booking | - | the loser: "Taken by another worker" | `409 GIG_UNAVAILABLE`, close the offer, no credit used |
| Push arrives after the offer ended | - | nothing rings | background handler drops it if `offer_expires_at` passed |
| Offer arrives while the worker is on a phone call | - | heads-up banner with Accept / Decline, no loud ring | Android shows full-screen intents as heads-up during calls; keep vibration |
| Worker turns "free" off while an offer shows | - | offer closes | server passes the offer on |
| Worker's last pass credit used | - | after this kaam: "Your pass has no kaam left" on W3 | next `availability` → `PASS_QUOTA_EXHAUSTED` → W2 |
| Worker's phone loses data on the way | scooter fades after 90 s, "Waiting for the worker's location"; after 5 min the scooter and ETA disappear, "Worker is on the way" stays | "No internet. Your location will send when you're back online" | pings resume on their own; nothing to tap |
| Worker much later than the ETA (ETA + 10 min passed) | card under the ETA: "Running late? Call Sunita" with call button | - | phone-side rule from `matched_at` + first ETA |
| Worker at the door, hirer not answering | - | "Call customer" in W5/W6 | call / chat; Help if no answer in 10 min |
| Wrong start code | - | shake, "Wrong code. Ask the customer again." | 10 tries in 10 min, then `429`: pad locks with a 10-minute countdown |
| Worker's phone dies after starting | "Finish now" stays available | - | hirer uses `PUT /finish`; billed to that moment |
| Hirer's wallet short at the end | "Top up and pay ₹X" (cannot book again until paid) | "Kaam done. You'll be paid as soon as the customer pays." | `COMPLETED`; worker gets `instant_job_paid` later |
| App killed or phone restarted mid-booking | reopens straight into the live booking | reopens into the live kaam | redirect on open (above). After a phone restart, don't start the location service by itself (Android 11+ gives a service started at boot no location without background-location permission): if the worker was free, show a notification "Tap to go free again" (`RECEIVE_BOOT_COMPLETED`), which opens W3. The server stops offering them kaam 5 min after their last ping. |
| Same account on two phones | both show the same booking | both show the same kaam | server is the source of truth; codes are the same on both |
| "Book now" tapped and the network drops | spinner, then "Checking your booking…" | - | never re-send `dispatch` blindly: re-read active-job; if a booking exists, open it |
| Phone clock wrong by minutes | countdowns still right | countdowns still right | use the server time offset from the HTTP `Date` header |
| Location permission removed while free | - | red banner "Location is off. Customers can't find you." + "Turn on" | after 5 min without pings the server stops offering to them anyway |
| Battery under 15% when going free | - | "Battery low. You may miss kaam if your phone switches off." (go free still allowed) | - |
| Hirer tries to take their own booking (one account on both sides) | - | "You can't take your own booking" | `INSTANT_JOB_SELF_CLAIM` |
| Address on the city edge | per pin: book button on/off as the pin moves | - | area check on every camera idle |
| Rating skipped | card on H1 "How was Sunita?" for 24 h | - | then never asked again |
| Language changed mid-booking | screens switch language at once | same | no reload; strings from ARB |

---

## 11b. UX rules for every screen

These rules make the feature feel calm and premium, the way Uber, Rapido and Urban Company do:
the user always knows what is happening, what happens next, and what (if anything) they must do.

### 1. Always say what is happening and what comes next

Each live screen has a headline (what is happening now) and a subline (what comes next or what to
do). Use these words exactly; translations follow the same meaning:

| Status | Hirer headline | Hirer subline | Worker headline | Worker subline |
|---|---|---|---|---|
| `DISPATCHING` (queue) | Finding a worker near you | Asking the nearest well-rated worker first | (offer screen) New kaam for you | Accept within 60 seconds |
| `DISPATCHING` (open) | Still looking | Sent to all free workers nearby | - | - |
| `ACCEPTED` | Sunita is on the way | Arriving in 9 min. Keep your start code ready. | Go to the customer | 2.4 km, about 9 min |
| `ACCEPTED`, ETA ≤ 1 | Sunita is arriving now | Share the start code at the door | You've arrived? | Ask the customer for the start code |
| `IN_PROGRESS` | Work in progress | Share the finish code when the work is done | Working | Ask for the finish code when you're done |
| `COMPLETED` | Payment due | Top up ₹X to pay Sunita | Kaam done | You'll be paid as soon as the customer pays |
| `CLOSED` | Paid ₹186.25 | Rate Sunita | ₹186.25 added to your earnings | Go free again for more kaam |
| expired | No worker free right now | Try again in a few minutes | - | - |
| cancelled | Booking cancelled | No money was taken | This offer has ended | - |

Show the worker's first name only ("Sunita"), never the full name.

### 2. The booking bar

While a booking or kaam is open, every other screen of the app shows a slim bar above the bottom
navigation (like a food-delivery order bar): status icon, headline, ETA or timer, chevron. Height 56
dp, white, 1 px top border, navy text. Tap opens the live screen. It updates from the same provider
as the live screen. It never covers content: screens add its height to their bottom padding.

### 3. One main action per screen, in thumb reach

- The main button is always at the bottom, full width, 52-60 dp tall. Other actions are text
  buttons or icon buttons with labels.
- Main actions per screen: H2 "Book now", H3 "Use this address", H4 none (waiting; "Cancel booking"
  is a text button), H5 none (the code is the focus), H6 none ("Finish now" is outline), H7 "Top up
  and pay" or "Done", W3 the free switch, W4 "Accept", W5 "Navigate" (+ "I've arrived"), W6 the
  pad, W7 "Work done", W8 "Go free again".
- Destructive actions (cancel, finish now, decline) always ask in a bottom sheet that names what
  happens: "Cancel this booking? No money will be taken." Buttons: "Cancel booking" (red text) and
  "Keep booking" (primary). Never "Yes / No", "OK", "Submit".

### 4. Sheet sizes over the map

| Screen | Collapsed | Default | Expanded |
|---|---|---|---|
| H2 booking sheet | - | 75% (hours, note, address, Book now) | 90% (scrolls) |
| H3 address picker | - | 38% (address, flat field, Use this address) | 90% when the keyboard is up |
| H4 finding | 25% | 32% | 60% (booking details) |
| H5 on the way | 30% (ETA + worker row) | 52% (+ start code) | 85% (+ details, help) |
| H6 working | - | 60% (timer, end code) | 85% |
| W5 go to customer | 28% | 45% (address, Navigate) | 80% |

The map's `padding.bottom` always equals the current sheet height, so the camera fits points above
the sheet. Drag handle 36×4 dp; snap with a 220 ms ease-out.

### 5. Loading, empty, error and offline for each screen

| Screen | Loading | Empty | Error | Offline |
|---|---|---|---|---|
| H1 home | service card skeletons (flat grey, no shimmer) | not served → H10 | "Couldn't load services" + "Try again" | cached services, banner |
| H3 address | address line skeleton while reverse geocoding | "Move the map to your building" | plain text field (maps 503) | text field, Book disabled with "No internet" |
| H4/H5/H6 live | keep the last state, thin progress line at the top of the sheet | - | keep last state, retry quietly, "Reconnecting…" after 10 s | same, codes stay visible |
| H9 history | 5 row skeletons | illustration + "No bookings yet" + "Book help" | "Couldn't load your bookings" + "Try again" | cached list |
| W3 worker home | switch disabled with spinner while sending | feed: "No open kaam nearby right now. Stay free and we'll ring you." | "Couldn't turn on. Try again." | switch locked, banner |
| W4 offer | Accept disabled until `/candidate/status` confirms (≤ 1 s) | - | "This offer has ended" | Accept disabled, "No internet" |
| W6 code pad | digits stay, small spinner in the 4th box | - | shake + message | digits kept, sends when back |

### 6. Feedback: haptics and sound

| Moment | Haptic | Sound |
|---|---|---|
| Book now sent | light | none |
| Worker accepted (hirer) | medium | soft notification sound (system) |
| Offer arrives (worker) | pattern 0-400-200-400 ms, repeating | `offer_ring.mp3` loop, stops after 20 s |
| Accept / start / finish succeeded | medium | none |
| Wrong code | heavy | none |
| Paid | light | none |

Respect the phone's silent mode for everything except the offer ring. A channel's sound does not
play in silent mode, so the offer plays on the **alarm** audio stream
(`audioAttributesUsage: AudioAttributesUsage.alarm` on the notification, and the same usage for
the in-app ring with `audioplayers`), the way ride apps do. Only while the worker is free; a
"Ring in silent mode" setting on W3 (on by default) lets them turn it off.

### 7. Numbers, money and time

- Money: "₹149" when whole, "₹186.25" otherwise, Indian grouping ("₹1,250"). Per hour: "₹149/hour"
  on cards, "₹149 per hour" in sentences.
- Durations: "40 min", "1 h 15 min", never "75 minutes" or "1.25 h".
- ETA: "9 min", "Arriving now"; distance: "850 m" under 1 km, "2.4 km" above.
- Timers: "00:42:13" with tabular figures; the running bill updates every minute, not every second.
- Times of day in the phone's 12/24-hour setting; dates as "8 Dec", with the year only if not this
  year.

### 8. Trust and privacy, visible

- Before booking: workers are dots, no names or faces.
- After accept: first name, photo, rating, kaam done, Verified / Police checked tags, call and chat.
- Phone numbers are never shown as text; the call button dials them.
- The worker sees the exact address only after accepting; before that, area and distance.
- The start and finish codes are the safety check: always large, always visible on the hirer's
  live screen, copy is "Share this code only when the worker is at your door".

### 9. Notifications the app draws itself (Android, data-only offer)

| When | Title | Body | Actions |
|---|---|---|---|
| offer | from data `title` ("New kaam for you") | from data `body` (service, distance, rate, 60 s) | Decline / Accept |
| foreground service, free | You're free for kaam | We'll ring you when kaam comes near you | Stop |
| foreground service, on the way | On the way to {area} | Your location is shared with the customer until you start | - |

All other alerts come from the server's push with its own title and body.

### 10. Small details that make it feel premium

- The map never shows a grey frame: show the last camera position from memory while tiles load.
- The scooter, route line and pins appear with a 200 ms fade, never pop.
- No screen jumps when data arrives: reserve space for the ETA, the worker row and the code.
- Pull-to-refresh only on lists (history, feed), never on live screens (they refresh by themselves).
- Back on a live screen goes to H1/W3 and leaves the booking running (the booking bar shows it);
  it never cancels anything.
- Keyboard never covers the main button: use `Scaffold(resizeToAvoidBottomInset: true)` and
  scroll the sheet.
- Every tappable thing reacts within 100 ms (pressed state), even if the network takes longer.

### 11. Two languages on main headings

Main headings show the app language and, under it, a second line in the user's regional language
(Noto Sans Devanagari / Gujarati / Bengali, 14-15 px, weight 500, muted `#5B6472`). Example:
"What help do you need?" / "आज कौन सा काम है?". The second language is Hindi by default; users can pick Marathi, Gujarati or
Bengali in Profile. When the app
language is already Hindi or Marathi, show only one line. Only headings: never on buttons, body
text or errors.

---

## 11c. The design prototype: what to keep, what to change

There is a clickable prototype of Instant Milega (`Instant Milega.html`, made in Claude Design,
December 2026; the team shares the file directly, it is not in the repository). It links a hirer phone and a worker phone. It is **not the final
design**; use it for look and feel only. Where the prototype and this guide differ, **this guide
wins**, because it matches the backend, the brand rules and the client's decisions. The screen
specs in sections 12 and 13 already include everything marked "keep" below.

### Keep (good ideas, now part of the spec)

| From the prototype | Where it goes |
|---|---|
| Bilingual headings: English line with the Hindi (or the user's second language) line under it, in Noto Sans Devanagari, muted | every main heading on H1, H4, H5, H8, W3, W6, W9 (11b rule 11) |
| Voice search: mic button inside the search field ("Search cleaning, dishwashing…") | H1 (Flutter `speech_to_text`, locale `hi-IN` / `mr-IN` / `en-IN`) |
| 3-column service grid with a duotone Phosphor icon, name, regional name and "₹149/hr" | H1 |
| "Book again" card with the last booking | H1 (prefills H2/H3; no repeat-booking API needed) |
| Booking as a bottom sheet over the home screen instead of a new page | H2 (the sheet holds hours, note, address row and Book now) |
| Search screen with a pulsing area on the map, a progress bar and the booking summary card | H4 (no pulse animation: a single slow sweep, rule from 6.3) |
| Tracking: scooter marker, ETA chip on the map, worker row with rating and "Aadhaar verified", call and chat | H5 |
| Start code shown as 4 large boxes under "Start code. Share when work begins" | H5 |
| Work screen with a big timer, "Started at 10:42" and a calm shield note | H6 |
| Rating: big stars, quick tags "On time", "Skilled", "Polite", "Clean work", Submit and Skip | H8 |
| Bottom tabs: hirer Home / Bookings / Profile; worker Home / Earnings / Kaam / Profile | section 12 and 13 intros |
| "Switch to worker mode" and "Switch to hiring mode" rows in Profile, with a Hindi line ("काम करें, कमाएँ") | 12 and 13 intros |
| Worker onboarding as 4 short steps with a progress bar, a language toggle at the top, auto-read SMS code | W1 |
| Worker home: "Namaste, Ramesh", rating, big "Go online" style button, today's stats row (Today ₹ / Kaam / Rating), skills chips | W3 |
| Incoming offer: countdown ring, "You earn ₹X" in big type, distance and area, duration, Decline and a large Accept | W4 |
| Turn-by-turn style banner at the top of the worker's map ("Turn right on…") | W5, but only as a "Navigate" handoff to Google Maps (section 7.5); we don't build turn-by-turn |
| Earnings: wallet balance, "Withdraw", this week's total with 7 day bars (today in orange), recent payouts | W9 |
| Numeric keypad for the code, wrong code turns boxes red | W6 |

### Change (the prototype doesn't match the product)

| Prototype shows | Build this instead | Why |
|---|---|---|
| Noida, "Sector 62" | Mumbai and Pune; addresses from the maps API | launch cities (section 1) |
| 9 trades (electrician, plumber, driver, carpenter…) with fixed task prices ("Fan fitting ₹199 per point") | the 15 house-help services from `GET /services`, priced **per hour** (₹119-₹199), hours picker | the backend rate card is hourly; electrician/plumber are not Instant Milega services |
| Pay at the end by UPI or cash | paid automatically from the **wallet** when the work ends; "Top up and pay" if short | how the backend bills (section 1). Cash is gap G7 |
| "Service fee (10%)" on the worker's summary, "You earn ₹432" | no fee at launch: "You earn" = the full amount | client decision; the server pays the full amount |
| "Later today" option | "Now" only; show "Later" only once gap G8 exists | no scheduling on the server |
| "Request sent to 6 verified workers" | "Asking the nearest well-rated worker first", then "Sent to all free workers nearby" | the server offers one worker at a time, then opens to all (section 3a of the API doc) |
| Worker has 30 seconds to accept | **60 seconds**, ring timed from `offer_expires_at` | server rule |
| Worker taps "Mark job complete" | worker types the **finish code** from the hirer (or the hirer taps "Finish now") | billing ends on the code |
| "Ramesh has arrived" on the hirer's phone when the worker taps "I've arrived" | the hirer sees "Arriving now" at ETA ≤ 1 min; "I've arrived" only moves the worker to the code pad | no arrival event on the server yet (gap G11) |
| Hirer can cancel while the worker is on the way | cancel only while finding a worker; after that "Need to cancel? Contact help" | gap G4 |
| "Job", "jobs", "New job request", "Find next job" on the worker side | **kaam**: "New kaam for you", "Kaam history", "Find more kaam" | word rule (section 17) |
| Hirer side "job" ("Cancel request", "Work completed") | **booking**: "Cancel booking", "Booking finished" | word rule |
| Worker onboarding: Aadhaar "Verify with DigiLocker", experience picker | the existing KaamMilega KYC flow (Aadhaar kept, PAN, bank), police certificate, services; no experience step | what the backend stores |
| No InstantPass anywhere | add W2 (₹99 pass) after onboarding and whenever going online is refused | workers need the pass |
| "Priya S. · 4.7 hirer rating" on the offer | hirer's area and distance only | no hirer rating on the server |
| Fake worker dots placed by hand | radar dots from `GET /recruiter/radar` (already moved 100-180 m for privacy) | real data |
| Home variants Grid / Map / List | ship **Grid** only (3 columns); Map and List were options for the review | one tested layout |
| Inter as the main font in many places | Poppins for all text; Inter only for numbers in tables and small meta text (section 4.2) | design.md |
| Amber stars `#F59E0B` | allowed: amber is the rating colour, only for stars | consistent with other rating UIs; nothing else is amber |
| Toasts for status changes ("Ramesh accepted your job") | keep short toasts only as a backup; the live screen itself must change (11b rule 1) | toasts are missed easily |

### Add (missing in the prototype)

- Not-served screen and "Notify me" (H10).
- Wallet top-up sheet before booking (H3) and "Payment due" (H7).
- InstantPass purchase and credits (W2, W3).
- Offline, loading, empty and error states (11b rule 5).
- Booking bar on other screens (11b rule 2).
- Permission explainers for location, notifications and full-screen offers (9.4, 14).
- Finish code card for the hirer (H6) and the finish code pad for the worker (W7).
- Running late card (11a).

---

## 12. Hirer screens

**Choosing the mode.** The first time a user opens Instant Milega, show one screen with two large
cards: "Book help" ("Get a verified worker at your door") and "Find kaam" ("Earn by the hour near
your home"), each with a line illustration. The app remembers the choice. Profile has a row to
change it: "Switch to worker mode" with "काम करें, कमाएँ" under it (hirer side) and "Switch to
hiring mode" with "किसी को काम पर रखें" (worker side), `arrows-left-right` icon, chevron.

**Hirer navigation:** bottom tabs **Home**, **Bookings**, **Profile** (Phosphor `house`,
`calendar-check`, `user`; fill weight and navy when selected, regular and grey otherwise; labels
always shown; 64 dp bar, white, 1 px top border). The tabs hide on live screens (H4-H8), which
have their own back button; the booking bar (11b rule 2) shows on the tabs while a booking is open.
Profile holds: name and number, switch mode, saved addresses, wallet, language, help.

**Live screens layout** (like Uber/Rapido): **map on top ~55-60% of the screen, white bottom sheet
below**, floating round white buttons on the map (back top-left, re-centre and help right side,
44 dp, 1 px border, no blur).

### H1. Instant Milega home

Layout from top to bottom (see 11c for what came from the prototype):

- **Top row:** "Your location" (small, muted) over the address ("Home · Andheri West", `map-pin`
  fill in orange, caret) that opens the address picker; on the right a 44 dp bell icon button
  (notifications) and the wallet pill ("₹640", `wallet`) that opens the wallet.
- **Heading:** "What help do you need?" (h1) with the second-language line under it
  ("आज कौन सा काम है?", Noto Sans Devanagari, muted), per rule 11 of 11b.
- **Search field** (52 dp, white, 1 px border, radius 12): `magnifying-glass`, placeholder
  "Search cleaning, dishwashing…", and a 40 dp navy **mic button** on the right. Voice search uses
  `speech_to_text` with the user's locale (`hi-IN`, `mr-IN`, `gu-IN`, `bn-IN`, `en-IN`); the
  spoken words are matched against service names in all languages (simple contains / fuzzy match on
  the phone, no server call). While listening: "Listening… say the help you need". Typing filters
  the grid in place.
- **Live booking card** (only when a booking is open): replaces everything above the grid with the
  booking's headline and ETA; tap opens it.
- **"Services" heading** with "Price per hour" on the right (small, muted).
- **Services grid: 3 columns**, square-ish cards (white, 1 px border, radius 16, padding 12): a
  28-30 dp **duotone Phosphor icon** in navy (no box behind it), the name (14/600, max 2 lines),
  the regional name (12, muted), and "₹149/hr" (12/600, navy). Order as the server sends it.
  Fifteen services = five rows; the screen scrolls. Icon per code: `dishwashing` → `drop`,
  `laundry_ironing` → `t-shirt`, `plant_care` → `plant`, `house_cleaning` → `broom`,
  `kitchen_cleaning` → `cooking-pot`, `balcony_window` → `frame-corners`, `fridge_cupboard` →
  `lockers`, `fan_light` → `fan`, `car_wash` → `car`, `packing_help` → `package`,
  `kitchen_prep` → `knife`, `bathroom_cleaning` → `bathtub`, `party_help` → `users-three`,
  `cooking_help` → `chef-hat`, `deep_cleaning` → `house-line` (not `sparkle`: banned). Unknown
  new codes get `hand-heart`.
- **"Book again" card** under the grid (once there is a past booking): `clock-counter-clockwise`,
  "House cleaning · last week · ₹149/hr" and a "Book again" outline button that opens H2 with the
  last service, hours, note and address filled in.
- **How it works** (4 numbered steps, a real sequence) and the **safety strip** (verified workers,
  start and finish codes, live tracking, help) at the bottom.
- Not served (`areas`): the grid is replaced by H10.

There is no separate side switch on this screen: the mode is chosen once (section 12 intro) and
changed from Profile.

### H2. Book (bottom sheet)

Tapping a service opens a **bottom sheet over H1** (not a new page), up to 90% of the screen:

- Header: the service icon, name, regional name, and "Nearest worker about 6 min away" (from the
  radar's closest `eta_minutes`; leave it out when there is none). Close button (`x`, 44 dp).
- Service photo strip (16:9, radius 12) and the `description` ("Sweeping, mopping, dusting and
  tidying").
- **"How long?"** as selectable rows (radio style, selected row orange border and `#FFF4EC`
  fill): 1 hour, 1.5 hours, 2 hours, 3 hours, 4 hours, each with its estimate on the right
  ("₹149", "₹223.50", "₹298"…). Default 1 hour. Under it: "1 hour minimum, then every 15 minutes.
  You pay for the real time worked."
- **When:** one chip "Now" (selected, `lightning` fill). Add "Later today" only once gap G8 exists.
- **Note for the worker** (optional, ≤ 300 chars): "Two bedrooms, mop and dust".
- **Address row:** `map-pin` + the saved address + "Change" (opens H3's map picker as a full
  screen and comes back).
- **Main button:** "Book now · about ₹298" (orange, 56 dp). If the wallet main balance is below one
  hour of this service the button reads "Add ₹X to wallet" and opens the top-up sheet first.
- First booking ever, or no saved address: "Book now" first goes through H3.

### H3. Address picker

Opens from H2's address row ("Change"), and before the first booking when there is no saved
address. Full screen:

- Map picker (section 7.2): fixed centre pin, search, "Use my location", the address line, and a
  required "Flat / house no., landmark" field.
- Under the address: "6 workers nearby" from the radar (only when more than 0), or the not-served
  message when the areas check says no (button disabled).
- Main button "Use this address" → back to H2 with the address filled in. Offer "Save as Home /
  Work / Other" chips above the button (saved on the phone and in the user's saved addresses).

**Booking itself happens on H2's "Book now"** → `POST /dispatch`. Disable the button while
sending; on success go to `/instant/booking/:id`. Before sending, check the wallet on the phone
too (main balance ≥ one hour of the service); if short, the button becomes "Add ₹X to wallet"
(top-up sheet with ₹X prefilled, rounded up to the next ₹50) and returns to H2 after paying.
Errors: `INSTANT_WALLET_LOW` (top-up), `INSTANT_AREA_NOT_SERVED` (H10),
`INSTANT_OPEN_JOB_EXISTS` ("You already have a booking going on" → open it),
`INSTANT_SERVICE_UNKNOWN` (refresh services).

### H4. Finding a worker

Section 7.3. Sheet: title "Finding a worker near you", subline, progress text from `offers_made`
and `offer_mode`, a thin indeterminate line at the top of the sheet, details row (service, address),
"Cancel booking" text button. A soft time hint "Usually under 3 minutes".

### H5. Worker on the way

Map (section 7.4): home pin, the scooter riding along the road line, camera keeping both in view,
"Re-centre" after the hirer moves the map. Sheet (collapsed state shows the first two rows):

1. Headline "Sunita is on the way", then "Arriving in 9 min" (display) + "2.4 km away". After
   ETA + 10 min: the "Running late? Call Sunita" card (11a).
2. Worker row: first letter on a navy circle (photo, rating and tags once gap G3 is built), first
   name from `candidate_name`, call button (`phone`, opens dialer with `candidate_mobile`) and chat
   button. Call and chat are icon buttons with labels underneath.
3. **Start code card:** "Give this code to the worker when they arrive" + the 4 code boxes
   (read-only, large). Long-press copies; never auto-share.
4. Booking details: service, address, estimate.
5. "Need help?" link (help sheet: call support, report a problem).

There is no cancel after a worker accepts yet (section 22); show "Need to cancel? Contact help".

### H6. Work in progress

- Map shrinks (or a calm illustration if the map isn't useful now).
- Big timer "00:42:13" from `started_at` (tabular). Under it: "Running bill ₹149" (from
  `estimateBill`), note "1 hour minimum, then every 15 min".
- **End code card:** "Give this code when the work is done" + 4 boxes.
- "Finish now" outline button → confirm sheet ("The worker can't enter the code? Finish the
  booking and pay for the time so far.") → `PUT /finish`.
- Worker row with call/chat.

### H7. Paid / payment due

- Paid (`CLOSED`): check animation, "Paid ₹186.25", rows: time worked (`billed_minutes`
  formatted "1 h 15 min"), rate, paid from wallet, date. "Download bill" later. Then rating
  sheet slides up.
- Due (`COMPLETED`, no `paid_at`): amount due in display size, "Your wallet is short by ₹X",
  "Top up and pay" (orange) → top-up → `PUT /close`. Can't book again until paid.

### H8. Rate the worker

Full-height sheet after paying: a green "Paid ₹186.25 from your wallet" line at the top, the
worker's initial (photo once G3 exists), "How was Sunita?" with "सुनीता का काम कैसा रहा?" under it,
5 large stars (48 dp, amber `#F59E0B` fill when selected, grey outline otherwise), quick tags as
chips ("On time", "Skilled", "Polite", "Clean work"; selected chip orange border and `#FFF4EC`)
that are joined into `comment`, an optional text field, "Submit rating" (disabled at 45% opacity
until a star is picked) and a "Skip" text button. After submitting: "Thanks. Your rating was
shared." and the Bookings tab. Submit once; on `INSTANT_RATING_NOT_ALLOWED` close quietly.

### H9. My bookings

Bookings tab, heading "Bookings" with "आपकी बुकिंग" under it. List (newest first): service icon,
service, "Today · Sunita" (date and worker first name), time worked, amount, a green "Paid" tag
with `check` (or orange "Payment due"), stars given. Tap → bill details. Empty state: line illustration + "No bookings yet" + "Book help"
button.

> There is no list endpoint for past Instant bookings yet (section 22, G5). Until then show the
> wallet transactions filtered to Instant payments.

### H10. Not in your area

Line illustration of a city skyline (navy lines, one orange marker), "Instant Milega isn't in your
area yet", "We're live in Mumbai and Pune. We'll message you when we start near you." City field
(prefilled from reverse geocode `locality`), "Notify me" → waitlist. Success: "Done. We'll message
you on 98•••••210."

---

## 13. Worker screens

**Worker navigation:** bottom tabs **Home**, **Earnings**, **Kaam**, **Profile** (`house`,
`wallet`, `clock-counter-clockwise`, `user`), same style as the hirer tabs. Hidden on the offer,
navigation, code and work screens (W4-W8). Profile holds: photo and "Aadhaar verified" tag,
switch to hiring mode, services, InstantPass, payout account, police certificate, language,
"Ring in silent mode", help.

### W1. Join (first time)

Four short steps, one per screen, like the prototype: a back arrow, a 4-part progress bar (orange
for done and current, grey for the rest) and "2 of 4" on the right. A language toggle (हिंदी /
English, and the other app languages in a menu) sits on step 1 and changes the whole app at once.
Each screen has one heading, one line under it, and one main button at the bottom.

1. **Mobile number** (skip when already logged in): "Enter your mobile number" / "We'll send a code
   to check it." Field with +91 prefix, "Get code" → `POST /api/auth/otp/send`. The 4 code boxes
   fill themselves from the SMS (Android SMS Retriever / User Consent API with the `smart_auth`
   package; iOS `AutofillHints.oneTimeCode`), "Code read automatically" with a `check`. Button
   "Verify and continue" → `POST /api/auth/otp/verify`. The app never shows or logs the code.
2. **Your identity:** "Verify your identity" / "Hirers see verified workers first." Uses the
   existing KaamMilega KYC flow (Aadhaar as the client decided, PAN, bank account for payouts).
   Show the masked Aadhaar ("XXXX XXXX 4417") and a green "Verified · Ramesh Kumar" line with
   `seal-check` once done, and the privacy line with `lock-simple`: "Your Aadhaar details are
   encrypted and used only for verification."
3. **Your services:** "What work do you do?" / "Pick all that apply. You can change this later."
   A 2-column list of the services from `GET /services` (icon, name, regional name); selected
   cards get an orange border, `#FFF4EC` fill and the fill-weight icon in orange. Up to 5.
4. **Your photo:** "Take a selfie" / "Customers see this photo when you accept their booking."
   Front camera preview in a circle, tip "Face the light. No cap or sunglasses.", button "Take
   photo", then "Use this photo" / "Retake". Uploaded as the profile photo.

Then **"Get InstantPass"** (W2), and after paying, W3. The police certificate is optional and
lives in Profile ("Get the Police checked badge"): upload photo or PDF → `POST /api/files/upload`
→ `POST /api/police-verification` with the date printed on it.

### W2. InstantPass

Card (navy surface, white text, one orange line): "InstantPass ₹99", "10 kaam credits",
"Valid for 90 days", "Refund if unused within 24 hours". Coupon field (optional). Two buttons: "Pay
₹99 from wallet" (if balance allows) and "Pay with UPI / card" (Razorpay). After paying: credits
meter "7 of 10 kaam left", expiry date. When credits run out: "Buy a new pass to keep getting kaam".

### W3. Worker home (go free)

- **Header:** the worker's photo (or initial), "Namaste, Ramesh" (h2), "4.8 · Andheri" with a star
  under it, bell icon button on the right.
- **Big status card** (the main thing on the screen):
  - Off: white card, "You're not taking kaam" with "ऑनलाइन जाएँ और काम पाएँ" under it, and a full
    width navy button with `power` (bold): "Go free for kaam". Above the button, the service
    chips to choose which service to be free for (the one sent as `skill`).
  - On: navy card, white text, a small green status mark (a static filled circle, never
    blinking), "You're free for kaam" / "We'll ring you for kaam near you. You can lock your
    phone." and a switch to go off. The foreground notification starts.
- **Today row:** three columns split by hairlines: "Today ₹520", "Kaam 3", "Rating 4.8".
- **Pass row:** "InstantPass · 7 of 10 kaam left · till 3 Mar" with a thin progress bar; tap opens
  W2. Orange text when 2 or fewer are left.
- **Open kaam nearby** (`/candidate/feed`), each row: icon, service, area, distance, "₹149/hr",
  "Accept". Empty: "No open kaam nearby right now. Stay free and we'll ring you."
- **Your services** chips at the bottom (edit in Profile).
- Errors on going free: `PASS_REQUIRED` / `PASS_QUOTA_EXHAUSTED` → W2;
  `INSTANT_ALREADY_ON_GIG` → open the active kaam; `INSTANT_SERVICE_UNKNOWN` → refresh services.

### W4. New kaam offer (most important worker screen)

Opens from whichever comes first: the `instant_job_offer` push (full-screen on a locked Android
phone, section 8.1), the WebSocket notification, or `current_offer` in the status check (in-app
poll every 4 s, foreground service every 15 s). Always confirm with `/candidate/status` before
enabling Accept; if `current_offer` is null or a different id, show "This offer has ended". Keep the screen on (`wakelock_plus`), loop the ring and vibration until the worker
acts or time runs out (stop sound after 20 s, keep vibration light).

Layout (top to bottom):
- Countdown ring (160 dp) with the seconds left in the middle (display), ring orange, shrinking.
  Duration = `offer_expires_at - serverNow` (keep a server time offset from the `Date` response
  header so wrong phone clocks don't break it).
- Header line: `bell-ringing` + "New kaam for you" with the seconds left on the right.
- Service icon and name (h1).
- **"You earn about ₹298"** in display size, green: `pay_rate` × `duration_hours`, with "₹149 per
  hour · about 2 hours" under it. The real amount follows the time worked.
- Area and distance: "Andheri East, 2.1 km away" (+ "about 7 min" if known).
- Small static map with the area (exact address only after accepting).
- Bottom: "Decline" (outline, red text, 1/3 width) and "Accept" (green filled, 2/3 width, 60 dp
  tall). Accept must not be tappable by accident in the first 400 ms (ignore taps while the
  screen slides in).
- Accept → `claim` → go to W5. `GIG_UNAVAILABLE`: "Taken by another worker" and close.
- Decline → `decline` → close. Time out → "Offer passed to the next worker", close after 2 s.

### W5. Go to the customer

- Map: worker's own position from phone GPS (section 7.4a), home pin, road line from
  `worker_eta.polyline` trimmed as they ride, camera fits both.
- Sheet: customer first name, address with flat/landmark (big, selectable), notes, "Navigate"
  (primary, opens Google Maps), call and chat.
- ETA "7 min to the customer" from `worker_eta`.
- "I've arrived" (orange) → W6. (No API for arrival yet; it's just the next screen.)
- Foreground service sends location as in section 9.1 (every 8-30 s while travelling).

### W6. Enter start code

Title "Ask the customer for the start code". 4 code boxes + a large custom number pad (digits 64
dp, no system keyboard, so it works the same on every phone). Auto-submit on the 4th digit →
`start`. Wrong: shake, "Wrong code. Ask the customer again." After `429`: "Too many tries. Wait a
few minutes." Keep typed digits if the network drops; retry when back.

### W7. Working

Timer (from `started_at`), "Earning ₹149 so far" (estimate), customer row with call/chat, "Work
done" (orange) → end code screen (same as W6, title "Ask the customer for the finish code") →
`complete`.

### W8. Paid

`CLOSED`: check animation, "₹186.25 added to your earnings", time worked, "Go free again"
(primary) and "Done". `COMPLETED` (hirer short): "Kaam done. You'll be paid as soon as the
customer pays." The push `instant_job_paid` updates it later.

### W9. Earnings

Earnings tab, heading "Earnings" with "आपकी कमाई" under it:

- **Balance card:** "Wallet balance ₹2,840" (display) and "Withdraw to bank" (`bank` icon;
  normal wallet withdraw rules, `POST /api/wallet/withdraw`).
- **This week:** total ("₹3,120") and 7 day bars (M T W T F S S), navy, today's bar orange, bar
  height relative to the best day, tap a bar to see that day's amount. Built from wallet
  transactions of the last 7 days (Instant payments only).
- **Recent payouts:** the last 3 paid kaam (service, customer first name and day, "+₹186.25").
- Rating average and recent comments once gap G6 exists.

Kaam tab ("Kaam history" with "पिछले काम" under it): every paid kaam with icon, service, customer
first name and date, amount and the stars received.

---

## 14. Shared screens

- **Wallet top-up sheet:** amount chips (₹200, ₹500, ₹1000, custom), prefilled with what's
  needed, "Add ₹500" → Razorpay → verify → back to where the user came from.
- **Help sheet:** call support, chat with support, report a problem with this booking (`POST
  /api/wallet/disputes` for payment issues). Always reachable from live screens.
- **Chat:** existing chat screens, opened with the other person's id.
- **Permissions screens:** location (9.4), notifications (Android 13+ `POST_NOTIFICATIONS`,
  explain first: "So you don't miss your booking updates" / "So we can ring you for new kaam"),
  full-screen intent (worker only).

---

## 15. Errors and what to show

Translate in the app by `code`. Status: `400` coded errors, `402` pass, `404` not found, `409`
conflicts, `429` too many, `503` maps.

| Code | Show | Action |
|---|---|---|
| `INSTANT_AREA_NOT_SERVED` | Instant Milega isn't in this area yet | not-served screen |
| `INSTANT_SERVICE_UNKNOWN` | This service isn't available right now | refresh services |
| `INSTANT_WALLET_LOW` | Add money to your wallet first: one hour is ₹X | top-up |
| `INSTANT_OPEN_JOB_EXISTS` | You already have a booking going on | open it |
| `INSTANT_OFFER_GONE` | This offer has ended | close offer |
| `GIG_UNAVAILABLE` | Taken by another worker or expired | close offer |
| `INSTANT_ALREADY_ON_GIG` | Finish your current kaam first | open active kaam |
| `INSTANT_JOB_SELF_CLAIM` | You can't take your own booking | close |
| `INSTANT_CODE_WRONG` | Wrong code. Ask again | shake, clear |
| `INSTANT_NOT_STARTED` | Start the kaam with the start code first | go to start code |
| `INSTANT_JOB_NOT_FOUND` / `INSTANT_JOB_FORBIDDEN` | This booking isn't available | go home, refresh |
| `INSTANT_JOB_NOT_COMPLETED` | Already paid or not finished | refresh |
| `INSTANT_JOB_WRONG_STATE` | This booking has moved on | refresh the job |
| `INSTANT_RATING_NOT_ALLOWED` | (silent) | close rating |
| `INSTANT_RATING_INVALID` | Pick 1 to 5 stars | - |
| `INSTANT_LOCATION_INVALID` | We couldn't read this location | pick again |
| `INSTANT_SKILL_REQUIRED` | Pick a service | - |
| `INSTANT_JOB_INVALID` | Check the booking details | - |
| `WALLET_INSUFFICIENT` | Still short by ₹X | top-up |
| `PASS_REQUIRED` | Get InstantPass to take kaam | pass screen |
| `PASS_QUOTA_EXHAUSTED` | Your pass has no kaam left | pass screen |
| `PASS_ALREADY_ACTIVE` | You already have an active pass | refresh |
| `PASS_USED` / `PASS_REFUND_WINDOW_CLOSED` | (refund flows, via support) | - |
| `TOO_MANY_REQUESTS` (429) | Too many tries. Wait a few minutes | disable button 60 s |
| `NETWORK` | No internet. We'll keep trying | banner, auto-retry reads |
| 503 on maps | (no message) | plain address field |

Error copy never blames the user and always says what to do next.

---

## 16. Rate limits

| What | Limit | App behaviour |
|---|---|---|
| Radar | 20/min, 500/day per user | poll every 30 s max |
| Start / complete code | 10 tries per 10 min | lock the pad after a 429 |
| Decline | 30 per 10 min | - |
| Maps autocomplete | 60/min | 300 ms debounce, 3 letters |
| Place, geocode, reverse | 30/min | debounce camera idle 400 ms |
| Route | 20/min, 1500/day | only when needed |
| Other writes | 300/min | - |

---

## 17. Languages and words

- Languages: English, Hindi, Marathi, Gujarati, Bengali. Every string comes from ARB files; no
  text in widgets. Test Hindi and Marathi first (Mumbai, Pune).
- Send `Accept-Language` and `lang` on maps calls so addresses come back in the user's language
  when Google has them.
- Numbers and money with `intl` (`NumberFormat.currency(locale: 'en_IN', symbol: '₹')`), Indian
  grouping (₹1,25,000).
- Words: booking (hirer), kaam (worker), never "gig". Keep strings short; Hindi is ~30% longer
  than English, so design for that width.
- Use plain, friendly words. "Start code", not "OTP". "Worker", not "partner" or "provider".

---

## 18. Performance rules

- 60 fps on a ₹8,000 Android phone (2 GB RAM). Test on one.
- `const` constructors everywhere possible; split big `build` methods into small widgets.
- Watch narrow state with `select`; the timer and the ETA live in their own small widgets so only
  they rebuild.
- `RepaintBoundary` around the map, the countdown ring and the timer.
- Images: `cached_network_image` with `memCacheWidth` set to the displayed size × DPR. Serve
  WebP from the CDN.
- Precompile SVGs (5.3). Pre-warm markers and shaders (`flutter run --profile`, check jank).
- JSON parsing of lists in an isolate. Paginate history (20 per page).
- Start-up: don't block the first frame on network; show the cached services and last screen.
- App size: no unused packages; split per ABI for Play (`--split-per-abi` / App Bundle).

---

## 19. Accessibility

- Touch targets ≥ 48 dp (most buttons in this feature are 52-64 dp).
- Contrast: navy on white and white on navy/orange pass AA; never orange text on white for small
  text (use navy).
- `Semantics` labels on icon buttons ("Call worker", "Chat", "Re-centre map"), on code boxes
  ("Start code 4 8 2 1"), on the countdown ("38 seconds left to accept").
- Don't rely on colour alone: status pills have text, wrong code has a message, not just red.
- Support text scale to 1.3x; screen reader order: ETA → worker → code → actions.
- Respect reduced motion (6.2).

---

## 20. Offline and bad network

- Show a thin banner "No internet. Trying again…" at the top; keep the last data on screen.
- Cache the active job and the services list on disk; on launch show them instantly, then refresh.
- Codes typed by the worker are kept until sent successfully.
- Hirer's start/end codes stay visible even offline (they're in the cached job).
- After reconnect: re-fetch active job, status and wallet; reconnect WebSocket.
- Never show a payment as done until the server confirms.

---

## 21. Security

- JWT in `flutter_secure_storage`; never log it. Clear on logout and 401.
- No server key, no Razorpay secret, no admin endpoints in the app.
- Phone numbers: show the full number only after accepting (the server already controls this).
- Pin TLS only if the backend team agrees (certificate rotation risk); at least block cleartext
  (`android:usesCleartextTraffic="false"` in release).
- Obfuscate release builds (`--obfuscate --split-debug-info`).
- Don't store location history on the phone.

---

## 22. Backend gaps (ask before building)

Design for these, but build only once the backend has them. Tell the backend team which you need
first.

| # | Gap | Why the app needs it | Until then |
|---|---|---|---|
| G1 | Built on `feat/instant-live-tracking` (live once deployed): `worker_location {lat, lng, updated_at}` on the hirer's active job while `ACCEPTED` | moving scooter | - |
| G2 | Built on `feat/instant-live-tracking` (live once deployed): `polyline` in `POST /api/maps/route` and `worker_eta` | road line | - |
| G3 | worker avatar, rating and police badge on the hirer's active job | worker card | name and first letter only |
| G4 | cancel after a worker accepts, with a cancellation fee (client: ₹10-20) | real-world changes of plan | "Contact help" |
| G5 | `GET /instant-work/recruiter/history` and `/candidate/history` | My bookings, Kaam done | wallet transactions |
| G6 | worker's own ratings and comments endpoint | earnings screen | rating from radar only |
| G7 | cash payment (client: 3 kaam per pass via cash vs 10 via wallet) | cash users | wallet only |
| G8 | schedule for later | booking for tomorrow | book now only |
| G9 | repeat booking | "Book again" | prefill the form from the last booking |
| G10 | more than one worker per booking | parties, deep cleaning | one worker |
| G11 | worker "arrived" event | hirer sees "Worker has arrived" | ETA ≤ 1 min shows "Arriving now" |
| G12 | pass refund request from the app | unused pass refund | via support |
| G13 | SOS / emergency button with location share | worker and hirer safety | call support |
| G15 | Built on `feat/instant-live-tracking` (live once deployed): `job_id` / `offer_expires_at` in push data; offers data-only on Android once `ENABLE_INSTANT_OFFER_RING` is on, high priority, expire at the deadline; iOS time-sensitive; updates on `instant_updates` | ringing full-screen offer | - |
| G14 | `GET /instant-work/jobs/{id}` for either side, any status | exact paid amount and ending after the active job turns `null` | rules in section 11 |

---

## 23. Testing checklist

Unit and widget tests:
- `estimateBill` matches the server examples (40 min, 1 h 10, 1 h 35, 13 h → 12 h).
- `ApiError.from` maps every code in section 15.
- `MarkerAnimator` shortest-turn bearing (350° → 10° turns +20°, not −340°); no turn under 8 m.
- Polyline decode of Google's sample `` _p~iF~ps|U_ulLnnqC_mqNvxq`@ `` gives (38.5,-120.2),
  (40.7,-120.95), (43.252,-126.453); trimming never moves backwards along the line; snapping
  only within 30 m.
- Countdown uses server time offset.
- Golden tests of each live sheet state in English and Hindi, at text scale 1.0 and 1.3.

End-to-end with two phones (one hirer, one worker) on staging:
1. Book with a low wallet: top-up message with the right amount; top up; book.
2. Two workers free nearby: first gets the offer, declines; second gets it within seconds.
3. Let an offer run out: it moves to the next worker after 60 s.
4. With `ENABLE_INSTANT_OFFER_RING` on and the phone on silent, locked, app swiped away: the offer
   rings full-screen within 2 s of the push (Android);
   iOS shows a time-sensitive alert. With mobile data off at that moment and back on after 70 s:
   no ring (the offer had ended), no ghost offer screen.
5. Accept: hirer sees worker card and start code at once; scooter, road line and ETA appear with
   the worker's first ping. Ride 1 km: the scooter glides along the road, the line shortens, the
   ETA updates each minute. Turn the worker's data off for 2 min: scooter fades, "Waiting for the
   worker's location" shows; back on: it continues.
6. Wrong start code: shake + message; 11th try in 10 minutes is refused.
7. Start, wait 70 min (or use a staging clock), complete: bill matches the rule.
8. Finish with a short wallet: "Top up and pay" appears; paying closes it; worker gets paid push.
9. Rate; worker's rating changes on radar.
10. Booking outside Mumbai/Pune: not-served screen; waitlist saves.
11. Worker without pass tries to go free: pass screen; buy via wallet and Razorpay test mode.
12. Turn data off and on at every step: nothing lost, codes kept.
13. Maps disabled on staging (`config.enabled=false`): plain address field, booking works.
14. Repeat 1-9 in Hindi and Marathi.
15. Battery test: worker free for 2 hours with screen off; pings keep arriving
    (`last_ping_at` in status).

---

## 24. Release checklist

- [ ] Android Maps key has debug **and** Play App Signing release SHA-1; iOS key has bundle id.
- [ ] Firebase files per flavor; FCM tested in release builds.
- [ ] Notification channels created; full-screen intent permission flow works on Android 14+.
- [ ] Foreground service type `location` declared; Play Console background-location /
      foreground-service declarations filled in with a video.
- [ ] iOS: Background Modes (location, remote notifications), time-sensitive notifications,
      usage strings in all 5 languages.
- [ ] Razorpay live key comes from the server (`key_id`), never hard-coded.
- [ ] All strings translated; no "gig" anywhere (search the ARB files).
- [ ] Release build obfuscated; cleartext blocked.
- [ ] Tested on a low-end Android phone and an older iPhone.
- [ ] Crash reporting on (Firebase Crashlytics) with no personal data in logs.
