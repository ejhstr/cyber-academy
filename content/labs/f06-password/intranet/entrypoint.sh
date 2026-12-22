#!/bin/sh
busybox httpd -f -p 80 -h /var/www &
exec /usr/sbin/sshd -D -e
