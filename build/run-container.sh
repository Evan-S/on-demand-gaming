#!/bin/bash
CDPATH= cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." || exit 1
docker run --rm --name gaming-deployer \
    --mount "type=bind,src=$PWD/credentials/pulumi_credentials.json,dst=/root/.pulumi/credentials.json,readonly" \
    --mount "type=bind,src=$PWD/credentials/vultr_api_key,dst=/run/secrets/vultr_api_key,readonly" \
    -v "$PWD/pulumi:/on-demand-gaming" \
    -v /var/run/docker.sock:/var/run/docker.sock \
    -t on-demand-gaming
