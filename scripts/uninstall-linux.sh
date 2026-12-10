#!/bin/sh
set -eu
[ "$(id -u)" -eq 0 ] || { echo 'Run with sudo.' >&2; exit 1; }
rm -f /etc/NetworkManager/dispatcher.d/90-tct-autoauth
if [ -f /etc/systemd/system/tct-autoauth.service ]; then
 systemctl stop tct-autoauth.service
 rm -f /etc/systemd/system/tct-autoauth.service
 systemctl daemon-reload
fi
if [ -x /usr/local/bin/tct-autoauth ]; then /usr/local/bin/tct-autoauth forget; fi
rm -f /usr/local/bin/tct-autoauth
if [ -d /etc/tct-autoauth ]; then rmdir /etc/tct-autoauth || echo 'Additional files remain in /etc/tct-autoauth.'; fi
