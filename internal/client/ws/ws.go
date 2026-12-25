// Package ws receives the live events of chat rooms.
package ws

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/coder/websocket"

	"github.com/Erasmo-Veloso/telchat/internal/client/api"
)

const (
	initialBackoff = time.Second
	maxBackoff     = 30 * time.Second
	dialTimeout    = 10 * time.Second
	readLimit      = 1 << 20
)

// Kinds of message events.
const (
	Created = ""
	Updated = "message_updated"
	Deleted = "message_deleted"
)

// Event is a change to a message. Updates only have the id and content, and
// deletions only the id.
type Event struct {
	Kind string `json:"type"`
	api.Message
}

// Status reports that the connection of a room was opened or lost.
type Status struct {
	RoomID    string
	Connected bool
}

// Listen passes the Events of a room, and Status changes of its connection, to
// emit. It reconnects until ctx is done.
func Listen(ctx context.Context, client *api.Client, roomID string, emit func(any)) {
	backoff := initialBackoff
	for {
		connected := listenOnce(ctx, client, roomID, emit)
		if ctx.Err() != nil {
			return
		}
		emit(Status{roomID, false})
		if connected {
			backoff = initialBackoff
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, maxBackoff)
	}
}

// listenOnce listens until the connection is lost, and reports whether it was
// ever open.
func listenOnce(ctx context.Context, client *api.Client, roomID string, emit func(any)) bool {
	dialCtx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	conn, resp, err := websocket.Dial(dialCtx, client.SocketURL(roomID), nil)
	if err != nil {
		if resp != nil && resp.StatusCode == http.StatusForbidden {
			// The access token may have expired. Any API call renews it.
			client.Me(ctx)
		}
		return false
	}
	defer conn.CloseNow()
	conn.SetReadLimit(readLimit)
	emit(Status{roomID, true})

	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return true
		}
		var event Event
		if json.Unmarshal(data, &event) != nil {
			continue
		}
		if event.RoomID == "" {
			event.RoomID = roomID
		}
		emit(event)
	}
}
