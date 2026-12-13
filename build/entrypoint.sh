#!/bin/sh
set -eu

for secret in /root/.pulumi/credentials.json /run/secrets/vultr_api_key; do
    if [ ! -f "$secret" ] || [ ! -r "$secret" ] || [ ! -s "$secret" ]; then
        echo "Missing, unreadable or empty credential: $secret" >&2
        exit 1
    fi
done

VULTR_API_KEY=$(cat /run/secrets/vultr_api_key)
: "${VULTR_API_KEY:?Vultr API key is empty}"
export VULTR_API_KEY
exec "$@"
