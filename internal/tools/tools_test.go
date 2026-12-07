package tools

import (
	"cmp"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/zalando/go-keyring"

	"github.com/lwlee2608/discord-mcp/internal/config"
	"github.com/lwlee2608/discord-mcp/internal/discord"
	"github.com/lwlee2608/discord-mcp/internal/secret"
)

const (
	token   = "MTIzNDU2Nzg5MDEyMzQ1Njc4" + ".GfakeX." + "fake-test-token-not-real-0000000"
	aliID   = "111111111111111111"
	guildID = "900000000000000001"
)

type fakeAPI struct {
	mu       sync.Mutex
	srv      *httptest.Server
	requests []string
	failPost string
	dms      map[string]string
	history  map[string][]discord.Message
	failRead map[string]bool
	members  []discord.Member
	failEdit string
}

func newFakeAPI(t *testing.T) *fakeAPI {
	f := &fakeAPI{dms: map[string]string{}, history: map[string][]discord.Message{}, failRead: map[string]bool{}}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		body := recordBody(r)
		line := r.Method + " " + r.URL.EscapedPath()
		if r.URL.RawQuery != "" {
			line += "?" + r.URL.RawQuery
		}
		f.requests = append(f.requests, line+" "+string(body))
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		switch {
		case r.Header.Get("Authorization") != "Bot "+token:
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"message":"401: Unauthorized","code":0}`)
		case r.URL.Path == "/users/@me/channels":
			var in struct {
				RecipientID string `json:"recipient_id"`
			}
			_ = json.Unmarshal(body, &in)
			_, _ = io.WriteString(w, `{"id":"`+cmp.Or(f.dms[in.RecipientID], "777")+`","type":1}`)
		case strings.Contains(r.URL.Path, "/reactions/"):
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && len(parts) == 3 && parts[0] == "channels" && f.failRead[parts[1]]:
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `{"message":"Missing Access","code":50001}`)
		case r.Method == http.MethodGet && len(parts) == 3 && parts[0] == "channels" && parts[2] == "messages":
			_ = json.NewEncoder(w).Encode(f.page(parts[1], r.URL.Query()))
		case len(parts) == 3 && parts[0] == "channels" && parts[2] == "messages" && f.failPost != "":
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, f.failPost)
		case len(parts) == 3 && parts[0] == "channels" && parts[2] == "messages":
			_, _ = io.WriteString(w, `{"id":"888","channel_id":"`+parts[1]+`"}`)
		case r.Method == http.MethodPatch && len(parts) == 4 && parts[0] == "channels" && f.failEdit != "":
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, f.failEdit)
		case r.Method == http.MethodPatch && len(parts) == 4 && parts[0] == "channels" && parts[2] == "messages":
			_, _ = io.WriteString(w, `{"id":"`+parts[3]+`","channel_id":"`+parts[1]+`"}`)
		case r.Method == http.MethodGet && len(parts) == 2 && parts[0] == "channels":
			_, _ = io.WriteString(w, `{"id":"`+parts[1]+`","type":0,"guild_id":"`+guildID+`"}`)
		case r.Method == http.MethodGet && len(parts) == 4 && parts[0] == "guilds" && parts[2] == "members" && parts[3] == "search":
			_ = json.NewEncoder(w).Encode(f.search(r.URL.Query().Get("query")))
		case r.Method == http.MethodGet && len(parts) == 4 && parts[0] == "guilds" && parts[2] == "members":
			i := slices.IndexFunc(f.members, func(m discord.Member) bool { return m.User.ID == parts[3] })
			if i < 0 {
				w.WriteHeader(http.StatusNotFound)
				_, _ = io.WriteString(w, `{"message":"Unknown Member","code":10007}`)
				break
			}
			_ = json.NewEncoder(w).Encode(f.members[i])
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func recordBody(r *http.Request) []byte {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		body, _ := io.ReadAll(r.Body)
		return body
	}
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		return []byte("bad multipart: " + err.Error())
	}
	parts := []string{r.FormValue("payload_json")}
	for i := 0; ; i++ {
		files := r.MultipartForm.File["files["+strconv.Itoa(i)+"]"]
		if len(files) == 0 {
			break
		}
		parts = append(parts, files[0].Filename+"("+strconv.FormatInt(files[0].Size, 10)+")")
	}
	return []byte(strings.Join(parts, " "))
}

func (f *fakeAPI) page(channelID string, q url.Values) []discord.Message {
	all := f.history[channelID]
	if before := q.Get("before"); before != "" {
		i := slices.IndexFunc(all, func(m discord.Message) bool { return m.ID == before })
		all = all[i+1:]
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	return all[:min(limit, len(all))]
}

func (f *fakeAPI) search(query string) []discord.Member {
	found := []discord.Member{}
	for _, m := range f.members {
		if strings.HasPrefix(strings.ToLower(m.User.Username), strings.ToLower(query)) || strings.HasPrefix(strings.ToLower(m.Nick), strings.ToLower(query)) {
			found = append(found, m)
		}
	}
	return found
}

func setup(t *testing.T, users ...config.User) (string, *fakeAPI) {
	return setupConfig(t, config.Config{Users: users})
}

func setupConfig(t *testing.T, cfg config.Config) (string, *fakeAPI) {
	keyring.MockInit()
	t.Setenv(secret.EnvVar, "")
	dir := t.TempDir()
	if _, err := (secret.Store{Dir: dir}).Save(token); err != nil {
		t.Fatal(err)
	}
	if err := config.Save(dir, cfg); err != nil {
		t.Fatal(err)
	}
	return dir, newFakeAPI(t)
}

func newSession(t *testing.T, dir, baseURL string) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	ct, st := mcp.NewInMemoryTransports()
	if _, err := NewServer(dir, baseURL, "test").Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func connect(t *testing.T, dir, baseURL string) func(tool string, args map[string]any) *mcp.CallToolResult {
	t.Helper()
	session := newSession(t, dir, baseURL)
	return func(tool string, args map[string]any) *mcp.CallToolResult {
		res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(text(res), "fake-test-token") {
			t.Fatal("token leaked into the tool result")
		}
		return res
	}
}

func text(res *mcp.CallToolResult) string {
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String()
}

var (
	ali     = config.User{ID: aliID, Username: "ali", Name: "Ali B"}
	general = config.Channel{ID: "800000000000000001", Name: "general", Guild: "Home"}
)

func TestSendMessageOpensDMAndPosts(t *testing.T) {
	dir, f := setup(t, ali, config.User{ID: "222222222222222222", Username: "bob"})
	call := connect(t, dir, f.srv.URL)

	res := call("send_message", map[string]any{"target": "ali", "text": "hello"})
	if res.IsError {
		t.Fatalf("error: %s", text(res))
	}
	want := []string{
		`POST /users/@me/channels {"recipient_id":"` + aliID + `"}`,
		`POST /channels/777/messages {"content":"hello","allowed_mentions":{"parse":[]}}`,
	}
	if strings.Join(f.requests, "\n") != strings.Join(want, "\n") {
		t.Fatalf("requests = %q", f.requests)
	}
	if !strings.Contains(text(res), `"message_id":"888"`) {
		t.Fatalf("result = %s", text(res))
	}
}

func TestSendMessageMaxLength(t *testing.T) {
	dir, f := setup(t, ali)
	res := connect(t, dir, f.srv.URL)("send_message", map[string]any{"text": strings.Repeat("é", 2000)})
	if res.IsError || len(f.requests) != 2 {
		t.Fatalf("result = %s, requests = %d", text(res), len(f.requests))
	}
}

func TestSendMessageRejects(t *testing.T) {
	cases := []struct {
		name  string
		users []config.User
		args  map[string]any
		want  string
	}{
		{"not allowed", []config.User{ali}, map[string]any{"target": "bob", "text": "hi"}, `"bob" is not allowed`},
		{"not allowed id", []config.User{ali}, map[string]any{"target": "222222222222222222", "text": "hi"}, "is not allowed"},
		{"empty allowlist", nil, map[string]any{"target": "ali", "text": "hi"}, "no allowed contacts"},
		{"empty allowlist, no target", nil, map[string]any{"text": "hi"}, "no allowed contacts"},
		{"2001 characters", []config.User{ali}, map[string]any{"text": strings.Repeat("a", 2001)}, "text is 2001 characters"},
		{"empty text", []config.User{ali}, map[string]any{"text": ""}, "text is 0 characters; Discord takes 1 to 2000, or 0 with images"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir, f := setup(t, tc.users...)
			res := connect(t, dir, f.srv.URL)("send_message", tc.args)
			if !res.IsError || !strings.Contains(text(res), tc.want) {
				t.Fatalf("result = %v %s", res.IsError, text(res))
			}
			if len(f.requests) != 0 {
				t.Fatalf("requests = %q", f.requests)
			}
		})
	}
}

func TestSendMessageCannotDM(t *testing.T) {
	dir, f := setup(t, ali)
	f.failPost = `{"message":"Cannot send messages to this user","code":50007}`
	res := connect(t, dir, f.srv.URL)("send_message", map[string]any{"text": "hi"})
	if !res.IsError || !strings.HasPrefix(text(res), "cannot DM this user:") {
		t.Fatalf("result = %v %s", res.IsError, text(res))
	}
}

func TestSendMessageWithoutToken(t *testing.T) {
	keyring.MockInit()
	t.Setenv(secret.EnvVar, "")
	f := newFakeAPI(t)
	res := connect(t, t.TempDir(), f.srv.URL)("send_message", map[string]any{"text": "hi"})
	if !res.IsError || !strings.Contains(text(res), "no bot token") || len(f.requests) != 0 {
		t.Fatalf("result = %v %s", res.IsError, text(res))
	}
}

func TestChannelSendMessagePostsWithoutPings(t *testing.T) {
	dir, f := setupConfig(t, config.Config{Users: []config.User{ali}, Channels: []config.Channel{general}})
	res := connect(t, dir, f.srv.URL)("send_message", map[string]any{"target": "#general", "text": "@everyone hi"})
	if res.IsError {
		t.Fatalf("error: %s", text(res))
	}
	want := `POST /channels/` + general.ID + `/messages {"content":"@everyone hi","allowed_mentions":{"parse":[]}}`
	if strings.Join(f.requests, "\n") != want {
		t.Fatalf("requests = %q", f.requests)
	}
	if !strings.Contains(text(res), `"channel_id":"`+general.ID+`"`) {
		t.Fatalf("result = %s", text(res))
	}
}

func TestChannelSendMessageRejects(t *testing.T) {
	aliChannel := config.Channel{ID: "800000000000000002", Name: "ali", Guild: "Work"}
	cases := []struct {
		name string
		cfg  config.Config
		args map[string]any
		want string
	}{
		{"not allowed channel", config.Config{Channels: []config.Channel{general}}, map[string]any{"target": "#random", "text": "hi"}, `"#random" is not allowed`},
		{"not allowed channel id", config.Config{Channels: []config.Channel{general}}, map[string]any{"target": "800000000000000009", "text": "hi"}, "is not allowed"},
		{"contact and channel share a name", config.Config{Users: []config.User{ali}, Channels: []config.Channel{aliChannel}}, map[string]any{"target": "ali", "text": "hi"}, "use an id: @ali Ali B (" + aliID + "), #ali in Work"},
		{"two targets, none named", config.Config{Users: []config.User{ali}, Channels: []config.Channel{general}}, map[string]any{"text": "hi"}, "target is required"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir, f := setupConfig(t, tc.cfg)
			res := connect(t, dir, f.srv.URL)("send_message", tc.args)
			if !res.IsError || !strings.Contains(text(res), tc.want) {
				t.Fatalf("result = %v %s", res.IsError, text(res))
			}
			if len(f.requests) != 0 {
				t.Fatalf("requests = %q", f.requests)
			}
		})
	}
}
