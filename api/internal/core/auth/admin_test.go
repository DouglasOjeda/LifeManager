package auth_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DouglasOjeda/LifeManager/api/internal/core/auth"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/testutil"
	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

const newPassword = "a brand new password"

// loginTokens logs u in n times (each one a separate session) and returns
// the raw tokens.
func loginTokens(t *testing.T, svc *auth.Service, email string, n int) []string {
	t.Helper()
	tokens := make([]string, 0, n)
	for i := range n {
		token, _, err := svc.Login(t.Context(), email, password, "", "10.9.0."+string(rune('1'+i)))
		if err != nil {
			t.Fatalf("login %d: %v", i+1, err)
		}
		tokens = append(tokens, token)
	}
	return tokens
}

func sessionCount(t *testing.T, pool *pgxpool.Pool, userID uuid.UUID) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM sessions WHERE user_id = $1", userID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestResetPassword(t *testing.T) {
	t.Parallel()
	pool := testutil.NewTestDB(t)
	svc := auth.NewService(store.New(pool))
	admin := auth.NewAdmin(pool)
	ctx := t.Context()

	u := createUser(t, pool, store.HouseholdRoleOwner)
	other := createUser(t, pool, store.HouseholdRoleOwner)
	tokens := loginTokens(t, svc, u.Email, 2)
	otherTokens := loginTokens(t, svc, other.Email, 1)

	// Email lookup ignores case and surrounding spaces, like login.
	if err := admin.ResetPassword(ctx, "  "+strings.ToUpper(u.Email)+" ", newPassword); err != nil {
		t.Fatalf("ResetPassword: %v", err)
	}

	for i, token := range tokens {
		if _, err := svc.Authenticate(ctx, token); !errors.Is(err, auth.ErrInvalidSession) {
			t.Errorf("session %d after reset: err = %v, want ErrInvalidSession", i+1, err)
		}
	}
	if n := sessionCount(t, pool, u.ID); n != 0 {
		t.Errorf("%d sessions left for the user, want 0", n)
	}
	if _, _, err := svc.Login(ctx, u.Email, password, "", "10.8.0.1"); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Errorf("login with old password: err = %v, want ErrInvalidCredentials", err)
	}
	if _, _, err := svc.Login(ctx, u.Email, newPassword, "", "10.8.0.2"); err != nil {
		t.Errorf("login with new password: %v", err)
	}

	// Another user's sessions are untouched.
	if _, err := svc.Authenticate(ctx, otherTokens[0]); err != nil {
		t.Errorf("other user's session after reset: %v", err)
	}
}

func TestResetPasswordRejectsWeakPassword(t *testing.T) {
	t.Parallel()
	pool := testutil.NewTestDB(t)
	svc := auth.NewService(store.New(pool))
	u := createUser(t, pool, store.HouseholdRoleOwner)
	loginTokens(t, svc, u.Email, 1)

	err := auth.NewAdmin(pool).ResetPassword(t.Context(), u.Email, "short")
	var policy auth.PasswordPolicyError
	if !errors.As(err, &policy) {
		t.Fatalf("err = %v, want PasswordPolicyError", err)
	}
	// Nothing changed: the old password still works, the session stays.
	if n := sessionCount(t, pool, u.ID); n != 1 {
		t.Errorf("%d sessions, want 1", n)
	}
	if _, _, err := svc.Login(t.Context(), u.Email, password, "", "10.8.0.3"); err != nil {
		t.Errorf("login with old password: %v", err)
	}
}

func TestResetPasswordUnknownEmail(t *testing.T) {
	t.Parallel()
	pool := testutil.NewTestDB(t)
	err := auth.NewAdmin(pool).ResetPassword(t.Context(), "nobody@example.com", newPassword)
	if !errors.Is(err, auth.ErrUserNotFound) {
		t.Errorf("err = %v, want ErrUserNotFound", err)
	}
}

func TestDisableUser(t *testing.T) {
	t.Parallel()
	pool := testutil.NewTestDB(t)
	svc := auth.NewService(store.New(pool))
	admin := auth.NewAdmin(pool)
	ctx := t.Context()
	q := store.New(pool)

	u := createUser(t, pool, store.HouseholdRoleOwner)
	other := createUser(t, pool, store.HouseholdRoleOwner)
	tokens := loginTokens(t, svc, u.Email, 2)
	otherTokens := loginTokens(t, svc, other.Email, 1)

	if err := admin.DisableUser(ctx, u.Email); err != nil {
		t.Fatalf("DisableUser: %v", err)
	}
	for i, token := range tokens {
		if _, err := svc.Authenticate(ctx, token); !errors.Is(err, auth.ErrInvalidSession) {
			t.Errorf("session %d after disable: err = %v, want ErrInvalidSession", i+1, err)
		}
	}
	if n := sessionCount(t, pool, u.ID); n != 0 {
		t.Errorf("%d sessions left, want 0", n)
	}
	if _, _, err := svc.Login(ctx, u.Email, password, "", "10.8.0.4"); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Errorf("login after disable: err = %v, want ErrInvalidCredentials", err)
	}
	if _, err := svc.Authenticate(ctx, otherTokens[0]); err != nil {
		t.Errorf("other user's session after disable: %v", err)
	}

	first, err := q.GetUserByID(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if first.DisabledAt == nil {
		t.Fatal("disabled_at is not set")
	}

	// A session that sneaks in (inserted straight into the table) is still
	// cleared by a second run, which keeps the first disabled_at.
	insertSession(t, pool, u, first.DisabledAt.Add(auth.SessionTTL))
	if err := admin.DisableUser(ctx, u.Email); err != nil {
		t.Fatalf("second DisableUser: %v", err)
	}
	if n := sessionCount(t, pool, u.ID); n != 0 {
		t.Errorf("%d sessions after second disable, want 0", n)
	}
	second, err := q.GetUserByID(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if second.DisabledAt == nil || !second.DisabledAt.Equal(*first.DisabledAt) {
		t.Errorf("disabled_at = %v after second run, want %v", second.DisabledAt, first.DisabledAt)
	}
}

func TestDisableUserUnknownEmail(t *testing.T) {
	t.Parallel()
	pool := testutil.NewTestDB(t)
	if err := auth.NewAdmin(pool).DisableUser(t.Context(), "nobody@example.com"); !errors.Is(err, auth.ErrUserNotFound) {
		t.Errorf("err = %v, want ErrUserNotFound", err)
	}
}
