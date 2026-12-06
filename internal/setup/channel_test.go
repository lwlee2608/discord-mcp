package setup

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/lwlee2608/discord-mcp/internal/config"
	"github.com/lwlee2608/discord-mcp/internal/discord"
)

const (
	homeGeneral = "800000000000000001"
	homeVoice   = "800000000000000002"
	homeNews    = "800000000000000003"
	workGeneral = "800000000000000004"
	workDev     = "800000000000000005"
)

func withChannels(t *testing.T) (string, *fakeAPI) {
	dir, f := withToken(t)
	f.channels["900000000000000001"] = []discord.Channel{
		{ID: homeNews, Type: 5, Name: "news", Position: 2},
		{ID: homeVoice, Type: 2, Name: "voice", Position: 1},
		{ID: homeGeneral, Type: 0, Name: "general", Position: 0},
	}
	f.channels["900000000000000002"] = []discord.Channel{
		{ID: workGeneral, Type: 0, Name: "general"},
		{ID: workDev, Type: 0, Name: "dev", Position: 1},
	}
	return dir, f
}

func allowChannel(t *testing.T, dir string, f *fakeAPI, query string) (string, error) {
	var out bytes.Buffer
	err := AllowChannel(context.Background(), AllowOptions{ConfigDir: dir, BaseURL: f.srv.URL, Version: "test", Out: &out, Query: query})
	noLeak(t, out.String())
	if err != nil {
		noLeak(t, err.Error())
	}
	return out.String(), err
}

func allowedChannels(t *testing.T, dir string) []string {
	cfg, err := config.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, c := range cfg.Channels {
		ids = append(ids, c.ID)
	}
	return ids
}

func TestAllowChannelListsTwoServers(t *testing.T) {
	dir, f := withChannels(t)

	out, err := allowChannel(t, dir, f, "")
	if err != nil {
		t.Fatal(err)
	}
	want := "  #general in Home (" + homeGeneral + ")\n  #news in Home (" + homeNews + ")\n  #general in Work (" + workGeneral + ")\n  #dev in Work (" + workDev + ")\n"
	if !strings.Contains(out, want) || strings.Contains(out, "voice") || !strings.Contains(out, "Some may be hidden from the bot") {
		t.Fatalf("out = %s", out)
	}
	if ids := allowedChannels(t, dir); len(ids) != 0 {
		t.Fatalf("allowed = %v", ids)
	}
}

func TestAllowChannelAddsPicked(t *testing.T) {
	dir, f := withChannels(t)

	out, err := allowChannel(t, dir, f, "#dev")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Allowed channel added: #dev in Work ("+workDev+")") {
		t.Fatalf("out = %s", out)
	}
	if _, err := allowChannel(t, dir, f, homeGeneral); err != nil {
		t.Fatal(err)
	}
	if ids := allowedChannels(t, dir); strings.Join(ids, ",") != workDev+","+homeGeneral {
		t.Fatalf("allowed = %v", ids)
	}
}

func TestAllowChannelAmbiguousAddsNone(t *testing.T) {
	dir, f := withChannels(t)

	out, err := allowChannel(t, dir, f, "general")
	if err == nil || !strings.Contains(err.Error(), "no channel added") {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(out, homeGeneral) || !strings.Contains(out, workGeneral) {
		t.Fatalf("out = %s", out)
	}
	if ids := allowedChannels(t, dir); len(ids) != 0 {
		t.Fatalf("allowed = %v", ids)
	}
}

func TestAllowChannelRejects(t *testing.T) {
	cases := []struct{ query, want string }{
		{"#voice", "no text channel"},
		{"random", "no text channel"},
		{homeVoice, "no text channel"},
	}
	for _, tc := range cases {
		dir, f := withChannels(t)
		if _, err := allowChannel(t, dir, f, tc.query); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v", tc.query, err)
		}
		if ids := allowedChannels(t, dir); len(ids) != 0 {
			t.Errorf("%s: allowed = %v", tc.query, ids)
		}
	}
}

func TestAllowChannelIncompleteListingAddsNone(t *testing.T) {
	dir, f := withChannels(t)
	f.failing["900000000000000001"] = true

	out, err := allowChannel(t, dir, f, "dev")
	if err == nil || !strings.Contains(err.Error(), "listing was incomplete") {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(out, "Could not list the channels of Home") {
		t.Fatalf("out = %s", out)
	}
	if _, err := allowChannel(t, dir, f, "#news"); err == nil || !strings.Contains(err.Error(), "listing was incomplete") {
		t.Fatalf("err = %v", err)
	}
	if _, err := allowChannel(t, dir, f, workDev); err != nil {
		t.Fatal(err)
	}
	if ids := allowedChannels(t, dir); len(ids) != 1 || ids[0] != workDev {
		t.Fatalf("allowed = %v", ids)
	}
}

func TestAllowChannelHiddenFromBotAddsNone(t *testing.T) {
	dir, f := withChannels(t)
	f.hidden[workDev] = true

	if _, err := allowChannel(t, dir, f, "#dev"); err == nil || !strings.Contains(err.Error(), "cannot see #dev; give it View Channel there") {
		t.Fatalf("err = %v", err)
	}
	if ids := allowedChannels(t, dir); len(ids) != 0 {
		t.Fatalf("allowed = %v", ids)
	}
}
