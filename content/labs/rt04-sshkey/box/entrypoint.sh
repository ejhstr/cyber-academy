#!/bin/sh
# Start the two services of this host:
#  1) the company website on :80 (python's built-in http.server, serving /srv/www),
#     whose /backup/ directory listing exposes the leaked id_rsa,
#  2) the SSH daemon on :22 in the foreground as the container's main process.
python3 -m http.server 80 --directory /srv/www >/var/log/web.log 2>&1 &
exec /usr/sbin/sshd -D -e
