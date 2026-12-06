package setup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/lwlee2608/discord-mcp/internal/discord"
	"github.com/lwlee2608/discord-mcp/internal/secret"
)

const permissions = "68672"

type Options struct {
	ConfigDir string
	BaseURL   string
	Version   string
	Out       io.Writer
	Clipboard func() string
	Prompt    func() (string, error)
	Open      func(url string)
}

func InviteURL(appID string) string {
	return "https://discord.com/oauth2/authorize?client_id=" + appID + "&scope=bot&permissions=" + permissions
}

func Run(ctx context.Context, opts Options) error {
	secrets := secret.Store{Dir: opts.ConfigDir}
	current, err := secrets.Load()
	if err != nil {
		return err
	}
	stored, err := secrets.LoadStored()
	if err != nil {
		return err
	}

	token, err := readToken(opts, current)
	if err != nil {
		return err
	}

	bot, err := discord.NewClient(token, opts.BaseURL, opts.Version).Me(ctx)
	if apiErr, ok := errors.AsType[*discord.APIError](err); ok && apiErr.Status == http.StatusUnauthorized {
		return errors.New("Discord rejected the token; reset it in the Developer Portal (Bot > Reset Token), copy it, and run setup again")
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(opts.Out, "✓ Token valid: @%s\n", bot.Username)

	if token != stored {
		if stored != "" {
			if old, err := discord.NewClient(stored, opts.BaseURL, opts.Version).Me(ctx); err == nil && old.ID != bot.ID {
				fmt.Fprintf(opts.Out, "! Bot changed from @%s to @%s\n", old.Username, bot.Username)
			}
		}
		location, err := secrets.Save(token)
		if err != nil {
			return err
		}
		fmt.Fprintf(opts.Out, "✓ Token saved to %s\n", location)
	}

	link := InviteURL(bot.ID)
	fmt.Fprintf(opts.Out, "→ Invite @%s to a server you share with the people it will DM: %s\n", bot.Username, link)
	if opts.Open != nil {
		opts.Open(link)
	}
	fmt.Fprintln(opts.Out, "→ Then allow a contact: discord-mcp allow user <name>")
	return nil
}

func readToken(opts Options, stored string) (string, error) {
	token := ""
	if opts.Clipboard != nil {
		if text := strings.TrimSpace(opts.Clipboard()); secret.Valid(text) {
			token = text
			if token != stored {
				fmt.Fprintln(opts.Out, "✓ Token read from clipboard")
			}
		}
	}
	if token == "" {
		token = stored
	}
	if token == "" && opts.Prompt != nil {
		text, err := opts.Prompt()
		if err != nil {
			return "", err
		}
		token = strings.TrimSpace(text)
	}
	if token == "" {
		return "", errors.New("no bot token; copy it from the Discord Developer Portal (Bot > Reset Token), then run setup again")
	}
	if !secret.Valid(token) {
		return "", errors.New("that is not a Discord bot token; copy it again from the Developer Portal (Bot > Reset Token)")
	}
	return token, nil
}
