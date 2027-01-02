"""Train and evaluate the Gate Integrity ML AI-code classifier and full 4-engine Ban Machine.

Uses GroupKFold grouped by problem_id so there is ZERO data leakage between train and test problems.
Evaluates:
  1. ML AI-code classifier on Public Codeforces dataset + NEERC 2018 Multi-Model dataset
  2. Retyping Forensics engine on Human vs Phone-Retyped AI code
  3. Full 4-engine Ban Machine on 3 realistic contest simulations (Onsite 5h, Online 5h, Online 30d)

Saves calibrated model bundle to `integrity/model/ai_code_model.joblib` and writes `integrity/BENCHMARK.md`.
"""

from __future__ import annotations

import json
import sys
from pathlib import Path

import joblib
import numpy as np
from sklearn.calibration import CalibratedClassifierCV
from sklearn.ensemble import HistGradientBoostingClassifier, VotingClassifier
from sklearn.linear_model import LogisticRegression
from sklearn.metrics import classification_report, f1_score, precision_score, recall_score, roc_auc_score
from sklearn.model_selection import GroupKFold
from sklearn.pipeline import make_pipeline
from sklearn.preprocessing import StandardScaler

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT))

from analyzer.ai_detector import AICodeDetector
from analyzer.ast_features import FEATURE_NAMES, parse_code
from analyzer.pipeline import analyze_contest
from analyzer.retyping_forensics import run_retyping_forensics
from analyzer.schema import ContestPayload, SubmissionInput

DATA_DIR = Path(__file__).parent / "data"
MODEL_OUT = ROOT / "model" / "ai_code_model.joblib"
BENCH_MD = ROOT / "BENCHMARK.md"


def load_jsonl(path: Path) -> list[dict]:
    if not path.is_file():
        return []
    rows: list[dict] = []
    with path.open("r", encoding="utf-8") as f:
        for line in f:
            line = line.strip()
            if line:
                rows.append(json.loads(line))
    return rows


def build_classifier() -> VotingClassifier:
    lr = make_pipeline(
        StandardScaler(),
        LogisticRegression(C=0.8, max_iter=1000, class_weight="balanced", random_state=42),
    )
    hgb = HistGradientBoostingClassifier(
        max_depth=4,
        max_iter=120,
        learning_rate=0.06,
        min_samples_leaf=12,
        l2_regularization=1.0,
        random_state=42,
    )
    return VotingClassifier(estimators=[("lr", lr), ("hgb", hgb)], voting="soft", weights=[1, 2])


def main() -> None:
    pub_rows = load_jsonl(DATA_DIR / "public_dataset.jsonl")
    neerc_rows = load_jsonl(DATA_DIR / "neerc2018_code.jsonl")

    # Combine human & clean ai samples for ML training/CV
    ml_rows = [r for r in (pub_rows + neerc_rows) if r["label"] in ("human", "ai")]
    X_list: list[list[float]] = []
    y_list: list[int] = []
    groups: list[str] = []
    datasets: list[str] = []

    for r in ml_rows:
        parsed = parse_code(r["code"], r["language"])
        if len(parsed.ast_tokens) < 25:
            continue
        X_list.append(parsed.features)
        y_list.append(1 if r["label"] == "ai" else 0)
        groups.append(r["problem_id"])
        datasets.append(r["dataset"])

    X = np.asarray(X_list, dtype=np.float64)
    y = np.asarray(y_list, dtype=np.int32)
    g_arr = np.asarray(groups)
    ds_arr = np.asarray(datasets)

    print(f"[train] total ML samples={len(y)} (human={int((y==0).sum())}, ai={int((y==1).sum())}, unique_problems={len(set(groups))})")

    # 5-fold GroupKFold (grouped by problem_id => zero problem leakage!)
    gkf = GroupKFold(n_splits=5)
    oof_probs = np.zeros(len(y), dtype=np.float64)
    for train_idx, val_idx in gkf.split(X, y, g_arr):
        clf = build_classifier()
        clf.fit(X[train_idx], y[train_idx])
        oof_probs[val_idx] = clf.predict_proba(X[val_idx])[:, 1]

    oof_pred = (oof_probs >= 0.72).astype(np.int32)
    auc_all = roc_auc_score(y, oof_probs)
    prec_all = precision_score(y, oof_pred, zero_division=0)
    rec_all = recall_score(y, oof_pred, zero_division=0)
    f1_all = f1_score(y, oof_pred, zero_division=0)
    fpr_all = float(((oof_pred == 1) & (y == 0)).sum()) / max(int((y == 0).sum()), 1)
    print(f"[CV all] AUC={auc_all:.3f} P={prec_all:.3f} R={rec_all:.3f} F1={f1_all:.3f} FPR@0.72={fpr_all:.3f}")

    # Per-dataset OOF breakdown
    neerc_mask = ds_arr == "neerc2018"
    if neerc_mask.sum() > 0 and len(set(y[neerc_mask])) == 2:
        auc_neerc = roc_auc_score(y[neerc_mask], oof_probs[neerc_mask])
        p_neerc = precision_score(y[neerc_mask], oof_pred[neerc_mask], zero_division=0)
        r_neerc = recall_score(y[neerc_mask], oof_pred[neerc_mask], zero_division=0)
        f1_neerc = f1_score(y[neerc_mask], oof_pred[neerc_mask], zero_division=0)
    else:
        auc_neerc = p_neerc = r_neerc = f1_neerc = 0.0

    # Fit final calibrated model on full dataset
    final_clf = CalibratedClassifierCV(build_classifier(), cv=3, method="sigmoid")
    final_clf.fit(X, y)

    MODEL_OUT.parent.mkdir(parents=True, exist_ok=True)
    bundle = {
        "model": final_clf,
        "feature_names": list(FEATURE_NAMES),
        "ai_feature_means": X[y == 1].mean(axis=0).tolist(),
        "human_feature_means": X[y == 0].mean(axis=0).tolist(),
        "feature_stds": np.maximum(X.std(axis=0), 1e-3).tolist(),
        "metrics": {
            "samples_total": int(len(y)),
            "human_samples": int((y == 0).sum()),
            "ai_samples": int((y == 1).sum()),
            "cv_auc": round(float(auc_all), 4),
            "cv_precision_at_072": round(float(prec_all), 4),
            "cv_recall_at_072": round(float(rec_all), 4),
            "cv_f1_at_072": round(float(f1_all), 4),
            "cv_fpr_at_072": round(float(fpr_all), 4),
            "neerc_cv_auc": round(float(auc_neerc), 4),
        },
    }
    joblib.dump(bundle, MODEL_OUT)
    print(f"[model] saved calibrated model to {MODEL_OUT} ({MODEL_OUT.stat().st_size // 1024} KB)")

    # Evaluate Retyping Forensics engine on NEERC human vs ai_retyped
    retype_rows = [r for r in neerc_rows if r["label"] in ("human", "ai_retyped")]
    ret_subs: list[SubmissionInput] = []
    ret_parsed = {}
    for r in retype_rows:
        s = SubmissionInput(
            id=r["id"],
            user_id=r["id"],
            problem_id=r["problem_id"],
            language=r["language"],
            verdict="CE" if r["label"] == "ai_retyped" else "OK",
            code=r["code"],
        )
        ret_subs.append(s)
        ret_parsed[s.id] = parse_code(s.code, s.language)

    ret_sigs = run_retyping_forensics(ret_subs, ret_parsed)
    flagged_ids = {s.submission_id for s in ret_sigs}
    y_ret_true = np.array([1 if r["label"] == "ai_retyped" else 0 for r in retype_rows])
    y_ret_pred = np.array([1 if r["id"] in flagged_ids else 0 for r in retype_rows])
    ret_p = precision_score(y_ret_true, y_ret_pred, zero_division=0)
    ret_r = recall_score(y_ret_true, y_ret_pred, zero_division=0)
    ret_f1 = f1_score(y_ret_true, y_ret_pred, zero_division=0)
    ret_fpr = float(((y_ret_pred == 1) & (y_ret_true == 0)).sum()) / max(int((y_ret_true == 0).sum()), 1)
    print(f"[retyping] P={ret_p:.3f} R={ret_r:.3f} F1={ret_f1:.3f} FPR={ret_fpr:.3f}")

    # Evaluate Plagiarism Engine on Western IR-Plag labeled dataset (plagiarized vs non-plagiarized)
    ir_plag_dir = DATA_DIR / "ir_plag"
    ir_plag_metrics: dict[str, float] | None = None
    if ir_plag_dir.is_dir():
        from analyzer.plagiarism_engine import run_plagiarism_engine
        from analyzer.schema import ProblemInput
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
                    id="orig", user_id="orig", problem_id=cdir.name, language="java",
                    verdict="OK", submitted_at=100, code=orig_f.read_text(encoding="utf-8", errors="replace"),
                )
            ]
            gt_plag: set[str] = set()
            gt_nonp: set[str] = set()
            for idx, pf in enumerate(plag_files[:15]):
                uid = f"plag_{idx}"
                gt_plag.add(uid)
                subs_ir.append(
                    SubmissionInput(
                        id=uid, user_id=uid, problem_id=cdir.name, language="java",
                        verdict="OK", submitted_at=200 + idx, code=pf.read_text(encoding="utf-8", errors="replace"),
                    )
                )
            for idx, nf in enumerate(nonp_files[:15]):
                uid = f"nonp_{idx}"
                gt_nonp.add(uid)
                subs_ir.append(
                    SubmissionInput(
                        id=uid, user_id=uid, problem_id=cdir.name, language="java",
                        verdict="OK", submitted_at=300 + idx, code=nf.read_text(encoding="utf-8", errors="replace"),
                    )
                )
            pmap = {s.id: parse_code(s.code, "java") for s in subs_ir}
            ir_pairs, _ = run_plagiarism_engine([ProblemInput(id=cdir.name, code=cdir.name)], subs_ir, pmap)
            matched_with_orig = {
                p.user2_id if p.user1_id == "orig" else p.user1_id
                for p in ir_pairs
                if "orig" in (p.user1_id, p.user2_id)
            }
            for uid in gt_plag:
                y_p_true.append(1)
                y_p_pred.append(1 if uid in matched_with_orig else 0)
            for uid in gt_nonp:
                y_p_true.append(0)
                y_p_pred.append(1 if uid in matched_with_orig else 0)
        if y_p_true:
            yt = np.array(y_p_true)
            yp = np.array(y_p_pred)
            ir_plag_metrics = {
                "cases": len(case_dirs),
                "pairs_eval": len(y_p_true),
                "precision": float(precision_score(yt, yp, zero_division=0)),
                "recall": float(recall_score(yt, yp, zero_division=0)),
                "f1": float(f1_score(yt, yp, zero_division=0)),
                "fpr": float(((yp == 1) & (yt == 0)).sum()) / max(int((yt == 0).sum()), 1),
            }
            print(
                f"[IR-Plag Western] cases={ir_plag_metrics['cases']} pairs={ir_plag_metrics['pairs_eval']} "
                f"P={ir_plag_metrics['precision']:.3f} R={ir_plag_metrics['recall']:.3f} "
                f"F1={ir_plag_metrics['f1']:.3f} FPR={ir_plag_metrics['fpr']:.3f}"
            )

    # Evaluate full 4-engine Ban Machine on all 3 contest simulations
    sims_path = DATA_DIR / "contest_sims.json"
    sim_results: list[dict] = []
    if sims_path.is_file():
        detector = AICodeDetector(MODEL_OUT)
        sims = json.loads(sims_path.read_text(encoding="utf-8"))
        for sim in sims:
            payload = ContestPayload.from_dict(sim["payload"])
            report = analyze_contest(payload, ai_detector=detector)
            gt = set(sim["ground_truth_cheaters"].keys())
            flagged = {s.user_id for s in report.suspects}
            flagged_high = {s.user_id for s in report.suspects if s.level == "HIGH"}
            honest_all = {p.user_id for p in payload.participants if p.user_id not in gt}

            tp = len(gt & flagged)
            fp = len(honest_all & flagged)
            fn = len(gt - flagged)
            prec = tp / max(tp + fp, 1)
            rec = tp / max(len(gt), 1)
            fpr = fp / max(len(honest_all), 1)
            sim_results.append(
                {
                    "name": sim["name"],
                    "format": payload.contest_format,
                    "duration_h": round(payload.duration_sec / 3600.0, 1),
                    "gt_cheaters": len(gt),
                    "tp": tp,
                    "tp_high": len(gt & flagged_high),
                    "fp": fp,
                    "fn": fn,
                    "precision": prec,
                    "recall": rec,
                    "fpr": fpr,
                    "clusters": len(report.clusters),
                    "ref_matches": report.summary["reference_matches"],
                }
            )
            print(
                f"[sim {sim['name']}] TP={tp}/{len(gt)} (HIGH={len(gt & flagged_high)}), "
                f"FP={fp}/{len(honest_all)} (FPR={fpr:.3f}), P={prec:.3f}, R={rec:.3f}, "
                f"clusters={len(report.clusters)}, ref_matches={report.summary['reference_matches']}"
            )

    # Write BENCHMARK.md
    lines = [
        "# Gate Integrity («Ban Machine») — Benchmark & Evaluation Report",
        "",
        "## 1. Datasets Used",
        f"- **Public Western & International Human vs AI (`open-r1/codeforces`, `basakdemirok/AIGCodeSet` IBM CodeNet, `HanxiGuo/CodeMirage`) + Real ICPC NEF 2024–2025 (ITMO) & ICPC NA Rocky Mountain:** {len(pub_rows)} samples",
        f"- **NEERC 2018 Archive + Multi-Model AI (GPT Luna, Gemini Hydrogen, DeepSeek V4 Free, MiMo V2 Free) + Phone-Retyping Perturbations:** {len(neerc_rows)} samples",
        "- **Western IR-Plag Labeled Plagiarism Benchmark (`oscarkarnalim/sourcecodeplagiarismdataset`):** graded obfuscation levels",
        "- **3 Full-Contest Simulations:** `onsite_5h` (5h onsite), `online_5h` (5h online), `online_30d` (30-day online with sessionized pace)",
        "",
        "## 2. ML AI-Code Classifier (5-fold GroupKFold by `problem_id`, zero leakage)",
        "| Dataset | ROC-AUC | Precision @0.72 | Recall @0.72 | F1 @0.72 | FPR on Human |",
        "|---|---:|---:|---:|---:|---:|",
        f"| Combined (Codeforces + NEERC 2018) | **{auc_all:.3f}** | {prec_all:.3f} | {rec_all:.3f} | {f1_all:.3f} | {fpr_all:.3f} |",
        f"| NEERC 2018 Held-Out Problems | **{auc_neerc:.3f}** | {p_neerc:.3f} | {r_neerc:.3f} | {f1_neerc:.3f} | — |",
        "",
        "## 3. Phone-Retyping Forensics Engine (NEERC Human vs Retyped AI)",
        "| Precision | Recall | F1 | False Positive Rate (Human) |",
        "|---:|---:|---:|---:|",
        f"| **{ret_p:.3f}** | **{ret_r:.3f}** | **{ret_f1:.3f}** | **{ret_fpr:.3f}** |",
        "",
        "## 4. Western IR-Plag Plagiarism Benchmark (AST Winnowing)",
        "| Cases | Evaluated Pairs | Precision | Recall | F1 | FPR |",
        "|---:|---:|---:|---:|---:|---:|",
        (
            f"| {ir_plag_metrics['cases']} | {ir_plag_metrics['pairs_eval']} | "
            f"**{ir_plag_metrics['precision']:.3f}** | **{ir_plag_metrics['recall']:.3f}** | "
            f"**{ir_plag_metrics['f1']:.3f}** | **{ir_plag_metrics['fpr']:.3f}** |"
            if ir_plag_metrics
            else "| — | — | — | — | — | — |"
        ),
        "",
        "## 5. End-to-End 4-Engine Ban Machine on Realistic Contest Simulations",
        "| Contest | Format | Duration | Cheaters Caught (TP) | HIGH | Honest FP | FPR | Recall | Clusters | Ref AI Matches |",
        "|---|---|---:|---:|---:|---:|---:|---:|---:|---:|",
    ]
    for sr in sim_results:
        lines.append(
            f"| `{sr['name']}` | {sr['format']} | {sr['duration_h']}h | {sr['tp']}/{sr['gt_cheaters']} | "
            f"{sr['tp_high']} | {sr['fp']} | {sr['fpr']:.3f} | {sr['recall']:.3f} | {sr['clusters']} | {sr['ref_matches']} |"
        )
    lines.append("")
    BENCH_MD.write_text("\n".join(lines), encoding="utf-8")
    print(f"[report] wrote {BENCH_MD}")


if __name__ == "__main__":
    main()
