FROM debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c
ENV DEBIAN_FRONTEND=noninteractive
# Samba Active Directory domain controller for the AD path (verix.local).
# samba-dsdb-modules + samba-vfs-modules carry the ldb modules provisioning needs; they are only
# *recommended* by the samba package, so with --no-install-recommends they must be named here.
# The domain is provisioned at first start (see entrypoint.sh), not at build time.
RUN apt-get update \
 && apt-get install -y --no-install-recommends \
      samba samba-ad-provision samba-dsdb-modules samba-vfs-modules \
      smbclient krb5-user winbind libnss-winbind ldb-tools python3 procps \
 && rm -rf /var/lib/apt/lists/*
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
CMD ["/entrypoint.sh"]
