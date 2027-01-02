# Gate Integrity («Ban Machine») — Multilingual Benchmark & Evaluation Report

## 1. Datasets Used
- **Multilingual Public Human vs AI (`HanxiGuo/CodeMirage` — Python/C++/Java/Go/C#/Rust including Paraphrased AI, `open-r1/codeforces`, `basakdemirok/AIGCodeSet` IBM CodeNet) + Real ICPC NEF 2024–2025 (ITMO) & ICPC NA Rocky Mountain:** 1471 samples
- **NEERC 2018 Archive + Multi-Model AI (GPT Luna, Gemini Hydrogen, DeepSeek V4 Free):** 90 samples
- **Western IR-Plag Labeled Plagiarism Benchmark (`oscarkarnalim/sourcecodeplagiarismdataset`):** 7 Java cases, 210 graded obfuscation pairs
- **3 Full-Contest Simulations:** `onsite_5h` (5h onsite), `online_5h` (5h online), `online_30d` (30-day online with sessionized pace)

## 2. Multilingual 3-View ML AI-Code Classifier (5-fold GroupKFold by `problem_id`, zero leakage)
| Language | Samples (Human / AI) | ROC-AUC | Precision @0.78 | Recall @0.78 | F1 @0.78 | FPR on Human |
|---|---:|---:|---:|---:|---:|---:|
| **All Languages Combined** | 1522 (847 / 675) | **0.934** | **0.894** | 0.664 | 0.762 | **0.063** |
| `cpp` | 534 (316 / 218) | **0.958** | 0.920 | 0.734 | 0.816 | 0.044 |
| `java` | 175 (95 / 80) | **0.971** | 0.957 | 0.562 | 0.709 | 0.021 |
| `python` | 655 (278 / 377) | **0.848** | 0.868 | 0.645 | 0.740 | 0.133 |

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
