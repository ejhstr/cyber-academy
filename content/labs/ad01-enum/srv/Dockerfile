FROM debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979
ENV DEBIAN_FRONTEND=noninteractive
# ad01 - backup server (srv-backup, corp 10.66.101.20). svc_backup's AD password is reused for a
# local account here (credential reuse): the student reads that password from the account's LDAP
# description on the DC, then logs in over SSH to collect the flag.
RUN apt-get update \
 && apt-get install -y --no-install-recommends openssh-server ca-certificates \
 && rm -rf /var/lib/apt/lists/* \
 && mkdir -p /run/sshd \
 && ssh-keygen -A \
 && sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication yes/' /etc/ssh/sshd_config \
 && sed -i 's/^#\?PermitRootLogin.*/PermitRootLogin no/' /etc/ssh/sshd_config \
 && printf 'LogLevel VERBOSE\nMaxAuthTries 5\n' >> /etc/ssh/sshd_config \
 && useradd -m -s /bin/bash -c "Backup notturni" svc_backup \
 && echo 'svc_backup:B@ckup-N0tturn0-2026' | chpasswd \
 && echo "srv-backup.verix.local - accesso riservato" > /etc/motd
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
CMD ["/entrypoint.sh"]
