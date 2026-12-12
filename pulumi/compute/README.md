## Config keys

| key | default | notes |
|---|---|---|
| `region` | `ewr` | VX1 isn't offered everywhere. The program checks the plan's locations before it creates anything. |
| `plan` | `vx1-g-4c-16g-240s` | Must end in `-<N>s`, which means it boots from local NVMe. |
| `sshPublicKey` | required | The key's contents, not a path to it. |
| `adminCidrs` | `["0.0.0.0/0"]` | IPv4 CIDRs allowed to reach SSH. |
| `serverName` | `The Asylum` | |
| `serverPassword` | empty (no password) | Secret. Can't contain `" \ $` or backticks. |
| `maxPlayers` | `8` | |
| `publicServer` | `false` | Lists the server in the public browser. |
| `gamePort` / `queryPort` | `27015` / `27016` | |
| `enableBackups` | `false` | Daily Vultr backups at 09:00 UTC. They cost extra. |

##  Games

### Barotrauma
```bash
systemctl status barotrauma
journalctl -u barotrauma -f
nano /etc/barotrauma/server.env && systemctl restart barotrauma   # change name/password/etc.
```

- The server checks for updates through SteamCMD every time it starts, so `systemctl restart barotrauma` also updates it.
- Settings passed on the command line (name, password, ports, max players, public) override `serversettings.xml`. Everything else, such as game mode and karma, goes in `/home/baro/server/serversettings.xml`.
- Campaign saves are stored in `/home/baro/.local/share/Daedalic Entertainment GmbH/Barotrauma/`.
- `userData` is in `ignoreChanges`. Changing config after the first `pulumi up` won't rebuild the box; edit `server.env` on the server instead.
- The password is part of the instance's user-data, and anyone who can see the instance in the Vultr console can read it.
