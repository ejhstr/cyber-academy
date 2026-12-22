#!/bin/sh
set -e
REALM=VERIX.LOCAL
DOMAIN=VERIX
if [ ! -f /var/lib/samba/private/sam.ldb ]; then
  rm -f /etc/samba/smb.conf
  samba-tool domain provision \
    --use-rfc2307 --realm="$REALM" --domain="$DOMAIN" \
    --server-role=dc --adminpass='Verix-DA-2026!xZ' \
    --option="posix:eadb=/var/lib/samba/private/eadb.tdb" \
    --option="dns forwarder = 127.0.0.1"
  cp -f /var/lib/samba/private/krb5.conf /etc/krb5.conf

  # low-privilege domain user handed to the student in the briefing (assumed breach)
  samba-tool user create j.rossi 'Autunno2025!' --given-name=Jacopo --surname=Rossi
  # the service account whose password is leaked by the script on the share
  samba-tool user create svc_sql 'P@ssw0rd-SQL-2026' --given-name=SQL --surname=Service

  # A file share any authenticated user can browse, holding an old backup script with a hardcoded
  # service-account password (CWE-522 / CWE-260). This is the weakness under test.
  mkdir -p /srv/it
  cat > /srv/it/backup_sql.cmd <<'SCRIPT'
@echo off
REM ------------------------------------------------------------
REM Backup notturno del database di produzione - NON MODIFICARE
REM Owner: team IT Verix
REM ------------------------------------------------------------
net use Z: \\srv-db\backup /user:VERIX\svc_sql P@ssw0rd-SQL-2026
sqlcmd -S srv-db -U svc_sql -P P@ssw0rd-SQL-2026 -Q "BACKUP DATABASE prod TO DISK='Z:\prod.bak'"
net use Z: /delete
SCRIPT
  cat > /srv/it/README.txt <<'NOTE'
Cartella IT - script operativi. Per domande: helpdesk interno.
NOTE
  chmod -R a+r /srv/it

  cat >> /etc/samba/smb.conf <<'SMBCONF'

[IT]
   path = /srv/it
   read only = yes
   guest ok = no
   browseable = yes
SMBCONF
fi
exec samba -F --no-process-group
