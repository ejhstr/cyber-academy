FROM debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979
ENV DEBIAN_FRONTEND=noninteractive
# ad04 - developer workstation (wks01, corp 10.66.104.20). Foothold: dgreco reuses the domain
# password for the local account. Loot: an automation inventory in dgreco's home holds the
# adm_infra password in cleartext (CWE-522), enabling lateral movement to srv-core.
RUN apt-get update \
 && apt-get install -y --no-install-recommends openssh-server ca-certificates \
 && rm -rf /var/lib/apt/lists/* \
 && mkdir -p /run/sshd \
 && ssh-keygen -A \
 && sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication yes/' /etc/ssh/sshd_config \
 && sed -i 's/^#\?PermitRootLogin.*/PermitRootLogin no/' /etc/ssh/sshd_config \
 && printf 'LogLevel VERBOSE\nMaxAuthTries 5\n' >> /etc/ssh/sshd_config \
 && useradd -m -s /bin/bash -c "Davide Greco (dev)" dgreco \
 && echo 'dgreco:Dev-2026-Greco!' | chpasswd \
 && mkdir -p /home/dgreco/.ansible \
 && printf '%s\n' \
    '# Inventario automazione infra - deploy notturni (team Infra)' \
    '# NON committare: contiene credenziali' \
    'all:' \
    '  hosts:' \
    '    srv-core:' \
    '      ansible_host: 10.66.104.30' \
    '      ansible_user: adm_infra' \
    '      ansible_ssh_pass: Infra-C0re-2026' \
    > /home/dgreco/.ansible/infra.yml \
 && chown -R dgreco:dgreco /home/dgreco/.ansible \
 && chmod 600 /home/dgreco/.ansible/infra.yml \
 && echo "wks01.verix.local - postazione sviluppo" > /etc/motd
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
CMD ["/entrypoint.sh"]
