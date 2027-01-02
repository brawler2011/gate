"""Fast, deterministic benchmark for the 3-engine Gate Integrity ("Ban Machine") sidecar.

Evaluates:
  1. Full Western IR-Plag Java plagiarism benchmark (all 460 pairs, no truncation).
  2. Integration Contest Simulations (`onsite_5h`, `online_5h`, `online_30d`) using
     verified accepted/main ICPC human solutions (max 1 per archive problem) and
     virtual AI reference solutions (`__ref_*`) from Gemini Hydrogen & DeepSeek V4 Free.
"""

from __future__ import annotations

import json
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT))

from analyzer.ast_features import parse_code
from analyzer.pipeline import analyze_contest
from analyzer.plagiarism_engine import run_plagiarism_engine
from analyzer.schema import ContestPayload, ProblemInput, SubmissionInput

DATA_DIR = Path(__file__).parent / "data"
BENCH_MD = ROOT / "BENCHMARK.md"


def _pr_f1_fpr(y_true: list[int], y_pred: list[int]) -> tuple[float, float, float, float]:
    tp = sum(1 for t, p in zip(y_true, y_pred) if t == 1 and p == 1)
    fp = sum(1 for t, p in zip(y_true, y_pred) if t == 0 and p == 1)
    fn = sum(1 for t, p in zip(y_true, y_pred) if t == 1 and p == 0)
    tn = sum(1 for t, p in zip(y_true, y_pred) if t == 0 and p == 0)
    prec = tp / max(tp + fp, 1)
    rec = tp / max(tp + fn, 1)
    f1 = (2 * prec * rec / (prec + rec)) if (prec + rec) > 0 else 0.0
    fpr = fp / max(fp + tn, 1)
    return prec, rec, f1, fpr


def main() -> None:
    # 1. Full Western IR-Plag benchmark (all pairs, no truncation)
    ir_plag_dir = DATA_DIR / "ir_plag"
    ir_plag_metrics: dict[str, float] | None = None
    if ir_plag_dir.is_dir():
        y_p_true: list[int] = []
        y_p_pred: list[int] = []
        case_dirs = sorted({p.parent for p in ir_plag_dir.rglob("original") if p.is_dir()})
        for cdir in case_dirs:
            orig_files = list((cdir / "original").rglob("*.java"))
            plag_files = list((cdir / "plagiarized").rglob("*.java")) if (cdir / "plagiarized").is_dir() else []
            nonp_files = list((cdir / "non-plagiarized").rglob("*.java")) if (cdir / "non-plagiarized").is_dir() else []
            if not orig_files or not (plag_files and nonp_files):
                continue
            orig_f = orig_files[0]
            subs_ir: list[SubmissionInput] = [
                SubmissionInput(
                    id="orig",
                    user_id="orig",
                    problem_id=cdir.name,
                    language="java",
                    verdict="OK",
                    submitted_at=100,
                    code=orig_f.read_text(encoding="utf-8", errors="replace"),
                )
            ]
            gt_plag: set[str] = set()
            gt_nonp: set[str] = set()
            for idx, pf in enumerate(plag_files):
                uid = f"plag_{idx}"
                gt_plag.add(uid)
                subs_ir.append(
                    SubmissionInput(
                        id=uid,
                        user_id=uid,
                        problem_id=cdir.name,
                        language="java",
                        verdict="OK",
                        submitted_at=200 + idx,
                        code=pf.read_text(encoding="utf-8", errors="replace"),
                    )
                )
            for idx, nf in enumerate(nonp_files):
                uid = f"nonp_{idx}"
                gt_nonp.add(uid)
                subs_ir.append(
                    SubmissionInput(
                        id=uid,
                        user_id=uid,
                        problem_id=cdir.name,
                        language="java",
                        verdict="OK",
                        submitted_at=300 + idx,
                        code=nf.read_text(encoding="utf-8", errors="replace"),
                    )
                )
            pmap = {s.id: parse_code(s.code, "java") for s in subs_ir}
            ir_pairs, _ = run_plagiarism_engine([ProblemInput(id=cdir.name, code=cdir.name)], subs_ir, pmap)
            matched = {p.user2_id if p.user1_id == "orig" else p.user1_id for p in ir_pairs if "orig" in (p.user1_id, p.user2_id)}
            for uid in gt_plag:
                y_p_true.append(1)
                y_p_pred.append(1 if uid in matched else 0)
            for uid in gt_nonp:
                y_p_true.append(0)
                y_p_pred.append(1 if uid in matched else 0)
        if y_p_true:
            prec, rec, f1, fpr = _pr_f1_fpr(y_p_true, y_p_pred)
            ir_plag_metrics = {
                "cases": len(case_dirs),
                "pairs_eval": len(y_p_true),
                "precision": prec,
                "recall": rec,
                "f1": f1,
                "fpr": fpr,
            }
            print(
                f"[IR-Plag FULL] cases={ir_plag_metrics['cases']} pairs={ir_plag_metrics['pairs_eval']} "
                f"P={prec:.3f} R={rec:.3f} F1={f1:.3f} FPR={fpr:.3f}"
            )

    # 2. Integration Contest Simulations (honest users = verified accepted/main ICPC humans)
    sims_path = DATA_DIR / "contest_sims.json"
    sim_results: list[dict] = []
    if sims_path.is_file():
        sims = json.loads(sims_path.read_text(encoding="utf-8"))
        for sim in sims:
            payload = ContestPayload.from_dict(sim["payload"])
            report = analyze_contest(payload)
            gt = set(sim["ground_truth_cheaters"].keys())
            flagged = {s.user_id for s in report.suspects}
            flagged_high = {s.user_id for s in report.suspects if s.level == "HIGH"}
            honest_all = {p.user_id for p in payload.participants if p.user_id not in gt}
            tp = len(gt & flagged)
            fp = len(honest_all & flagged)
            fp_high = len(honest_all & flagged_high)
            sim_results.append(
                {
                    "name": sim["name"],
                    "format": payload.contest_format,
                    "duration_h": round(payload.duration_sec / 3600.0, 1),
                    "gt_cheaters": len(gt),
                    "tp": tp,
                    "tp_high": len(gt & flagged_high),
                    "fp": fp,
                    "fp_high": fp_high,
                    "honest_n": len(honest_all),
                    "fpr": fp / max(len(honest_all), 1),
                    "clusters": len(report.clusters),
                    "ref_matches": report.summary["reference_matches"],
                }
            )
            print(
                f"[sim {sim['name']}] TP={tp}/{len(gt)} (HIGH={len(gt & flagged_high)}), "
                f"FP={fp}/{len(honest_all)} (HIGH_FP={fp_high}), "
                f"clusters={len(report.clusters)}, ref_matches={report.summary['reference_matches']}"
            )

    # 3. Write clean, honest BENCHMARK.md
    lines = [
        "# Gate Integrity («Ban Machine») — Benchmark Report",
        "",
        "## 1. Architecture (3 Deterministic, Evidence-Backed Engines)",
        "Standalone probabilistic ML AI-code classification was intentionally removed after independent audit showed public Human-vs-AI datasets are confounded by formatting and prompt shortcuts. Every alert in Gate Integrity is backed by verifiable, inspectable evidence:",
        "",
        "1. **AST Winnowing Plagiarism & Collusion Engine** (`tree-sitter` canonical AST tokens, IDF-weighted fingerprints, connected collusion clusters, and **virtual AI reference participants `__ref_*`** — works across C, C++, Python, Java, Go, C#, Rust, Kotlin, JS/TS, Pascal, Ruby, including broken CE code).",
        "2. **Retyping / Phone-Cheating Forensics** (real `compiler_output` diagnostics, Cyrillic homoglyphs inside AST identifiers, Python AST dead-write/incomplete-rename typos, language-vs-compiler mismatch, CE-to-AC burst and multi-error CE dumps).",
        "3. **Contest-Format & Difficulty-Aware Statistical Anomaly Engine** (adapts to onsite vs online and 5h vs 30d duration via sessionized solve bursts, empirical difficulty, skill inversion, and intra-user AST stylometric discontinuity).",
        "",
        "## 2. Full Western IR-Plag Plagiarism Benchmark (All Pairs, No Truncation)",
        "| Cases | Evaluated Pairs | Precision | Recall | F1 | FPR |",
        "|---:|---:|---:|---:|---:|---:|",
        (
            f"| {ir_plag_metrics['cases']} | {ir_plag_metrics['pairs_eval']} | "
            f"**{ir_plag_metrics['precision']:.3f}** | {ir_plag_metrics['recall']:.3f} | "
            f"{ir_plag_metrics['f1']:.3f} | {ir_plag_metrics['fpr']:.3f} |"
            if ir_plag_metrics
            else "| — | — | — | — | — | — |"
        ),
        "",
        "## 3. Integration Contest Simulations (Honest Users = Verified ICPC Accepted Solutions, 1 per Archive Problem)",
        "| Contest | Format | Duration | Cheaters Caught (TP) | HIGH | Honest FP (HIGH FP) | FPR | Clusters | Ref AI Matches |",
        "|---|---|---:|---:|---:|---:|---:|---:|---:|",
    ]
    for sr in sim_results:
        lines.append(
            f"| `{sr['name']}` | {sr['format']} | {sr['duration_h']}h | {sr['tp']}/{sr['gt_cheaters']} | "
            f"{sr['tp_high']} | {sr['fp']}/{sr['honest_n']} ({sr['fp_high']}) | {sr['fpr']:.3f} | {sr['clusters']} | {sr['ref_matches']} |"
        )
    lines.append("")
    BENCH_MD.write_text("\n".join(lines), encoding="utf-8")
    print(f"[report] wrote {BENCH_MD}")


if __name__ == "__main__":
    main()
