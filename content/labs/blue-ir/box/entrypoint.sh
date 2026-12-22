#!/bin/sh
# Forensic copy under analysis: the only service is sshd, so the SOC analyst can
# log in and investigate. No web server, no PHP, no cron daemon are started on
# purpose - the attacker's files are left as inert evidence.
exec /usr/sbin/sshd -D -e
