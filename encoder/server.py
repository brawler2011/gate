"""Private, CPU-only EmbeddingGemma service. No network access after setup."""
import hashlib
import json
import shutil
import urllib.request
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path

import numpy as np
import onnxruntime as ort
from tokenizers import Tokenizer

BASE = "https://huggingface.co/onnx-community/embeddinggemma-300m-ONNX/resolve/5090578d9565bb06545b4552f76e6bc2c93e4a66/"
FILES = {
    "tokenizer.json": "4dda02faaf32bc91031dc8c88457ac272b00c1016cc679757d1c441b248b9c47",
    "onnx/model_quantized.onnx": "172efde319fe1542dc41f31be6154910b05b78f7a861c265c4600eec906bd6d8",
    "onnx/model_quantized.onnx_data": "705626e28e4c23c82ade34566b4197d97f534c12275fa406dfb71e9937d388c0",
}


def valid(path, digest):
    if not path.is_file():
        return False
    with path.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest() == digest


def prepare():
    for name, digest in FILES.items():
        path = Path("/weights") / Path(name).name
        if valid(path, digest):
            continue
        print("Downloading", name)
        tmp = path.with_suffix(".part")
        with urllib.request.urlopen(BASE + name, timeout=90) as src, tmp.open("wb") as dst:
            shutil.copyfileobj(src, dst)
        if not valid(tmp, digest):
            raise ValueError(f"Invalid digest for {name}")
        tmp.replace(path)


def encode(text):
    tokens = tokenizer.encode(text)
    ids = np.asarray([tokens.ids], dtype=np.int64)
    vector, = model.run(["sentence_embedding"], {
        "input_ids": ids, "attention_mask": np.ones_like(ids),
    })
    return vector[0].tolist()


class Handler(BaseHTTPRequestHandler):
    timeout = 5

    def do_GET(self):
        if self.path != "/health":
            return self.send_error(404)
        self.send_response(204)
        self.end_headers()

    def do_POST(self):
        if self.path != "/embed":
            return self.send_error(404)
        try:
            size = int(self.headers.get("Content-Length", "0"))
        except ValueError:
            return self.send_error(400)
        if not 0 < size <= 65536:
            return self.send_error(413)
        try:
            text = self.rfile.read(size).decode()
        except UnicodeDecodeError:
            return self.send_error(400)
        data = json.dumps(encode(text), allow_nan=False).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def log_request(self, *args):
        pass


if __name__ == "__main__":
    prepare()
    tokenizer = Tokenizer.from_file("/weights/tokenizer.json")
    tokenizer.enable_truncation(max_length=128)
    options = ort.SessionOptions()
    options.intra_op_num_threads = 1
    options.enable_cpu_mem_arena = False
    options.add_session_config_entry("session.intra_op.allow_spinning", "0")
    model = ort.InferenceSession("/weights/model_quantized.onnx", options, providers=["CPUExecutionProvider"])
    encode("title: warmup | text: " + "word " * 128)
    print("Encoder ready")
    HTTPServer(("0.0.0.0", 8090), Handler).serve_forever()
