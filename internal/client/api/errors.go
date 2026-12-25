package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
)

// AuthError means the server did not accept the credentials.
type AuthError struct {
	Detail string
}

func (e *AuthError) Error() string {
	return fmt.Sprintf("Sessão expirada ou token inválido (401): %s", e.Detail)
}

// NetworkError means the server could not be reached.
type NetworkError struct {
	err error
}

func (e *NetworkError) Unwrap() error { return e.err }

func (e *NetworkError) Error() string {
	var timeout net.Error
	if errors.As(e.err, &timeout) && timeout.Timeout() {
		return "Tempo limite excedido — o servidor não respondeu a tempo"
	}
	var op *net.OpError
	if errors.As(e.err, &op) && op.Op == "dial" {
		return "Não foi possível conectar ao servidor — verifique se está em execução"
	}
	// The method and URL that url.Error adds are noise to users.
	var u *url.Error
	if errors.As(e.err, &u) {
		return u.Err.Error()
	}
	return e.err.Error()
}

// StatusError is any other error response.
type StatusError struct {
	Status int
	Detail string
}

func (e *StatusError) Error() string { return fmt.Sprintf("HTTP %d: %s", e.Status, e.Detail) }

// errorDetail extracts a readable message from an error response.
func errorDetail(body []byte) string {
	var resp struct {
		Detail json.RawMessage `json:"detail"`
	}
	if json.Unmarshal(body, &resp) == nil && resp.Detail != nil {
		var text string
		if json.Unmarshal(resp.Detail, &text) == nil {
			return text
		}
		var fields []struct {
			Loc []any  `json:"loc"`
			Msg string `json:"msg"`
		}
		if json.Unmarshal(resp.Detail, &fields) == nil && len(fields) > 0 {
			msgs := make([]string, len(fields))
			for i, f := range fields {
				msgs[i] = strings.TrimPrefix(f.Msg, "Value error, ")
				if len(f.Loc) > 0 {
					msgs[i] = fmt.Sprintf("%v: %s", f.Loc[len(f.Loc)-1], msgs[i])
				}
			}
			return strings.Join(msgs, "; ")
		}
	}
	const maxLen = 200
	if len(body) > maxLen {
		body = body[:maxLen]
	}
	return strings.ToValidUTF8(string(body), "")
}
