package auth

import (
	"errors"
	"strings"
	"testing"
)

func TestHashAndVerify(t *testing.T) {
	t.Parallel()
	const pw = "correct horse battery staple"
	h1, err := HashPassword(pw)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !strings.HasPrefix(h1, "$argon2id$v=19$m=65536,t=2,p=2$") {
		t.Errorf("hash %q does not have the expected PHC prefix", h1)
	}

	ok, err := VerifyPassword(pw, h1)
	if err != nil || !ok {
		t.Errorf("VerifyPassword(right password) = %v, %v; want true", ok, err)
	}
	ok, err = VerifyPassword(pw+"!", h1)
	if err != nil || ok {
		t.Errorf("VerifyPassword(wrong password) = %v, %v; want false", ok, err)
	}

	h2, err := HashPassword(pw)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if h1 == h2 {
		t.Error("two hashes of the same password are equal; the salt is not random")
	}
}

func TestVerifyWithOtherParams(t *testing.T) {
	t.Parallel()
	const phrase = "an older, cheaper hash"
	h, err := hashWithParams(phrase, argonParams{time: 1, memory: 8 * 1024, threads: 1, keyLen: 16})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(h, "$m=8192,t=1,p=1$") {
		t.Fatalf("hash %q does not carry its params", h)
	}
	if ok, err := VerifyPassword(phrase, h); err != nil || !ok {
		t.Errorf("VerifyPassword = %v, %v; want true", ok, err)
	}
	if ok, err := VerifyPassword("nope nope nope", h); err != nil || ok {
		t.Errorf("VerifyPassword(wrong) = %v, %v; want false", ok, err)
	}
}

func TestVerifyRejectsBadHashes(t *testing.T) {
	t.Parallel()
	good, err := hashWithParams("x", argonParams{time: 1, memory: 1024, threads: 1, keyLen: 16})
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(good, "$")
	join := func(p ...string) string { return strings.Join(p, "$") }
	tests := map[string]string{
		"empty":           "",
		"not a hash":      "not-a-real-hash",
		"argon2i":         join("", "argon2i", parts[2], parts[3], parts[4], parts[5]),
		"wrong version":   join("", "argon2id", "v=16", parts[3], parts[4], parts[5]),
		"zero threads":    join("", "argon2id", parts[2], "m=1024,t=1,p=0", parts[4], parts[5]),
		"zero time":       join("", "argon2id", parts[2], "m=1024,t=0,p=1", parts[4], parts[5]),
		"bad params":      join("", "argon2id", parts[2], "m=x", parts[4], parts[5]),
		"bad salt":        join("", "argon2id", parts[2], parts[3], "!!!", parts[5]),
		"empty hash":      join("", "argon2id", parts[2], parts[3], parts[4], ""),
		"too many fields": good + "$extra",
	}
	for name, h := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ok, err := VerifyPassword("x", h)
			if ok || !errors.Is(err, ErrInvalidHash) {
				t.Errorf("VerifyPassword(%q) = %v, %v; want false, ErrInvalidHash", h, ok, err)
			}
		})
	}
}

func TestDummyHashMatchesDefaultParams(t *testing.T) {
	t.Parallel()
	// The unknown email path must cost the same as a real check.
	p, _, _, err := parseHash(dummyHash)
	if err != nil {
		t.Fatalf("dummyHash does not parse: %v", err)
	}
	if p != defaultParams {
		t.Errorf("dummyHash params = %+v, want %+v; regenerate it with HashPassword", p, defaultParams)
	}
}

func TestValidatePasswordPolicy(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		pw   string
		ok   bool
	}{
		{"11 chars", strings.Repeat("a", 11), false},
		{"12 chars", strings.Repeat("a", 12), true},
		{"12 multibyte chars", strings.Repeat("é", 12), true},
		{"11 multibyte chars", strings.Repeat("é", 11), false},
		{"128 chars", strings.Repeat("a", 128), true},
		{"129 chars", strings.Repeat("a", 129), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := ValidatePasswordPolicy(tt.pw)
			if tt.ok && err != nil {
				t.Errorf("rejected: %v", err)
			}
			var pe PasswordPolicyError
			if !tt.ok && !errors.As(err, &pe) {
				t.Errorf("error = %v, want a PasswordPolicyError", err)
			}
		})
	}
}

func TestNewSessionToken(t *testing.T) {
	t.Parallel()
	tok1, hash1 := NewSessionToken()
	tok2, _ := NewSessionToken()
	if len(tok1) != 43 { // 32 bytes, base64url without padding
		t.Errorf("token length = %d, want 43", len(tok1))
	}
	if strings.ContainsAny(tok1, "+/=") {
		t.Errorf("token %q is not base64url without padding", tok1)
	}
	if tok1 == tok2 {
		t.Error("two tokens are equal")
	}
	if string(hash1) != string(HashToken(tok1)) || len(hash1) != 32 {
		t.Error("hash is not sha256 of the token")
	}
}
