FROM python:3.12-slim-bookworm@sha256:632b142d1919e68b62ff253ce73cec78dc0ea7ae7809f096f50e36311ac3d0b2
RUN useradd -r -s /usr/sbin/nologin web \
 && mkdir -p /app/data \
 && printf '%s\n' 'ACADEMY{placeholder-lfi-not-the-real-flag}' > /app/data/flag.txt \
 && chown -R web:web /app/data \
 && chmod 0755 /app /app/data \
 && chmod 0640 /app/data/flag.txt
COPY --chown=web:web public /app/public
COPY server.py /app/server.py
RUN chmod 0755 /app/public /app/public/pages \
 && chmod 0644 /app/public/index.html /app/public/pages/home.txt /app/public/pages/about.txt
USER web
CMD ["python3", "-u", "/app/server.py"]
