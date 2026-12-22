FROM debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c
ENV DEBIAN_FRONTEND=noninteractive
# Blue-team PHISHING TRIAGE lab: an archived copy of the mail gateway mailsec, with
# the stored mailbox of one user. Nothing here attacks anything and nothing is sent,
# opened or clicked. The box only runs sshd so an analyst (analyst/analyst) can log
# in and TRIAGE the mail: tell the phishing message apart from the legitimate ones,
# read the .eml headers, spot the look-alike sender, extract the malicious link and
# decode the base64 attachment to confirm the C2 URL. Links and attachments are
# INERT EVIDENCE: there is no mail server, no browser and nothing runs here.
RUN apt-get update && apt-get install -y --no-install-recommends \
      openssh-server sudo procps coreutils less grep gawk findutils \
 && rm -rf /var/lib/apt/lists/* && mkdir -p /run/sshd && ssh-keygen -A \
 && sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication yes/' /etc/ssh/sshd_config \
 && sed -i 's/^#\?PermitRootLogin.*/PermitRootLogin no/' /etc/ssh/sshd_config \
 # --- the triage analyst account the student uses (adm = read archived mail; sudo for the quarantine)
 && useradd -m -u 1001 -s /bin/bash -G adm,sudo analyst && echo 'analyst:analyst' | chpasswd \
 && echo 'analyst ALL=(ALL) NOPASSWD:ALL' > /etc/sudoers.d/analyst && chmod 0440 /etc/sudoers.d/analyst
COPY seed/ /seed/
RUN set -e; \
    # --- the archived mailbox under review (readable by the adm group) --------
    mkdir -p /var/mail/audit; \
    cp /seed/mail/*.eml /var/mail/audit/; \
    chown root:adm /var/mail/audit; chmod 0750 /var/mail/audit; \
    chown root:adm /var/mail/audit/*.eml; chmod 0640 /var/mail/audit/*.eml; \
    # --- the SOC quarantine folder -------------------------------------------
    mkdir -p /var/quarantine; \
    # quarantine notes (the triage summary that ties the IOCs together) - adm-readable
    cp /seed/analysis.txt /var/quarantine/analysis.txt; \
    chown root:adm /var/quarantine/analysis.txt; chmod 0640 /var/quarantine/analysis.txt; \
    # FLAG (attachment): the quarantined DECODED copy of the malicious attachment.
    # Placeholder here; the platform plants the real value at start and re-applies owner/mode.
    cp /seed/sample_decoded.txt /var/quarantine/sample_decoded.txt; \
    chown root:root /var/quarantine/sample_decoded.txt; chmod 0640 /var/quarantine/sample_decoded.txt; \
    # FLAG (sender): the extracted spoofed-sender analysis. Placeholder here; platform plants the value.
    cp /seed/headers.txt /var/quarantine/headers.txt; \
    chown root:root /var/quarantine/headers.txt; chmod 0640 /var/quarantine/headers.txt; \
    chown root:adm /var/quarantine; chmod 0750 /var/quarantine; \
    # --- the analyst's tasking briefing --------------------------------------
    cp /seed/PHISH.txt /home/analyst/PHISH.txt; \
    chown analyst:analyst /home/analyst/PHISH.txt; chmod 0644 /home/analyst/PHISH.txt; \
    printf '%s\n' 'mailsec - COPIA PER TRIAGE DI PHISHING (caso PHISH-2026-0042). Accesso riservato al SOC.' > /etc/motd; \
    rm -rf /seed
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
CMD ["/entrypoint.sh"]
