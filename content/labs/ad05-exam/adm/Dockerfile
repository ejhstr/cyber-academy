FROM debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979
ENV DEBIAN_FRONTEND=noninteractive
# ad05 - admin jump box (srv-adm, corp 10.66.105.30). Reached with the adm_backup credential looted
# from srv-app. Privesc to root: adm_backup has passwordless sudo on /usr/bin/find, a GTFOBins
# binary that can spawn a root shell (CWE-250 / CWE-269). The crown flag is /root/root.txt.
RUN apt-get update \
 && apt-get install -y --no-install-recommends openssh-server sudo ca-certificates \
 && rm -rf /var/lib/apt/lists/* \
 && mkdir -p /run/sshd \
 && ssh-keygen -A \
 && sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication yes/' /etc/ssh/sshd_config \
 && sed -i 's/^#\?PermitRootLogin.*/PermitRootLogin no/' /etc/ssh/sshd_config \
 && printf 'LogLevel VERBOSE\nMaxAuthTries 5\n' >> /etc/ssh/sshd_config \
 && useradd -m -s /bin/bash -c "Backup admin" adm_backup \
 && echo 'adm_backup:B@ckup-Adm-2026' | chpasswd \
 && echo 'adm_backup ALL=(root) NOPASSWD: /usr/bin/find' > /etc/sudoers.d/adm_backup \
 && chmod 440 /etc/sudoers.d/adm_backup \
 && echo "srv-adm.verix.local - jump box amministrativo (accesso riservato)" > /etc/motd
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
CMD ["/entrypoint.sh"]
