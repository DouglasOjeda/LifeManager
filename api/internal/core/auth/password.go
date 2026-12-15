// Package auth handles passwords, sessions, login and the middleware that
// puts the logged in user on every request.
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// Password length limits, counted in characters.
const (
	MinPasswordLen = 12
	MaxPasswordLen = 128
)

// ErrInvalidHash means a stored password hash could not be parsed.
var ErrInvalidHash = errors.New("invalid password hash")

// argonParams are the argon2id cost settings. They are written into every
// hash, so changing them later does not break existing hashes.
type argonParams struct {
	time    uint32
	memory  uint32 // KiB
	threads uint8
	keyLen  uint32
}

var defaultParams = argonParams{time: 2, memory: 64 * 1024, threads: 2, keyLen: 32}

const saltLen = 16

// hashSlots caps how many argon2id runs happen at once. Each one holds
// 64 MB, and the prod server has 2 GB, so a burst of logins must queue
// instead of running side by side.
var hashSlots = make(chan struct{}, 2)

func idKey(pw, salt []byte, p argonParams) []byte {
	hashSlots <- struct{}{}
	defer func() { <-hashSlots }()
	return argon2.IDKey(pw, salt, p.time, p.memory, p.threads, p.keyLen)
}

// HashPassword returns an argon2id hash of pw in PHC format:
// $argon2id$v=19$m=65536,t=2,p=2$<salt>$<hash>.
func HashPassword(pw string) (string, error) {
	return hashWithParams(pw, defaultParams)
}

func hashWithParams(pw string, p argonParams) (string, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("reading salt: %w", err)
	}
	key := idKey([]byte(pw), salt, p)
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, p.memory, p.time, p.threads,
		b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// VerifyPassword reports whether pw matches encoded. The cost settings come
// from encoded itself. It returns ErrInvalidHash when encoded is not a
// readable argon2id hash.
func VerifyPassword(pw, encoded string) (bool, error) {
	p, salt, want, err := parseHash(encoded)
	if err != nil {
		return false, err
	}
	got := idKey([]byte(pw), salt, p)
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

func parseHash(encoded string) (argonParams, []byte, []byte, error) {
	var p argonParams
	parts := strings.Split(encoded, "$")
	// "", "argon2id", "v=19", "m=..,t=..,p=..", salt, hash
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return p, nil, nil, ErrInvalidHash
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return p, nil, nil, ErrInvalidHash
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.memory, &p.time, &p.threads); err != nil {
		return p, nil, nil, ErrInvalidHash
	}
	// argon2.IDKey panics on zero time or threads.
	if p.memory == 0 || p.time == 0 || p.threads == 0 {
		return p, nil, nil, ErrInvalidHash
	}
	b64 := base64.RawStdEncoding
	salt, err := b64.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return p, nil, nil, ErrInvalidHash
	}
	key, err := b64.DecodeString(parts[5])
	if err != nil || len(key) == 0 {
		return p, nil, nil, ErrInvalidHash
	}
	p.keyLen = uint32(len(key)) //nolint:gosec // decoded from a short base64 string, cannot overflow
	return p, salt, key, nil
}

// PasswordPolicyError explains why a new password was rejected.
type PasswordPolicyError struct{ Message string }

func (e PasswordPolicyError) Error() string { return e.Message }

// ValidatePasswordPolicy checks a new password: 12 to 128 characters.
func ValidatePasswordPolicy(pw string) error {
	n := utf8.RuneCountInString(pw)
	switch {
	case n < MinPasswordLen:
		return PasswordPolicyError{Message: fmt.Sprintf("password must be at least %d characters", MinPasswordLen)}
	case n > MaxPasswordLen:
		return PasswordPolicyError{Message: fmt.Sprintf("password must be at most %d characters", MaxPasswordLen)}
	}
	return nil
}
