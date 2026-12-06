---
name: discord-setup
description: Set up discord-mcp or check it - save the Discord bot token, invite the bot to a server, turn on the Message Content intent, and allow a person to DM or a channel to post to and read. Use when the user asks to set up, configure, check, or fix Discord messaging, to add a contact or a channel, when read_messages returns channel messages with no text, or when send_message, read_messages, or react_to_message fails with "no bot token", "no allowed contacts or channels", "not allowed", "cannot DM this user", or a Discord error.
---

# Discord setup

The launcher is `../../scripts/discord-mcp`, relative to this skill directory. Use its absolute path. Never ask the user to paste the bot token into the chat, and never print it. Setup reads the token from the clipboard, or uses the stored token; it shows a hidden prompt only in a terminal, never when you run it.

Tell the user each step in plain words, and wait for the user where a step says so.

1. Run `<launcher> status`. It is fast and changes nothing.
   - The user only asked to check: report the result, whatever it is, and stop. Offer setup when it does not end with "Ready."; run setup only after the user agrees.
   - It says there is no bot token, or fails with HTTP 401 (Discord rejects the stored token), or the user wants another bot: go to step 2.
   - It says the Message Content intent is off: do step 4 first, then continue with the next bullet that applies.
   - The token works and only a contact or channel is missing: go to step 5.
   - It says the bot "is in no server": go to step 3.
2. Tell the user to create a dedicated bot, not one another program runs: in the [Discord Developer Portal](https://discord.com/developers/applications), choose New Application, open the Bot page, choose Reset Token, and copy the token to the clipboard. Wait until the user says it is copied.
3. Run `<launcher> setup --no-register`. `--no-register` is required: the plugin already registers the server. It prints the bot as "Token valid: @<bot>" and an invite link, and on macOS or a Linux desktop it also opens the link. Report a "Bot changed" line to the user. Then tell the user to open the invite link and add the bot to a server that the user and each person to DM are in. The link gives the bot only View Channel, Send Messages, Read Message History, and Add Reactions. Wait until the user says the bot is in the server.
   - "Discord rejected the token": the token is wrong or was reset. The user resets it again, copies it, and you run this step again.
   - "no bot token": the clipboard did not hold a token. The user copies it again, and you run this step again. A second failure on Linux means no clipboard tool is installed: the user installs xclip, xsel, or wl-clipboard, or runs `<launcher> setup --no-register` in their own terminal to get the hidden prompt.
4. Tell the user to turn on the Message Content intent: on the Bot page in the Developer Portal, under Privileged Gateway Intents, turn on Message Content Intent and save. Without it, `read_messages` returns channel messages with no text. DMs do not need it.
5. Ask the user who to DM and which channel to use, unless the user already said.
   - Contact: run `<launcher> allow user <name or id>`. The search matches the start of a username or server nickname. If it lists several members, show them to the user, then run it again with the id the user picks. If it finds none, ask the user for the person's username or user ID (Discord: User Settings > Advanced > Developer Mode, then right-click the person > Copy User ID).
   - Channel: run `<launcher> allow channel` to list the text channels in the bot's servers, then `<launcher> allow channel <id or #name>` with the one the user picks. If it says the bot cannot see the channel, the user gives the bot View Channel there, and you run it again.
6. Run `<launcher> status` and report the result in one or two lines.
   - "Cannot DM: ... shares no server": the person is in no server with the bot. The user invites the bot to a server the person is in, or invites the person.
   - "Cannot see": the bot was removed from the server or lost access to the channel.
7. No restart is needed: the server reads the token and the allowlist on each call. Offer to send a test message with `send_message`, to read with `read_messages`, or to react with `react_to_message`.

## "cannot DM this user"

`send_message` to a contact fails this way for one of two reasons:

- The bot shares no server with the person. `<launcher> status` shows this as "Cannot DM". The user invites the bot to a server the person is in.
- The person's privacy settings block DMs from members of the shared server. Only the person can change this: in that server, Privacy Settings > Direct Messages. Status cannot see this setting, so it can still say "Reachable".
