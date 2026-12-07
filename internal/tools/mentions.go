package tools

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/lwlee2608/discord-mcp/internal/config"
	"github.com/lwlee2608/discord-mcp/internal/discord"
)

const memberSearchLimit = 100

type alias struct{ name, id string }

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
	var ids, pinged []string
	var resolved []discord.Member
	var aliases []alias
	add := func(name, id string) {
		if name != "" && !slices.ContainsFunc(aliases, func(a alias) bool { return strings.EqualFold(a.name, name) }) {
			aliases = append(aliases, alias{name, id})
		}
	}
	for _, name := range names {
		name = strings.TrimPrefix(strings.TrimSpace(name), "@")
		if name == "" || strings.EqualFold(name, "everyone") || strings.EqualFold(name, "here") {
			return "", nil, nil, fmt.Errorf("mention %q is not a member; @everyone, @here, and roles never ping", name)
		}
		m, err := member(ctx, client, ch.GuildID, name)
		if err != nil {
			return "", nil, nil, err
		}
		add(name, m.User.ID)
		if !slices.Contains(ids, m.User.ID) {
			ids = append(ids, m.User.ID)
			pinged = append(pinged, "@"+m.User.Username)
			resolved = append(resolved, m)
		}
	}
	for _, m := range resolved {
		for _, s := range []string{m.User.Username, m.Nick, m.User.GlobalName} {
			add(s, m.User.ID)
		}
	}
	text, placed := tag(text, aliases)
	var lead []string
	for _, id := range ids {
		if !placed[id] && !strings.Contains(text, "<@"+id+">") && !strings.Contains(text, "<@!"+id+">") {
			lead = append(lead, "<@"+id+">")
		}
	}
	if len(lead) > 0 && text == "" {
		text = strings.Join(lead, " ")
	} else if len(lead) > 0 {
		text = strings.Join(lead, " ") + " " + text
	}
	return text, ids, pinged, nil
}

func tag(text string, aliases []alias) (string, map[string]bool) {
	slices.SortStableFunc(aliases, func(a, b alias) int { return cmp.Compare(len(b.name), len(a.name)) })
	quoted := make([]string, len(aliases))
	for i, a := range aliases {
		quoted[i] = regexp.QuoteMeta(a.name)
	}
	re := regexp.MustCompile(`(?i)@(` + strings.Join(quoted, "|") + `)(?:[^\p{L}\p{N}_.]|\.(?:\s|$)|$)`)
	placed := map[string]bool{}
	var out strings.Builder
	last := 0
	for _, loc := range re.FindAllStringSubmatchIndex(text, -1) {
		if r, _ := utf8.DecodeLastRuneInString(text[:loc[0]]); r == '<' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) {
			continue
		}
		i := slices.IndexFunc(aliases, func(a alias) bool { return strings.EqualFold(a.name, text[loc[2]:loc[3]]) })
		out.WriteString(text[last:loc[0]])
		fmt.Fprintf(&out, "<@%s>", aliases[i].id)
		last = loc[3]
		placed[aliases[i].id] = true
	}
	out.WriteString(text[last:])
	return out.String(), placed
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
	if len(found) >= memberSearchLimit {
		return discord.Member{}, fmt.Errorf("%d or more members match %q, so another may share that name; use a user id", memberSearchLimit, name)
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
