# Debian (glibc) instead of Alpine: musl's resolver fails behind Tailscale MagicDNS during builds.
FROM debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends openssh-server busybox \
 && rm -rf /var/lib/apt/lists/* \
 && mkdir -p /run/sshd \
 && useradd -m -s /bin/bash -c "Marco Ferri" marco \
 && echo 'marco:Primavera2026!' | chpasswd \
 && sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication yes/' /etc/ssh/sshd_config \
 && printf 'LogLevel VERBOSE\nMaxAuthTries 4\nLoginGraceTime 30\n' >> /etc/ssh/sshd_config \
 && echo "Lumen Grafica - server di sviluppo. Accesso riservato." > /etc/motd
COPY www /var/www
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
EXPOSE 22 80
CMD ["/entrypoint.sh"]
