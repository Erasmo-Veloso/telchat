package cli

import (
	"bufio"
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Erasmo-Veloso/telchat/internal/client/api"
)

const roomsJSON = `[{"id":"r1","name":"geral","type":"public"}]`

// newTestApp returns an app whose server gives the responses in routes, keyed by
// method and path, and records the requests that change something.
func newTestApp(t *testing.T, input string, routes map[string]string) (a *app, out *bytes.Buffer, changes *[]string) {
	t.Helper()
	changes = new([]string)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		route := r.Method + " " + strings.TrimPrefix(r.URL.Path, "/api/v1")
		if r.Method != http.MethodGet {
			body, _ := io.ReadAll(r.Body)
			*changes = append(*changes, strings.TrimSpace(route+" "+string(body)))
		}
		response, ok := routes[route]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
		}
		w.Write([]byte(response))
	}))
	t.Cleanup(server.Close)

	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("APPDATA", dir)
	os.Mkdir(filepath.Join(dir, "telchat"), 0o700)
	os.WriteFile(filepath.Join(dir, "telchat", "tokens.json"), []byte(`{"access_token":"a","refresh_token":"r"}`), 0o600)
	store, err := api.DefaultTokenStore()
	if err != nil {
		t.Fatal(err)
	}
	out = new(bytes.Buffer)
	return &app{
		client: api.New(server.URL, store),
		in:     &prompter{in: bufio.NewReader(strings.NewReader(input)), out: io.Discard},
		out:    out,
	}, out, changes
}

func (a *app) execute(args ...string) error {
	cmd := a.rootCommand()
	cmd.SetArgs(args)
	return cmd.Execute()
}

func TestMessageIDs(t *testing.T) {
	routes := map[string]string{
		"GET /rooms":                     roomsJSON,
		"GET /rooms/r1/messages":         `[{"id":"abc1"},{"id":"abc2"},{"id":"def3"}]`,
		"DELETE /rooms/r1/messages/def3": "",
	}
	for prefix, want := range map[string]string{
		"DE":  "",
		"abc": "ID ambíguo 'abc' — corresponde a 2 mensagens. Usa mais caracteres.",
		"x":   "Mensagem não encontrada: x",
	} {
		a, _, changes := newTestApp(t, "", routes)
		err := a.execute("message", "delete", "geral", prefix, "-y")
		if want == "" && (err != nil || len(*changes) != 1) || want != "" && (err == nil || err.Error() != want || len(*changes) != 0) {
			t.Errorf("%s: %v, requests %q", prefix, err, *changes)
		}
	}
}

func TestConfirmation(t *testing.T) {
	routes := map[string]string{"GET /rooms": roomsJSON, "DELETE /rooms/r1": ""}
	for input, deleted := range map[string]bool{"y\n": true, "talvez\nsim\n": true, "n\n": false, "\n": false, "": false} {
		a, _, changes := newTestApp(t, input, routes)
		err := a.execute("room", "delete", "geral")
		if (err == nil) != deleted || (len(*changes) == 1) != deleted {
			t.Errorf("answer %q: %v, requests %q", input, err, *changes)
		}
	}
}

func TestCreateRoom(t *testing.T) {
	a, out, changes := newTestApp(t, "", map[string]string{"POST /rooms": `{"id":"r1","name":"x"}`})
	if err := a.execute("room", "create", "x", "--private"); err != nil {
		t.Fatal(err)
	}
	if want := `POST /rooms {"name":"x","type":"private"}`; (*changes)[0] != want {
		t.Errorf("got %s, want %s", (*changes)[0], want)
	}
	if !strings.Contains(out.String(), "Sala criada: x (r1)") {
		t.Errorf("output: %s", out)
	}
}

func TestPasswordsMustMatch(t *testing.T) {
	a, _, changes := newTestApp(t, "password1\npassword2\n", nil)
	if err := a.execute("register", "-u", "ana", "-e", "a@b.com"); err == nil || len(*changes) != 0 {
		t.Errorf("%v, requests %q", err, *changes)
	}
}

func TestOutputIsPrintable(t *testing.T) {
	a, out, _ := newTestApp(t, "", map[string]string{
		"GET /rooms":             roomsJSON,
		"GET /rooms/r1/messages": `[{"id":"m1","username":"bob","content":"a\u001b[2Jb","created_at":"2026-03-02T12:01:33Z"}]`,
	})
	if err := a.execute("message", "list", "geral"); err != nil {
		t.Fatal(err)
	}
	if s := out.String(); strings.Contains(s, "\x1b[2J") || !strings.Contains(s, "12:01") || !strings.Contains(s, "bob") {
		t.Errorf("output: %q", s)
	}
}
