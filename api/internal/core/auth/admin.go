package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

// ErrUserNotFound means no user has the given email.
var ErrUserNotFound = errors.New("no user with this email")

// Admin runs account actions that only the lmctl admin CLI may do. It is
// separate from Service because each action changes the user and their
// sessions together, which needs a transaction and so the pool.
type Admin struct {
	pool *pgxpool.Pool
}

// NewAdmin returns an Admin backed by pool.
func NewAdmin(pool *pgxpool.Pool) *Admin {
	return &Admin{pool: pool}
}

// ResetPassword sets a new password for the user with this email and logs
// out every session they have. The password must meet the policy.
func (a *Admin) ResetPassword(ctx context.Context, email, newPassword string) error {
	if err := ValidatePasswordPolicy(newPassword); err != nil {
		return err
	}
	// Hash before the transaction opens: argon2id takes a moment and needs
	// no lock.
	hash, err := HashPassword(newPassword)
	if err != nil {
		return fmt.Errorf("hashing password: %w", err)
	}
	return pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		user, err := userByEmail(ctx, q, email)
		if err != nil {
			return err
		}
		if err := q.UpdateUserPassword(ctx, store.UpdateUserPasswordParams{ID: user.ID, PasswordHash: hash}); err != nil {
			return fmt.Errorf("updating password: %w", err)
		}
		if err := q.DeleteSessionsForUser(ctx, user.ID); err != nil {
			return fmt.Errorf("deleting sessions: %w", err)
		}
		return nil
	})
}

// DisableUser stops the user with this email from logging in and logs out
// every session they have. Running it again keeps the first disabled_at but
// still clears sessions.
func (a *Admin) DisableUser(ctx context.Context, email string) error {
	return pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		user, err := userByEmail(ctx, q, email)
		if err != nil {
			return err
		}
		if err := q.DisableUser(ctx, user.ID); err != nil {
			return fmt.Errorf("disabling user: %w", err)
		}
		if err := q.DeleteSessionsForUser(ctx, user.ID); err != nil {
			return fmt.Errorf("deleting sessions: %w", err)
		}
		return nil
	})
}

func userByEmail(ctx context.Context, q *store.Queries, email string) (store.User, error) {
	user, err := q.GetUserByEmail(ctx, strings.TrimSpace(email))
	if errors.Is(err, pgx.ErrNoRows) {
		return store.User{}, ErrUserNotFound
	}
	if err != nil {
		return store.User{}, fmt.Errorf("loading user: %w", err)
	}
	return user, nil
}
