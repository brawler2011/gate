"""Typed input/output schemas for the Gate Integrity analysis service."""

from __future__ import annotations

from dataclasses import asdict, dataclass, field
from typing import Any


@dataclass
class ProblemInput:
    id: str
    code: str
    title: str = ""
    difficulty: float | None = None  # optional explicit 1..10 scale or points weight
    boilerplate: str = ""


@dataclass
class ParticipantInput:
    user_id: str
    login: str
    display_name: str = ""
    total_score: float = 0.0
    solved_count: int = 0
    is_banned: bool = False


@dataclass
class SubmissionInput:
    id: str
    user_id: str
    problem_id: str
    language: str
    verdict: str  # OK/AC, WA, TLE, MLE, RE, CE, etc.
    score: float = 0.0
    submitted_at: float = 0.0  # unix timestamp seconds
    code: str = ""
    compiler_output: str = ""
    is_reference: bool = False
    reference_id: str | None = None
    reference_label: str = ""
    reference_kind: str = ""  # "ai" | "author" | "template"


@dataclass
class ContestPayload:
    contest_id: str
    contest_format: str = "onsite"  # "onsite" | "online"
    duration_sec: float = 18000.0  # 5h default; supports 30d (2592000s)
    start_time: float = 0.0
    priority_min_score: float = 0.0
    priority_min_solved: int = 1
    problems: list[ProblemInput] = field(default_factory=list)
    participants: list[ParticipantInput] = field(default_factory=list)
    submissions: list[SubmissionInput] = field(default_factory=list)

    @classmethod
    def from_dict(cls, data: dict[str, Any]) -> ContestPayload:
        return cls(
            contest_id=str(data.get("contest_id", "")),
            contest_format=str(data.get("contest_format", "onsite") or "onsite"),
            duration_sec=float(data.get("duration_sec", 18000.0) or 18000.0),
            start_time=float(data.get("start_time", 0.0) or 0.0),
            priority_min_score=float(data.get("priority_min_score", 0.0) or 0.0),
            priority_min_solved=int(data.get("priority_min_solved", 1) if data.get("priority_min_solved") is not None else 1),
            problems=[
                ProblemInput(
                    id=str(p["id"]),
                    code=str(p.get("code", p["id"])),
                    title=str(p.get("title", "")),
                    difficulty=float(p["difficulty"]) if p.get("difficulty") is not None else None,
                    boilerplate=str(p.get("boilerplate", "")),
                )
                for p in data.get("problems", [])
            ],
            participants=[
                ParticipantInput(
                    user_id=str(u["user_id"]),
                    login=str(u.get("login", u["user_id"])),
                    display_name=str(u.get("display_name", "")),
                    total_score=float(u.get("total_score", 0.0) or 0.0),
                    solved_count=int(u.get("solved_count", 0) or 0),
                    is_banned=bool(u.get("is_banned", False)),
                )
                for u in data.get("participants", [])
            ],
            submissions=[
                SubmissionInput(
                    id=str(s["id"]),
                    user_id=str(s["user_id"]),
                    problem_id=str(s["problem_id"]),
                    language=str(s.get("language", "")),
                    verdict=str(s.get("verdict", "")),
                    score=float(s.get("score", 0.0) or 0.0),
                    submitted_at=float(s.get("submitted_at", 0.0) or 0.0),
                    code=str(s.get("code", "")),
                    compiler_output=str(s.get("compiler_output", "") or ""),
                    is_reference=bool(s.get("is_reference", False)),
                    reference_id=str(s["reference_id"]) if s.get("reference_id") else None,
                    reference_label=str(s.get("reference_label", "")),
                    reference_kind=str(s.get("reference_kind", "")),
                )
                for s in data.get("submissions", [])
            ],
        )


@dataclass
class LineRange:
    start: int  # 1-indexed inclusive
    end: int    # 1-indexed inclusive


@dataclass
class PairResult:
    problem_id: str
    sub1_id: str
    sub2_id: str
    user1_id: str
    user2_id: str
    similarity: float  # 0..1 IDF-weighted structural similarity
    raw_jaccard: float
    containment: float
    id_jaccard: float
    longest_fragment: int
    level: str  # "HIGH" | "REVIEW"
    cluster_id: str | None = None
    is_reference_match: bool = False
    reference_id: str | None = None
    reference_label: str = ""
    reference_kind: str = ""
    shared_ids: list[str] = field(default_factory=list)
    reasons: list[str] = field(default_factory=list)
    left_ranges: list[LineRange] = field(default_factory=list)
    right_ranges: list[LineRange] = field(default_factory=list)


@dataclass
class ClusterResult:
    cluster_id: str
    problem_id: str
    member_user_ids: list[str]
    reference_labels: list[str] = field(default_factory=list)
    avg_similarity: float = 0.0
    max_similarity: float = 0.0
    pair_count: int = 0
    level: str = "REVIEW"


@dataclass
class SignalResult:
    user_id: str
    submission_id: str | None
    problem_id: str | None
    category: str  # "plagiarism" | "ai" | "retyping" | "anomaly"
    kind: str
    severity: str  # "HIGH" | "REVIEW" | "INFO"
    score: float   # 0..100 contribution
    message: str
    lines: list[int] = field(default_factory=list)


@dataclass
class SuspectResult:
    user_id: str
    login: str
    display_name: str
    level: str  # "HIGH" | "REVIEW"
    priority: bool
    total_score: float
    solved_count: int
    risk_score: float        # 0..100 fused
    plagiarism_score: float  # 0..100
    ai_score: float          # 0..100
    retyping_score: float    # 0..100
    anomaly_score: float     # 0..100
    categories: list[str] = field(default_factory=list)
    problem_ids: list[str] = field(default_factory=list)
    reasons: list[str] = field(default_factory=list)
    best_submission_id: str | None = None
    evidence_by_sub: dict[str, list[int]] = field(default_factory=dict)


@dataclass
class ProblemStatResult:
    problem_id: str
    code: str
    solved_users: int
    attempted_users: int
    solve_rate: float
    empirical_difficulty: float  # 0..1 (1 = hardest)
    median_attempts_to_ac: float
    median_solve_offset_sec: float


@dataclass
class IntegrityReport:
    contest_id: str
    contest_format: str
    summary: dict[str, Any]
    problem_stats: list[ProblemStatResult]
    suspects: list[SuspectResult]
    pairs: list[PairResult]
    clusters: list[ClusterResult]
    signals: list[SignalResult]

    def to_dict(self) -> dict[str, Any]:
        return asdict(self)
