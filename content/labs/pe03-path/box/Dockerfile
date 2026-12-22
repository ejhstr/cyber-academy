# Training privesc chain:
#   utente --(SUID-root /usr/local/bin/sysreport calls 'tar' by bare name -> PATH hijack)--> root
#
# Build stage: compile the tiny vulnerable helper, so the runtime image ships no toolchain.
FROM debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c AS build
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends gcc libc6-dev \
 && rm -rf /var/lib/apt/lists/*
COPY sysreport.c /src/sysreport.c
# NOTE: left unstripped on purpose so `strings` reveals the bare-name 'tar' call.
RUN gcc -O2 -o /src/sysreport /src/sysreport.c

FROM debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends \
      openssh-server binutils tar gzip \
 && rm -rf /var/lib/apt/lists/* && mkdir -p /run/sshd \
 # the low-privilege login user: no sudo, no special groups
 && useradd -m -s /bin/bash utente && echo 'utente:utente' | chpasswd \
 && sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication yes/' /etc/ssh/sshd_config \
 # placeholder flags; the platform plants the real values at start/reset (same path/owner/mode)
 && printf '%s\n' 'FLAG-PLACEHOLDER (sostituita dalla piattaforma)' > /home/utente/user.txt \
 && chown utente:utente /home/utente/user.txt && chmod 0600 /home/utente/user.txt \
 && printf '%s\n' 'FLAG-PLACEHOLDER (sostituita dalla piattaforma)' > /root/root.txt \
 && chown root:root /root/root.txt && chmod 0600 /root/root.txt \
 # a breadcrumb pointing at the diagnostic tool
 && printf '%s\n' '# Promemoria:' \
      '# per una diagnostica rapida dell'"'"'host usate pure sysreport (/usr/local/bin/sysreport).' \
      '# lo lanciano anche i tecnici: raccoglie informazioni di sistema e le archivia.' \
      > /home/utente/LEGGIMI.txt \
 && chown utente:utente /home/utente/LEGGIMI.txt \
 && echo "Nodo di monitoraggio - Ditta Morandi (accesso riservato)" > /etc/motd
# the vulnerable SUID-root helper: owner root:root, mode 4755 (-rwsr-xr-x, SUID set)
COPY --from=build /src/sysreport /usr/local/bin/sysreport
RUN chown root:root /usr/local/bin/sysreport && chmod 4755 /usr/local/bin/sysreport
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
CMD ["/entrypoint.sh"]
