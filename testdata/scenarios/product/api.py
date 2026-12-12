# The fixture API of the scenario runner's tests: Example Studio's GET /api/version, and notes, which refuse a text
# already there with a reason code. It serves on 127.0.0.1:$PORT until it is killed.
import json
import os
from http.server import BaseHTTPRequestHandler, HTTPServer

notes = {}


class Handler(BaseHTTPRequestHandler):
    def answer(self, status, body):
        data = json.dumps(body).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def do_GET(self):
        if self.path == "/api/version":
            return self.answer(200, {"name": "Example Studio", "version": "1.0.0"})
        for note in notes.values():
            if self.path == "/api/notes/" + note["id"]:
                return self.answer(200, {"note": note})
        return self.answer(404, {"error": {"code": "not_found", "message": "No such thing"}})

    def do_POST(self):
        if self.path != "/api/notes":
            return self.answer(404, {"error": {"code": "not_found", "message": "No such thing"}})
        body = json.loads(self.rfile.read(int(self.headers.get("Content-Length") or 0)) or b"{}")
        text = body.get("text", "")
        if text in notes:
            return self.answer(409, {"error": {"code": "note_taken", "message": "That note is already there"}})
        notes[text] = {"id": "n%d" % (len(notes) + 1), "text": text}
        return self.answer(201, {"note": notes[text]})

    def log_message(self, *args):
        pass


HTTPServer(("127.0.0.1", int(os.environ["PORT"])), Handler).serve_forever()
