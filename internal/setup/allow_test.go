package setup

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/lwlee2608/discord-mcp/internal/config"
	"github.com/lwlee2608/discord-mcp/internal/discord"
	"github.com/lwlee2608/discord-mcp/internal/secret"
)

const (
	aliID   = "111111111111111111"
	aliceID = "222222222222222222"
	bobID   = "333333333333333333"
)

var (
	ali   = discord.Member{User: discord.User{ID: aliID, Username: "ali", GlobalName: "Ali B"}}
	alice = discord.Member{User: discord.User{ID: aliceID, Username: "alice"}, Nick: "Al"}
	bob   = discord.Member{User: discord.User{ID: bobID, Username: "bob"}}
)

func withToken(t *testing.T) (string, *fakeAPI) {
	dir := isolate(t)
	if _, err := (secret.Store{Dir: dir}).Save(token); err != nil {
		t.Fatal(err)
	}
	f := newFakeAPI(t)
	f.guilds = []discord.Guild{{ID: "900000000000000001", Name: "Home"}, {ID: "900000000000000002", Name: "Work"}}
	return dir, f
}

func allow(t *testing.T, dir string, f *fakeAPI, query string) (string, error) {
	var out bytes.Buffer
	err := AllowUser(context.Background(), AllowOptions{ConfigDir: dir, BaseURL: f.srv.URL, Version: "test", Out: &out, Query: query})
	noLeak(t, out.String())
	if err != nil {
		noLeak(t, err.Error())
	}
	return out.String(), err
}

func allowed(t *testing.T, dir string) []string {
	cfg, err := config.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, u := range cfg.Users {
		ids = append(ids, u.ID)
	}
	return ids
}

func TestAllowUserOneMatch(t *testing.T) {
	dir, f := withToken(t)
	f.members["900000000000000001"] = []discord.Member{ali, bob}

	out, err := allow(t, dir, f, "ali")
	if err != nil {
		t.Fatal(err)
	}
	if ids := allowed(t, dir); len(ids) != 1 || ids[0] != aliID {
		t.Fatalf("allowed = %v", ids)
	}
	if !strings.Contains(out, "Allowed contact added: @ali Ali B ("+aliID+")") {
		t.Fatalf("out = %s", out)
	}
}

func TestAllowUserTwoMatchesAddsNone(t *testing.T) {
	dir, f := withToken(t)
	f.members["900000000000000001"] = []discord.Member{ali}
	f.members["900000000000000002"] = []discord.Member{alice}

	out, err := allow(t, dir, f, "ali")
	if err == nil || !strings.Contains(err.Error(), "no contact added") {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(out, aliID) || !strings.Contains(out, aliceID) {
		t.Fatalf("out = %s", out)
	}
	if ids := allowed(t, dir); len(ids) != 0 {
		t.Fatalf("allowed = %v", ids)
	}
}

func TestAllowUserSameUserInTwoServers(t *testing.T) {
	dir, f := withToken(t)
	f.members["900000000000000001"] = []discord.Member{ali}
	f.members["900000000000000002"] = []discord.Member{ali}

	if _, err := allow(t, dir, f, "@Ali"); err != nil {
		t.Fatal(err)
	}
	if ids := allowed(t, dir); len(ids) != 1 || ids[0] != aliID {
		t.Fatalf("allowed = %v", ids)
	}
}

func TestAllowUserIncompleteSearchAddsNone(t *testing.T) {
	dir, f := withToken(t)
	f.failing["900000000000000001"] = true
	f.members["900000000000000002"] = []discord.Member{ali}

	out, err := allow(t, dir, f, "ali")
	if err == nil || !strings.Contains(err.Error(), "search was incomplete") {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(out, "Could not search Home: discord: Missing Access") || !strings.Contains(out, aliID) {
		t.Fatalf("out = %s", out)
	}
	if ids := allowed(t, dir); len(ids) != 0 {
		t.Fatalf("allowed = %v", ids)
	}

	if _, err := allow(t, dir, f, aliID); err != nil {
		t.Fatal(err)
	}
	if ids := allowed(t, dir); len(ids) != 1 || ids[0] != aliID {
		t.Fatalf("allowed = %v", ids)
	}
}

func TestAllowUserAllServersFail(t *testing.T) {
	dir, f := withToken(t)
	f.failing["900000000000000001"] = true
	f.failing["900000000000000002"] = true

	if _, err := allow(t, dir, f, "ali"); err == nil || !strings.Contains(err.Error(), "could not search any") {
		t.Fatalf("err = %v", err)
	}
}

func TestAllowUserByID(t *testing.T) {
	dir, f := withToken(t)
	f.members["900000000000000002"] = []discord.Member{ali, alice}

	if _, err := allow(t, dir, f, aliceID); err != nil {
		t.Fatal(err)
	}
	if _, err := allow(t, dir, f, bobID); err == nil || !strings.Contains(err.Error(), "no member") {
		t.Fatalf("err = %v", err)
	}
	if ids := allowed(t, dir); len(ids) != 1 || ids[0] != aliceID {
		t.Fatalf("allowed = %v", ids)
	}
}

func TestAllowUserNoMatch(t *testing.T) {
	dir, f := withToken(t)
	f.members["900000000000000001"] = []discord.Member{bob}

	if _, err := allow(t, dir, f, "ali"); err == nil || !strings.Contains(err.Error(), "try the person's username or user ID") {
		t.Fatalf("err = %v", err)
	}
}

func TestAllowUserWithoutToken(t *testing.T) {
	dir := isolate(t)
	f := newFakeAPI(t)
	if _, err := allow(t, dir, f, "ali"); err == nil || !strings.Contains(err.Error(), "no bot token") || len(f.requests) != 0 {
		t.Fatalf("err = %v, requests = %v", err, f.requests)
	}
}

func TestAllowStatus(t *testing.T) {
	dir, f := withToken(t)
	f.members["900000000000000002"] = []discord.Member{ali}
	cfg := config.Config{Users: []config.User{{ID: aliID, Username: "ali"}, {ID: bobID, Username: "bob"}}}
	if err := config.Save(dir, cfg); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := Status(context.Background(), StatusOptions{ConfigDir: dir, BaseURL: f.srv.URL, Version: "test", Out: &out}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Bot: @helper_bot in 2 servers (token in system keyring)", "Reachable: @ali (" + aliID + "), in Work", "Cannot DM: @bob", "Ready."} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q in:\n%s", want, out.String())
		}
	}
	noLeak(t, out.String())
}
