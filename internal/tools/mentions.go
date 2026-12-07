package tools

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/lwlee2608/discord-mcp/internal/config"
	"github.com/lwlee2608/discord-mcp/internal/discord"
)

const memberSearchLimit = 100

func mention(ctx context.Context, client *discord.Client, t config.Target, channelID, text string, names []string) (string, []string, []string, error) {
	if len(names) == 0 {
		return text, nil, nil, nil
	}
	if t.Channel == nil {
		return "", nil, nil, errors.New("mentions work only in server channels")
	}
	ch, err := client.Channel(ctx, channelID)
	if err != nil {
		return "", nil, nil, err
	}
	var ids, pinged, lead []string
	for _, name := range names {
		name = strings.TrimPrefix(strings.TrimSpace(name), "@")
		if name == "" || strings.EqualFold(name, "everyone") || strings.EqualFold(name, "here") {
			return "", nil, nil, fmt.Errorf("mention %q is not a member; @everyone, @here, and roles never ping", name)
		}
		m, err := member(ctx, client, ch.GuildID, name)
		if err != nil {
			return "", nil, nil, err
		}
		if slices.Contains(ids, m.User.ID) {
			continue
		}
		tag := "<@" + m.User.ID + ">"
		replaced := false
		for _, alias := range aliases(name, m) {
			re := regexp.MustCompile(`(?i)@` + regexp.QuoteMeta(alias) + `([^\w.]|$)`)
			if re.MatchString(text) {
				text = re.ReplaceAllString(text, tag+"${1}")
				replaced = true
			}
		}
		if !replaced {
			lead = append(lead, tag)
		}
		ids = append(ids, m.User.ID)
		pinged = append(pinged, "@"+m.User.Username)
	}
	if len(lead) > 0 {
		text = strings.Join(lead, " ") + " " + text
	}
	return text, ids, pinged, nil
}

func aliases(name string, m discord.Member) []string {
	all := []string{}
	for _, s := range []string{name, m.User.Username, m.Nick, m.User.GlobalName} {
		if s != "" && !slices.ContainsFunc(all, func(a string) bool { return strings.EqualFold(a, s) }) {
			all = append(all, s)
		}
	}
	slices.SortFunc(all, func(a, b string) int { return cmp.Compare(len(b), len(a)) })
	return all
}

func member(ctx context.Context, client *discord.Client, guildID, name string) (discord.Member, error) {
	if discord.IsID(name) {
		m, err := client.Member(ctx, guildID, name)
		if err != nil {
			return m, fmt.Errorf("no member with id %s in this channel's server: %w", name, err)
		}
		return m, nil
	}
	found, err := client.SearchMembers(ctx, guildID, name, memberSearchLimit)
	if err != nil {
		return discord.Member{}, err
	}
	var exact []discord.Member
	for _, m := range found {
		if strings.EqualFold(m.User.Username, name) || strings.EqualFold(m.Nick, name) || strings.EqualFold(m.User.GlobalName, name) {
			exact = append(exact, m)
		}
	}
	switch len(exact) {
	case 1:
		return exact[0], nil
	case 0:
		return discord.Member{}, fmt.Errorf("no member named %q in this channel's server; use their exact username or user id", name)
	}
	who := make([]string, len(exact))
	for i, m := range exact {
		who[i] = fmt.Sprintf("@%s (%s)", m.User.Username, m.User.ID)
	}
	return discord.Member{}, fmt.Errorf("%q matches more than one member; use a user id: %s", name, strings.Join(who, ", "))
}
