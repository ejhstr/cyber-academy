FROM debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979
RUN apt-get update && apt-get install -y --no-install-recommends python3 && rm -rf /var/lib/apt/lists/* \
 && useradd -r -s /usr/sbin/nologin web
COPY site /srv/www
USER web
# python's http.server lists directories without an index: the misconfiguration under test
CMD ["python3", "-m", "http.server", "80", "--directory", "/srv/www"]
