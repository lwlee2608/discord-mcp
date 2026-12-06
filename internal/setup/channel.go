package setup

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/lwlee2608/discord-mcp/internal/config"
	"github.com/lwlee2608/discord-mcp/internal/discord"
)

func AllowChannel(ctx context.Context, opts AllowOptions) error {
	query := strings.TrimSpace(opts.Query)
	client, bot, guilds, err := connect(ctx, opts.ConfigDir, opts.BaseURL, opts.Version)
	if err != nil {
		return err
	}

	var all []config.Channel
	failed := 0
	for _, g := range guilds {
		channels, err := client.GuildChannels(ctx, g.ID)
		if err != nil {
			fmt.Fprintf(opts.Out, "! Could not list the channels of %s: %v\n", g.Name, err)
			failed++
			continue
		}
		slices.SortFunc(channels, func(a, b discord.Channel) int { return cmp.Compare(a.Position, b.Position) })
		for _, c := range channels {
			if c.Text() {
				all = append(all, config.Channel{ID: c.ID, Name: c.Name, Guild: g.Name})
			}
		}
	}
	if failed == len(guilds) {
		return fmt.Errorf("could not list the channels of any of @%s's servers; no channel added", bot.Username)
	}

	if query == "" {
		if len(all) == 0 {
			return fmt.Errorf("@%s's servers have no text channels", bot.Username)
		}
		fmt.Fprintf(opts.Out, "Text channels in @%s's servers:\n", bot.Username)
		printChannels(opts.Out, all)
		fmt.Fprintln(opts.Out, "Some may be hidden from the bot; allow channel checks that it can see the one picked.")
		fmt.Fprintln(opts.Out, "→ Allow one: discord-mcp allow channel <id or #name>")
		return nil
	}

	name := strings.TrimPrefix(query, "#")
	var found []config.Channel
	for _, c := range all {
		if c.ID == query || strings.EqualFold(c.Name, name) {
			found = append(found, c)
		}
	}
	switch {
	case len(found) == 0 && failed > 0:
		return fmt.Errorf("no listed channel matches %q, but the listing was incomplete, so a channel in an unlisted server may match; no channel added. Run discord-mcp allow channel again once every server can be listed", query)
	case len(found) == 0:
		return fmt.Errorf("no text channel in @%s's servers matches %q; run discord-mcp allow channel to list them", bot.Username, query)
	case len(found) > 1 || failed > 0 && !discord.IsID(query):
		fmt.Fprintf(opts.Out, "%d channels match %q:\n", len(found), query)
		printChannels(opts.Out, found)
		if failed > 0 {
			return errors.New("the listing was incomplete, so another channel may match; no channel added. Run discord-mcp allow channel <id> with the channel's id")
		}
		return errors.New("no channel added; run discord-mcp allow channel <id> with one of the ids above")
	}

	if _, err := client.Channel(ctx, found[0].ID); hidden(err) {
		return fmt.Errorf("@%s cannot see #%s; give it View Channel there, then run allow channel again", bot.Username, found[0].Name)
	} else if err != nil {
		return err
	}

	cfg, err := config.Load(opts.ConfigDir)
	if err != nil {
		return err
	}
	added := cfg.AddChannel(found[0])
	if err := config.Save(opts.ConfigDir, cfg); err != nil {
		return err
	}
	if added {
		fmt.Fprintf(opts.Out, "✓ Allowed channel added: %s\n", found[0])
	} else {
		fmt.Fprintf(opts.Out, "✓ Channel already allowed: %s\n", found[0])
	}
	return nil
}

func printChannels(out io.Writer, channels []config.Channel) {
	for _, c := range channels {
		fmt.Fprintf(out, "  %s\n", c)
	}
}
