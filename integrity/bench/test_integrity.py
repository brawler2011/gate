"""Unit and end-to-end tests for the Gate Integrity ("Ban Machine") engine."""

from __future__ import annotations

import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT))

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

SAMPLE_GO_SOLUTION = """\
package main

import (
    "bufio"
    "fmt"
    "os"
)

func main() {
    in := bufio.NewReader(os.Stdin)
    out := bufio.NewWriter(os.Stdout)
    defer out.Flush()
    var n int
    fmt.Fscan(in, &n)
    pref := make([]int64, n+1)
    for i := 0; i < n; i++ {
        var x int64
        fmt.Fscan(in, &x)
        pref[i+1] = pref[i] + x
    }
    var q int
    fmt.Fscan(in, &q)
    for i := 0; i < q; i++ {
        var l, r int
        fmt.Fscan(in, &l, &r)
        fmt.Fprintln(out, pref[r]-pref[l-1])
    }
}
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

    def test_go_plagiarism_and_real_compiler_diagnostic_forensics(self) -> None:
        import re
        go_renamed = re.sub(r"\bin\b", "reader", SAMPLE_GO_SOLUTION.replace("pref", "psum"))
        go_ce = SAMPLE_GO_SOLUTION.replace("pref[i+1]", "praf[i+1]")
        sub_ce = SubmissionInput(
            id="s_go_ce",
            user_id="u_go",
            problem_id="p1",
            language="go",
            verdict="CE",
            submitted_at=2000,
            code=go_ce,
            compiler_output="./main.go:19:9: undefined: praf",
        )
        parsed = {sub_ce.id: parse_code(sub_ce.code, "go")}
        sigs = run_retyping_forensics([sub_ce], parsed)
        self.assertIn("compiler_diagnostic_typo", {s.kind for s in sigs})

        payload = ContestPayload(
            contest_id="c_go",
            contest_format="online",
            duration_sec=18000,
            start_time=1000,
            problems=[ProblemInput(id="p1", code="A", title="Range Sum", difficulty=5.0)],
            participants=[
                ParticipantInput(user_id="u1", login="gopher1", total_score=100, solved_count=1),
                ParticipantInput(user_id="u2", login="gopher2", total_score=100, solved_count=1),
            ],
            submissions=[
                SubmissionInput(id="g1", user_id="u1", problem_id="p1", language="go", verdict="OK", score=100, submitted_at=1500, code=SAMPLE_GO_SOLUTION),
                SubmissionInput(id="g2", user_id="u2", problem_id="p1", language="go", verdict="OK", score=100, submitted_at=1800, code=go_renamed),
            ],
        )
        rep = analyze_contest(payload)
        self.assertEqual(len(rep.pairs), 1)
        self.assertGreaterEqual(rep.pairs[0].similarity, 0.70)

    def test_retyping_forensics_catches_cyrillic_homoglyph_and_cpp_did_you_mean(self) -> None:
        bad_code = SAMPLE_PY_SOLUTION.replace("idx += 2", "с = 0\n        idx += 2")
        sub_py = SubmissionInput(
            id="s_py_ce", user_id="u_ret", problem_id="p1", language="python3",
            verdict="CE", submitted_at=2000, code=bad_code,
        )
        sub_cpp = SubmissionInput(
            id="s_cpp_ce", user_id="u_ret", problem_id="p2", language="cpp",
            verdict="CE", submitted_at=2100,
            code="#include <iostream>\nint main(){ int x; std::ctin >> x; return 0; }\n",
            compiler_output="main.cpp:2:27: error: 'ctin' is not a member of 'std'; did you mean 'cin'?",
        )
        parsed = {
            sub_py.id: parse_code(sub_py.code, sub_py.language),
            sub_cpp.id: parse_code(sub_cpp.code, sub_cpp.language),
        }
        sigs = run_retyping_forensics([sub_py, sub_cpp], parsed)
        kinds = {s.kind for s in sigs}
        self.assertIn("cyrillic_homoglyph", kinds)
        self.assertIn("compiler_diagnostic_typo", kinds)

    def test_ce_submissions_still_match_in_plagiarism_via_tree_sitter(self) -> None:
        broken_ce = SAMPLE_PY_SOLUTION.replace("for _ in range(q):", "for _ in range(q)")
        payload = ContestPayload(
            contest_id="c_ce",
            contest_format="onsite",
            duration_sec=18000,
            start_time=1000,
            problems=[ProblemInput(id="p1", code="A", title="Range Sum", difficulty=5.0)],
            participants=[ParticipantInput(user_id="u1", login="alice", total_score=0, solved_count=0)],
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

    def test_safe_license_stripping_and_formatting_invariant_features(self) -> None:
        cpp_spaces = (
            "/* Copyright 2024 Example Corp */\n"
            "#include <iostream>\n"
            "int main() {\n"
            "    int n;\n"
            "    std::cin >> n;\n"
            "    if(n > 0) {\n"
            "        /* keep code before this */ int x = n + 1; /* license word inside comment */\n"
            "        std::cout << x << '\\n';\n"
            "    }\n"
            "    return 0;\n"
            "}\n"
        )
        cpp_tabs = "\n".join(ln.replace("    ", "\t") for ln in cpp_spaces.splitlines())
        p_sp = parse_code(cpp_spaces, "cpp")
        p_tb = parse_code(cpp_tabs, "cpp")
        # Leading copyright header stripped, but real code `int x = n + 1;` preserved!
        self.assertNotIn("Copyright 2024", p_sp.code)
        self.assertIn("int x = n + 1;", p_sp.code)
        # Tab vs 4-space indentation must produce identical AST tokens and features
        self.assertEqual([t.kind for t in p_sp.ast_tokens], [t.kind for t in p_tb.ast_tokens])
        self.assertEqual(p_sp.features, p_tb.features)

    def test_honest_distinct_solutions_produce_zero_suspects(self) -> None:
        payload = ContestPayload(
            contest_id="c_clean",
            contest_format="onsite",
            duration_sec=18000,
            start_time=1000,
            problems=[ProblemInput(id="p1", code="A", title="Range Sum", difficulty=5.0)],
            participants=[
                ParticipantInput(user_id="u1", login="alice", total_score=100, solved_count=1),
                ParticipantInput(user_id="u2", login="bob", total_score=100, solved_count=1),
            ],
            submissions=[
                SubmissionInput(id="s1", user_id="u1", problem_id="p1", language="python3", verdict="OK", score=100, submitted_at=2000, code=SAMPLE_PY_SOLUTION),
                SubmissionInput(id="s2", user_id="u2", problem_id="p1", language="go", verdict="OK", score=100, submitted_at=2500, code=SAMPLE_GO_SOLUTION),
            ],
        )
        report = analyze_contest(payload)
        self.assertEqual(len(report.pairs), 0)
        self.assertEqual(len(report.suspects), 0)


if __name__ == "__main__":
    unittest.main()
