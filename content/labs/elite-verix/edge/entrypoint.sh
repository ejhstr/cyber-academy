#!/bin/sh
# Public site in the background, SSH in the foreground as the main process.
python3 -m http.server 80 --directory /srv/www >/dev/null 2>&1 &
exec /usr/sbin/sshd -D -e
