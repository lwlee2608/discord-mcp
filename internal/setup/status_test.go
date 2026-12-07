package setup

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/lwlee2608/discord-mcp/internal/config"
	"github.com/lwlee2608/discord-mcp/internal/discord"
)

func status(t *testing.T, dir string, f *fakeAPI, cfg config.Config) (string, error) {
	t.Helper()
	if err := config.Save(dir, cfg); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err := Status(context.Background(), StatusOptions{ConfigDir: dir, BaseURL: f.srv.URL, Version: "test", Out: &out})
	noLeak(t, out.String())
	if err != nil {
		noLeak(t, err.Error())
	}
	return out.String(), err
}

var (
	cfgGeneral = config.Channel{ID: homeGeneral, Name: "general", Guild: "Home"}
	cfgDev     = config.Channel{ID: workDev, Name: "dev", Guild: "Work"}
	cfgGone    = config.Channel{ID: "800000000000000099", Name: "old", Guild: "Home"}
)

func TestStatusIntent(t *testing.T) {
	cases := []struct {
		flags int
		want  string
	}{
		{0, "! Message Content intent: off"},
		{1 << 17, "! Message Content intent: off"},
		{discord.FlagGatewayMessageContent, "✓ Message Content intent: on"},
		{discord.FlagGatewayMessageContentLimited, "✓ Message Content intent: on"},
	}
	for _, tc := range cases {
		dir, f := withChannels(t)
		f.appFlags = tc.flags
		out, err := status(t, dir, f, config.Config{Channels: []config.Channel{cfgGeneral}})
		if err != nil || !strings.Contains(out, tc.want) {
			t.Errorf("flags %d: err = %v, out = %s", tc.flags, err, out)
		}
	}
}

func TestStatusChannels(t *testing.T) {
	dir, f := withChannels(t)
	f.hidden[workDev] = true

	out, err := status(t, dir, f, config.Config{Channels: []config.Channel{cfgGeneral, cfgDev, cfgGone}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"✓ Visible: #general in Home (" + homeGeneral + ")",
		"✗ Cannot see: #dev in Work (" + workDev + ")",
		"✗ Cannot see: #old in Home",
		"Ready.",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}

func TestStatusNothingReachable(t *testing.T) {
	dir, f := withChannels(t)
	f.hidden[workDev] = true

	if _, err := status(t, dir, f, config.Config{Channels: []config.Channel{cfgDev}}); err == nil || !strings.Contains(err.Error(), "no allowed contact or channel") {
		t.Fatalf("err = %v", err)
	}
	if _, err := status(t, dir, f, config.Config{}); err == nil || !strings.Contains(err.Error(), "no allowed contacts or channels") {
		t.Fatalf("err = %v", err)
	}
}
