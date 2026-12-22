FROM debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c
ENV DEBIAN_FRONTEND=noninteractive
# Red Team pivot lab - JUMP host (dual-homed: edge/DMZ 10.66.71.10 + internal 10.66.72.10).
#   The attacker reaches this box over the edge network and logs in over SSH as
#   'operator' (fixed, documented lab password - the lesson is pivoting, not cracking).
#   From here the internal network 10.66.72.0/24 (and the target admin panel on
#   10.66.72.20:8080) becomes reachable, so this box is THE pivot.
# Only what this host needs: OpenSSH for the foothold + forwarding, python3 so the
# student can run requests from the pivot, iproute2 to see the two interfaces.
RUN apt-get update && apt-get install -y --no-install-recommends \
      openssh-server python3 iproute2 ca-certificates \
 && rm -rf /var/lib/apt/lists/* && mkdir -p /run/sshd \
 && ssh-keygen -A \
 && sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication yes/' /etc/ssh/sshd_config \
 && sed -i 's/^#\?PermitRootLogin.*/PermitRootLogin no/' /etc/ssh/sshd_config \
 # SSH port-forwarding must be allowed: the pivot (ssh -L / ssh -D) depends on it
 && sed -i 's/^#\?AllowTcpForwarding.*/AllowTcpForwarding yes/' /etc/ssh/sshd_config \
 # foothold account: fixed lab password, documented in the solution
 # the 'operator' group already exists as a system group in Debian; reuse it
 # (-g) instead of letting useradd fail trying to create a private group
 && useradd -m -s /bin/bash -g operator -c "Operatore / Operator" operator \
 && echo 'operator:Pivot-Lab-2026-op7K!' | chpasswd \
 # a second local user so the box is not a single-account toy
 && useradd -m -s /bin/bash -c "Amministratore" admin \
 && echo "admin:$(head -c 18 /dev/urandom | base64)" | chpasswd \
 && echo "jump.intranet.local - bastion/jump host (accesso autorizzato ai soli test)" > /etc/motd
# operations note left in operator's home: it points at the internal admin panel,
# so discovering the internal target from the pivot is deterministic.
COPY note.txt /home/operator/note.txt
RUN chown operator:operator /home/operator/note.txt && chmod 0644 /home/operator/note.txt
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
CMD ["/entrypoint.sh"]
