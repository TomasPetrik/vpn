# Shared settings for the vpn-api deploy scripts.
# Source this file; do not execute it.

DEPLOY_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
BACKEND_DIR=$(cd "$DEPLOY_DIR/.." && pwd)
HOST=${VPN_DEPLOY_HOST:-root@72.61.158.103}
REMOTE_BIN=/opt/vpn-api/vpn-api
REMOTE_ADMIN=/opt/vpn-api/admin

ssh_host() {
  ssh -o ConnectTimeout=15 "$HOST" "$@"
}

# Publish console HTML and brand files. The running process picks them up
# without a restart once it is a build that reads $REMOTE_ADMIN.
publish_console() {
  ssh_host "mkdir -p '$REMOTE_ADMIN/templates' '$REMOTE_ADMIN/static'"
  rsync -az --delete \
    "$BACKEND_DIR/internal/admin/templates/" \
    "$HOST:$REMOTE_ADMIN/templates/"
  rsync -az --delete \
    "$BACKEND_DIR/internal/admin/static/" \
    "$HOST:$REMOTE_ADMIN/static/"
  ssh_host "chown -R root:vpnapi '$REMOTE_ADMIN' && find '$REMOTE_ADMIN' -type d -exec chmod 755 {} + && find '$REMOTE_ADMIN' -type f -exec chmod 644 {} +"
}

require_disk_console() {
  if ! ssh_host "grep -a -q -F '$REMOTE_ADMIN' '$REMOTE_BIN'"; then
    echo "This vpn-api build still serves the console from the binary." >&2
    echo "Run backend/deploy/server.sh once. After that, console.sh updates the UI without a restart." >&2
    exit 1
  fi
}
