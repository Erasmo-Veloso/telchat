package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

// testPool returns a pool using a new, empty schema.
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	schema := "test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
		pool.Close()
	})
	return pool
}

type testServer struct {
	*httptest.Server
	t   *testing.T
	srv *Server
}

func newTestServer(t *testing.T) testServer {
	t.Helper()
	pool := testPool(t)
	redisURL := os.Getenv("TEST_REDIS_URL")
	if redisURL == "" {
		t.Skip("TEST_REDIS_URL is not set")
	}
	options, err := redis.ParseURL(redisURL)
	if err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(options)
	t.Cleanup(func() { rdb.Close() })
	if _, err := Migrate(context.Background(), pool); err != nil {
		t.Fatal(err)
	}
	srv := New(testConfig(), pool, rdb, slog.New(slog.DiscardHandler))
	hs := httptest.NewServer(srv.Handler())
	t.Cleanup(hs.Close)
	t.Cleanup(srv.CloseSockets)
	return testServer{hs, t, srv}
}

// call makes a request, checks its status and returns the decoded response.
func (s testServer) call(token, method, path string, body any, wantStatus int) any {
	s.t.Helper()
	var reader io.Reader
	if body != nil {
		data, _ := json.Marshal(body)
		reader = bytes.NewReader(data)
	}
	req, _ := http.NewRequest(method, s.URL+"/api/v1"+path, reader)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != wantStatus {
		s.t.Fatalf("%s %s: status %d, want %d: %s", method, path, resp.StatusCode, wantStatus, data)
	}
	if len(data) == 0 {
		return nil
	}
	var out any
	if err := json.Unmarshal(data, &out); err != nil {
		s.t.Fatalf("%s %s: %v: %s", method, path, err, data)
	}
	return out
}

type obj = map[string]any

func (s testServer) register(name string) (id, access, refresh string) {
	s.t.Helper()
	tokens := s.call("", "POST", "/auth/register", obj{"username": name, "email": name + "@x.com", "password": "password"}, 201).(obj)
	access, refresh = tokens["access_token"].(string), tokens["refresh_token"].(string)
	return s.call(access, "GET", "/auth/me", nil, 200).(obj)["id"].(string), access, refresh
}

func TestMigrate(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	for i, want := range []int{2, 0} { // the second run has nothing to do
		if applied, err := Migrate(ctx, pool); err != nil || len(applied) != want {
			t.Fatalf("run %d: applied %v, %v", i, applied, err)
		}
	}

	// A database left by Alembic at the first revision gets only the second.
	if _, err := pool.Exec(ctx, `DROP TABLE room_bans; UPDATE alembic_version SET version_num = '364a142807c4'`); err != nil {
		t.Fatal(err)
	}
	if applied, err := Migrate(ctx, pool); err != nil || len(applied) != 1 || applied[0] != "f0994e022f90" {
		t.Fatalf("from first revision: applied %v, %v", applied, err)
	}

	if _, err := pool.Exec(ctx, `UPDATE alembic_version SET version_num = 'unknown'`); err != nil {
		t.Fatal(err)
	}
	if _, err := Migrate(ctx, pool); err == nil {
		t.Error("unknown revision was accepted")
	}
}

func TestSessions(t *testing.T) {
	s := newTestServer(t)
	id, access, refresh := s.register("ana")

	s.call("", "POST", "/auth/register", obj{"username": "ana", "email": "other@x.com", "password": "password"}, 409)
	s.call("", "POST", "/auth/login", obj{"email": "ana@x.com", "password": "wrong"}, 401)
	s.call("", "POST", "/auth/login", obj{"email": "ana@X.com", "password": "password"}, 200)
	s.call("", "GET", "/auth/me", nil, 401)

	// Refresh tokens work once.
	next := s.call("", "POST", "/auth/refresh", obj{"refresh_token": refresh}, 200).(obj)["refresh_token"]
	s.call("", "POST", "/auth/refresh", obj{"refresh_token": refresh}, 401)
	s.call(access, "POST", "/auth/logout", obj{"refresh_token": next}, 204)
	s.call("", "POST", "/auth/refresh", obj{"refresh_token": next}, 401)

	s.call(access, "PATCH", "/users/me/password", obj{"current_password": "wrong", "new_password": "password2"}, 401)
	s.call(access, "PATCH", "/users/me/password", obj{"current_password": "password", "new_password": "password2"}, 204)
	s.call("", "POST", "/auth/login", obj{"email": "ana@x.com", "password": "password2"}, 200)

	// Deactivated users lose access at once.
	s.call(access, "PATCH", "/users/"+id+"/deactivate", nil, 403)
	if err := s.srv.store.updateStatus(t.Context(), id, statusInactive); err != nil {
		t.Fatal(err)
	}
	s.call(access, "GET", "/auth/me", nil, 401)
}

func TestRooms(t *testing.T) {
	s := newTestServer(t)
	anaID, ana, _ := s.register("ana")
	bobID, bob, _ := s.register("bob")
	_, eve, _ := s.register("eve")

	s.call(ana, "POST", "/rooms", obj{"name": "x", "type": "nope"}, 422)
	path := "/rooms/" + s.call(ana, "POST", "/rooms", obj{"name": "geral"}, 201).(obj)["id"].(string)
	bobPath := path + "/members/" + bobID

	s.call(bob, "GET", path, nil, 403)
	s.call(eve, "POST", bobPath, nil, 403)
	s.call(ana, "POST", bobPath, nil, 201)
	s.call(ana, "POST", bobPath, nil, 409)
	if members := s.call(bob, "GET", path+"/members", nil, 200).([]any); len(members) != 2 {
		t.Errorf("members: %v", members)
	}

	// Members can only leave.
	s.call(bob, "DELETE", path+"/members/"+anaID, nil, 403)
	s.call(bob, "POST", path+"/members/"+anaID+"/ban", nil, 403)
	s.call(bob, "DELETE", path, nil, 403)
	s.call(bob, "DELETE", bobPath, nil, 204)
	s.call(bob, "GET", path, nil, 403)

	s.call(ana, "POST", bobPath, nil, 201)
	s.call(ana, "POST", bobPath+"/ban", nil, 204)
	s.call(ana, "POST", bobPath+"/ban", nil, 409)
	s.call(bob, "GET", path, nil, 403)
	s.call(ana, "DELETE", bobPath+"/ban", nil, 204)
	s.call(ana, "DELETE", bobPath+"/ban", nil, 404)

	s.call(ana, "DELETE", path, nil, 204)
	if rooms := s.call(ana, "GET", "/rooms", nil, 200).([]any); len(rooms) != 0 {
		t.Errorf("rooms: %v", rooms)
	}
}

func TestMessages(t *testing.T) {
	s := newTestServer(t)
	_, ana, _ := s.register("ana")
	bobID, bob, _ := s.register("bob")
	_, eve, _ := s.register("eve")
	roomID := s.call(ana, "POST", "/rooms", obj{"name": "geral"}, 201).(obj)["id"].(string)
	s.call(ana, "POST", "/rooms/"+roomID+"/members/"+bobID, nil, 201)
	path := "/rooms/" + roomID + "/messages"

	var ids []string
	for _, content := range []string{"um", "dois", "três"} {
		ids = append(ids, s.call(bob, "POST", path, obj{"content": content}, 201).(obj)["id"].(string))
	}
	s.call(eve, "POST", path, obj{"content": "x"}, 403)
	s.call(ana, "POST", path, obj{"content": strings.Repeat("é", 2049)}, 413)

	for query, want := range map[string]string{
		"":                  "um dois três",
		"?limit=2":          "um dois",
		"?before=" + ids[2]: "um dois",
		"?search=DO":        "dois",
	} {
		var got []string
		for _, m := range s.call(ana, "GET", path+query, nil, 200).([]any) {
			got = append(got, m.(obj)["content"].(string))
		}
		if strings.Join(got, " ") != want {
			t.Errorf("messages%s: got %q, want %q", query, got, want)
		}
	}
	s.call(ana, "GET", path+"?limit=0", nil, 422)

	s.call(ana, "PATCH", path+"/"+ids[0], obj{"content": "x"}, 403)
	s.call(bob, "PATCH", path+"/"+ids[0], obj{"content": "x"}, 200)
	s.call(ana, "DELETE", path+"/"+ids[0], nil, 204) // the owner can delete any message
	s.call(ana, "DELETE", path+"/"+ids[0], nil, 404)
}

func TestSocket(t *testing.T) {
	s := newTestServer(t)
	_, ana, _ := s.register("ana")
	_, eve, _ := s.register("eve")
	roomID := s.call(ana, "POST", "/rooms", obj{"name": "geral"}, 201).(obj)["id"].(string)
	path := "/rooms/" + roomID + "/messages"

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	url := "ws" + strings.TrimPrefix(s.URL, "http") + "/ws/rooms/" + roomID + "?token="
	for _, token := range []string{"", "invalid", eve} {
		if _, resp, err := websocket.Dial(ctx, url+token, nil); err == nil || resp.StatusCode != http.StatusForbidden {
			t.Errorf("connected with token %q: %v", token, err)
		}
	}
	conn, _, err := websocket.Dial(ctx, url+ana, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()

	id := s.call(ana, "POST", path, obj{"content": "olá"}, 201).(obj)["id"].(string)
	s.call(ana, "PATCH", path+"/"+id, obj{"content": "adeus"}, 200)
	s.call(ana, "DELETE", path+"/"+id, nil, 204)
	for _, want := range []obj{
		{"content": "olá", "username": "ana"},
		{"type": "message_updated", "content": "adeus"},
		{"type": "message_deleted"},
	} {
		_, data, err := conn.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var got obj
		json.Unmarshal(data, &got)
		want["id"], want["room_id"] = id, roomID
		for k, v := range want {
			if got[k] != v {
				t.Errorf("event %s: %s is %v, want %v", data, k, got[k], v)
			}
		}
	}

	s.srv.CloseSockets()
	if _, _, err := conn.Read(ctx); websocket.CloseStatus(err) != websocket.StatusGoingAway {
		t.Errorf("after CloseSockets: %v", err)
	}
}
