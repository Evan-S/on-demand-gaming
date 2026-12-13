# Compute stack

## Usage
This needs an inline game command passed with pulumi up:

```bash
GAME=barotrauma pulumi preview
GAME=barotrauma pulumi up
```

The inline `GAME` environment variable lasts for one command. Both preview and update require it. This was done because the Pulumi deployment is intended to be triggered by the discord bot.

## Shared config

| Key | Default | Notes |
|---|---|---|
| `baseStack` | required | Full stack name providing region, volume IDs, and SSH key ID. |
| `adminCidrs` | `["0.0.0.0/0"]` | IPv4 CIDRs allowed to reach SSH. Set with `pulumi config set --path 'adminCidrs[0]' YOUR_ADDRESS/32`. |
| `plan` | `vx1-c-2c-4g-120s` | Requires local NVMe (`-<N>s`). Override per game with `<game>:plan`. |
| `osName` | `Ubuntu 24.04 LTS x64` | Cloud-init uses Ubuntu 24.04 packages. |
| `enableBackups` | `false` | Requests daily instance backups at 09:00 UTC on supported plans. Attached data volumes are outside instance backups. |

## Game settings

Each game has its own `<game>:saveProfile`, defaulting to `default`. The profile lives at `/srv/game-data/games/<game>/<saveProfile>` and mounts as the game user's home. You can change `kenshi:saveProfile` independently of `barotrauma:saveProfile`.

### Barotrauma

| Key | Default | Notes |
|---|---|---|
| `barotrauma:gamePort` / `barotrauma:queryPort` | `27015` / `27016` | Only these two UDP ports open for the game. The game port must be lower than the query port. |
| `barotrauma:serverName` | `The Asylum` | Server browser name. |
| `barotrauma:serverPassword` | `asdf` | Set a secret before deploying. |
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
- Campaign saves are stored in `/home/baro/.local/share/Daedalic Entertainment GmbH/Barotrauma/`.
- Pulumi changes to bootstrap settings replace the instance and reuse the volume. Edits to `/etc/barotrauma/server.env` take effect after a service restart and apply to the current instance.
- The password is part of the instance's user-data, and anyone who can see the instance in the Vultr console can read it.

### Kenshi

Kenshi runs the [Shared Wastelands 0.4.6 world server](https://github.com/Melaus123/Shared-Wastelands/tree/4a61fbe046e45a9f043da51c5b82e91618626a5a/src/coop-store) under 64-bit Wine on Ubuntu. Players need Kenshi and a matching [Shared Wastelands client](https://steamcommunity.com/sharedfiles/filedetails/?id=3812821104) (protocol 187). The server needs no Steam account or game installation.

```bash
pulumi config set --secret kenshi:serverPassword
pulumi config set --secret kenshi:ownerPassword
```

Both password commands are optional. With neither configured, each new profile gets two independent random passwords. Share only the world password. Use the owner password with `/login` in the mod for administrative access.

| Key | Default | Notes |
|---|---|---|
| `kenshi:gamePort` | `7777` | UDP port for Join by Address, from 1024 to 65535. |
| `kenshi:maxPlayers` | `8` | Maximum simultaneous connections, from 1 to 256. |
| `kenshi:serverPassword` | Generated per profile | World password for players. Set as a Pulumi secret. |
| `kenshi:ownerPassword` | Generated per profile | Private owner password. Set as a different Pulumi secret. |
| `kenshi:saveProfile` | `default` | Each profile has its own world named Wasteland. |

**First launch** takes several minutes after the IP appears. The instance verifies the pinned source archive, compiles the standalone server with MinGW, and caches it in the profile. The build omits home router mapping and fixes a missing success return in the upstream access-file reader. Check readiness over SSH with the following commands.

```bash
systemctl status kenshi
journalctl -u kenshi -f
# Read the join password privately if it was generated
grep '^world password =' /home/kenshi/worlds/wasteland/rules.txt
```

Once the log says the world is running, open **Join Game → Join by Address**. Enter the IPv4 address and port from `connect` in their respective fields. Use direct IP for this dedicated host. The world pauses while empty.

The persistent world, its log, and `rules.txt` live in `/home/kenshi/worlds/wasteland/`. The service asks the server to save via `stop.request` and waits for it to exit on shutdown. Configured passwords are reapplied at startup. Removing a password from config leaves the saved one in place. Both passwords are readable in `rules.txt`, and configured ones are also in Vultr user-data.

## Adding a game

1. Create `games/<name>/index.ts` with a `GameDefinition` and register it in `games/index.ts`. Use the selected game’s namespaced Pulumi config for its settings. The `ports` array drives both Vultr IPv4/IPv6 rules and UFW. Set `connectPort` for the connection address.
2. Add `games/<name>/cloud-init.yaml`. The renderer appends packages, users, files, and commands to the shared config. Use `{{KEY}}` for template values from the game definition.
3. Run `/usr/local/sbin/game-data-mount` as root before starting the server on each boot. See the Barotrauma service for an example.
4. Run `npm test` to check the generated deployments using Pulumi mocks.
