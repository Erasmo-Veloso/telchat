package server

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/coder/websocket"
)

const (
	socketPingInterval = 20 * time.Second
	socketTimeout      = 20 * time.Second
)

// roomSocket streams the events of a room to one of its members. Browsers cannot
// set headers on WebSocket requests, so the access token is in the query.
func (s *Server) roomSocket(w http.ResponseWriter, r *http.Request) {
	forbidden := httpError{http.StatusForbidden, "Forbidden"}
	userID, ok := s.cfg.parseAccessToken(r.URL.Query().Get("token"))
	if !ok {
		s.writeError(w, r, forbidden)
		return
	}
	roomID, err := pathID(r, "room_id")
	if err != nil {
		s.writeError(w, r, forbidden)
		return
	}
	if _, err := s.store.joinedRoom(r.Context(), roomID, userID); err != nil {
		s.writeError(w, r, orHTTP(err, errNotFound, forbidden.status, "Forbidden"))
		return
	}

	// Subscribe before accepting, so that a client that sees the connection open
	// does not miss events.
	sub := s.redis.Subscribe(r.Context(), roomChannel(roomID))
	defer sub.Close()
	if _, err := sub.Receive(r.Context()); err != nil {
		s.writeError(w, r, err)
		return
	}

	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		// Requests are authenticated by token, not cookies, so other origins are
		// not a risk.
		InsecureSkipVerify: true,
	})
	if err != nil {
		s.log.Warn("ws.accept", "err", err) // Accept has already replied
		return
	}
	defer conn.CloseNow()

	log := s.log.With("user_id", userID, "room_id", roomID)
	log.Info("ws.connected")
	defer log.Info("ws.disconnected")

	// Clients have nothing to say, but reading handles pings and disconnections.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		defer cancel()
		for {
			if _, _, err := conn.Read(ctx); err != nil {
				return
			}
		}
	}()

	ping := time.NewTicker(socketPingInterval)
	defer ping.Stop()
	events := sub.Channel()
	for {
		var err error
		select {
		case <-ctx.Done():
			return
		case <-s.sockets.Done():
			conn.Close(websocket.StatusGoingAway, "server shutting down")
			return
		case event, open := <-events:
			if !open {
				return
			}
			err = withTimeout(ctx, func(ctx context.Context) error {
				return conn.Write(ctx, websocket.MessageText, []byte(event.Payload))
			})
		case <-ping.C:
			err = withTimeout(ctx, conn.Ping)
		}
		if err != nil {
			if !errors.Is(err, context.Canceled) {
				log.Warn("ws.send", "err", err)
			}
			return
		}
	}
}

func withTimeout(ctx context.Context, f func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(ctx, socketTimeout)
	defer cancel()
	return f(ctx)
}
