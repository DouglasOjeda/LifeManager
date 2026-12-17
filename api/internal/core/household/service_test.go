package household_test

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DouglasOjeda/LifeManager/api/internal/core/auth"
	"github.com/DouglasOjeda/LifeManager/api/internal/core/household"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/testutil"
	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

const goodPassword = "a perfectly fine password"

func count(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func roleOf(t *testing.T, pool *pgxpool.Pool, userID, householdID uuid.UUID) store.HouseholdRole {
	t.Helper()
	r, err := store.New(pool).GetMembership(t.Context(), store.GetMembershipParams{UserID: userID, HouseholdID: householdID})
	if err != nil {
		t.Fatalf("GetMembership: %v", err)
	}
	return r
}

func emailOf(t *testing.T, pool *pgxpool.Pool, userID uuid.UUID) string {
	t.Helper()
	u, err := store.New(pool).GetUserByID(t.Context(), userID)
	if err != nil {
		t.Fatal(err)
	}
	return u.Email
}

func TestCreateUserThenLogIn(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	svc := household.NewService(srv.Pool)

	u, err := svc.CreateUser(t.Context(), household.CreateUserParams{
		Email:         " Douglas@Example.com ",
		DisplayName:   "Douglas",
		Password:      goodPassword,
		HouseholdName: "Ojeda",
		Role:          auth.Owner,
	})
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if u.Email != "Douglas@Example.com" || u.HouseholdName != "Ojeda" || u.Role != auth.Owner || !u.CreatedHousehold {
		t.Errorf("created = %+v", u)
	}

	// Log in through the real API (ticket 007), with the email in another
	// case.
	body := `{"email":"douglas@example.com","password":"` + goodPassword + `"}`
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+"/api/v1/auth/login", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Origin", testutil.AppOrigin)
	req.Header.Set("Content-Type", "application/json")
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login status = %d: %s", resp.StatusCode, b)
	}
	if !strings.Contains(string(b), u.HouseholdID.String()) || !strings.Contains(string(b), `"owner"`) {
		t.Errorf("login body = %s, want household %s and role owner", b, u.HouseholdID)
	}

	// The stored hash is argon2id, never the password itself.
	var hash string
	if err := srv.Pool.QueryRow(t.Context(), "SELECT password_hash FROM users WHERE id = $1", u.UserID).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$") || strings.Contains(hash, goodPassword) {
		t.Errorf("password_hash = %q, want an argon2id hash", hash)
	}

	// A new household starts with one "Cash" account so quick add works.
	if n := count(t, srv.Pool, "SELECT count(*) FROM financial_accounts WHERE household_id = $1", u.HouseholdID); n != 1 {
		t.Errorf("%d accounts in the new household, want 1", n)
	}
	if n := count(t, srv.Pool, "SELECT count(*) FROM financial_accounts WHERE household_id = $1 AND name = 'Cash' AND type = 'cash' AND archived_at IS NULL", u.HouseholdID); n != 1 {
		t.Errorf("no active Cash account of type cash in the new household")
	}
	// And the fixed parent categories with their starter subcategories.
	if n := count(t, srv.Pool, "SELECT count(*) FROM categories WHERE household_id = $1 AND parent_id IS NULL", u.HouseholdID); n != 11 {
		t.Errorf("%d parent categories in the new household, want 11", n)
	}
	if n := count(t, srv.Pool, "SELECT count(*) FROM categories WHERE household_id = $1 AND parent_id IS NOT NULL", u.HouseholdID); n != 30 {
		t.Errorf("%d subcategories in the new household, want 30", n)
	}
}

func TestCreateUserInExistingHousehold(t *testing.T) {
	t.Parallel()
	pool := testutil.NewTestDB(t)
	svc := household.NewService(pool)
	householdID, _ := testutil.CreateHouseholdWithUser(t, pool, auth.Owner)

	u, err := svc.CreateUser(t.Context(), household.CreateUserParams{
		Email:       "rayna@example.com",
		DisplayName: "Rayna",
		Password:    goodPassword,
		HouseholdID: householdID,
		Role:        auth.Viewer,
	})
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if u.HouseholdID != householdID || u.CreatedHousehold {
		t.Errorf("created = %+v, want to join %s", u, householdID)
	}
	if got := roleOf(t, pool, u.UserID, householdID); got != auth.Viewer {
		t.Errorf("role = %q, want viewer", got)
	}
	if n := count(t, pool, "SELECT count(*) FROM households"); n != 1 {
		t.Errorf("%d households, want 1 (no new one)", n)
	}
	// Joining a household seeds nothing.
	if n := count(t, pool, "SELECT count(*) FROM financial_accounts"); n != 0 {
		t.Errorf("%d accounts, want 0 when joining an existing household", n)
	}
	if n := count(t, pool, "SELECT count(*) FROM categories"); n != 0 {
		t.Errorf("%d categories, want 0 when joining an existing household", n)
	}
}

func TestCreateUserValidation(t *testing.T) {
	t.Parallel()
	pool := testutil.NewTestDB(t)
	svc := household.NewService(pool)

	valid := household.CreateUserParams{
		Email:         "a@example.com",
		DisplayName:   "A",
		Password:      goodPassword,
		HouseholdName: "A household",
		Role:          auth.Owner,
	}
	tests := []struct {
		name   string
		change func(p *household.CreateUserParams)
		policy bool // want a PasswordPolicyError instead of a ValidationError
	}{
		{"empty email", func(p *household.CreateUserParams) { p.Email = " " }, false},
		{"email without @", func(p *household.CreateUserParams) { p.Email = "example.com" }, false},
		{"email with space", func(p *household.CreateUserParams) { p.Email = "a b@example.com" }, false},
		{"empty name", func(p *household.CreateUserParams) { p.DisplayName = "  " }, false},
		{"no household", func(p *household.CreateUserParams) { p.HouseholdName = "" }, false},
		{"both households", func(p *household.CreateUserParams) { p.HouseholdID = uuid.New() }, false},
		{"bad role", func(p *household.CreateUserParams) { p.Role = "admin" }, false},
		{"short password", func(p *household.CreateUserParams) { p.Password = "elevenchars" }, true},
		{"long password", func(p *household.CreateUserParams) { p.Password = strings.Repeat("x", 129) }, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := valid
			tt.change(&p)
			_, err := svc.CreateUser(t.Context(), p)
			var verr household.ValidationError
			var perr auth.PasswordPolicyError
			if tt.policy && !errors.As(err, &perr) {
				t.Errorf("err = %v, want PasswordPolicyError", err)
			}
			if !tt.policy && !errors.As(err, &verr) {
				t.Errorf("err = %v, want ValidationError", err)
			}
		})
	}
	if n := count(t, pool, "SELECT count(*) FROM users"); n != 0 {
		t.Errorf("%d users created by invalid input, want 0", n)
	}
	if n := count(t, pool, "SELECT count(*) FROM households"); n != 0 {
		t.Errorf("%d households created by invalid input, want 0", n)
	}
}

func TestCreateUserDuplicateEmailRollsBack(t *testing.T) {
	t.Parallel()
	pool := testutil.NewTestDB(t)
	svc := household.NewService(pool)
	_, userID := testutil.CreateHouseholdWithUser(t, pool, auth.Owner)
	email := strings.ToUpper(emailOf(t, pool, userID))

	_, err := svc.CreateUser(t.Context(), household.CreateUserParams{
		Email:         email,
		DisplayName:   "Dup",
		Password:      goodPassword,
		HouseholdName: "Should not exist",
		Role:          auth.Owner,
	})
	if !errors.Is(err, household.ErrEmailTaken) {
		t.Fatalf("err = %v, want ErrEmailTaken", err)
	}
	if n := count(t, pool, "SELECT count(*) FROM households WHERE name = 'Should not exist'"); n != 0 {
		t.Errorf("the new household was kept after the user insert failed")
	}
	// The seeds ran before the user insert and rolled back with it.
	if n := count(t, pool, "SELECT count(*) FROM categories"); n != 0 {
		t.Errorf("%d categories kept after the user insert failed, want 0", n)
	}
}

func TestCreateUserUnknownHousehold(t *testing.T) {
	t.Parallel()
	pool := testutil.NewTestDB(t)
	_, err := household.NewService(pool).CreateUser(t.Context(), household.CreateUserParams{
		Email:       "a@example.com",
		DisplayName: "A",
		Password:    goodPassword,
		HouseholdID: uuid.New(),
		Role:        auth.Owner,
	})
	if !errors.Is(err, household.ErrHouseholdNotFound) {
		t.Fatalf("err = %v, want ErrHouseholdNotFound", err)
	}
	if n := count(t, pool, "SELECT count(*) FROM users"); n != 0 {
		t.Errorf("%d users, want 0", n)
	}
}

func TestAddMember(t *testing.T) {
	t.Parallel()
	pool := testutil.NewTestDB(t)
	svc := household.NewService(pool)
	ctx := t.Context()
	householdA, _ := testutil.CreateHouseholdWithUser(t, pool, auth.Owner)
	householdB, userB := testutil.CreateHouseholdWithUser(t, pool, auth.Owner)
	emailB := emailOf(t, pool, userB)

	if err := svc.AddMember(ctx, emailB, householdA, auth.Editor); err != nil {
		t.Fatalf("AddMember: %v", err)
	}
	if got := roleOf(t, pool, userB, householdA); got != auth.Editor {
		t.Errorf("role in A = %q, want editor", got)
	}
	// Joining A does not change B's role in B.
	if got := roleOf(t, pool, userB, householdB); got != auth.Owner {
		t.Errorf("role in B = %q, want owner", got)
	}

	tests := []struct {
		name      string
		email     string
		household uuid.UUID
		role      auth.Role
		want      error
	}{
		{"already a member", emailB, householdA, auth.Viewer, household.ErrAlreadyMember},
		{"unknown user", "nobody@example.com", householdA, auth.Viewer, auth.ErrUserNotFound},
		{"unknown household", emailB, uuid.New(), auth.Viewer, household.ErrHouseholdNotFound},
	}
	for _, tt := range tests {
		if err := svc.AddMember(ctx, tt.email, tt.household, tt.role); !errors.Is(err, tt.want) {
			t.Errorf("%s: err = %v, want %v", tt.name, err, tt.want)
		}
	}
	var verr household.ValidationError
	if err := svc.AddMember(ctx, emailB, householdA, "boss"); !errors.As(err, &verr) {
		t.Errorf("bad role: err = %v, want ValidationError", err)
	}
}

func TestSetRole(t *testing.T) {
	t.Parallel()
	pool := testutil.NewTestDB(t)
	svc := household.NewService(pool)
	ctx := t.Context()

	householdID, ownerID := testutil.CreateHouseholdWithUser(t, pool, auth.Owner)
	ownerEmail := emailOf(t, pool, ownerID)
	_, otherID := testutil.CreateHouseholdWithUser(t, pool, auth.Owner)
	otherEmail := emailOf(t, pool, otherID)

	// The only owner cannot be demoted.
	if err := svc.SetRole(ctx, ownerEmail, householdID, auth.Editor); !errors.Is(err, household.ErrLastOwner) {
		t.Fatalf("demote only owner: err = %v, want ErrLastOwner", err)
	}
	// Setting the role it already has is fine.
	if err := svc.SetRole(ctx, ownerEmail, householdID, auth.Owner); err != nil {
		t.Errorf("owner to owner: %v", err)
	}
	// Not a member of this household.
	if err := svc.SetRole(ctx, otherEmail, householdID, auth.Viewer); !errors.Is(err, household.ErrNotMember) {
		t.Errorf("non member: err = %v, want ErrNotMember", err)
	}

	// With a second owner, the first can step down, and then the second is
	// the last owner.
	if err := svc.AddMember(ctx, otherEmail, householdID, auth.Viewer); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetRole(ctx, otherEmail, householdID, auth.Owner); err != nil {
		t.Fatalf("promote viewer: %v", err)
	}
	if err := svc.SetRole(ctx, ownerEmail, householdID, auth.Viewer); err != nil {
		t.Fatalf("demote one of two owners: %v", err)
	}
	if got := roleOf(t, pool, ownerID, householdID); got != auth.Viewer {
		t.Errorf("role = %q, want viewer", got)
	}
	if err := svc.SetRole(ctx, otherEmail, householdID, auth.Editor); !errors.Is(err, household.ErrLastOwner) {
		t.Errorf("demote new last owner: err = %v, want ErrLastOwner", err)
	}
	// Non owners can move between editor and viewer freely.
	if err := svc.SetRole(ctx, ownerEmail, householdID, auth.Editor); err != nil {
		t.Errorf("viewer to editor: %v", err)
	}

	if err := svc.SetRole(ctx, "nobody@example.com", householdID, auth.Viewer); !errors.Is(err, auth.ErrUserNotFound) {
		t.Errorf("unknown user: err = %v, want ErrUserNotFound", err)
	}
	if err := svc.SetRole(ctx, ownerEmail, uuid.New(), auth.Viewer); !errors.Is(err, household.ErrHouseholdNotFound) {
		t.Errorf("unknown household: err = %v, want ErrHouseholdNotFound", err)
	}
}

// Two owners demoting each other at the same moment must not leave the
// household with no owner: exactly one demotion wins.
func TestSetRoleConcurrentDemotionsKeepAnOwner(t *testing.T) {
	t.Parallel()
	pool := testutil.NewTestDB(t)
	svc := household.NewService(pool)
	ctx := t.Context()

	for round := range 10 {
		householdID, firstID := testutil.CreateHouseholdWithUser(t, pool, auth.Owner)
		_, secondID := testutil.CreateHouseholdWithUser(t, pool, auth.Viewer)
		emails := []string{emailOf(t, pool, firstID), emailOf(t, pool, secondID)}
		if err := svc.AddMember(ctx, emails[1], householdID, auth.Owner); err != nil {
			t.Fatal(err)
		}

		errs := make([]error, 2)
		var wg sync.WaitGroup
		start := make(chan struct{})
		for i, email := range emails {
			wg.Go(func() {
				<-start
				errs[i] = svc.SetRole(ctx, email, householdID, auth.Editor)
			})
		}
		close(start)
		wg.Wait()

		var ok, lastOwner int
		for _, err := range errs {
			switch {
			case err == nil:
				ok++
			case errors.Is(err, household.ErrLastOwner):
				lastOwner++
			default:
				t.Fatalf("round %d: unexpected error %v", round, err)
			}
		}
		if ok != 1 || lastOwner != 1 {
			t.Errorf("round %d: %d succeeded and %d refused, want 1 and 1", round, ok, lastOwner)
		}
		owners := count(t, pool, "SELECT count(*) FROM household_members WHERE household_id = $1 AND role = 'owner'", householdID)
		if owners != 1 {
			t.Fatalf("round %d: %d owners left, want 1", round, owners)
		}
	}
}

func TestListUsers(t *testing.T) {
	t.Parallel()
	pool := testutil.NewTestDB(t)
	svc := household.NewService(pool)
	ctx := t.Context()

	a, err := svc.CreateUser(ctx, household.CreateUserParams{
		Email: "a@example.com", DisplayName: "A", Password: goodPassword, HouseholdName: "Alpha", Role: auth.Owner,
	})
	if err != nil {
		t.Fatal(err)
	}
	b, err := svc.CreateUser(ctx, household.CreateUserParams{
		Email: "b@example.com", DisplayName: "B", Password: goodPassword, HouseholdName: "Beta", Role: auth.Owner,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.AddMember(ctx, "b@example.com", a.HouseholdID, auth.Viewer); err != nil {
		t.Fatal(err)
	}
	if err := auth.NewAdmin(pool).DisableUser(ctx, "a@example.com"); err != nil {
		t.Fatal(err)
	}
	// A user with no membership (only possible by hand) still shows.
	if _, err := store.New(pool).CreateUser(ctx, store.CreateUserParams{
		Email: "lonely@example.com", DisplayName: "Lonely", PasswordHash: testutil.UnusableHash,
	}); err != nil {
		t.Fatal(err)
	}

	rows, err := svc.ListUsers(ctx)
	if err != nil {
		t.Fatalf("ListUsers: %v", err)
	}
	type line struct {
		email, household string
		role             auth.Role
		disabled         bool
	}
	var got []line
	for _, r := range rows {
		got = append(got, line{r.Email, r.HouseholdName, r.Role, r.DisabledAt != nil})
	}
	want := []line{
		{"a@example.com", "Alpha", auth.Owner, true},
		{"b@example.com", "Alpha", auth.Viewer, false},
		{"b@example.com", "Beta", auth.Owner, false},
		{"lonely@example.com", "", "", false},
	}
	if len(got) != len(want) {
		t.Fatalf("rows = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("row %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	if rows[2].HouseholdID != b.HouseholdID || rows[3].HouseholdID != uuid.Nil {
		t.Errorf("household ids = %s, %s, want %s and none", rows[2].HouseholdID, rows[3].HouseholdID, b.HouseholdID)
	}
}

func TestParseRole(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]auth.Role{"owner": auth.Owner, " Editor ": auth.Editor, "VIEWER": auth.Viewer} {
		got, err := household.ParseRole(in)
		if err != nil || got != want {
			t.Errorf("ParseRole(%q) = %q, %v, want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "admin", "owners"} {
		var verr household.ValidationError
		if _, err := household.ParseRole(in); !errors.As(err, &verr) {
			t.Errorf("ParseRole(%q) err = %v, want ValidationError", in, err)
		}
	}
}
