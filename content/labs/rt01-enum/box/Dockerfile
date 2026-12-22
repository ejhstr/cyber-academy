FROM debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c
ENV DEBIAN_FRONTEND=noninteractive
# Red Team path - entry lab: classic enumeration -> credentialed foothold.
#   HTTP (:80) leaks an SSH password in an old config backup -> SSH (:22) as svc_deploy.
# One host, two services (python http.server for the web, OpenSSH for the login).
RUN apt-get update && apt-get install -y --no-install-recommends \
      openssh-server python3 ca-certificates \
 && rm -rf /var/lib/apt/lists/* && mkdir -p /run/sshd \
 && ssh-keygen -A \
 && sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication yes/' /etc/ssh/sshd_config \
 && sed -i 's/^#\?PermitRootLogin.*/PermitRootLogin no/' /etc/ssh/sshd_config \
 # service account whose password is leaked by the web backup (fixed lab value)
 && useradd -m -s /bin/bash -c "Deploy Service Account" svc_deploy \
 && echo 'svc_deploy:Depl0y-Lumen-2026-7fA3c9E2b1k!' | chpasswd \
 # a second local user so the box is not a single-account toy
 && useradd -m -s /bin/bash -c "Amministratore" admin \
 && echo "admin:$(head -c 18 /dev/urandom | base64)" | chpasswd \
 # the flag lives in svc_deploy's home: readable once you log in as svc_deploy.
 # The lab manager re-plants it at start/reset; this is only a placeholder so the
 # path/owner/mode exist in the image.
 && printf '%s\n' 'ACADEMY{placeholder-rt01-foothold}' > /home/svc_deploy/flag.txt \
 && chown svc_deploy:svc_deploy /home/svc_deploy/flag.txt && chmod 0640 /home/svc_deploy/flag.txt \
 && echo "recon.lumen.local - server pubblico Lumen Grafica (accesso autorizzato ai soli test)" > /etc/motd
# the small company website served by python http.server on :80
COPY web/ /srv/www/
RUN chown -R root:root /srv/www && chmod -R a+rX /srv/www
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
CMD ["/entrypoint.sh"]
