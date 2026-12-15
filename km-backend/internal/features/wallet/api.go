package wallet

import (
	"km-backend/internal/access"
	common_api "km-backend/internal/common/api"
	"km-backend/internal/config"
	"km-backend/internal/middleware"

	"github.com/gofiber/fiber/v2"
)

type WalletApi struct {
	controller *WalletController
	config     *config.Config
}

func NewWalletApi(controller *WalletController, config *config.Config) common_api.Route {
	return &WalletApi{
		controller: controller,
		config:     config,
	}
}

func (api *WalletApi) Setup(app *fiber.App) {
	jwtAuth := middleware.AuthMiddleware(api.config.JWTSecret)
	walletGroup := app.Group("/api/wallet", jwtAuth)

	walletGroup.Get("/balance", api.controller.GetBalance)
	walletGroup.Get("/summary", api.controller.GetBalance)
	walletGroup.Get("/transactions", api.controller.GetTransactions)
	walletGroup.Post("/topup/create-order", api.controller.CreateTopupOrder)
	walletGroup.Post("/topup/verify", api.controller.VerifyTopupPayment)
	walletGroup.Post("/withdraw", api.controller.RequestWithdrawal)
	walletGroup.Get("/withdrawals", api.controller.GetMyWithdrawals)
	walletGroup.Get("/payout-account", api.controller.GetPayoutAccount)
	walletGroup.Get("/topup-refund", api.controller.GetTopupRefundInfo)
	walletGroup.Post("/topup-refund", api.controller.RequestTopupRefund)

	// User Dispute Routes (F73)
	walletGroup.Post("/disputes", api.controller.CreateDispute)
	walletGroup.Get("/my/disputes", api.controller.GetMyDisputes)

	// Admin Dispute Routes (F73)
	adminDisputes := app.Group("/api/admin/disputes", jwtAuth, middleware.RequireRole("admin"))
	adminDisputes.Get("/", access.RequirePermission(access.DisputesResolve), api.controller.GetAdminDisputes)
	adminDisputes.Put("/:id/resolve", access.RequirePermission(access.DisputesResolve), api.controller.ResolveAdminDispute)

	adminWithdrawals := app.Group("/api/admin/withdrawals", jwtAuth, middleware.RequireRole("admin"))
	adminWithdrawals.Get("/", access.RequirePermission(access.PayoutsManage), api.controller.GetAdminWithdrawals)
	adminWithdrawals.Post("/:id/reveal-account", access.RequirePermission(access.BankReveal), api.controller.RevealWithdrawalAccount)
	adminWithdrawals.Put("/:id", access.RequirePermission(access.PayoutsManage), api.controller.UpdateWithdrawal)

	adminTopupRefunds := app.Group("/api/admin/topup-refunds", jwtAuth, middleware.RequireRole("admin"))
	adminTopupRefunds.Get("/", access.RequirePermission(access.PayoutsManage), api.controller.GetAdminTopupRefunds)
	adminTopupRefunds.Post("/:id/approve", access.RequirePermission(access.PayoutsManage), api.controller.ApproveTopupRefund)
	adminTopupRefunds.Post("/:id/reject", access.RequirePermission(access.PayoutsManage), api.controller.RejectTopupRefund)

	adminWallets := app.Group("/api/admin/wallets", jwtAuth, middleware.RequireRole("admin"))
	adminWallets.Get("/overview", access.RequirePermission(access.PaymentsView), api.controller.GetFinanceOverview)
	adminWallets.Get("/lookup", access.RequirePermission(access.PaymentsView), api.controller.LookupWallet)
	adminWallets.Put("/:user_id/status", access.RequirePermission(access.PayoutsManage), api.controller.SetWalletStatus)
}
