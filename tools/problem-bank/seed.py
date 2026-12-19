"""Pack a JSONL selection, optionally importing into a local Gate organization."""

import argparse
from getpass import getpass
import json
from pathlib import Path
import subprocess
import sys
import time
import uuid
import zipfile


def pack(root, relative, archive):
    folder = (root / relative).resolve()
    if not folder.is_relative_to(root) or not folder.is_dir() or folder == root:
        raise ValueError(f"Invalid problem folder: {relative}")
    with zipfile.ZipFile(archive, "x", zipfile.ZIP_DEFLATED) as out:
        for path in sorted(folder.rglob("*")):
            name = path.relative_to(folder)
            if path.is_symlink() or ".git" in name.parts or not path.is_file():
                continue
            out.write(path, name)


def request(port, token, suffix, *args):
    result = subprocess.run(
        ["curl", "--silent", "--show-error", "--fail-with-body", "--max-time", "120",
         "--header", "@-", *args, f"http://127.0.0.1:{port}/api/problem-imports{suffix}"],
        input=f"Authorization: Bearer {token}\n", capture_output=True, text=True,
    )
    if result.returncode:
        raise RuntimeError(result.stderr + result.stdout)
    return json.loads(result.stdout)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("root", type=Path)
    parser.add_argument("output", type=Path)
    parser.add_argument("--organization", type=uuid.UUID, help="Enable import into this local organization")
    parser.add_argument("--port", type=int, default=8080)
    args = parser.parse_args()
    args.output.mkdir(parents=True, exist_ok=True)
    token = getpass("Local Gate API key: ") if args.organization else None
    if args.organization and not token:
        parser.error("An API key is required for importing")
    for number, line in enumerate(sys.stdin, 1):
        row = json.loads(line)
        archive = args.output / f"{number:04}.zip"
        pack(args.root.resolve(), row["path"], archive)
        if token:
            job = request(args.port, token, f"?organization_id={args.organization}",
                          "--form", f"package=@{archive}")
            deadline = time.monotonic() + 300
            while job["status"] == "running":
                if time.monotonic() >= deadline:
                    raise TimeoutError(job["id"])
                time.sleep(0.5)
                job = request(args.port, token, "/" + str(uuid.UUID(job["id"])))
            row["import"] = job
        print(json.dumps({**row, "archive": str(archive)}, ensure_ascii=False), flush=True)


if __name__ == "__main__":
    main()
