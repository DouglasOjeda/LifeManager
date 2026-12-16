package auth

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"

	"github.com/DouglasOjeda/LifeManager/api/internal/platform/httpx"
)

// invalidCredentialsMessage is the one message for every failed login.
const invalidCredentialsMessage = "invalid email or password"

// Routes returns the /api/v1/auth routes. LoadSession must already run on
// the parent router. secureCookie sets the cookie's Secure flag (true when
// the app is served over https).
func Routes(svc *Service, secureCookie bool) chi.Router {
	h := handlers{svc: svc, secure: secureCookie}
	r := chi.NewRouter()
	r.Post("/login", httpx.H(h.login))
	r.With(RequireAuth).Post("/logout", httpx.H(h.logout))
	r.With(RequireAuth).Get("/me", httpx.H(h.me))
	return r
}

type handlers struct {
	svc    *Service
	secure bool
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type userJSON struct {
	ID          uuid.UUID `json:"id"`
	Email       string    `json:"email"`
	DisplayName string    `json:"display_name"`
}

type householdJSON struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Role Role      `json:"role"`
}

// meResponse is the body of both login and /me.
type meResponse struct {
	User      userJSON      `json:"user"`
	Household householdJSON `json:"household"`
}

func newMeResponse(p Principal) meResponse {
	return meResponse{
		User:      userJSON{ID: p.UserID, Email: p.Email, DisplayName: p.DisplayName},
		Household: householdJSON{ID: p.HouseholdID, Name: p.HouseholdName, Role: p.Role},
	}
}

func (h handlers) login(w http.ResponseWriter, r *http.Request) error {
	var req loginRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	fields := map[string]string{}
	if strings.TrimSpace(req.Email) == "" {
		fields["email"] = "required"
	}
	if req.Password == "" {
		fields["password"] = "required"
	}
	if len(fields) > 0 {
		return httpx.ValidationError{Message: "email and password are required", Fields: fields}
	}

	ip := middleware.GetClientIP(r.Context())
	token, p, err := h.svc.Login(r.Context(), req.Email, req.Password, r.UserAgent(), ip)
	switch {
	case errors.Is(err, ErrInvalidCredentials):
		slog.InfoContext(r.Context(), "login failed", "ip", ip)
		return httpx.WithMessage(httpx.ErrUnauthenticated, invalidCredentialsMessage)
	case errors.Is(err, ErrRateLimited):
		slog.WarnContext(r.Context(), "login rate limited", "ip", ip)
		return httpx.WithMessage(httpx.ErrRateLimited, "too many failed login attempts, try again later")
	case errors.Is(err, ErrNoHousehold):
		slog.WarnContext(r.Context(), "login refused: user has no household", "ip", ip)
		return httpx.WithMessage(httpx.ErrForbidden, "this account is not in a household")
	case err != nil:
		return err
	}

	slog.InfoContext(r.Context(), "login", "user_id", p.UserID, "ip", ip)
	http.SetCookie(w, h.cookie(token, int(SessionTTL.Seconds())))
	httpx.WriteJSON(w, http.StatusOK, newMeResponse(p))
	return nil
}

func (h handlers) logout(w http.ResponseWriter, r *http.Request) error {
	p := MustPrincipal(r.Context())
	if err := h.svc.Logout(r.Context(), p.SessionID); err != nil {
		return err
	}
	http.SetCookie(w, h.cookie("", -1))
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h handlers) me(w http.ResponseWriter, r *http.Request) error {
	httpx.WriteJSON(w, http.StatusOK, newMeResponse(MustPrincipal(r.Context())))
	return nil
}

// cookie builds the session cookie. maxAge < 0 deletes it.
func (h handlers) cookie(value string, maxAge int) *http.Cookie {
	// Secure follows APP_ORIGIN: on for https, off for local http so the
	// browser keeps the cookie at all.
	return &http.Cookie{ //nolint:gosec // G124: Secure is set from config, see above
		Name:     CookieName,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   h.secure,
		SameSite: http.SameSiteLaxMode,
	}
}
