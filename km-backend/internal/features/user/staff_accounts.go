package user

import (
	"context"
	"errors"
	"slices"
	"time"

	"km-backend/internal/common/apperr"
	"km-backend/internal/middleware"
)

// StaffAccounts is what the admin team (internal/features/staff) needs from user accounts: every
// staff member is also a Kaam Milega account, found by mobile number. The staff package defines
// the interface; this type meets it without either package importing the other's types.
type StaffAccounts struct {
	repo UserRepository
	svc  *UserServiceImpl
}

func NewStaffAccounts(repo UserRepository, svc UserService) *StaffAccounts {
	impl, _ := svc.(*UserServiceImpl)
	return &StaffAccounts{repo: repo, svc: impl}
}

// ErrStaffAccountBlocked: the account behind this mobile is suspended, deactivated or being deleted,
// so it can't join or sign in to the admin team.
var ErrStaffAccountBlocked = apperr.New("ACCOUNT_BLOCKED", "This account can't be used for the admin team. Ask a Super admin for help.")

// LookupMobile returns the account id for a 10-digit mobile, or "" when there is none.
func (a *StaffAccounts) LookupMobile(ctx context.Context, mobile string) (string, error) {
	u, err := a.repo.FindUserByMobile(ctx, cleanMobile(mobile))
	if err != nil || u == nil {
		return "", err
	}
	if err := a.usable(ctx, u); err != nil {
		return "", err
	}
	return u.ID.Hex(), nil
}

// CreateForStaff makes a finished account for a new staff member with no account yet. It starts as
// an ordinary member: the admin role is added only after the staff row exists (GrantAdmin).
func (a *StaffAccounts) CreateForStaff(ctx context.Context, mobile, name string) (string, error) {
	now := time.Now()
	u, err := a.repo.CreateUser(ctx, &User{
		Mobile:        cleanMobile(mobile),
		Name:          name,
		IsRegistered:  true,
		OTPVerifiedAt: &now,
		Roles:         []string{RoleUser},
	})
	if err != nil {
		return "", err
	}
	return u.ID.Hex(), nil
}

// GrantAdmin adds the admin role. The staff row must already exist: an admin without one would be
// made Super admin by the A01 start-up sync.
func (a *StaffAccounts) GrantAdmin(ctx context.Context, userID string) error {
	for try := 0; try < 2; try++ {
		u, err := a.repo.FindUserByID(ctx, userID)
		if err != nil {
			return err
		}
		if u == nil {
			return errors.New("staff account not found")
		}
		if slices.Contains(u.Roles, RoleAdmin) {
			return nil
		}
		u.Roles = append(u.Roles, RoleAdmin)
		if _, err := a.repo.UpdateUser(ctx, u); errors.Is(err, ErrStaleUser) {
			continue
		} else if err != nil {
			return err
		}
		middleware.InvalidateSession(userID)
		return nil
	}
	return ErrStaleUser
}

// SignIn issues the ordinary sign-in token for a staff member who just passed the staff codes, and
// returns the account for the website's session. A blocked account gets ErrStaffAccountBlocked.
func (a *StaffAccounts) SignIn(ctx context.Context, userID string) (string, any, error) {
	if a.svc == nil {
		return "", nil, errors.New("user service not available")
	}
	u, err := a.repo.FindUserByID(ctx, userID)
	if err != nil {
		return "", nil, err
	}
	if u == nil {
		return "", nil, ErrStaffAccountBlocked
	}
	if err := a.usable(ctx, u); err != nil {
		return "", nil, err
	}
	token, err := a.svc.GenerateToken(u)
	if err != nil {
		return "", nil, err
	}
	return token, u, nil
}

// RevokeSessions signs the account out everywhere (disable or force logout of a staff member).
func (a *StaffAccounts) RevokeSessions(ctx context.Context, userID string) error {
	if _, err := a.repo.BumpSessionVersion(ctx, userID); err != nil {
		return err
	}
	middleware.InvalidateSession(userID)
	return nil
}

func (a *StaffAccounts) usable(ctx context.Context, u *User) error {
	if u.AccountStatus == AccountSuspended && a.svc != nil {
		if err := a.svc.checkSuspension(ctx, u); err != nil {
			return ErrStaffAccountBlocked
		}
		return nil
	}
	if !IsActiveAccount(u.AccountStatus) {
		return ErrStaffAccountBlocked
	}
	return nil
}
