FROM debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c
ENV DEBIAN_FRONTEND=noninteractive
# Blue-team WEB-LOG ANALYSIS lab: a FORENSIC COPY of a web server (web-shop) whose
# IDS flagged a scan + anomalous downloads overnight. The attack class is a
# PATH TRAVERSAL / LFI (CWE-22) against a file-download feature. Nothing here
# attacks anything: the box only runs sshd so an analyst (analyst/analyst) can log
# in and TRIAGE the evidence - read the single access log, rank the IPs, spot the
# scanner User-Agent, find the malicious 200 that returned a large body, and recover
# the planted flags. No web server, no PHP, no database and no cron are started:
# every item is INERT EVIDENCE. All processing is coreutils-only
# (grep/awk/sort/uniq/cut/wc) - there is deliberately NO python here.
RUN apt-get update && apt-get install -y --no-install-recommends \
      openssh-server sudo procps coreutils less grep gawk findutils \
 && rm -rf /var/lib/apt/lists/* && mkdir -p /run/sshd && ssh-keygen -A \
 && sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication yes/' /etc/ssh/sshd_config \
 && sed -i 's/^#\?PermitRootLogin.*/PermitRootLogin no/' /etc/ssh/sshd_config \
 # --- the analyst account (adm = read logs/evidence; sudo for the flags)
 && useradd -m -u 1001 -s /bin/bash -G adm,sudo analyst && echo 'analyst:analyst' | chpasswd \
 && echo 'analyst ALL=(ALL) NOPASSWD:ALL' > /etc/sudoers.d/analyst && chmod 0440 /etc/sudoers.d/analyst
COPY seed/ /seed/
RUN set -e; \
    # --- the single incident log under review (readable by the adm group) ------
    mkdir -p /var/log/incident; \
    cp /seed/access.log /var/log/incident/access.log; \
    chown root:adm /var/log/incident/access.log; \
    chmod 0640     /var/log/incident/access.log; \
    chown root:adm /var/log/incident; chmod 0750 /var/log/incident; \
    # --- the evidence / analysis folder ----------------------------------------
    mkdir -p /var/evidence; \
    # analysis note that ties the IOCs together (adm-readable)
    cp /seed/analysis.txt /var/evidence/analysis.txt; \
    chown root:adm /var/evidence/analysis.txt; chmod 0640 /var/evidence/analysis.txt; \
    # FLAG (attacker): the confirmed attacker IP indicator. Placeholder here; the
    # platform plants the real value at start and re-applies owner/mode (root:root 0640).
    cp /seed/attacker-ip.txt /var/evidence/attacker-ip.txt; \
    chown root:root /var/evidence/attacker-ip.txt; chmod 0640 /var/evidence/attacker-ip.txt; \
    # FLAG (exfil): the exfiltration-proof token. Placeholder here.
    cp /seed/exfil-proof.txt /var/evidence/exfil-proof.txt; \
    chown root:root /var/evidence/exfil-proof.txt; chmod 0640 /var/evidence/exfil-proof.txt; \
    chown root:adm /var/evidence; chmod 0750 /var/evidence; \
    # --- the analyst's tasking briefing ----------------------------------------
    cp /seed/INCIDENT.txt /home/analyst/INCIDENT.txt; \
    chown analyst:analyst /home/analyst/INCIDENT.txt; chmod 0644 /home/analyst/INCIDENT.txt; \
    printf '%s\n' 'web-shop - COPIA FORENSE / FORENSIC COPY (caso INC-2026-1308). Accesso riservato al SOC.' > /etc/motd; \
    rm -rf /seed
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
CMD ["/entrypoint.sh"]
