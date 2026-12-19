package instant_work

import (
	"context"
	"testing"
	"time"

	"km-backend/internal/access"
)

// fakeStaffSessions makes every staff cookie signed with secret a live session of the account it
// names (the session id is the account id), so admin routes can run their real StaffAuth.
func fakeStaffSessions(t *testing.T, secret string) {
	t.Helper()
	access.SetStaffAuth(secret, func(_ context.Context, sid string) (access.StaffSession, error) {
		return access.StaffSession{ID: sid, StaffID: "staff-" + sid, UserID: sid}, nil
	})
	t.Cleanup(func() { access.SetStaffAuth("", nil) })
}

// staffCookie is the km_staff_token value for a staff member signed in as userID.
func staffCookie(t *testing.T, secret, userID string) string {
	t.Helper()
	tok, err := access.IssueStaffToken(secret, userID, "staff-"+userID, userID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return tok
}
