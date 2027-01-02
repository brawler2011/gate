"""Fetch multiple public labeled Western & international datasets for Gate Integrity benchmarking.

Datasets fetched into `bench/data/`:
1. `open-r1/codeforces-submissions` + `open-r1/codeforces-cots` (Codeforces Human vs AI, C++/Python)
2. `basakdemirok/AIGCodeSet` (IBM CodeNet Python Human vs AI: CodeLlama, Codestral, Gemini)
3. `HanxiGuo/CodeMirage` (Multi-language Human vs AI including paraphrased variants)
4. `oscarkarnalim/sourcecodeplagiarismdataset` (IR-Plag: Western labeled plagiarism benchmark)
5. Local ICPC NEF 2024-2025 (ITMO) + ICPC NA Rocky Mountain 2024-2025 human solutions
"""

from __future__ import annotations

import io
import json
import re
import urllib.parse
import urllib.request
import zipfile
from pathlib import Path

DATA_DIR = Path(__file__).parent / "data"
OUT_PATH = DATA_DIR / "public_dataset.jsonl"
IR_PLAG_DIR = DATA_DIR / "ir_plag"

NEF_DIRS = [
    Path("/home/brawler/Projects/gate/import-corpus/unpacked/neerc/2024_nef-2024-archive"),
    Path("/home/brawler/Projects/gate/import-corpus/unpacked/neerc/2025_nef-2025-archive"),
]
WESTERN_ICPC_DIRS = [
    Path("/home/brawler/Projects/gate/import-corpus/raw/github/icpc/icpc__na-rocky-mountain-2024-2025-public"),
    Path("/home/brawler/Projects/gate/import-corpus/raw/github/icpc/icpc__na-rocky-mountain-2023-2024-public"),
]

HF_ROWS_URL = "https://datasets-server.huggingface.co/rows"
CODE_BLOCK_RE = re.compile(r"```(?:cpp|c\+\+|python|py|python3)?\s*\n([\s\S]*?)```", re.I)


def fetch_json(url: str, timeout: int = 30) -> dict | list:
    req = urllib.request.Request(url, headers={"User-Agent": "gate-integrity-bench/1.0"})
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        return json.loads(resp.read().decode("utf-8"))


def fetch_hf_rows(dataset: str, config: str, split: str, offset: int, length: int = 100) -> list[dict]:
    qs = urllib.parse.urlencode(
        {"dataset": dataset, "config": config, "split": split, "offset": offset, "length": length}
    )
    data = fetch_json(f"{HF_ROWS_URL}?{qs}")
    return [r["row"] for r in data.get("rows", [])]


def extract_code_from_markdown(text: str) -> str | None:
    blocks = CODE_BLOCK_RE.findall(text or "")
    if not blocks:
        return None
    best = max(blocks, key=len).strip()
    return best if len(best) >= 60 else None


def guess_lang(code: str, hint: str = "") -> str | None:
    h = (hint or "").lower()
    if "python" in h or "pypy" in h or h in ("py", "py3"):
        return "python"
    if "c++" in h or "cpp" in h or "gnu c" in h or "g++" in h:
        return "cpp"
    if "java" in h:
        return "java"
    if "#include" in code or "int main" in code or "std::" in code:
        return "cpp"
    if "def " in code or "import " in code or "print(" in code or "input()" in code:
        return "python"
    return None


def collect_open_r1_codeforces(target_per_class: int = 240) -> list[dict]:
    samples: list[dict] = []
    human_cpp = 0
    for offset in range(0, 1200, 100):
        if human_cpp >= target_per_class // 2:
            break
        try:
            rows = fetch_hf_rows("open-r1/codeforces-submissions", "default", "train", offset, 100)
        except Exception as exc:
            print(f"[warn] open-r1/codeforces-submissions offset={offset}: {exc}")
            break
        for row in rows:
            code = (row.get("source") or row.get("code") or "").strip()
            if len(code) < 80 or len(code) > 12000:
                continue
            lang = guess_lang(code, str(row.get("programmingLanguage") or row.get("language") or ""))
            if lang == "cpp" and human_cpp < target_per_class // 2:
                human_cpp += 1
            else:
                continue
            prob_id = str(row.get("problem_id") or f"{row.get('contestId', 'cf')}_{row.get('index', 'X')}")
            samples.append(
                {
                    "id": f"cf_human_{len(samples)}",
                    "dataset": "open_r1_codeforces",
                    "problem_id": f"cf:{prob_id}",
                    "language": lang,
                    "label": "human",
                    "source_model": "human",
                    "code": code,
                }
            )

    ai_cpp = 0
    ai_py = 0
    for config in ("solutions", "solutions_py"):
        for offset in range(0, 600, 100):
            if config == "solutions" and ai_cpp >= target_per_class // 2:
                break
            if config == "solutions_py" and ai_py >= target_per_class // 2:
                break
            try:
                rows = fetch_hf_rows("open-r1/codeforces-cots", config, "train", offset, 100)
            except Exception as exc:
                print(f"[warn] open-r1/codeforces-cots config={config} offset={offset}: {exc}")
                break
            for row in rows:
                code = extract_code_from_markdown(row.get("generation") or "")
                if not code or len(code) > 12000:
                    continue
                lang = "python" if config == "solutions_py" else guess_lang(code, "cpp")
                if lang == "cpp" and ai_cpp < target_per_class // 2:
                    ai_cpp += 1
                elif lang == "python" and ai_py < target_per_class // 2:
                    ai_py += 1
                else:
                    continue
                prob_id = str(row.get("id") or f"cots_{offset}_{ai_cpp + ai_py}")
                samples.append(
                    {
                        "id": f"cf_ai_{len(samples)}",
                        "dataset": "open_r1_codeforces_cots",
                        "problem_id": f"cf:{prob_id}",
                        "language": lang,
                        "label": "ai",
                        "source_model": "deepseek_r1_cots",
                        "code": code,
                    }
                )
    print(f"[open-r1] human_cpp={human_cpp}, ai_cpp={ai_cpp}, ai_py={ai_py}")
    return samples


def collect_aigcodeset(target_per_class: int = 160) -> list[dict]:
    """Fetch balanced Python Human vs AI samples from basakdemirok/AIGCodeSet (IBM CodeNet)."""
    samples: list[dict] = []
    n_h = 0
    n_a = 0
    # Scan across offsets (AI is near start, Human is further in the split)
    for offset in [0, 200, 400, 1500, 2500, 3500, 4500]:
        if n_h >= target_per_class and n_a >= target_per_class:
            break
        try:
            rows = fetch_hf_rows("basakdemirok/AIGCodeSet", "default", "train", offset, 100)
        except Exception as exc:
            print(f"[warn] AIGCodeSet offset={offset}: {exc}")
            continue
        for row in rows:
            code = str(row.get("code") or "").strip()
            if len(code) < 80 or len(code) > 10000:
                continue
            lbl_raw = str(row.get("label", "")).strip()
            is_ai = lbl_raw == "1" or lbl_raw.lower() == "true"
            if is_ai and n_a >= target_per_class:
                continue
            if not is_ai and n_h >= target_per_class:
                continue
            if is_ai:
                n_a += 1
            else:
                n_h += 1
            samples.append(
                {
                    "id": f"aigcs_{row.get('submission_id', len(samples))}",
                    "dataset": "aigcodeset_codenet",
                    "problem_id": f"codenet:{row.get('problem_id', len(samples))}",
                    "language": "python",
                    "label": "ai" if is_ai else "human",
                    "source_model": str(row.get("LLM") or ("ai" if is_ai else "human")),
                    "code": code,
                }
            )
    print(f"[aigcodeset] human_py={n_h}, ai_py={n_a}")
    return samples


def collect_codemirage(target_per_lang_class: int = 80) -> list[dict]:
    """Fetch balanced multi-language Human vs AI (Normal + Paraphrased) from HanxiGuo/CodeMirage.

    Covers Python, C++, Java, Go, C#, Rust across the 146,992-row dataset!
    """
    samples: list[dict] = []
    lang_map = {
        "python": "python",
        "c++": "cpp",
        "cpp": "cpp",
        "java": "java",
        "go": "go",
        "golang": "go",
        "c#": "csharp",
        "csharp": "csharp",
        "rust": "rust",
    }
    counts: dict[tuple[str, str], int] = {}

    # CodeMirage groups Human rows in the first ~9000 rows, then AI models by language across 10k..140k
    probe_offsets = [0, 1500, 3000, 4500, 6000, 7500, 10000, 25000, 58000, 90000, 128000]
    for offset in probe_offsets:
        # Stop early once we have plenty across target languages
        if all(
            counts.get((lg, cls), 0) >= target_per_lang_class
            for lg in ("python", "cpp", "java", "go", "csharp")
            for cls in ("human", "ai")
        ):
            break
        try:
            rows = fetch_hf_rows("HanxiGuo/CodeMirage", "default", "train", offset, 100)
        except Exception as exc:
            print(f"[warn] CodeMirage offset={offset}: {exc}")
            continue
        for idx, row in enumerate(rows):
            raw_lang = str(row.get("language") or "").strip().lower()
            lang = lang_map.get(raw_lang)
            if not lang:
                continue
            code = str(row.get("code") or "").strip()
            if len(code) < 80 or len(code) > 10000:
                continue
            src = str(row.get("source") or "").strip().lower()
            lbl = "human" if src == "human" else "ai"
            if counts.get((lang, lbl), 0) >= target_per_lang_class:
                continue
            counts[(lang, lbl)] = counts.get((lang, lbl), 0) + 1
            samples.append(
                {
                    "id": f"codemirage_{offset}_{idx}",
                    "dataset": "codemirage",
                    "problem_id": f"cm:{lang}:{offset}_{idx}",
                    "language": lang,
                    "label": lbl,
                    "source_model": src or lbl,
                    "code": code,
                }
            )
    print(f"[codemirage] per (lang, label) counts: {dict(sorted(counts.items()))}")
    return samples


def collect_local_icpc_humans(max_per_source: int = 80) -> list[dict]:
    """Collect real human solutions from ICPC NEF 2024-2025 (ITMO) and ICPC NA Rocky Mountain."""
    samples: list[dict] = []
    for ds_name, dirs in (("icpc_nef_itmo", NEF_DIRS), ("icpc_na_rocky_mountain", WESTERN_ICPC_DIRS)):
        cnt = 0
        for d in dirs:
            if not d.is_dir():
                continue
            for f in sorted(d.rglob("*")):
                if cnt >= max_per_source:
                    break
                if not f.is_file():
                    continue
                low = f.name.lower()
                if any(sk in low for sk in ("check", "valid", "gen", "testlib", "stress", "interactor", "grader")):
                    continue
                if any(part in ("files", "tests", "data", "problem_statement", "output_validators", "input_validators") for part in f.parts):
                    continue
                ext = f.suffix.lower()
                lang = "cpp" if ext in (".cpp", ".cc", ".cxx") else ("python" if ext == ".py" else ("java" if ext == ".java" else None))
                if not lang:
                    continue
                try:
                    code = f.read_text(encoding="utf-8", errors="replace").strip()
                except OSError:
                    continue
                if not (100 <= len(code) <= 12000):
                    continue
                cnt += 1
                prob_name = f.parent.parent.name if f.parent.name in ("solutions", "accepted", "submissions") else f.parent.name
                samples.append(
                    {
                        "id": f"{ds_name}_{cnt}",
                        "dataset": ds_name,
                        "problem_id": f"{ds_name}:{prob_name}",
                        "language": lang,
                        "label": "human",
                        "source_model": "human_icpc",
                        "code": code,
                    }
                )
        print(f"[{ds_name}] collected {cnt} real human ICPC solutions")
    return samples


def fetch_ir_plag() -> None:
    """Download Western IR-Plag labeled plagiarism dataset (oscarkarnalim/sourcecodeplagiarismdataset)."""
    if IR_PLAG_DIR.is_dir() and any(IR_PLAG_DIR.rglob("*.java")):
        print(f"[ir_plag] already present at {IR_PLAG_DIR}")
        return
    url = "https://raw.githubusercontent.com/oscarkarnalim/sourcecodeplagiarismdataset/master/IR-Plag-Dataset.zip"
    try:
        req = urllib.request.Request(url, headers={"User-Agent": "gate-integrity-bench/1.0"})
        with urllib.request.urlopen(req, timeout=45) as resp:
            raw = resp.read()
        IR_PLAG_DIR.mkdir(parents=True, exist_ok=True)
        with zipfile.ZipFile(io.BytesIO(raw)) as zf:
            zf.extractall(IR_PLAG_DIR)
        n_java = len(list(IR_PLAG_DIR.rglob("*.java")))
        print(f"[ir_plag] downloaded and extracted {n_java} labeled Java files to {IR_PLAG_DIR}")
    except Exception as exc:
        print(f"[warn] IR-Plag download failed: {exc}")


def main() -> None:
    DATA_DIR.mkdir(parents=True, exist_ok=True)
    all_samples: list[dict] = []
    all_samples.extend(collect_open_r1_codeforces(target_per_class=240))
    all_samples.extend(collect_aigcodeset(target_per_class=160))
    all_samples.extend(collect_codemirage(target_per_lang_class=80))
    all_samples.extend(collect_local_icpc_humans(max_per_source=80))
    with OUT_PATH.open("w", encoding="utf-8") as f:
        for s in all_samples:
            f.write(json.dumps(s, ensure_ascii=False) + "\n")
    print(f"Saved {len(all_samples)} total public + ICPC samples to {OUT_PATH}")
    fetch_ir_plag()


if __name__ == "__main__":
    main()
