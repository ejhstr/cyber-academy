FROM debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979
ENV DEBIAN_FRONTEND=noninteractive
# Blue-team incident-response lab: a FORENSIC COPY of a web server that was
# compromised. Nothing here attacks anything. The box only runs sshd so a SOC
# analyst (soc/soc) can log in and investigate. The malicious items are inert
# EVIDENCE: there is no web server and no PHP runtime, and cron is NOT started.
RUN apt-get update && apt-get install -y --no-install-recommends \
      openssh-server sudo procps coreutils less grep gawk findutils \
 && rm -rf /var/lib/apt/lists/* && mkdir -p /run/sshd && ssh-keygen -A \
 && sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication yes/' /etc/ssh/sshd_config \
 && sed -i 's/^#\?PermitRootLogin.*/PermitRootLogin no/' /etc/ssh/sshd_config \
 # --- the SOC analyst account the student uses (adm = read logs; sudo for the rest)
 && useradd -m -s /bin/bash -G adm,sudo soc && echo 'soc:soc' | chpasswd \
 && echo 'soc ALL=(ALL) NOPASSWD:ALL' > /etc/sudoers.d/soc && chmod 0440 /etc/sudoers.d/soc \
 # --- service account the web app ran as
 && (id -u www-data >/dev/null 2>&1 || useradd -r -s /usr/sbin/nologin www-data) \
 # --- IOC: a backdoor account the attacker added with UID 0 (= root)
 && useradd -o -u 0 -g 0 -M -d /home/backupsvc -s /bin/bash backupsvc \
 && echo 'backupsvc:B4ckup!2026' | chpasswd && mkdir -p /home/backupsvc
COPY seed/ /seed/
RUN set -e; \
    # authentication + web logs (readable by the adm group)
    mkdir -p /var/log/nginx; \
    cp /seed/auth.log      /var/log/auth.log; \
    cp /seed/access.log    /var/log/nginx/access.log; \
    chown root:adm /var/log/auth.log /var/log/nginx/access.log; \
    chmod 0640     /var/log/auth.log /var/log/nginx/access.log; \
    # IOC: webshell dropped in the upload dir (inert evidence - nothing runs it here)
    mkdir -p /var/www/html/uploads; \
    cp /seed/img0x9.php /var/www/html/uploads/img0x9.php; \
    chown -R www-data:www-data /var/www/html; chmod 0644 /var/www/html/uploads/img0x9.php; \
    # IOC: rogue cron persistence (file only; the cron package/daemon is NOT installed)
    mkdir -p /etc/cron.d; \
    cp /seed/apache-maint /etc/cron.d/apache-maint; \
    chown root:root /etc/cron.d/apache-maint; chmod 0644 /etc/cron.d/apache-maint; \
    # IOC: attacker SSH key left in root's authorized_keys
    mkdir -p /root/.ssh; cp /seed/authorized_keys /root/.ssh/authorized_keys; \
    chown -R root:root /root/.ssh; chmod 0700 /root/.ssh; chmod 0600 /root/.ssh/authorized_keys; \
    # IOC: the backdoor account's shell history (the attacker's own commands)
    cp /seed/bash_history /home/backupsvc/.bash_history; \
    chown -R root:root /home/backupsvc; chmod 0700 /home/backupsvc; chmod 0600 /home/backupsvc/.bash_history; \
    # the SOC analyst's briefing
    cp /seed/INCIDENT.txt /home/soc/INCIDENT.txt; chown soc:soc /home/soc/INCIDENT.txt; chmod 0644 /home/soc/INCIDENT.txt; \
    printf '%s\n' 'WEB01 - COPIA FORENSE (caso INC-2026-1142). Accesso riservato al SOC.' > /etc/motd; \
    rm -rf /seed
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
CMD ["/entrypoint.sh"]
