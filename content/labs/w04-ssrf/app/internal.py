"""Internal metadata service (training target -- the SSRF victim).

Bound to 127.0.0.1:8080 ONLY: it is never published on the LAN, so an attacker on
the network cannot reach it directly. The public preview app on port 80 runs on
the same host and *can* reach it over the loopback interface -- which is exactly
what the SSRF in server.py abuses.

Started in the background by the container entrypoint. The flag is read from its
file AT REQUEST TIME; nothing is baked into the image.
"""
import sys
import urllib.parse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

FLAG_FILE = "/app/data/internal.txt"


def read_flag():
    try:
        with open(FLAG_FILE) as f:
            return f.read().strip()
    except OSError:
        return "(non pronto)"


class H(BaseHTTPRequestHandler):
    server_version = "metadati-interni/1.0"
    sys_version = ""

    def log_message(self, fmt, *args):
        sys.stdout.write("internal %s - %s\n" % (self.client_address[0], fmt % args))

    def reply(self, code, text):
        b = text.encode()
        self.send_response(code)
        self.send_header("Content-Type", "text/plain; charset=utf-8")
        self.send_header("Content-Length", str(len(b)))
        self.end_headers()
        self.wfile.write(b)

    def do_GET(self):
        path = urllib.parse.urlsplit(self.path).path
        if path == "/flag":
            # read at request time: picks up whatever the platform planted
            return self.reply(200, read_flag() + "\n")
        if path == "/":
            return self.reply(200,
                "servizio interno / internal metadata service\n"
                "solo loopback -- not exposed on the network\n"
                "endpoint: GET /flag\n")
        return self.reply(404, "not found\n")


ThreadingHTTPServer(("127.0.0.1", 8080), H).serve_forever()
