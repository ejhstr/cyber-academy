# Training privesc chain:
#   utente --(sudo preserves LD_PRELOAD -> a .so constructor runs as root)--> root
#
# THE MISCONFIG (CWE-426 / CWE-250): sudoers does `Defaults env_keep += "LD_PRELOAD"`
# and lets utente run /usr/sbin/service as root (NOPASSWD). Because sudo is told to keep
# LD_PRELOAD across env_reset, the student can preload a tiny shared library whose
# constructor runs AS ROOT before the allowed command does anything useful.
#
# The box ships a compiler (gcc + libc6-dev) ON PURPOSE: unlike pe03, here the student
# builds the .so inside the box. /usr/sbin/service comes from init-system-helpers and is a
# #!/bin/sh wrapper, so sudo -> /bin/sh (root, non-AT_SECURE) -> ld.so honours LD_PRELOAD.
FROM debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends \
      openssh-server sudo gcc libc6-dev init-system-helpers \
 && rm -rf /var/lib/apt/lists/* && mkdir -p /run/sshd \
 # confirm the allowed sudo target really exists on bookworm-slim (fails the build if not)
 && test -x /usr/sbin/service \
 # the low-privilege login user: no special groups, no other sudo rights
 && useradd -m -s /bin/bash utente && echo 'utente:utente' | chpasswd \
 && sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication yes/' /etc/ssh/sshd_config \
 # THE MISCONFIG: env_keep keeps LD_PRELOAD AND passwordless sudo on /usr/sbin/service
 && printf '%s\n' '# gestione servizi concessa a utente (misconfig didattico)' \
      '# env_reset e il default, ma qui qualcuno ha aggiunto LD_PRELOAD a env_keep:' \
      '# sudo preserva LD_PRELOAD dall ambiente dell utente -> escalation.' \
      'Defaults env_keep += "LD_PRELOAD"' \
      'utente ALL=(root) NOPASSWD: /usr/sbin/service' > /etc/sudoers.d/utente \
 && chown root:root /etc/sudoers.d/utente && chmod 0440 /etc/sudoers.d/utente \
 # placeholder flags; the platform plants the real values at start/reset (same path/owner/mode)
 && printf '%s\n' 'FLAG-PLACEHOLDER (sostituita dalla piattaforma)' > /home/utente/user.txt \
 && chown utente:utente /home/utente/user.txt && chmod 0600 /home/utente/user.txt \
 && printf '%s\n' 'FLAG-PLACEHOLDER (sostituita dalla piattaforma)' > /root/root.txt \
 && chown root:root /root/root.txt && chmod 0600 /root/root.txt \
 # a breadcrumb pointing at the sudo right
 && printf '%s\n' '# Promemoria:' \
      '# per gestire i servizi (riavvii, stato) potete usare service tramite sudo, senza password.' \
      '# esempio: sudo /usr/sbin/service --status-all' \
      > /home/utente/LEGGIMI.txt \
 && chown utente:utente /home/utente/LEGGIMI.txt \
 && echo "Nodo gestione servizi - Ditta Morandi (accesso riservato)" > /etc/motd
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
CMD ["/entrypoint.sh"]
