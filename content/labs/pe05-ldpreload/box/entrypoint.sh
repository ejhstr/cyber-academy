#!/bin/sh
# start the ssh daemon in the foreground as the container's main process.
exec /usr/sbin/sshd -D -e
