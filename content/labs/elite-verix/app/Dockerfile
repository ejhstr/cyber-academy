FROM debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979
ENV DEBIAN_FRONTEND=noninteractive
# Elite capstone - APP host (app-verix, corp 10.66.91.20). Reachable only by pivoting
# through the edge box. Foothold: svc over SSH with the CI password leaked on edge
# (credential reuse). Privesc: a root cron script writable by the svc group.
RUN apt-get update \
 && apt-get install -y --no-install-recommends python3 openssh-server cron ca-certificates \
 && rm -rf /var/lib/apt/lists/* \
 && mkdir -p /run/sshd /opt/maint \
 && ssh-keygen -A \
 && sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication yes/' /etc/ssh/sshd_config \
 && sed -i 's/^#\?PermitRootLogin.*/PermitRootLogin no/' /etc/ssh/sshd_config \
 && printf 'LogLevel VERBOSE\nMaxAuthTries 5\n' >> /etc/ssh/sshd_config \
 && useradd -m -s /bin/bash -c "Account servizio applicativo" svc \
 && echo 'svc:V3rix-Depl0y!' | chpasswd \
 && printf '%s\n' \
    'Manutenzione DB (db-verix 10.66.91.30)' \
    'Accesso: ssh dbadmin@10.66.91.30' \
    'Password dbadmin: V3rix-Depl0y!   (stessa del deploy, da cambiare)' \
    > /root/nota-db.txt \
 && chmod 600 /root/nota-db.txt \
 && echo "app-verix - intranet Verix (accesso riservato)" > /etc/motd
COPY site/index.html /srv/www/index.html
COPY rotate.sh /opt/maint/rotate.sh
COPY crontab /etc/cron.d/verix-maint
COPY entrypoint.sh /entrypoint.sh
# the privesc under test: root runs rotate.sh every minute, and the svc group can edit it
RUN chown root:svc /opt/maint/rotate.sh \
 && chmod 0775 /opt/maint/rotate.sh \
 && chmod 0644 /etc/cron.d/verix-maint \
 && chmod +x /entrypoint.sh
CMD ["/entrypoint.sh"]
