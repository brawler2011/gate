"""Dolos/MOSS-style AST Winnowing plagiarism & cluster detection engine.

Uses Schleimer-Wilkerson-Aiken Winnowing over tree-sitter canonical AST tokens:
- Error-tolerant (works on CE submissions too, since tree-sitter builds partial ASTs!)
- Boilerplate-aware (fingerprints present in problem template/boilerplate are excluded)
- IDF-weighted per (problem, language) to suppress trivial problem-specific boilerplate
- Computes exact matched line ranges for side-by-side diff highlighting
- Supports virtual AI/author reference participants (`is_reference=True`)
- Builds connected-component collusion/AI clusters via Union-Find
"""

from __future__ import annotations

import collections
import hashlib
import math
from dataclasses import dataclass

from .ast_features import STD_KEYWORDS, ParsedCode
from .schema import ClusterResult, LineRange, PairResult, ProblemInput, SubmissionInput


def _hash_kgram(tokens: tuple[str, ...]) -> int:
    h = hashlib.blake2b(" ".join(tokens).encode("utf-8"), digest_size=8).digest()
    return int.from_bytes(h, "little")


@dataclass
class Fingerprint:
    digest: int
    start_line: int
    end_line: int
    pos: int


def winnow_ast(parsed: ParsedCode, k: int = 8, window: int = 6) -> list[Fingerprint]:
    """Schleimer-Wilkerson-Aiken Winnowing over canonical AST tokens."""
    toks = parsed.ast_tokens
    n = len(toks)
    if n < k:
        return []

    kgrams: list[Fingerprint] = []
    for i in range(n - k + 1):
        seq = tuple(t.kind for t in toks[i : i + k])
        kgrams.append(
            Fingerprint(
                digest=_hash_kgram(seq),
                start_line=toks[i].start_line,
                end_line=toks[i + k - 1].end_line,
                pos=i,
            )
        )

    if len(kgrams) <= window:
        return kgrams

    selected: list[Fingerprint] = []
    last_idx = -1
    for i in range(len(kgrams) - window + 1):
        best_idx = i
        best_h = kgrams[i].digest
        for j in range(i + 1, i + window):
            if kgrams[j].digest <= best_h:
                best_h = kgrams[j].digest
                best_idx = j
        if best_idx != last_idx:
            selected.append(kgrams[best_idx])
            last_idx = best_idx
    return selected


def _merge_ranges(ranges: list[tuple[int, int]], gap: int = 2) -> list[LineRange]:
    if not ranges:
        return []
    ordered = sorted(ranges)
    merged: list[list[int]] = [[ordered[0][0], ordered[0][1]]]
    for s, e in ordered[1:]:
        if s <= merged[-1][1] + gap:
            merged[-1][1] = max(merged[-1][1], e)
        else:
            merged.append([s, e])
    return [LineRange(start=m[0], end=m[1]) for m in merged]


def _longest_contiguous_run(positions: list[int], max_gap: int = 12) -> int:
    if not positions:
        return 0
    ordered = sorted(set(positions))
    best = 1
    cur = 1
    for i in range(1, len(ordered)):
        if ordered[i] - ordered[i - 1] <= max_gap:
            cur += 1
            if cur > best:
                best = cur
        else:
            cur = 1
    return best


def run_plagiarism_engine(
    problems: list[ProblemInput],
    submissions: list[SubmissionInput],
    parsed_map: dict[str, ParsedCode],
    k: int = 8,
    window: int = 6,
) -> tuple[list[PairResult], list[ClusterResult]]:
    """Run pairwise AST Winnowing + clustering across all problems and languages."""
    # Precompute boilerplate fingerprints per problem
    boilerplate_fps: dict[str, set[int]] = {}
    for p in problems:
        if p.boilerplate.strip():
            # Parse boilerplate with both C++ and Python fallback if language unknown
            from .ast_features import parse_code
            bp = parse_code(p.boilerplate, "")
            boilerplate_fps[p.id] = {fp.digest for fp in winnow_ast(bp, k=k, window=window)}
        else:
            boilerplate_fps[p.id] = set()

    # Group non-trivial submissions (including CE!) by (problem_id, language)
    # Deduplicate identical AST fingerprint sets per (problem_id, user_id)
    by_pl: dict[tuple[str, str], list[tuple[SubmissionInput, dict[int, list[Fingerprint]], set[str], int]]] = (
        collections.defaultdict(list)
    )
    tok_lens_by_pl: dict[tuple[str, str], list[int]] = collections.defaultdict(list)
    seen_user_sig: set[tuple[str, str, frozenset[int]]] = set()

    for sub in submissions:
        parsed = parsed_map.get(sub.id)
        if parsed is None:
            continue
        n_toks = len(parsed.ast_tokens)
        if n_toks < 32:
            continue
        bp_set = boilerplate_fps.get(sub.problem_id, set())
        fps = [fp for fp in winnow_ast(parsed, k=k, window=window) if fp.digest not in bp_set]
        if len(fps) < 6:
            continue
        fp_by_digest: dict[int, list[Fingerprint]] = collections.defaultdict(list)
        for fp in fps:
            fp_by_digest[fp.digest].append(fp)

        sig_key = (sub.problem_id, sub.user_id, frozenset(fp_by_digest.keys()))
        if sig_key in seen_user_sig:
            continue
        seen_user_sig.add(sig_key)

        kw = STD_KEYWORDS.get(parsed.language, STD_KEYWORDS["cpp"])
        lex_ids = {
            name
            for name, _ in parsed.identifiers
            if name not in kw and len(name) >= 3
        }
        by_pl[(sub.problem_id, parsed.language)].append((sub, fp_by_digest, lex_ids, n_toks))
        if not sub.is_reference:
            tok_lens_by_pl[(sub.problem_id, parsed.language)].append(n_toks)

    # Median token length per (problem, lang) to calibrate thresholds on trivial vs hard problems
    med_tok_by_pl: dict[tuple[str, str], float] = {}
    for k_pl, lens in tok_lens_by_pl.items():
        s_lens = sorted(lens)
        med_tok_by_pl[k_pl] = float(s_lens[len(s_lens) // 2]) if s_lens else 120.0

    raw_pairs: list[dict] = []
    user_pair_probs: dict[tuple[str, str], set[str]] = collections.defaultdict(set)

    for (prob_id, lang), items in by_pl.items():
        if len(items) < 2:
            continue
        med_tok = med_tok_by_pl.get((prob_id, lang), 120.0)
        is_short_prob = med_tok < (110.0 if lang == "python" else 150.0)

        # Compute corpus IDF per user (excluding references from df denominator distortion)
        user_fps: dict[str, set[int]] = collections.defaultdict(set)
        for sub, fp_map, _, _ in items:
            if not sub.is_reference:
                user_fps[sub.user_id].update(fp_map.keys())
        n_users = max(len(user_fps), 2)
        df: collections.Counter[int] = collections.Counter()
        for fset in user_fps.values():
            for d in fset:
                df[d] += 1
        idf = {d: math.log((n_users + 1.5) / (cnt + 0.5)) for d, cnt in df.items()}
        default_idf = math.log((n_users + 1.5) / 0.5)

        best_per_pair: dict[tuple[str, str], dict] = {}
        n_items = len(items)
        for i in range(n_items):
            s1, fp1, id1, nt1 = items[i]
            keys1 = set(fp1.keys())
            w1 = sum(idf.get(d, default_idf) for d in keys1)
            if w1 <= 0:
                continue
            for j in range(i + 1, n_items):
                s2, fp2, id2, nt2 = items[j]
                if s1.user_id == s2.user_id:
                    continue
                if s1.is_reference and s2.is_reference:
                    continue

                keys2 = set(fp2.keys())
                inter = keys1 & keys2
                if len(inter) < 4:
                    continue

                w_int = sum(idf.get(d, default_idf) for d in inter)
                w2 = sum(idf.get(d, default_idf) for d in keys2)
                denom = w1 + w2 - w_int
                if denom <= 0:
                    continue
                wj = w_int / denom
                rj = len(inter) / len(keys1 | keys2)
                ct = w_int / min(w1, w2) if min(w1, w2) > 0 else 0.0

                shared_ids = sorted(id1 & id2)
                id_union = id1 | id2
                ij = len(shared_ids) / len(id_union) if id_union else 0.0

                is_ref = s1.is_reference or s2.is_reference
                min_tok = min(nt1, nt2)

                # Adaptive thresholds: stricter on short/trivial problems, more sensitive for ref matches
                if is_ref:
                    if wj < 0.38 and not (ct >= 0.62 and wj >= 0.28 and min_tok >= 55):
                        continue
                else:
                    if is_short_prob and min_tok < 90 and not (wj >= 0.78 and ij >= 0.35):
                        continue
                    if wj < 0.42 and not (ct >= 0.68 and wj >= 0.28 and min_tok >= 90) and not (wj >= 0.34 and ij >= 0.55):
                        continue

                # Order chronologically for peer-to-peer; for ref match, real user first, ref second
                if is_ref:
                    first, fp_first, second, fp_second = (s2, fp2, s1, fp1) if s1.is_reference else (s1, fp1, s2, fp2)
                    pair_key = (first.user_id, f"ref:{second.reference_id or second.id}")
                else:
                    if s1.submitted_at <= s2.submitted_at:
                        first, fp_first, second, fp_second = s1, fp1, s2, fp2
                    else:
                        first, fp_first, second, fp_second = s2, fp2, s1, fp1
                    pair_key = (min(s1.user_id, s2.user_id), max(s1.user_id, s2.user_id))

                # Extract matched line ranges & longest contiguous fragment
                left_pos: list[int] = []
                left_lns: list[tuple[int, int]] = []
                right_lns: list[tuple[int, int]] = []
                for d in inter:
                    for fp in fp_first[d]:
                        left_pos.append(fp.pos)
                        left_lns.append((fp.start_line, fp.end_line))
                    for fp in fp_second[d]:
                        right_lns.append((fp.start_line, fp.end_line))
                longest = _longest_contiguous_run(left_pos)

                cand = {
                    "problem_id": prob_id,
                    "lang": lang,
                    "pair_key": pair_key,
                    "wj": wj,
                    "rj": rj,
                    "ct": ct,
                    "ij": ij,
                    "longest": longest,
                    "min_tok": min_tok,
                    "is_short_prob": is_short_prob,
                    "is_ref": is_ref,
                    "shared_ids": shared_ids,
                    "sub1": first,
                    "sub2": second,
                    "left_ranges": _merge_ranges(left_lns),
                    "right_ranges": _merge_ranges(right_lns),
                }
                if pair_key not in best_per_pair or cand["wj"] > best_per_pair[pair_key]["wj"]:
                    best_per_pair[pair_key] = cand

        for pair_key, cand in best_per_pair.items():
            raw_pairs.append(cand)
            if not cand["is_ref"]:
                user_pair_probs[pair_key].add(prob_id)

    # Classify HIGH vs REVIEW and build PairResult objects
    pairs: list[PairResult] = []
    for c in raw_pairs:
        s1: SubmissionInput = c["sub1"]
        s2: SubmissionInput = c["sub2"]
        wj: float = c["wj"]
        rj: float = c["rj"]
        ct: float = c["ct"]
        ij: float = c["ij"]
        is_ref: bool = c["is_ref"]
        multi_probs = sorted(user_pair_probs.get(c["pair_key"], set())) if not is_ref else []

        reasons: list[str] = []
        if is_ref:
            ref_lbl = s2.reference_label or s2.reference_kind or "Эталон"
            reasons.append(
                f"Совпадение с эталонным/ИИ-решением «{ref_lbl}»: структурная схожесть AST (IDF) {wj*100:.0f}% (покрытие {ct*100:.0f}%)"
            )
        else:
            reasons.append(
                f"Структурная схожесть AST (IDF): {wj*100:.0f}% (обычный Jaccard {rj*100:.0f}%, покрытие {ct*100:.0f}%)"
            )
        if c["shared_ids"]:
            reasons.append(f"Общие имена переменных/функций ({ij*100:.0f}%): {', '.join(c['shared_ids'][:8])}")
        if not is_ref and s1.submitted_at > 0 and s2.submitted_at > 0:
            dt = abs(int(s2.submitted_at - s1.submitted_at))
            if dt <= 1800:
                reasons.append(f"Близкое время отправки: разница {dt // 60} мин {dt % 60} с")
        if len(multi_probs) >= 2:
            reasons.append(f"Повторное совпадение этой пары сразу в {len(multi_probs)} задачах")

        is_high = False
        if is_ref:
            is_high = wj >= 0.62 or (wj >= 0.50 and ct >= 0.72) or (wj >= 0.45 and ij >= 0.50)
        else:
            is_high = (
                wj >= 0.74
                or (wj >= 0.60 and ij >= 0.55)
                or (len(multi_probs) >= 2 and wj >= 0.48)
                or (wj >= 0.52 and ct >= 0.80 and c["min_tok"] >= 85)
            )

        pairs.append(
            PairResult(
                problem_id=c["problem_id"],
                sub1_id=s1.id,
                sub2_id=s2.id,
                user1_id=s1.user_id,
                user2_id=s2.user_id,
                similarity=round(wj, 4),
                raw_jaccard=round(rj, 4),
                containment=round(ct, 4),
                id_jaccard=round(ij, 4),
                longest_fragment=c["longest"],
                level="HIGH" if is_high else "REVIEW",
                is_reference_match=is_ref,
                reference_id=s2.reference_id if is_ref else None,
                reference_label=s2.reference_label if is_ref else "",
                reference_kind=s2.reference_kind if is_ref else "",
                shared_ids=c["shared_ids"][:12],
                reasons=reasons,
                left_ranges=c["left_ranges"],
                right_ranges=c["right_ranges"],
            )
        )

    # Connected-component clustering per problem (including virtual AI references!)
    clusters: list[ClusterResult] = []
    by_prob_pairs: dict[str, list[PairResult]] = collections.defaultdict(list)
    for p in pairs:
        by_prob_pairs[p.problem_id].append(p)

    cluster_seq = 0
    for prob_id, ppairs in sorted(by_prob_pairs.items()):
        parent: dict[str, str] = {}

        def find(x: str) -> str:
            while parent.get(x, x) != x:
                parent[x] = parent.get(parent[x], parent[x])
                x = parent[x]
            return x

        def union(a: str, b: str) -> None:
            ra, rb = find(a), find(b)
            if ra != rb:
                parent[ra] = rb

        for p in ppairs:
            u1 = p.user1_id
            u2 = f"ref:{p.reference_id or p.sub2_id}" if p.is_reference_match else p.user2_id
            parent.setdefault(u1, u1)
            parent.setdefault(u2, u2)
            union(u1, u2)

        comp_pairs: dict[str, list[PairResult]] = collections.defaultdict(list)
        for p in ppairs:
            comp_pairs[find(p.user1_id)].append(p)

        for root_id, cpairs in comp_pairs.items():
            real_users = sorted({
                u
                for p in cpairs
                for u in ([p.user1_id] if p.is_reference_match else [p.user1_id, p.user2_id])
            })
            ref_labels = sorted({p.reference_label for p in cpairs if p.is_reference_match and p.reference_label})
            if len(real_users) < 2 and not ref_labels:
                continue
            cluster_seq += 1
            cid = f"C{cluster_seq}"
            for p in cpairs:
                p.cluster_id = cid
            sims = [p.similarity for p in cpairs]
            lvl = "HIGH" if any(p.level == "HIGH" for p in cpairs) or len(real_users) >= 3 else "REVIEW"
            clusters.append(
                ClusterResult(
                    cluster_id=cid,
                    problem_id=prob_id,
                    member_user_ids=real_users,
                    reference_labels=ref_labels,
                    avg_similarity=round(sum(sims) / len(sims), 4),
                    max_similarity=round(max(sims), 4),
                    pair_count=len(cpairs),
                    level=lvl,
                )
            )

    pairs.sort(key=lambda p: (0 if p.level == "HIGH" else 1, -p.similarity, p.problem_id))
    clusters.sort(key=lambda c: (0 if c.level == "HIGH" else 1, -len(c.member_user_ids), -c.max_similarity))
    return pairs, clusters
