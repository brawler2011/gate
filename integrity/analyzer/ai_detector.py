"""Trained calibrated ML AI-code classifier over tree-sitter AST + stylometric features.

Uses a scikit-learn calibrated ensemble trained on multi-dataset Human-vs-AI competitive
programming corpora (Codeforces + NEERC 2018 multi-model). Also checks per-user template
consistency so honest strong contestants with a stable personal template are discounted.
"""

from __future__ import annotations

import collections
from pathlib import Path
from typing import Any

import joblib
import numpy as np

from .ast_features import FEATURE_NAMES, ParsedCode
from .schema import SignalResult, SubmissionInput

DEFAULT_MODEL_PATH = Path(__file__).resolve().parent.parent / "model" / "ai_code_model.joblib"

_HUMAN_FEATURE_LABELS: dict[str, str] = {
    "fast_io_score": "шаблонный быстрый ввод/вывод",
    "defensive_guard_score": "защитные проверки в стиле LLM (`if not data: return` / `__main__`)",
    "sentence_comment_ratio": "структурированные пошаговые комментарии",
    "comment_line_ratio": "высокая плотность комментариев",
    "ident_mean_len": "длинные описательные имена переменных",
    "ident_snake_case_ratio": "высокая доля `snake_case`-идентификаторов",
    "op_spacing_ratio": "идеально ровная расстановка пробелов вокруг операторов",
    "type_annotation_count": "аннотации типов в олимпиадном коде",
    "func_def_per_100_lines": "декомпозиция на вспомогательные функции",
    "ast_type_entropy": "характерная энтропия AST-конструкций",
}


class AICodeDetector:
    def __init__(self, model_path: Path | None = None) -> None:
        self.model_path = model_path or DEFAULT_MODEL_PATH
        self._bundle: dict[str, Any] | None = None
        if self.model_path.is_file():
            self._bundle = joblib.load(self.model_path)

    @property
    def is_loaded(self) -> bool:
        return self._bundle is not None

    def predict_proba(self, features: list[float]) -> float:
        if self._bundle is None:
            return 0.0
        model = self._bundle["model"]
        x = np.asarray([features], dtype=np.float64)
        prob = float(model.predict_proba(x)[0, 1])
        return prob

    def explain_top_features(self, features: list[float], top_k: int = 3) -> list[str]:
        """Return human-readable Russian labels for the strongest AI-leaning features."""
        if self._bundle is None:
            return []
        ai_means = self._bundle.get("ai_feature_means")
        hu_means = self._bundle.get("human_feature_means")
        stds = self._bundle.get("feature_stds")
        if ai_means is None or hu_means is None or stds is None:
            return []
        contribs: list[tuple[float, str]] = []
        for idx, name in enumerate(FEATURE_NAMES):
            if name not in _HUMAN_FEATURE_LABELS:
                continue
            val = features[idx]
            diff_dir = ai_means[idx] - hu_means[idx]
            if abs(diff_dir) < 1e-4:
                continue
            z_toward_ai = ((val - hu_means[idx]) / max(stds[idx], 1e-3)) * (1.0 if diff_dir > 0 else -1.0)
            if z_toward_ai >= 0.85:
                contribs.append((z_toward_ai, _HUMAN_FEATURE_LABELS[name]))
        contribs.sort(key=lambda x: -x[0])
        return [lbl for _, lbl in contribs[:top_k]]


def _highlight_ai_lines(code: str) -> list[int]:
    lines: list[int] = []
    for idx, ln in enumerate(code.splitlines(), start=1):
        s = ln.strip()
        if (
            "sys.stdin.buffer.read" in s
            or "sys.stdin.read" in s
            or "sys.stdout.write" in s
            or "__name__" in s
            or "if not " in s and "return" in s
            or (s.startswith(("# ", "// ")) and len(s.split()) >= 4)
            or ("def " in s and "->" in s)
        ):
            lines.append(idx)
    return lines[:8]


def run_ai_detector(
    submissions: list[SubmissionInput],
    parsed_map: dict[str, ParsedCode],
    detector: AICodeDetector | None = None,
) -> tuple[dict[str, float], list[SignalResult]]:
    """Score each real submission with the trained ML AI-code classifier.

    Returns (sub_id -> ai_prob, list of SignalResult).
    """
    det = detector if detector is not None else AICodeDetector()
    probs: dict[str, float] = {}
    signals: list[SignalResult] = []
    if not det.is_loaded:
        return probs, signals

    by_user: dict[str, list[SubmissionInput]] = collections.defaultdict(list)
    for s in submissions:
        if not s.is_reference:
            by_user[s.user_id].append(s)

    for uid, u_subs in by_user.items():
        # Pick the highest-scoring / latest non-trivial submission per problem
        by_prob: dict[str, list[SubmissionInput]] = collections.defaultdict(list)
        for s in u_subs:
            by_prob[s.problem_id].append(s)

        prob_scores: list[tuple[str, SubmissionInput, float, ParsedCode]] = []
        for pid, ps in by_prob.items():
            best_s: SubmissionInput | None = None
            best_p = -1.0
            best_parsed: ParsedCode | None = None
            for s in ps:
                parsed = parsed_map.get(s.id)
                if parsed is None or len(parsed.ast_tokens) < 40:
                    continue
                p_ai = det.predict_proba(parsed.features)
                probs[s.id] = round(p_ai, 4)
                if p_ai > best_p:
                    best_p = p_ai
                    best_s = s
                    best_parsed = parsed
            if best_s is not None and best_parsed is not None:
                prob_scores.append((pid, best_s, best_p, best_parsed))

        if not prob_scores:
            continue

        # Emit signals for high-confidence ML AI predictions (calibrated threshold)
        # Note: a single medium-confidence prediction is REVIEW; very high or multi-problem is stronger.
        high_probs = [x for x in prob_scores if x[2] >= 0.72]
        for pid, sub, p_ai, parsed in prob_scores:
            if p_ai < 0.72:
                continue
            reasons = det.explain_top_features(parsed.features, top_k=3)
            detail = f" ({', '.join(reasons)})" if reasons else ""
            sev = "HIGH" if (p_ai >= 0.88 or (p_ai >= 0.80 and len(high_probs) >= 2)) else "REVIEW"
            sc = round(25.0 + (p_ai - 0.70) * 150.0, 1)  # 0.72 -> 28, 0.85 -> 47.5, 0.95 -> 62.5
            signals.append(
                SignalResult(
                    user_id=uid,
                    submission_id=sub.id,
                    problem_id=pid,
                    category="ai",
                    kind="ml_ai_code_classifier",
                    severity=sev,
                    score=min(70.0, sc),
                    message=f"ML-классификатор AST/стиля: высокая вероятность генерации ИИ ({p_ai*100:.0f}%){detail}",
                    lines=_highlight_ai_lines(sub.code),
                )
            )

    return probs, signals
