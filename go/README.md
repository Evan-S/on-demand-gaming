# Discord bot

All Discord servers share one [Pulumi compute stack](../pulumi/compute/README.md).

## Discord setup

1. Create an application in the [Discord Developer Portal](https://discord.com/developers/applications). Under **Bot**, generate a token and save only the token in `credentials/discord_bot_token`.
2. Under **Installation**, enable **Guild Install** with `bot` and `applications.commands`. Grant **View Channels**, **Send Messages**, and **Embed Links**. Use the install link to invite the bot.
3. In Discord, enable **User Settings → Advanced → Developer Mode**. Right-click servers, channels, and users to copy their IDs.

## Configuration

Copy [bot.example.json](../config/bot.example.json) to `config/bot.json`. Keep Discord IDs quoted.

- `stack` is the full compute stack name, e.g. `my-org/gaming-vultr/asylum-sea`.
- `guild_channels` maps each server ID to its one command and status channel ID.
- `admin_user_ids` needs at least one admin. Admins can grant access with `/whitelist user:@name` and [manage compute settings](../pulumi/compute/README.md#managing-config-in-discord) with `/get-config` and `/set-config` in personal DMs with the bot.
- `allowed_user_ids` and admins can use DM commands. Set `restrict_guild_users` to `true` to apply the same restriction in servers.
- `reminder_hours` sets when the launcher gets a private reminder.

## Tests

Run `go test ./...` from `go/`. Some Pulumi integration is tested through a fake, so Pulumi is not required.
