#!/usr/bin/env bash
# Build vpn-api, publish the console files, apply migrations and restart vpn-api.
# Does not restart WireGuard or wstunnel.
#
#   backend/deploy/server.sh
set -euo pipefail

source "$(cd "$(dirname "$0")" && pwd)/common.sh"
cd "$BACKEND_DIR"

echo "Checking admin templates"
go test ./internal/admin/ -count=1 -run TestAdminTemplatesParse

echo "Building linux/amd64 vpn-api"
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o bin/vpn-api ./cmd/vpn-api

publish_console
scp -o ConnectTimeout=15 bin/vpn-api "$HOST:$REMOTE_BIN.new"

ssh_host 'bash -s' << EOF
set -euo pipefail
cp -a '$REMOTE_BIN' '$REMOTE_BIN.prev'
install -o root -g vpnapi -m 755 '$REMOTE_BIN.new' '$REMOTE_BIN'
set -a
. /etc/vpn-api/env
set +a
if ! '$REMOTE_BIN' migrate up; then
  install -o root -g vpnapi -m 755 '$REMOTE_BIN.prev' '$REMOTE_BIN'
  echo "Migration failed. Previous binary restored, service not restarted." >&2
  exit 1
fi
systemctl restart vpn-api
sleep 2
if ! curl -fsS -o /dev/null -w 'healthz %{http_code}\n' http://127.0.0.1:8090/healthz; then
  install -o root -g vpnapi -m 755 '$REMOTE_BIN.prev' '$REMOTE_BIN'
  systemctl restart vpn-api
  echo "Health check failed. Restored the previous binary and restarted vpn-api." >&2
  exit 1
fi
systemctl is-active vpn-api
# Keep the live binary and one rollback. Dated vpn-api.bak.* copies are leftovers.
rm -f /opt/vpn-api/vpn-api.new /opt/vpn-api/vpn-api.bak.*
EOF

echo "vpn-api restarted on $HOST. WireGuard and wstunnel were left running."
