#!/bin/sh
# Archived mail copy under triage: the only service is sshd, so the analyst can
# log in and INSPECT the stored mailbox. No mail server, no browser, no cron and
# no systemd are started - the phishing link and its base64 attachment are left
# as inert evidence. Nothing is ever sent, opened or clicked on this copy.
exec /usr/sbin/sshd -D -e
