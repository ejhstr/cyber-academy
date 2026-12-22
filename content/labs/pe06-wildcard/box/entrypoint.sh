#!/bin/sh
# start the cron daemon (runs /opt/backup.sh every minute as root, which does
# `cd /opt/share && tar czf /opt/backup.tar.gz *`), then the ssh daemon in the
# foreground as the container's main process.
cron
exec /usr/sbin/sshd -D -e
