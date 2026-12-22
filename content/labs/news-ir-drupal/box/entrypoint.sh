#!/bin/sh
# Forensic copy under analysis: the only service is sshd, so the incident-response
# analyst can log in and investigate. No web server, no PHP, no Drupal, no database
# and no cron are started on purpose - the breach left behind is inert evidence.
# Nothing here attacks anything and nothing is reachable from outside but SSH.
exec /usr/sbin/sshd -D -e
