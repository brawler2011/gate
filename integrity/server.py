"""Private HTTP sidecar service for Gate Contest Integrity ("Ban Machine").

Endpoints:
  GET  /health  -> 204 No Content
  POST /analyze -> JSON ContestPayload -> JSON IntegrityReport
"""

from __future__ import annotations

import json
import os
import threading
import traceback
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

from analyzer.pipeline import analyze_contest
from analyzer.schema import ContestPayload

MAX_BODY_BYTES = 128 * 1024 * 1024  # 128 MiB for large contests
PORT = int(os.environ.get("PORT", "8091"))
MAX_CONCURRENT_ANALYSES = max(1, int(os.environ.get("INTEGRITY_MAX_CONCURRENCY", "2")))
_ANALYSIS_SEM = threading.BoundedSemaphore(MAX_CONCURRENT_ANALYSES)


class Handler(BaseHTTPRequestHandler):
    timeout = 120

    def do_GET(self) -> None:
        if self.path == "/health":
            self.send_response(204)
            self.end_headers()
            return
        self.send_error(404)

    def do_POST(self) -> None:
        if self.path != "/analyze":
            self.send_error(404)
            return
        try:
            size = int(self.headers.get("Content-Length", "0"))
        except ValueError:
            self.send_error(400, "Invalid Content-Length")
            return
        if not 0 < size <= MAX_BODY_BYTES:
            self.send_error(413, "Payload too large or empty")
            return
        try:
            raw = self.rfile.read(size)
            data = json.loads(raw.decode("utf-8"))
            payload = ContestPayload.from_dict(data)
        except Exception as exc:
            self._write_json(400, {"error": f"invalid request: {exc}"})
            return

        try:
            with _ANALYSIS_SEM:
                report = analyze_contest(payload)
            self._write_json(200, report.to_dict())
        except Exception as exc:
            traceback.print_exc()
            self._write_json(500, {"error": f"analysis failed: {exc}"})

    def _write_json(self, status: int, body: dict) -> None:
        encoded = json.dumps(body, ensure_ascii=False, allow_nan=False).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json; charset=utf-8")
        self.send_header("Content-Length", str(len(encoded)))
        self.end_headers()
        self.wfile.write(encoded)

    def log_message(self, format: str, *args: object) -> None:  # noqa: A002
        pass


if __name__ == "__main__":
    print(f"Gate Integrity service ready on :{PORT}")
    ThreadingHTTPServer(("0.0.0.0", PORT), Handler).serve_forever()
