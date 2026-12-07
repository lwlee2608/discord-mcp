package discord

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultBaseURL = "https://discord.com/api/v10"
	MaxContent     = 2000
	requestTimeout = 15 * time.Second
	uploadTimeout  = 2 * time.Minute
)

type Client struct {
	token     string
	baseURL   string
	userAgent string
	http      *http.Client
}

func NewClient(token, baseURL, version string) *Client {
	return &Client{
		token:     token,
		baseURL:   strings.TrimRight(baseURL, "/"),
		userAgent: fmt.Sprintf("DiscordBot (https://github.com/lwlee2608/discord-mcp, %s)", version),
		http: &http.Client{
			// A redirect to the same host would send the Authorization header again.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

type User struct {
	ID         string `json:"id"`
	Username   string `json:"username"`
	GlobalName string `json:"global_name"`
}

type Guild struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

const (
	FlagGatewayMessageContent        = 1 << 18
	FlagGatewayMessageContentLimited = 1 << 19
)

type Application struct {
	ID    string `json:"id"`
	Flags int    `json:"flags"`
}

func (a Application) MessageContent() bool {
	return a.Flags&(FlagGatewayMessageContent|FlagGatewayMessageContentLimited) != 0
}

type Member struct {
	User User   `json:"user"`
	Nick string `json:"nick"`
}

const (
	ChannelText         = 0
	ChannelAnnouncement = 5
)

type Channel struct {
	ID       string `json:"id"`
	Type     int    `json:"type"`
	Name     string `json:"name"`
	GuildID  string `json:"guild_id"`
	Position int    `json:"position"`
}

func (c Channel) Text() bool {
	return c.Type == ChannelText || c.Type == ChannelAnnouncement
}

const (
	MessageDefault = 0
	MessageReply   = 19
)

type Message struct {
	ID           string            `json:"id"`
	Type         int               `json:"type"`
	ChannelID    string            `json:"channel_id"`
	Content      string            `json:"content"`
	Timestamp    string            `json:"timestamp"`
	Author       User              `json:"author"`
	Attachments  []Attachment      `json:"attachments"`
	Embeds       []json.RawMessage `json:"embeds"`
	StickerItems []Sticker         `json:"sticker_items"`
}

func (m Message) System() bool {
	return m.Type != MessageDefault && m.Type != MessageReply
}

type Attachment struct {
	Filename string `json:"filename"`
}

type Sticker struct {
	Name string `json:"name"`
}

type APIError struct {
	Status     int
	Code       int     `json:"code"`
	Message    string  `json:"message"`
	RetryAfter float64 `json:"retry_after"`
}

func (e *APIError) CannotDM() bool {
	return e.Code == 50007 || e.Code == 50278
}

func (e *APIError) Error() string {
	switch {
	case e.CannotDM():
		return "cannot DM this user: the bot must share a server with them, and their privacy settings must allow DMs from members of that server"
	case e.Status == http.StatusRequestEntityTooLarge || e.Code == 40005:
		return "the images are too large for Discord; send smaller or fewer images"
	case e.Code == 50005:
		return "the bot can edit only its own messages"
	case e.Status == http.StatusTooManyRequests && e.RetryAfter == 0:
		return "Discord rate limit; retry later"
	case e.Status == http.StatusTooManyRequests:
		return fmt.Sprintf("Discord rate limit; retry in %.1f seconds", e.RetryAfter)
	case e.Message != "":
		return fmt.Sprintf("discord: %s (code %d, HTTP %d)", e.Message, e.Code, e.Status)
	}
	return fmt.Sprintf("discord: HTTP %d", e.Status)
}

func (c *Client) Me(ctx context.Context) (User, error) {
	var u User
	return u, c.do(ctx, http.MethodGet, "/users/@me", nil, &u)
}

func (c *Client) Application(ctx context.Context) (Application, error) {
	var a Application
	return a, c.do(ctx, http.MethodGet, "/applications/@me", nil, &a)
}

func (c *Client) Channel(ctx context.Context, channelID string) (Channel, error) {
	var ch Channel
	return ch, c.do(ctx, http.MethodGet, "/channels/"+url.PathEscape(channelID), nil, &ch)
}

func (c *Client) Guilds(ctx context.Context) ([]Guild, error) {
	var g []Guild
	return g, c.do(ctx, http.MethodGet, "/users/@me/guilds", nil, &g)
}

func (c *Client) SearchMembers(ctx context.Context, guildID, query string, limit int) ([]Member, error) {
	q := url.Values{"query": {query}, "limit": {strconv.Itoa(limit)}}
	var m []Member
	return m, c.do(ctx, http.MethodGet, "/guilds/"+url.PathEscape(guildID)+"/members/search?"+q.Encode(), nil, &m)
}

func (c *Client) Member(ctx context.Context, guildID, userID string) (Member, error) {
	var m Member
	return m, c.do(ctx, http.MethodGet, "/guilds/"+url.PathEscape(guildID)+"/members/"+url.PathEscape(userID), nil, &m)
}

func (c *Client) GuildChannels(ctx context.Context, guildID string) ([]Channel, error) {
	var ch []Channel
	return ch, c.do(ctx, http.MethodGet, "/guilds/"+url.PathEscape(guildID)+"/channels", nil, &ch)
}

func (c *Client) OpenDM(ctx context.Context, userID string) (Channel, error) {
	var ch Channel
	return ch, c.do(ctx, http.MethodPost, "/users/@me/channels", map[string]string{"recipient_id": userID}, &ch)
}

type outgoing struct {
	Content         string          `json:"content"`
	AllowedMentions allowedMentions `json:"allowed_mentions"`
}

type allowedMentions struct {
	Parse []string `json:"parse"`
	Users []string `json:"users,omitempty"`
}

func newOutgoing(content string, ping []string) outgoing {
	return outgoing{Content: content, AllowedMentions: allowedMentions{Parse: []string{}, Users: ping}}
}

type File struct {
	Name string
	Data []byte
}

type upload struct {
	payload outgoing
	files   []File
}

func (c *Client) SendMessage(ctx context.Context, channelID, content string, ping []string, files []File) (Message, error) {
	var body any = newOutgoing(content, ping)
	if len(files) > 0 {
		body = upload{payload: newOutgoing(content, ping), files: files}
	}
	var m Message
	return m, c.do(ctx, http.MethodPost, "/channels/"+url.PathEscape(channelID)+"/messages", body, &m)
}

func (c *Client) EditMessage(ctx context.Context, channelID, messageID, content string, ping []string) (Message, error) {
	var m Message
	return m, c.do(ctx, http.MethodPatch, "/channels/"+url.PathEscape(channelID)+"/messages/"+url.PathEscape(messageID), newOutgoing(content, ping), &m)
}

func (c *Client) React(ctx context.Context, channelID, messageID, emoji string, remove bool) error {
	method := http.MethodPut
	if remove {
		method = http.MethodDelete
	}
	return c.do(ctx, method, "/channels/"+url.PathEscape(channelID)+"/messages/"+url.PathEscape(messageID)+"/reactions/"+url.PathEscape(emoji)+"/@me", nil, nil)
}

const pageSize = 100

func (c *Client) Messages(ctx context.Context, channelID string, count int) ([]Message, error) {
	var all []Message
	before := ""
	for len(all) < count {
		limit := min(count-len(all), pageSize)
		q := url.Values{"limit": {strconv.Itoa(limit)}}
		if before != "" {
			q.Set("before", before)
		}
		var page []Message
		if err := c.do(ctx, http.MethodGet, "/channels/"+url.PathEscape(channelID)+"/messages?"+q.Encode(), nil, &page); err != nil {
			return nil, err
		}
		all = append(all, page...)
		if len(page) < limit {
			break
		}
		before = page[len(page)-1].ID
	}
	return all, nil
}

func encode(body any) (io.Reader, string, error) {
	u, ok := body.(upload)
	if !ok {
		data, err := json.Marshal(body)
		return bytes.NewReader(data), "application/json", err
	}
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	payload, err := json.Marshal(u.payload)
	if err != nil {
		return nil, "", err
	}
	if err := w.WriteField("payload_json", string(payload)); err != nil {
		return nil, "", err
	}
	for i, f := range u.files {
		part, err := w.CreateFormFile(fmt.Sprintf("files[%d]", i), f.Name)
		if err != nil {
			return nil, "", err
		}
		if _, err := part.Write(f.Data); err != nil {
			return nil, "", err
		}
	}
	return &buf, w.FormDataContentType(), w.Close()
}

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	timeout := requestTimeout
	if _, ok := body.(upload); ok {
		timeout = uploadTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var r io.Reader
	contentType := ""
	if body != nil {
		var err error
		if r, contentType, err = encode(body); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, r)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bot "+c.token)
	req.Header.Set("User-Agent", c.userAgent)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		apiErr := &APIError{}
		_ = json.NewDecoder(resp.Body).Decode(apiErr)
		apiErr.Status = resp.StatusCode
		if apiErr.RetryAfter == 0 {
			apiErr.RetryAfter, _ = strconv.ParseFloat(resp.Header.Get("Retry-After"), 64)
		}
		return apiErr
	}
	if out == nil {
		return nil
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("discord %s %s: unexpected response (HTTP %d)", method, strings.SplitN(path, "?", 2)[0], resp.StatusCode)
	}
	return nil
}

var idPattern = regexp.MustCompile(`^[0-9]{17,20}$`)

func IsID(s string) bool {
	return idPattern.MatchString(s)
}

func (m Member) Name() string {
	return cmp.Or(m.Nick, m.User.GlobalName, m.User.Username)
}
