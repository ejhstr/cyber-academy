#!/bin/sh
# Forensic copy under analysis: the only service is sshd, so the threat hunter
# can log in and investigate. No web server, no PHP, no cron and no systemd are
# started on purpose - the implant, its timer and the C2 beacon never run here.
# The attacker's files are left as inert evidence.
exec /usr/sbin/sshd -D -e
