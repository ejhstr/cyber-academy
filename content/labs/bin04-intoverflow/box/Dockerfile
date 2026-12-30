# Training binary-exploitation lab (integer overflow -> ret2win):
#   utente --(a SIGNED-int length defeats the "n <= 64" size check in
#             /usr/local/bin/vuln; a negative length, used as an unsigned size_t
#             by read(), overflows buf[64] and overwrites the saved return
#             address -> jumps to win(), which runs as root via the SUID bit and
#             prints /root/root.txt)--> root flag
#
# The box ships the toolchain on purpose: the student inspects the binary
# (nm/objdump), crafts the payload with python3's stdlib (struct) and, if they
# wish, recompiles vuln.c to study the integer bug and the fixes. One image,
# built on Debian.
FROM debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends \
      openssh-server gcc libc6-dev binutils file python3 \
 && rm -rf /var/lib/apt/lists/* && mkdir -p /run/sshd \
 # the low-privilege login user: no sudo, no special groups
 && useradd -m -s /bin/bash utente && echo 'utente:utente' | chpasswd \
 && sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication yes/' /etc/ssh/sshd_config \
 && sed -i 's/^#\?PermitRootLogin.*/PermitRootLogin no/' /etc/ssh/sshd_config \
 # placeholder flags; the platform plants the real values at start/reset (same path/owner/mode)
 && printf '%s\n' 'FLAG-PLACEHOLDER (sostituita dalla piattaforma)' > /home/utente/user.txt \
 && chown utente:utente /home/utente/user.txt && chmod 0600 /home/utente/user.txt \
 && printf '%s\n' 'FLAG-PLACEHOLDER (sostituita dalla piattaforma)' > /root/root.txt \
 && chown root:root /root/root.txt && chmod 0600 /root/root.txt \
 # a breadcrumb pointing at the vulnerable training binary
 && printf '%s\n' '# Promemoria:' \
      '# /usr/local/bin/vuln e'"'"' un esercizio: legge una LUNGHEZZA e poi dei dati,' \
      '# con un controllo di dimensione, e ha una funzione win() che non viene mai' \
      '# chiamata da sola. I sorgenti sono in /usr/local/src/vuln.c.' \
      > /home/utente/LEGGIMI.txt \
 && chown utente:utente /home/utente/LEGGIMI.txt \
 && echo "Nodo laboratorio binario - Ditta Morandi (accesso riservato)" > /etc/motd
# ship the source so the student can read/recompile it, then build the vulnerable
# binary WITHOUT modern protections so win() has a fixed address (deterministic).
COPY vuln.c /usr/local/src/vuln.c
RUN gcc -fno-stack-protector -no-pie -o /usr/local/bin/vuln /usr/local/src/vuln.c \
 && chown root:root /usr/local/src/vuln.c && chmod 0644 /usr/local/src/vuln.c \
 # the vulnerable binary is SUID root: owner root:root, mode 4755 (-rwsr-xr-x).
 # win() then reads the root-only flag with euid=root (no shell, no dash drop).
 && chown root:root /usr/local/bin/vuln && chmod 4755 /usr/local/bin/vuln
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
CMD ["/entrypoint.sh"]
