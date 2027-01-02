# Gate Integrity («Ban Machine») — Benchmark Report

## 1. Architecture (3 Deterministic, Evidence-Backed Engines)
Standalone probabilistic ML AI-code classification was intentionally removed after independent audit showed public Human-vs-AI datasets are confounded by formatting and prompt shortcuts. Every alert in Gate Integrity is backed by verifiable, inspectable evidence:

1. **AST Winnowing Plagiarism & Collusion Engine** (`tree-sitter` canonical AST tokens, IDF-weighted fingerprints, connected collusion clusters, and **virtual AI reference participants `__ref_*`** — works across C, C++, Python, Java, Go, C#, Rust, Kotlin, JS/TS, Pascal, Ruby, including broken CE code).
2. **Retyping / Phone-Cheating Forensics** (real `compiler_output` diagnostics, Cyrillic homoglyphs inside AST identifiers, Python AST dead-write/incomplete-rename typos, language-vs-compiler mismatch, CE-to-AC burst and multi-error CE dumps).
3. **Contest-Format & Difficulty-Aware Statistical Anomaly Engine** (adapts to onsite vs online and 5h vs 30d duration via sessionized solve bursts, empirical difficulty, skill inversion, and intra-user AST stylometric discontinuity).

## 2. Full Western IR-Plag Plagiarism Benchmark (All Pairs, No Truncation)
| Cases | Evaluated Pairs | Precision | Recall | F1 | FPR |
|---:|---:|---:|---:|---:|---:|
| 7 | 460 | **0.912** | 0.321 | 0.475 | 0.105 |

## 3. Integration Contest Simulations (Honest Users = Verified ICPC Accepted Solutions, 1 per Archive Problem)
| Contest | Format | Duration | Cheaters Caught (TP) | HIGH | Honest FP (HIGH FP) | FPR | Clusters | Ref AI Matches |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| `onsite_5h` | onsite | 5.0h | 6/6 | 6 | 0/24 (0) | 0.000 | 7 | 6 |
| `online_5h` | online | 5.0h | 6/6 | 6 | 1/24 (0) | 0.042 | 7 | 6 |
| `online_30d` | online | 720.0h | 6/6 | 6 | 0/24 (0) | 0.000 | 7 | 6 |
