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

  # Lockout disabled so the student can password-spray safely (a realistic lab choice; in the real
  # world spraying is slow and low-and-slow precisely to avoid lockouts).
  samba-tool domain passwordsettings set --account-lockout-threshold=0 >/dev/null 2>&1 || true

  # Most staff changed their password to something unique and strong.
  samba-tool user create gfontana 'Qx7!fontana-2026' --given-name=Giulia --surname=Fontana
  samba-tool user create rmarino  'Zc4@marino-2026'  --given-name=Roberto --surname=Marino
  samba-tool user create cdeluca  'Wp9#deluca-2026'  --given-name=Chiara --surname=DeLuca
  samba-tool user create pvilla   'Kt2$villa-2026'   --given-name=Paolo  --surname=Villa
  samba-tool user create sgallo   'Nd6%gallo-2026'   --given-name=Sara   --surname=Gallo
  samba-tool user create frizzo   'Hb3&rizzo-2026'   --given-name=Franco --surname=Rizzo

  # The weakness under test: one employee never changed the default onboarding password, which
  # follows the obvious Company+Year pattern. Password spraying finds it (CWE-521 weak password).
  samba-tool user create tesposito 'Verix2026!' --given-name=Teresa --surname=Esposito
fi
exec samba -F --no-process-group
