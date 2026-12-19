package staff

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"log"
	"regexp"
	"strconv"
	"strings"
	"time"

	"km-backend/internal/access"

	"github.com/gofiber/fiber/v2"
)

// The audit page (phase A03): a read-only, filtered, paged list and a CSV download, for Super
// admins only. Before/after values are masked when read: the stored rows can't be edited, and a
// few actions store whole records, so anything that looks like a secret, a bank or ID number is
// cut to its last 4 characters before it leaves the server.

// AuditRow is one audit entry as the page shows it, with the staff member's name.
type AuditRow struct {
	access.Entry
	StaffName string `json:"staff_name,omitempty"`
}

var ist = time.FixedZone("IST", 5*3600+1800)

// auditFilter reads the page's filters. Dates are whole days in Indian time, "to" included.
func auditFilter(c *fiber.Ctx, limit int) AuditFilter {
	before, _ := strconv.ParseInt(c.Query("before_id"), 10, 64)
	f := AuditFilter{
		Limit: limit, BeforeID: before,
		StaffID: strings.TrimSpace(c.Query("staff_id")), UserID: strings.TrimSpace(c.Query("user_id")),
		Action: strings.TrimSpace(c.Query("action")), TargetType: strings.TrimSpace(c.Query("target_type")),
		TargetID: strings.TrimSpace(c.Query("target_id")),
	}
	if d, err := time.ParseInLocation("2006-01-02", c.Query("from"), ist); err == nil {
		f.From = d
	}
	if d, err := time.ParseInLocation("2006-01-02", c.Query("to"), ist); err == nil {
		f.To = d.AddDate(0, 0, 1)
	}
	return f
}

// superOnly keeps the audit log to Super admins, even if a custom role is given audit.view.
func superOnly(c *fiber.Ctx) error {
	g, _ := access.CurrentGrant(c)
	if g.RoleKey != access.RoleSuperAdmin {
		return errSuperOnly
	}
	return nil
}

func (a *Api) rows(ctx context.Context, f AuditFilter) ([]AuditRow, error) {
	entries, err := a.repo.ListAudit(ctx, f)
	if err != nil {
		return nil, err
	}
	names, err := a.staffNames(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]AuditRow, len(entries))
	for i, e := range entries {
		e.Before, e.After = maskJSON(e.Before), maskJSON(e.After)
		e.Reason = maskDigits(e.Reason)
		out[i] = AuditRow{Entry: e, StaffName: names[e.StaffID]}
	}
	return out, nil
}

func (a *Api) staffNames(ctx context.Context) (map[string]string, error) {
	members, err := a.repo.ListMembers(ctx)
	if err != nil {
		return nil, err
	}
	names := make(map[string]string, len(members))
	for _, m := range members {
		names[m.ID] = m.Name
	}
	return names, nil
}

// list godoc
// @Summary      Audit log (Super admin)
// @Description  Admin changes, denied attempts and sensitive views, newest first. Page with before_id. Secrets, bank and ID numbers are masked.
// @Tags         Admin
// @Produce      json
// @Param        limit        query  int     false  "Rows per page (max 200, default 50)"
// @Param        before_id    query  int     false  "Return rows older than this id"
// @Param        staff_id     query  string  false  "Only this staff member"
// @Param        user_id      query  string  false  "Only this user account"
// @Param        action       query  string  false  "Only this action"
// @Param        target_type  query  string  false  "Only this kind of target"
// @Param        target_id    query  string  false  "Only this target"
// @Param        from         query  string  false  "From this day (YYYY-MM-DD, Indian time)"
// @Param        to           query  string  false  "Up to and including this day (YYYY-MM-DD)"
// @Success      200  {object}  map[string]interface{}
// @Router       /api/admin/audit-log [get]
func (a *Api) list(c *fiber.Ctx) error {
	if err := superOnly(c); err != nil {
		return respond(c, err)
	}
	limit, _ := strconv.Atoi(c.Query("limit"))
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	ctx := c.UserContext()
	rows, err := a.rows(ctx, auditFilter(c, limit))
	if err != nil {
		log.Printf("staff: listing audit log: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Could not load the audit log"})
	}
	var next int64
	if len(rows) > 0 {
		next = rows[len(rows)-1].ID
	}
	out := fiber.Map{"entries": rows, "next_before_id": next, "has_more": len(rows) == limit}
	// The filter choices, with the first page only
	if c.Query("before_id") == "" {
		members, err := a.repo.ListMembers(ctx)
		if err != nil {
			return respond(c, err)
		}
		staff := make([]fiber.Map, len(members))
		for i, m := range members {
			staff[i] = fiber.Map{"id": m.ID, "name": m.Name, "role_name": m.RoleName}
		}
		actions, err := a.repo.AuditActions(ctx)
		if err != nil {
			return respond(c, err)
		}
		out["staff"], out["actions"] = staff, actions
	}
	return c.JSON(out)
}

// export godoc
// @Summary      Download the audit log as CSV (Super admin)
// @Description  The same filters as the list, newest first, at most 5,000 rows. The download itself is audited.
// @Tags         Admin
// @Produce      text/csv
// @Success      200  {string}  string
// @Router       /api/admin/audit-log/export [get]
func (a *Api) export(c *fiber.Ctx) error {
	if err := superOnly(c); err != nil {
		return respond(c, err)
	}
	f := auditFilter(c, 5000)
	f.BeforeID = 0
	rows, err := a.rows(c.UserContext(), f)
	if err != nil {
		log.Printf("staff: exporting audit log: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Could not export the audit log"})
	}
	var buf bytes.Buffer
	buf.WriteString("\xEF\xBB\xBF") // UTF-8 BOM so Excel reads Hindi names
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{"ID", "When (IST)", "Staff", "Role", "Action", "Permission", "Target type", "Target ID", "Reason", "Before", "After", "IP", "Browser"})
	for _, r := range rows {
		_ = w.Write([]string{
			strconv.FormatInt(r.ID, 10), r.At.In(ist).Format("2006-01-02 15:04:05"), csvCell(r.StaffName), r.RoleKey,
			csvCell(r.Action), string(r.Permission), csvCell(r.TargetType), csvCell(r.TargetID), csvCell(r.Reason),
			csvCell(string(r.Before)), csvCell(string(r.After)), csvCell(r.IP), csvCell(r.UserAgent),
		})
	}
	w.Flush()
	access.Record(c, "audit.export", "audit_log", "", nil, fiber.Map{
		"rows": len(rows), "staff_id": f.StaffID, "action": f.Action, "target_type": f.TargetType,
		"target_id": f.TargetID, "from": c.Query("from"), "to": c.Query("to"),
	}, "")
	c.Set(fiber.HeaderContentType, "text/csv; charset=utf-8")
	c.Set(fiber.HeaderContentDisposition, `attachment; filename="audit-log-`+time.Now().In(ist).Format("2006-01-02")+`.csv"`)
	return c.Send(buf.Bytes())
}

// csvCell stops a spreadsheet from running a cell as a formula.
func csvCell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// ─── Masking ─────────────────────────────────────────────────────────────────

// sensitiveWords are key parts (split on _ - and case changes) whose values are never shown.
var sensitiveWords = map[string]bool{
	"password": true, "secret": true, "token": true, "otp": true, "hash": true, "pin": true, "cvv": true,
	"aadhaar": true, "aadhar": true, "pan": true, "upi": true, "vpa": true, "passport": true,
}

// sensitivePairs are two-part keys whose values are never shown (account_number, id_number ...).
var sensitivePairs = []string{"account_number", "account_no", "acc_no", "bank_account", "id_number", "document_number", "doc_number", "card_number", "license_number", "licence_number"}

var keySplit = regexp.MustCompile(`[^a-z0-9]+`)

func sensitiveKey(key string) bool {
	k := strings.ToLower(key)
	parts := keySplit.Split(k, -1)
	for _, p := range parts {
		if sensitiveWords[p] {
			return true
		}
	}
	joined := strings.Join(parts, "_")
	for _, pair := range sensitivePairs {
		if strings.Contains(joined, pair) {
			return true
		}
	}
	return false
}

// longDigits is a run of 9 or more digits (bank, Aadhaar or mobile numbers), allowing spaces or
// dashes between groups.
var longDigits = regexp.MustCompile(`\d(?:[ -]?\d){8,}`)

// maskDigits keeps only the last 4 digits of every long number in s.
func maskDigits(s string) string {
	return longDigits.ReplaceAllStringFunc(s, func(m string) string {
		digits := strings.NewReplacer(" ", "", "-", "").Replace(m)
		return "****" + digits[len(digits)-4:]
	})
}

func maskValue(v any) string {
	s := ""
	switch t := v.(type) {
	case string:
		s = t
	case nil:
		return ""
	default:
		b, _ := json.Marshal(t)
		s = string(b)
	}
	r := []rune(s)
	if len(r) <= 4 {
		return "****"
	}
	return "****" + string(r[len(r)-4:])
}

func maskAny(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, val := range t {
			if sensitiveKey(k) {
				t[k] = maskValue(val)
			} else {
				t[k] = maskAny(val)
			}
		}
		return t
	case []any:
		for i := range t {
			t[i] = maskAny(t[i])
		}
		return t
	case string:
		if recordID.MatchString(t) {
			return t // a UUID or Mongo id: shown whole, so the log points at the right record
		}
		return maskDigits(t)
	}
	return v
}

// recordID is a UUID or a 24-character Mongo ObjectID.
var recordID = regexp.MustCompile(`^(?i:[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}|[0-9a-f]{24})$`)

// maskJSON masks secrets, bank and ID numbers in a stored before/after value.
func maskJSON(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return raw
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return json.RawMessage(strconv.Quote(maskDigits(string(raw))))
	}
	b, err := json.Marshal(maskAny(v))
	if err != nil {
		return nil
	}
	return b
}
