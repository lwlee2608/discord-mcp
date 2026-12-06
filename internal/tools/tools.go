package tools

import (
	"context"
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/lwlee2608/discord-mcp/internal/config"
	"github.com/lwlee2608/discord-mcp/internal/discord"
	"github.com/lwlee2608/discord-mcp/internal/secret"
)

type SendMessageInput struct {
	Target string `json:"target,omitempty" jsonschema:"allowed contact (username, display name, or user id) or allowed channel (#name or channel id); omit when only one target is allowed"`
	Text   string `json:"text" jsonschema:"plain text to send, max 2000 characters"`
}

type SendMessageOutput struct {
	MessageID string `json:"message_id"`
	ChannelID string `json:"channel_id"`
	Target    string `json:"target"`
}

func NewServer(configDir, baseURL, version string) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "discord-mcp", Version: version}, nil)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "send_message",
		Description: "Send a plain text Discord message as the bot: a DM to an allowed contact, or a post in an allowed server channel. Only targets allowed with `discord-mcp allow user` or `discord-mcp allow channel` are accepted. The message pings no one.",
		Annotations: &mcp.ToolAnnotations{Title: "Send Discord message"},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in SendMessageInput) (*mcp.CallToolResult, SendMessageOutput, error) {
		token, cfg, err := load(configDir)
		if err != nil {
			return nil, SendMessageOutput{}, err
		}
		target, err := cfg.Resolve(in.Target)
		if err != nil {
			return nil, SendMessageOutput{}, err
		}
		if n := utf8.RuneCountInString(in.Text); n == 0 || n > discord.MaxContent {
			return nil, SendMessageOutput{}, fmt.Errorf("text is %d characters; Discord takes 1 to %d, so nothing was sent", n, discord.MaxContent)
		}
		client := discord.NewClient(token, baseURL, version)
		channelID, err := channelOf(ctx, client, target)
		if err != nil {
			return nil, SendMessageOutput{}, err
		}
		msg, err := client.SendMessage(ctx, channelID, in.Text)
		if err != nil {
			return nil, SendMessageOutput{}, err
		}
		return nil, SendMessageOutput{MessageID: msg.ID, ChannelID: channelID, Target: target.String()}, nil
	})

	return server
}

func channelOf(ctx context.Context, client *discord.Client, t config.Target) (string, error) {
	if t.Channel != nil {
		return t.Channel.ID, nil
	}
	dm, err := client.OpenDM(ctx, t.User.ID)
	return dm.ID, err
}

func load(configDir string) (string, config.Config, error) {
	token, err := secret.Store{Dir: configDir}.Load()
	if err != nil {
		return "", config.Config{}, err
	}
	if token == "" {
		return "", config.Config{}, errors.New("no bot token; run the setup skill or `discord-mcp setup`")
	}
	cfg, err := config.Load(configDir)
	return token, cfg, err
}
