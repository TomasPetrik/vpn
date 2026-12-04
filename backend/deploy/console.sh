#!/usr/bin/env bash
# Publish admin console files (HTML and brand images) without restarting vpn-api.
# WireGuard, wstunnel and vpn-api keep running.
#
#   backend/deploy/console.sh
set -euo pipefail

source "$(cd "$(dirname "$0")" && pwd)/common.sh"
cd "$BACKEND_DIR"

echo "Checking admin templates"
go test ./internal/admin/ -count=1 -run TestAdminTemplatesParse

require_disk_console
publish_console

echo "Console files are on $HOST:$REMOTE_ADMIN"
echo "vpn-api was not restarted."
