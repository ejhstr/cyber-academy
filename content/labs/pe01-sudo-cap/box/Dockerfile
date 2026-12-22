FROM debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979
ENV DEBIAN_FRONTEND=noninteractive
# Training privesc chain:
#   studente --(sudo -u dev /usr/bin/awk)--> dev --(/opt/dev/python3 with cap_setuid)--> root
RUN apt-get update && apt-get install -y --no-install-recommends openssh-server sudo mawk python3 libcap2-bin \
 && rm -rf /var/lib/apt/lists/* && mkdir -p /run/sshd \
 && useradd -m -s /bin/bash studente && echo 'studente:studente' | chpasswd \
 && useradd -m -s /bin/bash dev && echo "dev:$(head -c 18 /dev/urandom | base64)" | chpasswd \
 && sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication yes/' /etc/ssh/sshd_config \
 # studente may run awk as dev without a password (GTFOBins: awk -> shell)
 && echo 'studente ALL=(dev) NOPASSWD: /usr/bin/awk' > /etc/sudoers.d/studente && chmod 440 /etc/sudoers.d/studente \
 # a python3 only group dev can run, carrying the capability to change uid -> root
 && mkdir -p /opt/dev && cp /usr/bin/python3 /opt/dev/python3 \
 && chown root:dev /opt/dev/python3 && chmod 0750 /opt/dev/python3 \
 && setcap cap_setuid+ep /opt/dev/python3 \
 && printf '%s\n' '# Appunti di dev:' '# il mio python "veloce" è in /opt/dev/python3 (serve per i deploy).' \
      '# NON togliere la capability, altrimenti gli script di rilascio si rompono.' > /home/dev/NOTE.txt \
 && chown dev:dev /home/dev/NOTE.txt \
 && echo "Server di sviluppo - Ditta Morandi (accesso riservato)" > /etc/motd
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
CMD ["/entrypoint.sh"]
