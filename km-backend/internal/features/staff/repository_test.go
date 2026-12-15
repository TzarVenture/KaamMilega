package staff

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"km-backend/internal/access"
	"km-backend/internal/database"
	"km-backend/internal/database/pgtest"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Run(m)) }

// newRepo gives a repository on the throwaway schema with the migration's seed (roles,
// permissions, matrix) put back, since pgtest empties every table before each test.
func newRepo(t *testing.T) (*Repository, *database.PostgresDB) {
	t.Helper()
	pg := pgtest.New(t)
	_, file, _, _ := runtime.Caller(0)
	body, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "..", "..", "migrations", "20261215000001_admin_permissions_audit.sql"))
	if err != nil {
		t.Fatal(err)
	}
	seed := string(body)
	seed = seed[strings.Index(seed, "-- The permission list"):]
	if err := pg.DB.Exec(strings.ReplaceAll(seed, "app.", "")).Error; err != nil {
		t.Fatalf("re-seeding: %v", err)
	}
	return NewRepository(pg), pg
}

func addStaff(t *testing.T, pg *database.PostgresDB, roleKey, status string) string {
	t.Helper()
	uid := primitive.NewObjectID().Hex()
	err := pg.DB.Exec(`INSERT INTO staff (user_id, status, role_id) SELECT ?, ?, id FROM staff_roles WHERE key = ?`, uid, status, roleKey).Error
	if err != nil {
		t.Fatal(err)
	}
	return uid
}

func TestPermissionListMatchesTheCode(t *testing.T) {
	_, pg := newRepo(t)
	var keys []string
	if err := pg.DB.Raw(`SELECT key FROM staff_permissions ORDER BY key`).Scan(&keys).Error; err != nil {
		t.Fatal(err)
	}
	var code []string
	for _, p := range access.All {
		code = append(code, string(p))
	}
	slices.Sort(code)
	if !slices.Equal(keys, code) {
		t.Fatalf("database %v\ncode %v", keys, code)
	}
}

func TestRoleTemplatesFollowTheMatrix(t *testing.T) {
	repo, pg := newRepo(t)
	ctx := context.Background()
	cases := []struct {
		role  string
		allow []access.Permission
		deny  []access.Permission
	}{
		{access.RoleSupportAgent, []access.Permission{access.UsersView, access.ReportsView, access.PaymentsView, access.RefundsRequest},
			[]access.Permission{access.ReportsModerate, access.PayoutsManage, access.UsersSuspend, access.RolesManage}},
		{access.RoleFinance, []access.Permission{access.BankReveal, access.PayoutsManage, access.FinanceConfig},
			[]access.Permission{access.UsersEdit, access.ContentManage, access.AuditView}},
		{access.RoleKYCAgent, []access.Permission{access.CompaniesVerify, access.CredentialsVerify, access.ExpertsApprove},
			[]access.Permission{access.UsersEdit, access.PaymentsView}},
		{access.RoleContentModerator, []access.Permission{access.ContentManage, access.ReportsModerate, access.JobsModerate},
			[]access.Permission{access.CatalogManage, access.SettingsManage}},
		{access.RoleOpsManager, []access.Permission{access.CatalogManage, access.UsersSuspend, access.CasesAssign},
			[]access.Permission{access.ContentManage, access.SettingsManage, access.AuditView, access.BankReveal}},
	}
	for _, tc := range cases {
		g, err := repo.Grant(ctx, addStaff(t, pg, tc.role, "active"))
		if err != nil {
			t.Fatalf("%s: %v", tc.role, err)
		}
		for _, p := range tc.allow {
			if !g.Has(p) {
				t.Errorf("%s should have %s", tc.role, p)
			}
		}
		for _, p := range tc.deny {
			if g.Has(p) {
				t.Errorf("%s should not have %s", tc.role, p)
			}
		}
	}
}

func TestAdminWithoutStaffRowBecomesSuperAdmin(t *testing.T) {
	repo, _ := newRepo(t)
	ctx := context.Background()
	uid := primitive.NewObjectID().Hex()
	g1, err := repo.Grant(ctx, uid)
	if err != nil {
		t.Fatal(err)
	}
	g2, err := repo.Grant(ctx, uid)
	if err != nil {
		t.Fatal(err)
	}
	if g1.RoleKey != access.RoleSuperAdmin || g1.StaffID == "" || g1.StaffID != g2.StaffID {
		t.Fatalf("grants %+v then %+v, want one super admin staff row", g1, g2)
	}
}

func TestEnsureAdminKeepsAnExistingRole(t *testing.T) {
	repo, pg := newRepo(t)
	ctx := context.Background()
	uid := addStaff(t, pg, access.RoleFinance, "active")
	if err := repo.EnsureAdmin(ctx, Admin{UserID: uid, Name: "A", Email: "a@example.com"}); err != nil {
		t.Fatal(err)
	}
	g, err := repo.Grant(ctx, uid)
	if err != nil || g.RoleKey != access.RoleFinance {
		t.Fatalf("grant %+v, %v; want finance kept", g, err)
	}
}

func TestEnsureAdminSkipsAnEmailAlreadyUsed(t *testing.T) {
	repo, _ := newRepo(t)
	ctx := context.Background()
	a := Admin{UserID: primitive.NewObjectID().Hex(), Email: "same@example.com"}
	b := Admin{UserID: primitive.NewObjectID().Hex(), Email: "same@example.com"}
	if err := repo.EnsureAdmin(ctx, a); err != nil {
		t.Fatal(err)
	}
	if err := repo.EnsureAdmin(ctx, b); err != nil {
		t.Fatalf("second admin with the same email: %v", err)
	}
	if g, err := repo.Grant(ctx, b.UserID); err != nil || g.RoleKey != access.RoleSuperAdmin {
		t.Fatalf("grant %+v, %v", g, err)
	}
}

func TestDisabledStaffHasNoAccess(t *testing.T) {
	repo, pg := newRepo(t)
	uid := addStaff(t, pg, access.RoleSuperAdmin, "disabled")
	if _, err := repo.Grant(context.Background(), uid); !errors.Is(err, access.ErrNotStaff) {
		t.Fatalf("err = %v, want ErrNotStaff", err)
	}
}

func TestAuditEntriesAreStoredAndListedNewestFirst(t *testing.T) {
	repo, _ := newRepo(t)
	ctx := context.Background()
	for _, a := range []string{"first", "second", "third"} {
		e := access.Entry{At: time.Now(), Action: a, UserID: primitive.NewObjectID().Hex(), TargetType: "users", TargetID: "x",
			Permission: access.UsersEdit, Before: []byte(`{"a":1}`), IP: "1.2.3.4"}
		if err := repo.WriteAudit(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	page, err := repo.ListAudit(ctx, AuditFilter{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(page) != 2 || page[0].Action != "third" || page[1].Action != "second" || string(page[0].Before) != `{"a": 1}` {
		t.Fatalf("page = %+v", page)
	}
	next, err := repo.ListAudit(ctx, AuditFilter{Limit: 2, BeforeID: page[1].ID})
	if err != nil || len(next) != 1 || next[0].Action != "first" {
		t.Fatalf("next = %+v, %v", next, err)
	}
	only, err := repo.ListAudit(ctx, AuditFilter{Action: "second"})
	if err != nil || len(only) != 1 {
		t.Fatalf("filtered = %+v, %v", only, err)
	}
}

func TestPurgeRemovesOnlyRowsOlderThanAYear(t *testing.T) {
	repo, pg := newRepo(t)
	ctx := context.Background()
	if err := pg.DB.Exec(`INSERT INTO audit_log (at, action) VALUES (now() - interval '366 days', 'old'), (now() - interval '300 days', 'kept')`).Error; err != nil {
		t.Fatal(err)
	}
	n, err := repo.PurgeAudit(ctx)
	if err != nil || n != 1 {
		t.Fatalf("purged %d, %v; want 1", n, err)
	}
	left, _ := repo.ListAudit(ctx, AuditFilter{})
	if len(left) != 1 || left[0].Action != "kept" {
		t.Fatalf("left = %+v", left)
	}
}

func TestServerCannotChangeOrDeleteAuditRows(t *testing.T) {
	_, pg := newRepo(t)
	check := func(priv string) bool {
		var ok bool
		if err := pg.DB.Raw(`SELECT has_table_privilege('km_app', current_schema() || '.audit_log', ?)`, priv).Scan(&ok).Error; err != nil {
			t.Fatal(err)
		}
		return ok
	}
	for _, priv := range []string{"UPDATE", "DELETE", "TRUNCATE"} {
		if check(priv) {
			t.Errorf("km_app has %s on audit_log", priv)
		}
	}
	for _, priv := range []string{"SELECT", "INSERT"} {
		if !check(priv) {
			t.Errorf("km_app lacks %s on audit_log", priv)
		}
	}
	var canPurge bool
	if err := pg.DB.Raw(`SELECT has_function_privilege('km_app', current_schema() || '.purge_audit_log()', 'EXECUTE')`).Scan(&canPurge).Error; err != nil || !canPurge {
		t.Fatalf("km_app can't run purge_audit_log: %v", err)
	}
}
