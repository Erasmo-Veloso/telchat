package server

import (
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// Created by the original Python backend (passlib and python-jose).
const (
	pythonHash  = "$2b$12$GE6GLHGWS6ivlxgG/sIeo.vT.TPp9R1ht3F/dXmwLi4/zTCW8PFYm" // Password123!
	pythonToken = "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIyZDQ5Y2YyOC1lM2NlLTQwZjItOWM3Ni1iOGQxNjk1NGEyOGYiLCJleHAiOjQxMDI0NDQ4MDAsInR5cGUiOiJhY2Nlc3MifQ.OjfNtb7ADyhH3dOd3OnrwoF9w72Ts51Xr2klJWljOeY"
)

func init() { bcryptCost = bcrypt.MinCost }

func testConfig() Config {
	return Config{JWTSecret: "fixture-secret", JWTAlgorithm: "HS256", AccessTokenTTL: time.Minute, RefreshTokenTTL: time.Hour, MaxMessageSize: 4096, CORSOrigins: []string{"*"}}
}

func TestPasswords(t *testing.T) {
	if !verifyPassword("Password123!", pythonHash) {
		t.Error("hash created by Python was rejected")
	}
	if verifyPassword("password123!", pythonHash) {
		t.Error("wrong password was accepted")
	}
	long := strings.Repeat("ç", 60) // over bcrypt's 72 bytes
	hash, err := hashPassword(long)
	if err != nil {
		t.Fatal(err)
	}
	if !verifyPassword(long, hash) {
		t.Error("long password was rejected")
	}
}

func TestAccessTokens(t *testing.T) {
	const id = "2d49cf28-e3ce-40f2-9c76-b8d16954a28f"
	cfg := testConfig()
	if got, ok := cfg.parseAccessToken(pythonToken); !ok || got != id {
		t.Errorf("token created by Python: got %q, %v", got, ok)
	}
	token, err := cfg.newAccessToken(id)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := cfg.parseAccessToken(token); !ok || got != id {
		t.Errorf("new token: got %q, %v", got, ok)
	}

	other := cfg
	other.JWTSecret = "other"
	if _, ok := other.parseAccessToken(token); ok {
		t.Error("token with another secret was accepted")
	}
	expired := cfg
	expired.AccessTokenTTL = -time.Second
	token, _ = expired.newAccessToken(id)
	if _, ok := cfg.parseAccessToken(token); ok {
		t.Error("expired token was accepted")
	}
	// {"alg":"none"} {"sub":"<id>","type":"access"}
	if _, ok := cfg.parseAccessToken("eyJhbGciOiJub25lIn0.eyJzdWIiOiIyZDQ5Y2YyOC1lM2NlLTQwZjItOWM3Ni1iOGQxNjk1NGEyOGYiLCJ0eXBlIjoiYWNjZXNzIn0."); ok {
		t.Error("unsigned token was accepted")
	}
}

func TestParseDatabaseURL(t *testing.T) {
	for in, want := range map[string]string{
		"postgresql+asyncpg://u:p%40@h:5432/db":     "postgresql://u:p%40@h:5432/db",
		"postgres://u:p@h/db?sslmode=disable":       "postgresql://u:p@h/db?sslmode=disable",
		"postgresql+asyncpg://u:p@h/db?ssl=require": "postgresql://u:p@h/db?sslmode=require",
	} {
		if got, err := parseDatabaseURL(in); err != nil || got != want {
			t.Errorf("%s: got %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"mysql://h/db", "://secret"} {
		if _, err := parseDatabaseURL(in); err == nil {
			t.Errorf("%s: no error", in)
		} else if strings.Contains(err.Error(), "secret") {
			t.Errorf("error reveals the URL: %v", err)
		}
	}
}

func TestParseOrigins(t *testing.T) {
	want := []string{"*", "http://localhost:3000"}
	for _, in := range []string{`["*", "http://localhost:3000"]`, "*,http://localhost:3000"} {
		if got, err := parseOrigins(in); err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: got %q, %v", in, got, err)
		}
	}
	if _, err := parseOrigins(`["x"`); err == nil {
		t.Error("invalid JSON was accepted")
	}
}

func TestNormalizeEmail(t *testing.T) {
	for in, want := range map[string]string{
		"Ana@Example.COM": "Ana@example.com",
		"a+b@c.co":        "a+b@c.co",
		" a@b.com ":       "a@b.com",
	} {
		if got, err := normalizeEmail(in); err != nil || got != want {
			t.Errorf("%q: got %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "a", "@b.com", "a@", "a@b", "a@b.test", "a..b@c.com", "a b@c.com", "a@-b.com", "a@b..com", "Ana <a@b.com>", "a@1.2.3.4", "a@[127.0.0.1]"} {
		if got, err := normalizeEmail(in); err == nil {
			t.Errorf("%q: accepted as %q", in, got)
		}
	}
}

func TestUsername(t *testing.T) {
	for name, valid := range map[string]bool{
		"ana": true, " joão-1_x ": true, "ab": false, "___": false, "a b c": false, "a\x1bbc": false,
		strings.Repeat("é", 32): true, strings.Repeat("a", 33): false,
	} {
		in := &input{source: "body", fields: map[string]any{"username": name}}
		if got := in.username("username"); (in.err() == nil) != valid || valid && got != strings.TrimSpace(name) {
			t.Errorf("%q: got %q, %v", name, got, in.errs)
		}
	}
}

func TestTimestamp(t *testing.T) {
	at := time.Date(2026, 3, 2, 12, 1, 33, 120_000_000, time.UTC)
	for _, tc := range []struct {
		t    time.Time
		want string
	}{
		{at, `"2026-03-02T12:01:33.120000Z"`},
		{at.Truncate(time.Second), `"2026-03-02T12:01:33Z"`},
		{at.In(time.FixedZone("", 3600)), `"2026-03-02T12:01:33.120000Z"`},
	} {
		if got, _ := timestamp(tc.t).MarshalJSON(); string(got) != tc.want {
			t.Errorf("got %s, want %s", got, tc.want)
		}
	}
}
