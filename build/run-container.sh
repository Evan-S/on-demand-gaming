#!/bin/bash
CDPATH= cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." || exit 1
mounts=()
if [[ -f "$PWD/config/bot.json" ]]; then
    mounts+=(--mount "type=bind,src=$PWD/config/bot.json,dst=/etc/on-demand-gaming/config/bot.json,readonly")
fi
if [[ -f "$PWD/credentials/discord_bot_token" ]]; then
    mounts+=(--mount "type=bind,src=$PWD/credentials/discord_bot_token,dst=/run/secrets/discord_bot_token,readonly")
fi
docker run --rm --name gaming-deployer \
    "${mounts[@]}" \
    -v "$PWD/go:/opt/bot" \
    --mount "type=bind,src=$PWD/credentials/pulumi_credentials.json,dst=/root/.pulumi/credentials.json,readonly" \
    --mount "type=bind,src=$PWD/credentials/vultr_api_key,dst=/run/secrets/vultr_api_key,readonly" \
    -v "$PWD/pulumi:/on-demand-gaming" \
    -v /var/run/docker.sock:/var/run/docker.sock \
    -t on-demand-gaming
