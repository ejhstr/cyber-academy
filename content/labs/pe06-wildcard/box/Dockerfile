# Training privesc chain:
#   utente --(root cron runs `tar czf ... *` in a user-writable dir -> wildcard/argument
#             injection via tar --checkpoint-action=exec)--> root
#
# The flaw is NOT a writable script (that is pe02) and NOT a bare-name command (that is pe03):
# here the backup script is root-owned and locked down, but it runs an UNQUOTED wildcard in a
# directory the unprivileged user can write to. Filenames crafted to look like tar options
# (`--checkpoint=1`, `--checkpoint-action=exec=sh runme.sh`) are expanded by the shell and
# interpreted by tar as arguments, so tar (running as root) executes the attacker's script.
FROM debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends \
      openssh-server cron tar gzip coreutils \
 && rm -rf /var/lib/apt/lists/* && mkdir -p /run/sshd \
 # the low-privilege login user: no sudo, no special groups
 && useradd -m -s /bin/bash utente && echo 'utente:utente' | chpasswd \
 && sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication yes/' /etc/ssh/sshd_config \
 # the shared/backup folder is WORLD-WRITABLE (sticky bit): any user can drop files here,
 # and this is exactly where root's backup job expands its unquoted wildcard.
 && mkdir -p /opt/share \
 && chown root:root /opt/share && chmod 1777 /opt/share \
 # some innocuous content so the first backups succeed and the folder looks "in use"
 && printf '%s\n' 'Report settimanale - bozza' > /opt/share/report.txt \
 && printf '%s\n' 'appunti vari' > /opt/share/note.txt \
 && chmod 0666 /opt/share/report.txt /opt/share/note.txt \
 # the backup script: root-owned and NOT writable by the user. The bug is the UNQUOTED `*`.
 && printf '%s\n' '#!/bin/sh' \
      '# Backup automatico della cartella condivisa (eseguito da root ogni minuto).' \
      '# NON modificare: percorso fisso nella pianificazione di sistema.' \
      'cd /opt/share && tar czf /opt/backup.tar.gz *' > /opt/backup.sh \
 && chown root:root /opt/backup.sh && chmod 0755 /opt/backup.sh \
 # the cron entry runs the backup as root every minute; the entry itself is locked down
 && printf '%s\n' '# backup automatico della cartella condivisa' \
      '* * * * * root /opt/backup.sh >/dev/null 2>&1' > /etc/cron.d/backup \
 && chown root:root /etc/cron.d/backup && chmod 0644 /etc/cron.d/backup \
 # placeholder flags; the platform plants the real values at start/reset (same path/owner/mode)
 && printf '%s\n' 'FLAG-PLACEHOLDER (sostituita dalla piattaforma)' > /home/utente/user.txt \
 && chown utente:utente /home/utente/user.txt && chmod 0600 /home/utente/user.txt \
 && printf '%s\n' 'FLAG-PLACEHOLDER (sostituita dalla piattaforma)' > /root/root.txt \
 && chown root:root /root/root.txt && chmod 0600 /root/root.txt \
 # a breadcrumb pointing at the automatic backup of the shared folder
 && printf '%s\n' '# Promemoria:' \
      '# la cartella /opt/share viene archiviata automaticamente ogni minuto (backup di sistema).' \
      '# potete lasciarci i file da conservare: ci pensa il backup pianificato.' \
      > /home/utente/LEGGIMI.txt \
 && chown utente:utente /home/utente/LEGGIMI.txt \
 && echo "Server di backup - Ditta Morandi (accesso riservato)" > /etc/motd
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
CMD ["/entrypoint.sh"]
