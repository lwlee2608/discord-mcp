package secret

import (
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/zalando/go-keyring"
)

const (
	EnvVar   = "DISCORD_BOT_TOKEN"
	service  = "discord-mcp"
	account  = "bot-token"
	fileName = "token"
)

var (
	tokenPattern = regexp.MustCompile(`^([A-Za-z0-9_-]{20,}={0,2})\.[A-Za-z0-9_-]{6,}\.[A-Za-z0-9_-]{27,}$`)
	idPattern    = regexp.MustCompile(`^[0-9]{17,20}$`)
)

// A bot token's first part is the bot's user id in base64.
func Valid(token string) bool {
	m := tokenPattern.FindStringSubmatch(token)
	if m == nil {
		return false
	}
	id, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(m[1], "="))
	return err == nil && idPattern.Match(id)
}

type Store struct {
	Dir string
}

func (s Store) Load() (string, error) {
	if token := strings.TrimSpace(os.Getenv(EnvVar)); token != "" {
		return token, nil
	}
	return s.LoadStored()
}

func (s Store) LoadStored() (string, error) {
	if token, err := keyring.Get(service, account); err == nil {
		return token, nil
	}
	data, err := os.ReadFile(s.file())
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return strings.TrimSpace(string(data)), err
}

func (s Store) Source() string {
	if strings.TrimSpace(os.Getenv(EnvVar)) != "" {
		return EnvVar + " env var"
	}
	if _, err := keyring.Get(service, account); err == nil {
		return "system keyring"
	}
	if _, err := os.Stat(s.file()); err == nil {
		return s.file()
	}
	return ""
}

func (s Store) Save(token string) (location string, err error) {
	if err := keyring.Set(service, account, token); err == nil {
		_ = os.Remove(s.file())
		return "system keyring", nil
	}
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(s.file(), []byte(token+"\n"), 0o600); err != nil {
		return "", err
	}
	return s.file() + " (no system keyring found)", nil
}

func (s Store) file() string {
	return filepath.Join(s.Dir, fileName)
}
