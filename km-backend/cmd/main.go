package main

import (
	"context"
	"fmt"
	"go.mongodb.org/mongo-driver/bson/primitive"
	common_api "km-backend/internal/common/api"
	"km-backend/internal/common/apperr"
	"km-backend/internal/config"
	"km-backend/internal/database"
	"km-backend/internal/features/account"
	"km-backend/internal/features/app_waitlist"
	"km-backend/internal/features/application"
	"km-backend/internal/features/chat"
	"km-backend/internal/features/city"
	"km-backend/internal/features/credential"
	"km-backend/internal/features/instant_work"
	"km-backend/internal/features/interview"
	"km-backend/internal/features/mentorship"
	"km-backend/internal/features/network"
	"km-backend/internal/features/notification"
	"km-backend/internal/features/policecheck"
	"km-backend/internal/features/policies"
	"km-backend/internal/features/promo"
	"km-backend/internal/features/push"
	"km-backend/internal/features/recruiterplan"
	"km-backend/internal/features/referral"
	"time"

	"km-backend/internal/features/ads"
	"km-backend/internal/features/adsales"
	"km-backend/internal/features/analytics"
	"km-backend/internal/features/company"
	"km-backend/internal/features/course"
	"km-backend/internal/features/event"
	"km-backend/internal/features/feed"
	"km-backend/internal/features/file"
	"km-backend/internal/features/job"
	"km-backend/internal/features/jobalert"
	"km-backend/internal/features/jobstale"
	"km-backend/internal/features/payment"
	"km-backend/internal/features/question"
	"km-backend/internal/features/recruiterdigest"
	"km-backend/internal/features/reminder"
	"km-backend/internal/features/setting"
	"km-backend/internal/features/skill"
	"km-backend/internal/features/sms"
	"km-backend/internal/features/staff"
	"km-backend/internal/features/story"
	"km-backend/internal/features/system"
	"km-backend/internal/features/testimonial"
	"km-backend/internal/features/user"
	"km-backend/internal/features/wallet"
	"km-backend/internal/storage"

	"km-backend/internal/logger"
	"km-backend/internal/maps"
	"km-backend/internal/middleware"
	"log"

	"km-backend/docs" // Import swagger docs

	"github.com/gofiber/fiber/v2"
	"go.uber.org/fx"
	"go.uber.org/fx/fxevent"
	"go.uber.org/zap"
)

// NewFiberServer creates a new Fiber app instance
func NewFiberServer(cfg *config.Config) *fiber.App {
	production := cfg.Environment == "production"
	app := fiber.New(fiber.Config{
		DisableStartupMessage: true,
		// Above file.MaxUploadSize (10 MB) so oversized uploads get a clear 413 from the handler
		BodyLimit: 12 << 20,
		ErrorHandler: func(c *fiber.Ctx, err error) error {
			code := fiber.StatusInternalServerError
			if e, ok := err.(*fiber.Error); ok {
				code = e.Code
			}
			body := apperr.Body(err)
			if _, ok := body["code"]; !ok {
				body["code"] = apperr.StatusCode(code)
			}
			// Server faults stay in the log; the person sees a plain message
			if code >= 500 && apperr.CodeOf(err) == "" {
				log.Printf("error: %s %s: %v", c.Method(), c.Path(), err)
				body["error"] = apperr.ServerErrorMessage
			}
			return c.Status(code).JSON(body)
		},
	})

	// Order matters: crash safety first, then the log, then the checks that can turn a request away
	app.Use(middleware.Recover())
	app.Use(middleware.RequestLog())
	app.Use(middleware.SecurityHeaders(production))
	app.Use(middleware.CORSMiddleware(production))
	app.Use(middleware.ClampPageSize())
	app.Use(middleware.RateLimits(cfg.JWTSecret))
	// Every JSON error response carries a "code" the website translates (internal/common/apperr)
	app.Use(apperr.Codes())

	return app
}

// AsRoute is a helper function to reduce boilerplate.
// It tags the constructor so Fx knows to add it to the "routes" group.
func AsRoute(f any) any {
	return fx.Annotate(
		f,
		fx.As(new(common_api.Route)),    // Cast to Interface
		fx.ResultTags(`group:"routes"`), // Add to Group
	)
}

// RegisterAllRoutes takes the group "routes" (slice of interfaces)
// and calls Setup() on each one.
func RegisterAllRoutes(app *fiber.App, routes []common_api.Route) {
	log.Printf("Registering %d routes...\n", len(routes))
	for i, route := range routes {
		log.Printf("Setting up route %d: %T\n", i+1, route)
		route.Setup(app)
	}
	log.Println("All routes registered successfully")
}

// RegisterAllRoutesWithAnnotation wraps RegisterAllRoutes with fx annotations
var RegisterAllRoutesWithAnnotation = fx.Annotate(
	RegisterAllRoutes,
	fx.ParamTags(``, `group:"routes"`),
)

// StartServer creates a lifecycle hook to start Fiber in a goroutine
// and shut it down when the app exits.
// StartServer now needs Config to know which port to listen on
func StartServer(lc fx.Lifecycle, app *fiber.App, cfg *config.Config) {
	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			go func() {
				port := fmt.Sprintf(":%s", cfg.Port)
				if err := app.Listen(port); err != nil {
					log.Fatalf("Server failed to start: %v", err)
				}
			}()
			return nil
		},
		OnStop: func(ctx context.Context) error {
			return app.Shutdown()
		},
	})
}

// @title           Microservice Demo API
// @version         1.0
// @description     This is a sample server using Fiber, Uber Fx, and GORM.
// @termsOfService  http://swagger.io/terms/

// @contact.name    API Support
// @contact.email   support@swagger.io

// @license.name    Apache 2.0
// @license.url     http://www.apache.org/licenses/LICENSE-2.0.html

// @BasePath        /
// newEmployerLookup lets job listings show whether the posting recruiter is verified
func newEmployerLookup(users user.UserRepository) job.EmployerLookup {
	return job.EmployerSource(func(ctx context.Context, ids []primitive.ObjectID) (map[primitive.ObjectID]job.Employer, error) {
		found, err := users.FindUsersByIDs(ctx, ids)
		if err != nil {
			return nil, err
		}
		out := make(map[primitive.ObjectID]job.Employer, len(found))
		for id, u := range found {
			out[id] = job.Employer{Verified: u.VerificationStatus == "verified", Logo: u.CompanyLogo, Company: u.CompanyName}
		}
		return out, nil
	})
}

// Job posts and new chats count against a recruiter's plan
func newJobPlanQuota(plans recruiterplan.Service) job.PlanQuota   { return plans }
func newChatPlanQuota(plans recruiterplan.Service) chat.PlanQuota { return plans }

// A chat message can reply to a story the sender can see
type storyQuoter struct {
	stories story.Service
	on      bool
}

func newStoryQuoter(stories story.Service, cfg *config.Config) chat.StoryQuoter {
	return storyQuoter{stories, cfg.StoriesEnabled}
}

func (q storyQuoter) QuoteStory(ctx context.Context, viewer, id primitive.ObjectID) (*chat.StoryQuote, error) {
	if !q.on {
		return nil, story.ErrNotFound
	}
	s, err := q.stories.Quote(ctx, viewer, id)
	if err != nil {
		return nil, err
	}
	return &chat.StoryQuote{ID: s.ID, OwnerID: s.OwnerID, MediaType: s.MediaType, ThumbURL: s.ThumbURL, Caption: s.Caption, ExpiresAt: s.ExpiresAt}, nil
}

func main() {
	fx.New(appOptions()).Run()
}

// appOptions is every provider, worker and route of the server. cmd/wiring_test.go checks that
// it fits together (no missing or circular dependency) without starting anything.
func appOptions() fx.Option {
	return fx.Options(
		fx.Provide(
			// Load Config
			config.LoadConfig,

			// Initialize Logger
			logger.NewLogger,

			// Initialize Fiber Server
			NewFiberServer,

			// Initialize Database
			database.NewDatabase,
			// Supabase Postgres holds money and purchases; every purchase is one Postgres transaction
			database.NewPgTransactor,
			func(t *database.PgTransactor) database.Transactor { return t },
			database.NewPostgres,
			payment.NewGateway,
			payment.NewRepository,
			payment.NewService,
			payment.NewController,
			AsRoute(payment.NewApi),

			// Media storage (Cloudflare R2, or local disk in development)
			storage.New,

			// repositories
			setting.NewSettingRepository,
			file.NewFileRepository,
			user.NewUserRepository,
			wallet.NewWalletRepository,
			skill.NewSkillRepository,
			job.NewJobRepository,
			fx.Annotate(
				application.NewApplicationRepository,
				fx.As(new(application.ApplicationRepository)),
				fx.As(new(job.ApplicationCounter)),
			),
			interview.NewInterviewRepository,
			city.NewCityRepository,
			city.NewAreaRepository,
			question.NewQuestionRepository,
			chat.NewRepository,
			network.NewNetworkRepository,
			event.NewEventRepository,
			mentorship.NewMentorshipRepository,
			course.NewCourseRepository,
			instant_work.NewInstantWorkRepository,
			instant_work.NewKYCRepository,
			notification.NewNotificationRepository,
			notification.NewNotificationHub,
			testimonial.NewTestimonialRepository,
			app_waitlist.NewRepository,
			account.NewRepository,
			credential.NewRepository,
			policecheck.NewRepository,
			recruiterplan.NewRepository,
			referral.NewRepository,
			promo.NewRepository,
			push.NewRepository,
			feed.NewFeedRepository,
			analytics.NewRepository,
			ads.NewRepository,
			adsales.NewRepository,
			policies.NewRepository,

			// Services
			notification.NewMailer,
			notification.NewNotificationService,
			push.NewService,
			push.NewController,
			setting.NewSettingService,
			file.NewFileService,
			sms.NewSMSService,
			user.NewUserService,
			wallet.NewWalletService,
			skill.NewSkillService,
			job.NewJobService,
			newEmployerLookup,
			application.NewApplicationService,
			interview.NewInterviewService,
			city.NewCityService,
			company.NewCompanyService,
			chat.NewHub,
			chat.NewService,
			network.NewNetworkService,
			event.NewEventService,
			question.NewQuestionService,
			mentorship.NewMentorshipService,
			course.NewCourseService,
			maps.NewService,
			instant_work.NewInstantWorkService,
			instant_work.NewKYCService,
			testimonial.NewTestimonialService,
			account.NewService,
			credential.NewService,
			policecheck.NewService,
			recruiterplan.NewService,
			referral.NewService,
			promo.NewService,
			newJobPlanQuota,
			newChatPlanQuota,
			newStoryQuoter,
			story.NewRepository,
			story.NewService,
			jobalert.NewService,
			recruiterdigest.NewService,
			jobstale.NewService,
			reminder.NewService,
			feed.NewFeedService,
			analytics.NewService,
			ads.NewService,
			adsales.NewService,
			policies.NewService,

			// controllers
			file.NewFileController,
			file.NewChunkedUploads,
			file.NewVideoProcessor,
			sms.NewSMSController,
			setting.NewSettingController,
			user.NewUserController,
			wallet.NewWalletController,
			skill.NewSkillController,
			job.NewJobController,
			job.NewViewStore,
			application.NewApplicationController,
			interview.NewInterviewController,
			city.NewCityController,
			company.NewCompanyController,
			question.NewQuestionController,
			chat.NewController,
			network.NewNetworkController,
			event.NewEventController,
			mentorship.NewMentorshipController,
			course.NewCourseController,
			instant_work.NewInstantWorkController,
			instant_work.NewKYCController,
			notification.NewNotificationController,
			testimonial.NewTestimonialController,
			app_waitlist.NewController,
			ads.NewController,
			adsales.NewController,
			policies.NewController,
			account.NewController,
			credential.NewController,
			policecheck.NewController,
			recruiterplan.NewController,
			promo.NewController,
			feed.NewFeedController,

			// routes
			AsRoute(file.NewFileApi),
			AsRoute(system.NewSwaggerApi),
			AsRoute(sms.NewSMSApi),
			AsRoute(setting.NewSettingApi),
			AsRoute(user.NewUserApi),
			AsRoute(user.NewTalentApi),
			AsRoute(user.NewPreferredAreasApi),
			AsRoute(wallet.NewWalletApi),
			AsRoute(skill.NewSkillApi),
			AsRoute(job.NewJobApi),
			AsRoute(application.NewApplicationApi),
			AsRoute(interview.NewInterviewApi),
			AsRoute(jobstale.NewApi),
			AsRoute(city.NewCityApi),
			AsRoute(company.NewCompanyApi),
			AsRoute(question.NewQuestionApi),
			AsRoute(chat.NewChatApi),
			AsRoute(story.NewApi),
			// Admin team: staff, roles and the audit log (GET /api/admin/audit-log)
			staff.NewRepository,
			AsRoute(staff.NewApi),
			// Staff sign-in, invites and the Staff page (phase A02)
			fx.Annotate(user.NewStaffAccounts, fx.As(new(staff.Accounts))),
			staff.NewAuth,
			AsRoute(staff.NewAuthApi),
			AsRoute(staff.NewManageApi),
			AsRoute(staff.NewRolesApi),
			AsRoute(staff.NewHomeApi),
			// Admin team inbox (alerts from the work queues), in place of member notifications
			AsRoute(staff.NewInboxApi),
			AsRoute(network.NewNetworkApi),
			AsRoute(event.NewEventApi),
			AsRoute(mentorship.NewMentorshipApi),
			AsRoute(course.NewCourseApi),
			AsRoute(instant_work.NewInstantWorkApi),
			AsRoute(instant_work.NewKYCApi),
			AsRoute(maps.NewApi),
			AsRoute(notification.NewNotificationApi),
			AsRoute(testimonial.NewTestimonialApi),
			AsRoute(app_waitlist.NewApi),
			AsRoute(ads.NewApi),
			AsRoute(adsales.NewApi),
			AsRoute(policies.NewApi),
			AsRoute(account.NewApi),
			AsRoute(credential.NewApi),
			AsRoute(policecheck.NewApi),
			AsRoute(recruiterplan.NewApi),
			AsRoute(referral.NewApi),
			AsRoute(promo.NewApi),
			AsRoute(push.NewApi),
			AsRoute(feed.NewFeedApi),
		),
		fx.WithLogger(func(log *zap.Logger) fxevent.Logger {
			return &fxevent.ZapLogger{Logger: log}
		}),
		fx.Invoke(
			// GET /health for uptime monitors (MongoDB and Postgres)
			RegisterHealth,
			// Every authenticated request checks the session version and account status
			func(repo user.UserRepository, cfg *config.Config) {
				middleware.SetSessionLoader(user.NewSessionLoader(repo))
				middleware.SecureCookies = cfg.Environment == "production"
			},
			// Every new notification also goes out as a push (browsers, Android, iOS)
			push.Install,
			// Every admin route checks the staff member's permissions and writes the audit log
			staff.Install,
			// Final account deletions after the grace period
			account.RegisterDeletionWorker,
			payment.RegisterWorker,
			mentorship.RegisterReleaseWorker,
			// Daily job-alert emails (settings.email_job_alerts)
			jobalert.RegisterWorker,
			recruiterdigest.RegisterWorker,
			jobstale.RegisterWorker,
			// Session, event and pass reminders
			reminder.RegisterWorker,
			// Instant Milega: moves one-at-a-time booking offers on every few seconds
			instant_work.RegisterOfferWorker,
			instant_work.InstallKYC,
			// Referral rewards: first payments, 30-day releases, aggregator groups
			referral.RegisterWorker,
			// Clears video uploads that were started but never finished
			file.RegisterUploadSweeper,
			file.RegisterVideoProcessor,
			// Deletes stories 24 hours after they were shared, files and all
			story.RegisterSweeper,
			// Register Routes & Start
			RegisterAllRoutesWithAnnotation,
			StartServer,
			func(cfg *config.Config) {
				log.Printf("[HOST]=%s", cfg.Host)
				docs.SwaggerInfo.Host = cfg.Host
			},
		),
	)
}

// RegisterHealth adds GET /health: a quick check of both databases for uptime monitors.
// It only says ok / down / off, never connection details.
func RegisterHealth(app *fiber.App, mongo *database.MongodbDB, pg *database.PostgresDB) {
	app.Get("/health", func(c *fiber.Ctx) error {
		ctx, cancel := context.WithTimeout(c.Context(), 3*time.Second)
		defer cancel()

		mongoStatus := "ok"
		if err := mongo.Client.Ping(ctx, nil); err != nil {
			mongoStatus = "down"
		}
		pgStatus := "ok"
		if err := pg.Ping(ctx); err != nil {
			pgStatus = "down"
		}

		// Both are required: MongoDB holds users, chat and the feed; Postgres holds every payment
		code, status := fiber.StatusOK, "ok"
		if mongoStatus != "ok" || pgStatus != "ok" {
			code, status = fiber.StatusServiceUnavailable, "degraded"
		}
		return c.Status(code).JSON(fiber.Map{"status": status, "mongo": mongoStatus, "postgres": pgStatus})
	})
}
