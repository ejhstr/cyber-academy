FROM debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c
ENV DEBIAN_FRONTEND=noninteractive
# Blue-team INCIDENT RESPONSE lab: a FORENSIC COPY of a Drupal web server (web-edge)
# breached via CVE-2026-132165 (Drupal core, CWE-306 Missing Authentication for a
# Critical Function; advisory SA-CORE-2026-017; CISA KEV, exploited in the wild).
# Nothing here attacks anything: the box only runs sshd so an incident-response
# analyst (analyst/analyst) can log in and TRIAGE the evidence - read the logs,
# identify the exploited CVE, extract the IOCs and recover the planted flags. No
# web server, no PHP, no Drupal, no database and no cron are started: every item
# left by the attacker is INERT EVIDENCE. All processing is coreutils-only
# (grep/awk/sed/sort/uniq/cut/base64) - there is deliberately no python here.
RUN apt-get update && apt-get install -y --no-install-recommends \
      openssh-server sudo procps coreutils less grep gawk findutils \
 && rm -rf /var/lib/apt/lists/* && mkdir -p /run/sshd && ssh-keygen -A \
 && sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication yes/' /etc/ssh/sshd_config \
 && sed -i 's/^#\?PermitRootLogin.*/PermitRootLogin no/' /etc/ssh/sshd_config \
 # --- the incident-response analyst account (adm = read logs/evidence; sudo for the flags)
 && useradd -m -u 1001 -s /bin/bash -G adm,sudo analyst && echo 'analyst:analyst' | chpasswd \
 && echo 'analyst ALL=(ALL) NOPASSWD:ALL' > /etc/sudoers.d/analyst && chmod 0440 /etc/sudoers.d/analyst
COPY seed/ /seed/
RUN set -e; \
    # --- incident logs under review (readable by the adm group) ---------------
    mkdir -p /var/log/incident; \
    cp /seed/access.log   /var/log/incident/access.log; \
    cp /seed/watchdog.log /var/log/incident/watchdog.log; \
    chown root:adm /var/log/incident/access.log /var/log/incident/watchdog.log; \
    chmod 0640     /var/log/incident/access.log /var/log/incident/watchdog.log; \
    chown root:adm /var/log/incident; chmod 0750 /var/log/incident; \
    # --- the evidence / analysis folder ---------------------------------------
    mkdir -p /var/evidence; \
    # analysis note that NAMES the root cause (adm-readable; ties the IOCs together)
    cp /seed/analysis.txt /var/evidence/analysis.txt; \
    chown root:adm /var/evidence/analysis.txt; chmod 0640 /var/evidence/analysis.txt; \
    # FLAG (indicator): the recovered key indicator. Placeholder here; the platform
    # plants the real value at start and re-applies owner/mode (root:root 0640).
    cp /seed/ioc.txt /var/evidence/ioc.txt; \
    chown root:root /var/evidence/ioc.txt; chmod 0640 /var/evidence/ioc.txt; \
    # FLAG (rootcause): a token tied to the CVE/root-cause analysis. Placeholder here.
    cp /seed/rootcause.txt /var/evidence/rootcause.txt; \
    chown root:root /var/evidence/rootcause.txt; chmod 0640 /var/evidence/rootcause.txt; \
    chown root:adm /var/evidence; chmod 0750 /var/evidence; \
    # --- the analyst's tasking briefing ---------------------------------------
    cp /seed/INCIDENT.txt /home/analyst/INCIDENT.txt; \
    chown analyst:analyst /home/analyst/INCIDENT.txt; chmod 0644 /home/analyst/INCIDENT.txt; \
    printf '%s\n' 'web-edge - COPIA FORENSE / FORENSIC COPY (caso INC-2026-1251). Accesso riservato al SOC.' > /etc/motd; \
    rm -rf /seed
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
CMD ["/entrypoint.sh"]
