package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxBodyBytes = 1 << 20

// fieldError describes one invalid input. Its format is the one clients of the
// original FastAPI backend expect in the "detail" of a 422 response.
type fieldError struct {
	Type  string         `json:"type"`
	Loc   []any          `json:"loc"`
	Msg   string         `json:"msg"`
	Input any            `json:"input"`
	Ctx   map[string]any `json:"ctx,omitempty"`
}

// input collects validation errors while reading a request.
type input struct {
	source string // "body" or "query"
	fields map[string]any
	errs   []fieldError
}

func (in *input) fail(typ, field, msg string, value any, ctx map[string]any) {
	in.errs = append(in.errs, fieldError{typ, []any{in.source, field}, msg, value, ctx})
}

func (in *input) valueError(field, msg string, value any) {
	in.fail("value_error", field, "Value error, "+msg, value, map[string]any{"error": map[string]any{}})
}

// err returns a 422 error if any field was invalid.
func (in *input) err() error {
	if len(in.errs) == 0 {
		return nil
	}
	return httpError{http.StatusUnprocessableEntity, in.errs}
}

func readBody(w http.ResponseWriter, r *http.Request) (*input, error) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return nil, httpError{http.StatusRequestEntityTooLarge, "Request body too large"}
		}
		return nil, err
	}
	invalid := func(e fieldError) error {
		return httpError{http.StatusUnprocessableEntity, []fieldError{e}}
	}
	if len(raw) == 0 {
		return nil, invalid(fieldError{Type: "missing", Loc: []any{"body"}, Msg: "Field required"})
	}
	var body any
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, invalid(fieldError{
			Type: "json_invalid", Loc: []any{"body"}, Msg: "JSON decode error",
			Input: map[string]any{}, Ctx: map[string]any{"error": err.Error()},
		})
	}
	fields, ok := body.(map[string]any)
	if !ok {
		return nil, invalid(fieldError{
			Type: "model_attributes_type", Loc: []any{"body"},
			Msg: "Input should be a valid dictionary or object to extract fields from", Input: body,
		})
	}
	return &input{source: "body", fields: fields}, nil
}

// text returns a required string field.
func (in *input) text(field string) (string, bool) {
	value, ok := in.fields[field]
	if !ok {
		in.fail("missing", field, "Field required", in.fields, nil)
		return "", false
	}
	s, ok := value.(string)
	if !ok {
		in.fail("string_type", field, "Input should be a valid string", value, nil)
	}
	return s, ok
}

// has reports whether an optional field is present and not null.
func (in *input) has(field string) bool { return in.fields[field] != nil }

func (in *input) username(field string) string {
	raw, ok := in.text(field)
	if !ok {
		return ""
	}
	name := strings.TrimSpace(raw)
	if n := utf8.RuneCountInString(name); n < 3 || n > 32 {
		in.valueError(field, "Username must be 3-32 characters", raw)
		return ""
	}
	alphanumeric := strings.Trim(name, "_-") != "" && !strings.ContainsFunc(name, func(r rune) bool {
		return r != '_' && r != '-' && !unicode.IsLetter(r) && !unicode.IsNumber(r)
	})
	if !alphanumeric {
		in.valueError(field, "Username may only contain letters, numbers, _ and -", raw)
		return ""
	}
	return name
}

func (in *input) password(field string) string {
	password, ok := in.text(field)
	if ok && utf8.RuneCountInString(password) < 8 {
		in.valueError(field, "Password must be at least 8 characters", password)
	}
	return password
}

func (in *input) email(field string) string {
	raw, ok := in.text(field)
	if !ok {
		return ""
	}
	email, err := normalizeEmail(raw)
	if err != nil {
		in.fail("value_error", field, "value is not a valid email address: "+err.Error(), raw, map[string]any{"reason": err.Error()})
	}
	return email
}

func (in *input) oneOf(field, fallback string, allowed ...string) string {
	value, ok := in.fields[field]
	if !ok {
		return fallback
	}
	if s, ok := value.(string); ok && slices.Contains(allowed, s) {
		return s
	}
	quoted := make([]string, len(allowed))
	for i, a := range allowed {
		quoted[i] = "'" + a + "'"
	}
	last := len(quoted) - 1
	expected := strings.Join(quoted[:last], ", ") + " or " + quoted[last]
	in.fail("literal_error", field, "Input should be "+expected, value, map[string]any{"expected": expected})
	return ""
}

// reservedTLDs can never receive mail (RFC 6761 and friends).
var reservedTLDs = []string{"arpa", "invalid", "local", "localhost", "onion", "test"}

// normalizeEmail validates an address and lower-cases its domain.
func normalizeEmail(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	at := strings.LastIndexByte(raw, '@')
	if at < 0 {
		return "", errors.New("An email address must have an @-sign.")
	}
	local, domain := raw[:at], strings.ToLower(raw[at+1:])
	if local == "" {
		return "", errors.New("There must be something before the @-sign.")
	}
	if domain == "" {
		return "", errors.New("There must be something after the @-sign.")
	}
	email := local + "@" + domain
	if len(local) > 64 || len(email) > 254 {
		return "", errors.New("The email address is too long.")
	}
	if strings.Contains(email, "..") {
		return "", errors.New("An email address cannot have two periods in a row.")
	}
	// Quoted local parts are valid in RFC 5322 but not accepted here.
	if addr, err := mail.ParseAddress(email); err != nil || addr.Address != email || strings.ContainsAny(local, "\"<> ") {
		return "", errors.New("The email address contains invalid characters.")
	}
	labels := strings.Split(domain, ".")
	if len(labels) < 2 {
		return "", errors.New("The part after the @-sign is not valid. It should have a period.")
	}
	for _, label := range labels {
		if label == "" || len(label) > 63 || strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") ||
			strings.ContainsFunc(label, func(r rune) bool {
				return r != '-' && !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r)
			}) {
			return "", errors.New("The part after the @-sign is not a valid domain name.")
		}
	}
	tld := labels[len(labels)-1]
	if slices.Contains(reservedTLDs, tld) {
		return "", errors.New("The part after the @-sign is a special-use or reserved name that cannot be used with email.")
	}
	if !strings.ContainsFunc(tld, unicode.IsLetter) {
		return "", errors.New("The part after the @-sign is not valid. It is not within a valid top-level domain.")
	}
	return email, nil
}

func readQuery(r *http.Request) (*input, url.Values) {
	return &input{source: "query"}, r.URL.Query()
}

// limit reads the "limit" query parameter.
func (in *input) limit(q url.Values, fallback, maximum int) int {
	if !q.Has("limit") {
		return fallback
	}
	raw := q.Get("limit")
	n, err := strconv.Atoi(raw)
	switch {
	case err != nil:
		in.fail("int_parsing", "limit", "Input should be a valid integer, unable to parse string as an integer", raw, nil)
	case n < 1:
		in.fail("greater_than_equal", "limit", "Input should be greater than or equal to 1", raw, map[string]any{"ge": 1})
	case n > maximum:
		in.fail("less_than_equal", "limit", fmt.Sprintf("Input should be less than or equal to %d", maximum), raw, map[string]any{"le": maximum})
	}
	return n
}

// isUUID reports whether s is a UUID in the canonical 36-character form.
func isUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
		} else if !('0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F') {
			return false
		}
	}
	return true
}

// pathID reads a UUID path parameter.
func pathID(r *http.Request, name string) (string, error) {
	raw := r.PathValue(name)
	if !isUUID(raw) {
		return "", httpError{http.StatusUnprocessableEntity, []fieldError{{
			Type: "uuid_parsing", Loc: []any{"path", name}, Msg: "Input should be a valid UUID", Input: raw,
		}}}
	}
	return strings.ToLower(raw), nil
}
