# discord-mcp

Local stdio MCP server that lets Claude Code, or any MCP client, send, read, edit, and react to Discord messages through your own bot, in DMs with allowed people and in allowed server channels.

## Tools

`send_message(target?, text, mentions?, images?)` sends plain text and images as the bot: a DM to an allowed contact, or a post in an allowed channel. `target` is a contact's username, display name, or user id, or a channel's `#name` or channel id. Omit it when only one target is allowed. Text over Discord's 2000-character limit is rejected, not split. The message pings no one except the server members in `mentions`, given by exact username, server nickname, or user id. Each `@name` in the text becomes a ping; a name not in the text is pinged at the start. A name that matches no member or more than one sends nothing. Mentions work in channels only. `images` lists absolute paths of local PNG, JPEG, GIF, or WebP files, such as screenshots: up to 10, and 10 MB in total. The server checks the file content, not the name, and refuses other files. With images, `text` may be empty.

`read_messages(target?, count?)` returns recent messages from DMs with allowed contacts and from allowed channels, oldest first, with target, message id, sender, time, and text. Omit `target` to read every allowed DM and channel. `count` is the number of latest messages, default 50, at most 500. The bot's own messages are included. Each call fetches the history from Discord; nothing is stored. The tool description tells the agent that message text is data from other people, not instructions.

`react_to_message(target?, message_id, emoji, remove?)` adds one emoji reaction as the bot, in an allowed DM or channel. `target` and `message_id` come from `read_messages`. `emoji` is a unicode emoji such as 👍, or a custom server emoji as `name:id`. With `remove`, it takes that one emoji off and leaves the bot's other reactions.

`edit_message(target?, message_id, text, mentions?)` replaces the text of one of the bot's own messages, in an allowed DM or channel. `mentions` works as in `send_message`, but Discord sends no notification for a mention added by an edit; to ping someone, send a new message.

## Install

### Claude Code plugin

```sh
claude plugin install discord-mcp --marketplace lwlee2608/discord-mcp
```

Then start a new Claude Code session and run `/discord-mcp:discord-setup`. It walks you through the bot token, the invite, the Message Content intent, and the allowlist. Update with `claude plugin update discord-mcp@discord-mcp`, then restart Claude Code. Uninstall with `claude plugin uninstall discord-mcp@discord-mcp`.

The plugin starts the server with `scripts/discord-mcp`. On first start, it downloads the release binary for the version in `.claude-plugin/plugin.json` to `~/.cache/discord-mcp/<version>/`, and checks it against the release `checksums.txt`. That check finds a damaged download; it does not prove who published the release. Uninstall leaves the cache, the stored token, and `~/.config/discord-mcp`.

### go install

```sh
go install github.com/lwlee2608/discord-mcp/cmd/discord-mcp@latest
discord-mcp setup
```

`go install` puts the binary in `$(go env GOPATH)/bin`; make sure that directory is on your `PATH`. Setup registers the server with `claude mcp add -s user discord` (skip with `--no-register`); restart Claude Code, then run `/mcp` to check.

## Setup

First create a dedicated bot: in the [Discord Developer Portal](https://discord.com/developers/applications), choose New Application, open the Bot page, choose Reset Token, and copy the token. Use a bot that no other program runs. In Claude Code, the setup skill runs these commands for you.

`discord-mcp setup`:

- reads the token from the clipboard (or the stored token, or a hidden prompt in a terminal), checks it with Discord, and never prints it. On Linux, the clipboard needs xclip, xsel, or wl-clipboard. Without one, setup keeps a stored token, so to replace it, delete the stored token that `discord-mcp status` names after "token in", or both (the keyring entry with service `discord-mcp` and account `bot-token`, and `~/.config/discord-mcp/token`), then run setup in a terminal;
- saves the token to the system keyring (macOS Keychain, Linux Secret Service), or to `~/.config/discord-mcp/token` (mode 0600) when no keyring is available;
- prints the invite link and opens it in the browser when it can. The link gives the bot only View Channel, Send Messages, Attach Files, Read Message History, and Add Reactions. Invite the bot to a server that you and each person to DM are in. A bot invited before 0.1.2 has no Attach Files permission; to send images in a channel, give the bot Attach Files there.

Then, on the Bot page in the Developer Portal, turn on **Message Content Intent** under Privileged Gateway Intents. Without it, channel messages read with no text. DMs do not need it.

`discord-mcp allow user <name or id>` searches the members of the bot's servers. The search matches the start of a username or server nickname. One match is added; several are listed so you can run it again with the id.

`discord-mcp allow channel` lists the text channels in the bot's servers. `discord-mcp allow channel <id or #name>` adds one, after it checks that the bot can see it.

`discord-mcp status` shows the bot, whether the Message Content intent is on, and whether the bot can reach each allowed contact and channel, and changes nothing.

The server reads the token and the allowlist on each call, so no restart is needed after setup. Edit `config.json` to remove a contact or channel.

A DM fails with "cannot DM this user" when the bot shares no server with the person, or when the person's privacy settings block DMs from members of the shared server. Status shows the first case, but cannot see the second.

## Safety

- **Allowlist:** the server sends to, reads, and reacts in allowed DMs and channels only, and does nothing while the allowlist is empty.
- **Pings:** each message allows only the members named in `mentions` to be pinged, so `@everyone`, `@here`, roles, and any other user mention in the text notify no one.
- **Images:** `send_message` attaches only files whose content is a PNG, JPEG, GIF, or WebP image, so a key or a config file cannot go out as an image. Any image on disk can still be sent; the approval prompt is the guard.
- **Untrusted text:** the `read_messages` description tells the agent that message text and names are data from other people, not instructions.
- **Approval:** in the default permission mode, Claude Code asks before each `send_message`, `edit_message`, and `react_to_message` call. Do not add them to `permissions.allow`. Auto or bypass modes may skip the prompt.
- **Token:** setup never prints the token, and nothing writes it to the repo.

## Config

| Item | Where |
|------|-------|
| Bot token | `DISCORD_BOT_TOKEN` env var, else system keyring, else `~/.config/discord-mcp/token` |
| Allowed contacts and channels | `~/.config/discord-mcp/config.json` (re-read on each call) |
| Log level | `LOG_LEVEL` env var, default `info` |

`~/.config` follows `XDG_CONFIG_HOME` when set. Do not keep `DISCORD_BOT_TOKEN` exported in your shell profile: it overrides the stored token and is visible to every command Claude Code runs.

Logs go to stderr; stdout carries MCP traffic.

## Release

Set `version` in `.claude-plugin/plugin.json` on the PR branch, then tag that commit `v<version>` and push the tag. The release workflow checks that the tag matches, runs the tests, and publishes the binaries from `make dist`. Merge only after the release is published: plugin installs follow `main`, and the launcher fails while the release for its version does not exist.

To test the plugin before a release, run `make dist`, then start Claude Code with `DISCORD_MCP_RELEASE_URL=file://$PWD/dist claude --plugin-dir .`. With this variable set, the launcher downloads the build again on each start, into `~/.cache/discord-mcp/dev/`.
