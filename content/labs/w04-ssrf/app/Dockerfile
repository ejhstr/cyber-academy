FROM debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c
RUN apt-get update && apt-get install -y --no-install-recommends python3 \
 && rm -rf /var/lib/apt/lists/* \
 && useradd -r -s /usr/sbin/nologin web \
 && mkdir -p /app/data \
 && printf '%s\n' 'ACADEMY{placeholder-internal-not-the-real-flag}' > /app/data/internal.txt \
 && printf '%s\n' 'ACADEMY{placeholder-secret-not-the-real-flag}' > /app/data/secret.txt \
 && chown -R web:web /app/data \
 && chmod 0755 /app /app/data \
 && chmod 0640 /app/data/internal.txt /app/data/secret.txt
COPY server.py /app/server.py
COPY internal.py /app/internal.py
COPY entrypoint.sh /app/entrypoint.sh
RUN chmod 0755 /app/entrypoint.sh
USER web
CMD ["/app/entrypoint.sh"]
