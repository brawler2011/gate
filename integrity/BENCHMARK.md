# Gate Integrity («Ban Machine») — Multilingual Benchmark & Evaluation Report

## 1. Datasets Used
- **Multilingual Public Human vs AI (`HanxiGuo/CodeMirage` — Python/C++/Java/Go/C#/Rust including Paraphrased AI, `open-r1/codeforces`, `basakdemirok/AIGCodeSet` IBM CodeNet) + Real ICPC NEF 2024–2025 (ITMO) & ICPC NA Rocky Mountain:** 1711 samples
- **NEERC 2018 Archive + Multi-Model AI (GPT Luna, Gemini Hydrogen, DeepSeek V4 Free):** 90 samples
- **Western IR-Plag Labeled Plagiarism Benchmark (`oscarkarnalim/sourcecodeplagiarismdataset`):** 7 Java cases, 210 graded obfuscation pairs
- **3 Full-Contest Simulations:** `onsite_5h` (5h onsite), `online_5h` (5h online), `online_30d` (30-day online with sessionized pace)

## 2. Multilingual 3-View ML AI-Code Classifier (5-fold GroupKFold by `problem_id`, zero leakage)
| Language | Samples (Human / AI) | ROC-AUC | Precision @0.78 | Recall @0.78 | F1 @0.78 | FPR on Human |
|---|---:|---:|---:|---:|---:|---:|
| **All Languages Combined** | 1761 (926 / 835) | **0.933** | **0.901** | 0.678 | 0.774 | **0.067** |
| `cpp` | 534 (316 / 218) | **0.960** | 0.911 | 0.798 | 0.851 | 0.054 |
| `csharp` | 158 (78 / 80) | **0.935** | 0.941 | 0.600 | 0.733 | 0.038 |
| `java` | 175 (95 / 80) | **0.969** | 0.969 | 0.787 | 0.869 | 0.021 |
| `python` | 814 (357 / 457) | **0.874** | 0.875 | 0.615 | 0.722 | 0.112 |

## 3. Western IR-Plag Plagiarism Benchmark (Java, AST Winnowing)
| Cases | Evaluated Pairs | Precision | Recall | F1 | FPR |
|---:|---:|---:|---:|---:|---:|
| 7 | 210 | **0.920** | **0.762** | **0.833** | **0.067** |

## 4. End-to-End 4-Engine Ban Machine on Contest Simulations
| Contest | Format | Duration | Cheaters Caught (TP) | HIGH | Honest FP | FPR | Recall | Clusters | Ref AI Matches |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|
| `onsite_5h` | onsite | 5.0h | 6/6 | 6 | 0 | 0.000 | 1.000 | 7 | 6 |
| `online_5h` | online | 5.0h | 6/6 | 6 | 2 | 0.083 | 1.000 | 8 | 6 |
| `online_30d` | online | 720.0h | 6/6 | 6 | 0 | 0.000 | 1.000 | 7 | 6 |
