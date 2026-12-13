# On Demand Gaming

Automated deployment of dedicated gaming servers via Pulumi, activated by a discord bot.

## Usage

Deploy [the base stack](pulumi/base/README.md) once. It owns the Vultr data volume, SSH key, and firewall. The volume stays provisioned and billed between game sessions.

Use [the compute stack](pulumi/compute/README.md) to start and stop the on-demand server. It reads the base stack outputs, creates a VX1 instance, and attaches the data volume. Destroying compute shuts down the instance, detaches the volume, and releases the instance. The next deployment mounts the same volume at `/srv/game-data`. Each game can have its own directory and multiple named save profiles on that volume.

## Credentials

The service needs several credential files to function, placed in `credentials/` at the project root:
- `pulumi_credentials.json`
  - Formatted pulumi token file
- `vultr_api_key`
  - File containing only the Vultr API key with no formatting
