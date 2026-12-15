package auth_test

import (
	"crypto/sha256"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DouglasOjeda/LifeManager/api/internal/platform/testutil"
	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

func createSession(t *testing.T, pool *pgxpool.Pool, token string, userID, householdID uuid.UUID, expiresAt time.Time) store.Session {
	t.Helper()
	hash := sha256.Sum256([]byte(token))
	s, err := store.New(pool).CreateSession(t.Context(), store.CreateSessionParams{
		TokenHash:   hash[:],
		UserID:      userID,
		HouseholdID: householdID,
		ExpiresAt:   pgtype.Timestamptz{Time: expiresAt, Valid: true},
	})
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	return s
}

func lookup(t *testing.T, pool *pgxpool.Pool, token string) (store.GetSessionByTokenHashRow, error) {
	t.Helper()
	hash := sha256.Sum256([]byte(token))
	return store.New(pool).GetSessionByTokenHash(t.Context(), hash[:])
}

func TestGetSessionByTokenHash(t *testing.T) {
	t.Parallel()
	pool := testutil.NewTestDB(t)
	householdID, userID := testutil.CreateHouseholdWithUser(t, pool, store.HouseholdRoleOwner)
	session := createSession(t, pool, "valid-token", userID, householdID, time.Now().Add(time.Hour))

	got, err := lookup(t, pool, "valid-token")
	if err != nil {
		t.Fatalf("GetSessionByTokenHash: %v", err)
	}
	if got.ID != session.ID || got.UserID != userID || got.HouseholdID != householdID || got.Email == "" {
		t.Errorf("session row = %+v, want session %s for user %s with user fields", got, session.ID, userID)
	}

	if _, err := lookup(t, pool, "other-token"); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("unknown token error = %v, want pgx.ErrNoRows", err)
	}
}

func TestGetSessionByTokenHashSkipsExpired(t *testing.T) {
	t.Parallel()
	pool := testutil.NewTestDB(t)
	householdID, userID := testutil.CreateHouseholdWithUser(t, pool, store.HouseholdRoleOwner)
	createSession(t, pool, "expired-token", userID, householdID, time.Now().Add(-time.Minute))

	if _, err := lookup(t, pool, "expired-token"); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("expired session error = %v, want pgx.ErrNoRows", err)
	}
}

func TestGetSessionByTokenHashSkipsDisabledUser(t *testing.T) {
	t.Parallel()
	pool := testutil.NewTestDB(t)
	householdID, userID := testutil.CreateHouseholdWithUser(t, pool, store.HouseholdRoleOwner)
	createSession(t, pool, "disabled-token", userID, householdID, time.Now().Add(time.Hour))

	if err := store.New(pool).DisableUser(t.Context(), userID); err != nil {
		t.Fatalf("DisableUser: %v", err)
	}
	if _, err := lookup(t, pool, "disabled-token"); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("disabled user session error = %v, want pgx.ErrNoRows", err)
	}
}

func TestDeleteExpiredSessionsKeepsLiveOnes(t *testing.T) {
	t.Parallel()
	pool := testutil.NewTestDB(t)
	householdID, userID := testutil.CreateHouseholdWithUser(t, pool, store.HouseholdRoleOwner)
	createSession(t, pool, "live-token", userID, householdID, time.Now().Add(time.Hour))
	createSession(t, pool, "old-token", userID, householdID, time.Now().Add(-time.Hour))

	deleted, err := store.New(pool).DeleteExpiredSessions(t.Context())
	if err != nil {
		t.Fatalf("DeleteExpiredSessions: %v", err)
	}
	if deleted != 1 {
		t.Errorf("deleted %d sessions, want 1", deleted)
	}
	if _, err := lookup(t, pool, "live-token"); err != nil {
		t.Errorf("live session lookup after cleanup: %v", err)
	}
}
