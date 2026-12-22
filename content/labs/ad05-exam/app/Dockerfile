FROM debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979
ENV DEBIAN_FRONTEND=noninteractive
# ad05 - application server (srv-app, corp 10.66.105.20). Foothold: svc_deploy reuses the password
# leaked by the deploy script on the share. Loot: a sync script holds adm_backup's password in
# cleartext (CWE-522), enabling lateral movement to the admin jump box srv-adm.
RUN apt-get update \
 && apt-get install -y --no-install-recommends openssh-server ca-certificates \
 && rm -rf /var/lib/apt/lists/* \
 && mkdir -p /run/sshd /opt/deploy \
 && ssh-keygen -A \
 && sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication yes/' /etc/ssh/sshd_config \
 && sed -i 's/^#\?PermitRootLogin.*/PermitRootLogin no/' /etc/ssh/sshd_config \
 && printf 'LogLevel VERBOSE\nMaxAuthTries 5\n' >> /etc/ssh/sshd_config \
 && useradd -m -s /bin/bash -c "Deploy service" svc_deploy \
 && echo 'svc_deploy:Depl0y-Verix-2026' | chpasswd \
 && printf '%s\n' \
    '#!/bin/bash' \
    '# Sync dei backup verso il jump box amministrativo srv-adm (cron, come svc_deploy)' \
    'ADM_USER=adm_backup' \
    'ADM_PASS=B@ckup-Adm-2026   # TODO: spostare in un vault, non lasciare qui' \
    'sshpass -p "$ADM_PASS" ssh "$ADM_USER@srv-adm" "rsync -a /opt/app/backups/ /srv/backups/"' \
    > /opt/deploy/backup-sync.sh \
 && chmod 644 /opt/deploy/backup-sync.sh \
 && echo "srv-app.verix.local - applicativo (accesso riservato)" > /etc/motd
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
CMD ["/entrypoint.sh"]
