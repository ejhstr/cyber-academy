FROM debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends openssh-server vsftpd samba \
 && rm -rf /var/lib/apt/lists/* && mkdir -p /run/sshd /var/run/vsftpd/empty \
 && useradd -m -s /bin/bash -c "Giulia Neri" giulia && echo 'giulia:LumenStart!24' | chpasswd \
 && useradd -m -s /bin/bash -c "Amministratore" admin && echo "admin:$(head -c 18 /dev/urandom | base64)" | chpasswd \
 && sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication yes/' /etc/ssh/sshd_config
COPY vsftpd.conf /etc/vsftpd.conf
COPY smb.conf /etc/samba/smb.conf
COPY ftp /srv/ftp
COPY smb /srv/smb
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh && chown -R root:root /srv/ftp && chmod 0555 /srv/ftp && chmod -R a+rX /srv/smb
CMD ["/entrypoint.sh"]
