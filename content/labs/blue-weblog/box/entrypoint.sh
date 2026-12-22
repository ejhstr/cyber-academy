#!/bin/sh
# Forensic copy under analysis: the only service is sshd, so the analyst can log in
# and investigate. No web server, no PHP, no database and no cron are started on
# purpose - the single access log and the evidence are inert. Nothing here attacks
# anything and nothing is reachable from outside but SSH.
exec /usr/sbin/sshd -D -e
