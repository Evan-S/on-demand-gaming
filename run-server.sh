#!/bin/bash
set -eu

root=$(CDPATH= cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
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
    --mount "type=bind,src=$root/credentials/pulumi_credentials.json,dst=/root/.pulumi/credentials.json,readonly" \
    --mount "type=bind,src=$root/credentials/vultr_api_key,dst=/run/secrets/vultr_api_key,readonly" \
    "${mounts[@]}" \
    on-demand-gaming
