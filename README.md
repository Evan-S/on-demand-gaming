# On Demand Gaming

Deploy dedicated game servers on demand with Pulumi.

Setting up and testing the Pulumi stacks locally before deploying is recommended. You can optionally perform setup in a container shell on a remote, though.

The [Discord bot and setup guide](go/README.md) live in the `go` directory.

## Local
### Setup and Credentials

Build the image with `./build/build-image.sh`. Place these files at the following paths relative to the repository root.

| Local file | Contents |
| --- | --- |
| `credentials/pulumi_credentials.json` | Pulumi credentials ([template](credentials/pulumi_credentials_template.json)) |
| `credentials/vultr_api_key` | Raw Vultr API key |
| `credentials/discord_bot_token` | Raw Discord bot token (bot only) |
| `config/bot.json` | [Bot configuration](config/bot.example.json) (bot only) |

Run `./build/run-container.sh`, then use `./build/enter-container.sh` in another terminal to open a shell. The local launcher leaves the bot stopped.

### Usage

Deploy [the base stack](pulumi/base/README.md) once. It owns the Vultr data volume and SSH key. The volume stays provisioned and billed between game sessions.

Use [the compute stack](pulumi/compute/README.md) to start and stop the on-demand server. From `pulumi/compute`, select one game for each launch with the GAME var, e.g. `GAME=barotrauma pulumi up`. Game settings use separate config namespaces, such as `barotrauma:maxPlayers`.

Compute creates the firewall and one VX1 instance, then attaches the data volume. Destroying compute stops the game cleanly, shuts down the instance, detaches the volume, and releases the instance. The next deployment mounts the same volume at `/srv/game-data`. Each game can have its own directory and multiple named save profiles on that volume.

## Remote
### Deployment

Load the image and copy [run-server.sh](run-server.sh) to `/etc/on-demand-gaming/` on the server. Place the Pulumi and Vultr credentials in `/etc/on-demand-gaming/credentials/`.

Copy the required [bot config](go/README.md#configuration) to `/etc/on-demand-gaming/config/bot.json` and the token to `/etc/on-demand-gaming/credentials/discord_bot_token`.

The image excludes stack configs. Copy the `Pulumi.<stack>.yaml` files from `pulumi/base/` and `pulumi/compute/` to `/etc/on-demand-gaming/config/base/` and `/etc/on-demand-gaming/config/compute/` respectively. The launcher requires at least one stack config per project.

Example:

```text
/etc/on-demand-gaming/
├── run-server.sh
├── config/
│   ├── bot.json
│   ├── base/
│   │   └── Pulumi.main.yaml
│   └── compute/
│       └── Pulumi.main.yaml
└── credentials/
    ├── discord_bot_token
    ├── pulumi_credentials.json
    └── vultr_api_key
```

Run `/etc/on-demand-gaming/run-server.sh` to start the Discord bot in the background. Docker restarts it after an exit or reboot unless you stop it manually.

For a shell with the Vultr key loaded, use `docker exec -it gaming-deployer /entrypoint.sh bash`.

You can edit mounted stack files in place from `/on-demand-gaming/base/` or `/on-demand-gaming/compute/` from within the container.
