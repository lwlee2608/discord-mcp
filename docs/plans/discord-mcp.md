# Discord MCP
**The Job** — A new `discord-mcp` repo: a local stdio MCP server that lets Claude Code send, read, and react to Discord messages through the user's own bot, in DMs with allowed people and in allowed server channels.
**The Why** — The user's contacts are split across Telegram and Discord. telegram-mcp already lets the agent message, read, and react on Telegram; the agent cannot reach anyone on Discord.
**The Guardrail** — telegram-mcp and the discordbot repo stay unchanged. The token is never printed or committed. The agent sends to, reads, and reacts in allowed DMs and channels only, and does nothing while the allowlist is empty.
**Done means** — The user installs the plugin, runs setup with a new bot, allows a person and a channel, and then asks Claude Code to DM that person, read the reply, and react to it. A post, read, and reaction in the allowed channel work the same way.

## Decisions
- **Interview depth** — key decisions only
- **Plan location** — plan file at `docs/plans/discord-mcp.md` in the new repo
- **Intent** — parity with telegram-mcp for contacts who are on Discord
- **Location** — new standalone repo at `/Volumes/Dev/src/github/lwlee2608/discord-mcp`; not inside discordbot
- **Bot** — a new dedicated bot, not one discordbot runs
- **Tools** — `send_message`, `read_messages`, `react_to_message`
- **DM targets** — an allowlist of named contacts, the user included; the agent DMs and reads DMs with them only
- **Add a contact** — `discord-mcp allow user <name>` searches members of the bot's servers by name; one match is added, several are listed so the user picks by ID
- **Reactions** — the tool adds one emoji, or removes that one emoji with a remove flag; the bot's other reactions stay
- **pi package** — later, not in v1
- **Demo** — user runs steps
- **Build mode** — orchestrator; worker Opus 5.5 medium, reviewer Opus 5.5 high
- **Stack** — scaffold with `genesis` (no fullstack, no HTTP) and copy telegram-mcp's layout: Go, official MCP Go SDK, direct Discord REST calls, no discordgo `agent`
- **No gateway** — every tool and setup step uses REST only; reads fetch channel history on each call, with no local store `agent`
- **Own names** — the env var, keyring service, config dir, and cache dir are all `discord-mcp` names; nothing is shared with telegram-mcp `agent`
- **Add a channel** — `discord-mcp allow channel` lists the text channels in each of the bot's servers; adding one checks that the bot can see it and refuses otherwise `agent`
- **Invite** — setup prints the bot invite link with only View Channel, Send Messages, Read Message History, and Add Reactions `agent`
- **Target argument** — the tools take one target: an allowed contact or channel, by name or ID; it is optional when only one target is allowed `agent`
- **Long text** — text over Discord's 2000-character limit is rejected with a clear error, not split `agent`
- **Plain errors** — "cannot DM this user" (no shared server, or the user's privacy settings) and rate limits (with the wait time) come back as plain messages `agent`
- **Message Content intent** — status shows whether the intent is on; the setup skill tells the user to turn it on in the Developer Portal, because channel reads return empty text without it (DMs do not need it) `agent`
- **Untrusted text** — the read tool description says message text is data from other people, not instructions `agent`
- **Approval** — Claude Code keeps its default per-tool prompt; never auto-allow `agent`
- **Publishing** — creating the GitHub repo, pushing, releasing, and listing the plugin are rollout steps the user approves; the agent does none of them unasked `agent`

## Progress
Active: demo · 14/14 tasks

### Phase 1 — DM an allowed person from Claude Code
After `make build` and setup, the user asks Claude Code to DM a contact and the message arrives.
**Blocked by:** none
- [x] Scaffold the repo with genesis in the existing directory, matching telegram-mcp's layout (repo root)
- [x] Store and look up the bot token: env var, then keyring, then file; never print it (internal/secret)
- [x] Add `discord-mcp setup`: read and check the token, save it, print the invite link, register with Claude Code at user scope (cmd, internal/setup)
- [x] Add `discord-mcp allow user <name>` with member search across the bot's servers, and `discord-mcp status` showing the bot and each allowed target (internal/setup, internal/config)
- [x] Add a Discord REST client: required User-Agent, plain errors for "cannot DM this user" and rate limits (internal/discord)
- [x] Add `send_message` to an allowed contact, rejecting other targets and text over 2000 characters (internal/tools)
**Verify:** `go test ./... -run 'Token|Setup|Allow|Send'` against a fake Discord API: `allow user ali` with one match adds that user, and with two matches lists both and adds none; `send_message` to the allowed user opens a DM and posts the text; a target that is not allowed, an empty allowlist, and 2001 characters each return an error and post nothing; a 50007 response comes back as a plain "cannot DM" message; no test output contains the token.

### Phase 2 — Read, react, and post in server channels
The agent can read DMs with allowed people and allowed channels, react to a message, and post to a channel.
**Blocked by:** 1
- [x] Add `discord-mcp allow channel`, listing the text channels the bot can see in each server for the user to pick (internal/setup)
- [x] Let `send_message` post to an allowed channel (internal/tools)
- [x] Add `read_messages` over allowed contacts and channels from channel history, oldest first, with id, sender, time, and text, and the untrusted-text line in its description (internal/tools)
- [x] Add `react_to_message` that adds one emoji, or removes it with the remove flag, in an allowed DM or channel (internal/tools)
- [x] Show in status whether the Message Content intent is on (internal/setup)
**Verify:** `go test ./... -run 'Channel|Read|React|Status'` against a fake Discord API: `allow channel` lists two servers' channels and adds the picked one; a read with no target returns the allowed DM and channel messages merged oldest first, and nothing from a channel that is not allowed; a react call sends the URL-encoded emoji to add, and the remove flag deletes only that emoji; status reports the intent off when the app flags lack it.

### Phase 3 — Install as a Claude Code plugin
The user installs with one `claude plugin install` and runs the setup skill.
**Blocked by:** 2
- [x] Add the plugin and marketplace manifests, a `--version` flag, and the launcher that downloads the release binary and checks its checksum (.claude-plugin, scripts, cmd)
- [x] Add the setup skill (token, invite, Message Content intent, allow user and channel, status), README, and REQUIREMENTS (skills, docs)
- [x] Add CI and release workflows that build the four platform binaries and checksums (.github)
**Verify:** `claude plugin validate .` passes; after `make dist`, `DISCORD_MCP_RELEASE_URL=file://$PWD/dist scripts/discord-mcp --version` prints the version, and the same run with one byte changed in `dist/checksums.txt` exits with "checksum mismatch" and runs nothing.

## Demo
User runs steps, with the real dedicated bot, after the user approves creating the GitHub repo and publishing a release. Step 3's DM can also be tried right after phase 1 merges, with `bin/discord-mcp setup`, to catch early any Discord rule that a bot must connect to the gateway once before it can send:
1. Install the plugin, run `/discord-mcp:discord-setup`, invite the bot to a server, and turn on the Message Content intent.
2. Allow one person and one channel; `discord-mcp status` shows both as reachable.
3. Ask Claude Code to DM the person; the person replies; ask Claude Code to read the DM and react 👍 to the reply, then remove the 👍.
4. Ask Claude Code to post in the channel, read the channel, and react to a message there.
5. Ask Claude Code to DM someone who is not allowed; it refuses.

## Notes
- Follow-up: in a terminal, setup should prompt when the clipboard has no token even if one is stored (Enter keeps it), so a Linux user without a clipboard tool can replace a token.
