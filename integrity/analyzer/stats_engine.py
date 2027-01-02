"""Contest-format, duration (5h vs 30d), and difficulty-aware statistical anomaly engine.

Computes empirical problem difficulty and detects behavioral anomalies without hardcoded rules:
1. Empirical problem difficulty (solve rate + median attempts + explicit difficulty override)
2. Difficulty-weighted skill inversion (struggling on easy problems, 1-shotting hard problems)
3. Duration-aware pace outliers:
   - Short contests (<=12h): robust MAD z-score on difficulty-adjusted inter-solve intervals
   - Long / 30-day online contests: sessionized burst detection (splits user timeline into
     active coding sessions separated by >=2h idle gaps, then detects inhuman solve velocity
     within a session relative to problem difficulty)
4. Intra-user stylometric discontinuity (cosine + standardized L2 distance of a submission's
   42-dim tree-sitter AST/style vector vs the user's own baseline across other problems!)
5. Late-contest cold dump (first attempt on a hard problem in final 10% of contest -> immediate AC)
6. Multi-problem collusion corroboration across plagiarism pairs
"""

from __future__ import annotations

import collections
import math
import statistics

from .ast_features import FEATURE_NAMES, ParsedCode
from .schema import (
    ContestPayload,
    PairResult,
    ProblemStatResult,
    SignalResult,
    SubmissionInput,
)

# Feature names in ast_features.FEATURE_NAMES that capture personal coding style
# (language, line length, comments, func density, identifier naming, fast I/O, guards, macros)
_STYLE_FEATURE_NAMES = (
    "lang_is_py",
    "lang_is_cpp",
    "mean_line_len",
    "comment_line_ratio",
    "sentence_comment_ratio",
    "func_def_per_100_lines",
    "ident_mean_len",
    "ident_single_char_ratio",
    "ident_snake_case_ratio",
    "ident_camel_case_ratio",
    "type_annotation_count",
    "fast_io_score",
    "defensive_guard_score",
    "cp_macro_density",
)
_STYLE_INDICES = [FEATURE_NAMES.index(name) for name in _STYLE_FEATURE_NAMES]


def _is_ac(verdict: str) -> bool:
    return (verdict or "").strip().upper() in ("OK", "AC", "ACCEPTED")


def _robust_mad(values: list[float]) -> tuple[float, float]:
    if not values:
        return 0.0, 1.0
    med = statistics.median(values)
    abs_devs = [abs(v - med) for v in values]
    mad = statistics.median(abs_devs)
    # 1.4826 scales MAD to match normal std; floor prevents division by zero
    sigma = max(1.4826 * mad, 1e-6)
    return med, sigma


def compute_problem_stats(payload: ContestPayload) -> dict[str, ProblemStatResult]:
    """Compute empirical difficulty (0..1, 1=hardest) from solve rates + explicit difficulty."""
    real_subs = [s for s in payload.submissions if not s.is_reference]
    total_active_users = max(len({s.user_id for s in real_subs}), 1)

    by_prob: dict[str, list[SubmissionInput]] = collections.defaultdict(list)
    for s in real_subs:
        by_prob[s.problem_id].append(s)

    # Normalize explicit difficulties if provided on problems
    explicit_vals = [p.difficulty for p in payload.problems if p.difficulty is not None]
    exp_min = min(explicit_vals) if explicit_vals else 0.0
    exp_max = max(explicit_vals) if explicit_vals else 10.0
    exp_span = max(exp_max - exp_min, 1e-6)

    stats: dict[str, ProblemStatResult] = {}
    for p in payload.problems:
        psubs = by_prob.get(p.id, [])
        attempted_users = {s.user_id for s in psubs}
        by_u: dict[str, list[SubmissionInput]] = collections.defaultdict(list)
        for s in psubs:
            by_u[s.user_id].append(s)

        solved_users = 0
        attempts_to_ac: list[float] = []
        solve_offsets: list[float] = []
        for u_subs in by_u.values():
            u_subs.sort(key=lambda x: x.submitted_at)
            for idx, s in enumerate(u_subs, start=1):
                if _is_ac(s.verdict):
                    solved_users += 1
                    attempts_to_ac.append(float(idx))
                    if payload.start_time > 0 and s.submitted_at >= payload.start_time:
                        solve_offsets.append(s.submitted_at - payload.start_time)
                    break

        solve_rate = solved_users / total_active_users
        med_att = statistics.median(attempts_to_ac) if attempts_to_ac else 5.0
        med_off = statistics.median(solve_offsets) if solve_offsets else payload.duration_sec * 0.5

        # Empirical difficulty combines (1 - solve_rate) with normalized attempt count
        emp_diff = 0.75 * (1.0 - solve_rate) + 0.25 * min(1.0, (med_att - 1.0) / 5.0)
        if p.difficulty is not None:
            norm_exp = (p.difficulty - exp_min) / exp_span if len(explicit_vals) >= 2 else min(1.0, p.difficulty / 10.0)
            # Blend explicit difficulty (60%) with empirical difficulty (40%)
            emp_diff = 0.60 * norm_exp + 0.40 * emp_diff

        stats[p.id] = ProblemStatResult(
            problem_id=p.id,
            code=p.code,
            solved_users=solved_users,
            attempted_users=len(attempted_users),
            solve_rate=round(solve_rate, 4),
            empirical_difficulty=round(max(0.0, min(1.0, emp_diff)), 4),
            median_attempts_to_ac=round(med_att, 2),
            median_solve_offset_sec=round(med_off, 1),
        )

    return stats


def run_stats_engine(
    payload: ContestPayload,
    parsed_map: dict[str, ParsedCode],
    pairs: list[PairResult],
) -> tuple[list[ProblemStatResult], list[SignalResult]]:
    """Run statistical & behavioral anomaly detection adapted to contest format, duration, and difficulty."""
    pstats = compute_problem_stats(payload)
    signals: list[SignalResult] = []

    real_subs = [s for s in payload.submissions if not s.is_reference]
    by_user: dict[str, list[SubmissionInput]] = collections.defaultdict(list)
    for s in real_subs:
        by_user[s.user_id].append(s)
    for u_subs in by_user.values():
        u_subs.sort(key=lambda s: s.submitted_at)

    is_long_contest = payload.duration_sec > 12 * 3600  # >12h => multi-day / 30-day online contest

    # --- 1. Multi-problem collusion pairs (strongest statistical corroborator) ---
    pair_probs: dict[tuple[str, str], set[str]] = collections.defaultdict(set)
    for p in pairs:
        if p.is_reference_match:
            continue
        ukey = (min(p.user1_id, p.user2_id), max(p.user1_id, p.user2_id))
        pair_probs[ukey].add(p.problem_id)

    for (u1, u2), probs in pair_probs.items():
        if len(probs) >= 2:
            codes = sorted(pstats[pid].code if pid in pstats else pid for pid in probs)
            msg = f"Повторяющееся совпадение решений с одним и тем же участником сразу в {len(probs)} задачах ({', '.join(codes)})"
            for uid in (u1, u2):
                signals.append(
                    SignalResult(
                        user_id=uid,
                        submission_id=None,
                        problem_id=None,
                        category="anomaly",
                        kind="multi_problem_collusion",
                        severity="HIGH",
                        score=45.0,
                        message=msg,
                    )
                )

    # --- 2. Contest-wide pace distribution (sessionized for 30-day, raw for 5h) ---
    # For each user, collect (first_ac_time, problem_id, difficulty, attempts_before_ac)
    user_ac_events: dict[str, list[tuple[float, str, float, int, str]]] = {}
    all_pace_rates: list[float] = []  # difficulty-points solved per active minute

    for uid, u_subs in by_user.items():
        by_p: dict[str, list[SubmissionInput]] = collections.defaultdict(list)
        for s in u_subs:
            by_p[s.problem_id].append(s)
        events: list[tuple[float, str, float, int, str]] = []
        for pid, ps in by_p.items():
            for idx, s in enumerate(ps, start=1):
                if _is_ac(s.verdict):
                    diff = pstats[pid].empirical_difficulty if pid in pstats else 0.5
                    events.append((s.submitted_at, pid, diff, idx, s.id))
                    break
        events.sort(key=lambda x: x[0])
        user_ac_events[uid] = events

        # Compute difficulty-weighted solve velocity in active bursts
        if len(events) >= 3:
            if is_long_contest:
                # Sessionize: group ACs separated by <= 2 hours into active sessions
                sessions: list[list[tuple[float, str, float, int, str]]] = [[events[0]]]
                for ev in events[1:]:
                    if ev[0] - sessions[-1][-1][0] <= 7200:
                        sessions[-1].append(ev)
                    else:
                        sessions.append([ev])
                for sess in sessions:
                    if len(sess) >= 3:
                        span_min = max((sess[-1][0] - sess[0][0]) / 60.0, 1.0)
                        diff_sum = sum(0.3 + e[2] for e in sess)
                        all_pace_rates.append(diff_sum / span_min)
            else:
                span_min = max((events[-1][0] - events[0][0]) / 60.0, 1.0)
                diff_sum = sum(0.3 + e[2] for e in events)
                all_pace_rates.append(diff_sum / span_min)

    pace_med, pace_sigma = _robust_mad(all_pace_rates)

    # Check per-user pace outliers
    if len(all_pace_rates) >= 8:
        for uid, events in user_ac_events.items():
            if len(events) < 3:
                continue
            best_z = 0.0
            best_desc = ""
            best_sub_id: str | None = None
            if is_long_contest:
                sessions = [[events[0]]]
                for ev in events[1:]:
                    if ev[0] - sessions[-1][-1][0] <= 7200:
                        sessions[-1].append(ev)
                    else:
                        sessions.append([ev])
                for sess in sessions:
                    if len(sess) < 3:
                        continue
                    span_min = max((sess[-1][0] - sess[0][0]) / 60.0, 1.0)
                    diff_sum = sum(0.3 + e[2] for e in sess)
                    rate = diff_sum / span_min
                    z = (rate - pace_med) / pace_sigma
                    hard_cnt = sum(1 for e in sess if e[2] >= 0.45)
                    # Require very fast burst (<25 min for >=3 problems including hard/medium)
                    if z >= 4.0 and span_min <= 25.0 and hard_cnt >= 1 and z > best_z:
                        best_z = z
                        best_sub_id = sess[-1][4]
                        best_desc = (
                            f"Аномальный всплеск темпа в длинном онлайн-контесте: {len(sess)} задач "
                            f"(из них {hard_cnt} сложных) сданы за {span_min:.1f} мин внутри одной сессии (z={z:.1f})"
                        )
            else:
                span_min = max((events[-1][0] - events[0][0]) / 60.0, 1.0)
                diff_sum = sum(0.3 + e[2] for e in events)
                rate = diff_sum / span_min
                z = (rate - pace_med) / pace_sigma
                hard_cnt = sum(1 for e in events if e[2] >= 0.45)
                if z >= 4.0 and span_min <= 20.0 and hard_cnt >= 1:
                    best_z = z
                    best_sub_id = events[-1][4]
                    best_desc = (
                        f"Аномально быстрый темп сдачи: {len(events)} задач за {span_min:.1f} мин "
                        f"относительно медианы контеста (z={z:.1f})"
                    )
            if best_z >= 4.0:
                signals.append(
                    SignalResult(
                        user_id=uid,
                        submission_id=best_sub_id,
                        problem_id=None,
                        category="anomaly",
                        kind="pace_burst_outlier",
                        severity="REVIEW",
                        score=min(42.0, 22.0 + best_z * 2.5),
                        message=best_desc,
                    )
                )

    # --- 3. Difficulty-weighted skill inversion & late-contest cold dump ---
    for uid, u_subs in by_user.items():
        by_p: dict[str, list[SubmissionInput]] = collections.defaultdict(list)
        for s in u_subs:
            by_p[s.problem_id].append(s)

        # Easy problems where user struggled (>=4 failed attempts or unsolved with >=3 attempts)
        struggled_easy: list[tuple[str, int]] = []
        oneshot_hard: list[tuple[str, SubmissionInput, float]] = []

        for pid, ps in by_p.items():
            ps.sort(key=lambda s: s.submitted_at)
            st = pstats.get(pid)
            diff = st.empirical_difficulty if st else 0.5
            has_ac = any(_is_ac(s.verdict) for s in ps)

            if diff <= 0.40 and ((not has_ac and len(ps) >= 3) or (has_ac and len(ps) >= 5)):
                struggled_easy.append((st.code if st else pid, len(ps)))
            if diff >= 0.55 and len(ps) == 1 and _is_ac(ps[0].verdict):
                oneshot_hard.append((st.code if st else pid, ps[0], diff))

            # Late-contest cold dump: first submission on a hard problem in final 10% of contest -> AC in <=2 tries
            if (
                payload.start_time > 0
                and payload.duration_sec > 0
                and diff >= 0.55
                and has_ac
                and len(ps) <= 2
            ):
                first_offset = ps[0].submitted_at - payload.start_time
                if first_offset >= payload.duration_sec * 0.90:
                    ac_sub = next(s for s in ps if _is_ac(s.verdict))
                    signals.append(
                        SignalResult(
                            user_id=uid,
                            submission_id=ac_sub.id,
                            problem_id=pid,
                            category="anomaly",
                            kind="late_contest_cold_dump",
                            severity="REVIEW",
                            score=28.0,
                            message=(
                                f"В последние 10% контеста без предыстории сдана сложная задача "
                                f"{st.code if st else pid} (сложность {diff*100:.0f}%) с {len(ps)}-й попытки"
                            ),
                        )
                    )

        if struggled_easy and oneshot_hard:
            e_code, e_att = struggled_easy[0]
            h_code, h_sub, h_diff = max(oneshot_hard, key=lambda x: x[2])
            signals.append(
                SignalResult(
                    user_id=uid,
                    submission_id=h_sub.id,
                    problem_id=h_sub.problem_id,
                    category="anomaly",
                    kind="skill_difficulty_inversion",
                    severity="REVIEW",
                    score=34.0,
                    message=(
                        f"Инверсия сложности: на простой задаче {e_code} было {e_att} попыток, "
                        f"но сложная задача {h_code} (сложность {h_diff*100:.0f}%) сдана с 1-й попытки (OK)"
                    ),
                )
            )

    # --- 4. Intra-user stylometric discontinuity (AST feature-vector outlier vs user's own baseline) ---
    # Compute global feature std across contest so distances are properly scaled
    all_vecs = [
        [parsed_map[s.id].features[idx] for idx in _STYLE_INDICES]
        for s in real_subs
        if s.id in parsed_map and len(parsed_map[s.id].ast_tokens) >= 35
    ]
    if len(all_vecs) >= 10:
        n_vecs = len(all_vecs)
        dim = len(_STYLE_INDICES)
        g_mean = [sum(row[j] for row in all_vecs) / n_vecs for j in range(dim)]
        g_std = [
            max(math.sqrt(sum((row[j] - g_mean[j]) ** 2 for row in all_vecs) / n_vecs), 1e-3)
            for j in range(dim)
        ]

        for uid, u_subs in by_user.items():
            # Pick best/last non-trivial submission per problem for this user
            per_prob_vec: dict[str, tuple[SubmissionInput, list[float]]] = {}
            for s in u_subs:
                p = parsed_map.get(s.id)
                if p is None or len(p.ast_tokens) < 35:
                    continue
                v = [(p.features[idx] - g_mean[j]) / g_std[j] for j, idx in enumerate(_STYLE_INDICES)]
                per_prob_vec[s.problem_id] = (s, v)

            if len(per_prob_vec) < 3:
                continue

            pids = list(per_prob_vec.keys())
            for target_pid in pids:
                target_sub, tv = per_prob_vec[target_pid]
                others = [per_prob_vec[op][1] for op in pids if op != target_pid]
                n_other = len(others)
                base = [sum(o[j] for o in others) / n_other for j in range(dim)]
                # RMS standardized shift across style dimensions
                rms_dist = math.sqrt(sum((tv[j] - base[j]) ** 2 for j in range(dim)) / dim)
                if rms_dist >= 2.15:
                    st = pstats.get(target_pid)
                    pcode = st.code if st else target_pid
                    signals.append(
                        SignalResult(
                            user_id=uid,
                            submission_id=target_sub.id,
                            problem_id=target_pid,
                            category="anomaly",
                            kind="stylometric_discontinuity",
                            severity="REVIEW",
                            score=min(42.0, 22.0 + (rms_dist - 2.0) * 14.0),
                            message=(
                                f"Резкий скачок стиля кода в задаче {pcode} относительно остальных задач "
                                f"этого же участника (дистанция AST-профиля {rms_dist:.2f}σ)"
                            ),
                        )
                    )

    return list(pstats.values()), signals
