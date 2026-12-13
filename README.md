# On Demand Gaming

Automated deployment of dedicated gaming servers via Pulumi, activated by a discord bot.

## Usage

Deploy [the base stack](pulumi/base/README.md) once. It owns the Vultr data volume and SSH key. The volume stays provisioned and billed between game sessions.

Use [the compute stack](pulumi/compute/README.md) to start and stop the on-demand server. From `pulumi/compute`, select one game for each launch with `GAME=barotrauma pulumi up` or `GAME=kenshi pulumi up` ([Shared Wastelands](pulumi/compute/README.md#kenshi)). Game settings use separate namespaces, such as `barotrauma:maxPlayers`. Compute creates the firewall and one VX1 instance, then attaches the data volume. Destroying compute shuts down the instance, detaches the volume, and releases the instance. The next deployment mounts the same volume at `/srv/game-data`. Each game can have its own directory and multiple named save profiles on that volume.

Upgrading an existing deployment? Follow the [configuration and firewall migration steps](pulumi/compute/README.md#migrating-an-existing-stack) before updating base.

## Credentials

The service needs several credential files to function, placed in `credentials/` at the project root:
- `pulumi_credentials.json`
  - Formatted pulumi token file
- `vultr_api_key`
  - File containing only the Vultr API key with no formatting
