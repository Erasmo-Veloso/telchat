package api

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
)

// Tokens are the credentials of a session.
type Tokens struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
}

// TokenStore keeps the tokens between runs in a file only the user can read.
type TokenStore struct {
	path string
}

// DefaultTokenStore uses the platform's configuration directory.
func DefaultTokenStore() (TokenStore, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return TokenStore{}, err
	}
	variable, fallback := "XDG_CONFIG_HOME", filepath.Join(home, ".config")
	if runtime.GOOS == "windows" {
		variable, fallback = "APPDATA", filepath.Join(home, "AppData", "Roaming")
	}
	base := os.Getenv(variable)
	if base == "" {
		base = fallback
	}
	return TokenStore{filepath.Join(base, "telchat", "tokens.json")}, nil
}

// Load returns the saved tokens. They are empty if there is no valid file.
func (s TokenStore) Load() Tokens {
	var t Tokens
	data, err := os.ReadFile(s.path)
	if err != nil || json.Unmarshal(data, &t) != nil {
		return Tokens{}
	}
	return t
}

// Save replaces the saved tokens.
func (s TokenStore) Save(t Tokens) error {
	data, err := json.Marshal(t)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	// Write to a new file, so that the tokens are never in one with wider
	// permissions and a crash cannot leave half of them.
	tmp, err := os.CreateTemp(filepath.Dir(s.path), "tokens-*") // mode 0600
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.path)
}

// Clear deletes the saved tokens.
func (s TokenStore) Clear() error {
	if err := os.Remove(s.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
