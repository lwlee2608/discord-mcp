package tools

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/lwlee2608/discord-mcp/internal/config"
	"github.com/lwlee2608/discord-mcp/internal/discord"
)

const (
	tboonID = "333333333333333333"
	tbID    = "444444444444444444"
)

var members = []discord.Member{
	{User: discord.User{ID: tboonID, Username: "tboon_", GlobalName: "tboon"}},
	{User: discord.User{ID: tbID, Username: "tboonie"}, Nick: "TB"},
}

func channelSetup(t *testing.T) (string, *fakeAPI) {
	dir, f := setupConfig(t, config.Config{Users: []config.User{ali}, Channels: []config.Channel{general}})
	f.members = slices.Clone(members)
	return dir, f
}

func lastRequest(f *fakeAPI) string {
	return strings.NewReplacer(`\u003c`, "<", `\u003e`, ">").Replace(f.requests[len(f.requests)-1])
}

func TestSendMessageMentions(t *testing.T) {
	cases := []struct {
		name     string
		text     string
		mentions []string
		content  string
		users    string
	}{
		{"display name in text, with punctuation", "hi @tboon: repo", []string{"tboon"}, "hi <@" + tboonID + ">: repo", tboonID},
		{"username in text", "hi @tboon_", []string{"tboon"}, "hi <@" + tboonID + ">", tboonID},
		{"not in text", "repo here", []string{"@tboon_"}, "<@" + tboonID + "> repo here", tboonID},
		{"by id", "hi", []string{tboonID}, "<@" + tboonID + "> hi", tboonID},
		{"by nick, two people", "@TB and @tboon", []string{"tb", "tboon"}, "<@" + tbID + "> and <@" + tboonID + ">", tbID + `","` + tboonID},
		{"same person twice", "@tboon", []string{"tboon", tboonID}, "<@" + tboonID + ">", tboonID},
		{"@everyone in text stays inert", "@everyone @tboon", []string{"tboon"}, "@everyone <@" + tboonID + ">", tboonID},
		{"longer non-ASCII word stays text", "@TBé", []string{"tb"}, "<@" + tbID + "> @TBé", tbID},
		{"sentence period", "thanks @tboon.", []string{"tboon"}, "thanks <@" + tboonID + ">.", tboonID},
		{"raw tag by id", "hi <@" + tboonID + "> there", []string{tboonID}, "hi <@" + tboonID + "> there", tboonID},
		{"id in text", "hi @" + tboonID, []string{tboonID}, "hi <@" + tboonID + ">", tboonID},
		{"trailing newline kept", "done\n", []string{"tboon"}, "<@" + tboonID + "> done\\n", tboonID},
		{"email stays text", "mail x@tboon_", []string{"tboon"}, "<@" + tboonID + "> mail x@tboon_", tboonID},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir, f := channelSetup(t)
			res := connect(t, dir, f.srv.URL)("send_message", map[string]any{"target": "#general", "text": tc.text, "mentions": tc.mentions})
			if res.IsError {
				t.Fatalf("error: %s", text(res))
			}
			want := `POST /channels/` + general.ID + `/messages {"content":"` + tc.content + `","allowed_mentions":{"parse":[],"users":["` + tc.users + `"]}}`
			if lastRequest(f) != want {
				t.Fatalf("request = %s\nwant      %s", lastRequest(f), want)
			}
			if !strings.Contains(text(res), `"mentioned":["@`) {
				t.Fatalf("result = %s", text(res))
			}
		})
	}
}

func TestSendMessageMentionRejects(t *testing.T) {
	cases := []struct {
		name     string
		target   string
		mentions []string
		want     string
	}{
		{"prefix match only", "#general", []string{"tbo"}, `no member named "tbo"`},
		{"unknown id", "#general", []string{"555555555555555555"}, "no member with id 555555555555555555"},
		{"everyone", "#general", []string{"@everyone"}, "never ping"},
		{"here", "#general", []string{"here"}, "never ping"},
		{"in a DM", "ali", []string{"tboon"}, "mentions work only in server channels"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir, f := channelSetup(t)
			res := connect(t, dir, f.srv.URL)("send_message", map[string]any{"target": tc.target, "text": "hi", "mentions": tc.mentions})
			if !res.IsError || !strings.Contains(text(res), tc.want) || !strings.Contains(text(res), "nothing was sent") {
				t.Fatalf("result = %v %s", res.IsError, text(res))
			}
			for _, r := range f.requests {
				if strings.Contains(r, "/messages") {
					t.Fatalf("sent: %q", f.requests)
				}
			}
		})
	}
}

func TestSendMessageMentionAmbiguous(t *testing.T) {
	dir, f := channelSetup(t)
	f.members = append(f.members, discord.Member{User: discord.User{ID: "666666666666666666", Username: "other"}, Nick: "tboon"})
	f.members[1].Nick = "tboon"
	res := connect(t, dir, f.srv.URL)("send_message", map[string]any{"target": "#general", "text": "hi", "mentions": []string{"tboon"}})
	if !res.IsError || !strings.Contains(text(res), "matches more than one member") {
		t.Fatalf("result = %v %s", res.IsError, text(res))
	}
}

func TestSendMessageMentionSearchFull(t *testing.T) {
	dir, f := channelSetup(t)
	for i := range memberSearchLimit {
		f.members = append(f.members, discord.Member{User: discord.User{ID: fmt.Sprintf("7%017d", i), Username: fmt.Sprintf("tboon%d", i)}})
	}
	res := connect(t, dir, f.srv.URL)("send_message", map[string]any{"target": "#general", "text": "hi", "mentions": []string{"tboon"}})
	if !res.IsError || !strings.Contains(text(res), "use a user id") {
		t.Fatalf("result = %v %s", res.IsError, text(res))
	}
}

func TestSendMessageMentionsTooLong(t *testing.T) {
	dir, f := channelSetup(t)
	res := connect(t, dir, f.srv.URL)("send_message", map[string]any{"target": "#general", "text": strings.Repeat("a", 1990), "mentions": []string{"tboon"}})
	if !res.IsError || !strings.Contains(text(res), "with mentions") {
		t.Fatalf("result = %v %s", res.IsError, text(res))
	}
}

func TestEditMessage(t *testing.T) {
	dir, f := channelSetup(t)
	res := connect(t, dir, f.srv.URL)("edit_message", map[string]any{"target": general.ID, "message_id": "100000000000000007", "text": "@tboon repo", "mentions": []string{"tboon"}})
	if res.IsError {
		t.Fatalf("error: %s", text(res))
	}
	want := `PATCH /channels/` + general.ID + `/messages/100000000000000007 {"content":"<@` + tboonID + `> repo","allowed_mentions":{"parse":[],"users":["` + tboonID + `"]}}`
	if lastRequest(f) != want {
		t.Fatalf("request = %s", lastRequest(f))
	}
	if !strings.Contains(text(res), `"message_id":"100000000000000007"`) {
		t.Fatalf("result = %s", text(res))
	}
}

func TestEditMessageRejects(t *testing.T) {
	cases := []struct {
		name     string
		args     map[string]any
		failEdit string
		want     string
	}{
		{"bad id", map[string]any{"target": general.ID, "message_id": "1/../x", "text": "hi"}, "", "is not a Discord message id"},
		{"not allowed", map[string]any{"target": hiddenID, "message_id": "100000000000000007", "text": "hi"}, "", "is not allowed"},
		{"someone else's message", map[string]any{"target": general.ID, "message_id": "100000000000000007", "text": "hi"}, `{"message":"Cannot edit a message authored by another user","code":50005}`, "the bot can edit only its own messages"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir, f := channelSetup(t)
			f.failEdit = tc.failEdit
			res := connect(t, dir, f.srv.URL)("edit_message", tc.args)
			if !res.IsError || !strings.Contains(text(res), tc.want) {
				t.Fatalf("result = %v %s", res.IsError, text(res))
			}
		})
	}
}
