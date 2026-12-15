// Package access is the admin permission system (admin platform plan, phase A01): the list of
// permissions, the six role templates, the RequirePermission check on every admin route and the
// audit log writer.
package access

// Permission is one thing a staff role may do, named area.action.
type Permission string

const (
	DashboardView     Permission = "dashboard.view"
	UsersView         Permission = "users.view"
	UsersEdit         Permission = "users.edit"
	UsersSuspend      Permission = "users.suspend"
	UsersExport       Permission = "users.export"
	StaffManage       Permission = "staff.manage"
	RolesManage       Permission = "roles.manage"
	AuditView         Permission = "audit.view"
	CompaniesVerify   Permission = "companies.verify"
	CredentialsVerify Permission = "credentials.verify"
	ExpertsApprove    Permission = "experts.approve"
	WorkersVerify     Permission = "workers.verify"
	WorkersBlock      Permission = "workers.block"
	JobsModerate      Permission = "jobs.moderate"
	ReportsView       Permission = "reports.view"
	ReportsModerate   Permission = "reports.moderate"
	CatalogManage     Permission = "catalog.manage"
	ContentManage     Permission = "content.manage"
	AdsManage         Permission = "ads.manage"
	SettingsManage    Permission = "settings.manage"
	BookingsView      Permission = "bookings.view"
	BookingsAct       Permission = "bookings.act"
	CasesView         Permission = "cases.view"
	CasesWork         Permission = "cases.work"
	CasesAssign       Permission = "cases.assign"
	SOSHandle         Permission = "sos.handle"
	PaymentsView      Permission = "payments.view"
	RefundsRequest    Permission = "refunds.request"
	RefundsApprove    Permission = "refunds.approve"
	PayoutsManage     Permission = "payouts.manage"
	BankReveal        Permission = "bank.reveal"
	DisputesResolve   Permission = "disputes.resolve"
	FinanceConfig     Permission = "finance.config"
)

// Role keys of the six templates seeded by migration 20261215000001.
const (
	RoleSuperAdmin       = "super_admin"
	RoleOpsManager       = "ops_manager"
	RoleSupportAgent     = "support_agent"
	RoleKYCAgent         = "kyc_agent"
	RoleFinance          = "finance"
	RoleContentModerator = "content_moderator"
)

// All is every permission. The migration seeds the same list into app.staff_permissions (a test
// keeps the two equal).
var All = []Permission{
	DashboardView, UsersView, UsersEdit, UsersSuspend, UsersExport,
	StaffManage, RolesManage, AuditView,
	CompaniesVerify, CredentialsVerify, ExpertsApprove, WorkersVerify, WorkersBlock,
	JobsModerate, ReportsView, ReportsModerate,
	CatalogManage, ContentManage, AdsManage, SettingsManage,
	BookingsView, BookingsAct,
	CasesView, CasesWork, CasesAssign, SOSHandle,
	PaymentsView, RefundsRequest, RefundsApprove, PayoutsManage, BankReveal, DisputesResolve, FinanceConfig,
}
