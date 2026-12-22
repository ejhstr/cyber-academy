FROM debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c
ENV DEBIAN_FRONTEND=noninteractive
# Blue-team LOG-ANALYSIS lab: a FORENSIC COPY of an internal application server
# (app-01) hit by an SSH BRUTE-FORCE (CWE-307, Improper Restriction of Excessive
# Authentication Attempts). Nothing here attacks anything: the box only runs sshd
# so a SOC analyst (analyst/analyst) can log in and TRIAGE the evidence - read
# /var/log/auth.log, rank the source IPs, find the single successful login and
# name the compromised account, then recover the planted flags. No application,
# no web server and no cron are started: every trace is INERT EVIDENCE. All
# processing is COREUTILS-ONLY (grep/awk/sort/uniq/wc/cut) - there is deliberately
# NO python here.
RUN apt-get update && apt-get install -y --no-install-recommends \
      openssh-server sudo procps coreutils less grep gawk findutils \
 && rm -rf /var/lib/apt/lists/* && mkdir -p /run/sshd && ssh-keygen -A \
 && sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication yes/' /etc/ssh/sshd_config \
 && sed -i 's/^#\?PermitRootLogin.*/PermitRootLogin no/' /etc/ssh/sshd_config \
 # --- the analyst account the student uses (adm = read logs/evidence; sudo for the flags)
 && useradd -m -u 1001 -s /bin/bash -G adm,sudo analyst && echo 'analyst:analyst' | chpasswd \
 && echo 'analyst ALL=(ALL) NOPASSWD:ALL' > /etc/sudoers.d/analyst && chmod 0440 /etc/sudoers.d/analyst
COPY seed/ /seed/
RUN set -e; \
    # --- authentication log under review (readable by the adm group) ----------
    cp /seed/auth.log /var/log/auth.log; \
    chown root:adm /var/log/auth.log; chmod 0640 /var/log/auth.log; \
    # --- the evidence / analysis folder ---------------------------------------
    mkdir -p /var/evidence; \
    # triage note that frames the alert (adm-readable; names the method, not the answers)
    cp /seed/analysis.txt /var/evidence/analysis.txt; \
    chown root:adm /var/evidence/analysis.txt; chmod 0640 /var/evidence/analysis.txt; \
    # FLAG (attacker): token for the confirmed brute-force source IP. Placeholder here;
    # the platform plants the real value at start and re-applies owner/mode (root:root 0640).
    cp /seed/attacker.txt /var/evidence/attacker.txt; \
    chown root:root /var/evidence/attacker.txt; chmod 0640 /var/evidence/attacker.txt; \
    # FLAG (compromise): token for the compromised account. Placeholder here.
    cp /seed/compromise.txt /var/evidence/compromise.txt; \
    chown root:root /var/evidence/compromise.txt; chmod 0640 /var/evidence/compromise.txt; \
    chown root:adm /var/evidence; chmod 0750 /var/evidence; \
    # --- the analyst's tasking briefing ---------------------------------------
    cp /seed/INCIDENT.txt /home/analyst/INCIDENT.txt; \
    chown analyst:analyst /home/analyst/INCIDENT.txt; chmod 0644 /home/analyst/INCIDENT.txt; \
    printf '%s\n' 'app-01 - COPIA FORENSE / FORENSIC COPY (caso INC-2026-1259). Accesso riservato al SOC.' > /etc/motd; \
    rm -rf /seed
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
CMD ["/entrypoint.sh"]
