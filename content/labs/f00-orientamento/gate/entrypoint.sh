#!/bin/sh
# web server (access log on stdout) + sshd in foreground, logging to stderr
busybox httpd -f -v -p 80 -h /var/www &
exec /usr/sbin/sshd -D -e
