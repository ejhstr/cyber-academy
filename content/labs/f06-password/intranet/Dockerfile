FROM debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979
ENV DEBIAN_FRONTEND=noninteractive
# sferri reuses the web-app password for SSH; amministratore has a weak password, and a
# world-readable copy of /etc/shadow sits in /var/backups (sha512crypt on purpose: crackable)
RUN apt-get update && apt-get install -y --no-install-recommends openssh-server busybox \
 && rm -rf /var/lib/apt/lists/* && mkdir -p /run/sshd \
 && useradd -m -s /bin/bash -c "Sara Ferri" sferri && echo 'sferri:ferrari' | chpasswd -c SHA512 \
 && useradd -m -s /bin/bash -c "Amministratore di sistema" amministratore && echo 'amministratore:juventus' | chpasswd -c SHA512 \
 && useradd -m -s /bin/bash -c "Marco Rossi" mrossi && echo "mrossi:$(head -c 18 /dev/urandom | base64)" | chpasswd \
 && sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication yes/' /etc/ssh/sshd_config \
 && mkdir -p /var/backups && cp /etc/shadow /var/backups/shadow.bak && chmod 0644 /var/backups/shadow.bak \
 && echo "Studio Ferri Assicurazioni - intranet (accesso riservato ai dipendenti)" > /etc/motd
COPY www /var/www
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
CMD ["/entrypoint.sh"]
