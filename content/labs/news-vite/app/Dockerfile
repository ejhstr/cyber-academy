FROM python:3.12-slim-bookworm@sha256:632b142d1919e68b62ff253ce73cec78dc0ea7ae7809f096f50e36311ac3d0b2
RUN useradd -r -s /usr/sbin/nologin web \
 && mkdir -p /app/data \
 && printf '%s\n' 'ACADEMY{placeholder-fileread-not-the-real-flag}' > /app/data/token.txt \
 && chown -R web:web /app/data \
 && chmod 0755 /app /app/data \
 && chmod 0640 /app/data/token.txt
COPY --chown=web:web public /app/public
COPY server.py /app/server.py
RUN chmod 0755 /app/public \
 && chmod 0644 /app/public/index.html /app/public/main.js
USER web
CMD ["python3", "-u", "/app/server.py"]
