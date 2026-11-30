# Deployment Variables (Dokploy)

Every setting the two apps read, where it goes in Dokploy, and when to add it. Values that are
secrets are never written here: get them from their source (noted per row) and paste them straight
into Dokploy.

There are two different kinds:

| App | Kind | Dokploy screen | When it takes effect |
|---|---|---|---|
| **Frontend** (`km-frontend`) | **Build arguments** (`NEXT_PUBLIC_*`) | Environment → **Build-time Arguments** | Only after a **rebuild** (Deploy). A restart is not enough. |
| **Backend** (`km-backend`) | **Environment variables** | Environment → **Environment Variables** | After a **restart / redeploy** of the backend |

Format for both: one `NAME=value` per line, no quotes, no spaces around `=`.

---

## 1. Frontend build arguments

Everything in a `NEXT_PUBLIC_*` variable is visible to anyone who opens the site. **Never put a
secret here.** Each one also needs an `ARG`/`ENV` pair in `km-frontend/Dockerfile`; all of these
already have it.

| Variable | What it does | Value | If not set | Add when |
|---|---|---|---|---|
| `NEXT_PUBLIC_API_URL` | Backend address | `https://api.kaammilega.com` | `https://api.kaammilega.com` | Already set |
| `NEXT_PUBLIC_RAZORPAY_KEY_ID` | Razorpay **Key ID** (public, starts with `rzp_live_` or `rzp_test_`) | Razorpay dashboard → Settings → API Keys | Payments cannot start | Already set; must match the backend's `RAZORPAY_KEY_ID` |
| `NEXT_PUBLIC_ENABLE_INSTANT_MILEGA` | InstantMilega page, navbar link and home sections | `true` / `false` | Hidden | When the client approves the InstantMilega page going live |
| `NEXT_PUBLIC_ENABLE_VIDEO_POSTS` | "Add a video" button on the post composer | `true` / `false` | Hidden | Together with the backend's `ENABLE_VIDEO_POSTS=true` |
| `NEXT_PUBLIC_ENABLE_STORIES` | Stories bar on the feed and the admin "Story reports" page | `true` / `false` | Hidden | Together with the backend's `ENABLE_STORIES=true` |
| `NEXT_PUBLIC_ENABLE_DARK_MODE` | Light/dark theme switch | `true` / `false` | Hidden | When dark mode should go live |
| `NEXT_PUBLIC_ENABLE_I18N` | Language switcher (हिन्दी, मराठी, ગુજરાતી, বাংলা, English) | `true` / `false` | Off: everyone sees English | After the translations are reviewed by people who read each language |
| `NEXT_PUBLIC_ENABLE_INFO_PAGES` | Footer links to FAQs, policies, About, How we work, Support, Career | `true` / `false` | Shown greyed out, can't be clicked | When the client sends contact details, legal text and terms |
| `NEXT_PUBLIC_PLAY_STORE_URL` | Google Play link of the app | `https://play.google.com/store/apps/details?id=<app id>` | Badges say "Coming soon" | When the Android app is published |
| `NEXT_PUBLIC_APP_STORE_URL` | App Store link of the app | `https://apps.apple.com/in/app/<name>/id<number>` | Badges say "Coming soon" | When the iOS app is published |

How to check after a rebuild:
- InstantMilega: "InstantMilega™" appears in the navbar and `/instant-milega` opens.
- Video posts: a video camera button appears next to the photo button when writing a post.
- Stories: a row of story circles ("Your story") appears at the top of the feed.
- Dark mode: a sun/moon button appears in the navbar.
- Languages: a language menu ("English ▾") appears in the navbar; choosing हिन्दी changes the page.
- Store links: on `/instant-milega` and in the footer the badges become links, "Coming soon"
  disappears, a QR code appears on desktop, and `/get-app` opened on a phone goes to the store.

Copy-paste block (fill the values, delete lines you do not want yet):
```
NEXT_PUBLIC_API_URL=https://api.kaammilega.com
NEXT_PUBLIC_RAZORPAY_KEY_ID=
NEXT_PUBLIC_ENABLE_INSTANT_MILEGA=false
NEXT_PUBLIC_ENABLE_VIDEO_POSTS=false
NEXT_PUBLIC_ENABLE_STORIES=false
NEXT_PUBLIC_ENABLE_DARK_MODE=false
NEXT_PUBLIC_ENABLE_I18N=false
NEXT_PUBLIC_ENABLE_INFO_PAGES=false
NEXT_PUBLIC_PLAY_STORE_URL=
NEXT_PUBLIC_APP_STORE_URL=
```

---

## 2. Backend environment variables

Read in `km-backend/internal/config/config.go`. 🔒 = secret: only in Dokploy, never in Git, chat or
screenshots.

### Required on the live server

| Variable | What it does | Live value | Default if missing |
|---|---|---|---|
| `ENVIRONMENT` | Production behaviour. **Must be `production`**: otherwise sign-in OTP codes are written to the logs and login cookies are sent without the secure flag | `production` | `development` ⚠️ |
| `PORT` | Port the API listens on (the image exposes 8000) | `8000` | `8080` ⚠️ does not match the image |
| 🔒 `JWT_SECRET` | Signs login tokens. A long random string; changing it signs everyone out | 64+ random characters (e.g. `openssl rand -hex 32`) | `secret` ⚠️ insecure |
| 🔒 `MONGO_URI` | MongoDB connection string | From your MongoDB server / Atlas | `mongodb://localhost:27017` |
| `DB_NAME` | Database name | The live database name | `km-backend` |
| 🔒 `DATABASE_URI` | Supabase Postgres connection the server uses (money, events, sessions, Instant). Signs in as the limited `km_app` user (`km_app.<project ref>` through the pooler) | Copy from your local `km-backend/.env` | none: the server won't start |
| 🔒 `DATABASE_ADMIN_URI` | Same database as the `postgres` admin user. Only for Atlas migrations and Postgres tests, not the server | The old `postgres` connection string | none (only needed where you run migrations) |
| `FRONTEND_URL` | Website address used in push notification links | `https://kaammilega.com` | `https://kaammilega.com` |

### Email (Brevo SMTP): OTP emails, receipts, job alerts

| Variable | What it does | Value | Default |
|---|---|---|---|
| `SMTP_HOST` | Mail server | `smtp-relay.brevo.com` | `smtp-relay.brevo.com` |
| `SMTP_PORT` | Mail port | `587` | `587` |
| 🔒 `SMTP_USERNAME` | Brevo SMTP login (older name `SMTP_USER` also works) | Brevo → SMTP & API → SMTP | empty: no email |
| 🔒 `SMTP_PASSWORD` | Brevo SMTP key (older name `SMTP_PASS` also works) | Brevo → SMTP & API → SMTP | empty: no email |
| `SMTP_FROM_EMAIL` | Sender address (must be verified in Brevo) | `no-reply@kaammilega.com` | `no-reply@kaammilega.com` |
| `SMTP_FROM_NAME` | Sender name | `KaamMilega` | `KaamMilega Verification` |
| `JOB_ALERTS_ENABLED` | Daily job-alert emails to users. Keep `false` on test/staging so real users are never emailed by accident | `true` on live only | `false` |

### Media storage (Cloudflare R2): photos, logos, resumes, documents, chat files

| Variable | What it does | Value | Default |
|---|---|---|---|
| `STORAGE_DRIVER` | Where uploads are kept. `r2` on the live server; anything else keeps files on the server's disk (development only) | `r2` | `local` ⚠️ files lost on redeploy |
| `R2_ACCOUNT_ID` | Cloudflare account ID | Cloudflare → R2 → Overview (right side) | empty |
| 🔒 `R2_ACCESS_KEY_ID` | R2 API token Access Key ID (Object Read & Write on both buckets) | Cloudflare → R2 → Manage API tokens | empty |
| 🔒 `R2_SECRET_ACCESS_KEY` | R2 API token Secret Access Key (shown once) | Cloudflare → R2 → Manage API tokens | empty |
| `R2_PUBLIC_BUCKET` | Bucket for public media (profile photos, covers, company logos, event images) | `kaammilega-public` | empty |
| `R2_PRIVATE_BUCKET` | Bucket for private files (resumes, verification and KYC documents, chat files). Never connect a domain to it | `kaammilega-private` | empty |
| `R2_PUBLIC_BASE_URL` | Domain connected to the public bucket | `https://cdn.kaammilega.com` | empty |
| `CLOUDFLARE_ZONE_ID` | Zone ID of the CDN domain (Cloudflare dashboard, domain Overview page, right column). Used to clear a deleted file from the CDN cache | `0123abcd...` | empty |
| `CLOUDFLARE_CACHE_PURGE_TOKEN` | API token with only the Zone > Cache Purge permission for that zone. Without it, a deleted public file stays reachable from the CDN cache | secret | empty |

With `STORAGE_DRIVER=r2` the backend refuses to start if any R2 value is missing, so a typo shows up at deploy time rather than as broken uploads.

### Video posts and stories (launch switches and ffmpeg)

Both features are off on the server until switched on. Turn each on together with its website switch (section 1); a backend change needs only a restart, a website change needs a rebuild.

| Variable | What it does | Value | Default |
|---|---|---|---|
| `ENABLE_VIDEO_POSTS` | Lets members upload a video for a post | `true` / `false` | `false`: video uploads refused |
| `ENABLE_STORIES` | Turns on the stories API (share, view, reply, report, admin review) and story uploads | `true` / `false` | `false`: stories API not available |


Every uploaded video is checked on the server with ffprobe (its real length and size), and videos browsers can't play (iPhone HEVC, WebM) are converted to MP4 with ffmpeg. The backend Docker image installs both. Without them the backend still starts, but every video upload fails with "Videos can't be prepared right now". Converting uses about 2 CPU cores per video while it runs.

| Variable | What it does | Value | Default |
|---|---|---|---|
| `FFMPEG_PATH` | Where ffmpeg is, if it isn't on the PATH | `/usr/bin/ffmpeg` | found on the PATH |
| `FFPROBE_PATH` | Where ffprobe is, if it isn't on the PATH | `/usr/bin/ffprobe` | found on the PATH |
| `VIDEO_WORKERS` | How many videos are checked or converted at once (1 to 4). Raise it only on a server with spare CPU | `1` | `1` |

### Google Maps (Instant Milega: address search, routes and arrival times)

Off until switched on. With it off, Instant Milega still works on straight-line distance and the
address is taken as typed. A change needs only a backend restart.

| Variable | What it does | Value | Default |
|---|---|---|---|
| `MAPS_ENABLED` | Turns on address search, place lookup, routes and drive times | `true` / `false` | `false`: maps endpoints answer "Maps aren't available right now" |
| 🔒 `GOOGLE_MAPS_SERVER_KEY` | The Google Cloud **server** key (Routes API, Places API (New), Geocoding API). Never put it in the website or the app | Copy from your local `km-backend/.env` | empty: maps stay off even with `MAPS_ENABLED=true` |
| `MAPS_DAILY_LIMIT` | Most Google calls the server makes in one day (India time), a guard against a surprise bill. Set Google Cloud quota caps and a budget alert as well | `20000` | `20000` |

How to check after a restart: `GET /api/maps/config` (signed in) answers `{"enabled": true}`, and
typing an address in Instant Milega's job form shows suggestions.

### Payments (Razorpay)

| Variable | What it does | Value | Default |
|---|---|---|---|
| `RAZORPAY_KEY_ID` | Razorpay Key ID (same as the frontend's `NEXT_PUBLIC_RAZORPAY_KEY_ID`) | Razorpay → Settings → API Keys | empty: payments off |
| 🔒 `RAZORPAY_KEY_SECRET` | Razorpay Key Secret; verifies payments | Razorpay → Settings → API Keys (shown once) | empty: payments off |
| 🔒 `RAZORPAY_WEBHOOK_SECRET` | Proves webhook calls really came from Razorpay | Any long random text, the same as in the Razorpay dashboard | empty: webhooks rejected, the 5-minute recovery job still confirms payments |

Use the `rzp_test_` pair on test servers and the `rzp_live_` pair only on the live server, and keep
the frontend and backend on the same pair.

**Webhook setup (do this once for test mode and once for live mode):**

1. In Razorpay, open Account & Settings, then Webhooks, then Add New Webhook.
2. Set the URL to `https://<your API domain>/api/webhooks/razorpay`. It must be public and use HTTPS, so it cannot point at localhost.
3. Generate a long random secret, paste it there, and set the same value as `RAZORPAY_WEBHOOK_SECRET` on the server.
4. Tick these events: `payment.authorized`, `payment.captured`, `order.paid`, `payment.failed`, `refund.failed`.
5. Restart the backend, then make one test payment and check the webhook shows as delivered in Razorpay.

### Push notifications (Firebase Cloud Messaging)

| Variable | What it does | Value | Default |
|---|---|---|---|
| `FIREBASE_PROJECT_ID` | Firebase project | `kaammilega-7a667` | `kaammilega-7a667` |
| 🔒 `FIREBASE_CREDENTIALS_JSON` | Service-account key. **Recommended for Dokploy**: the JSON file's content, base64-encoded on one line | See below | empty |
| `FIREBASE_CREDENTIALS_FILE` | Alternative: path to the key file inside the container (needs a mounted file) | e.g. `/run/secrets/firebase.json` | empty |

Set **one** of the two credentials variables. With neither, push is off and everything else works.
To make the base64 value on Windows (PowerShell), from the folder with the key file:
```
[Convert]::ToBase64String([IO.File]::ReadAllBytes("service-account.json")) | Set-Clipboard
```
Then paste into `FIREBASE_CREDENTIALS_JSON=`. Delete the key file from your computer afterwards.

### File uploads

| Variable | What it does | Value | Default |
|---|---|---|---|
| `FS_PATH` | Folder where uploaded files are saved | `./static/uploads` | `./static/uploads` |
| `FS_URL` | URL path the files are served from | `/api/files/uploads` | `/api/files/uploads` |

**Volume (important):** uploads are saved inside the container at `/root/static/uploads`. In Dokploy
→ backend → **Advanced → Volumes / Mounts**, add a persistent volume mounted at
`/root/static/uploads`, or every redeploy deletes all uploaded photos, resumes and documents.
(`docker-compose.yml` already does this with the `km-statics` volume.)

### Optional

| Variable | What it does | Value |
|---|---|---|
| `HOST` | Host shown in the Swagger API docs only | `api.kaammilega.com` |

### Copy-paste block (backend)
```
ENVIRONMENT=production
PORT=8000
JWT_SECRET=
MONGO_URI=
DB_NAME=
FRONTEND_URL=https://kaammilega.com
SMTP_HOST=smtp-relay.brevo.com
SMTP_PORT=587
SMTP_USERNAME=
SMTP_PASSWORD=
SMTP_FROM_EMAIL=no-reply@kaammilega.com
SMTP_FROM_NAME=KaamMilega
JOB_ALERTS_ENABLED=true
ENABLE_VIDEO_POSTS=false
ENABLE_STORIES=false
MAPS_ENABLED=false
GOOGLE_MAPS_SERVER_KEY=
MAPS_DAILY_LIMIT=20000
CLOUDFLARE_ZONE_ID=
CLOUDFLARE_CACHE_PURGE_TOKEN=
VIDEO_WORKERS=1
RAZORPAY_KEY_ID=
RAZORPAY_KEY_SECRET=
RAZORPAY_WEBHOOK_SECRET=
FIREBASE_PROJECT_ID=kaammilega-7a667
FIREBASE_CREDENTIALS_JSON=
FS_PATH=./static/uploads
FS_URL=/api/files/uploads
HOST=api.kaammilega.com
```

---

## 3. Settings that are *not* environment variables

- **SMS (OTP by text, Cell247):** API URL, key and sender name are stored in the database and edited
  in **Admin → Settings** (keys such as `CELL247_SMS_API_URL`). Nothing to add in Dokploy.
- **Allowed website origins (CORS):** fixed in `km-backend/internal/middleware/cors.go`
  (`kaammilega.com`, `www.kaammilega.com`, localhost). A new domain needs a code change.
- **Firebase web config and VAPID key:** public by design, in `km-frontend/src/lib/push/config.ts`.
- **Cloudflare R2 (`STORAGE_DRIVER`, `R2_*`):** listed in the backend `.env`, but the code does not
  read them yet; uploads still go to the volume above. They become real settings when R2 storage is
  built.

---

## 4. After changing anything

1. Frontend variable changed → **Deploy** the frontend (rebuild).
2. Backend variable changed → **Redeploy / restart** the backend.
3. Open the site, sign in with OTP, open a page that uses the changed feature.
4. Backend logs (Dokploy → Logs) should show no Firebase, SMTP or MongoDB errors at start.
   ("No .env file found" is normal on the server: the values come from Dokploy, not a file.)
