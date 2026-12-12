#!/bin/sh
export VULTR_API_KEY=$(cat /root/vultr_api_key)
exec "$@"