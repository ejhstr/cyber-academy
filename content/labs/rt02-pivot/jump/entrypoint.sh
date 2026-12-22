#!/bin/sh
# SSH daemon on :22 in the foreground as the container's main process.
# This host is dual-homed (edge + internal) and carries no service of its own
# beyond SSH: its value to the attacker is purely as a pivot into 10.66.72.0/24.
exec /usr/sbin/sshd -D -e
