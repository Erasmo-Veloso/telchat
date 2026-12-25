package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
)

func newTestClient(t *testing.T, tokens Tokens, handler http.HandlerFunc) (*Client, TokenStore) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	store := TokenStore{filepath.Join(t.TempDir(), "telchat", "tokens.json")}
	if err := store.Save(tokens); err != nil {
		t.Fatal(err)
	}
	return New(server.URL, store), store
}

func TestTokenStore(t *testing.T) {
	store := TokenStore{filepath.Join(t.TempDir(), "telchat", "tokens.json")}
	if got := store.Load(); got != (Tokens{}) {
		t.Errorf("missing file: %v", got)
	}
	want := Tokens{"a", "r"}
	if err := store.Save(want); err != nil {
		t.Fatal(err)
	}
	if got := store.Load(); got != want {
		t.Errorf("got %v", got)
	}
	if info, _ := os.Stat(store.path); info.Mode().Perm()&0o077 != 0 && os.PathSeparator == '/' {
		t.Errorf("others can read the tokens: %v", info.Mode())
	}
	os.WriteFile(store.path, []byte("{"), 0o600)
	if got := store.Load(); got != (Tokens{}) {
		t.Errorf("corrupt file: %v", got)
	}
	for range 2 {
		if err := store.Clear(); err != nil {
			t.Error(err)
		}
	}
}

// Many requests that fail together must share one refresh, because refresh
// tokens only work once.
func TestRefresh(t *testing.T) {
	var refreshes atomic.Int32
	client, store := newTestClient(t, Tokens{"old", "r1"}, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v1/auth/refresh":
			refreshes.Add(1)
			json.NewEncoder(w).Encode(Tokens{"new", "r2"})
		case r.Header.Get("Authorization") != "Bearer new":
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"detail":"Invalid or expired token"}`))
		default:
			w.Write([]byte(`{"username":"ana"}`))
		}
	})
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			if me, err := client.Me(t.Context()); err != nil || me.Username != "ana" {
				t.Errorf("got %v, %v", me, err)
			}
		})
	}
	wg.Wait()
	if n := refreshes.Load(); n != 1 {
		t.Errorf("refreshed %d times", n)
	}
	if got := store.Load(); got != (Tokens{"new", "r2"}) {
		t.Errorf("saved %v", got)
	}
}

func TestErrors(t *testing.T) {
	status, body := 0, ""
	client, _ := newTestClient(t, Tokens{"a", "r"}, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		w.Write([]byte(body))
	})

	status, body = 401, `{"detail":"no"}`
	var auth *AuthError
	if _, err := client.Me(t.Context()); !errors.As(err, &auth) {
		t.Errorf("401: %v", err)
	}
	body = `{"detail":"Invalid current password"}`
	if err := client.ChangePassword(t.Context(), "x", "y"); !errors.Is(err, ErrWrongPassword) {
		t.Errorf("wrong password: %v", err)
	}

	for in, want := range map[string]string{
		`{"detail":"Insufficient permissions"}`:                                   "HTTP 403: Insufficient permissions",
		`{"detail":[{"loc":["body","username"],"msg":"Value error, too short"}]}`: "HTTP 403: username: too short",
		`oops`: "HTTP 403: oops",
	} {
		status, body = 403, in
		if _, err := client.Me(t.Context()); err == nil || err.Error() != want {
			t.Errorf("%s: %v", in, err)
		}
	}

	client.server = "http://127.0.0.1:1"
	var network *NetworkError
	if _, err := client.Me(t.Context()); !errors.As(err, &network) {
		t.Errorf("no server: %v", err)
	}
	if !client.LoggedIn() {
		t.Error("a network error ended the session")
	}
}

func TestSocketURL(t *testing.T) {
	store := TokenStore{filepath.Join(t.TempDir(), "tokens.json")}
	store.Save(Tokens{Access: "a.b"})
	for server, want := range map[string]string{
		"http://h:8000/": "ws://h:8000/ws/rooms/r?token=a.b",
		"https://h":      "wss://h/ws/rooms/r?token=a.b",
	} {
		if got := New(server, store).SocketURL("r"); got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
}

func TestPrintable(t *testing.T) {
	if got := Printable("a\x1b[2J\x07\u009b\r\nb\tç🔒"); got != "a[2J\nb ç🔒" {
		t.Errorf("got %q", got)
	}
}
