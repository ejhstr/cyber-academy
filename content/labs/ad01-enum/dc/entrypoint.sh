#!/bin/sh
set -e
REALM=VERIX.LOCAL
DOMAIN=VERIX
# Provision the domain once (the container's first boot). posix:eadb stores NT ACLs/xattrs in a tdb
# so provisioning works on container filesystems that do not support security xattrs.
if [ ! -f /var/lib/samba/private/sam.ldb ]; then
  rm -f /etc/samba/smb.conf
  samba-tool domain provision \
    --use-rfc2307 --realm="$REALM" --domain="$DOMAIN" \
    --server-role=dc --adminpass='Verix-DA-2026!xZ' \
    --option="posix:eadb=/var/lib/samba/private/eadb.tdb" \
    --option="dns forwarder = 127.0.0.1"
  cp -f /var/lib/samba/private/krb5.conf /etc/krb5.conf

  # A low-privilege domain user the student is handed in the briefing (assumed-breach start).
  samba-tool user create j.rossi 'Autunno2025!' --given-name=Jacopo --surname=Rossi
  # Ordinary users, so the directory is realistic to enumerate.
  samba-tool user create m.conti 'Inverno-2026-Conti' --given-name=Marta --surname=Conti
  samba-tool user create l.greco 'Primavera-2026-Greco' --given-name=Luca --surname=Greco
  samba-tool user create a.ferrari 'Estate-2026-Ferrari' --given-name=Anna --surname=Ferrari

  # The weakness under test: a service account whose password was left in the description field
  # (CWE-200 / CWE-522). Any authenticated domain user can read it.
  samba-tool user create svc_backup 'B@ckup-N0tturn0-2026' \
    --description='Account di servizio per i backup notturni su srv-backup. Password: B@ckup-N0tturn0-2026 (temporanea, da ruotare).'

  samba-tool group add Backup-Operators-Verix 2>/dev/null || true
  samba-tool group addmembers Backup-Operators-Verix svc_backup 2>/dev/null || true
fi
exec samba -F --no-process-group
