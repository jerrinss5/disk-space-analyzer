#!/bin/sh
set -e

# Create temp directories in /tmp (tmpfs mount)
mkdir -p /tmp/client_body_temp
mkdir -p /tmp/proxy_temp

# Execute the original nginx entrypoint
exec /docker-entrypoint.sh "$@"
