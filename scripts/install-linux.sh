#!/bin/sh
set -eu
[ "$(id -u)" -eq 0 ] || { echo 'Run with sudo.' >&2; exit 1; }
command -v nmcli >/dev/null
command -v systemctl >/dev/null
DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
BIN=${1:-"$DIR/tct-autoauth"}
[ -f "$BIN" ] || { echo 'Build or download tct-autoauth first.' >&2; exit 1; }
install -d -m 0700 -o root -g root /etc/tct-autoauth
install -m 0755 "$BIN" /usr/local/bin/tct-autoauth
if [ ! -f /etc/tct-autoauth/config.json ]; then /usr/local/bin/tct-autoauth configure; fi
install -d -m 0755 /etc/NetworkManager/dispatcher.d
cat >/etc/systemd/system/tct-autoauth.service <<'UNIT'
[Unit]
Description=TCT captive portal authentication
After=NetworkManager.service
[Service]
Type=oneshot
ExecStart=/usr/local/bin/tct-autoauth run
TimeoutStartSec=60
NoNewPrivileges=true
PrivateTmp=true
ProtectHome=true
ProtectSystem=strict
ReadWritePaths=/etc/tct-autoauth
UNIT
cat >/etc/NetworkManager/dispatcher.d/90-tct-autoauth <<'HOOK'
#!/bin/sh
case "$2" in
  up|connectivity-change|dhcp4-change|dhcp6-change) /usr/bin/systemctl --no-block start tct-autoauth.service ;;
esac
HOOK
chown root:root /etc/NetworkManager/dispatcher.d/90-tct-autoauth
chmod 0755 /etc/NetworkManager/dispatcher.d/90-tct-autoauth
systemctl daemon-reload
systemctl --no-block start tct-autoauth.service
printf '%s\n' 'Installed. Logs: journalctl -u tct-autoauth.service'
