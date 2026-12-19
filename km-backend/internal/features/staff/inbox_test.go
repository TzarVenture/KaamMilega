package staff

import (
	"context"
	"testing"

	"km-backend/internal/access"
)

func TestInboxShowsOnlyWhatTheRoleCanActOn(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	super := h.member(t, access.RoleSuperAdmin, "9000000201", "s@example.test")
	finance := h.member(t, access.RoleFinance, "9000000202", "f@example.test")
	kyc := h.member(t, access.RoleKYCAgent, "9000000203", "k@example.test")

	for _, a := range []access.Alert{
		{Kind: "withdrawal.requested", Permission: access.PayoutsManage, Title: "New payout request", Link: "/admin/payouts"},
		{Kind: "kyc.submitted", Permission: access.WorkersVerify, Title: "New worker ID check", Link: "/admin/worker-kyc"},
	} {
		if err := h.repo.WriteAlert(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	kinds := func(staffID string) (map[string]bool, int64) {
		t.Helper()
		items, unread, err := h.repo.Inbox(ctx, staffID, 50, 0, false)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]bool{}
		for _, it := range items {
			out[it.Kind] = true
		}
		return out, unread
	}
	if got, n := kinds(super.ID); !got["withdrawal.requested"] || !got["kyc.submitted"] || n != 2 {
		t.Fatalf("super admin sees %v (%d unread), want both", got, n)
	}
	if got, _ := kinds(finance.ID); !got["withdrawal.requested"] || got["kyc.submitted"] {
		t.Fatalf("finance sees %v, want only the payout", got)
	}
	if got, _ := kinds(kyc.ID); got["withdrawal.requested"] {
		t.Fatalf("KYC agent sees %v, want no payout", got)
	}

	// Read and remove are per person
	items, _, _ := h.repo.Inbox(ctx, super.ID, 50, 0, false)
	ids := map[string]int64{}
	for _, it := range items {
		ids[it.Kind] = it.ID
	}
	if err := h.repo.MarkAlertRead(ctx, super.ID, ids["kyc.submitted"]); err != nil {
		t.Fatal(err)
	}
	if n, _ := h.repo.UnreadAlerts(ctx, super.ID); n != 1 {
		t.Fatalf("after one read: %d unread, want 1", n)
	}
	if err := h.repo.DismissAlert(ctx, super.ID, ids["withdrawal.requested"]); err != nil {
		t.Fatal(err)
	}
	if got, n := kinds(super.ID); len(got) != 1 || n != 0 {
		t.Fatalf("after removing one: %v, %d unread", got, n)
	}
	// Someone can't mark or remove an alert they can't see
	if err := h.repo.DismissAlert(ctx, kyc.ID, ids["withdrawal.requested"]); err != nil {
		t.Fatal(err)
	}
	if _, n := kinds(finance.ID); n != 1 {
		t.Fatalf("finance unread = %d, want 1 (others' reads don't count)", n)
	}
	// Read all, then a new alert is unread again; the removed one stays removed
	if err := h.repo.MarkAllAlertsRead(ctx, finance.ID); err != nil {
		t.Fatal(err)
	}
	if _, n := kinds(finance.ID); n != 0 {
		t.Fatalf("after read all: %d unread", n)
	}
	if err := h.repo.WriteAlert(ctx, access.Alert{Kind: "dispute.opened", Permission: access.DisputesResolve, Title: "New payment dispute"}); err != nil {
		t.Fatal(err)
	}
	if err := h.repo.MarkAllAlertsRead(ctx, super.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := kinds(super.ID); got["withdrawal.requested"] {
		t.Fatal("read all brought back a removed alert")
	}
}
