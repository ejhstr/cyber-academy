#!/bin/sh
cron
python3 -m http.server 8080 --directory /srv/www >/dev/null 2>&1 &
exec /usr/sbin/sshd -D -e
