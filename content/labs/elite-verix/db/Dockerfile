FROM debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979
ENV DEBIAN_FRONTEND=noninteractive
# Elite capstone - DB host (db-verix, corp 10.66.91.30), the crown jewel. Internal-only.
# Foothold: dbadmin over SSH with the password reused from the app server.
# Privesc: a passwordless sudo rule on a shell-spawning binary (GTFOBins: env).
RUN apt-get update \
 && apt-get install -y --no-install-recommends openssh-server sudo ca-certificates \
 && rm -rf /var/lib/apt/lists/* \
 && mkdir -p /run/sshd \
 && ssh-keygen -A \
 && sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication yes/' /etc/ssh/sshd_config \
 && sed -i 's/^#\?PermitRootLogin.*/PermitRootLogin no/' /etc/ssh/sshd_config \
 && printf 'LogLevel VERBOSE\n' >> /etc/ssh/sshd_config \
 && useradd -m -s /bin/bash -c "Amministratore database" dbadmin \
 && echo 'dbadmin:V3rix-Depl0y!' | chpasswd \
 && echo 'dbadmin ALL=(root) NOPASSWD: /usr/bin/env' > /etc/sudoers.d/dbadmin \
 && chmod 0440 /etc/sudoers.d/dbadmin \
 && mkdir -p /var/lib/verixdb \
 && printf '%s\n' 'spedizioni  182334 righe' 'clienti      4120 righe' 'fatture     29887 righe' > /var/lib/verixdb/TABLES.txt \
 && echo "db-verix - database di produzione Verix (accesso riservato)" > /etc/motd
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
CMD ["/entrypoint.sh"]
