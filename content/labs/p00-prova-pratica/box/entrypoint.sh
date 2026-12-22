#!/bin/sh
# network task: banner service on a non-standard port (script avoids socat address parsing)
socat TCP-LISTEN:31337,fork,reuseaddr EXEC:/usr/local/bin/banner &
busybox httpd -f -v -p 8080 -h /var/www &
exec /usr/sbin/sshd -D -e
