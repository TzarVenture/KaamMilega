package config

import (
	"log"
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	Port      string
	JWTSecret string
	MongoURI  string
	// PostgresURI is the Supabase Postgres connection string (DATABASE_URI). Empty = Postgres off.
	PostgresURI string
	DBName      string
	Host        string
	Environment string
	FSPath      string // Physical directory for file uploads
	// JobAlertsEnabled turns on the daily job-alert emails (JOB_ALERTS_ENABLED=true). Off by
	// default so a dev or staging server never emails real users by accident.
	JobAlertsEnabled bool
	// RecruiterDigestEnabled turns on the employers' daily summary email
	// (RECRUITER_DIGEST_ENABLED=true). Off by default for the same reason.
	RecruiterDigestEnabled bool
	// JobStaleEnabled turns on asking employers about jobs open 30+ days and pausing them a
	// week later if they don't answer (JOB_STALE_ENABLED=true). Off by default for the same reason.
	JobStaleEnabled bool
	// Launch switches, off unless "true" (like NEXT_PUBLIC_ENABLE_INSTANT_MILEGA on the website):
	// ENABLE_VIDEO_POSTS lets members put a video on a post, ENABLE_STORIES turns on stories.
	// Both are read at start-up, so a change needs a backend restart.
	VideoPostsEnabled bool
	StoriesEnabled    bool
	// ENABLE_INSTANT_OFFER_RING sends Instant Milega kaam offers to Android as data-only pushes,
	// which the app rings full screen itself. Only turn it on once the app build that handles
	// them is live: an older app shows nothing for a data-only push. Off: offers are normal
	// alerts like the other booking updates.
	InstantOfferRingEnabled bool
	// InstantLiveEnabled (ENABLE_INSTANT_LIVE_UPDATES) sends the hirer's Android phones the data-only
	// live tracker updates. Off until an app build that shows them is live.
	InstantLiveEnabled bool
	// InstantKYCOptional is INSTANT_KYC_REQUIRED=false (default true): worker KYC reasons are
	// reported but do not stop going online or accepting kaam. Only for the app team's test server,
	// never live.
	InstantKYCOptional bool
	// Google Maps (address search, routes and arrival times) through GOOGLE_MAPS_SERVER_KEY.
	// MAPS_ENABLED=true turns it on; MAPS_DAILY_LIMIT caps Google calls a day (a bill guard).
	MapsEnabled         bool
	GoogleMapsServerKey string
	MapsDailyLimit      int
	FSURL               string // URL path prefix for file access
	// Media storage: STORAGE_DRIVER=r2 keeps uploads on Cloudflare R2, anything else on local disk
	StorageDriver     string
	R2AccountID       string
	R2AccessKeyID     string
	R2SecretAccessKey string
	R2PublicBucket    string
	R2PrivateBucket   string
	R2PublicBaseURL   string
	// Clears a deleted public file from Cloudflare's cache (storage/purge.go)
	CloudflareZoneID     string
	CloudflarePurgeToken string
	// Video checking and converting: where ffmpeg and ffprobe are (default: found on PATH), and
	// how many videos are worked on at once
	FFmpegPath            string
	FFprobePath           string
	VideoWorkers          int
	SMTPHost              string
	SMTPPort              string
	SMTPUsername          string
	SMTPPassword          string
	SMTPFromEmail         string
	SMTPFromName          string
	SMTPReplyTo           string // replies to any email go here (SMTP_REPLY_TO, default SupportEmail)
	SupportEmail          string // the help address users see and write to (SUPPORT_EMAIL)
	InfoEmail             string // general contact shown in email footers (INFO_EMAIL)
	BillingEmail          string // withdrawal and refund requests for the accounts team (BILLING_EMAIL)
	SafetyEmail           string // SOS and booking-report alerts (SAFETY_EMAIL, else SUPPORT_ALERT_EMAIL); empty = no email
	AdsEmail              string // recruiter ad sales leads (ADS_EMAIL, default InfoEmail)
	SupportAlertEmail     string // old name for SAFETY_EMAIL: still read as its default
	SupportPhone          string // shown with 112 on an SOS; empty = only 112
	RazorpayKeyID         string
	RazorpayKeySecret     string
	RazorpayWebhookSecret string
	// Push notifications (Firebase Cloud Messaging). The service-account key is a server secret:
	// give it as a file path (FIREBASE_CREDENTIALS_FILE) or the JSON itself, raw or base64
	// (FIREBASE_CREDENTIALS_JSON). Without either, push is off and everything else works as before.
	FirebaseProjectID       string
	FirebaseCredentialsFile string
	FirebaseCredentialsJSON string
	// FrontendURL is the website origin used for links inside push notifications
	FrontendURL string
}

// LoadConfig loads configuration from environment variables
func LoadConfig() (*Config, error) {
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found")
	} else {
		log.Println("Loaded .env file successfully")
	}
	mail := loadEmailAddresses()

	return &Config{
		Port:                    getEnv("PORT", "8080"),
		JWTSecret:               getEnv("JWT_SECRET", "secret"),
		MongoURI:                getEnv("MONGO_URI", "mongodb://localhost:27017"),
		PostgresURI:             getEnv("DATABASE_URI", ""),
		DBName:                  getEnv("DB_NAME", "km-backend"),
		Environment:             getEnv("ENVIRONMENT", "development"),
		JobAlertsEnabled:        getEnv("JOB_ALERTS_ENABLED", "false") == "true",
		RecruiterDigestEnabled:  getEnv("RECRUITER_DIGEST_ENABLED", "false") == "true",
		JobStaleEnabled:         getEnv("JOB_STALE_ENABLED", "false") == "true",
		VideoPostsEnabled:       getEnv("ENABLE_VIDEO_POSTS", "false") == "true",
		StoriesEnabled:          getEnv("ENABLE_STORIES", "false") == "true",
		InstantOfferRingEnabled: getEnv("ENABLE_INSTANT_OFFER_RING", "false") == "true",
		InstantLiveEnabled:      getEnv("ENABLE_INSTANT_LIVE_UPDATES", "false") == "true",
		InstantKYCOptional:      getEnv("INSTANT_KYC_REQUIRED", "true") == "false",
		MapsEnabled:             getEnv("MAPS_ENABLED", "false") == "true",
		GoogleMapsServerKey:     getEnv("GOOGLE_MAPS_SERVER_KEY", ""),
		MapsDailyLimit:          positiveInt("MAPS_DAILY_LIMIT", 20000),
		FSPath:                  getEnv("FS_PATH", "./static/uploads"),
		FSURL:                   getEnv("FS_URL", "/api/files/uploads"),
		Host:                    getEnv("HOST", ""),
		StorageDriver:           getEnv("STORAGE_DRIVER", "local"),
		R2AccountID:             getEnv("R2_ACCOUNT_ID", ""),
		R2AccessKeyID:           getEnv("R2_ACCESS_KEY_ID", ""),
		R2SecretAccessKey:       getEnv("R2_SECRET_ACCESS_KEY", ""),
		R2PublicBucket:          getEnv("R2_PUBLIC_BUCKET", ""),
		R2PrivateBucket:         getEnv("R2_PRIVATE_BUCKET", ""),
		R2PublicBaseURL:         getEnv("R2_PUBLIC_BASE_URL", ""),
		CloudflareZoneID:        getEnv("CLOUDFLARE_ZONE_ID", ""),
		CloudflarePurgeToken:    getEnv("CLOUDFLARE_CACHE_PURGE_TOKEN", ""),
		FFmpegPath:              getEnv("FFMPEG_PATH", ""),
		FFprobePath:             getEnv("FFPROBE_PATH", ""),
		VideoWorkers:            videoWorkers(),
		SMTPHost:                getEnv("SMTP_HOST", "smtp-relay.brevo.com"),
		SMTPPort:                getEnv("SMTP_PORT", "587"),
		SMTPUsername:            getEnv("SMTP_USERNAME", getEnv("SMTP_USER", "")),
		SMTPPassword:            getEnv("SMTP_PASSWORD", getEnv("SMTP_PASS", "")),
		SMTPFromEmail:           getEnv("SMTP_FROM_EMAIL", "no-reply@kaammilega.com"),
		SMTPFromName:            orDefault("SMTP_FROM_NAME", DefaultFromName),
		SMTPReplyTo:             mail.replyTo,
		SupportEmail:            mail.support,
		InfoEmail:               mail.info,
		BillingEmail:            mail.billing,
		SafetyEmail:             mail.safety,
		AdsEmail:                mail.ads,
		SupportAlertEmail:       getEnv("SUPPORT_ALERT_EMAIL", ""),
		SupportPhone:            getEnv("SUPPORT_PHONE", ""),
		RazorpayKeyID:           getEnv("RAZORPAY_KEY_ID", ""),
		RazorpayKeySecret:       getEnv("RAZORPAY_KEY_SECRET", ""),
		RazorpayWebhookSecret:   getEnv("RAZORPAY_WEBHOOK_SECRET", ""),
		FirebaseProjectID:       getEnv("FIREBASE_PROJECT_ID", "kaammilega-7a667"),
		FirebaseCredentialsFile: getEnv("FIREBASE_CREDENTIALS_FILE", ""),
		FirebaseCredentialsJSON: getEnv("FIREBASE_CREDENTIALS_JSON", ""),
		FrontendURL:             getEnv("FRONTEND_URL", "https://kaammilega.com"),
	}, nil
}

// videoWorkers is VIDEO_WORKERS: videos converted at once (default 1; each uses about 2 CPU cores)
func videoWorkers() int {
	n, err := strconv.Atoi(getEnv("VIDEO_WORKERS", "1"))
	if err != nil || n < 1 {
		return 1
	}
	return min(n, 4)
}

// positiveInt reads a whole number above 0, or the fallback
func positiveInt(key string, fallback int) int {
	n, err := strconv.Atoi(getEnv(key, ""))
	if err != nil || n < 1 {
		return fallback
	}
	return n
}

func getEnv(key, fallback string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return fallback
}
