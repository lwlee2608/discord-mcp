package tools

import (
	"strings"
	"testing"

	"github.com/lwlee2608/discord-mcp/internal/config"
)

func TestReactAddsEscapedEmoji(t *testing.T) {
	cases := []struct{ emoji, path string }{
		{"👍", "%F0%9F%91%8D"},
		{"#️⃣", "%23%EF%B8%8F%E2%83%A3"},
		{"party:123456789012345678", "party:123456789012345678"},
		{"<:party:123456789012345678>", "party:123456789012345678"},
		{"<a:dance:123456789012345678>", "dance:123456789012345678"},
	}
	for _, tc := range cases {
		dir, f := setupConfig(t, config.Config{Users: []config.User{ali}, Channels: []config.Channel{general}})
		res := connect(t, dir, f.srv.URL)("react_to_message", map[string]any{"target": general.ID, "message_id": "100000000000001004", "emoji": tc.emoji})
		want := "PUT /channels/" + general.ID + "/messages/100000000000001004/reactions/" + tc.path + "/@me "
		if res.IsError || strings.Join(f.requests, "\n") != want {
			t.Errorf("%s: result = %v %s, requests = %q", tc.emoji, res.IsError, text(res), f.requests)
		}
	}
}

func TestReactRemoveDeletesOnlyThatEmoji(t *testing.T) {
	dir, f := setup(t, ali)
	res := connect(t, dir, f.srv.URL)("react_to_message", map[string]any{"message_id": "100000000000001005", "emoji": "👍", "remove": true})
	if res.IsError {
		t.Fatalf("error: %s", text(res))
	}
	want := []string{
		`POST /users/@me/channels {"recipient_id":"` + aliID + `"}`,
		"DELETE /channels/777/messages/100000000000001005/reactions/%F0%9F%91%8D/@me ",
	}
	if strings.Join(f.requests, "\n") != strings.Join(want, "\n") {
		t.Fatalf("requests = %q", f.requests)
	}
	if !strings.Contains(text(res), `"removed":true`) {
		t.Fatalf("result = %s", text(res))
	}
}

func TestReactRejects(t *testing.T) {
	cases := []struct {
		name string
		cfg  config.Config
		args map[string]any
		want string
	}{
		{"not allowed channel", config.Config{Channels: []config.Channel{general}}, map[string]any{"target": hiddenID, "message_id": "100000000000000001", "emoji": "👍"}, "is not allowed"},
		{"empty allowlist", config.Config{}, map[string]any{"message_id": "100000000000000001", "emoji": "👍"}, "no allowed contacts or channels"},
		{"no emoji", config.Config{Channels: []config.Channel{general}}, map[string]any{"message_id": "100000000000000001", "emoji": " "}, "emoji is required"},
		{"no message", config.Config{Channels: []config.Channel{general}}, map[string]any{"message_id": "", "emoji": "👍"}, "is not a Discord message id"},
		{"message id not a snowflake", config.Config{Channels: []config.Channel{general}}, map[string]any{"message_id": "1/../../x", "emoji": "👍"}, `message_id "1/../../x" is not a Discord message id`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir, f := setupConfig(t, tc.cfg)
			res := connect(t, dir, f.srv.URL)("react_to_message", tc.args)
			if !res.IsError || !strings.Contains(text(res), tc.want) || len(f.requests) != 0 {
				t.Fatalf("result = %v %s, requests = %q", res.IsError, text(res), f.requests)
			}
		})
	}
}
