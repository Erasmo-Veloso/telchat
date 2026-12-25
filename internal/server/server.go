package server

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

const version = "1.0.0"

//go:embed openapi.json
var openAPISpec []byte

//go:embed docs.html
var docsPage []byte

//go:embed redoc.html
var redocPage []byte

// Server is the telchat HTTP API.
type Server struct {
	cfg   Config
	store store
	redis *redis.Client
	log   *slog.Logger

	// sockets is done when open WebSockets must be closed. http.Server does not
	// track them once they are upgraded.
	sockets      context.Context
	closeSockets context.CancelFunc
}

// New returns a server using the given connections, which the caller owns.
func New(cfg Config, db *pgxpool.Pool, rdb *redis.Client, log *slog.Logger) *Server {
	s := &Server{cfg: cfg, store: store{db}, redis: rdb, log: log}
	s.sockets, s.closeSockets = context.WithCancel(context.Background())
	return s
}

// CloseSockets disconnects all WebSocket clients.
func (s *Server) CloseSockets() { s.closeSockets() }

// Handler returns the root HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	public := func(pattern string, h func(http.ResponseWriter, *http.Request) error) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			if err := h(w, r); err != nil {
				s.writeError(w, r, err)
			}
		})
	}
	authed := func(pattern string, h authedHandler) {
		public(pattern, func(w http.ResponseWriter, r *http.Request) error {
			u, err := s.currentUser(r)
			if err != nil {
				return err
			}
			return h(w, r, u)
		})
	}
	admin := func(pattern string, h authedHandler) {
		authed(pattern, func(w http.ResponseWriter, r *http.Request, u user) error {
			if !slices.Contains(adminIDs, u.ID) {
				return httpError{http.StatusForbidden, "Admin access required"}
			}
			return h(w, r, u)
		})
	}

	const api = "/api/v1"

	public("POST "+api+"/auth/register", s.register)
	public("POST "+api+"/auth/login", s.login)
	public("POST "+api+"/auth/refresh", s.refresh)
	authed("POST "+api+"/auth/logout", s.logout)
	authed("GET "+api+"/auth/me", s.me)

	authed("GET "+api+"/users", s.searchUsers)
	authed("GET "+api+"/users/{user_id}", s.getUser)
	authed("PATCH "+api+"/users/me", s.updateProfile)
	authed("PATCH "+api+"/users/me/password", s.updatePassword)
	admin("GET "+api+"/users/admin/all", s.listUsers)
	admin("PATCH "+api+"/users/{user_id}/deactivate", s.setUserStatus(statusInactive))
	admin("PATCH "+api+"/users/{user_id}/activate", s.setUserStatus(statusActive))

	authed("POST "+api+"/rooms", s.createRoom)
	authed("GET "+api+"/rooms", s.listRooms)
	authed("GET "+api+"/rooms/{room_id}", s.getRoom)
	authed("DELETE "+api+"/rooms/{room_id}", s.deleteRoom)
	authed("GET "+api+"/rooms/{room_id}/members", s.listMembers)
	authed("POST "+api+"/rooms/{room_id}/members/{user_id}", s.addMember)
	authed("DELETE "+api+"/rooms/{room_id}/members/{user_id}", s.removeMember)
	authed("POST "+api+"/rooms/{room_id}/members/{user_id}/ban", s.banMember)
	authed("DELETE "+api+"/rooms/{room_id}/members/{user_id}/ban", s.unbanMember)

	authed("GET "+api+"/rooms/{room_id}/messages", s.listMessages)
	authed("POST "+api+"/rooms/{room_id}/messages", s.postMessage)
	authed("PATCH "+api+"/rooms/{room_id}/messages/{message_id}", s.updateMessage)
	authed("DELETE "+api+"/rooms/{room_id}/messages/{message_id}", s.deleteMessage)

	mux.HandleFunc("GET /ws/rooms/{room_id}", s.roomSocket)

	public("GET /health", func(w http.ResponseWriter, _ *http.Request) error {
		return writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "version": version})
	})
	mux.HandleFunc("GET /openapi.json", static("application/json", openAPISpec))
	mux.HandleFunc("GET /docs", static("text/html; charset=utf-8", docsPage))
	mux.HandleFunc("GET /redoc", static("text/html; charset=utf-8", redocPage))

	return s.logRequests(s.cors(jsonNotFound(mux)))
}

func static(contentType string, content []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", contentType)
		w.Write(content)
	}
}

// ── responses ────────────────────────────────────────────────────────

// httpError is an error with a response status. Its detail is sent to the client.
type httpError struct {
	status int
	detail any
}

func (e httpError) Error() string { return http.StatusText(e.status) }

func writeJSON(w http.ResponseWriter, status int, v any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write(bytes.TrimSuffix(buf.Bytes(), []byte("\n")))
	return nil
}

func noContent(w http.ResponseWriter) error {
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) writeError(w http.ResponseWriter, r *http.Request, err error) {
	var e httpError
	if !errors.As(err, &e) {
		if r.Context().Err() == nil { // otherwise the client is gone
			s.log.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
		}
		e = httpError{http.StatusInternalServerError, "Internal Server Error"}
	}
	if e.status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", "Bearer")
	}
	writeJSON(w, e.status, map[string]any{"detail": e.detail})
}

// orHTTP replaces target with an HTTP error, and leaves other errors alone.
func orHTTP(err, target error, status int, detail string) error {
	if errors.Is(err, target) {
		return httpError{status, detail}
	}
	return err
}

// timestamp is encoded like Pydantic does: UTC, with microseconds unless zero.
type timestamp time.Time

func (t timestamp) MarshalJSON() ([]byte, error) {
	return []byte(`"` + formatTime(time.Time(t)) + `Z"`), nil
}

func formatTime(t time.Time) string {
	layout := "2006-01-02T15:04:05.000000"
	if t.Nanosecond() < 1000 {
		layout = "2006-01-02T15:04:05"
	}
	return t.UTC().Format(layout)
}

// ── authentication ───────────────────────────────────────────────────

type authedHandler func(http.ResponseWriter, *http.Request, user) error

// TODO: move admin roles to the database.
var adminIDs = []string{"2d49cf28-e3ce-40f2-9c76-b8d16954a28f"}

func (s *Server) currentUser(r *http.Request) (user, error) {
	scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if token == "" || !strings.EqualFold(scheme, "bearer") {
		return user{}, httpError{http.StatusUnauthorized, "Not authenticated"}
	}
	id, ok := s.cfg.parseAccessToken(token)
	if !ok {
		return user{}, httpError{http.StatusUnauthorized, "Invalid or expired token"}
	}
	u, err := s.store.userByID(r.Context(), id)
	if err == nil && u.Status != statusActive {
		err = errNotFound
	}
	return u, orHTTP(err, errNotFound, http.StatusUnauthorized, "User not found")
}

// ── middleware ───────────────────────────────────────────────────────

// statusRecorder remembers the response status.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

// Unwrap gives http.ResponseController access to the original writer.
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{w, http.StatusOK}
		next.ServeHTTP(rec, r)
		// Only the path is logged: WebSocket URLs carry a token in the query.
		s.log.Info("request", "method", r.Method, "path", r.URL.Path, "status", rec.status, "duration", time.Since(start))
	})
}

// jsonNotFound replaces the plain-text 404 and 405 responses of mux with JSON.
func jsonNotFound(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, pattern := mux.Handler(r); pattern != "" {
			mux.ServeHTTP(w, r)
			return
		}
		status := &statusOnly{header: w.Header()}
		mux.ServeHTTP(status, r)
		w.Header().Del("X-Content-Type-Options")
		detail := http.StatusText(status.code)
		writeJSON(w, status.code, map[string]any{"detail": detail})
	})
}

// statusOnly discards the response body.
type statusOnly struct {
	header http.Header
	code   int
}

func (s *statusOnly) Header() http.Header         { return s.header }
func (s *statusOnly) Write(b []byte) (int, error) { return len(b), nil }
func (s *statusOnly) WriteHeader(code int)        { s.code = code }

func (s *Server) cors(next http.Handler) http.Handler {
	anyOrigin := slices.Contains(s.cfg.CORSOrigins, "*")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin == "" {
			next.ServeHTTP(w, r)
			return
		}
		preflight := r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != ""
		allowed := anyOrigin || slices.Contains(s.cfg.CORSOrigins, origin)

		h := w.Header()
		h.Add("Vary", "Origin")
		if allowed {
			h.Set("Access-Control-Allow-Origin", origin)
			h.Set("Access-Control-Allow-Credentials", "true")
		}
		if !preflight {
			next.ServeHTTP(w, r)
			return
		}
		if !allowed {
			http.Error(w, "Disallowed CORS origin", http.StatusBadRequest)
			return
		}
		h.Set("Access-Control-Allow-Methods", "DELETE, GET, HEAD, OPTIONS, PATCH, POST, PUT")
		h.Set("Access-Control-Max-Age", "600")
		if headers := r.Header.Get("Access-Control-Request-Headers"); headers != "" {
			h.Set("Access-Control-Allow-Headers", headers)
		}
		w.WriteHeader(http.StatusOK)
	})
}
