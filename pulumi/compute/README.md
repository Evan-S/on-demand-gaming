# Compute stack

## Usage
Deploying needs an inline game variable passed with each call of `pulumi up`:

```bash
GAME=barotrauma pulumi preview
GAME=barotrauma pulumi up
```

Both preview and update require it. This was done because the Pulumi deployment is intended to be triggered by the discord bot, and saving a game to config doesn't make sense with the use case.

## Shared config

| Key | Default | Notes |
|---|---|---|
| `baseStack` | required | Full stack name providing region, volume IDs, and SSH key ID. |
| `adminCidrs` | `["0.0.0.0/0"]` | IPv4 CIDRs allowed to reach SSH. Set with `pulumi config set --path 'adminCidrs[0]' YOUR_ADDRESS/32`. |
| `plan` | `vx1-c-2c-4g-120s` | Requires local NVMe (`-<N>s`). Override per game with `<game>:plan`. |
| `osName` | `Ubuntu 24.04 LTS x64` | Cloud-init uses Ubuntu 24.04 packages. |
| `enableBackups` | `false` | Requests daily instance backups at 09:00 UTC on supported plans. Attached data volumes are outside instance backups. |

## Game Config

Each game has its own `<game>:plan` setting to override that will override the global instance setting.

Each game has its own `<game>:saveProfile`, defaulting to `default`. The profile lives at `/srv/game-data/games/<game>/<saveProfile>` and mounts as the game user's home.
### Barotrauma

| Key | Default | Notes |
|---|---|---|
| `barotrauma:gamePort` / `barotrauma:queryPort` | `27015` / `27016` | Only these two UDP ports open for the game. The game port must be lower than the query port. |
| `barotrauma:serverName` | `The Asylum` | Server browser name. |
| `barotrauma:serverPassword` | `asdf` | Set as secret if you want. |
| `barotrauma:maxPlayers` | `8` | Player limit. |
| `barotrauma:publicServer` | `true` | Lists the server in the public browser. |
| `barotrauma:adminSteamIds` | `[]` | SteamID64 strings granted Admin at startup. Quote each ID in the stack YAML to preserve all 17 digits. |

```bash
findmnt /srv/game-data
systemctl status barotrauma
journalctl -u barotrauma -f
nano /etc/barotrauma/server.env && systemctl restart barotrauma   # change name/password/etc.
```

- The server checks for updates through SteamCMD every time it starts, so `systemctl restart barotrauma` also updates it.
- Settings passed on the command line (name, password, ports, max players, public) override `serversettings.xml`. Everything else, such as game mode and karma, goes in `/home/baro/server/serversettings.xml`.
- Campaign saves are stored in `/home/baro/.local/share/Daedalic Entertainment GmbH/Barotrauma/`. Shutting down a server mid-round will mean you lose progress. 
- Pulumi changes to bootstrap settings replace the instance and reuse the volume. Edits to `/etc/barotrauma/server.env` take effect after a service restart and apply to the current instance.
- The password is part of the instance's user-data, and anyone who can see the instance in the Vultr console can read it.

### Kenshi

Kenshi runs the [Shared Wastelands 0.4.6 world server](https://github.com/Melaus123/Shared-Wastelands/tree/4a61fbe046e45a9f043da51c5b82e91618626a5a/src/coop-store) under 64-bit Wine on Ubuntu. Players need Kenshi and a matching [Shared Wastelands client](https://steamcommunity.com/sharedfiles/filedetails/?id=3812821104) (protocol 187). The server needs no Steam account or game installation.

```bash
pulumi config set --secret kenshi:serverPassword   # or: pulumi config set kenshi:openWorld true
pulumi config set --secret kenshi:ownerPassword
```

A world password is required unless `kenshi:openWorld` is `true`. An open world lets anyone with the address join, and any configured world password is ignored. The owner password is always required. Share only the world password. Use the owner password with `/login` in the mod for administrative access.

| Key | Default | Notes |
|---|---|---|
| `kenshi:gamePort` | `7777` | UDP port for Join by Address, from 1024 to 65535. |
| `kenshi:maxPlayers` | `8` | Maximum simultaneous connections, from 1 to 256. |
| `kenshi:openWorld` | `false` | Serves the world without a password. |
| `kenshi:serverPassword` | Required unless open | World password for players. Set as secret if you want. |
| `kenshi:ownerPassword` | Required | Private owner password. Set as a different secret if you want. |
| `kenshi:saveProfile` | `default` | Each profile has its own world named Wasteland. |

**First launch** takes several minutes after the IP appears. You can check the following if there's issues.
```bash
systemctl status kenshi
journalctl -u kenshi -f
```

The persistent world, its log, and `rules.txt` live in `/home/kenshi/worlds/wasteland/`. The world pauses while empty.

## Config providers

An admin can manage the configuration via a discord bot.

The bot saves values without validating them. Pulumi checks the configuration at the next launch. If validation fails, the launcher gets a generic configuration error and bot admins get the details in personal DMs. Removing a required setting such as `baseStack` prevents launch until it is restored.

Changes take effect on the next deployment. The bot masks passwords in replies and writes them as Pulumi secrets. The slash command input still goes through Discord. Use the Pulumi CLI directly if you want to keep passwords out of Discord.

The bot reads [config-provider.json](config-provider.json) for shared settings and each game's `games/<name>/config-provider.json` for game settings at startup. These files list the keys available to Discord, their types, defaults and descriptions. Keep them in sync with the TypeScript that sets deployment defaults. The files contain no live overrides.

## Shutting down

Vultr has no API for a graceful shutdown. Every instance runs a small listener on TCP port 47730 instead. On destroy, Pulumi sends it a per-deployment token. The listener stops `<game>.service` the way systemd normally would, which runs the game's own stop logic, and unmounts the volume. Pulumi then halts the instance and detaches the volume. If the listener can't be reached or the stop fails, destroy falls back to the plain halt so a broken server can still be removed.

The port is open to all addresses because the deployer's address isn't known. Requests without the token are rejected and run nothing.

## Adding a game

1. Create `games/<name>/index.ts` with a `GameDefinition` and register it in `games/index.ts`. Use the selected game’s namespaced Pulumi config for its settings. The `ports` array drives both Vultr IPv4/IPv6 rules and UFW. Set `connectPort` for the connection address.
   - If adding validators for game specific config, throw `ConfigValidationError` from [config-validation.ts](config-validation.ts) with a single line explaining the setting and how to fix it. Omit passwords and other raw inputs. The bot recognizes the `CONFIG_VALIDATION:` prefix on Pulumi error events.
2. Add `games/<name>/cloud-init.yaml`. The renderer appends packages, users, files, and commands to the shared config. Use `{{KEY}}` for template values from the game definition.
    - Run `/usr/local/sbin/game-data-mount` as root before starting the server on each boot. See the Barotrauma service for an example.
    - Name the service `<name>.service`. The shutdown listener stops it before the power is cut, so make sure stopping it saves the game. See `kenshi-stop` for an example.
3. Create `games/<name>/config-provider.json` using [Kenshi](games/kenshi/config-provider.json) as an example. Include `plan`, `saveProfile` and every game setting. Give each entry an unqualified `name`, a `type` (`string`, `integer`, `boolean` or `string[]`), a `default` and a `description`. Use `global:plan` for an inherited plan. Mark passwords with `secret: true` and use `required: true` (without a `default`) for settings that must be configured.
4. Add the name and display label to `games` in [messages.go](../../go/internal/bot/messages.go) so the bot loads the provider and offers the game in Discord.
5. Add tests for the new game to [tests/](tests/) and run `npm test`. The tests run the program against Pulumi mocks, so they need no credentials.

## Tests

`npm test` type-checks [tests/](tests/) and runs them with Mocha through tsx, following [Pulumi's unit testing guide](https://www.pulumi.com/docs/iac/guides/testing/unit/). The tests import the program's TypeScript directly, so the type check covers the program too. The tests cover what each game deploys, config validation, the destroy and shutdown flow, and the guest's Python scripts. The script tests are skipped when `python3` isn't installed.
