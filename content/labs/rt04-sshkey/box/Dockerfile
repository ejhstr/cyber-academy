FROM debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c
ENV DEBIAN_FRONTEND=noninteractive
# Red Team path - lateral movement via an EXPOSED SSH PRIVATE KEY
# (CWE-522 insufficiently protected credentials / CWE-312 cleartext storage).
#   HTTP (:80) serves a careless "backup" directory that contains a
#   passphrase-less SSH private key (/backup/id_rsa) for the user dbadmin.
#   SSH (:22) accepts that key: download it, chmod 600, ssh -i id_rsa dbadmin@box.
# One host, two services (python http.server for the web, OpenSSH for the login).
#
# This image stays on debian:bookworm-slim on purpose (house rule, never Alpine).
#
# The keypair is GENERATED AT BUILD TIME so the public key installed in
# dbadmin's authorized_keys ALWAYS matches the private key served over HTTP.
# The private key is passphrase-less (-N '') and in classic PEM form so it begins
# with "-----BEGIN RSA PRIVATE KEY-----".
RUN apt-get update && apt-get install -y --no-install-recommends \
      openssh-server python3 ca-certificates \
 && rm -rf /var/lib/apt/lists/* && mkdir -p /run/sshd \
 && ssh-keygen -A \
 # key-only login: no passwords over SSH, no root login, pubkey auth on.
 && sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication no/' /etc/ssh/sshd_config \
 && sed -i 's/^#\?PubkeyAuthentication.*/PubkeyAuthentication yes/' /etc/ssh/sshd_config \
 && sed -i 's/^#\?PermitRootLogin.*/PermitRootLogin no/' /etc/ssh/sshd_config \
 # the database admin account whose private key leaked in the web backup.
 && useradd -m -s /bin/bash -c "Database Administrator" dbadmin \
 # give it a random password so the shadow entry is unlocked for PAM's account
 # check; it can never be used to log in because PasswordAuthentication is off.
 && echo "dbadmin:$(head -c 18 /dev/urandom | base64)" | chpasswd \
 # generate the FIXED-per-image keypair into dbadmin's .ssh, install the public
 # half as authorized_keys, then move the private half into the web backup dir.
 && mkdir -p /home/dbadmin/.ssh \
 && ssh-keygen -t rsa -b 3072 -m PEM -N '' -C 'dbadmin@dbhost backup key' \
      -f /home/dbadmin/.ssh/id_rsa \
 && cp /home/dbadmin/.ssh/id_rsa.pub /home/dbadmin/.ssh/authorized_keys \
 && mkdir -p /srv/www/backup \
 && cp /home/dbadmin/.ssh/id_rsa     /srv/www/backup/id_rsa \
 && cp /home/dbadmin/.ssh/id_rsa.pub /srv/www/backup/id_rsa.pub \
 # the private key must NOT stay in dbadmin's home: only the authorized_keys
 # (public) belongs there. The leak is the copy that ended up under the webroot.
 && rm -f /home/dbadmin/.ssh/id_rsa /home/dbadmin/.ssh/id_rsa.pub \
 && chown -R dbadmin:dbadmin /home/dbadmin/.ssh \
 && chmod 700 /home/dbadmin/.ssh \
 && chmod 600 /home/dbadmin/.ssh/authorized_keys \
 # the flag lives in dbadmin's home: readable once you log in with the key.
 # The lab manager re-plants it at start/reset; this is only a placeholder so the
 # path/owner/mode exist in the image.
 && printf '%s\n' 'ACADEMY{placeholder-rt04-sshkey}' > /home/dbadmin/flag.txt \
 && chown dbadmin:dbadmin /home/dbadmin/flag.txt && chmod 0640 /home/dbadmin/flag.txt \
 && echo "dbhost - server Meridian Data (accesso autorizzato ai soli test)" > /etc/motd
# the small company website (+ the careless backup dir) served on :80
COPY web/ /srv/www/
# world-readable on purpose: the leaked key is exposed exactly as a careless
# backup would leave it (that is the whole point of the lab).
RUN chown -R root:root /srv/www && chmod -R a+rX /srv/www
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
CMD ["/entrypoint.sh"]
