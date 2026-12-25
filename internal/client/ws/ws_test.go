package ws

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/Erasmo-Veloso/telchat/internal/client/api"
)

func TestListenReconnects(t *testing.T) {
	var connections atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		if connections.Add(1) == 1 {
			conn.Write(r.Context(), websocket.MessageText, []byte("not json"))
			conn.Write(r.Context(), websocket.MessageText, []byte(`{"id":"1","content":"um"}`))
			return // drops the connection
		}
		conn.Write(r.Context(), websocket.MessageText, []byte(`{"id":"1","room_id":"r","type":"message_deleted"}`))
		conn.Read(r.Context())
	}))
	defer server.Close()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	store, err := api.DefaultTokenStore()
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	events := make(chan any, 10)
	done := make(chan struct{})
	go func() {
		defer close(done)
		Listen(ctx, api.New(server.URL, store), "r", func(e any) { events <- e })
	}()

	for _, want := range []any{
		Status{"r", true},
		Event{Message: api.Message{ID: "1", RoomID: "r", Content: "um"}},
		Status{"r", false},
		Status{"r", true},
		Event{Kind: Deleted, Message: api.Message{ID: "1", RoomID: "r"}},
	} {
		select {
		case got := <-events:
			if got != want {
				t.Fatalf("got %+v, want %+v", got, want)
			}
		case <-ctx.Done():
			t.Fatalf("no event, want %+v", want)
		}
	}
	cancel()
	<-done
}
