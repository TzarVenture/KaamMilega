package access

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestEveryAdminRouteHasAPermission reads every route registration under internal/features and
// fails if an admin route has no RequirePermission, or does not sign in with StaffAuth (the staff
// session only, never the member sign-in). A route counts as admin when its path starts with
// /api/admin, or when it (or its group) uses StaffAuth or RequireRole with only the admin role
// (skills, cities, SMS). It also fails if RequirePermission is put in Group arguments, where it
// would also run for every other route under the same prefix.
func TestEveryAdminRouteHasAPermission(t *testing.T) {
	fset := token.NewFileSet()
	var missing, noStaff, inGroup []string
	perms := map[string]string{} // "METHOD path" -> permission constant name
	adminRoutes := 0
	err := filepath.WalkDir("../features", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			s := scanner{groups: map[string]group{"app": {}}, slices: map[string][]ast.Expr{}}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.AssignStmt:
					s.assign(n)
				case *ast.CallExpr:
					if route, ok := s.route(n); ok && route.admin && !noPermissionNeeded[route.desc] {
						adminRoutes++
						perms[route.desc] = route.permName
						if !route.perm {
							missing = append(missing, fset.Position(n.Pos()).String()+" "+route.desc)
						}
						if !route.staff {
							noStaff = append(noStaff, fset.Position(n.Pos()).String()+" "+route.desc)
						}
					}
					if isGroupCall(n) && hasCall(n.Args[1:], "RequirePermission") {
						inGroup = append(inGroup, fset.Position(n.Pos()).String())
					}
				}
				return true
			})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if adminRoutes < 100 {
		t.Fatalf("found only %d admin routes: the scan is not seeing the route files", adminRoutes)
	}
	for _, m := range missing {
		t.Errorf("admin route without RequirePermission: %s", m)
	}
	for route, want := range pinnedRoutes {
		if got, ok := perms[route]; !ok {
			t.Errorf("pinned route %s not found", route)
		} else if got != want {
			t.Errorf("%s needs %s, has %s", route, want, got)
		}
	}
	for _, m := range noStaff {
		t.Errorf("admin route without StaffAuth (it would take the member sign-in): %s", m)
	}
	for _, g := range inGroup {
		t.Errorf("RequirePermission in Group arguments (put it on each route): %s", g)
	}
}

type group struct {
	prefix string
	admin  bool
	staff  bool
}

type scanner struct {
	groups map[string]group
	slices map[string][]ast.Expr
}

type routeInfo struct {
	admin, perm, staff bool
	permName    string
	desc        string
}

func (s *scanner) assign(a *ast.AssignStmt) {
	if len(a.Lhs) != 1 || len(a.Rhs) != 1 {
		return
	}
	name, ok := a.Lhs[0].(*ast.Ident)
	if !ok {
		return
	}
	switch rhs := a.Rhs[0].(type) {
	case *ast.CompositeLit:
		s.slices[name.Name] = rhs.Elts
	case *ast.CallExpr:
		if !isGroupCall(rhs) {
			return
		}
		sel := rhs.Fun.(*ast.SelectorExpr)
		recv, ok := sel.X.(*ast.Ident)
		if !ok {
			return
		}
		parent := s.groups[recv.Name]
		args := s.expand(rhs.Args[1:])
		staff := parent.staff || hasCall(args, "StaffAuth")
		s.groups[name.Name] = group{prefix: parent.prefix + stringLit(rhs.Args[0]), admin: parent.admin || staff || adminOnly(args), staff: staff}
	}
}

func isGroupCall(c *ast.CallExpr) bool {
	sel, ok := c.Fun.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "Group" && len(c.Args) > 0
}

func (s *scanner) route(c *ast.CallExpr) (routeInfo, bool) {
	sel, ok := c.Fun.(*ast.SelectorExpr)
	if !ok || len(c.Args) < 2 {
		return routeInfo{}, false
	}
	switch sel.Sel.Name {
	case "Get", "Post", "Put", "Patch", "Delete", "All":
	default:
		return routeInfo{}, false
	}
	recv, ok := sel.X.(*ast.Ident)
	if !ok {
		return routeInfo{}, false
	}
	g, known := s.groups[recv.Name]
	if _, isLit := c.Args[0].(*ast.BasicLit); !known || !isLit {
		return routeInfo{}, false
	}
	path := g.prefix + stringLit(c.Args[0])
	args := s.expand(c.Args[1:])
	staff := g.staff || hasCall(args, "StaffAuth")
	return routeInfo{
		admin:    strings.HasPrefix(path, "/api/admin") || g.admin || staff || adminOnly(args),
		staff:    staff,
		perm:     hasCall(args, "RequirePermission"),
		permName: permName(args),
		desc:     strings.ToUpper(sel.Sel.Name) + " " + path,
	}, true
}

// expand replaces a handler slice (admin...) or append(admin, h...) with its elements.
func (s *scanner) expand(args []ast.Expr) []ast.Expr {
	var out []ast.Expr
	for _, a := range args {
		switch v := a.(type) {
		case *ast.Ident:
			if elts, ok := s.slices[v.Name]; ok {
				out = append(out, elts...)
				continue
			}
		case *ast.CallExpr:
			if id, ok := v.Fun.(*ast.Ident); ok && id.Name == "append" && len(v.Args) > 0 {
				out = append(out, s.expand(v.Args)...)
				continue
			}
		}
		out = append(out, a)
	}
	return out
}

// adminOnly reports a RequireRole call whose only allowed role is admin.
func adminOnly(args []ast.Expr) bool {
	for _, a := range args {
		c, ok := a.(*ast.CallExpr)
		if !ok || callName(c) != "RequireRole" || len(c.Args) == 0 {
			continue
		}
		only := true
		for _, r := range c.Args {
			if !isAdminRole(r) {
				only = false
			}
		}
		if only {
			return true
		}
	}
	return false
}

func isAdminRole(e ast.Expr) bool {
	switch v := e.(type) {
	case *ast.BasicLit:
		return stringLit(v) == "admin"
	case *ast.Ident:
		return v.Name == "RoleAdmin"
	case *ast.SelectorExpr:
		return v.Sel.Name == "RoleAdmin"
	}
	return false
}

func hasCall(args []ast.Expr, name string) bool {
	for _, a := range args {
		if c, ok := a.(*ast.CallExpr); ok && callName(c) == name {
			return true
		}
	}
	return false
}

func callName(c *ast.CallExpr) string {
	switch f := c.Fun.(type) {
	case *ast.SelectorExpr:
		return f.Sel.Name
	case *ast.Ident:
		return f.Name
	}
	return ""
}

func stringLit(e ast.Expr) string {
	if b, ok := e.(*ast.BasicLit); ok && b.Kind == token.STRING {
		if s, err := strconv.Unquote(b.Value); err == nil {
			return s
		}
	}
	return ""
}

// noPermissionNeeded are staff routes that only need a live staff session: "who am I" answers
// every staff member with their own role and permissions.
var noPermissionNeeded = map[string]bool{"GET /api/staff/me": true}

// The routes whose permission matters most for A01: a wrong mapping here would pass the scan
// above but give the wrong roles access.
var pinnedRoutes = map[string]string{
	"PATCH /api/admin/users/:id/roles":               "RolesManage",
	"PATCH /api/admin/users/:id":                     "UsersEdit",
	"POST /api/admin/users/:id/suspend":              "UsersSuspend",
	"POST /api/admin/withdrawals/:id/reveal-account": "BankReveal",
	"PUT /api/admin/withdrawals/:id":                 "PayoutsManage",
	"GET /api/admin/audit-log":                       "AuditView",
	"POST /api/sms/send":                             "SettingsManage",
	"POST /api/admin/settings/:key":                  "SettingsManage",
	"POST /api/admin/payments/:id/refund":            "RefundsRequest",
	"GET /api/admin/payments/":                       "PaymentsView",
	"POST /api/admin/feed/reports/:id/decision":      "ReportsModerate",
	"GET /api/admin/feed/reports":                    "ReportsView",
	"POST /api/admin/coupons/":                       "FinanceConfig",
	"POST /api/cities":                               "CatalogManage",
	"PUT /api/admin/disputes/:id/resolve":            "DisputesResolve",
	"POST /api/admin/certifications/:id/review":      "CredentialsVerify",
}

func permName(args []ast.Expr) string {
	for _, a := range args {
		if c, ok := a.(*ast.CallExpr); ok && callName(c) == "RequirePermission" && len(c.Args) == 1 {
			if sel, ok := c.Args[0].(*ast.SelectorExpr); ok {
				return sel.Sel.Name
			}
		}
	}
	return ""
}
