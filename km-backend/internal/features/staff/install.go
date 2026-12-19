package staff

import (
	"context"
	"log"
	"time"

	"km-backend/internal/access"
	"km-backend/internal/common/api"
	"km-backend/internal/config"

	"github.com/gofiber/fiber/v2"
	"go.uber.org/fx"
)

// Install turns the permission system on: every admin route checks the staff session and the
// staff permissions through the repository, and writes its audit rows and team inbox alerts
// there. Once a day it removes audit rows older than a year and inbox alerts older than 90 days.
//
// Staff rows come only from the staff team (invites). The A01 start-up step that made every
// account with the old admin label a Super admin is gone: that label no longer opens anything.
func Install(lc fx.Lifecycle, repo *Repository, cfg *config.Config) {
	access.SetResolver(repo.Grant)
	access.SetAuditWriter(repo.WriteAudit)
	access.SetAlertWriter(repo.WriteAlert)
	access.SetStaffAuth(cfg.JWTSecret, repo.CheckSession)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	lc.Append(fx.Hook{
		OnStart: func(context.Context) error {
			go func() {
				defer close(done)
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

func purge(ctx context.Context, repo *Repository) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	if n, err := repo.PurgeAudit(ctx); err != nil {
		log.Printf("staff: purging old audit rows: %v", err)
	} else if n > 0 {
		log.Printf("staff: removed %d audit rows older than a year", n)
	}
	if _, err := repo.PurgeAlerts(ctx); err != nil {
		log.Printf("staff: purging old inbox alerts: %v", err)
	}
}

// Api serves the audit log to Super admin (audit.view); the handlers are in audit_api.go.
type Api struct {
	repo *Repository
	cfg  *config.Config
}

func NewApi(repo *Repository, cfg *config.Config) api.Route { return &Api{repo: repo, cfg: cfg} }

func (a *Api) Setup(app *fiber.App) {
	app.Get("/api/admin/audit-log", access.StaffAuth(), access.RequirePermission(access.AuditView), a.list)
	app.Get("/api/admin/audit-log/export", access.StaffAuth(), access.RequirePermission(access.AuditView), a.export)
}
