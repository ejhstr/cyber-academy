FROM debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends openssh-server cron tar gzip \
 && rm -rf /var/lib/apt/lists/* && mkdir -p /run/sshd /opt/backup /var/backups/gestionale \
 && useradd -m -s /bin/bash -c "Account gestionale" officina && echo 'officina:Rossi_2019!' | chpasswd \
 && useradd -m -s /bin/bash -c "Paolo Rossi" paolo && echo "paolo:$(head -c 18 /dev/urandom | base64)" | chpasswd \
 && sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication yes/' /etc/ssh/sshd_config \
 && printf 'LogLevel VERBOSE\nMaxAuthTries 4\n' >> /etc/ssh/sshd_config \
 && echo "Gestionale Officina Rossi - accesso riservato al personale" > /etc/motd \
 && mkdir -p /home/officina/fatture && echo "Fattura 2025/118 - Bianchi Luca - tagliando" > /home/officina/fatture/2025-118.txt \
 && chown -R officina: /home/officina/fatture
COPY backup.sh /opt/backup/backup.sh
COPY crontab /etc/cron.d/backup-gestionale
COPY entrypoint.sh /entrypoint.sh
# the misconfiguration under test: root runs a script the officina group can edit
RUN chown root:officina /opt/backup/backup.sh && chmod 0775 /opt/backup/backup.sh \
 && chmod 0644 /etc/cron.d/backup-gestionale && chmod +x /entrypoint.sh
CMD ["/entrypoint.sh"]
