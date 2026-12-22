FROM debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends openssh-server busybox socat sudo findutils \
 && rm -rf /var/lib/apt/lists/* && mkdir -p /run/sshd /srv/banner \
 && useradd -m -s /bin/bash candidato && echo 'candidato:Ingresso2026' | chpasswd \
 && sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication yes/' /etc/ssh/sshd_config \
 # privesc task: a too-broad sudo rule on a binary that can run commands
 && echo 'candidato ALL=(root) NOPASSWD: /usr/bin/find' > /etc/sudoers.d/candidato && chmod 0440 /etc/sudoers.d/candidato
COPY www /var/www
COPY bin/ /usr/local/bin/
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh /usr/local/bin/*
CMD ["/entrypoint.sh"]
