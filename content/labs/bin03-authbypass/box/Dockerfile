# Training binary-exploitation lab (adjacent-variable overflow):
#   utente --(stack overflow in /usr/local/bin/vuln writes past the 32-byte name
#             buffer into the neighbouring 'authorized' flag -> the binary, SUID
#             root, opens and prints /root/root.txt)--> root flag
#
# This is the EASY sibling of bin01: no return-address hijack, no addresses to
# look up. You just overflow one buffer into the variable next to it. The box
# ships the toolchain so the student can read the source and, if they wish,
# recompile vuln.c to study the protections. One image, built on Debian.
FROM debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends \
      openssh-server gcc libc6-dev python3 \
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
      '# /usr/local/bin/vuln e'"'"' un esercizio: chiede un nome e decide se sei' \
      '# "autorizzato". I sorgenti sono in /usr/local/src/vuln.c: leggili.' \
      > /home/utente/LEGGIMI.txt \
 && chown utente:utente /home/utente/LEGGIMI.txt \
 && echo "Nodo laboratorio binario - Ditta Morandi (accesso riservato)" > /etc/motd
# ship the source so the student can read/recompile it, then build the vulnerable
# binary WITHOUT the stack protector (so the adjacent-variable overflow is not
# caught) -> the lesson is exactly that this protection matters.
COPY vuln.c /usr/local/src/vuln.c
RUN gcc -fno-stack-protector -o /usr/local/bin/vuln /usr/local/src/vuln.c \
 && chown root:root /usr/local/src/vuln.c && chmod 0644 /usr/local/src/vuln.c \
 # the vulnerable binary is SUID root: owner root:root, mode 4755 (-rwsr-xr-x).
 # It then reads the root-only flag with euid=root (no shell, no dash drop).
 && chown root:root /usr/local/bin/vuln && chmod 4755 /usr/local/bin/vuln
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
CMD ["/entrypoint.sh"]
