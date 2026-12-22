package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

// Session lifetime: 30 days, extended on use once less than 15 days remain.
const (
	SessionTTL       = 30 * 24 * time.Hour
	sessionRenewWhen = 15 * 24 * time.Hour
	touchEvery       = time.Minute
	maxUserAgentLen  = 512
)

// Role is a household member's role.
type Role = store.HouseholdRole

// Roles.
const (
	Owner  = store.HouseholdRoleOwner
	Editor = store.HouseholdRoleEditor
	Viewer = store.HouseholdRoleViewer
)

var (
	// ErrInvalidCredentials is returned for a wrong password, an unknown
	// email and a disabled user alike, so callers cannot tell them apart.
	ErrInvalidCredentials = errors.New("invalid email or password")
	// ErrRateLimited means too many failed logins for this IP or email.
	ErrRateLimited = errors.New("too many failed login attempts")
	// ErrNoHousehold means the password was right but the user belongs to
	// no household, so there is nothing to log in to.
	ErrNoHousehold = errors.New("user has no household")
	// ErrInvalidSession means the token is unknown, expired, belongs to a
	// disabled user, or the user left the session's household.
	ErrInvalidSession = errors.New("invalid session")
)

// dummyHash is checked when the email is unknown, so a login for a missing
// user costs the same time as one with a wrong password. It uses the same
// params as HashPassword and matches no password anyone would type.
const dummyHash = "$argon2id$v=19$m=65536,t=2,p=2$sBuyJEnqEtY5X9QuJH8Gcw$kFOr5yzbvR9xWnc8P7GHf2q5nwikkA+VjQOC2QfHT2E"

// Principal is the logged in user on a request.
type Principal struct {
	UserID        uuid.UUID
	HouseholdID   uuid.UUID
	HouseholdName string
	Role          Role
	Email         string
	DisplayName   string
	SessionID     uuid.UUID
}

// Service runs login, session checks and logout.
type Service struct {
	q       *store.Queries
	now     func() time.Time
	limiter *limiter
}

// NewService returns a Service backed by q.
func NewService(q *store.Queries) *Service {
	return &Service{
		q:       q,
		now:     time.Now,
		limiter: newLimiter(loginMaxFailures, loginWindow, time.Now),
	}
}

// Login checks email and password and creates a session. It returns the raw
// token for the cookie and the new session's principal.
func (s *Service) Login(ctx context.Context, email, password, userAgent, ip string) (string, Principal, error) {
	email = strings.TrimSpace(email)
	emailKey := "email:" + strings.ToLower(email)
	ipKey := ipLimitKey(ip)
	// The attempt counts as a failure from the start; only a successful
	// login gives it back.
	if !s.limiter.reserve(ipKey, emailKey) {
		return "", Principal{}, ErrRateLimited
	}
	fail := func() (string, Principal, error) {
		return "", Principal{}, ErrInvalidCredentials
	}

	// No stored password is longer than the policy allows, so skip the
	// hash for oversized input. This does not depend on the email, so it
	// reveals nothing about which accounts exist.
	if len(password) > 4*MaxPasswordLen {
		return fail()
	}

	user, err := s.q.GetUserByEmail(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		_, _ = VerifyPassword(password, dummyHash)
		return fail()
	}
	if err != nil {
		return "", Principal{}, fmt.Errorf("loading user: %w", err)
	}

	ok, err := VerifyPassword(password, user.PasswordHash)
	if err != nil {
		// A user with an unusable hash (test users, or a broken row)
		// cannot log in. Spend the same time as a real check.
		_, _ = VerifyPassword(password, dummyHash)
		return fail()
	}
	if !ok || user.DisabledAt != nil {
		return fail()
	}

	memberships, err := s.q.ListMembershipsForUser(ctx, user.ID)
	if err != nil {
		return "", Principal{}, fmt.Errorf("loading memberships: %w", err)
	}
	if len(memberships) == 0 {
		return "", Principal{}, ErrNoHousehold
	}
	m := memberships[0]

	token, hash := NewSessionToken()
	session, err := s.q.CreateSession(ctx, store.CreateSessionParams{
		TokenHash:   hash,
		UserID:      user.ID,
		HouseholdID: m.HouseholdID,
		ExpiresAt:   s.now().Add(SessionTTL),
		UserAgent:   cleanUserAgent(userAgent),
		Ip:          parseIP(ip),
	})
	if err != nil {
		return "", Principal{}, fmt.Errorf("creating session: %w", err)
	}
	s.limiter.reset(emailKey)
	s.limiter.refund(ipKey)

	return token, Principal{
		UserID:        user.ID,
		HouseholdID:   m.HouseholdID,
		HouseholdName: m.HouseholdName,
		Role:          m.Role,
		Email:         user.Email,
		DisplayName:   user.DisplayName,
		SessionID:     session.ID,
	}, nil
}

// Authenticate turns a cookie token into a Principal. The role is read
// fresh from household_members every time. When less than 15 days remain
// the session is extended to 30 days again; last_seen_at is written at most
// once a minute.
func (s *Service) Authenticate(ctx context.Context, token string) (Principal, error) {
	if token == "" {
		return Principal{}, ErrInvalidSession
	}
	row, err := s.q.GetSessionByTokenHash(ctx, HashToken(token))
	if errors.Is(err, pgx.ErrNoRows) {
		return Principal{}, ErrInvalidSession
	}
	if err != nil {
		return Principal{}, fmt.Errorf("loading session: %w", err)
	}

	role, err := s.q.GetMembership(ctx, store.GetMembershipParams{UserID: row.UserID, HouseholdID: row.HouseholdID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Principal{}, ErrInvalidSession
	}
	if err != nil {
		return Principal{}, fmt.Errorf("loading membership: %w", err)
	}

	now := s.now()
	renew := row.ExpiresAt.Sub(now) < sessionRenewWhen
	if renew || now.Sub(row.LastSeenAt) >= touchEvery {
		expires := row.ExpiresAt
		if renew {
			expires = now.Add(SessionTTL)
		}
		if err := s.q.TouchSession(ctx, store.TouchSessionParams{ID: row.ID, LastSeenAt: now, ExpiresAt: expires}); err != nil {
			return Principal{}, fmt.Errorf("touching session: %w", err)
		}
	}

	return Principal{
		UserID:        row.UserID,
		HouseholdID:   row.HouseholdID,
		HouseholdName: row.HouseholdName,
		Role:          role,
		Email:         row.Email,
		DisplayName:   row.DisplayName,
		SessionID:     row.ID,
	}, nil
}

// Logout deletes the session with the given id.
func (s *Service) Logout(ctx context.Context, sessionID uuid.UUID) error {
	if err := s.q.DeleteSession(ctx, sessionID); err != nil {
		return fmt.Errorf("deleting session: %w", err)
	}
	return nil
}

// DeleteExpiredSessions removes every expired session and returns how many
// went.
func (s *Service) DeleteExpiredSessions(ctx context.Context) (int64, error) {
	n, err := s.q.DeleteExpiredSessions(ctx)
	if err != nil {
		return 0, fmt.Errorf("deleting expired sessions: %w", err)
	}
	return n, nil
}

// RunSessionCleanup deletes expired sessions now and then every interval
// until ctx is done.
func (s *Service) RunSessionCleanup(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		n, err := s.DeleteExpiredSessions(ctx)
		switch {
		case err != nil && ctx.Err() == nil:
			slog.ErrorContext(ctx, "session cleanup failed", "err", err)
		case n > 0:
			slog.InfoContext(ctx, "deleted expired sessions", "count", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// cleanUserAgent makes the header safe for a TEXT column: valid UTF-8, no
// NUL bytes, at most maxUserAgentLen bytes.
func cleanUserAgent(ua string) pgtype.Text {
	ua = strings.ToValidUTF8(ua, "")
	ua = strings.ReplaceAll(ua, "\x00", "")
	if len(ua) > maxUserAgentLen {
		ua = strings.ToValidUTF8(ua[:maxUserAgentLen], "")
	}
	return pgtype.Text{String: ua, Valid: ua != ""}
}

func parseIP(s string) *netip.Addr {
	a, err := netip.ParseAddr(s)
	if err != nil {
		return nil
	}
	return &a
}
