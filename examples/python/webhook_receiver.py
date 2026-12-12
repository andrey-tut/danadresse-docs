#!/usr/bin/env python3
"""Webhook receiver for Danadresse change notifications (stdlib only).

Each delivery is a POST with a JSON body like
    {"entity": "adresse", "sekvensnummer": 123456, "count": 2,
     "changes": ["<id>", "<id>"], "timestamp": "2026-10-15T08:00:00Z"}
and the headers
    X-Danadresse-Signature: hex HMAC-SHA256(secret, raw request body)
    X-Danadresse-Entity:    adresse
    User-Agent:             danadresse-webhooks/1.0

Rules this receiver follows:
  * Verify the signature over the RAW bytes, before parsing JSON. Re-serialising
    the parsed JSON changes whitespace/key order and the HMAC no longer matches.
  * Compare with hmac.compare_digest (constant time).
  * Answer fast (the sender waits 6 s and does not retry). Do the real work after
    the response, here in a worker thread fed by a queue.
  * Deliveries can repeat or be missed. Store the highest sekvensnummer you have
    processed; on a gap, re-pull /replikering/<entitet>/haendelser from it.

    export DANADRESSE_WEBHOOK_SECRET=...   # the "secret" returned once by POST /api/v1/webhooks
    python webhook_receiver.py             # listens on :8080 (PORT to change)
"""
from __future__ import annotations

import hashlib
import hmac
import json
import os
import queue
import sys
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

MAX_BODY = 1_000_000  # bytes; a delivery lists at most a page of ids


def verify_signature(secret: str, raw_body: bytes, signature_header: str | None) -> bool:
    """True if `signature_header` is the hex HMAC-SHA256 of `raw_body` under `secret`."""
    if not secret or not signature_header:
        return False
    expected = hmac.new(secret.encode("utf-8"), raw_body, hashlib.sha256).hexdigest()
    return hmac.compare_digest(expected, signature_header.strip().lower())


jobs: "queue.Queue[dict]" = queue.Queue()
_last_seen: dict[str, int] = {}   # entity -> highest sekvensnummer processed (use a DB in production)


def worker() -> None:
    while True:
        event = jobs.get()
        entity, seq = event.get("entity"), int(event.get("sekvensnummer") or 0)
        if seq and seq <= _last_seen.get(entity, 0):
            print(f"skip duplicate {entity} #{seq}")
            continue
        _last_seen[entity] = max(seq, _last_seen.get(entity, 0))
        # Real work goes here: fetch each changed id (GET /adresser/{id}) and update
        # your copy, or call /replikering/<entitet>/haendelser?sekvensnummerfra=...
        print(f"{entity} #{seq}: {event.get('count')} changed, first ids {event.get('changes', [])[:3]}")


class Handler(BaseHTTPRequestHandler):
    secret = ""

    def do_POST(self) -> None:  # noqa: N802
        length = int(self.headers.get("Content-Length") or 0)
        if length <= 0 or length > MAX_BODY:
            return self._reply(400, "bad length")
        raw = self.rfile.read(length)
        if not verify_signature(self.secret, raw, self.headers.get("X-Danadresse-Signature")):
            return self._reply(401, "invalid signature")
        try:
            event = json.loads(raw)
        except ValueError:
            return self._reply(400, "invalid json")
        jobs.put(event)
        self._reply(200, "ok")

    def _reply(self, status: int, text: str) -> None:
        body = text.encode()
        self.send_response(status)
        self.send_header("Content-Type", "text/plain; charset=utf-8")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)


def main() -> int:
    secret = os.environ.get("DANADRESSE_WEBHOOK_SECRET", "").strip()
    if not secret:
        print("DANADRESSE_WEBHOOK_SECRET is not set. Use the \"secret\" value returned "
              "when you created the webhook (POST /api/v1/webhooks).", file=sys.stderr)
        return 2
    Handler.secret = secret
    threading.Thread(target=worker, daemon=True).start()
    port = int(os.environ.get("PORT", "8080"))
    print(f"listening on http://0.0.0.0:{port}/")
    ThreadingHTTPServer(("0.0.0.0", port), Handler).serve_forever()
    return 0


if __name__ == "__main__":
    sys.exit(main())
