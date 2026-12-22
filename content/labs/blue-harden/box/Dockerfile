FROM debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c
ENV DEBIAN_FRONTEND=noninteractive
# Blue-team HARDENING AUDIT lab: a snapshot of srv-app, an application server a
# contractor set up in a hurry and handed over before go-live. Nothing here
# attacks anything. The box only runs sshd so an auditor (auditor/auditor) can
# log in and REVIEW the hardening: file permissions, the SSH config, accounts
# and privileges. The weaknesses are real misconfigurations left as inert state;
# two of them expose a secret the auditor can read WITHOUT sudo because the
# permissions are too open (world-readable) - that is precisely the bug.
RUN apt-get update && apt-get install -y --no-install-recommends \
      openssh-server sudo procps coreutils less grep gawk findutils \
 && rm -rf /var/lib/apt/lists/* && mkdir -p /run/sshd && ssh-keygen -A \
 # --- MISCONFIG: insecure SSH config - root login AND password auth both enabled
 && sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication yes/' /etc/ssh/sshd_config \
 && sed -i 's/^#\?PermitRootLogin.*/PermitRootLogin yes/' /etc/ssh/sshd_config \
 # --- the auditor account the student uses (adm = read logs; sudo for the rest)
 && useradd -m -u 1001 -s /bin/bash -G adm,sudo auditor && echo 'auditor:auditor' | chpasswd \
 && echo 'auditor ALL=(ALL) NOPASSWD:ALL' > /etc/sudoers.d/auditor && chmod 0440 /etc/sudoers.d/auditor \
 # --- the app's normal service account (owns the app; correctly has NO sudo)
 && useradd -m -u 1000 -s /bin/bash webapp \
 # --- MISCONFIG (excess privilege): a backup automation account wrongly added to the sudo group
 && useradd -r -s /usr/sbin/nologin -G sudo svc-backup \
 # --- MISCONFIG (excess privilege): an unnecessary SUID bit left on a non-essential binary
 && chmod u+s /usr/bin/find
COPY seed/ /seed/
RUN set -e; \
    # --- the application's config directory ----------------------------------
    mkdir -p /opt/app; chown root:root /opt/app; chmod 0755 /opt/app; \
    # MISCONFIG + FLAG (exposed): a secret (DB password / API key) in a WORLD-READABLE
    # config file (0644 - world-readable IS the bug). Placeholder here; the platform
    # plants the real value at start and re-applies owner/mode.
    cp /seed/config.ini /opt/app/config.ini; \
    chown root:root /opt/app/config.ini; chmod 0644 /opt/app/config.ini; \
    # --- backups -------------------------------------------------------------
    mkdir -p /var/backups; \
    # MISCONFIG + FLAG (hashleak): a WORLD-READABLE backup of the shadow hashes
    # (0644 - should be 0600 root:root). Placeholder here; the platform plants the value.
    cp /seed/shadow.bak /var/backups/shadow.bak; \
    chown root:root /var/backups/shadow.bak; chmod 0644 /var/backups/shadow.bak; \
    # --- the auditor's tasking briefing --------------------------------------
    cp /seed/AUDIT.txt /home/auditor/AUDIT.txt; \
    chown auditor:auditor /home/auditor/AUDIT.txt; chmod 0644 /home/auditor/AUDIT.txt; \
    printf '%s\n' 'srv-app - SNAPSHOT PER AUDIT DI HARDENING (incarico AUD-2026-0312). Accesso riservato al revisore.' > /etc/motd; \
    rm -rf /seed
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
CMD ["/entrypoint.sh"]
