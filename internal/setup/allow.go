package setup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/lwlee2608/discord-mcp/internal/config"
	"github.com/lwlee2608/discord-mcp/internal/discord"
	"github.com/lwlee2608/discord-mcp/internal/secret"
)

const searchLimit = 10

type AllowOptions struct {
	ConfigDir string
	BaseURL   string
	Version   string
	Out       io.Writer
	Query     string
}

type match struct {
	member discord.Member
	guild  string
}

func (m match) user() config.User {
	return config.User{ID: m.member.User.ID, Username: m.member.User.Username, Name: m.member.Name()}
}

func AllowUser(ctx context.Context, opts AllowOptions) error {
	query := strings.TrimPrefix(strings.TrimSpace(opts.Query), "@")
	if query == "" {
		return errors.New("name is required: discord-mcp allow user <name>")
	}
	client, bot, guilds, err := connect(ctx, opts.ConfigDir, opts.BaseURL, opts.Version)
	if err != nil {
		return err
	}

	var found []match
	failed := 0
	for _, g := range guilds {
		var members []discord.Member
		var err error
		if discord.IsID(query) {
			var m discord.Member
			if m, err = client.Member(ctx, g.ID, query); notFound(err) {
				continue
			}
			members = []discord.Member{m}
		} else {
			members, err = client.SearchMembers(ctx, g.ID, query, searchLimit)
		}
		if err != nil {
			fmt.Fprintf(opts.Out, "! Could not search %s: %v\n", g.Name, err)
			failed++
			continue
		}
		for _, m := range members {
			if !containsUser(found, m.User.ID) {
				found = append(found, match{m, g.Name})
			}
		}
	}

	byID := discord.IsID(query)
	switch {
	case failed == len(guilds):
		return fmt.Errorf("could not search any of @%s's servers; no contact added", bot.Username)
	case len(found) == 0:
		if byID {
			return fmt.Errorf("no member of @%s's servers has id %s; the person must be in a server with the bot", bot.Username, query)
		}
		return fmt.Errorf("no member of @%s's servers matches %q; the search matches the start of a username or server nickname, not always the display name, so try the person's username or user ID (Developer Mode, then Copy User ID)", bot.Username, query)
	case len(found) > 1 || failed > 0 && !byID:
		fmt.Fprintf(opts.Out, "%d members match %q:\n", len(found), query)
		for _, m := range found {
			fmt.Fprintf(opts.Out, "  %s in %s\n", m.user(), m.guild)
		}
		if failed > 0 {
			return errors.New("the search was incomplete, so another member may match; no contact added. Run discord-mcp allow user <id> with the person's id")
		}
		return errors.New("no contact added; run discord-mcp allow user <id> with one of the ids above")
	}

	cfg, err := config.Load(opts.ConfigDir)
	if err != nil {
		return err
	}
	user := found[0].user()
	added := cfg.Add(user)
	if err := config.Save(opts.ConfigDir, cfg); err != nil {
		return err
	}
	if added {
		fmt.Fprintf(opts.Out, "✓ Allowed contact added: %s\n", user)
	} else {
		fmt.Fprintf(opts.Out, "✓ Contact already allowed: %s\n", user)
	}
	return nil
}

func notFound(err error) bool {
	apiErr, ok := errors.AsType[*discord.APIError](err)
	return ok && apiErr.Status == http.StatusNotFound
}

func containsUser(found []match, id string) bool {
	for _, m := range found {
		if m.member.User.ID == id {
			return true
		}
	}
	return false
}

func connect(ctx context.Context, dir, baseURL, version string) (*discord.Client, discord.User, []discord.Guild, error) {
	token, err := secret.Store{Dir: dir}.Load()
	if err != nil {
		return nil, discord.User{}, nil, err
	}
	if token == "" {
		return nil, discord.User{}, nil, errors.New("no bot token; run discord-mcp setup")
	}
	client := discord.NewClient(token, baseURL, version)
	bot, err := client.Me(ctx)
	if err != nil {
		return nil, bot, nil, err
	}
	guilds, err := client.Guilds(ctx)
	if err != nil {
		return nil, bot, nil, err
	}
	if len(guilds) == 0 {
		return nil, bot, nil, fmt.Errorf("@%s is in no server; invite it with %s", bot.Username, InviteURL(bot.ID))
	}
	return client, bot, guilds, nil
}
