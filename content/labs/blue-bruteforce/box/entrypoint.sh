#!/bin/sh
# Forensic copy under analysis: the only service is sshd, so the analyst can log
# in and investigate. No application, no web server and no cron are started on
# purpose - the SSH brute-force traces are left behind as inert evidence.
# Nothing here attacks anything and nothing is reachable from outside but SSH.
exec /usr/sbin/sshd -D -e
