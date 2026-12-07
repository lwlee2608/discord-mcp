package discord

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const token = "MTIzNDU2Nzg5MDEyMzQ1Njc4" + ".GfakeX." + "fake-test-token-not-real-0000000"

func TestSendMessageHeadersAndBody(t *testing.T) {
	var auth, agent, path string
	var body struct {
		Content         string `json:"content"`
		AllowedMentions struct {
			Parse *[]string `json:"parse"`
		} `json:"allowed_mentions"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth, agent, path = r.Header.Get("Authorization"), r.Header.Get("User-Agent"), r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, _ = io.WriteString(w, `{"id":"9","channel_id":"55"}`)
	}))
	defer srv.Close()

	msg, err := NewClient(token, srv.URL, "v1.2.3").SendMessage(context.Background(), "55", "hello", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if auth != "Bot "+token {
		t.Error("Authorization header is not the bot token")
	}
	if agent != "DiscordBot (https://github.com/lwlee2608/discord-mcp, v1.2.3)" {
		t.Errorf("User-Agent = %q", agent)
	}
	if p := body.AllowedMentions.Parse; p == nil || len(*p) != 0 {
		t.Error("allowed_mentions does not stop all pings")
	}
	if path != "/channels/55/messages" || body.Content != "hello" || msg.ID != "9" {
		t.Errorf("path = %q body = %v msg = %+v", path, body, msg)
	}
}

func TestSendMessageUploadsFiles(t *testing.T) {
	var contentType, payload string
	parts := map[string]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		contentType = r.Header.Get("Content-Type")
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Error(err)
		}
		payload = r.FormValue("payload_json")
		for field, files := range r.MultipartForm.File {
			f, _ := files[0].Open()
			data, _ := io.ReadAll(f)
			parts[field] = files[0].Filename + ":" + string(data)
		}
		_, _ = io.WriteString(w, `{"id":"9","channel_id":"55"}`)
	}))
	defer srv.Close()

	files := []File{{Name: "a.png", Data: []byte("one")}, {Name: "b.gif", Data: []byte("two")}}
	if _, err := NewClient(token, srv.URL, "test").SendMessage(context.Background(), "55", "", []string{"7"}, files); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(contentType, "multipart/form-data") {
		t.Errorf("Content-Type = %q", contentType)
	}
	if payload != `{"content":"","allowed_mentions":{"parse":[],"users":["7"]}}` {
		t.Errorf("payload_json = %s", payload)
	}
	if len(parts) != 2 || parts["files[0]"] != "a.png:one" || parts["files[1]"] != "b.gif:two" {
		t.Errorf("files = %v", parts)
	}
}

func TestSendErrors(t *testing.T) {
	cases := []struct {
		status int
		retry  string
		body   string
		want   string
	}{
		{403, "", `{"code":50007,"message":"Cannot send messages to this user"}`, "cannot DM this user"},
		{400, "", `{"code":50278,"message":"no mutual guilds"}`, "cannot DM this user"},
		{429, "", `{"message":"You are being rate limited.","retry_after":1.5,"global":false}`, "retry in 1.5 seconds"},
		{429, "3", `<html>Too Many Requests</html>`, "retry in 3.0 seconds"},
		{429, "", `<html>Too Many Requests</html>`, "retry later"},
		{502, "", `<html>bad gateway</html>`, "HTTP 502"},
		{413, "", `<html>Request Entity Too Large</html>`, "images are too large"},
		{400, "", `{"code":40005,"message":"Request entity too large"}`, "images are too large"},
		{404, "", `{"code":10013,"message":"Unknown User"}`, "Unknown User"},
	}
	for _, tc := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if tc.retry != "" {
				w.Header().Set("Retry-After", tc.retry)
			}
			w.WriteHeader(tc.status)
			_, _ = io.WriteString(w, tc.body)
		}))
		_, err := NewClient(token, srv.URL, "test").OpenDM(context.Background(), "1")
		srv.Close()
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%d: err = %v, want %q", tc.status, err, tc.want)
		}
	}
}

func TestSendDoesNotLeakToken(t *testing.T) {
	closed := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	closed.Close()
	var redirected bool
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { redirected = true }))
	defer target.Close()
	redirect := httptest.NewServer(http.RedirectHandler(target.URL, http.StatusTemporaryRedirect))
	defer redirect.Close()

	for _, tc := range []struct{ token, url string }{
		{token, closed.URL},
		{token + "\n", closed.URL},
		{token, redirect.URL},
	} {
		_, err := NewClient(tc.token, tc.url, "test").SendMessage(context.Background(), "1", "hi", nil, nil)
		if err == nil {
			t.Fatal("expected error")
		}
		if strings.Contains(err.Error(), "fake-test-token") {
			t.Fatal("token leaked in error")
		}
	}
	if redirected {
		t.Fatal("followed a redirect with the token")
	}
}
