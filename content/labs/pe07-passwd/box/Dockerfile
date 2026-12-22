# Training privesc chain:
#   utente --(world-writable /etc/passwd 0666 -> append a UID-0 account with a
#            known password hash -> su to it)--> root
#
# THE MISCONFIG: /etc/passwd is mode 0666 (world-writable), still owned by root.
# Any user can append a new line with uid 0 and a password hash they control; a
# non-'x' hash in field 2 of /etc/passwd is honoured by pam_unix, so `su` to that
# account yields a root shell. Classic "writable passwd" escalation (CWE-732).
#
# IMPORTANT: this image stays on debian:bookworm-slim on purpose. Its Python is
# 3.11, which still ships the `crypt` module the smoke test uses to verify, WITHOUT
# a tty, that the appended hash matches the known password (proving `su` would
# succeed). Do NOT bump to a newer base: Python 3.13 removed `crypt` and the
# verification one-liner would break. openssl is installed so the student can
# generate the hash with `openssl passwd -6`.
FROM debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends \
      openssh-server openssl python3 \
 && rm -rf /var/lib/apt/lists/* && mkdir -p /run/sshd \
 && ssh-keygen -A \
 # the low-privilege login user: no sudo, no special groups
 && useradd -m -s /bin/bash utente && echo 'utente:utente' | chpasswd \
 && sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication yes/' /etc/ssh/sshd_config \
 && sed -i 's/^#\?PermitRootLogin.*/PermitRootLogin no/' /etc/ssh/sshd_config \
 # placeholder flags; the platform plants the real values at start/reset (same path/owner/mode)
 && printf '%s\n' 'FLAG-PLACEHOLDER (sostituita dalla piattaforma)' > /home/utente/user.txt \
 && chown utente:utente /home/utente/user.txt && chmod 0600 /home/utente/user.txt \
 && printf '%s\n' 'FLAG-PLACEHOLDER (sostituita dalla piattaforma)' > /root/root.txt \
 && chown root:root /root/root.txt && chmod 0600 /root/root.txt \
 # a breadcrumb pointing at the file permissions
 && printf '%s\n' '# Promemoria:' \
      '# controllate i permessi dei file critici di sistema (es. /etc/passwd).' \
      '# una verifica rapida: ls -l /etc/passwd' \
      > /home/utente/LEGGIMI.txt \
 && chown utente:utente /home/utente/LEGGIMI.txt \
 && echo "Server gestionale - Ditta Morandi (accesso riservato)" > /etc/motd \
 # THE MISCONFIG (last, so useradd/chpasswd above ran on a normal file):
 # /etc/passwd left world-writable (0666), still root-owned.
 && chown root:root /etc/passwd && chmod 0666 /etc/passwd
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
CMD ["/entrypoint.sh"]
