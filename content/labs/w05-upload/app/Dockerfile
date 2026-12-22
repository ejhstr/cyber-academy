FROM debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c
RUN apt-get update && apt-get install -y --no-install-recommends python3 \
 && rm -rf /var/lib/apt/lists/* \
 && useradd -r -s /usr/sbin/nologin web \
 && mkdir -p /app/data /app/uploads \
 && printf '%s\n' 'ACADEMY{placeholder-rce-not-the-real-flag}' > /app/data/flag.txt \
 && printf '%s\n' 'ACADEMY{placeholder-hidden-not-the-real-flag}' > /app/data/notes.txt \
 && chown -R web:web /app/data /app/uploads \
 && chmod 0755 /app /app/data /app/uploads \
 && chmod 0640 /app/data/flag.txt /app/data/notes.txt
COPY server.py /app/server.py
USER web
CMD ["python3", "-u", "/app/server.py"]
