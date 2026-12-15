package testutil

import (
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

// UnusableHash goes in users.password_hash for test users that never log in.
// It is not a valid argon2id string, so no password matches it.
const UnusableHash = "not-a-real-hash"

// CreateHouseholdWithUser creates a household and a user who belongs to it
// with the given role. Every call gets a fresh, unique email, so one test can
// build as many households as it needs (for example A and B for cross
// household tests).
//
// The user's password_hash is UnusableHash, so this user cannot log in with
// a password.
func CreateHouseholdWithUser(t *testing.T, pool *pgxpool.Pool, role store.HouseholdRole) (householdID, userID uuid.UUID) {
	t.Helper()
	ctx := t.Context()
	q := store.New(pool)
	suffix := randomHex(t, 6)

	user, err := q.CreateUser(ctx, store.CreateUserParams{
		Email:        "user-" + suffix + "@example.com",
		DisplayName:  "Test User " + suffix,
		PasswordHash: UnusableHash,
	})
	if err != nil {
		t.Fatalf("creating test user: %v", err)
	}

	household, err := q.CreateHousehold(ctx, "Test Household "+suffix)
	if err != nil {
		t.Fatalf("creating test household: %v", err)
	}

	if _, err := q.AddHouseholdMember(ctx, store.AddHouseholdMemberParams{
		HouseholdID: household.ID,
		UserID:      user.ID,
		Role:        role,
	}); err != nil {
		t.Fatalf("adding test user to household: %v", err)
	}

	return household.ID, user.ID
}
