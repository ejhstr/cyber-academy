#!/bin/sh
/usr/sbin/vsftpd /etc/vsftpd.conf &
smbd --foreground --no-process-group --debug-stdout &
exec /usr/sbin/sshd -D -e
