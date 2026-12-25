// Package server implements the telchat REST and WebSocket backend.
package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/joho/godotenv"
)

const defaultJWTSecret = "change-me-in-production"

// Config holds the server settings.
type Config struct {
	Env             string
	DatabaseURL     string
	RedisURL        string
	JWTSecret       string
	JWTAlgorithm    string
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration
	MaxMessageSize  int
	CORSOrigins     []string
}

// LoadConfig reads settings from the environment, falling back to a .env file
// in the working directory and then to development defaults.
func LoadConfig() (Config, error) {
	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Config{}, fmt.Errorf("read .env: %w", err)
	}

	cfg := Config{
		Env:          getenv("ENV", "development"),
		RedisURL:     getenv("REDIS_URL", "redis://localhost:6379/0"),
		JWTSecret:    getenv("JWT_SECRET", defaultJWTSecret),
		JWTAlgorithm: getenv("JWT_ALGORITHM", "HS256"),
	}

	var err error
	if cfg.DatabaseURL, err = parseDatabaseURL(getenv("DATABASE_URL", "postgresql://chat:chat@localhost:5432/chat")); err != nil {
		return Config{}, err
	}
	if _, ok := jwt.GetSigningMethod(cfg.JWTAlgorithm).(*jwt.SigningMethodHMAC); !ok {
		return Config{}, fmt.Errorf("JWT_ALGORITHM: unsupported algorithm %q (use HS256, HS384 or HS512)", cfg.JWTAlgorithm)
	}
	accessMinutes, err := getenvInt("ACCESS_TOKEN_EXPIRE_MINUTES", 15)
	if err != nil {
		return Config{}, err
	}
	cfg.AccessTokenTTL = time.Duration(accessMinutes) * time.Minute
	refreshDays, err := getenvInt("REFRESH_TOKEN_EXPIRE_DAYS", 30)
	if err != nil {
		return Config{}, err
	}
	cfg.RefreshTokenTTL = time.Duration(refreshDays) * 24 * time.Hour
	if cfg.MaxMessageSize, err = getenvInt("MAX_MESSAGE_SIZE_BYTES", 4096); err != nil {
		return Config{}, err
	}
	if cfg.CORSOrigins, err = parseOrigins(getenv("CORS_ORIGINS", "*")); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

var databaseScheme = regexp.MustCompile(`^postgres(ql)?(\+\w+)?$`)

// parseDatabaseURL turns a SQLAlchemy-style URL (postgresql+asyncpg://…) into a
// plain PostgreSQL one. Plain URLs are returned unchanged.
func parseDatabaseURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", errors.New("DATABASE_URL: invalid URL") // err would print the password
	}
	if !databaseScheme.MatchString(u.Scheme) {
		return "", fmt.Errorf("DATABASE_URL: unsupported scheme %q", u.Scheme)
	}
	u.Scheme = "postgresql"
	// asyncpg spells libpq's "sslmode" as "ssl".
	if q := u.Query(); q.Has("ssl") {
		q.Set("sslmode", q.Get("ssl"))
		q.Del("ssl")
		u.RawQuery = q.Encode()
	}
	return u.String(), nil
}

// parseOrigins accepts a JSON array or a comma-separated list.
func parseOrigins(raw string) ([]string, error) {
	var origins []string
	if strings.HasPrefix(strings.TrimSpace(raw), "[") {
		if err := json.Unmarshal([]byte(raw), &origins); err != nil {
			return nil, fmt.Errorf("CORS_ORIGINS: %w", err)
		}
		return origins, nil
	}
	for origin := range strings.SplitSeq(raw, ",") {
		if origin = strings.TrimSpace(origin); origin != "" {
			origins = append(origins, origin)
		}
	}
	return origins, nil
}

func getenv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return fallback
}

func getenvInt(key string, fallback int) (int, error) {
	v, ok := os.LookupEnv(key)
	if !ok {
		return fallback, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("%s: %q is not an integer", key, v)
	}
	return n, nil
}

// UsesDefaultSecret reports whether access tokens are signed with the public
// development secret.
func (c Config) UsesDefaultSecret() bool { return c.JWTSecret == defaultJWTSecret }
