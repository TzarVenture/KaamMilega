package staff

import (
	"context"
	"log"

	"km-backend/internal/access"
	"km-backend/internal/common/api"
	"km-backend/internal/config"
	"km-backend/internal/database"
	"km-backend/internal/middleware"

	"github.com/gofiber/fiber/v2"
	"go.mongodb.org/mongo-driver/bson"
)

// Role home pages (phase A03): the admin home shows each staff member the work waiting for them.
// Every count belongs to a permission and is worked out only when the staff member's role has it,
// so a custom role gets a sensible home too. Instant live ops and cases add their cards in later
// phases.

// HomeCount is one "waiting for you" number on the home page.
type HomeCount struct {
	Key   string `json:"key"`
	Count int64  `json:"count"`
}

type homeCounter struct {
	key   string
	perm  access.Permission
	count func(ctx context.Context, h *HomeApi) (int64, error)
}

func mongoCount(collection string, filter bson.M) func(ctx context.Context, h *HomeApi) (int64, error) {
	return func(ctx context.Context, h *HomeApi) (int64, error) {
		return h.mongo.DB.Collection(collection).CountDocuments(ctx, filter)
	}
}

func pgCount(query string) func(ctx context.Context, h *HomeApi) (int64, error) {
	return func(ctx context.Context, h *HomeApi) (int64, error) {
		var n int64
		err := h.repo.pg.DB.WithContext(ctx).Raw(query).Scan(&n).Error
		return n, err
	}
}

// The same filters the admin queue pages use for "waiting for an admin".
var homeCounters = []homeCounter{
	{"companies_pending", access.CompaniesVerify, mongoCount("users", bson.M{
		"roles": "recruiter", "verification_status": "pending", "company_name": bson.M{"$nin": bson.A{"", nil}}})},
	{"certifications_pending", access.CredentialsVerify, mongoCount("certifications", bson.M{"status": "pending"})},
	{"police_pending", access.CredentialsVerify, mongoCount("users", bson.M{"police_verification.status": "pending"})},
	{"experts_pending", access.ExpertsApprove, mongoCount("users", bson.M{"expert_approval_status": "pending"})},
	{"worker_kyc_pending", access.WorkersVerify, pgCount(`SELECT count(*) FROM instant_worker_kyc WHERE status IN ('pending', 'under_review')`)},
	{"post_reports_open", access.ReportsView, func(ctx context.Context, h *HomeApi) (int64, error) {
		ids, err := h.mongo.DB.Collection("feed_reports").Distinct(ctx, "post_id", bson.M{"status": "pending"})
		return int64(len(ids)), err
	}},
	{"story_reports_open", access.ReportsView, func(ctx context.Context, h *HomeApi) (int64, error) {
		ids, err := h.mongo.DB.Collection("story_reports").Distinct(ctx, "story_id", bson.M{"status": "pending"})
		return int64(len(ids)), err
	}},
	{"chat_reports_open", access.ReportsView, mongoCount("chat_reports", bson.M{"status": bson.M{"$in": bson.A{"pending", "under_review"}}})},
	{"session_reports_open", access.ReportsView, pgCount(`SELECT count(*) FROM mentorship_bookings WHERE status = 'reported'`)},
	{"recruiter_ads_review", access.AdsManage, pgCount(`SELECT count(*) FROM recruiter_ads WHERE status = 'pending' OR (revision IS NOT NULL AND ends_at > now())`)},
	{"withdrawals_waiting", access.PayoutsManage, pgCount(`SELECT count(*) FROM wallet_withdrawals WHERE status IN ('requested', 'processing')`)},
	{"topup_refunds_waiting", access.PayoutsManage, pgCount(`SELECT count(*) FROM wallet_topup_refunds WHERE status = 'requested'`)},
	{"referral_payouts_owed", access.PayoutsManage, pgCount(`SELECT count(*) FROM referral_payouts WHERE cash_paid_at IS NULL AND cash_paise > 0`)},
	{"disputes_open", access.DisputesResolve, pgCount(`SELECT count(*) FROM wallet_disputes WHERE status IN ('pending', 'under_review')`)},
	{"bookings_dispatching", access.BookingsView, pgCount(`SELECT count(*) FROM instant_jobs WHERE status = 'DISPATCHING'`)},
	{"bookings_accepted", access.BookingsView, pgCount(`SELECT count(*) FROM instant_jobs WHERE status = 'ACCEPTED'`)},
	{"bookings_in_progress", access.BookingsView, pgCount(`SELECT count(*) FROM instant_jobs WHERE status = 'IN_PROGRESS'`)},
	{"staff_online", access.StaffManage, pgCount(`SELECT count(DISTINCT staff_id) FROM staff_sessions
		WHERE revoked_at IS NULL AND expires_at > now() AND last_seen_at > now() - interval '30 minutes'`)},
	{"staff_active", access.StaffManage, pgCount(`SELECT count(*) FROM staff WHERE status = 'active'`)},
	{"denied_today", access.AuditView, pgCount(`SELECT count(*) FROM audit_log WHERE action = 'access.denied' AND at > now() - interval '24 hours'`)},
}

// HomeApi serves /api/admin/home.
type HomeApi struct {
	repo  *Repository
	mongo *database.MongodbDB
	cfg   *config.Config
}

func NewHomeApi(repo *Repository, mongo *database.MongodbDB, cfg *config.Config) api.Route {
	return &HomeApi{repo: repo, mongo: mongo, cfg: cfg}
}

func (h *HomeApi) Setup(app *fiber.App) {
	app.Get("/api/admin/home", middleware.AuthMiddleware(h.cfg.JWTSecret), middleware.RequireRole("admin"),
		access.RequirePermission(access.DashboardView), h.home)
}

// counts works out every count the grant allows. A count that fails is left out (and logged), so
// one slow queue never blanks the whole home page.
func (h *HomeApi) counts(ctx context.Context, g access.Grant) []HomeCount {
	out := []HomeCount{}
	for _, hc := range homeCounters {
		if !g.Has(hc.perm) {
			continue
		}
		n, err := hc.count(ctx, h)
		if err != nil {
			log.Printf("staff home: counting %s: %v", hc.key, err)
			continue
		}
		out = append(out, HomeCount{Key: hc.key, Count: n})
	}
	return out
}

// home godoc
// @Summary      The staff member's home page (dashboard.view)
// @Description  Counts of work waiting, only for queues the staff member's role may open. Super admins also get the latest audit entries.
// @Tags         Admin
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Router       /api/admin/home [get]
func (h *HomeApi) home(c *fiber.Ctx) error {
	g, _ := access.CurrentGrant(c)
	ctx := c.UserContext()
	out := fiber.Map{"role_key": g.RoleKey, "counts": h.counts(ctx, g)}
	// The latest audit entries, for Super admins only (as the audit page)
	if g.RoleKey == access.RoleSuperAdmin {
		entries, err := h.repo.ListAudit(ctx, AuditFilter{Limit: 6})
		if err != nil {
			log.Printf("staff home: recent audit: %v", err)
			entries = nil
		}
		names, _ := (&Api{repo: h.repo}).staffNames(ctx)
		recent := make([]fiber.Map, 0, len(entries))
		for _, e := range entries {
			recent = append(recent, fiber.Map{"id": e.ID, "at": e.At, "action": e.Action, "staff_name": names[e.StaffID],
				"target_type": e.TargetType})
		}
		out["recent_audit"] = recent
	}
	return c.JSON(out)
}
