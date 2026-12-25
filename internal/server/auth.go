package server

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

var bcryptCost = 12 // lowered in tests

// bcrypt only looks at the first 72 bytes. Go rejects longer passwords instead
// of truncating them, as was done for the hashes already in the database.
const bcryptMaxBytes = 72

func hashPassword(password string) (string, error) {
	b := []byte(password)
	hash, err := bcrypt.GenerateFromPassword(b[:min(len(b), bcryptMaxBytes)], bcryptCost)
	return string(hash), err
}

func verifyPassword(password, hash string) bool {
	b := []byte(password)
	return bcrypt.CompareHashAndPassword([]byte(hash), b[:min(len(b), bcryptMaxBytes)]) == nil
}

type accessClaims struct {
	Type string `json:"type"`
	jwt.RegisteredClaims
}

func (c Config) newAccessToken(userID string) (string, error) {
	claims := accessClaims{
		Type: "access",
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID,
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(c.AccessTokenTTL)),
		},
	}
	return jwt.NewWithClaims(jwt.GetSigningMethod(c.JWTAlgorithm), claims).SignedString([]byte(c.JWTSecret))
}

// parseAccessToken returns the user id in token, or false if it is not valid.
func (c Config) parseAccessToken(token string) (string, bool) {
	var claims accessClaims
	_, err := jwt.ParseWithClaims(token, &claims,
		func(*jwt.Token) (any, error) { return []byte(c.JWTSecret), nil },
		jwt.WithValidMethods([]string{c.JWTAlgorithm}),
	)
	if err != nil || claims.Type != "access" || !isUUID(claims.Subject) {
		return "", false
	}
	return claims.Subject, true
}

func newRefreshToken() string {
	b := make([]byte, 64)
	rand.Read(b) // never fails
	return base64.RawURLEncoding.EncodeToString(b)
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
