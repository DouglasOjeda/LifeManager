package household_test

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/DouglasOjeda/LifeManager/api/internal/platform/testutil"
	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

func TestCreateHouseholdWithOwner(t *testing.T) {
	t.Parallel()
	pool := testutil.NewTestDB(t)
	ctx := t.Context()
	q := store.New(pool)

	user, err := q.CreateUser(ctx, store.CreateUserParams{
		Email:        "douglas@example.com",
		DisplayName:  "Douglas",
		PasswordHash: testutil.UnusableHash,
	})
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	household, err := q.CreateHousehold(ctx, "Ojeda")
	if err != nil {
		t.Fatalf("CreateHousehold: %v", err)
	}
	if _, err := q.AddHouseholdMember(ctx, store.AddHouseholdMemberParams{
		HouseholdID: household.ID,
		UserID:      user.ID,
		Role:        store.HouseholdRoleOwner,
	}); err != nil {
		t.Fatalf("AddHouseholdMember: %v", err)
	}

	role, err := q.GetMembership(ctx, store.GetMembershipParams{UserID: user.ID, HouseholdID: household.ID})
	if err != nil {
		t.Fatalf("GetMembership: %v", err)
	}
	if role != store.HouseholdRoleOwner {
		t.Errorf("role = %q, want owner", role)
	}

	memberships, err := q.ListMembershipsForUser(ctx, user.ID)
	if err != nil {
		t.Fatalf("ListMembershipsForUser: %v", err)
	}
	if len(memberships) != 1 {
		t.Fatalf("got %d memberships, want 1", len(memberships))
	}
	if m := memberships[0]; m.HouseholdID != household.ID || m.HouseholdName != "Ojeda" || m.Role != store.HouseholdRoleOwner {
		t.Errorf("membership = %+v, want household %s named Ojeda as owner", m, household.ID)
	}

	members, err := q.ListHouseholdMembers(ctx, household.ID)
	if err != nil {
		t.Fatalf("ListHouseholdMembers: %v", err)
	}
	if len(members) != 1 || members[0].UserID != user.ID || members[0].Email != "douglas@example.com" {
		t.Errorf("members = %+v, want only douglas@example.com", members)
	}
}

func TestCreateHouseholdWithUserHelper(t *testing.T) {
	t.Parallel()
	pool := testutil.NewTestDB(t)
	q := store.New(pool)

	for _, want := range []store.HouseholdRole{
		store.HouseholdRoleOwner,
		store.HouseholdRoleEditor,
		store.HouseholdRoleViewer,
	} {
		householdID, userID := testutil.CreateHouseholdWithUser(t, pool, want)
		got, err := q.GetMembership(t.Context(), store.GetMembershipParams{UserID: userID, HouseholdID: householdID})
		if err != nil {
			t.Fatalf("GetMembership(%s): %v", want, err)
		}
		if got != want {
			t.Errorf("role = %q, want %q", got, want)
		}
	}
}

func TestMembershipIsScopedToHousehold(t *testing.T) {
	t.Parallel()
	pool := testutil.NewTestDB(t)
	q := store.New(pool)

	householdA, userA := testutil.CreateHouseholdWithUser(t, pool, store.HouseholdRoleOwner)
	householdB, userB := testutil.CreateHouseholdWithUser(t, pool, store.HouseholdRoleOwner)

	_, err := q.GetMembership(t.Context(), store.GetMembershipParams{UserID: userA, HouseholdID: householdB})
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("GetMembership(user A, household B) error = %v, want pgx.ErrNoRows", err)
	}

	members, err := q.ListHouseholdMembers(t.Context(), householdA)
	if err != nil {
		t.Fatalf("ListHouseholdMembers: %v", err)
	}
	for _, m := range members {
		if m.UserID == userB {
			t.Errorf("household A lists user B as a member")
		}
	}
}

func TestEmailIsUniqueIgnoringCase(t *testing.T) {
	t.Parallel()
	pool := testutil.NewTestDB(t)
	ctx := t.Context()
	q := store.New(pool)

	first, err := q.CreateUser(ctx, store.CreateUserParams{
		Email:        "A@x.com",
		DisplayName:  "First",
		PasswordHash: testutil.UnusableHash,
	})
	if err != nil {
		t.Fatalf("CreateUser(A@x.com): %v", err)
	}

	_, err = q.CreateUser(ctx, store.CreateUserParams{
		Email:        "a@x.com",
		DisplayName:  "Second",
		PasswordHash: testutil.UnusableHash,
	})
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		t.Fatalf("CreateUser(a@x.com) error = %v, want unique violation (23505)", err)
	}

	found, err := q.GetUserByEmail(ctx, "a@X.COM")
	if err != nil {
		t.Fatalf("GetUserByEmail(a@X.COM): %v", err)
	}
	if found.ID != first.ID {
		t.Errorf("GetUserByEmail found %s, want %s", found.ID, first.ID)
	}
}
