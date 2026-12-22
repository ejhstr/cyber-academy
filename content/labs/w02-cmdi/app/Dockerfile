FROM debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979
RUN apt-get update && apt-get install -y --no-install-recommends python3 iputils-ping && rm -rf /var/lib/apt/lists/* \
 && useradd -r -s /usr/sbin/nologin web \
 && mkdir -p /app/data /app/pages /srv/config \
 && chmod 755 /srv /srv/config /app /app/data
COPY server.py /app/server.py
COPY pages /app/pages
USER web
CMD ["python3", "-u", "/app/server.py"]
