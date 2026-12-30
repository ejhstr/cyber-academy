# Training binary-exploitation lab (ROP - return-oriented programming):
#   utente --(stack overflow in /usr/local/bin/vuln overwrites the saved return
#             address with a ROP chain -> "pop rdi; ret" gadget loads the magic
#             key into RDI, then calls print_flag(key); print_flag runs as root
#             via the SUID bit and, with the right key, prints /root/root.txt)-->
#             root flag
#
# Unlike plain ret2win, the target function print_flag() takes an ARGUMENT: the
# student must not only jump to it, but also control the first-argument register
# (RDI, SysV ABI) by chaining a "pop rdi; ret" gadget. NX is ON, so shellcode on
# the stack is impossible: code reuse (ROP) is forced.
#
# The box ships the toolchain on purpose: the student inspects the binary
# (nm/objdump), crafts the chain with python3's stdlib (struct) and, if they
# wish, recompiles vuln.c to study the protections. One image, built on Debian.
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
      '# /usr/local/bin/vuln e'"'"' un esercizio: legge dell'"'"'input e ha una funzione' \
      '# print_flag(chiave) che non viene mai chiamata da sola e pretende una chiave.' \
      '# I sorgenti sono in /usr/local/src/vuln.c.' \
      > /home/utente/LEGGIMI.txt \
 && chown utente:utente /home/utente/LEGGIMI.txt \
 && echo "Nodo laboratorio binario - Ditta Morandi (accesso riservato)" > /etc/motd
# ship the source so the student can read/recompile it, then build the vulnerable
# binary WITHOUT stack canary and WITHOUT PIE so print_flag() and the embedded
# "pop rdi; ret" gadget have FIXED addresses (deterministic). NX stays ON by
# default (non-executable stack): shellcode on the stack won't run -> ROP.
COPY vuln.c /usr/local/src/vuln.c
RUN gcc -fno-stack-protector -no-pie -o /usr/local/bin/vuln /usr/local/src/vuln.c \
 && chown root:root /usr/local/src/vuln.c && chmod 0644 /usr/local/src/vuln.c \
 # the vulnerable binary is SUID root: owner root:root, mode 4755 (-rwsr-xr-x).
 # print_flag() then reads the root-only flag with euid=root (no shell, no dash drop).
 && chown root:root /usr/local/bin/vuln && chmod 4755 /usr/local/bin/vuln
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
CMD ["/entrypoint.sh"]
