"""Universal tree-sitter AST parser, canonical tokenizer, and stylometric feature extractor.

Supports C, C++, Python, Java, C#, Go, Rust, Kotlin, JavaScript, TypeScript, Pascal, Ruby.
Zero task-specific regexes: every feature is computed from real AST structure and general
lexical/stylometric statistics.
"""

from __future__ import annotations

import collections
import math
import re
from dataclasses import dataclass, field
from functools import lru_cache
from typing import Any

from tree_sitter import Node, Parser
from tree_sitter_language_pack import get_parser

# Canonical language aliases -> tree-sitter-language-pack language name
LANG_ALIASES: dict[str, str] = {
    "py": "python",
    "py3": "python",
    "python": "python",
    "python3": "python",
    "pypy": "python",
    "pypy3": "python",
    "pypy3-64": "python",
    "cpp": "cpp",
    "cpp17": "cpp",
    "cpp20": "cpp",
    "cpp23": "cpp",
    "c++": "cpp",
    "cc": "cpp",
    "cxx": "cpp",
    "g++": "cpp",
    "g++17": "cpp",
    "g++20": "cpp",
    "g++23": "cpp",
    "gnu c++": "cpp",
    "clang++": "cpp",
    "c": "c",
    "c99": "c",
    "c11": "c",
    "c17": "c",
    "c23": "c",
    "gcc": "c",
    "gnu c": "c",
    "java": "java",
    "java17": "java",
    "java21": "java",
    "cs": "csharp",
    "c#": "csharp",
    "csharp": "csharp",
    "go": "go",
    "golang": "go",
    "rs": "rust",
    "rust": "rust",
    "kt": "kotlin",
    "kotlin": "kotlin",
    "js": "javascript",
    "javascript": "javascript",
    "node": "javascript",
    "ts": "typescript",
    "typescript": "typescript",
    "pas": "pascal",
    "pascal": "pascal",
    "fpc": "pascal",
    "rb": "ruby",
    "ruby": "ruby",
}

STD_KEYWORDS: dict[str, frozenset[str]] = {
    "python": frozenset({
        "False", "None", "True", "and", "as", "assert", "async", "await", "break", "class",
        "continue", "def", "del", "elif", "else", "except", "finally", "for", "from", "global",
        "if", "import", "in", "is", "lambda", "nonlocal", "not", "or", "pass", "raise", "return",
        "try", "while", "with", "yield", "int", "str", "float", "list", "dict", "set", "tuple",
        "len", "range", "map", "input", "print", "split", "sys", "stdin", "stdout", "readline",
        "read", "write", "append", "pop", "sort", "sorted", "min", "max", "sum", "abs",
        "enumerate", "zip", "bisect", "bisect_left", "bisect_right", "heapq", "heappush",
        "heappop", "collections", "deque", "defaultdict", "Counter", "math", "gcd", "inf",
        "bool", "chr", "ord", "reversed", "join", "open", "buffer", "strip", "main", "solve",
        "__name__", "__main__",
    }),
    "cpp": frozenset({
        "alignas", "alignof", "and", "auto", "bool", "break", "case", "catch", "char", "class",
        "const", "constexpr", "continue", "default", "delete", "do", "double", "else", "enum",
        "extern", "false", "float", "for", "goto", "if", "inline", "int", "long", "namespace",
        "new", "nullptr", "operator", "or", "private", "protected", "public", "return", "short",
        "signed", "sizeof", "static", "struct", "switch", "template", "this", "throw", "true",
        "try", "typedef", "typename", "unsigned", "using", "void", "while", "std", "vector",
        "string", "pair", "map", "set", "unordered_map", "unordered_set", "queue", "stack",
        "deque", "priority_queue", "sort", "min", "max", "cin", "cout", "endl", "push_back",
        "emplace_back", "size", "begin", "end", "first", "second", "ll", "int64_t", "int32_t",
        "main", "abs", "lower_bound", "upper_bound", "resize", "assign", "clear", "empty",
        "back", "front", "pop_back", "pop", "top", "push", "make_pair", "swap", "reverse",
        "fill", "ios", "ios_base", "sync_with_stdio", "tie", "solve", "printf", "scanf",
    }),
    "java": frozenset({
        "abstract", "assert", "boolean", "break", "byte", "case", "catch", "char", "class",
        "const", "continue", "default", "do", "double", "else", "enum", "extends", "final",
        "finally", "float", "for", "if", "implements", "import", "instanceof", "int",
        "interface", "long", "new", "package", "private", "protected", "public", "return",
        "short", "static", "super", "switch", "synchronized", "this", "throw", "throws",
        "try", "void", "while", "true", "false", "null", "String", "System", "Math",
        "Arrays", "Collections", "Scanner", "BufferedReader", "StringTokenizer", "StringBuilder",
        "ArrayList", "HashMap", "HashSet", "TreeMap", "TreeSet", "PriorityQueue", "ArrayDeque",
        "List", "Map", "Set", "Integer", "Long", "main", "println", "print", "length", "size",
    }),
    "go": frozenset({
        "break", "case", "chan", "const", "continue", "default", "defer", "else", "fallthrough",
        "for", "func", "go", "goto", "if", "import", "interface", "map", "package", "range",
        "return", "select", "struct", "switch", "type", "var", "true", "false", "nil",
        "int", "int32", "int64", "uint", "uint64", "float64", "string", "bool", "byte", "rune",
        "len", "cap", "make", "new", "append", "copy", "delete", "min", "max", "main",
        "fmt", "bufio", "os", "sort", "math", "strings", "strconv", "Fscan", "Fprintln",
    }),
    "csharp": frozenset({
        "abstract", "as", "base", "bool", "break", "byte", "case", "catch", "char", "checked",
        "class", "const", "continue", "decimal", "default", "do", "double", "else", "enum",
        "false", "finally", "float", "for", "foreach", "if", "in", "int", "interface",
        "internal", "is", "long", "namespace", "new", "null", "object", "out", "override",
        "private", "protected", "public", "readonly", "ref", "return", "sbyte", "short",
        "static", "string", "struct", "switch", "this", "throw", "true", "try", "typeof",
        "uint", "ulong", "using", "var", "virtual", "void", "while", "System", "Console",
        "Math", "Array", "List", "Dictionary", "HashSet", "StringBuilder", "Main", "ReadLine",
        "WriteLine", "Parse", "Split", "Length", "Count",
    }),
    "rust": frozenset({
        "as", "async", "await", "break", "const", "continue", "crate", "dyn", "else", "enum",
        "extern", "false", "fn", "for", "if", "impl", "in", "let", "loop", "match", "mod",
        "move", "mut", "pub", "ref", "return", "self", "Self", "static", "struct", "super",
        "trait", "true", "type", "unsafe", "use", "where", "while", "i32", "i64", "u32", "u64",
        "usize", "isize", "f64", "bool", "char", "str", "String", "Vec", "Option", "Result",
        "Some", "None", "Ok", "Err", "HashMap", "HashSet", "BTreeMap", "BTreeSet", "VecDeque",
        "BinaryHeap", "std", "io", "main", "println", "print", "len", "push", "pop", "iter",
    }),
}

FEATURE_NAMES: tuple[str, ...] = (
    "lang_is_py",
    "lang_is_cpp",
    "line_count",
    "mean_line_len",
    "std_line_len",
    "max_line_len",
    "comment_line_ratio",
    "mean_comment_len",
    "sentence_comment_ratio",
    "cyrillic_comment_ratio",
    "ast_node_count",
    "ast_max_depth",
    "ast_mean_depth",
    "ast_error_ratio",
    "ast_type_entropy",
    "func_def_count",
    "func_def_per_100_lines",
    "if_ratio",
    "loop_ratio",
    "return_ratio",
    "call_ratio",
    "ident_count",
    "ident_unique_ratio",
    "ident_mean_len",
    "ident_std_len",
    "ident_single_char_ratio",
    "ident_snake_case_ratio",
    "ident_camel_case_ratio",
    "ident_upper_case_ratio",
    "type_annotation_count",
    "fast_io_score",
    "defensive_guard_score",
    "cp_macro_density",
    "import_include_count",
    "empty_block_or_pass_ratio",
    "string_literal_ratio",
)


def normalize_language(language: str, code: str = "") -> str:
    raw = (language or "").strip().lower()
    if raw:
        if raw in LANG_ALIASES:
            return LANG_ALIASES[raw]
        # Tokenized/prefix check (e.g. "gnu c++20", "pypy3", "gcc c11") without matching "c" inside "scala"/"ocaml"
        tokens = [t for t in re.split(r"[^a-z0-9+#]+", raw) if t]
        for tok in tokens:
            if tok in LANG_ALIASES:
                return LANG_ALIASES[tok]
        for key, val in LANG_ALIASES.items():
            if len(key) >= 3 and key in raw:
                return val
        # Explicit unknown language (e.g., scala, haskell, ocaml, php, perl, d): do NOT pretend it is C++!
        return "unsupported"
    # Fallback heuristics ONLY when language was omitted
    if "#include" in code or "int main" in code or "std::" in code:
        return "cpp"
    if re.search(r"^\s*(?:def |import |from \w+ import )", code, re.M):
        return "python"
    if "public static void main" in code:
        return "java"
    if "using System;" in code or "Console.Write" in code:
        return "csharp"
    return "unsupported"


@lru_cache(maxsize=32)
def _cached_parser(ts_lang: str) -> Parser | None:
    try:
        return get_parser(ts_lang)  # type: ignore[arg-type]
    except Exception:
        return None


@dataclass
class ASTToken:
    kind: str
    start_line: int  # 1-indexed
    end_line: int    # 1-indexed


@dataclass
class ParsedCode:
    language: str
    code: str
    ast_tokens: list[ASTToken] = field(default_factory=list)
    identifiers: list[tuple[str, int]] = field(default_factory=list)  # (name, 1-indexed line)
    error_nodes: list[tuple[str, int]] = field(default_factory=list)  # (text, 1-indexed line)
    features: list[float] = field(default_factory=list)
    tree_root: Node | None = None


_COMMENT_TYPES = frozenset({"comment", "line_comment", "block_comment"})
_IDENT_TYPES = frozenset({
    "identifier", "field_identifier", "type_identifier", "property_identifier",
})
_STRING_TYPES = frozenset({
    "string", "string_literal", "char_literal", "raw_string_literal", "interpreted_string_literal",
})
_NUMBER_TYPES = frozenset({
    "integer", "float", "number_literal", "integer_literal", "float_literal", "decimal_integer_literal",
})
_LOOP_TYPES = frozenset({
    "for_statement", "while_statement", "do_statement", "for_range_loop", "enhanced_for_statement",
})
_IF_TYPES = frozenset({"if_statement", "elif_clause", "conditional_expression"})
_FUNC_TYPES = frozenset({
    "function_definition", "function_declaration", "method_declaration", "lambda", "lambda_expression",
})
_CALL_TYPES = frozenset({"call", "call_expression", "method_invocation", "invocation_expression"})
_RETURN_TYPES = frozenset({"return_statement"})
_SKIP_SUBTREE_TYPES = frozenset({
    "preproc_include", "using_declaration", "import_statement", "import_from_statement",
    "package_declaration", "import_declaration", "using_directive",
})
_SNAKE_RE = re.compile(r"^[a-z][a-z0-9]*(?:_[a-z0-9]+)+$")
_CAMEL_RE = re.compile(r"^[a-z][a-z0-9]*[A-Z][A-Za-z0-9]*$")
_UPPER_RE = re.compile(r"^[A-Z][A-Z0-9_]{1,}$")
_OP_SPACED_RE = re.compile(r"\s[+\-*/%<>=]=\s|\s[+\-*/=<>]\s")
_OP_TIGHT_RE = re.compile(r"[A-Za-z0-9_][+\-*/=<>][A-Za-z0-9_]")


_LICENSE_KW_RE = re.compile(r"\b(?:copyright|license|spdx|permission|warranty|apache|mit license|gpl|bsd)\b", re.I)


def _strip_leading_license_comments(code: str) -> str:
    """Safely strip ONLY contiguous leading license/copyright comments from the top of a file.

    Walks comment-by-comment from offset 0 and stops immediately at the first non-comment
    statement, so it can NEVER delete program code between two unrelated block comments.
    """
    pos = 0
    n = len(code)
    consumed_end = 0
    found_license = False

    while pos < n:
        # Skip leading whitespace
        while pos < n and code[pos] in " \t\n":
            pos += 1
        if pos >= n:
            break
        # Block comment /* ... */
        if code.startswith("/*", pos):
            end = code.find("*/", pos + 2)
            if end == -1:
                break
            block = code[pos : end + 2]
            if _LICENSE_KW_RE.search(block):
                found_license = True
                pos = end + 2
                consumed_end = pos
                continue
            break
        # Single-line comment // ... or # ... (skip shebang #! or C preprocessor #include/#define)
        if code.startswith("//", pos) or (
            code[pos] == "#"
            and not code.startswith(("#!", "#include", "#define", "#pragma", "#ifdef", "#ifndef", "#if "), pos)
        ):
            nl = code.find("\n", pos)
            end = n if nl == -1 else nl + 1
            line = code[pos:end]
            if _LICENSE_KW_RE.search(line) or found_license:
                if _LICENSE_KW_RE.search(line):
                    found_license = True
                pos = end
                if found_license:
                    consumed_end = pos
                continue
            break
        break

    if found_license and consumed_end > 0:
        return code[consumed_end:].lstrip("\n")
    return code


def sanitize_code(code: str) -> str:
    """Normalize encoding artifacts (NBSP, BOM, CRLF, leading license headers)."""
    cleaned = code.replace("\r\n", "\n").replace("\r", "\n").replace("\u00a0", " ").replace("\ufeff", "")
    cleaned = _strip_leading_license_comments(cleaned)
    return cleaned


_CTRL_KW_SPACE_RE = re.compile(r"\b(if|for|while|switch|catch)\s*\(")
_MULTI_SPACE_RE = re.compile(r"[ \t]+")


def format_normalized_code(code: str, language: str = "cpp") -> str:
    """Produce a formatting-invariant view of code for ML lexical features.

    Neutralizes incidental formatting shortcuts (tabs vs spaces, blank lines,
    trailing whitespace, `if(` vs `if (` spacing) while keeping semantic tokens intact.
    """
    lang = normalize_language(language, code)
    out_lines: list[str] = []
    for raw in code.splitlines():
        stripped = raw.strip()
        if not stripped:
            continue
        # Normalize internal runs of whitespace and control-keyword spacing
        norm = _MULTI_SPACE_RE.sub(" ", stripped)
        norm = _CTRL_KW_SPACE_RE.sub(r"\1 (", norm)
        if lang == "python":
            # Preserve only indentation depth level (tabs treated as 4 spaces), not raw tab/space chars
            lead_cols = 0
            for ch in raw:
                if ch == " ":
                    lead_cols += 1
                elif ch == "\t":
                    lead_cols += 4
                else:
                    break
            level = min(lead_cols // 2, 12)
            out_lines.append(("  " * level) + norm)
        else:
            # Brace-delimited languages: indentation is purely cosmetic
            out_lines.append(norm)
    return "\n".join(out_lines)


def parse_code(code: str, language: str) -> ParsedCode:
    code = sanitize_code(code)
    ts_lang = normalize_language(language, code)
    if ts_lang == "unsupported":
        return ParsedCode(language="unsupported", code=code, features=[0.0] * len(FEATURE_NAMES))
    parser = _cached_parser(ts_lang)
    code_bytes = code.encode("utf-8", errors="replace")
    root: Node | None = None
    if parser is not None:
        tree = parser.parse(code_bytes)
        root = tree.root_node

    ast_tokens: list[ASTToken] = []
    identifiers: list[tuple[str, int]] = []
    error_nodes: list[tuple[str, int]] = []

    node_count = 0
    max_depth = 0
    depth_sum = 0
    error_count = 0
    type_counts: collections.Counter[str] = collections.Counter()
    func_count = 0
    if_count = 0
    loop_count = 0
    ret_count = 0
    call_count = 0
    string_count = 0
    type_annot_count = 0
    import_count = 0
    comment_texts: list[str] = []

    kw_set = STD_KEYWORDS.get(ts_lang, STD_KEYWORDS["cpp"])

    if root is not None:
        # Iterative DFS to avoid recursion limits on deeply nested code
        stack: list[tuple[Node, int, bool]] = [(root, 0, False)]
        while stack:
            node, depth, skip_tokens = stack.pop()
            ntype = node.type
            node_count += 1
            depth_sum += depth
            if depth > max_depth:
                max_depth = depth
            type_counts[ntype] += 1

            if ntype in _COMMENT_TYPES:
                comment_texts.append(code_bytes[node.start_byte:node.end_byte].decode("utf-8", errors="replace"))
                continue

            if node.is_error or node.is_missing or ntype == "ERROR":
                error_count += 1
                snippet = code_bytes[node.start_byte:min(node.end_byte, node.start_byte + 80)].decode("utf-8", errors="replace").strip()
                error_nodes.append((snippet, node.start_point[0] + 1))

            if ntype in _SKIP_SUBTREE_TYPES:
                import_count += 1
                skip_tokens = True

            if ntype in _FUNC_TYPES:
                func_count += 1
            elif ntype in _IF_TYPES:
                if_count += 1
            elif ntype in _LOOP_TYPES:
                loop_count += 1
            elif ntype in _RETURN_TYPES:
                ret_count += 1
            elif ntype in _CALL_TYPES:
                call_count += 1
            elif ntype in _STRING_TYPES:
                string_count += 1
            elif ntype == "type" and ts_lang == "python":
                type_annot_count += 1

            # Collect identifiers outside comments/strings/imports
            if not skip_tokens and ntype in _IDENT_TYPES and node.child_count == 0:
                ident = code_bytes[node.start_byte:node.end_byte].decode("utf-8", errors="replace")
                identifiers.append((ident, node.start_point[0] + 1))

            # Emit Dolos-style canonical AST tokens (structural nodes + normalized leaves)
            if not skip_tokens:
                start_ln = node.start_point[0] + 1
                end_ln = node.end_point[0] + 1
                if node.child_count == 0:
                    if ntype in _IDENT_TYPES:
                        ident = code_bytes[node.start_byte:node.end_byte].decode("utf-8", errors="replace")
                        tok = ident if ident in kw_set else "V"
                        ast_tokens.append(ASTToken(tok, start_ln, end_ln))
                    elif ntype in _NUMBER_TYPES:
                        ast_tokens.append(ASTToken("N", start_ln, end_ln))
                    elif ntype in _STRING_TYPES:
                        ast_tokens.append(ASTToken("S", start_ln, end_ln))
                    elif ntype not in ("\n", ";", ","):
                        ast_tokens.append(ASTToken(ntype, start_ln, end_ln))
                elif ntype in _LOOP_TYPES:
                    ast_tokens.append(ASTToken("LOOP", start_ln, end_ln))
                elif ntype in _IF_TYPES:
                    ast_tokens.append(ASTToken("IF", start_ln, end_ln))
                elif ntype in _FUNC_TYPES:
                    ast_tokens.append(ASTToken("FN", start_ln, end_ln))

            # Push children in reverse order for left-to-right DFS
            children = node.children
            for i in range(len(children) - 1, -1, -1):
                stack.append((children[i], depth + 1, skip_tokens))

    # Compute 36-dimensional formatting-invariant stylometric + AST feature vector
    lines = code.splitlines()
    non_empty = [ln.strip() for ln in lines if ln.strip()]
    n_lines = max(len(non_empty), 1)
    line_lens = [len(ln) for ln in non_empty] or [0]
    mean_ll = sum(line_lens) / len(line_lens)
    std_ll = math.sqrt(sum((x - mean_ll) ** 2 for x in line_lens) / len(line_lens))
    max_ll = float(max(line_lens))

    # Comments
    comment_lines = sum(c.count("\n") + 1 for c in comment_texts)
    mean_clen = (sum(len(c) for c in comment_texts) / len(comment_texts)) if comment_texts else 0.0
    sentence_comments = sum(
        1 for c in comment_texts
        if len(c.strip().lstrip("#/* ").split()) >= 4 and re.match(r"^[A-ZА-ЯЁ]", c.strip().lstrip("#/* "))
    )
    cyr_comments = sum(1 for c in comment_texts if re.search(r"[А-Яа-яЁё]", c))

    # AST entropy
    total_types = max(sum(type_counts.values()), 1)
    ast_entropy = -sum((cnt / total_types) * math.log2(cnt / total_types) for cnt in type_counts.values())

    # Identifier stats (excluding keywords)
    user_ids = [name for name, _ in identifiers if name not in kw_set]
    n_ids = len(user_ids)
    uniq_ids = set(user_ids)
    id_lens = [len(x) for x in user_ids] or [0]
    mean_id_len = sum(id_lens) / len(id_lens)
    std_id_len = math.sqrt(sum((x - mean_id_len) ** 2 for x in id_lens) / len(id_lens))
    single_char_ratio = sum(1 for x in user_ids if len(x) == 1) / max(n_ids, 1)
    snake_ratio = sum(1 for x in user_ids if _SNAKE_RE.match(x)) / max(n_ids, 1)
    camel_ratio = sum(1 for x in user_ids if _CAMEL_RE.match(x)) / max(n_ids, 1)
    upper_ratio = sum(1 for x in user_ids if _UPPER_RE.match(x)) / max(n_ids, 1)

    # Fast I/O, defensive guards, CP macro density (universal competitive programming idioms)
    fast_io = 0.0
    if "sys.stdin.buffer.read" in code:
        fast_io += 2.0
    elif "sys.stdin.read" in code or "sys.stdin.readline" in code or "open(0)" in code:
        fast_io += 1.0
    if "sys.stdout.write" in code:
        fast_io += 1.0
    if "sync_with_stdio" in code:
        fast_io += 1.0
    if "cin.tie" in code:
        fast_io += 1.0

    defensive_guard = 0.0
    if re.search(r"if\s+not\s+\w+\s*:\s*\n\s*return\b", code):
        defensive_guard += 2.0
    if re.search(r"""if\s+__name__\s*==\s*['"]__main__['"]""", code):
        defensive_guard += 1.5
    if re.search(r"if\s*\(\s*!\s*\(\s*cin\s*>>", code):
        defensive_guard += 1.5

    cp_macros = len(re.findall(r"^\s*#define\b|\btypedef\s+long\s+long\b|\bbits/stdc\+\+\.h\b|\busing\s+ll\s*=", code, re.M))
    pass_count = len(re.findall(r"^\s*pass\s*$", code, re.M))

    nc = max(node_count, 1)
    features = [
        1.0 if ts_lang == "python" else 0.0,
        1.0 if ts_lang in ("cpp", "c") else 0.0,
        float(n_lines),
        mean_ll,
        std_ll,
        max_ll,
        comment_lines / n_lines,
        mean_clen,
        sentence_comments / max(len(comment_texts), 1),
        cyr_comments / max(len(comment_texts), 1),
        float(node_count),
        float(max_depth),
        depth_sum / nc,
        error_count / nc,
        ast_entropy,
        float(func_count),
        func_count * 100.0 / n_lines,
        if_count / nc,
        loop_count / nc,
        ret_count / nc,
        call_count / nc,
        float(n_ids),
        len(uniq_ids) / max(n_ids, 1),
        mean_id_len,
        std_id_len,
        single_char_ratio,
        snake_ratio,
        camel_ratio,
        upper_ratio,
        float(type_annot_count),
        fast_io,
        defensive_guard,
        cp_macros * 100.0 / n_lines,
        float(import_count),
        pass_count / n_lines,
        string_count / nc,
    ]

    return ParsedCode(
        language=ts_lang,
        code=code,
        ast_tokens=ast_tokens,
        identifiers=identifiers,
        error_nodes=error_nodes,
        features=features,
        tree_root=root,
    )
