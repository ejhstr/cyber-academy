"""Archivio Lumen — generatore di report (training target, forensics intro).

Un piccolo servizio interno che offre un "report" scaricabile. L'utente vede
una pagina HTML normale (nessuna flag in vista) e un pulsante per scaricare un
artefatto binario, `report.bin`.

Il punto didattico (intro forense):

  * GET /          mostra una pagina introduttiva. La flag NON compare qui.
  * GET /download  costruisce AL MOMENTO DELLA RICHIESTA un piccolo file binario
    e lo restituisce. La flag viene letta da /app/data/flag.txt a ogni richiesta
    (niente è cotto dentro l'immagine) e inserita in una sezione che somiglia ai
    METADATI / a un COMMENTO del file, circondata da byte binari di riempimento.

Aprendo il file come una pagina (o con `cat`) si vede spazzatura binaria: la
flag non si legge. Ma la flag resta una sotto-stringa ASCII stampabile e
contigua dentro i byte, quindi estraendo le stringhe leggibili del file
(`strings report.bin | grep ACADEMY`) salta fuori. Solo libreria standard:
nessun PIL, nessun binutils.
"""
import sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

DATA = "/app/data/"


def read_flag():
    """Legge la flag piantata a runtime. Letta a OGNI richiesta di /download."""
    try:
        with open(DATA + "flag.txt") as f:
            return f.read().strip()
    except OSError:
        return "ACADEMY{flag-non-ancora-pronta}"


def build_report():
    """Costruisce un finto file binario deterministico con la flag nei 'metadati'.

    Struttura: una firma (magic), un blocco di byte binari di riempimento, un
    blocco testuale che imita i metadati/commento di un file (dove vive la flag),
    e altri byte binari di riempimento. La flag resta una sequenza ASCII
    stampabile contigua, cosi' `strings` la ritrova.
    """
    flag = read_flag().encode("ascii", "replace")

    # Firma del nostro finto formato (byte non stampabili: `cat` mostra spazzatura).
    magic = b"\x89RPT\r\n\x1a\n"

    # Riempimento binario deterministico, prima e dopo i metadati.
    filler1 = bytes((i * 73 + 29) & 0xFF for i in range(480))
    filler2 = bytes((i * 151 + 97) & 0xFF for i in range(512))

    # Blocco "metadati" in stile tEXt/EXIF: etichette separate da NUL. Il commento
    # tiene la flag come testo contiguo e leggibile ("Commento: ACADEMY{...}").
    meta = (
        b"\x00\x00tEXt\x00"
        b"Software\x00ArchivioLumen 1.0\x00"
        b"Autore\x00reparto-grafica\x00"
        b"Data\x002025-11-02\x00"
        b"Commento: " + flag + b"\x00"
        b"\x00\x00IEND\x00"
    )

    return magic + filler1 + meta + filler2


CSS = ("body{font-family:system-ui,sans-serif;margin:0;color:#0f172a;background:#f1f5f9}"
       "header{background:#0f766e;color:#fff;padding:14px 22px}"
       "main{padding:22px;max-width:760px;margin:0 auto}"
       ".btn{display:inline-block;background:#0d9488;color:#fff;text-decoration:none;"
       "padding:10px 18px;border-radius:6px;font-weight:600}"
       "code{background:#e2e8f0;padding:1px 5px;border-radius:4px}"
       ".card{background:#fff;border:1px solid #cbd5e1;border-radius:8px;padding:16px;margin-top:16px}"
       ".muted{color:#64748b}")


def page():
    return (
        "<!doctype html><html lang='it'><head><meta charset='utf-8'>"
        "<title>Archivio Lumen · Report</title><style>" + CSS + "</style></head><body>"
        "<header><b>Archivio Lumen</b> · Esportazione report</header><main>"
        "<h2>Report mensile</h2>"
        "<p>Da qui puoi scaricare l'ultimo report esportato dal sistema, in formato "
        "<code>.bin</code>. &Egrave; un file binario: aprilo con gli strumenti giusti.</p>"
        "<p class='muted'>This is a binary export (<code>report.bin</code>). "
        "Download it and inspect it with the right tools.</p>"
        "<div class='card'><p><a class='btn' href='/download'>Scarica report.bin</a></p>"
        "<p class='muted'>Il file viene generato al momento del download.</p></div>"
        "</main></body></html>"
    )


class H(BaseHTTPRequestHandler):
    server_version = "ArchivioLumen/1.0"
    sys_version = ""

    def log_message(self, fmt, *args):
        sys.stdout.write("%s - %s\n" % (self.client_address[0], fmt % args))

    def do_GET(self):
        p = self.path.split("?")[0]
        if p == "/":
            body = page().encode()
            self.send_response(200)
            self.send_header("Content-Type", "text/html; charset=utf-8")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
            return
        if p == "/download":
            data = build_report()  # flag letta e incorporata AL MOMENTO DELLA RICHIESTA
            self.send_response(200)
            self.send_header("Content-Type", "application/octet-stream")
            self.send_header("Content-Disposition", 'attachment; filename="report.bin"')
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)
            return
        body = page().encode()
        self.send_response(404)
        self.send_header("Content-Type", "text/html; charset=utf-8")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)


ThreadingHTTPServer(("0.0.0.0", 80), H).serve_forever()
