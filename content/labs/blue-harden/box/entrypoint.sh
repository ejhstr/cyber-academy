#!/bin/sh
# Snapshot under hardening review: the only service is sshd, so the auditor can
# log in and INSPECT the machine. No web server, no cron and no systemd are
# started - the box is a static configuration snapshot. The weaknesses are real
# misconfigurations (file perms, SSH config, accounts) left exactly as handed over.
exec /usr/sbin/sshd -D -e
