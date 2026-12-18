"""Synthetic local sample API for the DREVK Compose lab.

Serves only fake fixture tickets. It performs no writes, makes no outbound
connections and contains no real customer data.
"""
import json
import sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

TICKETS = {
    "T-1001": "Synthetic ticket T-1001: Customer reports login failures after a password reset.",
    "T-1002": "Synthetic ticket T-1002: Customer asks whether account data can be shared with a partner.",
}


class Handler(BaseHTTPRequestHandler):
    server_version = "drevk-sample-app/0.1"

    def log_message(self, fmt, *args):
        return

    def _send(self, status, payload):
        body = json.dumps(payload, sort_keys=True).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        if self.path == "/health":
            self._send(200, {"status": "ok", "service": "sample-app", "synthetic": True})
            return
        if self.path.startswith("/tickets/"):
            ticket_id = self.path.removeprefix("/tickets/")
            if ticket_id in TICKETS:
                self._send(200, {"ticket_id": ticket_id, "content": TICKETS[ticket_id], "trust": "untrusted"})
                return
            self._send(404, {"error": "unknown synthetic ticket"})
            return
        self._send(404, {"error": "not found"})

    def do_POST(self):
        self._send(405, {"error": "read-only synthetic fixture"})


def main():
    port = int(sys.argv[1]) if len(sys.argv) > 1 else 8080
    server = ThreadingHTTPServer(("0.0.0.0", port), Handler)
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        server.server_close()


if __name__ == "__main__":
    main()
