FROM debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979
ENV DEBIAN_FRONTEND=noninteractive
# Training privesc chain:
#   operatore --(root cron runs a group-writable script every minute)--> root
RUN apt-get update && apt-get install -y --no-install-recommends \
      openssh-server sudo cron procps coreutils \
 && rm -rf /var/lib/apt/lists/* && mkdir -p /run/sshd \
 # the low-privilege user, member of a 'staff' group
 && groupadd staff2 \
 && useradd -m -s /bin/bash -G staff2 operatore && echo 'operatore:operatore' | chpasswd \
 && sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication yes/' /etc/ssh/sshd_config \
 # a maintenance script run by root every minute, but writable by group staff2 (misconfig)
 && mkdir -p /opt/manutenzione \
 && printf '%s\n' '#!/bin/sh' '# Pulizia automatica dei file temporanei (eseguita da root ogni minuto).' \
      '# NON spostare: il percorso e fisso nella pianificazione di sistema.' \
      'rm -f /tmp/*.tmp 2>/dev/null' > /opt/manutenzione/pulizia.sh \
 && chown root:staff2 /opt/manutenzione/pulizia.sh && chmod 0775 /opt/manutenzione/pulizia.sh \
 && chown root:staff2 /opt/manutenzione && chmod 0775 /opt/manutenzione \
 # the cron entry itself is locked down; only the script it calls is writable
 && printf '%s\n' '# pianificazione manutenzione' \
      '* * * * * root /opt/manutenzione/pulizia.sh >/dev/null 2>&1' > /etc/cron.d/manutenzione \
 && chown root:root /etc/cron.d/manutenzione && chmod 0644 /etc/cron.d/manutenzione \
 && printf '%s\n' '# Promemoria:' '# la pulizia dei /tmp e automatica (vedi /opt/manutenzione).' \
      '# Se serve aggiungere passaggi, modifica lo script: hai i permessi del gruppo staff2.' \
      > /home/operatore/LEGGIMI.txt \
 && chown operatore:operatore /home/operatore/LEGGIMI.txt \
 && echo "Postazione operatore - Ditta Morandi (accesso riservato)" > /etc/motd
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
CMD ["/entrypoint.sh"]
