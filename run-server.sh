#!/bin/bash
set -eu

root=$(CDPATH= cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
for file in "$root/config/bot.json" "$root/credentials/discord_bot_token"; do
    if [[ ! -f "$file" || ! -r "$file" || ! -s "$file" ]]; then
        echo "Missing, unreadable or empty Discord file: $file" >&2
        exit 1
    fi
done

mounts=()
shopt -s nullglob
for project in base compute; do
    files=("$root/config/$project"/Pulumi.*.yaml)
    if (( ${#files[@]} == 0 )); then
        echo "Missing Pulumi stack config in $root/config/$project/ (expected Pulumi.<stack>.yaml)" >&2
        exit 1
    fi
    for file in "${files[@]}"; do
        if [[ ! -f "$file" || ! -r "$file" || ! -s "$file" ]]; then
            echo "Invalid, unreadable or empty stack config: $file" >&2
            exit 1
        fi
        mounts+=(--mount "type=bind,src=$file,dst=/on-demand-gaming/$project/${file##*/}")
    done
done

exec docker run -d --init --name gaming-deployer --restart unless-stopped \
    --mount "type=bind,src=$root/credentials/pulumi_credentials.json,dst=/root/.pulumi/credentials.json" \
    --mount "type=bind,src=$root/credentials/vultr_api_key,dst=/run/secrets/vultr_api_key,readonly" \
    --mount "type=bind,src=$root/credentials/discord_bot_token,dst=/run/secrets/discord_bot_token,readonly" \
    --mount "type=bind,src=$root/config/bot.json,dst=/etc/on-demand-gaming/config/bot.json,readonly" \
    --mount "type=volume,src=gaming-deployer-state,dst=/var/lib/on-demand-gaming" \
    "${mounts[@]}" \
    on-demand-gaming /usr/local/bin/gaming-bot
