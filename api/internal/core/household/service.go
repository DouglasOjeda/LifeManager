// Package household manages households, their members and roles. In
// iteration 1 these actions are admin only, run through lmctl.
package household

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DouglasOjeda/LifeManager/api/internal/core/accounts"
	"github.com/DouglasOjeda/LifeManager/api/internal/core/auth"
	"github.com/DouglasOjeda/LifeManager/api/internal/core/categories"
	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

// Postgres error codes this package turns into its own errors.
const pgUniqueViolation = "23505"

var (
	// ErrEmailTaken means another user already has this email (case
	// insensitive).
	ErrEmailTaken = errors.New("a user with this email already exists")
	// ErrHouseholdNotFound means no household has this id.
	ErrHouseholdNotFound = errors.New("no household with this id")
	// ErrAlreadyMember means the user already belongs to the household.
	ErrAlreadyMember = errors.New("user is already a member of this household")
	// ErrNotMember means the user does not belong to the household.
	ErrNotMember = errors.New("user is not a member of this household")
	// ErrLastOwner means the change would leave the household with no owner.
	ErrLastOwner = errors.New("cannot demote the last owner of a household")
)

// ValidationError is a bad input with a message safe to show the caller.
type ValidationError struct{ Message string }

func (e ValidationError) Error() string { return e.Message }

// ParseRole turns "owner", "editor" or "viewer" (any case) into a Role.
func ParseRole(s string) (auth.Role, error) {
	switch r := auth.Role(strings.ToLower(strings.TrimSpace(s))); r {
	case auth.Owner, auth.Editor, auth.Viewer:
		return r, nil
	}
	return "", ValidationError{Message: fmt.Sprintf("role must be owner, editor or viewer, got %q", s)}
}

// Service runs the admin actions on households and members.
type Service struct {
	pool *pgxpool.Pool
}

// NewService returns a Service backed by pool. It needs the pool, not just
// queries, because most actions run in a transaction.
func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

// CreateUserParams describes a new user and where they belong. Exactly one
// of HouseholdName (create a new household) and HouseholdID (join an
// existing one) must be set.
type CreateUserParams struct {
	Email         string
	DisplayName   string
	Password      string
	HouseholdName string
	HouseholdID   uuid.UUID
	Role          auth.Role
}

// CreatedUser is what CreateUser made. It never holds the password.
type CreatedUser struct {
	UserID           uuid.UUID
	Email            string
	DisplayName      string
	HouseholdID      uuid.UUID
	HouseholdName    string
	Role             auth.Role
	CreatedHousehold bool
}

// CreateUser creates a user and their household membership in one
// transaction, so there is never a user who cannot log in for lack of a
// household. When HouseholdName is set it also creates that household.
func (s *Service) CreateUser(ctx context.Context, p CreateUserParams) (CreatedUser, error) {
	p.Email = strings.TrimSpace(p.Email)
	p.DisplayName = strings.TrimSpace(p.DisplayName)
	p.HouseholdName = strings.TrimSpace(p.HouseholdName)

	if err := validateEmail(p.Email); err != nil {
		return CreatedUser{}, err
	}
	if p.DisplayName == "" {
		return CreatedUser{}, ValidationError{Message: "name is required"}
	}
	newHousehold := p.HouseholdName != ""
	if newHousehold == (p.HouseholdID != uuid.Nil) {
		return CreatedUser{}, ValidationError{Message: "give exactly one of a new household name or an existing household id"}
	}
	role, err := ParseRole(string(p.Role))
	if err != nil {
		return CreatedUser{}, err
	}
	if err := auth.ValidatePasswordPolicy(p.Password); err != nil {
		return CreatedUser{}, err
	}
	// Hash before the transaction opens: argon2id takes a moment and needs
	// no lock.
	hash, err := auth.HashPassword(p.Password)
	if err != nil {
		return CreatedUser{}, fmt.Errorf("hashing password: %w", err)
	}

	out := CreatedUser{Role: role, CreatedHousehold: newHousehold}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)

		var household store.Household
		if newHousehold {
			household, err = q.CreateHousehold(ctx, p.HouseholdName)
			if err != nil {
				return fmt.Errorf("creating household: %w", err)
			}
			// Same transaction: a failed seed rolls back the household
			// and the user too.
			if err := accounts.SeedDefaults(ctx, q, household.ID); err != nil {
				return err
			}
			if err := categories.SeedDefaults(ctx, q, household.ID); err != nil {
				return err
			}
		} else {
			household, err = q.GetHousehold(ctx, p.HouseholdID)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrHouseholdNotFound
			}
			if err != nil {
				return fmt.Errorf("loading household: %w", err)
			}
		}

		user, err := q.CreateUser(ctx, store.CreateUserParams{
			Email:        p.Email,
			DisplayName:  p.DisplayName,
			PasswordHash: hash,
		})
		if isUniqueViolation(err) {
			return ErrEmailTaken
		}
		if err != nil {
			return fmt.Errorf("creating user: %w", err)
		}

		if _, err := q.AddHouseholdMember(ctx, store.AddHouseholdMemberParams{
			HouseholdID: household.ID,
			UserID:      user.ID,
			Role:        role,
		}); err != nil {
			return fmt.Errorf("adding membership: %w", err)
		}

		out.UserID = user.ID
		out.Email = user.Email
		out.DisplayName = user.DisplayName
		out.HouseholdID = household.ID
		out.HouseholdName = household.Name
		return nil
	})
	if err != nil {
		return CreatedUser{}, err
	}
	return out, nil
}

// AddMember adds an existing user to an existing household with role.
func (s *Service) AddMember(ctx context.Context, email string, householdID uuid.UUID, role auth.Role) error {
	role, err := ParseRole(string(role))
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		user, err := getUser(ctx, q, email)
		if err != nil {
			return err
		}
		if err := checkHousehold(ctx, q, householdID); err != nil {
			return err
		}
		_, err = q.AddHouseholdMember(ctx, store.AddHouseholdMemberParams{
			HouseholdID: householdID,
			UserID:      user.ID,
			Role:        role,
		})
		if isUniqueViolation(err) {
			return ErrAlreadyMember
		}
		if err != nil {
			return fmt.Errorf("adding membership: %w", err)
		}
		return nil
	})
}

// SetRole changes a member's role. It refuses to demote the household's
// last owner.
//
// The owner rows are locked first, so a second SetRole on the same
// household waits for this one to commit and then counts again. Without the
// lock, two runs demoting two different owners could each see two owners
// and together leave none.
func (s *Service) SetRole(ctx context.Context, email string, householdID uuid.UUID, role auth.Role) error {
	role, err := ParseRole(string(role))
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		user, err := getUser(ctx, q, email)
		if err != nil {
			return err
		}
		if err := checkHousehold(ctx, q, householdID); err != nil {
			return err
		}

		owners, err := q.LockHouseholdOwners(ctx, householdID)
		if err != nil {
			return fmt.Errorf("locking owners: %w", err)
		}
		current, err := q.GetMembership(ctx, store.GetMembershipParams{UserID: user.ID, HouseholdID: householdID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotMember
		}
		if err != nil {
			return fmt.Errorf("loading membership: %w", err)
		}
		if current == role {
			return nil
		}
		if current == auth.Owner && len(owners) <= 1 {
			return ErrLastOwner
		}

		n, err := q.UpdateMemberRole(ctx, store.UpdateMemberRoleParams{
			HouseholdID: householdID,
			UserID:      user.ID,
			Role:        role,
		})
		if err != nil {
			return fmt.Errorf("updating role: %w", err)
		}
		if n == 0 {
			return ErrNotMember
		}
		return nil
	})
}

// UserRow is one line of ListUsers: a user and one of their memberships.
// A user in no household has a zero HouseholdID and an empty Role.
type UserRow struct {
	UserID        uuid.UUID
	Email         string
	DisplayName   string
	HouseholdID   uuid.UUID
	HouseholdName string
	Role          auth.Role
	DisabledAt    *time.Time
}

// ListUsers returns every user in every household, one row per membership.
// This crosses households on purpose: it is for the lmctl admin only and
// must never back an HTTP endpoint.
func (s *Service) ListUsers(ctx context.Context) ([]UserRow, error) {
	rows, err := store.New(s.pool).ListAllUsersWithMemberships(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing users: %w", err)
	}
	out := make([]UserRow, 0, len(rows))
	for _, r := range rows {
		row := UserRow{
			UserID:      r.UserID,
			Email:       r.Email,
			DisplayName: r.DisplayName,
			DisabledAt:  r.DisabledAt,
		}
		if r.HouseholdID.Valid {
			row.HouseholdID = r.HouseholdID.UUID
		}
		if r.HouseholdName.Valid {
			row.HouseholdName = r.HouseholdName.String
		}
		if r.Role.Valid {
			row.Role = r.Role.HouseholdRole
		}
		out = append(out, row)
	}
	return out, nil
}

func validateEmail(email string) error {
	if email == "" {
		return ValidationError{Message: "email is required"}
	}
	at := strings.Index(email, "@")
	if at <= 0 || at == len(email)-1 || strings.ContainsAny(email, " \t\r\n") {
		return ValidationError{Message: fmt.Sprintf("email %q does not look like an email address", email)}
	}
	return nil
}

func getUser(ctx context.Context, q *store.Queries, email string) (store.User, error) {
	user, err := q.GetUserByEmail(ctx, strings.TrimSpace(email))
	if errors.Is(err, pgx.ErrNoRows) {
		return store.User{}, auth.ErrUserNotFound
	}
	if err != nil {
		return store.User{}, fmt.Errorf("loading user: %w", err)
	}
	return user, nil
}

func checkHousehold(ctx context.Context, q *store.Queries, id uuid.UUID) error {
	_, err := q.GetHousehold(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrHouseholdNotFound
	}
	if err != nil {
		return fmt.Errorf("loading household: %w", err)
	}
	return nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation
}
