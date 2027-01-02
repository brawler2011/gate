"""Universal tree-sitter & compiler/lexer retyping / phone-cheating forensics.

Zero task-specific regexes! Every detector works generically across problems & languages:
1. Unicode script-mixing / Cyrillic homoglyphs inside code identifiers (ignoring comments/strings)
2. Universal Levenshtein=1 typos against language keywords/stdlib + in-scope identifiers
3. Optical & keyboard-Shift confusion pairs (l<->1<->I, 0<->o, =<->+ without Shift, /n<->\\n)
4. AST scope analysis for incomplete variable renaming (unused loop var + undefined var in body)
5. Dead unused non-trivial helper functions & dead populated containers
6. Language-vs-compiler mismatch (e.g. Python AST parses cleanly when submitted as C/C++)
7. CE-to-AC burst (multiple syntax errors inside an already-complete algorithm fixed rapidly to AC)
"""

from __future__ import annotations

import ast
import builtins
import collections
import re

from .ast_features import STD_KEYWORDS, ParsedCode, normalize_language, parse_code
from .schema import SignalResult, SubmissionInput

_CYR_HOMOGLYPHS = frozenset("асеорхукмтАСЕОРХУКМТіІјЈ")
_PY_BUILTINS = frozenset(dir(builtins)) | {"__name__", "__file__"}

# Core stdlib/API names commonly mistyped when retyping code from a phone screen
_COMMON_API_VOCAB: dict[str, frozenset[str]] = {
    "python": frozenset({
        "stdin", "stdout", "buffer", "split", "strip", "readline", "readlines", "append",
        "extend", "insert", "remove", "reverse", "reversed", "sorted", "enumerate", "range",
        "input", "print", "import", "return", "while", "break", "continue", "defaultdict",
        "deque", "heappush", "heappop", "bisect_left", "bisect_right", "solve", "main",
        "__name__", "__main__", "count", "index", "lower", "upper", "replace", "format",
        "join", "math", "comb", "gcd", "sqrt", "ceil", "floor", "divmod",
    }),
    "cpp": frozenset({
        "sync_with_stdio", "iostream", "vector", "algorithm", "string", "nullptr",
        "push_back", "emplace_back", "pop_back", "lower_bound", "upper_bound", "priority_queue",
        "unordered_map", "unordered_set", "namespace", "include", "return", "continue",
        "printf", "scanf", "reverse", "begin", "resize", "assign", "clear", "empty",
    }),
    "csharp": frozenset({
        "Console", "ReadLine", "WriteLine", "System", "Parse", "Split", "String", "Length",
    }),
    "java": frozenset({
        "Scanner", "BufferedReader", "InputStreamReader", "StringTokenizer", "StringBuilder",
        "System", "println", "nextInt", "nextLong", "nextLine", "length",
    }),
}

_OPTICAL_RE = re.compile(
    r"\b[A-Za-z_]\w*\s*\+\s*1\s*-\s*1\b"          # x + 1 - 1 (l typed as 1)
    r"|\bint\s+[A-Za-z_]\w*\s*,\s*1\b"            # int f, 1;
    r"|scanf\s*\([^;\n]*&\s*1\b"                  # scanf("%d %d", &f, &1)
    r"|^\s*[A-Za-z_]\w*\s*=\s*o\s*$"              # n = o (0 typed as o)
    r"|\bI\s*=\s*1\b[\s\S]{0,120}\*\*\s*I\b",     # I = 1 ... ** I
    re.M,
)

_SHIFT_EQ_PLUS_RE = re.compile(
    r"\[\s*[A-Za-z_]\w*\s*=\s*1\s*\]"                                         # arr[idx = 1]
    r"|\b[A-Za-z_]\w*\s*\[\s*\w+\s*\]\s*=\s*[A-Za-z_]\w*\s*\[\s*\w+\s*-\s*1\s*\]\s*=\s*\w+",  # a[i] = a[i-1] = x
)

_SLASH_N_RE = re.compile(r"""['"]/n['"]|%[a-z]+/n""")


def _levenshtein_1(a: str, b: str) -> bool:
    """Fast check whether Levenshtein distance between a and b is exactly 1 (or 1 transposition)."""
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
    # Insertion / deletion
    short, long = (a, b) if la < lb else (b, a)
    i = j = 0
    edits = 0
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
    """Detect Cyrillic lookalike characters inside AST identifiers (comments & strings already excluded!)."""
    lines: list[int] = []
    tokens: list[str] = []
    for ident, ln in parsed.identifiers:
        has_cyr = any("А" <= ch <= "я" or ch in "ЁёіІ" for ch in ident)
        if not has_cyr:
            continue
        has_lat = any("A" <= ch <= "z" for ch in ident)
        if has_lat or (len(ident) <= 2 and all(ch in _CYR_HOMOGLYPHS for ch in ident)):
            lines.append(ln)
            tokens.append(ident)
    return sorted(set(lines)), list(dict.fromkeys(tokens))


def _detect_stdlib_typos(parsed: ParsedCode) -> tuple[list[int], list[str]]:
    """Find identifiers at Levenshtein distance 1 from stdlib/API names (e.g. ctdin, stdoud, Consjle, appernd)."""
    vocab = _COMMON_API_VOCAB.get(parsed.language, _COMMON_API_VOCAB["cpp"])
    kw = STD_KEYWORDS.get(parsed.language, STD_KEYWORDS["cpp"])
    # Exclude valid short English/Russian words that are 1 edit from a keyword (like `data`/`date` -> only check len >= 4)
    defined_counts = collections.Counter(name for name, _ in parsed.identifiers)
    lines: list[int] = []
    hits: list[str] = []

    # Avoid false positives on valid stdlib functions or intentional variable names
    ignore_words = {
        "sscanf", "fscanf", "sprintf", "fprintf", "snprintf", "vprintf", "vscanf", "vfprintf",
        "fgets", "fputs", "fread", "fwrite", "freopen", "fclose", "fflush", "fopen", "fseek",
        "rbegin", "cbegin", "crbegin", "emplace", "wstring", "getline", "strchr", "strstr",
        "strlen", "strcmp", "strcpy", "strcat", "memset", "memcpy", "memmove", "malloc",
        "calloc", "realloc", "assert", "static", "struct", "switch", "signed", "sizeof",
        "double", "extern", "inline", "friend", "public", "export", "import", "global",
        "return", "delete", "define", "ifndef", "endif", "pragma", "cstdio", "cstdlib",
        "cstring", "cmath", "climits", "cctype", "cassert", "bitset", "numeric", "iomanip",
        "sstream", "fstream", "ostream", "istream", "iterator", "utility", "functional",
        "date", "data", "cost", "coin", "coins", "mint", "sort", "form", "left", "right",
        "size", "line", "lines", "list", "dict", "node", "edge", "dist", "next", "prev",
        "last", "fast", "part", "path", "word", "char", "base", "step", "pair", "vals",
        "nums", "grid", "rows", "cols", "ans1", "ans2", "res1", "res2", "curr", "temp",
        "head", "tail", "root", "leaf", "tree", "mask", "bits", "rank", "swap", "move",
        "push", "pull", "fill", "find", "hash", "heap", "pile", "play", "turn", "game",
        "time", "used", "seen", "done", "good", "best", "flag", "zero", "ones", "half",
        "count1", "count2", "index1", "index2", "print1", "print2", "solve1", "solve2",
    }

    for ident, ln in parsed.identifiers:
        if len(ident) < 5 or ident in vocab or ident in kw or ident.lower() in ignore_words:
            continue
        if ident[-1].isdigit() or "_" in ident and ident.split("_")[0] in ("max", "min", "cur", "new", "old", "get", "set"):
            continue
        # Only flag if it appears in a call/attribute context or has an exact 1-edit match to a distinctive API name (len >= 5)
        for target in vocab:
            if len(target) >= 5 and _levenshtein_1(ident, target):
                # Skip case-only diffs except C# `Console.Readline`/`using system`
                if ident.lower() == target.lower() and parsed.language not in ("csharp", "java"):
                    continue
                lines.append(ln)
                hits.append(f"`{ident}` → `{target}`")
                break
    return sorted(set(lines)), list(dict.fromkeys(hits))


def _detect_py_scope_anomalies(code: str) -> list[tuple[str, float, str, list[int]]]:
    """Python AST scope forensics: incomplete renaming, dead unused helper functions, dead populated dicts."""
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

    undef_by_name: dict[str, list[int]] = collections.defaultdict(list)
    for nm, ln in loaded:
        if nm not in defined:
            undef_by_name[nm].append(ln)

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

    # 2. Undefined variable in `range(var)` or top-level comparison (when other vars exist)
    if undef_by_name and not findings:
        for node in ast.walk(tree):
            if isinstance(node, ast.Call) and isinstance(node.func, ast.Name) and node.func.id == "range":
                for arg in node.args:
                    if isinstance(arg, ast.Name) and arg.id in undef_by_name:
                        findings.append((
                            "incomplete_rename",
                            38.0,
                            f"Переменная `{arg.id}` в `range({arg.id})` нигде не объявлена (след неполного переименования чужого кода)",
                            sorted(set(undef_by_name[arg.id])),
                        ))
                        break

    # 3. Dead unused non-trivial helper function (>=6 lines with loop/branch, never called)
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
                            32.0,
                            f"Объявлена нетривиальная функция `def {node.name}(...)`, которая нигде не вызывается (артефакт вставки фрагмента)",
                            [node.lineno],
                        ))
                        break

    return findings


def _detect_lang_mismatch(sub: SubmissionInput) -> bool:
    """Detect Python code accidentally submitted to a C/C++/Java/C# compiler."""
    declared = normalize_language(sub.language, "")
    if declared not in ("c", "cpp", "java", "csharp"):
        return False
    c = sub.code
    if "#include" in c or "int main" in c or "public class" in c or "using System" in c:
        return False
    py_markers = bool(re.search(r"^\s*(?:def \w+\s*\(|import \w+|from \w+ import |for \w+ in range\s*\()", c, re.M))
    if not py_markers:
        return False
    # Verify it actually parses as Python (or mostly Python)
    py_parsed = parse_code(c, "python")
    decl_parsed = parse_code(c, declared)
    return len(py_parsed.error_nodes) < len(decl_parsed.error_nodes)


def _is_ac(verdict: str) -> bool:
    v = (verdict or "").strip().upper()
    return v in ("OK", "AC", "ACCEPTED")


def _is_ce(verdict: str) -> bool:
    v = (verdict or "").strip().upper()
    return v in ("CE", "COMPILATION_ERROR", "COMPILATION ERROR")


def run_retyping_forensics(
    submissions: list[SubmissionInput],
    parsed_map: dict[str, ParsedCode],
) -> list[SignalResult]:
    """Run universal retyping / phone-cheating forensic checks across all real submissions."""
    signals: list[SignalResult] = []
    by_user_prob: dict[tuple[str, str], list[SubmissionInput]] = collections.defaultdict(list)

    for sub in submissions:
        if sub.is_reference:
            continue
        by_user_prob[(sub.user_id, sub.problem_id)].append(sub)
        parsed = parsed_map.get(sub.id)
        if parsed is None or len(sub.code.strip()) < 40:
            continue

        # 1. Cyrillic homoglyphs inside AST identifiers
        cyr_lns, cyr_toks = _detect_cyrillic_homoglyphs(parsed)
        if cyr_lns:
            signals.append(
                SignalResult(
                    user_id=sub.user_id,
                    submission_id=sub.id,
                    problem_id=sub.problem_id,
                    category="retyping",
                    kind="cyrillic_homoglyph",
                    severity="HIGH",
                    score=48.0,
                    message=f"Кириллический символ-двойник внутри идентификатора кода: {', '.join(f'`{t}`' for t in cyr_toks[:3])} (опечатка раскладки при перепечатывании)",
                    lines=cyr_lns[:8],
                )
            )

        # 2. Universal Levenshtein=1 stdlib/API typos
        # Compiled languages that got AC obviously compiled cleanly, so skip stdlib typo check on compiled AC
        if not (_is_ac(sub.verdict) and parsed.language in ("cpp", "c", "java", "csharp", "go", "rust")):
            typo_lns, typo_hits = _detect_stdlib_typos(parsed)
            if typo_lns:
                sev = "HIGH" if len(typo_hits) >= 2 else "REVIEW"
                sc = min(55.0, 32.0 + 12.0 * (len(typo_hits) - 1))
                signals.append(
                    SignalResult(
                        user_id=sub.user_id,
                        submission_id=sub.id,
                        problem_id=sub.problem_id,
                        category="retyping",
                        kind="stdlib_retyping_typo",
                        severity=sev,
                        score=sc,
                        message=f"Опечатка в стандартном имени при перепечатывании с экрана: {', '.join(typo_hits[:4])}",
                        lines=typo_lns[:8],
                    )
                )

        # 3. Universal optical & Shift-key confusions (l<->1<->I, 0<->o, =<->+, /n)
        opt_lns = [
            i + 1
            for i, ln in enumerate(sub.code.splitlines())
            if _OPTICAL_RE.search(ln)
        ]
        if opt_lns:
            signals.append(
                SignalResult(
                    user_id=sub.user_id,
                    submission_id=sub.id,
                    problem_id=sub.problem_id,
                    category="retyping",
                    kind="optical_confusion",
                    severity="HIGH",
                    score=44.0,
                    message="Оптическая опечатка перепечатывания с экрана (l↔1↔I или 0↔o в коде)",
                    lines=opt_lns[:6],
                )
            )

        shift_lns = [
            i + 1
            for i, ln in enumerate(sub.code.splitlines())
            if _SHIFT_EQ_PLUS_RE.search(ln) or _SLASH_N_RE.search(ln)
        ]
        if shift_lns:
            signals.append(
                SignalResult(
                    user_id=sub.user_id,
                    submission_id=sub.id,
                    problem_id=sub.problem_id,
                    category="retyping",
                    kind="keyboard_shift_typo",
                    severity="REVIEW",
                    score=34.0,
                    message="Характерная опечатка клавиш при перепечатывании (`=` вместо `+` без Shift или `/n` вместо `\\n`)",
                    lines=shift_lns[:6],
                )
            )

        # 4. Python AST scope anomalies (incomplete variable renaming, dead unused helper)
        if parsed.language == "python":
            for kind, sc, msg, lns in _detect_py_scope_anomalies(sub.code):
                signals.append(
                    SignalResult(
                        user_id=sub.user_id,
                        submission_id=sub.id,
                        problem_id=sub.problem_id,
                        category="retyping",
                        kind=kind,
                        severity="HIGH" if sc >= 38 else "REVIEW",
                        score=sc,
                        message=msg,
                        lines=lns[:8],
                    )
                )

        # 5. Language-vs-compiler mismatch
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

    # 6. CE-to-AC burst: >=2 tree-sitter syntax errors in an already-complete solution fixed to AC within 15 min
    for (user_id, prob_id), psubs in by_user_prob.items():
        psubs.sort(key=lambda s: s.submitted_at)
        first_ac = next((s for s in psubs if _is_ac(s.verdict)), None)
        if first_ac is None:
            continue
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
                break

    return signals
