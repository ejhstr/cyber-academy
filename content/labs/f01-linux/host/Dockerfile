FROM debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends openssh-server less file \
 && rm -rf /var/lib/apt/lists/* && mkdir -p /run/sshd /srv/progetti /srv/clienti \
 && groupadd progetti \
 && useradd -m -s /bin/bash -G progetti stagista && echo 'stagista:Benvenuto1' | chpasswd \
 && useradd -m -s /bin/bash -c "Giulia Neri" giulia && useradd -m -s /bin/bash -c "Marco Ferri" marco \
 && sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication yes/' /etc/ssh/sshd_config \
 # noise: realistic files that are not the answer
 && echo "Brief cliente Forno Bianchi: logo entro venerdi" > /srv/clienti/bianchi.txt \
 && echo "Ricordarsi di aggiornare il server a fine mese" > /home/giulia/todo.txt && chown giulia: /home/giulia/todo.txt \
 && chmod 0750 /srv/progetti && chgrp progetti /srv/progetti \
 && echo "Lumen Grafica - server progetti" > /etc/motd
CMD ["/usr/sbin/sshd", "-D", "-e"]
