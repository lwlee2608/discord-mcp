package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const fileName = "config.json"

type User struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Name     string `json:"name,omitempty"`
}

func (u User) String() string {
	if u.Name != "" && u.Name != u.Username {
		return fmt.Sprintf("@%s %s (%s)", u.Username, u.Name, u.ID)
	}
	return fmt.Sprintf("@%s (%s)", u.Username, u.ID)
}

type Channel struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Guild string `json:"guild"`
}

func (c Channel) String() string {
	return fmt.Sprintf("#%s in %s (%s)", c.Name, c.Guild, c.ID)
}

type Config struct {
	Users    []User    `json:"users"`
	Channels []Channel `json:"channels,omitempty"`
}

func Dir() (string, error) {
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		return filepath.Join(dir, "discord-mcp"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "discord-mcp"), nil
}

func Load(dir string) (Config, error) {
	var cfg Config
	data, err := os.ReadFile(filepath.Join(dir, fileName))
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	return cfg, json.Unmarshal(data, &cfg)
}

func Save(dir string, cfg Config) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, fileName+".*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(append(data, '\n')); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, fileName))
}

func (c *Config) Add(u User) (added bool) {
	for i, old := range c.Users {
		if old.ID == u.ID {
			c.Users[i] = u
			return false
		}
	}
	c.Users = append(c.Users, u)
	return true
}

func (c *Config) AddChannel(ch Channel) (added bool) {
	for i, old := range c.Channels {
		if old.ID == ch.ID {
			c.Channels[i] = ch
			return false
		}
	}
	c.Channels = append(c.Channels, ch)
	return true
}

type Target struct {
	User    *User
	Channel *Channel
}

func (t Target) ID() string {
	if t.User != nil {
		return t.User.ID
	}
	return t.Channel.ID
}

func (t Target) String() string {
	if t.User != nil {
		return t.User.String()
	}
	return t.Channel.String()
}

func (t Target) matches(s string) bool {
	if u := t.User; u != nil {
		return s == u.ID || strings.EqualFold(strings.TrimPrefix(s, "@"), u.Username) || u.Name != "" && strings.EqualFold(s, u.Name)
	}
	return s == t.Channel.ID || strings.EqualFold(strings.TrimPrefix(s, "#"), t.Channel.Name)
}

func (c Config) Targets() []Target {
	var all []Target
	for i := range c.Users {
		all = append(all, Target{User: &c.Users[i]})
	}
	for i := range c.Channels {
		all = append(all, Target{Channel: &c.Channels[i]})
	}
	return all
}

func (c Config) Resolve(target string) (Target, error) {
	all := c.Targets()
	if len(all) == 0 {
		return Target{}, errors.New("no allowed contacts or channels; run `discord-mcp allow user <name>` or `discord-mcp allow channel`")
	}
	if target == "" {
		if len(all) == 1 {
			return all[0], nil
		}
		return Target{}, fmt.Errorf("target is required; allowed: %s", list(all))
	}

	var found []Target
	for _, t := range all {
		if t.matches(target) {
			found = append(found, t)
		}
	}
	switch len(found) {
	case 1:
		return found[0], nil
	case 0:
		return Target{}, fmt.Errorf("%q is not allowed; allowed: %s", target, list(all))
	}
	return Target{}, fmt.Errorf("%q matches more than one allowed target; use an id: %s", target, list(found))
}

func list(targets []Target) string {
	names := make([]string, len(targets))
	for i, t := range targets {
		names[i] = t.String()
	}
	return strings.Join(names, ", ")
}
