package setup

import (
	"context"
	"errors"
	"fmt"
	"io"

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

	cfg, err := config.Load(opts.ConfigDir)
	if err != nil {
		return err
	}
	if len(cfg.Users) == 0 {
		return errors.New("no allowed contacts; run discord-mcp allow user <name>")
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
	if ready == 0 {
		return errors.New("no allowed contact shares a server with the bot")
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
