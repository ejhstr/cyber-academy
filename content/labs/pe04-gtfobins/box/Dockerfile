# Training privesc chain:
#   utente --(passwordless sudo on /usr/bin/find -> GTFOBins '-exec' shell escape)--> root
#
# sudo runs find DIRECTLY as root, so the -exec command runs as root with no SUID
# privilege-drop pitfall: the escape is deterministic and scriptable.
FROM debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends \
      openssh-server sudo findutils \
 && rm -rf /var/lib/apt/lists/* && mkdir -p /run/sshd \
 # the low-privilege login user: no special groups
 && useradd -m -s /bin/bash utente && echo 'utente:utente' | chpasswd \
 && sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication yes/' /etc/ssh/sshd_config \
 # THE MISCONFIG: passwordless sudo on a single binary GTFOBins can escape (find -exec)
 && printf '%s\n' '# inventario file di sistema concesso a utente (misconfig)' \
      'utente ALL=(root) NOPASSWD: /usr/bin/find' > /etc/sudoers.d/utente \
 && chown root:root /etc/sudoers.d/utente && chmod 0440 /etc/sudoers.d/utente \
 # placeholder flags; the platform plants the real values at start/reset (same path/owner/mode)
 && printf '%s\n' 'FLAG-PLACEHOLDER (sostituita dalla piattaforma)' > /home/utente/user.txt \
 && chown utente:utente /home/utente/user.txt && chmod 0600 /home/utente/user.txt \
 && printf '%s\n' 'FLAG-PLACEHOLDER (sostituita dalla piattaforma)' > /root/root.txt \
 && chown root:root /root/root.txt && chmod 0600 /root/root.txt \
 # a breadcrumb pointing at the sudo right
 && printf '%s\n' '# Promemoria:' \
      '# per inventariare i file di sistema potete usare find tramite sudo, senza password.' \
      '# esempio: sudo find /var/log -name "*.log"' \
      > /home/utente/LEGGIMI.txt \
 && chown utente:utente /home/utente/LEGGIMI.txt \
 && echo "Archivio documentale - Ditta Morandi (accesso riservato)" > /etc/motd
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
CMD ["/entrypoint.sh"]
