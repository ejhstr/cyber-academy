FROM debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c
RUN apt-get update && apt-get install -y --no-install-recommends python3 \
 && rm -rf /var/lib/apt/lists/* \
 && useradd -r -s /usr/sbin/nologin web \
 && mkdir -p /app/data \
 && printf '%s\n' 'ACADEMY{placeholder-file-not-the-real-flag}' > /app/data/flag.txt \
 && printf '%s\n' 'ACADEMY{placeholder-etc-not-the-real-flag}' > /app/data/secret.txt \
 && chown -R web:web /app/data \
 && chmod 0755 /app /app/data \
 && chmod 0640 /app/data/flag.txt /app/data/secret.txt
COPY server.py /app/server.py
USER web
CMD ["python3", "-u", "/app/server.py"]
