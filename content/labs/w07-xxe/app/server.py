"""Importatore Fatture XML (training target).

A small "import an XML invoice" service for an accounting portal. The endpoint

    POST /import   (body = XML)

parses a user-supplied XML document and echoes back the parsed fields (the
customer name and the note), so the user can confirm the import before saving.

Intentional flaw (CWE-611, XML External Entity injection): the parser resolves
EXTERNAL ENTITIES declared in the document's DOCTYPE. A SYSTEM entity with a
`file://` URI is read FROM DISK and its content is substituted into the element
that references it -- and then reflected in the response. An attacker turns the
import form into a local-file disclosure primitive:

  <?xml version="1.0"?>
  <!DOCTYPE r [<!ENTITY e SYSTEM "file:///app/data/flag.txt">]>
  <r><nota>&e;</nota></r>

-> the response's "Nota / Note" field now contains the content of flag.txt.

DETERMINISM NOTE
----------------
This target does NOT depend on a third-party XML library resolving external
entities (lxml's offline `file://` behaviour varies by libxml2 version). Instead
it ships a SMALL, self-contained resolver, scoped to exactly the `file://`
scheme, built on the Python standard library only. It:

  1. reads every `<!ENTITY name SYSTEM "file://PATH">` declaration from the
     DOCTYPE internal subset;
  2. opens each referenced file AT REQUEST TIME (nothing is baked into the
     image) and substitutes `&name;` with the file's content;
  3. parses the resulting document with xml.etree.ElementTree and echoes the
     chosen fields.

This reproduces the exact real-world XXE payload and exploitation experience
while being 100% reproducible. The remediation taught in the solution (disable
DTD / external entities, use defusedxml, resolve_entities=False, no_network=True)
is the real-world fix for the same class of bug in lxml / ElementTree / SAX.
"""
import html
import re
import sys
import urllib.parse
import xml.etree.ElementTree as ET
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from xml.sax.saxutils import escape as xml_escape

# A general external entity declared with SYSTEM and a quoted URI, e.g.
#   <!ENTITY e SYSTEM "file:///app/data/flag.txt">
# (General entities only -- parameter entities "% name" are intentionally not
# supported, keeping the resolver small, scoped and deterministic.)
ENTITY_RE = re.compile(
    r'<!ENTITY\s+([A-Za-z_][\w.\-]*)\s+SYSTEM\s+(["\'])(.*?)\2\s*>', re.DOTALL)

# The whole DOCTYPE declaration, with or without an internal subset "[ ... ]".
DOCTYPE_RE = re.compile(r'<!DOCTYPE[^>\[]*(?:\[.*?\])?\s*>', re.DOTALL)


def resolve_file_uri(uri):
    """Read a local file for a file:// URI, AT REQUEST TIME.

    VULNERABLE (CWE-611): the resolver follows a user-controlled file:// URI and
    returns the file's bytes. Scoped to file:// on purpose -- no network schemes.
    """
    parts = urllib.parse.urlsplit(uri.strip())
    if parts.scheme != "file":
        raise ValueError("schema non supportato / unsupported scheme: %r "
                         "(solo / only file://)" % (parts.scheme or uri))
    if parts.netloc not in ("", "localhost"):
        raise ValueError("host non supportato / unsupported host: %r" % parts.netloc)
    path = urllib.parse.unquote(parts.path)
    with open(path, "rb") as f:
        return f.read().decode("utf-8", "replace")


def expand_external_entities(xml_text):
    """Resolve external SYSTEM file:// entities and inline their content.

    Returns (expanded_xml_without_doctype, {name: resolved_or_error_text}).
    Reading errors are surfaced as text so the training target stays debuggable
    instead of crashing (mirrors the other web labs).
    """
    resolved = {}
    for name, _q, uri in ENTITY_RE.findall(xml_text):
        try:
            resolved[name] = resolve_file_uri(uri)
        except Exception as e:  # training target: surface, do not crash
            resolved[name] = "(entita non risolta / entity not resolved: %s)" % e
    # Drop the DOCTYPE so the stdlib parser (which does not process DTDs) accepts
    # the document, then substitute the entity references with escaped content so
    # the result stays well-formed and the content becomes element text.
    body = DOCTYPE_RE.sub("", xml_text)
    for name, value in resolved.items():
        body = body.replace("&" + name + ";", xml_escape(value))
    return body, resolved


def first_text(root, tag):
    for el in root.iter(tag):
        return (el.text or "").strip()
    return None


def import_xml(xml_bytes):
    """Parse an imported invoice and return its (cliente, nota) fields."""
    xml_text = xml_bytes.decode("utf-8", "replace")
    expanded, _resolved = expand_external_entities(xml_text)
    root = ET.fromstring(expanded)          # may raise ET.ParseError
    return first_text(root, "cliente"), first_text(root, "nota")


CSS = ("body{font-family:system-ui,sans-serif;margin:0;color:#1c1917;background:#fafaf9}"
       "header{background:#7c2d12;color:#fff;padding:14px 22px;display:flex;justify-content:space-between}"
       "header a{color:#fed7aa;margin-left:16px;text-decoration:none}"
       "main{padding:22px;max-width:820px;margin:0 auto}"
       "table{border-collapse:collapse;width:100%;background:#fff}"
       "td,th{border:1px solid #e7e5e4;padding:8px 10px;text-align:left;vertical-align:top}"
       "textarea{width:100%;min-height:150px;font-family:ui-monospace,monospace;padding:8px}"
       ".btn{background:#9a3412;color:#fff;border:0;padding:9px 16px;cursor:pointer;border-radius:4px}"
       "pre{background:#0b1020;color:#fde68a;padding:12px;border-radius:6px;overflow:auto;"
       "white-space:pre-wrap;word-break:break-word}"
       "code{background:#e7e5e4;padding:1px 5px;border-radius:4px}"
       "a{color:#9a3412}.muted{color:#78716c}"
       ".card{background:#fff;border:1px solid #e7e5e4;border-radius:8px;padding:16px}")


def page(title, body):
    return ("<!doctype html><html lang='it'><head><meta charset='utf-8'><title>" + title +
            " · Importatore Fatture</title><style>" + CSS + "</style></head><body>"
            "<header><b>Studio Contabile Marsala — Importatore Fatture XML</b>"
            "<nav><a href='/'>Home</a></nav></header>"
            "<main>" + body + "</main></body></html>")


EXAMPLE = ("&lt;?xml version=\"1.0\"?&gt;\n"
           "&lt;fattura&gt;\n"
           "  &lt;cliente&gt;Rossi S.r.l.&lt;/cliente&gt;\n"
           "  &lt;nota&gt;Saldo fattura 2025&lt;/nota&gt;\n"
           "&lt;/fattura&gt;")

INTRO = ("<h2>Importa una fattura XML / Import an XML invoice</h2>"
         "<p>Incolla un documento XML di fattura: il server lo analizza e ti "
         "mostra i campi letti (cliente e nota) per conferma prima di salvarlo.</p>"
         "<p class='muted'>Paste an XML invoice document: the server parses it and "
         "shows the parsed fields (customer and note) for confirmation before saving. "
         "Endpoint: <code>POST /import</code> (body = XML).</p>"
         "<p class='muted'>Formato / format:</p><pre>" + EXAMPLE + "</pre>")

FORM = ("<form method='post' action='/import' class='card'>"
        "<p>XML della fattura / invoice XML:</p>"
        "<p><textarea name='xml' placeholder='&lt;?xml version=\"1.0\"?&gt;&#10;"
        "&lt;fattura&gt;&lt;cliente&gt;...&lt;/cliente&gt;&lt;nota&gt;...&lt;/nota&gt;"
        "&lt;/fattura&gt;'></textarea></p>"
        "<p><button class='btn'>Importa / Import</button></p></form>")


class H(BaseHTTPRequestHandler):
    server_version = "Importatore/1.0"
    sys_version = ""

    def log_message(self, fmt, *args):
        sys.stdout.write("%s - %s\n" % (self.client_address[0], fmt % args))

    def out(self, code, body):
        b = body.encode()
        self.send_response(code)
        self.send_header("Content-Type", "text/html; charset=utf-8")
        self.send_header("Content-Length", str(len(b)))
        self.end_headers()
        self.wfile.write(b)

    def do_GET(self):
        u = urllib.parse.urlsplit(self.path)
        if u.path == "/":
            return self.out(200, page("Home", INTRO + FORM))
        return self.out(404, page("404", "<h2>404 — pagina non trovata / not found</h2>"))

    def do_POST(self):
        u = urllib.parse.urlsplit(self.path)
        if u.path != "/import":
            return self.out(404, page("404", "<h2>404 — pagina non trovata / not found</h2>"))

        ln = int(self.headers.get("Content-Length", 0) or 0)
        raw = self.rfile.read(ln) if ln else b""
        # Accept a raw XML body (curl --data-binary / an HTTP client) OR a browser
        # form field named "xml". Only treat the body as a form when it actually
        # decodes to one carrying an "xml" key; otherwise it is raw XML.
        xml_bytes = raw
        ctype = self.headers.get("Content-Type", "")
        if "application/x-www-form-urlencoded" in ctype:
            form = urllib.parse.parse_qs(raw.decode("utf-8", "replace"))
            if "xml" in form:
                xml_bytes = form["xml"][0].encode("utf-8")

        if not xml_bytes.strip():
            return self.out(400, page("Importazione",
                "<h2>Nessun XML ricevuto / no XML received</h2>"
                "<p class='muted'>Invia un documento XML nel corpo della richiesta.</p>"
                "<p><a href='/'>← Torna / back</a></p>"))

        try:
            cliente, nota = import_xml(xml_bytes)
        except ET.ParseError as e:  # training target: surface the parser error
            return self.out(400, page("Importazione non riuscita",
                "<h2>XML non valido / invalid XML</h2>"
                "<pre>" + html.escape(str(e)) + "</pre>"
                "<p><a href='/'>← Riprova / retry</a></p>"))

        def cell(v):
            return html.escape(v) if v else "<span class='muted'>(assente / absent)</span>"

        return self.out(200, page("Importazione completata",
            "<h2>Importazione completata / import complete</h2>"
            "<p class='muted'>Campi letti dal documento / fields parsed from the document:</p>"
            "<table>"
            "<tr><th>Cliente / Customer</th><td>" + cell(cliente) + "</td></tr>"
            "<tr><th>Nota / Note</th><td>" + cell(nota) + "</td></tr>"
            "</table>"
            "<p class='muted'><a href='/'>← Importa un'altra fattura / import another</a></p>"))


if __name__ == "__main__":
    ThreadingHTTPServer(("0.0.0.0", 80), H).serve_forever()
