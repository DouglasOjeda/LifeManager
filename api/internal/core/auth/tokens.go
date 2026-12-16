package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

const tokenBytes = 32

// NewSessionToken returns a new random session token for the cookie and the
// hash to store in the database. Only the hash is ever stored.
func NewSessionToken() (token string, hash []byte) {
	b := make([]byte, tokenBytes)
	// crypto/rand.Read never returns an error (it crashes the program if
	// the OS has no randomness), so there is nothing to handle here.
	_, _ = rand.Read(b)
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, HashToken(token)
}

// HashToken returns sha256 of a session token string, as stored in
// sessions.token_hash.
func HashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}
