"""Unit and end-to-end tests for the Gate Integrity ("Ban Machine") engine."""

from __future__ import annotations

import json
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT))

from analyzer.ai_detector import AICodeDetector
from analyzer.ast_features import parse_code
from analyzer.pipeline import analyze_contest
from analyzer.retyping_forensics import run_retyping_forensics
from analyzer.schema import ContestPayload, ParticipantInput, ProblemInput, SubmissionInput


SAMPLE_PY_SOLUTION = """\
import sys

def solve():
    data = sys.stdin.buffer.read().split()
    if not data:
        return
    n = int(data[0])
    arr = [int(x) for x in data[1:n + 1]]
    pref = [0] * (n + 1)
    for i in range(n):
        pref[i + 1] = pref[i] + arr[i]
    q = int(data[n + 1])
    out = []
    idx = n + 2
    for _ in range(q):
        l = int(data[idx])
        r = int(data[idx + 1])
        idx += 2
        out.append(str(pref[r] - pref[l - 1]))
    sys.stdout.write("\\n".join(out) + "\\n")

if __name__ == "__main__":
    solve()
"""


class IntegrityEngineTests(unittest.TestCase):
    def test_plagiarism_detects_renamed_clone_and_virtual_ai_ref(self) -> None:
        renamed = (
            SAMPLE_PY_SOLUTION
            .replace("pref", "psum")
            .replace("arr", "nums")
            .replace("out", "res")
            .replace("idx", "pos")
        )
        payload = ContestPayload(
            contest_id="c1",
            contest_format="online",
            duration_sec=18000,
            start_time=1000,
            problems=[ProblemInput(id="p1", code="A", title="Range Sum", difficulty=5.0)],
            participants=[
                ParticipantInput(user_id="u1", login="alice", total_score=100, solved_count=1),
                ParticipantInput(user_id="u2", login="bob", total_score=100, solved_count=1),
            ],
            submissions=[
                SubmissionInput(
                    id="ref1", user_id="__ref_gpt", problem_id="p1", language="python3",
                    verdict="OK", submitted_at=1000, code=SAMPLE_PY_SOLUTION,
                    is_reference=True, reference_id="r1", reference_label="GPT-Luna", reference_kind="ai",
                ),
                SubmissionInput(
                    id="s1", user_id="u1", problem_id="p1", language="python3",
                    verdict="OK", score=100, submitted_at=2000, code=SAMPLE_PY_SOLUTION,
                ),
                SubmissionInput(
                    id="s2", user_id="u2", problem_id="p1", language="python3",
                    verdict="OK", score=100, submitted_at=2400, code=renamed,
                ),
            ],
        )
        report = analyze_contest(payload)
        self.assertGreaterEqual(len(report.pairs), 2)
        self.assertTrue(any(p.is_reference_match and p.reference_label == "GPT-Luna" for p in report.pairs))
        self.assertTrue(any(not p.is_reference_match for p in report.pairs))
        self.assertGreaterEqual(len(report.clusters), 1)
        self.assertEqual({s.user_id for s in report.suspects}, {"u1", "u2"})
        self.assertTrue(all(s.level == "HIGH" for s in report.suspects))

    def test_retyping_forensics_catches_ce_homoglyph_and_stdlib_typo(self) -> None:
        bad_code = (
            SAMPLE_PY_SOLUTION
            .replace("sys.stdin.buffer", "sys.ctdin.buffer")
            .replace("idx += 2", "idx = 1\n        с = 0\n        idx += 2")
        )
        sub = SubmissionInput(
            id="s_ce", user_id="u_ret", problem_id="p1", language="python3",
            verdict="CE", submitted_at=2000, code=bad_code,
        )
        parsed = {sub.id: parse_code(sub.code, sub.language)}
        sigs = run_retyping_forensics([sub], parsed)
        kinds = {s.kind for s in sigs}
        self.assertIn("cyrillic_homoglyph", kinds)
        self.assertIn("stdlib_retyping_typo", kinds)

    def test_ce_submissions_still_match_in_plagiarism_via_tree_sitter(self) -> None:
        # Even with a syntax error (missing colon), tree-sitter AST winnowing still matches the clone!
        broken_ce = SAMPLE_PY_SOLUTION.replace("for _ in range(q):", "for _ in range(q)")
        payload = ContestPayload(
            contest_id="c_ce",
            contest_format="onsite",
            duration_sec=18000,
            start_time=1000,
            problems=[ProblemInput(id="p1", code="A", title="Range Sum", difficulty=5.0)],
            participants=[
                ParticipantInput(user_id="u1", login="alice", total_score=0, solved_count=0),
            ],
            submissions=[
                SubmissionInput(
                    id="ref1", user_id="__ref_gpt", problem_id="p1", language="python3",
                    verdict="OK", submitted_at=1000, code=SAMPLE_PY_SOLUTION,
                    is_reference=True, reference_id="r1", reference_label="GPT-Luna", reference_kind="ai",
                ),
                SubmissionInput(
                    id="s_ce", user_id="u1", problem_id="p1", language="python3",
                    verdict="CE", score=0, submitted_at=2000, code=broken_ce,
                ),
            ],
        )
        report = analyze_contest(payload)
        self.assertTrue(any(p.is_reference_match and p.sub1_id == "s_ce" for p in report.pairs))

    def test_trained_model_loads_and_scores(self) -> None:
        det = AICodeDetector()
        if not det.is_loaded:
            self.skipTest("Model not yet trained")
        parsed = parse_code(SAMPLE_PY_SOLUTION, "python")
        prob = det.predict_proba(parsed.features)
        self.assertGreaterEqual(prob, 0.0)
        self.assertLessEqual(prob, 1.0)


if __name__ == "__main__":
    unittest.main()
