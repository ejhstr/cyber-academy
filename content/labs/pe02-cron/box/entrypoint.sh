#!/bin/sh
# start the cron daemon (runs /opt/manutenzione/pulizia.sh every minute as root),
# then the ssh daemon in the foreground as the container's main process.
cron
exec /usr/sbin/sshd -D -e
