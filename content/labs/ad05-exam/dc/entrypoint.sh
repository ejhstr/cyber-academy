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

  # phished low-privilege domain user handed to the student in the briefing
  samba-tool user create s.ferrara 'Autunno2025!' --given-name=Sara --surname=Ferrara
  # service account whose password is leaked by the deploy script on the share
  samba-tool user create svc_deploy 'Depl0y-Verix-2026' --given-name=Deploy --surname=Service
  # privileged account reached by looting the app server
  samba-tool user create adm_backup 'B@ckup-Adm-2026' --given-name=Backup --surname=Admin
  # decoys
  samba-tool user create r.conti 'Qx7!conti-2026' --given-name=Rita --surname=Conti
  samba-tool user create g.neri  'Zc4@neri-2026'  --given-name=Gino --surname=Neri

  samba-tool group add Server-Admins 2>/dev/null || true
  samba-tool group addmembers Server-Admins adm_backup 2>/dev/null || true

  # Deploy share (readable by authenticated users) holding a deploy script with the svc_deploy
  # password in cleartext.
  mkdir -p /srv/deploy
  cat > /srv/deploy/deploy.sh <<'SCRIPT'
#!/bin/bash
# Deploy automatico dell'applicativo su srv-app - team DevOps Verix
# Gira ogni notte; usa l'account di servizio svc_deploy.
export SSHPASS='Depl0y-Verix-2026'
sshpass -e ssh svc_deploy@srv-app 'cd /opt/app && git pull && sudo systemctl restart app'
SCRIPT
  cat > /srv/deploy/README.txt <<'NOTE'
Script di deploy - team DevOps. Non modificare senza avvisare.
NOTE
  chmod -R a+r /srv/deploy

  cat >> /etc/samba/smb.conf <<'SMBCONF'

[Deploy]
   path = /srv/deploy
   read only = yes
   guest ok = no
   browseable = yes
SMBCONF
fi
exec samba -F --no-process-group
