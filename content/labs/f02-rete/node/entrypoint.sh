#!/bin/sh
L="TCP-LISTEN"
case "$ROLE" in
  web)  exec busybox httpd -f -v -p 80 -h /var/www ;;
  mail) socat $L:25,fork,reuseaddr EXEC:/usr/local/bin/smtp &
        exec socat $L:110,fork,reuseaddr EXEC:/usr/local/bin/pop3 ;;
  nas)  sed -i 's/^#\?Port .*/Port 2222/' /etc/ssh/sshd_config
        socat $L:21,fork,reuseaddr EXEC:/usr/local/bin/ftp &
        exec /usr/sbin/sshd -D -e ;;
  mon)  exec socat $L:47001,fork,reuseaddr EXEC:/usr/local/bin/legacymon ;;
esac
