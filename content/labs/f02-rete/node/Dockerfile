# one image, four roles (ROLE env): keeps disk and build time low
FROM debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends openssh-server busybox socat \
 && rm -rf /var/lib/apt/lists/* && mkdir -p /run/sshd /srv \
 && useradd -m -s /bin/bash admin && echo "admin:$(head -c 18 /dev/urandom | base64)" | chpasswd
COPY www /var/www
COPY bin/ /usr/local/bin/
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh /usr/local/bin/*
CMD ["/entrypoint.sh"]
