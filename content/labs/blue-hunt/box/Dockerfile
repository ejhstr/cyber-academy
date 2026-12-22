FROM debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c
ENV DEBIAN_FRONTEND=noninteractive
# Blue-team THREAT HUNTING lab: a FORENSIC COPY of a compromised e-commerce web
# host (shop01). Nothing here attacks anything. The box only runs sshd so a
# threat hunter (hunter/hunter) can log in and investigate a quiet, multi-stage
# intrusion (brute force -> implant -> C2 beacon -> staged exfiltration).
# Every malicious item is INERT EVIDENCE: there is no web server, no PHP, no
# cron and systemd is NOT started - the implant and its timer never run.
RUN apt-get update && apt-get install -y --no-install-recommends \
      openssh-server sudo procps coreutils less grep gawk findutils \
 && rm -rf /var/lib/apt/lists/* && mkdir -p /run/sshd && ssh-keygen -A \
 && sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication yes/' /etc/ssh/sshd_config \
 && sed -i 's/^#\?PermitRootLogin.*/PermitRootLogin no/' /etc/ssh/sshd_config \
 # --- the threat-hunter account the student uses (adm = read logs; sudo for the rest)
 && useradd -m -u 1001 -s /bin/bash -G adm,sudo hunter && echo 'hunter:hunter' | chpasswd \
 && echo 'hunter ALL=(ALL) NOPASSWD:ALL' > /etc/sudoers.d/hunter && chmod 0440 /etc/sudoers.d/hunter \
 # --- a legitimate administrator (appears in the logs; account is locked in the copy)
 && useradd -m -u 1000 -s /bin/bash lrossi \
 # --- IOC: deploy service account whose weak password was brute-forced (foothold); left locked, in sudo (matches auth.log)
 && useradd -m -u 1002 -s /bin/bash -G sudo svc-deploy
COPY seed/ /seed/
RUN set -e; \
    # --- logs (readable by the adm group, like a real box) --------------------
    mkdir -p /var/log/nginx /var/log/proxy; \
    cp /seed/auth.log          /var/log/auth.log; \
    cp /seed/nginx-access.log  /var/log/nginx/access.log; \
    cp /seed/proxy-access.log  /var/log/proxy/access.log; \
    chown root:adm /var/log/auth.log /var/log/nginx/access.log /var/log/proxy/access.log; \
    chmod 0640     /var/log/auth.log /var/log/nginx/access.log /var/log/proxy/access.log; \
    # --- IOC: the beacon implant (embedded malicious code) --------------------
    cp /seed/sync-telemetry /usr/local/sbin/sync-telemetry; \
    chown root:root /usr/local/sbin/sync-telemetry; chmod 0755 /usr/local/sbin/sync-telemetry; \
    mkdir -p /etc/sync-telemetry; \
    cp /seed/agent.conf /etc/sync-telemetry/agent.conf; \
    chown root:root /etc/sync-telemetry/agent.conf; chmod 0644 /etc/sync-telemetry/agent.conf; \
    # FLAG (beacon): the implant's agent token. Placeholder here; the platform plants the value.
    cp /seed/agent.key /etc/sync-telemetry/agent.key; \
    chown root:root /etc/sync-telemetry/agent.key; chmod 0600 /etc/sync-telemetry/agent.key; \
    # --- IOC: persistence via a dropped systemd unit + timer (NOT started) ----
    mkdir -p /etc/systemd/system; \
    cp /seed/sync-telemetry.service /etc/systemd/system/sync-telemetry.service; \
    cp /seed/sync-telemetry.timer   /etc/systemd/system/sync-telemetry.timer; \
    chown root:root /etc/systemd/system/sync-telemetry.service /etc/systemd/system/sync-telemetry.timer; \
    chmod 0644      /etc/systemd/system/sync-telemetry.service /etc/systemd/system/sync-telemetry.timer; \
    # --- IOC: hidden staging dir with data prepared for exfiltration ----------
    mkdir -p /var/tmp/.sys-cache/.stage; \
    cp /seed/manifest.txt /var/tmp/.sys-cache/.stage/manifest.txt; \
    # FLAG (exfil): the staged-data note. Placeholder here; the platform plants the value.
    cp /seed/stage.dat /var/tmp/.sys-cache/.stage/stage.dat; \
    chown -R root:root /var/tmp/.sys-cache; \
    chmod 0700 /var/tmp/.sys-cache /var/tmp/.sys-cache/.stage; \
    chmod 0600 /var/tmp/.sys-cache/.stage/stage.dat /var/tmp/.sys-cache/.stage/manifest.txt; \
    # --- IOC: the foothold account's shell history (the attacker's breadcrumbs)
    cp /seed/bash_history /home/svc-deploy/.bash_history; \
    chown svc-deploy:svc-deploy /home/svc-deploy/.bash_history; chmod 0600 /home/svc-deploy/.bash_history; \
    chmod 0700 /home/svc-deploy; \
    # --- the hunter's tasking briefing ----------------------------------------
    cp /seed/HUNT.txt /home/hunter/HUNT.txt; chown hunter:hunter /home/hunter/HUNT.txt; chmod 0644 /home/hunter/HUNT.txt; \
    printf '%s\n' 'shop01 - COPIA FORENSE (caso INC-2026-1207). Accesso riservato al SOC / threat hunting.' > /etc/motd; \
    rm -rf /seed
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
CMD ["/entrypoint.sh"]
