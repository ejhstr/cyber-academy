FROM debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979
ENV DEBIAN_FRONTEND=noninteractive
# Elite capstone - EDGE host (www-verix). Public site on :80 + SSH on :22, dual-homed
# (dmz 10.66.90.10 + corp 10.66.91.10): it is the only way into the internal network.
# Entry weakness: a deploy SSH private key is left world-readable under /backup/ on the
# public site. Retrieving it gives a foothold as 'deploy', whose notes point inward.
RUN apt-get update \
 && apt-get install -y --no-install-recommends python3 iproute2 openssh-server ca-certificates \
 && rm -rf /var/lib/apt/lists/* \
 && mkdir -p /run/sshd \
 && ssh-keygen -A \
 && sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication no/' /etc/ssh/sshd_config \
 && sed -i 's/^#\?PermitRootLogin.*/PermitRootLogin no/' /etc/ssh/sshd_config \
 && printf 'AllowTcpForwarding yes\nLogLevel VERBOSE\n' >> /etc/ssh/sshd_config \
 && useradd -m -s /bin/bash -c "Deploy / CI" deploy \
 && ssh-keygen -t ed25519 -N '' -C deploy@www-verix -f /tmp/k >/dev/null \
 && install -d -m 700 -o deploy -g deploy /home/deploy/.ssh \
 && install -m 600 -o deploy -g deploy /tmp/k.pub /home/deploy/.ssh/authorized_keys \
 && install -d -m 755 /srv/www/backup \
 && install -m 644 /tmp/k /srv/www/backup/deploy_ed25519 \
 && install -m 644 /tmp/k.pub /srv/www/backup/deploy_ed25519.pub \
 && rm -f /tmp/k /tmp/k.pub \
 && install -d -m 750 -o deploy -g deploy /home/deploy/infra \
 && printf '%s\n' \
    'Rete interna Verix (corp): 10.66.91.0/24' \
    '  app-verix   10.66.91.20   intranet + SSH   (account servizio: svc)' \
    '  db-verix    10.66.91.30   solo SSH interno' \
    '' \
    'Il deploy verso app-verix usa l account di servizio svc.' \
    'Password CI attuale (da ruotare!): V3rix-Depl0y!' \
    > /home/deploy/infra/rete.txt \
 && chown deploy:deploy /home/deploy/infra/rete.txt \
 && chmod 640 /home/deploy/infra/rete.txt
COPY site/index.html /srv/www/index.html
COPY site/robots.txt /srv/www/robots.txt
COPY site/backup/README.txt /srv/www/backup/README.txt
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
CMD ["/entrypoint.sh"]
