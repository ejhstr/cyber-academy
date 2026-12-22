#!/bin/sh
cron
exec /usr/sbin/sshd -D -e
