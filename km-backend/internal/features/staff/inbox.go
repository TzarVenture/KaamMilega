package staff

import (
	"context"
	"strconv"
	"time"

	"km-backend/internal/access"
	"km-backend/internal/common/api"
	"km-backend/internal/config"

	"github.com/gofiber/fiber/v2"
)

// The admin team inbox. Feature packages add alerts with access.Notify when something lands in a
// work queue; each staff member sees the alerts their role can act on, newest first, with their
// own read state. It replaces the member notifications the admin area used to show.

// alertKeep is how long alerts stay: the queues themselves are the record.
const alertKeep = 90 * 24 * time.Hour

// InboxItem is one alert as a staff member sees it.
type InboxItem struct {
	ID        int64     `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	Kind      string    `json:"kind"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Link      string    `json:"link"`
	Read      bool      `json:"read"`
}

// WriteAlert stores one alert (the access.AlertWriter).
func (r *Repository) WriteAlert(ctx context.Context, a access.Alert) error {
	return r.pg.DB.WithContext(ctx).Exec(`
		INSERT INTO staff_alerts (kind, permission, title, body, link, target_type, target_id)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		a.Kind, string(a.Permission), a.Title, a.Body, a.Link, a.TargetType, a.TargetID).Error
}

// visibleAlerts limits staff_alerts (as a) to what staff member ? may see: every alert for Super
// admin, otherwise the alerts whose permission the role has. It also yields "read".
const visibleAlerts = `
	FROM staff_alerts a
	JOIN staff s ON s.id = ?
	JOIN staff_roles r ON r.id = s.role_id
	LEFT JOIN staff_alert_reads rd ON rd.alert_id = a.id AND rd.staff_id = s.id
	WHERE NOT COALESCE(rd.dismissed, false) AND (r.key = '` + access.RoleSuperAdmin + `' OR EXISTS (
		SELECT 1 FROM staff_role_permissions rp WHERE rp.role_id = r.id AND rp.permission_key = a.permission))`

const alertRead = `(rd.alert_id IS NOT NULL OR a.created_at <= COALESCE(s.alerts_read_before, '-infinity'::timestamptz))`

// Inbox returns up to limit alerts for a staff member, newest first, older than beforeID when it
// is above 0, and how many of all their alerts are unread.
func (r *Repository) Inbox(ctx context.Context, staffID string, limit int, beforeID int64, unreadOnly bool) ([]InboxItem, int64, error) {
	items := []InboxItem{}
	q := `SELECT a.id, a.created_at, a.kind, a.title, a.body, a.link, ` + alertRead + ` AS read ` + visibleAlerts
	args := []any{staffID}
	if beforeID > 0 {
		q += ` AND a.id < ?`
		args = append(args, beforeID)
	}
	if unreadOnly {
		q += ` AND NOT ` + alertRead
	}
	q += ` ORDER BY a.id DESC LIMIT ?`
	args = append(args, limit)
	if err := r.pg.DB.WithContext(ctx).Raw(q, args...).Scan(&items).Error; err != nil {
		return nil, 0, err
	}
	n, err := r.UnreadAlerts(ctx, staffID)
	return items, n, err
}

// UnreadAlerts counts a staff member's unread alerts.
func (r *Repository) UnreadAlerts(ctx context.Context, staffID string) (int64, error) {
	var n int64
	err := r.pg.DB.WithContext(ctx).Raw(`SELECT count(*) `+visibleAlerts+` AND NOT `+alertRead, staffID).Scan(&n).Error
	return n, err
}

// MarkAlertRead marks one alert read for a staff member (only one they can see).
func (r *Repository) MarkAlertRead(ctx context.Context, staffID string, alertID int64) error {
	return r.pg.DB.WithContext(ctx).Exec(`
		INSERT INTO staff_alert_reads (staff_id, alert_id)
		SELECT s.id, a.id `+visibleAlerts+` AND a.id = ?
		ON CONFLICT DO NOTHING`, staffID, alertID).Error
}

// MarkAllAlertsRead marks every alert up to now read for a staff member.
func (r *Repository) MarkAllAlertsRead(ctx context.Context, staffID string) error {
	if err := r.pg.DB.WithContext(ctx).Exec(`UPDATE staff SET alerts_read_before = now() WHERE id = ?`, staffID).Error; err != nil {
		return err
	}
	// The single "read" marks are covered now; removed alerts stay removed
	return r.pg.DB.WithContext(ctx).Exec(`DELETE FROM staff_alert_reads WHERE staff_id = ? AND NOT dismissed`, staffID).Error
}

// DismissAlert removes an alert from one staff member's inbox (others still see it).
func (r *Repository) DismissAlert(ctx context.Context, staffID string, alertID int64) error {
	return r.pg.DB.WithContext(ctx).Exec(`
		INSERT INTO staff_alert_reads (staff_id, alert_id, dismissed)
		SELECT s.id, a.id, true `+visibleAlerts+` AND a.id = ?
		ON CONFLICT (staff_id, alert_id) DO UPDATE SET dismissed = true`, staffID, alertID).Error
}

// PurgeAlerts removes alerts older than 90 days.
func (r *Repository) PurgeAlerts(ctx context.Context) (int64, error) {
	res := r.pg.DB.WithContext(ctx).Exec(`DELETE FROM staff_alerts WHERE created_at < ?`, time.Now().Add(-alertKeep))
	return res.RowsAffected, res.Error
}

// InboxApi serves the admin team inbox to every staff member (dashboard.view, which every role
// has by default).
type InboxApi struct {
	repo *Repository
	cfg  *config.Config
}

func NewInboxApi(repo *Repository, cfg *config.Config) api.Route { return &InboxApi{repo: repo, cfg: cfg} }

func (a *InboxApi) Setup(app *fiber.App) {
	app.Get("/api/admin/inbox", access.StaffAuth(), access.RequirePermission(access.DashboardView), a.list)
	app.Get("/api/admin/inbox/unread-count", access.StaffAuth(), access.RequirePermission(access.DashboardView), a.unread)
	app.Post("/api/admin/inbox/read-all", access.StaffAuth(), access.RequirePermission(access.DashboardView), a.readAll)
	app.Post("/api/admin/inbox/:id/read", access.StaffAuth(), access.RequirePermission(access.DashboardView), a.read)
	app.Delete("/api/admin/inbox/:id", access.StaffAuth(), access.RequirePermission(access.DashboardView), a.dismiss)
}

// list godoc
// @Summary      The admin team inbox (dashboard.view)
// @Description  Alerts for the work queues the staff member's role can act on, newest first.
// @Tags         Admin
// @Produce      json
// @Param        limit   query  int     false  "Up to 200 (default 30)"
// @Param        before  query  int     false  "Alerts older than this id"
// @Param        unread  query  string  false  "1: unread only"
// @Success      200  {object}  map[string]interface{}
// @Router       /api/admin/inbox [get]
func (a *InboxApi) list(c *fiber.Ctx) error {
	g, _ := access.CurrentGrant(c)
	limit := c.QueryInt("limit", 30)
	if limit < 1 || limit > 200 {
		limit = 30
	}
	before, _ := strconv.ParseInt(c.Query("before"), 10, 64)
	items, unread, err := a.repo.Inbox(c.UserContext(), g.StaffID, limit, before, c.Query("unread") == "1")
	if err != nil {
		return respond(c, err)
	}
	return c.JSON(fiber.Map{"items": items, "unread": unread, "has_more": len(items) == limit})
}

// unread godoc
// @Summary      Unread alerts in the admin team inbox (dashboard.view)
// @Tags         Admin
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Router       /api/admin/inbox/unread-count [get]
func (a *InboxApi) unread(c *fiber.Ctx) error {
	g, _ := access.CurrentGrant(c)
	n, err := a.repo.UnreadAlerts(c.UserContext(), g.StaffID)
	if err != nil {
		return respond(c, err)
	}
	return c.JSON(fiber.Map{"unread": n})
}

// dismiss godoc
// @Summary      Remove an alert from my inbox (dashboard.view)
// @Description  Only for the signed-in staff member; the rest of the team still sees it.
// @Tags         Admin
// @Produce      json
// @Param        id  path  int  true  "Alert id"
// @Success      200  {object}  map[string]interface{}
// @Router       /api/admin/inbox/{id} [delete]
func (a *InboxApi) dismiss(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid alert"})
	}
	g, _ := access.CurrentGrant(c)
	access.SkipAudit(c)
	if err := a.repo.DismissAlert(c.UserContext(), g.StaffID, id); err != nil {
		return respond(c, err)
	}
	return a.unread(c)
}

// read godoc
// @Summary      Mark one inbox alert read (dashboard.view)
// @Tags         Admin
// @Produce      json
// @Param        id  path  int  true  "Alert id"
// @Success      200  {object}  map[string]interface{}
// @Router       /api/admin/inbox/{id}/read [post]
func (a *InboxApi) read(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid alert"})
	}
	g, _ := access.CurrentGrant(c)
	access.SkipAudit(c) // reading your own inbox changes nothing anyone else sees
	if err := a.repo.MarkAlertRead(c.UserContext(), g.StaffID, id); err != nil {
		return respond(c, err)
	}
	return a.unread(c)
}

// readAll godoc
// @Summary      Mark every inbox alert read (dashboard.view)
// @Tags         Admin
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Router       /api/admin/inbox/read-all [post]
func (a *InboxApi) readAll(c *fiber.Ctx) error {
	g, _ := access.CurrentGrant(c)
	access.SkipAudit(c)
	if err := a.repo.MarkAllAlertsRead(c.UserContext(), g.StaffID); err != nil {
		return respond(c, err)
	}
	return c.JSON(fiber.Map{"unread": 0})
}
