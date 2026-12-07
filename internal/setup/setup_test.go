package setup

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/zalando/go-keyring"

	"github.com/lwlee2608/discord-mcp/internal/discord"
	"github.com/lwlee2608/discord-mcp/internal/secret"
)

const (
	token      = "MTIzNDU2Nzg5MDEyMzQ1Njc4" + ".GfakeX." + "fake-test-token-not-real-0000000"
	secretPart = "fake-test-token"
	botID      = "123456789012345678"
)

type fakeAPI struct {
	mu       sync.Mutex
	srv      *httptest.Server
	bots     map[string]discord.User
	guilds   []discord.Guild
	members  map[string][]discord.Member
	channels map[string][]discord.Channel
	failing  map[string]bool
	hidden   map[string]bool
	appFlags int
	requests []string
}

func newFakeAPI(t *testing.T) *fakeAPI {
	f := &fakeAPI{
		bots:     map[string]discord.User{token: {ID: botID, Username: "helper_bot"}},
		members:  map[string][]discord.Member{},
		channels: map[string][]discord.Channel{},
		failing:  map[string]bool{},
		hidden:   map[string]bool{},
	}
	f.srv = httptest.NewServer(http.HandlerFunc(f.handle))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeAPI) handle(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, r.Method+" "+r.URL.Path)
	bot, ok := f.bots[strings.TrimPrefix(r.Header.Get("Authorization"), "Bot ")]
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"message":"401: Unauthorized","code":0}`))
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	switch {
	case len(parts) > 1 && parts[0] == "guilds" && f.failing[parts[1]]:
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"Missing Access","code":50001}`))
	case r.URL.Path == "/users/@me":
		reply(w, bot)
	case r.URL.Path == "/applications/@me":
		reply(w, discord.Application{ID: botID, Flags: f.appFlags})
	case len(parts) == 2 && parts[0] == "channels" && f.hidden[parts[1]]:
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"Missing Access","code":50001}`))
	case len(parts) == 2 && parts[0] == "channels":
		for _, channels := range f.channels {
			for _, c := range channels {
				if c.ID == parts[1] {
					reply(w, c)
					return
				}
			}
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"Unknown Channel","code":10003}`))
	case r.URL.Path == "/users/@me/guilds":
		reply(w, f.guilds)
	case len(parts) == 3 && parts[0] == "guilds" && parts[2] == "channels":
		reply(w, f.channels[parts[1]])
	case len(parts) == 4 && parts[0] == "guilds" && parts[3] == "search":
		q := strings.ToLower(r.URL.Query().Get("query"))
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		found := []discord.Member{}
		for _, m := range f.members[parts[1]] {
			if len(found) < limit && (strings.HasPrefix(strings.ToLower(m.User.Username), q) || m.Nick != "" && strings.HasPrefix(strings.ToLower(m.Nick), q)) {
				found = append(found, m)
			}
		}
		reply(w, found)
	case len(parts) == 4 && parts[0] == "guilds" && parts[2] == "members":
		for _, m := range f.members[parts[1]] {
			if m.User.ID == parts[3] {
				reply(w, m)
				return
			}
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"Unknown Member","code":10007}`))
	default:
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"404: Not Found","code":0}`))
	}
}

func reply(w http.ResponseWriter, v any) {
	_ = json.NewEncoder(w).Encode(v)
}

func noLeak(t *testing.T, texts ...string) {
	t.Helper()
	for _, s := range texts {
		if strings.Contains(s, secretPart) {
			t.Fatal("token leaked into output")
		}
	}
}

func isolate(t *testing.T) string {
	keyring.MockInit()
	t.Setenv(secret.EnvVar, "")
	return t.TempDir()
}

func TestSetupSavesTokenAndPrintsInvite(t *testing.T) {
	dir := isolate(t)
	f := newFakeAPI(t)
	var out bytes.Buffer
	var opened string
	err := Run(context.Background(), Options{
		ConfigDir: dir, BaseURL: f.srv.URL, Version: "test", Out: &out,
		Clipboard: func() string { return " " + token + "\n" },
		Open:      func(url string) { opened = url },
	})
	if err != nil {
		t.Fatal(err)
	}
	link := "https://discord.com/oauth2/authorize?client_id=" + botID + "&scope=bot&permissions=101440"
	if !strings.Contains(out.String(), link) || opened != link {
		t.Fatalf("out = %s\nopened = %s", out.String(), opened)
	}
	if got, _ := (secret.Store{Dir: dir}).LoadStored(); got != token {
		t.Fatal("token not saved")
	}
	noLeak(t, out.String())
}

func TestSetupRejectedTokenNotSaved(t *testing.T) {
	dir := isolate(t)
	f := newFakeAPI(t)
	f.bots = map[string]discord.User{}
	var out bytes.Buffer
	err := Run(context.Background(), Options{
		ConfigDir: dir, BaseURL: f.srv.URL, Version: "test", Out: &out,
		Prompt: func() (string, error) { return token, nil },
	})
	if err == nil || !strings.Contains(err.Error(), "rejected the token") {
		t.Fatalf("err = %v", err)
	}
	if got, _ := (secret.Store{Dir: dir}).LoadStored(); got != "" {
		t.Fatal("rejected token saved")
	}
	noLeak(t, out.String(), err.Error())
}

func TestSetupTokenShapeOnlyFiltersClipboard(t *testing.T) {
	dir := isolate(t)
	f := newFakeAPI(t)
	odd := "odd-shaped-" + secretPart
	f.bots[odd] = discord.User{ID: botID, Username: "helper_bot"}
	var out bytes.Buffer
	err := Run(context.Background(), Options{
		ConfigDir: dir, BaseURL: f.srv.URL, Version: "test", Out: &out,
		Clipboard: func() string { return "not a token" },
		Prompt:    func() (string, error) { return odd, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := (secret.Store{Dir: dir}).LoadStored(); got != odd {
		t.Fatal("prompted token not saved")
	}
	noLeak(t, out.String())
}
