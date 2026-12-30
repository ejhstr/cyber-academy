# Training privesc chain:
#   utente --(/opt/capsh carries the cap_setuid+ep file capability -> setuid(0) -> root shell)--> root
#
# Build stage: compile the tiny helper, so the runtime image ships no toolchain.
FROM debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c AS build
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends gcc libc6-dev \
 && rm -rf /var/lib/apt/lists/*
COPY capsh.c /src/capsh.c
RUN gcc -O2 -o /src/capsh /src/capsh.c

FROM debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c
ENV DEBIAN_FRONTEND=noninteractive
# libcap2-bin provides setcap (build-time) and getcap (the student enumerates with it).
RUN apt-get update && apt-get install -y --no-install-recommends \
      openssh-server libcap2-bin \
 && rm -rf /var/lib/apt/lists/* && mkdir -p /run/sshd \
 # the low-privilege login user: no sudo, no special groups
 && useradd -m -s /bin/bash utente && echo 'utente:utente' | chpasswd \
 && sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication yes/' /etc/ssh/sshd_config \
 # getcap/setcap live in /usr/sbin, outside a normal user's PATH: add it so `getcap -r /` works as taught
 && printf '%s\n' '# getcap/setcap live in /usr/sbin' 'PATH="$PATH:/usr/sbin:/sbin"' > /etc/profile.d/10-sbin-path.sh \
 # placeholder flags; the platform plants the real values at start/reset (same path/owner/mode)
 && printf '%s\n' 'FLAG-PLACEHOLDER (sostituita dalla piattaforma)' > /home/utente/user.txt \
 && chown utente:utente /home/utente/user.txt && chmod 0600 /home/utente/user.txt \
 && printf '%s\n' 'FLAG-PLACEHOLDER (sostituita dalla piattaforma)' > /root/root.txt \
 && chown root:root /root/root.txt && chmod 0600 /root/root.txt \
 # a breadcrumb pointing at the admin helper
 && printf '%s\n' '# Promemoria:' \
      '# per i task di manutenzione che "devono girare come root" usate /opt/capsh.' \
      '# non e'"'"' SUID: gli e'"'"' stata assegnata una capability con setcap (piu'"'"' moderno...).' \
      > /home/utente/LEGGIMI.txt \
 && chown utente:utente /home/utente/LEGGIMI.txt \
 && echo "Nodo di manutenzione - Ditta Morandi (accesso riservato)" > /etc/motd
# the vulnerable helper: owner root:root, mode 0755 (NOT suid), carrying cap_setuid+ep
COPY --from=build /src/capsh /opt/capsh
RUN chown root:root /opt/capsh && chmod 0755 /opt/capsh \
 && setcap cap_setuid+ep /opt/capsh \
 && getcap /opt/capsh
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
CMD ["/entrypoint.sh"]
