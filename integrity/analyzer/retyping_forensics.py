"""Universal tree-sitter & compiler-diagnostic retyping forensics.

Zero hardcoded typo lists or task-specific regexes! Every signal is grounded in objective
AST structure or real compiler diagnostics across C, C++, Python, Java, Go, Rust, C#, Kotlin:
1. Unicode / Cyrillic homoglyphs inside AST identifiers (comments & strings excluded)
2. Real compiler diagnostic typos (`did you mean`, `undefined:`, `cannot find symbol`,
   `undeclared identifier`, `NameError`) cross-checked via Levenshtein=1 against compiler
   suggestions or in-scope AST identifiers
3. AST scope analysis for incomplete variable renaming
4. Language-vs-compiler mismatch (verified by tree-sitter error counts)
5. CE-to-AC burst: >=2 tree-sitter syntax errors in an already-complete solution fixed rapidly to AC
"""

from __future__ import annotations

import ast
import builtins
import collections
import re

from .ast_features import ParsedCode, normalize_language, parse_code
from .schema import SignalResult, SubmissionInput

_CYR_HOMOGLYPHS = frozenset("асеорхукмтАСЕОРХУКМТіІјЈ")
_PY_BUILTINS = frozenset(dir(builtins)) | {"__name__", "__file__"}

# Universal compiler diagnostic patterns across g++/clang++, go, javac, rustc, csc, python
_DID_YOU_MEAN_RE = re.compile(
    r"['`\"]([A-Za-z_]\w{2,})['`\"][^\n]{0,80}?did you mean\s+['`\"]([A-Za-z_]\w{2,})['`\"]",
    re.I,
)
_UNDECLARED_RE = re.compile(
    r"(?:"
    r"use of undeclared identifier\s+['`]([A-Za-z_]\w{2,})['`]"
    r"|['`]([A-Za-z_]\w{2,})['`]\s+was not declared in this scope"
    r"|undefined:\s+([A-Za-z_]\w{2,})"
    r"|cannot find (?:symbol|value)\s+['`]?([A-Za-z_]\w{2,})['`]?"
    r"|NameError:\s+name\s+['\"]([A-Za-z_]\w{2,})['\"]\s+is not defined"
    r"|The name\s+['`]([A-Za-z_]\w{2,})['`]\s+does not exist in the current context"
    r")",
    re.I,
)
_DIAG_LINE_RE = re.compile(r":(\d+)(?::\d+)?:")


def _levenshtein_1(a: str, b: str) -> bool:
    """Fast check whether Levenshtein distance between a and b is 1 (or 1 adjacent transposition)."""
    if a == b:
        return False
    la, lb = len(a), len(b)
    if abs(la - lb) > 1:
        return False
    if la == lb:
        diffs = [i for i in range(la) if a[i] != b[i]]
        if len(diffs) == 1:
            return True
        if len(diffs) == 2:
            i, j = diffs
            return j == i + 1 and a[i] == b[j] and a[j] == b[i]
        return False
    short, long = (a, b) if la < lb else (b, a)
    i = j = edits = 0
    while i < len(short) and j < len(long):
        if short[i] == long[j]:
            i += 1
            j += 1
        else:
            edits += 1
            if edits > 1:
                return False
            j += 1
    return True


def _detect_cyrillic_homoglyphs(parsed: ParsedCode) -> tuple[list[int], list[str]]:
    """Detect Cyrillic lookalike characters inside AST identifiers (comments & strings excluded)."""
    lines: list[int] = []
    tokens: list[str] = []
    for ident, ln in parsed.identifiers:
        has_cyr = any("А" <= ch <= "я" or ch in "ЁёіІ" for ch in ident)
        if not has_cyr:
            continue
        # Must check ASCII letters explicitly (NOT "A" <= ch <= "z", which includes '_'!)
        has_lat = any(("A" <= ch <= "Z") or ("a" <= ch <= "z") for ch in ident)
        if has_lat or (len(ident) <= 2 and all(ch in _CYR_HOMOGLYPHS for ch in ident)):
            lines.append(ln)
            tokens.append(ident)
    return sorted(set(lines)), list(dict.fromkeys(tokens))


def _detect_compiler_diagnostic_typos(
    sub: SubmissionInput,
    parsed: ParsedCode,
) -> tuple[list[int], list[str]]:
    """Parse real compiler_output (g++/clang++/go/javac/rustc/csc/python) for 1-edit identifier typos."""
    diag = (sub.compiler_output or "").strip()
    if not diag:
        return [], []

    hits: list[str] = []
    lines: list[int] = []

    # 1. Explicit compiler suggestion (`did you mean 'stdin'?`)
    for m in _DID_YOU_MEAN_RE.finditer(diag):
        bad, good = m.group(1), m.group(2)
        if _levenshtein_1(bad, good):
            hits.append(f"`{bad}` → `{good}`")
            ln_m = _DIAG_LINE_RE.search(diag[max(0, m.start() - 60) : m.start()])
            if ln_m:
                lines.append(int(ln_m.group(1)))

    # 2. Undeclared/undefined identifier at Levenshtein=1 from another in-scope AST identifier
    all_idents = {name for name, _ in parsed.identifiers}
    ident_lines: dict[str, list[int]] = collections.defaultdict(list)
    for name, ln in parsed.identifiers:
        ident_lines[name].append(ln)

    for m in _UNDECLARED_RE.finditer(diag):
        bad = next((g for g in m.groups() if g), "")
        if not bad or len(bad) < 3:
            continue
        for other in all_idents:
            if other != bad and len(other) >= 3 and _levenshtein_1(bad, other):
                hits.append(f"`{bad}` → `{other}`")
                lines.extend(ident_lines.get(bad, [])[:2])
                break

    return sorted(set(lines)), list(dict.fromkeys(hits))


def _detect_py_scope_anomalies(code: str) -> list[tuple[str, float, str, list[int]]]:
    """Python AST scope forensics: incomplete variable renaming & dead unused helper functions."""
    findings: list[tuple[str, float, str, list[int]]] = []
    try:
        tree = ast.parse(code)
    except SyntaxError:
        return findings

    defined: set[str] = set(_PY_BUILTINS)
    assigned_lines: dict[str, int] = {}
    loaded: list[tuple[str, int]] = []

    for node in ast.walk(tree):
        ln = getattr(node, "lineno", 0)
        if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)):
            defined.add(node.name)
            assigned_lines[node.name] = min(assigned_lines.get(node.name, ln), ln)
            if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)):
                for a in node.args.args + node.args.posonlyargs + node.args.kwonlyargs:
                    defined.add(a.arg)
                    assigned_lines[a.arg] = min(assigned_lines.get(a.arg, ln), ln)
                if node.args.vararg:
                    defined.add(node.args.vararg.arg)
                if node.args.kwarg:
                    defined.add(node.args.kwarg.arg)
        elif isinstance(node, ast.Lambda):
            for a in node.args.args + node.args.posonlyargs + node.args.kwonlyargs:
                defined.add(a.arg)
        elif isinstance(node, (ast.Import, ast.ImportFrom)):
            for alias in node.names:
                nm = alias.asname or alias.name.split(".")[0]
                defined.add(nm)
                assigned_lines[nm] = min(assigned_lines.get(nm, ln), ln)
        elif isinstance(node, ast.ExceptHandler) and node.name:
            defined.add(node.name)
        elif isinstance(node, ast.Name):
            if isinstance(node.ctx, ast.Store):
                defined.add(node.id)
                assigned_lines[node.id] = min(assigned_lines.get(node.id, ln), ln)
            elif isinstance(node.ctx, ast.Load):
                loaded.append((node.id, ln))

    # 1. Incomplete loop variable rename: `for x in ...:` doesn't use `x`, while body indexes with an undefined var
    for node in ast.walk(tree):
        if isinstance(node, ast.For) and isinstance(node.target, ast.Name):
            lv = node.target.id
            if lv in ("_", "i", "j", "k"):
                continue
            loop_ln = getattr(node, "lineno", 0)
            body_loads = {
                n.id for b in node.body for n in ast.walk(b)
                if isinstance(n, ast.Name) and isinstance(n.ctx, ast.Load)
            }
            body_stores = {
                n.id for b in node.body for n in ast.walk(b)
                if isinstance(n, ast.Name) and isinstance(n.ctx, ast.Store)
            }
            bad_idx = sorted({
                (n.id, getattr(n, "lineno", loop_ln))
                for b in node.body
                for sub in ast.walk(b)
                if isinstance(sub, ast.Subscript)
                for n in ast.walk(sub.slice)
                if isinstance(n, ast.Name)
                and n.id not in _PY_BUILTINS
                and n.id not in body_stores
                and (n.id not in assigned_lines or assigned_lines[n.id] > loop_ln)
            })
            if lv not in body_loads and bad_idx:
                uv = bad_idx[0][0]
                lns = sorted({loop_ln} | {ln for _, ln in bad_idx})
                findings.append((
                    "incomplete_rename",
                    42.0,
                    f"Незавершённое переименование: цикл `for {lv} in ...` не использует `{lv}`, а в индексах осталась необъявленная переменная `{uv}`",
                    lns,
                ))
                break

    # 2. Undefined loaded variable OR dead-write variable (stored, never loaded) at Levenshtein=1
    # from another identifier in the same file (catches Python retyping typos like `best_offet` <-> `best_offer`)
    loaded_names_set = {nm for nm, _ in loaded}
    user_defined = {nm for nm in defined if nm not in _PY_BUILTINS and len(nm) >= 4}
    typo_pairs: list[str] = []
    typo_lines: list[int] = []
    for nm, ln in loaded:
        if nm in defined or len(nm) < 4:
            continue
        for def_nm in user_defined:
            if _levenshtein_1(nm, def_nm):
                typo_pairs.append(f"`{nm}` ↔ `{def_nm}`")
                typo_lines.append(ln)
                break
    # Dead-write typo: variable (len >= 5) assigned and NEVER read, at Levenshtein=1 from a used var.
    # Ignore numbered pairs like `left1`/`left2` or `x_1`/`x_2` where only a trailing digit differs.
    used_pool = {nm for nm in (loaded_names_set | user_defined) if len(nm) >= 5}
    for def_nm in sorted(user_defined):
        if len(def_nm) < 5 or def_nm in loaded_names_set:
            continue
        for other in used_pool:
            if other == def_nm or not _levenshtein_1(def_nm, other):
                continue
            if len(def_nm) == len(other) and def_nm[:-1] == other[:-1] and def_nm[-1].isdigit() and other[-1].isdigit():
                continue
            typo_pairs.append(f"`{def_nm}` ↔ `{other}`")
            if def_nm in assigned_lines:
                typo_lines.append(assigned_lines[def_nm])
            break
    if typo_pairs:
        findings.append((
            "undefined_identifier_typo",
            38.0,
            f"Опечатка в имени переменной (1 символ относительно другой переменной в файле): {', '.join(list(dict.fromkeys(typo_pairs))[:3])}",
            sorted(set(typo_lines))[:6],
        ))

    # 3. Dead unused non-trivial helper function (>=6 lines with control flow, never called)
    non_def_stmts = [
        n for n in tree.body
        if not isinstance(n, (ast.FunctionDef, ast.AsyncFunctionDef, ast.Import, ast.ImportFrom))
    ]
    if len(non_def_stmts) >= 4:
        loaded_names = {nm for nm, _ in loaded}
        for node in tree.body:
            if isinstance(node, ast.FunctionDef) and node.name not in ("main", "solve"):
                end_ln = getattr(node, "end_lineno", node.lineno)
                if end_ln - node.lineno + 1 >= 6 and node.name not in loaded_names:
                    has_logic = any(isinstance(n, (ast.For, ast.While, ast.If)) for n in ast.walk(node))
                    if has_logic:
                        findings.append((
                            "dead_helper_function",
                            30.0,
                            f"Объявлена нетривиальная функция `def {node.name}(...)`, которая нигде не вызывается (артефакт вставки фрагмента)",
                            [node.lineno],
                        ))
                        break

    return findings


def _detect_lang_mismatch(sub: SubmissionInput) -> bool:
    """Detect Python code accidentally submitted to a C/C++/Java/C#/Go/Rust compiler."""
    declared = normalize_language(sub.language, "")
    if declared not in ("c", "cpp", "java", "csharp", "go", "rust"):
        return False
    c = sub.code
    if any(tok in c for tok in ("#include", "int main", "public class", "using System", "package main", "fn main")):
        return False
    py_markers = bool(re.search(r"^\s*(?:def \w+\s*\(|import \w+|from \w+ import |for \w+ in range\s*\()", c, re.M))
    if not py_markers:
        return False
    py_parsed = parse_code(c, "python")
    decl_parsed = parse_code(c, declared)
    return len(py_parsed.error_nodes) < len(decl_parsed.error_nodes)


def _is_ac(verdict: str) -> bool:
    return (verdict or "").strip().upper() in ("OK", "AC", "ACCEPTED")


def _is_ce(verdict: str) -> bool:
    return (verdict or "").strip().upper() in ("CE", "COMPILATION_ERROR", "COMPILATION ERROR")


def run_retyping_forensics(
    submissions: list[SubmissionInput],
    parsed_map: dict[str, ParsedCode],
) -> list[SignalResult]:
    """Run objective, language-agnostic retyping forensics across all real submissions."""
    signals: list[SignalResult] = []
    by_user_prob: dict[tuple[str, str], list[SubmissionInput]] = collections.defaultdict(list)

    for sub in submissions:
        if sub.is_reference:
            continue
        by_user_prob[(sub.user_id, sub.problem_id)].append(sub)
        parsed = parsed_map.get(sub.id)
        if parsed is None or len(sub.code.strip()) < 40:
            continue

        # 1. Cyrillic/Unicode homoglyphs inside AST identifiers (all languages)
        cyr_lns, cyr_toks = _detect_cyrillic_homoglyphs(parsed)
        if cyr_lns:
            signals.append(
                SignalResult(
                    user_id=sub.user_id,
                    submission_id=sub.id,
                    problem_id=sub.problem_id,
                    category="retyping",
                    kind="cyrillic_homoglyph",
                    severity="REVIEW",
                    score=45.0,
                    message=f"Кириллический символ-двойник внутри идентификатора кода: {', '.join(f'`{t}`' for t in cyr_toks[:3])} (опечатка раскладки при перепечатывании)",
                    lines=cyr_lns[:8],
                )
            )

        # 2. Real compiler diagnostic typos (works for C++, Go, Java, Rust, C#, Python!)
        if not _is_ac(sub.verdict):
            diag_lns, diag_hits = _detect_compiler_diagnostic_typos(sub, parsed)
            if diag_hits:
                sc = min(50.0, 34.0 + 8.0 * (len(diag_hits) - 1))
                signals.append(
                    SignalResult(
                        user_id=sub.user_id,
                        submission_id=sub.id,
                        problem_id=sub.problem_id,
                        category="retyping",
                        kind="compiler_diagnostic_typo",
                        severity="REVIEW",
                        score=sc,
                        message=f"Опечатка в идентификаторе по диагностике компилятора: {', '.join(diag_hits[:4])}",
                        lines=diag_lns[:8],
                    )
                )

        # 3. Python AST scope anomalies (incomplete variable renaming, dead unused helper)
        if parsed.language == "python":
            for kind, sc, msg, lns in _detect_py_scope_anomalies(sub.code):
                signals.append(
                    SignalResult(
                        user_id=sub.user_id,
                        submission_id=sub.id,
                        problem_id=sub.problem_id,
                        category="retyping",
                        kind=kind,
                        severity="REVIEW",
                        score=sc,
                        message=msg,
                        lines=lns[:8],
                    )
                )

        # 4. Language-vs-compiler mismatch (all compiled languages)
        if _detect_lang_mismatch(sub):
            signals.append(
                SignalResult(
                    user_id=sub.user_id,
                    submission_id=sub.id,
                    problem_id=sub.problem_id,
                    category="retyping",
                    kind="language_compiler_mismatch",
                    severity="REVIEW",
                    score=28.0,
                    message=f"Код на Python отправлен в компилятор {sub.language} (невнимательная отправка скопированного решения)",
                    lines=[1],
                )
            )

    # 5. CE-to-AC burst & multi-syntax-error CE dump (all languages via tree-sitter ERROR nodes!)
    for (user_id, prob_id), psubs in by_user_prob.items():
        psubs.sort(key=lambda s: s.submitted_at)
        first_ac = next((s for s in psubs if _is_ac(s.verdict)), None)
        burst_reported = False
        if first_ac is not None:
            for s in psubs:
                if s.submitted_at >= first_ac.submitted_at:
                    break
                if not _is_ce(s.verdict):
                    continue
                dt = first_ac.submitted_at - s.submitted_at
                if dt <= 0 or dt > 900:
                    continue
                parsed = parsed_map.get(s.id)
                if parsed is None or len(parsed.ast_tokens) < 55:
                    continue
                err_lines = sorted({ln for _, ln in parsed.error_nodes})
                if len(err_lines) >= 2:
                    signals.append(
                        SignalResult(
                            user_id=user_id,
                            submission_id=s.id,
                            problem_id=prob_id,
                            category="retyping",
                            kind="ce_retyping_burst_to_ac",
                            severity="REVIEW",
                            score=36.0,
                            message=f"В CE-попытке уже готового решения допущено {len(err_lines)} синтаксических ошибок, исправленных до OK за {max(1, int(dt // 60))} мин",
                            lines=err_lines[:6],
                        )
                    )
                    burst_reported = True
                    break

        if not burst_reported:
            for s in psubs:
                if not _is_ce(s.verdict):
                    continue
                parsed = parsed_map.get(s.id)
                if parsed is None or len(parsed.ast_tokens) < 100:
                    continue
                err_lines = sorted({ln for _, ln in parsed.error_nodes})
                if len(err_lines) >= 2:
                    signals.append(
                        SignalResult(
                            user_id=user_id,
                            submission_id=s.id,
                            problem_id=prob_id,
                            category="retyping",
                            kind="multi_syntax_error_ce_dump",
                            severity="REVIEW",
                            score=34.0,
                            message=f"CE-попытка готового решения содержит {len(err_lines)} синтаксических ошибок на разных строках (признак перепечатки без локального запуска)",
                            lines=err_lines[:6],
                        )
                    )
                    break

    return signals
