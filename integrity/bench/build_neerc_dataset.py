"""Build NEERC 2018 multi-model Human-vs-AI + Phone-Retyping + 3 Contest Simulation datasets.

Datasets produced in `bench/data/`:
1. `neerc2018_code.jsonl`  — real NEERC 2018 human solutions + real AI solutions from
                             GPT Luna, Gemini Hydrogen, DeepSeek V4 Free, MiMo V2 Free +
                             realistic phone-retyping/optical/CE perturbations (`ai_retyped`).
2. `contest_sims.json`     — 3 full labeled contest simulations:
                             - `onsite_5h` (5-hour onsite contest)
                             - `online_5h` (5-hour online contest with strong honest contestants)
                             - `online_30d` (30-day online contest with sessionized bursts)
"""

from __future__ import annotations

import hashlib
import json
import random
import re
from pathlib import Path

NEERC_2018_DIR = Path("/home/brawler/Projects/gate/import-corpus/unpacked/neerc/2018_neerc-2018-archive")
RAW_AI_DIR = Path(__file__).parent / "raw_ai"
OUT_DIR = Path(__file__).parent / "data"

PROBLEMS = [
    ("lazyland", "A", 2.0),
    ("guest-student", "B", 2.5),
    ("easy-chess", "C", 4.0),
    ("fractions", "D", 5.5),
    ("alice-the-fan", "E", 7.0),
    ("kings-reception", "F", 8.5),
]


def _collect_neerc_human_solutions() -> dict[str, list[tuple[str, str, str]]]:
    """Return problem -> list of (source_id, language, code) for real human NEERC 2018 solutions."""
    by_prob: dict[str, list[tuple[str, str, str]]] = {}
    for prob_name, _, _ in PROBLEMS:
        pdir = NEERC_2018_DIR / prob_name
        sols: list[tuple[str, str, str]] = []
        if not pdir.is_dir():
            continue
        for f in sorted(pdir.rglob("*")):
            if not f.is_file():
                continue
            # Skip checkers, generators, validators, testlib
            low = f.name.lower()
            if any(skip in low for skip in ("check", "valid", "gen", "testlib", "stress", "interactor")):
                continue
            if "files" in f.parts or "tests" in f.parts:
                continue
            ext = f.suffix.lower()
            if ext in (".cpp", ".cc", ".cxx"):
                lang = "cpp"
            elif ext == ".py":
                lang = "python"
            else:
                continue
            try:
                code = f.read_text(encoding="utf-8", errors="replace").strip()
            except OSError:
                continue
            if 80 <= len(code) <= 15000:
                sols.append((f"neerc_human_{prob_name}_{f.stem}", lang, code))
        by_prob[prob_name] = sols
    return by_prob


def _collect_raw_ai_solutions() -> dict[str, list[tuple[str, str, str]]]:
    """Return problem -> list of (model_name, language, code) from bench/raw_ai/<model>/."""
    by_prob: dict[str, list[tuple[str, str, str]]] = {p: [] for p, _, _ in PROBLEMS}
    if not RAW_AI_DIR.is_dir():
        return by_prob
    for model_dir in sorted(RAW_AI_DIR.iterdir()):
        if not model_dir.is_dir():
            continue
        model_name = model_dir.name
        for prob_name, _, _ in PROBLEMS:
            for ext, lang in ((".cpp", "cpp"), (".py", "python")):
                f = model_dir / f"{prob_name}{ext}"
                if f.is_file():
                    code = f.read_text(encoding="utf-8", errors="replace").strip()
                    if len(code) >= 60:
                        by_prob[prob_name].append((model_name, lang, code))
    return by_prob


def inject_phone_retyping_errors(code: str, lang: str, variant: int) -> tuple[str, list[str]]:
    """Inject realistic phone-retyping mistakes (optical, Cyrillic homoglyph, stdlib typo, Shift typo)."""
    injected: list[str] = []
    out = code

    if variant == 0:
        # Stdlib typo + Cyrillic homoglyph
        if lang == "python":
            if "sys.stdin" in out:
                out = out.replace("sys.stdin", "sys.ctdin", 1)
                injected.append("stdlib_typo")
            elif "append(" in out:
                out = out.replace("append(", "appernd(", 1)
                injected.append("stdlib_typo")
            # Replace one loop variable `c` or `a` with Cyrillic lookalike
            m = re.search(r"(^\s*)(c|a|p|x)(\s*[-+]?=\s*)", out, re.M)
            if m:
                cyr = {"c": "с", "a": "а", "p": "р", "x": "х"}[m.group(2)]
                out = out[: m.start(2)] + cyr + out[m.end(2) :]
                injected.append("cyrillic_homoglyph")
        else:
            if "sync_with_stdio" in out:
                out = out.replace("sync_with_stdio", "syns_with_stdio", 1)
                injected.append("stdlib_typo")
            elif "push_back" in out:
                out = out.replace("push_back", "push_bsck", 1)
                injected.append("stdlib_typo")
            m = re.search(r"(^\s*)(c|a|p|x)(\s*[-+]?=\s*)", out, re.M)
            if m:
                cyr = {"c": "с", "a": "а", "p": "р", "x": "х"}[m.group(2)]
                out = out[: m.start(2)] + cyr + out[m.end(2) :]
                injected.append("cyrillic_homoglyph")

    elif variant == 1:
        # Optical l->1 / 0->o / Shift `=` instead of `+`
        if lang == "python":
            out = re.sub(r"\[\s*(\w+)\s*\+\s*1\s*\]", r"[\1 = 1]", out, count=1)
            injected.append("shift_eq_plus")
            if "sys.stdout.write" in out:
                out = out.replace("sys.stdout.write", "sys.stdoud.write", 1)
                injected.append("stdlib_typo")
            out = out.replace("\\n", "/n", 1)
            injected.append("slash_n")
        else:
            out = out.replace("\\n", "/n", 1)
            injected.append("slash_n")
            if "vector<" in out:
                out = out.replace("vector<", "vectar<", 1)
                injected.append("stdlib_typo")

    else:
        # Incomplete rename in Python or syntax CE errors in C++
        if lang == "python":
            m = re.search(r"^(\s*)for\s+([a-z_]\w*)\s+in\s+range\(", out, re.M)
            if m and m.group(2) not in ("_", "i", "j", "k"):
                old_v = m.group(2)
                out = out[: m.start(2)] + "idx_renamed" + out[m.end(2) :]
                injected.append(f"incomplete_rename:{old_v}")
            else:
                out = "ans = o\n" + out
                injected.append("optical_0_as_o")
        else:
            out = out.replace("iostream", "iostreem", 1)
            injected.append("stdlib_typo")

    return out, injected


def rename_vars_simple(code: str, lang: str, suffix: str = "_v2") -> str:
    """Simple variable renaming to test AST-plagiarism resilience."""
    if lang == "python":
        for old, new in (("ans", f"res{suffix}"), ("pref", f"ps{suffix}"), ("cur", f"tmp{suffix}"), ("cnt", f"num{suffix}")):
            code = re.sub(rf"\b{old}\b", new, code)
    else:
        for old, new in (("ans", f"res{suffix}"), ("cur", f"tmp{suffix}"), ("cnt", f"num{suffix}"), ("best", f"opt{suffix}")):
            code = re.sub(rf"\b{old}\b", new, code)
    return code


def build_datasets() -> None:
    OUT_DIR.mkdir(parents=True, exist_ok=True)
    human_by_prob = _collect_neerc_human_solutions()
    ai_by_prob = _collect_raw_ai_solutions()

    # 1. Build neerc2018_code.jsonl
    records: list[dict] = []
    for prob_name, code_letter, diff in PROBLEMS:
        for sid, lang, code in human_by_prob.get(prob_name, []):
            records.append(
                {
                    "id": sid,
                    "dataset": "neerc2018",
                    "problem_id": f"neerc2018:{prob_name}",
                    "problem_code": code_letter,
                    "difficulty": diff,
                    "language": lang,
                    "label": "human",
                    "source_model": "human_neerc",
                    "is_retyped": False,
                    "code": code,
                }
            )
        for model_name, lang, code in ai_by_prob.get(prob_name, []):
            records.append(
                {
                    "id": f"neerc_ai_{model_name}_{prob_name}_{lang}",
                    "dataset": "neerc2018",
                    "problem_id": f"neerc2018:{prob_name}",
                    "problem_code": code_letter,
                    "difficulty": diff,
                    "language": lang,
                    "label": "ai",
                    "source_model": model_name,
                    "is_retyped": False,
                    "code": code,
                }
            )
            # Also add 1 phone-retyped variant per AI solution (deterministic hash)
            digest = hashlib.md5(f"{model_name}_{prob_name}_{lang}".encode("utf-8")).digest()
            variant = int.from_bytes(digest[:4], "big") % 3
            retyped_code, injected = inject_phone_retyping_errors(code, lang, variant)
            if injected:
                records.append(
                    {
                        "id": f"neerc_retyped_{model_name}_{prob_name}_{lang}",
                        "dataset": "neerc2018_retyped",
                        "problem_id": f"neerc2018:{prob_name}",
                        "problem_code": code_letter,
                        "difficulty": diff,
                        "language": lang,
                        "label": "ai_retyped",
                        "source_model": model_name,
                        "is_retyped": True,
                        "injected_errors": injected,
                        "code": retyped_code,
                    }
                )

    neerc_out = OUT_DIR / "neerc2018_code.jsonl"
    with neerc_out.open("w", encoding="utf-8") as f:
        for r in records:
            f.write(json.dumps(r, ensure_ascii=False) + "\n")

    n_h = sum(1 for r in records if r["label"] == "human")
    n_a = sum(1 for r in records if r["label"] == "ai")
    n_r = sum(1 for r in records if r["label"] == "ai_retyped")
    print(f"[neerc2018] saved {len(records)} records (human={n_h}, ai={n_a}, ai_retyped={n_r}) to {neerc_out}")

    # 2. Build 3 realistic full-contest simulations with ground-truth cheaters
    rng = random.Random(42)

    def _make_contest(
        name: str,
        contest_format: str,
        duration_sec: float,
        n_honest: int = 24,
    ) -> dict:
        start_ts = 1767225600.0  # 2026-01-01 00:00:00 UTC
        problems_payload = [
            {"id": p, "code": c, "title": p, "difficulty": d}
            for p, c, d in PROBLEMS
        ]
        participants: list[dict] = []
        submissions: list[dict] = []
        ground_truth: dict[str, str] = {}  # user_id -> cheat_type
        sub_seq = 1

        def add_sub(uid: str, pid: str, lang: str, verdict: str, ts: float, code: str, **extra: object) -> str:
            nonlocal sub_seq
            sid = f"{name}_sub_{sub_seq}"
            sub_seq += 1
            submissions.append(
                {
                    "id": sid,
                    "user_id": uid,
                    "problem_id": pid,
                    "language": lang,
                    "verdict": verdict,
                    "score": 100.0 if verdict == "OK" else 0.0,
                    "submitted_at": ts,
                    "code": code,
                    **extra,
                }
            )
            return sid

        # Add virtual AI reference solutions (from clean gemini_hydrogen & deepseek_v4_free)
        for prob_name, _, _ in PROBLEMS:
            for model_name, lang, code in ai_by_prob.get(prob_name, []):
                if model_name in ("gemini_hydrogen", "deepseek_v4_free"):
                    add_sub(
                        uid=f"__ref_{model_name}",
                        pid=prob_name,
                        lang=lang,
                        verdict="OK",
                        ts=start_ts,
                        code=code,
                        is_reference=True,
                        reference_id=f"ref_{model_name}_{prob_name}_{lang}",
                        reference_label=f"{model_name} ({lang})",
                        reference_kind="ai",
                    )

        # Load strictly HELD-OUT real human ICPC solutions, at most 1 per unique archive problem_id
        # so two independent honest contestants NEVER receive near-identical author variants!
        extra_humans: list[tuple[str, str]] = []
        seen_archive_probs: set[str] = set()
        heldout_path = OUT_DIR / "heldout_icpc_humans.jsonl"
        if heldout_path.is_file():
            for line in heldout_path.read_text(encoding="utf-8").splitlines():
                if not line.strip():
                    continue
                obj = json.loads(line)
                pid_arch = obj.get("problem_id", "")
                if obj.get("label") == "human" and len(obj.get("code", "")) >= 120 and pid_arch not in seen_archive_probs:
                    seen_archive_probs.add(pid_arch)
                    extra_humans.append((obj["language"], obj["code"]))
        extra_idx = 0

        # Honest contestants using distinct real human solutions + realistic pacing
        for i in range(1, n_honest + 1):
            uid = f"honest_{i:02d}"
            solved = 0
            cur_t = start_ts + rng.uniform(600, duration_sec * 0.15)
            # Pick 2-3 problems (<= 72 total honest submissions so every submission uses a strictly unique archive problem)
            k_probs = rng.randint(2, 3)
            for p_idx in range(k_probs):
                prob_name, _, diff = PROBLEMS[p_idx]
                if extra_humans:
                    lang, base_code = extra_humans[extra_idx % len(extra_humans)]
                    extra_idx += 1
                else:
                    h_pool = human_by_prob.get(prob_name, [])
                    if not h_pool:
                        continue
                    _, lang, base_code = h_pool[(i + p_idx) % len(h_pool)]
                code_v = base_code
                # Honest contestants take realistic time between problems
                if duration_sec > 12 * 3600:
                    cur_t += rng.uniform(3 * 3600, 36 * 3600)
                else:
                    cur_t += rng.uniform(900, 3000)
                if cur_t >= start_ts + duration_sec * 0.88:
                    break
                # 1-2 WA attempts before OK
                if rng.random() < 0.45:
                    add_sub(uid, prob_name, lang, "WA", cur_t - 300, code_v)
                add_sub(uid, prob_name, lang, "OK", cur_t, code_v)
                solved += 1
            participants.append(
                {
                    "user_id": uid,
                    "login": uid,
                    "display_name": f"Honest User {i}",
                    "total_score": solved * 100.0,
                    "solved_count": solved,
                }
            )

        # Cheater Group 1: Peer-to-peer plagiarism pair with variable renaming (2 users across 2 problems)
        for p_idx in (0, 2):
            prob_name = PROBLEMS[p_idx][0]
            h_pool = human_by_prob.get(prob_name, [])
            if h_pool:
                _, lang, base_code = h_pool[0]
                t1 = start_ts + 2400 + p_idx * 1800
                add_sub("cheat_pair_1", prob_name, lang, "OK", t1, base_code)
                add_sub("cheat_pair_2", prob_name, lang, "OK", t1 + 420, rename_vars_simple(base_code, lang, "_copied"))
        for uid in ("cheat_pair_1", "cheat_pair_2"):
            ground_truth[uid] = "plagiarism_pair"
            participants.append({"user_id": uid, "login": uid, "display_name": uid, "total_score": 200.0, "solved_count": 2})

        # Cheater Group 2: AI reference match + cluster of 2 users using same Gemini/DeepSeek solution
        prob_ai = PROBLEMS[1][0]
        ai_pool = [x for x in ai_by_prob.get(prob_ai, []) if x[0] == "gemini_hydrogen"]
        if ai_pool:
            _, lang, ai_code = ai_pool[0]
            add_sub("cheat_ai_ref_1", prob_ai, lang, "OK", start_ts + 3000, ai_code)
            add_sub("cheat_ai_ref_2", prob_ai, lang, "OK", start_ts + 3500, rename_vars_simple(ai_code, lang, "_x"))
            for uid in ("cheat_ai_ref_1", "cheat_ai_ref_2"):
                ground_truth[uid] = "ai_reference_cluster"
                participants.append({"user_id": uid, "login": uid, "display_name": uid, "total_score": 100.0, "solved_count": 1})

        # Cheater Group 3: Phone-retyping cheater (CE with optical/Cyrillic/stdlib typo -> OK in 3 min)
        prob_ret = PROBLEMS[3][0]
        ai_ret_pool = [x for x in ai_by_prob.get(prob_ret, []) if x[1] == "python"]
        if ai_ret_pool:
            _, lang, ai_code = ai_ret_pool[0]
            bad_code, _ = inject_phone_retyping_errors(ai_code, lang, 0)
            add_sub("cheat_retype_1", prob_ret, lang, "CE", start_ts + 4200, bad_code)
            add_sub("cheat_retype_1", prob_ret, lang, "OK", start_ts + 4380, ai_code)
            ground_truth["cheat_retype_1"] = "phone_retyping"
            participants.append({"user_id": "cheat_retype_1", "login": "cheat_retype_1", "display_name": "Phone Retyper", "total_score": 100.0, "solved_count": 1})

        # Cheater Group 4: Statistical pace burst + skill inversion (struggles on A, 1-shots D/E/F in 8 minutes!)
        burst_uid = "cheat_stat_burst"
        h_easy = human_by_prob.get(PROBLEMS[0][0], [])
        if h_easy:
            _, elang, ecode = h_easy[-1]
            for att in range(4):
                add_sub(burst_uid, PROBLEMS[0][0], elang, "WA", start_ts + 1200 + att * 400, ecode)
        burst_start = start_ts + (duration_sec * 0.65 if duration_sec > 12 * 3600 else 7200)
        for offset_idx, p_idx in enumerate((3, 4, 5)):
            pname = PROBLEMS[p_idx][0]
            pool = ai_by_prob.get(pname, []) or human_by_prob.get(pname, [])
            if pool:
                _, plang, pcode = pool[-1]
                add_sub(burst_uid, pname, plang, "OK", burst_start + offset_idx * 180, pcode)
        ground_truth[burst_uid] = "stat_pace_and_inversion"
        participants.append({"user_id": burst_uid, "login": burst_uid, "display_name": "Burst Cheater", "total_score": 300.0, "solved_count": 3})

        return {
            "name": name,
            "ground_truth_cheaters": ground_truth,
            "payload": {
                "contest_id": name,
                "contest_format": contest_format,
                "duration_sec": duration_sec,
                "start_time": start_ts,
                "priority_min_score": 100.0,
                "priority_min_solved": 1,
                "problems": problems_payload,
                "participants": participants,
                "submissions": submissions,
            },
        }

    sims = [
        _make_contest("onsite_5h", "onsite", 5 * 3600.0),
        _make_contest("online_5h", "online", 5 * 3600.0),
        _make_contest("online_30d", "online", 30 * 86400.0),
    ]
    sims_out = OUT_DIR / "contest_sims.json"
    sims_out.write_text(json.dumps(sims, ensure_ascii=False), encoding="utf-8")
    print(f"[contest_sims] saved {len(sims)} realistic contest benchmarks to {sims_out}")


if __name__ == "__main__":
    build_datasets()
