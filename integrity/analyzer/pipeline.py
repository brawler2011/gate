"""End-to-end Gate Integrity ("Ban Machine") analysis pipeline.

Runs 3 deterministic, evidence-backed engines and fuses them into risk scores:
1. Plagiarism & Collusion Engine (Dolos/MOSS Winnowing over tree-sitter AST + virtual AI refs `__ref_*` + clusters)
2. Retyping / Phone-Cheating Forensics (real compiler_output diagnostics, Unicode homoglyphs, Python AST typos, CE-to-AC)
3. Statistical & Behavioral Anomaly Engine (contest-format, 5h vs 30d duration, empirical difficulty, stylometric jump)
"""

from __future__ import annotations

import collections
from typing import Any

from .ast_features import ParsedCode, parse_code
from .plagiarism_engine import run_plagiarism_engine
from .retyping_forensics import run_retyping_forensics
from .schema import (
    ContestPayload,
    IntegrityReport,
    ParticipantInput,
    SignalResult,
    SuspectResult,
)
from .stats_engine import run_stats_engine


def _combine_dimension_score(scores: list[float]) -> float:
    """Noisy-OR style saturation in 0..100 so multiple independent signals reinforce without exploding."""
    if not scores:
        return 0.0
    ordered = sorted(scores, reverse=True)
    # Primary signal + diminishing contributions from additional signals
    total = ordered[0]
    for idx, val in enumerate(ordered[1:], start=1):
        total += val * (0.45 ** idx)
    return round(min(100.0, total), 1)


def analyze_contest(payload: ContestPayload) -> IntegrityReport:
    # 1. Parse all non-empty submissions once with tree-sitter (including CE & virtual references!)
    parsed_map: dict[str, ParsedCode] = {}
    for sub in payload.submissions:
        if len(sub.code.strip()) < 25:
            continue
        parsed_map[sub.id] = parse_code(sub.code, sub.language)

    # 2. Engine 1: AST Winnowing plagiarism + clusters + virtual AI reference matches (`__ref_*`)
    pairs, clusters = run_plagiarism_engine(payload.problems, payload.submissions, parsed_map)

    # 3. Engine 2: Retyping / phone-cheating forensics
    retyping_signals = run_retyping_forensics(payload.submissions, parsed_map)

    # 4. Engine 3: Contest-format, duration (5h vs 30d), and difficulty-aware statistical anomalies
    problem_stats, stat_signals = run_stats_engine(payload, parsed_map, pairs)

    all_signals: list[SignalResult] = retyping_signals + stat_signals

    # Build lookup maps
    part_by_id: dict[str, ParticipantInput] = {p.user_id: p for p in payload.participants}
    prob_code_by_id: dict[str, str] = {p.id: p.code for p in payload.problems}

    # Aggregate per-user evidence across all 3 deterministic engines
    plag_scores: dict[str, list[float]] = collections.defaultdict(list)
    ref_ai_scores: dict[str, list[float]] = collections.defaultdict(list)
    ret_scores: dict[str, list[float]] = collections.defaultdict(list)
    anom_scores: dict[str, list[float]] = collections.defaultdict(list)

    user_reasons: dict[str, list[str]] = collections.defaultdict(list)
    user_cats: dict[str, set[str]] = collections.defaultdict(set)
    user_probs: dict[str, set[str]] = collections.defaultdict(set)
    user_ev_lines: dict[str, dict[str, set[int]]] = collections.defaultdict(lambda: collections.defaultdict(set))
    user_best_sub: dict[str, tuple[float, str]] = {}
    user_has_high_pair: set[str] = set()
    user_has_high_ref: set[str] = set()

    def _record_best(uid: str, weight: float, sid: str | None) -> None:
        if not sid:
            return
        prev = user_best_sub.get(uid)
        if prev is None or weight > prev[0]:
            user_best_sub[uid] = (weight, sid)

    # Incorporate pairs (peer-to-peer & virtual AI/author reference matches)
    for pair in pairs:
        pcode = prob_code_by_id.get(pair.problem_id, pair.problem_id)
        if pair.is_reference_match:
            uid = pair.user1_id
            sc = round(min(98.0, pair.similarity * 100.0 + (12.0 if pair.level == "HIGH" else 0.0)), 1)
            ref_kind = (pair.reference_kind or "ai").strip().lower()
            lbl = pair.reference_label or ("Авторский эталон" if ref_kind == "author" else "ИИ-эталон")
            if ref_kind == "author":
                plag_scores[uid].append(sc)
                user_cats[uid].add("Авторский эталон")
                user_reasons[uid].append(f"[{pcode}] Совпадение с авторским решением «{lbl}» ({pair.similarity*100:.0f}%)")
            else:
                ref_ai_scores[uid].append(sc)
                user_cats[uid].add("ИИ (эталон)")
                user_reasons[uid].append(f"[{pcode}] Совпадение с ИИ-эталоном «{lbl}» ({pair.similarity*100:.0f}%)")
            user_probs[uid].add(pair.problem_id)
            for r in pair.left_ranges:
                for ln in range(r.start, r.end + 1):
                    user_ev_lines[uid][pair.sub1_id].add(ln)
            _record_best(uid, sc + 10.0, pair.sub1_id)
            if pair.level == "HIGH":
                user_has_high_ref.add(uid)
        else:
            sc = round(min(98.0, pair.similarity * 100.0), 1)
            for me_u, other_u, me_sub, my_ranges in (
                (pair.user1_id, pair.user2_id, pair.sub1_id, pair.left_ranges),
                (pair.user2_id, pair.user1_id, pair.sub2_id, pair.right_ranges),
            ):
                other_login = part_by_id[other_u].login if other_u in part_by_id else other_u
                plag_scores[me_u].append(sc)
                user_cats[me_u].add("Сходство кода")
                user_probs[me_u].add(pair.problem_id)
                user_reasons[me_u].append(
                    f"[{pcode}] Структурное сходство с {other_login} (AST {pair.similarity*100:.0f}%)"
                )
                for r in my_ranges:
                    for ln in range(r.start, r.end + 1):
                        user_ev_lines[me_u][me_sub].add(ln)
                _record_best(me_u, sc, me_sub)
                if pair.level == "HIGH":
                    user_has_high_pair.add(me_u)

    # Deduplicate signals per (user_id, problem_id, kind) before scoring so repeated WA/CE attempts
    # with the same typo/pattern NEVER inflate into HIGH!
    dedup_sigs: dict[tuple[str, str, str], SignalResult] = {}
    for sig in all_signals:
        key = (sig.user_id, sig.problem_id or "", sig.kind)
        prev = dedup_sigs.get(key)
        if prev is None or sig.score > prev.score:
            dedup_sigs[key] = sig

    # Incorporate deduplicated signals from Retyping and Statistical Anomaly engines
    for sig in dedup_sigs.values():
        uid = sig.user_id
        pcode = prob_code_by_id.get(sig.problem_id, sig.problem_id) if sig.problem_id else ""
        prefix = f"[{pcode}] " if pcode else ""
        user_reasons[uid].append(f"{prefix}{sig.message}")
        if sig.problem_id:
            user_probs[uid].add(sig.problem_id)
        if sig.submission_id and sig.lines:
            user_ev_lines[uid][sig.submission_id].update(sig.lines)
        _record_best(uid, sig.score, sig.submission_id)

        if sig.category == "retyping":
            ret_scores[uid].append(sig.score)
            user_cats[uid].add("Перепечатка")
        elif sig.category == "anomaly":
            anom_scores[uid].append(sig.score)
            user_cats[uid].add("Аномалия")

    # Fuse per-user risk scores and classify HIGH / REVIEW
    all_flagged_users = (
        set(plag_scores.keys())
        | set(ref_ai_scores.keys())
        | set(ret_scores.keys())
        | set(anom_scores.keys())
    )
    is_onsite = payload.contest_format.lower() == "onsite"

    suspects: list[SuspectResult] = []
    for uid in all_flagged_users:
        p_sc = _combine_dimension_score(plag_scores.get(uid, []))
        a_sc = _combine_dimension_score(ref_ai_scores.get(uid, []))
        r_sc = _combine_dimension_score(ret_scores.get(uid, []))
        s_sc = _combine_dimension_score(anom_scores.get(uid, []))

        has_structural_evidence = (p_sc > 0.0) or (a_sc > 0.0)

        # Contest-format aware fusion:
        # - Onsite boosts retyping weight slightly; online boosts statistical anomaly weight slightly
        w_ret = 1.08 if is_onsite else 0.90
        w_anom = 0.85 if is_onsite else 1.10
        dim_vals = sorted([p_sc, a_sc, min(100.0, r_sc * w_ret), min(100.0, s_sc * w_anom)], reverse=True)
        fused = min(100.0, round(dim_vals[0] + 0.35 * dim_vals[1] + 0.15 * dim_vals[2], 1))
        if not has_structural_evidence:
            # Strict safety invariant: standalone retyping/behavioral signals without structural
            # AST plagiarism or reference match can NEVER reach HIGH (capped at REVIEW, <= 65.0).
            fused = min(65.0, fused)

        # Calibrated threshold to suppress single weak noise signals
        active_dims = sum(1 for v in (p_sc, a_sc, r_sc, s_sc) if v >= 28.0)
        if fused < 32.0 and active_dims == 0:
            continue

        is_high = has_structural_evidence and (
            uid in user_has_high_pair
            or uid in user_has_high_ref
            or max(p_sc, a_sc) >= 72.0
            or (max(p_sc, a_sc) >= 45.0 and active_dims >= 2 and fused >= 62.0)
        )

        part = part_by_id.get(uid)
        total_score = part.total_score if part else 0.0
        solved_count = part.solved_count if part else 0
        priority = (
            (payload.priority_min_solved > 0 and solved_count >= payload.priority_min_solved)
            or (payload.priority_min_score > 0 and total_score >= payload.priority_min_score)
            or (payload.priority_min_solved == 0 and payload.priority_min_score == 0)
        )

        ev_map = {sid: sorted(lns) for sid, lns in user_ev_lines.get(uid, {}).items() if lns}
        dedup_reasons = list(dict.fromkeys(user_reasons.get(uid, [])))[:12]

        suspects.append(
            SuspectResult(
                user_id=uid,
                login=part.login if part else uid,
                display_name=part.display_name if part else "",
                level="HIGH" if is_high else "REVIEW",
                priority=priority,
                total_score=total_score,
                solved_count=solved_count,
                risk_score=fused,
                plagiarism_score=p_sc,
                ai_score=a_sc,
                retyping_score=r_sc,
                anomaly_score=s_sc,
                categories=sorted(user_cats.get(uid, set())),
                problem_ids=sorted(user_probs.get(uid, set())),
                reasons=dedup_reasons,
                best_submission_id=user_best_sub[uid][1] if uid in user_best_sub else None,
                evidence_by_sub=ev_map,
            )
        )

    # Sort: Priority first -> HIGH before REVIEW -> highest risk_score -> total_score
    suspects.sort(
        key=lambda s: (
            0 if s.priority else 1,
            0 if s.level == "HIGH" else 1,
            -s.risk_score,
            -s.total_score,
            s.login,
        )
    )

    prio_suspects = [s for s in suspects if s.priority]
    summary: dict[str, Any] = {
        "total_submissions": sum(1 for s in payload.submissions if not s.is_reference),
        "reference_submissions": sum(1 for s in payload.submissions if s.is_reference),
        "total_participants": len(payload.participants),
        "suspects_total": len(suspects),
        "suspects_high": sum(1 for s in suspects if s.level == "HIGH"),
        "suspects_review": sum(1 for s in suspects if s.level == "REVIEW"),
        "priority_high": sum(1 for s in prio_suspects if s.level == "HIGH"),
        "priority_review": sum(1 for s in prio_suspects if s.level == "REVIEW"),
        "pairs_total": len(pairs),
        "pairs_high": sum(1 for p in pairs if p.level == "HIGH"),
        "reference_matches": sum(1 for p in pairs if p.is_reference_match),
        "clusters_total": len(clusters),
        "signals_total": len(all_signals),
    }

    return IntegrityReport(
        contest_id=payload.contest_id,
        contest_format=payload.contest_format,
        summary=summary,
        problem_stats=problem_stats,
        suspects=suspects,
        pairs=pairs,
        clusters=clusters,
        signals=all_signals,
    )
