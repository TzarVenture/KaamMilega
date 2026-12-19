package staff

import (
	"context"
	"log"
	"strconv"
	"time"

	"km-backend/internal/access"
	"km-backend/internal/common/api"
	"km-backend/internal/config"
	"km-backend/internal/database"
	"km-backend/internal/middleware"

	"github.com/gofiber/fiber/v2"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.uber.org/fx"
)

// Install turns the permission system on: every admin route checks staff permissions through the
// repository and writes its audit rows there. At start it also makes every current admin a Super
// admin (keeping any role already set), and once a day it removes audit rows older than a year.
func Install(lc fx.Lifecycle, repo *Repository, mongo *database.MongodbDB, cfg *config.Config) {
	access.SetResolver(repo.Grant)
	access.SetAuditWriter(repo.WriteAudit)
	// Staff sessions (phase A02): checked on every admin request, plus the "login required" switch
	access.SetStaffAuth(cfg.JWTSecret, repo.CheckSession, repo.LoginRequired)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	lc.Append(fx.Hook{
		OnStart: func(context.Context) error {
			go func() {
				defer close(done)
				syncAdmins(ctx, repo, mongo)
				t := time.NewTicker(24 * time.Hour)
				defer t.Stop()
				for {
					purge(ctx, repo)
					select {
					case <-ctx.Done():
						return
					case <-t.C:
					}
				}
			}()
			return nil
		},
		OnStop: func(stopCtx context.Context) error {
			cancel()
			select {
			case <-done:
			case <-stopCtx.Done():
			}
			return nil
		},
	})
}

// syncAdmins gives every user with the "admin" role a staff row. A failure is only logged: an
// admin without a row still gets one on their first admin request (Repository.Grant).
func syncAdmins(ctx context.Context, repo *Repository, mongo *database.MongodbDB) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	cur, err := mongo.DB.Collection("users").Find(ctx, bson.M{"roles": "admin"},
		options.Find().SetProjection(bson.M{"name": 1, "email": 1, "mobile": 1}))
	if err != nil {
		log.Printf("staff: listing admins: %v", err)
		return
	}
	defer cur.Close(ctx)
	n := 0
	for cur.Next(ctx) {
		var u struct {
			ID     primitive.ObjectID `bson:"_id"`
			Name   string             `bson:"name"`
			Email  string             `bson:"email"`
			Mobile string             `bson:"mobile"`
		}
		if err := cur.Decode(&u); err != nil {
			log.Printf("staff: reading an admin: %v", err)
			continue
		}
		if err := repo.EnsureAdmin(ctx, Admin{UserID: u.ID.Hex(), Name: u.Name, Email: u.Email, Mobile: u.Mobile}); err != nil {
			log.Printf("staff: adding admin %s: %v", u.ID.Hex(), err)
			continue
		}
		n++
	}
	log.Printf("staff: %d admins have staff access", n)
}

func purge(ctx context.Context, repo *Repository) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	if n, err := repo.PurgeAudit(ctx); err != nil {
		log.Printf("staff: purging old audit rows: %v", err)
	} else if n > 0 {
		log.Printf("staff: removed %d audit rows older than a year", n)
	}
}

// Api serves the audit log to Super admin (audit.view).
type Api struct {
	repo *Repository
	cfg  *config.Config
}

func NewApi(repo *Repository, cfg *config.Config) api.Route { return &Api{repo: repo, cfg: cfg} }

func (a *Api) Setup(app *fiber.App) {
	auth := middleware.AuthMiddleware(a.cfg.JWTSecret)
	app.Get("/api/admin/audit-log", auth, middleware.RequireRole("admin"), access.RequirePermission(access.AuditView), a.list)
}

// list godoc
// @Summary      Audit log (Super admin)
// @Description  Admin changes, denied attempts and sensitive views, newest first. Page with before_id.
// @Tags         Admin
// @Produce      json
// @Param        limit        query  int     false  "Rows per page (max 200, default 50)"
// @Param        before_id    query  int     false  "Return rows older than this id"
// @Param        staff_id     query  string  false  "Only this staff member"
// @Param        user_id      query  string  false  "Only this user account"
// @Param        action       query  string  false  "Only this action"
// @Param        target_type  query  string  false  "Only this kind of target"
// @Param        target_id    query  string  false  "Only this target"
// @Success      200  {object}  map[string]interface{}
// @Router       /api/admin/audit-log [get]
func (a *Api) list(c *fiber.Ctx) error {
	limit, _ := strconv.Atoi(c.Query("limit"))
	before, _ := strconv.ParseInt(c.Query("before_id"), 10, 64)
	rows, err := a.repo.ListAudit(c.UserContext(), AuditFilter{
		Limit: limit, BeforeID: before,
		StaffID: c.Query("staff_id"), UserID: c.Query("user_id"), Action: c.Query("action"),
		TargetType: c.Query("target_type"), TargetID: c.Query("target_id"),
	})
	if err != nil {
		log.Printf("staff: listing audit log: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Could not load the audit log"})
	}
	var next int64
	if len(rows) > 0 {
		next = rows[len(rows)-1].ID
	}
	return c.JSON(fiber.Map{"entries": rows, "next_before_id": next})
}
