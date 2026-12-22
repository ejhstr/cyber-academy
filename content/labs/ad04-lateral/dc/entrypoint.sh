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

  # the developer account the student is given (assumed breach of a dev's workstation)
  samba-tool user create dgreco 'Dev-2026-Greco!' --given-name=Davide --surname=Greco
  # the privileged infra account the student must reach by moving laterally
  samba-tool user create adm_infra 'Infra-C0re-2026' --given-name=Infra --surname=Admin
  # ordinary accounts for a realistic directory
  samba-tool user create pbianchi 'Qx7!bianchi-2026' --given-name=Paola --surname=Bianchi
  samba-tool user create mlombardi 'Zc4@lombardi-2026' --given-name=Marco --surname=Lombardi

  # groups that tell the recon story: dgreco can reach the dev workstation; adm_infra owns srv-core
  samba-tool group add Remote-Dev 2>/dev/null || true
  samba-tool group add Infra-Admins 2>/dev/null || true
  samba-tool group addmembers Remote-Dev dgreco 2>/dev/null || true
  samba-tool group addmembers Infra-Admins adm_infra 2>/dev/null || true
fi
exec samba -F --no-process-group
