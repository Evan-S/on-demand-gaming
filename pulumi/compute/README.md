# Compute stack

## Config keys

| key | default | notes |
|---|---|---|
| `baseStack` | required | Full name of the deployed base stack. Region, SSH key, firewall, and ports come from its outputs. |
| `plan` | `vx1-g-2c-8g-120s` | Must end in `-<N>s`, which means it boots from local NVMe. |
| `osName` | `Ubuntu 24.04 LTS x64` | Cloud-init uses Ubuntu 24.04 packages. |
| `label` | `barotrauma` | Instance label and hostname. |
| `serverName` | `The Asylum` | |
| `serverPassword` | `asdf` | Secret. Set it before deploying. Can't contain `" \ $` or backticks. |
| `maxPlayers` | `8` | |
| `publicServer` | `false` | Lists the server in the public browser. |
| `enableBackups` | `false` | Requests daily instance backups at 09:00 UTC on plans that support them. Attached data volumes are outside instance backups. |

## Games

### Barotrauma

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
