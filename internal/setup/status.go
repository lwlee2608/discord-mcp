package setup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/lwlee2608/discord-mcp/internal/config"
	"github.com/lwlee2608/discord-mcp/internal/discord"
	"github.com/lwlee2608/discord-mcp/internal/secret"
)

type StatusOptions struct {
	ConfigDir string
	BaseURL   string
	Version   string
	Out       io.Writer
}

func Status(ctx context.Context, opts StatusOptions) error {
	client, bot, guilds, err := connect(ctx, opts.ConfigDir, opts.BaseURL, opts.Version)
	if err != nil {
		return err
	}
	fmt.Fprintf(opts.Out, "✓ Bot: @%s in %d servers (token in %s)\n", bot.Username, len(guilds), secret.Store{Dir: opts.ConfigDir}.Source())

	app, err := client.Application(ctx)
	switch {
	case err != nil:
		fmt.Fprintf(opts.Out, "! Could not check the Message Content intent: %v\n", err)
	case app.MessageContent():
		fmt.Fprintln(opts.Out, "✓ Message Content intent: on")
	default:
		fmt.Fprintln(opts.Out, "! Message Content intent: off, so channel messages read with no text; turn it on in the Developer Portal (Bot > Privileged Gateway Intents > Message Content Intent)")
	}

	cfg, err := config.Load(opts.ConfigDir)
	if err != nil {
		return err
	}
	if len(cfg.Users) == 0 && len(cfg.Channels) == 0 {
		return errors.New("no allowed contacts or channels; run discord-mcp allow user <name> or discord-mcp allow channel")
	}
	ready := 0
	for _, u := range cfg.Users {
		guild, err := sharedGuild(ctx, client, guilds, u.ID)
		switch {
		case err != nil:
			fmt.Fprintf(opts.Out, "! Could not check: %s: %v\n", u, err)
		case guild == "":
			fmt.Fprintf(opts.Out, "✗ Cannot DM: %s: shares no server with @%s\n", u, bot.Username)
		default:
			ready++
			fmt.Fprintf(opts.Out, "✓ Reachable: %s, in %s\n", u, guild)
		}
	}
	for _, c := range cfg.Channels {
		_, err := client.Channel(ctx, c.ID)
		switch {
		case hidden(err):
			fmt.Fprintf(opts.Out, "✗ Cannot see: %s: the bot was removed from the server or lost access to the channel\n", c)
		case err != nil:
			fmt.Fprintf(opts.Out, "! Could not check: %s: %v\n", c, err)
		default:
			ready++
			fmt.Fprintf(opts.Out, "✓ Visible: %s\n", c)
		}
	}
	if ready == 0 {
		return errors.New("the bot can reach no allowed contact or channel")
	}
	fmt.Fprintln(opts.Out, "Ready.")
	return nil
}

func sharedGuild(ctx context.Context, client *discord.Client, guilds []discord.Guild, userID string) (string, error) {
	for _, g := range guilds {
		_, err := client.Member(ctx, g.ID, userID)
		if notFound(err) {
			continue
		}
		if err != nil {
			return "", err
		}
		return g.Name, nil
	}
	return "", nil
}

func hidden(err error) bool {
	apiErr, ok := errors.AsType[*discord.APIError](err)
	return ok && (apiErr.Status == http.StatusNotFound || apiErr.Status == http.StatusForbidden)
}
