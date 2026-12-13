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
| `plan` | `vx1-g-2c-8g-120s` | Must end in `-<N>s`, which means it boots from local NVMe. |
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

`GAME=kenshi pulumi up` launches a placeholder. It provisions a billed instance, mounts the selected profile at `/home/kenshi`, and logs a message. Only SSH is allowed. No server is installed and `connect` is null.

## Adding a game

1. Create `games/<name>/index.ts` with a `Game` definition and register it in `games/index.ts`. Use the selected game’s namespaced Pulumi config for its settings. The `ports` array drives both Vultr IPv4/IPv6 rules and UFW. Set `connectPort` for the connection address.
2. Add `games/<name>/cloud-init.yaml`. The renderer appends packages, users, files, and commands to the shared config. Use `{{KEY}}` for template values from the game definition.
3. Run `/usr/local/sbin/game-data-mount` as root before starting the server on each boot. See the Barotrauma service for an example.
4. Run `npm test` to check the generated deployments using Pulumi mocks.
