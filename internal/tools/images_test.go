package tools

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/lwlee2608/discord-mcp/internal/config"
	"github.com/lwlee2608/discord-mcp/internal/discord"
)

var pngData = append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 92)...)

func writeFile(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSendMessageImages(t *testing.T) {
	dir, f := setupConfig(t, config.Config{Channels: []config.Channel{general}})
	shot := writeFile(t, "shot.png", pngData)
	renamed := writeFile(t, "capture.dat", pngData)

	res := connect(t, dir, f.srv.URL)("send_message", map[string]any{"images": []string{shot, renamed}})
	if res.IsError {
		t.Fatalf("error: %s", text(res))
	}
	want := `POST /channels/` + general.ID + `/messages {"content":"","allowed_mentions":{"parse":[]}} shot.png(100) capture.png(100)`
	if strings.Join(f.requests, "\n") != want {
		t.Fatalf("requests = %q", f.requests)
	}
}

func TestSendMessageImageWithMentionOnly(t *testing.T) {
	dir, f := setupConfig(t, config.Config{Channels: []config.Channel{general}})
	f.members = []discord.Member{{User: discord.User{ID: aliID, Username: "ali"}}}
	shot := writeFile(t, "shot.png", pngData)

	res := connect(t, dir, f.srv.URL)("send_message", map[string]any{"images": []string{shot}, "mentions": []string{"ali"}})
	if res.IsError {
		t.Fatalf("error: %s", text(res))
	}
	want := `{"content":"\u003c@` + aliID + `\u003e","allowed_mentions":{"parse":[],"users":["` + aliID + `"]}} shot.png(100)`
	if last := f.requests[len(f.requests)-1]; !strings.HasSuffix(last, want) {
		t.Fatalf("request = %q", last)
	}
}

func TestSendMessageImageRejects(t *testing.T) {
	notImage := writeFile(t, "id_rsa.png", []byte("-----BEGIN OPENSSH PRIVATE KEY-----\n"))
	empty := writeFile(t, "empty.png", nil)
	large := writeFile(t, "large.png", pngData)
	if err := os.Truncate(large, maxImageBytes+1); err != nil {
		t.Fatal(err)
	}
	half := writeFile(t, "half.png", pngData)
	if err := os.Truncate(half, maxImageBytes/2+1); err != nil {
		t.Fatal(err)
	}
	fifo := filepath.Join(t.TempDir(), "pipe.png")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	shot := writeFile(t, "shot.png", pngData)
	eleven := make([]string, 11)
	for i := range eleven {
		eleven[i] = shot
	}
	cases := []struct {
		name   string
		images []string
		want   string
	}{
		{"not an image", []string{notImage}, "is not a PNG, JPEG, GIF, or WebP image"},
		{"empty file", []string{empty}, "is not a PNG"},
		{"relative path", []string{"shot.png"}, "is not an absolute path"},
		{"missing", []string{filepath.Join(t.TempDir(), "gone.png")}, "no such file"},
		{"directory", []string{t.TempDir()}, "is not a file"},
		{"named pipe", []string{fifo}, "is not a file"},
		{"too many", eleven, "11 images"},
		{"too large", []string{large}, "over 10 MB in total"},
		{"too large in total", []string{half, half}, "over 10 MB in total"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir, f := setup(t, ali)
			res := connect(t, dir, f.srv.URL)("send_message", map[string]any{"text": "hi", "images": tc.images})
			if !res.IsError || !strings.Contains(text(res), tc.want) || !strings.Contains(text(res), "nothing was sent") {
				t.Fatalf("result = %v %s", res.IsError, text(res))
			}
			if len(f.requests) != 0 {
				t.Fatalf("requests = %q", f.requests)
			}
		})
	}
}
