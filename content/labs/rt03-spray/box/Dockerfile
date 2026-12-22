FROM debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c
ENV DEBIAN_FRONTEND=noninteractive
# Red Team path - password spraying lab (CWE-307 / CWE-521).
#   HTTP (:80) publishes the company staff page -> you derive the SSH usernames.
#   SSH (:22) exposes several real accounts; exactly ONE uses a common/weak
#   password. Spray ONE password across all users -> rlopez falls -> read the flag.
# One host, two services (python http.server for the staff page, OpenSSH for login).
#
# IMPORTANT: this image stays on debian:bookworm-slim on purpose. Its Python is 3.11,
# which still ships the `crypt` and `spwd` modules the smoke test uses to verify a
# password against the shadow hash without sshpass. Do NOT bump to a newer base:
# Python 3.13 removed both modules and the verification one-liner would break.
RUN apt-get update && apt-get install -y --no-install-recommends \
      openssh-server python3 ca-certificates \
 && rm -rf /var/lib/apt/lists/* && mkdir -p /run/sshd \
 && ssh-keygen -A \
 && sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication yes/' /etc/ssh/sshd_config \
 && sed -i 's/^#\?PermitRootLogin.*/PermitRootLogin no/' /etc/ssh/sshd_config \
 # --- the staff: five real login accounts ------------------------------------
 # Each account has a password SET (chpasswd) so the shadow hash is unlocked and
 # password auth works. Four passwords are long, unique and NOT guessable; only
 # ONE (rlopez) uses a common seasonal password a spray would find. These are
 # fixed lab values, documented in lab.yaml.
 #
 # admin   - IT / amministratore di sistema  (STRONG)
 && useradd -m -s /bin/bash -c "Amministratore IT" admin \
 && echo 'admin:K7#mQ2!vLx9$pWn4' | chpasswd \
 # jbauer  - operations                       (STRONG)
 && useradd -m -s /bin/bash -c "J. Bauer - Operations" jbauer \
 && echo 'jbauer:Zr8@tN3wY6!cFq2d' | chpasswd \
 # mchen   - finance                          (STRONG)
 && useradd -m -s /bin/bash -c "M. Chen - Finance" mchen \
 && echo 'mchen:Hs5^bE9jU1!xPm7v' | chpasswd \
 # rlopez  - marketing   <<< THE WEAK ACCOUNT: intended spray hit >>>
 && useradd -m -s /bin/bash -c "R. Lopez - Marketing" rlopez \
 && echo 'rlopez:Autumn2026!' | chpasswd \
 # svc_backup - backup service account        (STRONG)
 && useradd -m -s /bin/bash -c "Backup Service Account" svc_backup \
 && echo 'svc_backup:Wf3$kD8nR2!xLc6y' | chpasswd \
 # the flag lives in rlopez's home: readable once you spray your way in as rlopez.
 # The lab manager re-plants it at start/reset; this is only a placeholder so the
 # path/owner/mode exist in the image.
 && printf '%s\n' 'ACADEMY{placeholder-rt03-spray}' > /home/rlopez/flag.txt \
 && chown rlopez:rlopez /home/rlopez/flag.txt && chmod 0640 /home/rlopez/flag.txt \
 && echo "vantor-intranet - server interno Vantor Solutions (accesso autorizzato ai soli test)" > /etc/motd
# the small company staff page served by python http.server on :80
COPY web/ /srv/www/
RUN chown -R root:root /srv/www && chmod -R a+rX /srv/www
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
CMD ["/entrypoint.sh"]
