# On Demand Gaming

Automated deployment of dedicated gaming servers via Pulumi, activated by a discord bot.

It is recommended to do the initial setup locally and then to deploy it to a server with the discord integration. You can skip to doing the setup of the base stack on a remote via a container shell, if you know what you are doing. 

## Local
### Setup and Credentials

Build the image with `./build/build-image.sh`. The build needs no credentials. 

For local setup, put these files in `credentials/` at the repository root and run `./build/run-container.sh`. 
| Host file | Read-only mount in the container |
| --- | --- |
| `pulumi_credentials.json` (see [template](credentials/pulumi_credentials_template.json)) | `/root/.pulumi/credentials.json` |
| `vultr_api_key` (plain API key) | `/run/secrets/vultr_api_key` |

Use `./build/enter-container.sh` to open a shell with the Vultr key loaded.

### Usage

Deploy [the base stack](pulumi/base/README.md) once. It owns the Vultr data volume and SSH key. The volume stays provisioned and billed between game sessions.

Use [the compute stack](pulumi/compute/README.md) to start and stop the on-demand server. From `pulumi/compute`, select one game for each launch with the GAME var, e.g. `GAME=barotrauma pulumi up`. Game settings use separate config namespaces, such as `barotrauma:maxPlayers`.

Compute creates the firewall and one VX1 instance, then attaches the data volume. Destroying compute shuts down the instance, detaches the volume, and releases the instance. The next deployment mounts the same volume at `/srv/game-data`. Each game can have its own directory and multiple named save profiles on that volume.

## Remote
### Deployment

Load the image and copy [run-server.sh](run-server.sh) to `/etc/on-demand-gaming/` on the server. Put both credential files in `/etc/on-demand-gaming/credentials/`.

The image excludes stack configs. Copy the `Pulumi.<stack>.yaml` files from `pulumi/base/` and `pulumi/compute/` to `/etc/on-demand-gaming/config/base/` and `/etc/on-demand-gaming/config/compute/` respectively. The launcher requires at least one stack config per project.

Run `/etc/on-demand-gaming/run-server.sh` once. Docker restarts `gaming-deployer` after a container exit or host reboot unless you stop it manually.

For a shell with the Vultr key loaded, use `docker exec -it gaming-deployer /entrypoint.sh bash`.

You can edit mounted stack files in place from `/on-demand-gaming/base/` or `/on-demand-gaming/compute/` from within the container.
