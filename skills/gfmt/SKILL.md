---
name: gfmt
description: Develop and validate Gate competitive programming problems in local gfmt directories using the gate CLI (offline or connected to a Gate server).
---

# Gate Problem Development (`gate` CLI)

Run `gate problem tags` to see the canonical algorithm IDs. When authoring,
include essential approaches and alternatives in `tags`, omit incidental steps,
estimate `difficulty` from 100 to 3500 in steps of 100, and preserve known
`origin` fields. Leave uncertain values unset.

Use this skill when creating, editing, validating, previewing, or building Gate problems in local `gfmt 1.0` directories.

## 1. Ensure `gate` CLI is installed

Check if `gate` is available:

```sh
command -v gate && gate version
```

If missing, **do not download or run an installer without user confirmation**. Ask the user to install `gate` (or confirm running the install command) using:

- **Linux / macOS:**
  ```sh
  curl -fsSL https://raw.githubusercontent.com/brawler2011/gate/main/install.sh | sh
  ```
- **Windows (or manual install):** download the archive from `https://github.com/brawler2011/gate/releases/latest`, verify against `checksums.txt`, and place `gate` on `PATH`.

## 2. Local-only workflow (no server required)

Use this when authoring or editing problems purely locally:

1. Scaffold a starter problem:
   ```sh
   gate problem init <dir>
   ```
2. Edit `problem.yaml`, statements (`statements/<lang>/`), solutions (`solutions/`), validators (`validators/`), generators (`generators/`), checkers (`checkers/`), and tests (`tests/`).
   - Keep `format_version: "1.0"` (quoted string) as the first key in `problem.yaml`.
   - Full format reference: `https://github.com/brawler2011/gate/blob/main/docs/gfmt/gfmt.md` and `problem.schema.json`.
   - Prefer standard checkers (`wcmp`, `ncmp`, `fcmp`, etc.) when sufficient; for custom C++ jury code include `"testlib.h"` and list `testlib` under `system_library`.
3. Validate locally after edits:
   ```sh
   gate problem validate <dir> --json
   ```
   Fix any reported errors before finishing.

## 3. Connected workflow (with a Gate server)

Use these commands only when the directory has a `.gate.yaml` link or the user asks to sync, preview, or build on a Gate instance:

- **Check auth:** `gate auth status` (if not logged in, ask the user to run `gate auth login --url <instance-url>` with a `gate_` API key having `problems:write` scope — never echo or commit API keys).
- **Pull remote draft:** `gate problem pull <problem-id> <dir>` (replaces local problem files in a linked directory; ensure local edits are saved first).
- **Preview statement:** `gate problem preview <dir> --lang <lang> --output <file.html>` (or `--format pdf --output <file.pdf>`). Uses local statement text with remote samples and assets.
- **Push draft:** `gate problem push <dir>` (validates locally and checks the saved revision in `.gate.yaml`; use `--problem-id <uuid>` on first push of a local directory; never use `--force` without explicit user confirmation).
- **Build & run tests on Gate:** `gate problem build <dir>` (builds the pushed draft and waits for completion; push local edits first).
