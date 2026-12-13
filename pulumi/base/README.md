# Base stack

## Config keys

| Config key | Default | Notes |
|---|---|---|
| `sshPublicKey` | required | Contents of the public key. |
| `adminCidrs` | `["0.0.0.0/0"]` | IPv4 CIDRs allowed to reach SSH. Set with `pulumi config set --path 'adminCidrs[0]' YOUR_ADDRESS/32`. |
| `region` | `sea` (Seattle) | Must offer both block storage and the compute plan. Compute uses this same region. |
| `storageSizeGb` | `20` | Size of the high-performance block volume. Choose at least 10 GB and allow room for Steam updates. |
| `label` | `asylum` | Prefix for Vultr resource names. |
| `gamePort` / `queryPort` | `27015` / `27016` | Inclusive UDP firewall range. Compute uses these same ports. |


## Integration with Compute
Pass the full base stack name to compute as `baseStack`. The base exports the storage and mount IDs, region, SSH key ID, firewall group ID, and both ports. Run `pulumi stack output storageMonthlyCostUsd` to see the volume's monthly cost.

To add capacity, stop the server with `pulumi destroy` from the compute project. Increase `storageSizeGb` and run `pulumi up` from the base project. The next compute deployment grows the ext4 filesystem to fill the volume. Vultr supports in-place increases. [Vultr volume resizing](https://docs.vultr.com/products/storage/block-storage/management/resize-block-storage)
