# Base stack

## Config keys

| Config key | Default | Notes |
|---|---|---|
| `sshPublicKey` | required | Contents of the public key. |
| `region` | `sea` (Seattle) | Must offer both block storage and the compute plan. Compute uses this same region. |
| `storageSizeGb` | `20` | Size of the high-performance block volume. Choose at least 10 GB and allow room for Steam updates. |

## Integration with Compute

Pass the full base stack name to compute as `baseStack`. The base exports the storage and mount IDs, region, and SSH key ID. Compute owns the firewall. For an existing deployment, follow the [migration steps](../compute/README.md#migrating-an-existing-stack) before updating base. Run `pulumi stack output storageMonthlyCostUsd` to see the volume's monthly cost.

To add capacity, stop the server with `pulumi destroy` from the compute project. Increase `storageSizeGb` and run `pulumi up` from the base project. The next compute deployment grows the ext4 filesystem to fill the volume. Vultr supports in-place increases. [Vultr volume resizing](https://docs.vultr.com/products/storage/block-storage/management/resize-block-storage)
