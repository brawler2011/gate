# Gate Integrity («Ban Machine») — Benchmark & Evaluation Report

## 1. Datasets Used
- **Public Western & International Human vs AI (`open-r1/codeforces`, `basakdemirok/AIGCodeSet` IBM CodeNet, `HanxiGuo/CodeMirage`) + Real ICPC NEF 2024–2025 (ITMO) & ICPC NA Rocky Mountain:** 951 samples
- **NEERC 2018 Archive + Multi-Model AI (GPT Luna, Gemini Hydrogen, DeepSeek V4 Free, MiMo V2 Free) + Phone-Retyping Perturbations:** 89 samples
- **Western IR-Plag Labeled Plagiarism Benchmark (`oscarkarnalim/sourcecodeplagiarismdataset`):** graded obfuscation levels
- **3 Full-Contest Simulations:** `onsite_5h` (5h onsite), `online_5h` (5h online), `online_30d` (30-day online with sessionized pace)

## 2. ML AI-Code Classifier (5-fold GroupKFold by `problem_id`, zero leakage)
| Dataset | ROC-AUC | Precision @0.72 | Recall @0.72 | F1 @0.72 | FPR on Human |
|---|---:|---:|---:|---:|---:|
| Combined (Codeforces + NEERC 2018) | **0.875** | 0.840 | 0.569 | 0.679 | 0.083 |
| NEERC 2018 Held-Out Problems | **0.856** | 0.952 | 0.556 | 0.702 | — |

## 3. Phone-Retyping Forensics Engine (NEERC Human vs Retyped AI)
| Precision | Recall | F1 | False Positive Rate (Human) |
|---:|---:|---:|---:|
| **1.000** | **0.771** | **0.871** | **0.000** |

## 4. Western IR-Plag Plagiarism Benchmark (AST Winnowing)
| Cases | Evaluated Pairs | Precision | Recall | F1 | FPR |
|---:|---:|---:|---:|---:|---:|
| 7 | 210 | **0.920** | **0.762** | **0.833** | **0.067** |

## 5. End-to-End 4-Engine Ban Machine on Realistic Contest Simulations
| Contest | Format | Duration | Cheaters Caught (TP) | HIGH | Honest FP | FPR | Recall | Clusters | Ref AI Matches |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|
| `onsite_5h` | onsite | 5.0h | 6/6 | 6 | 0 | 0.000 | 1.000 | 7 | 6 |
| `online_5h` | online | 5.0h | 6/6 | 6 | 2 | 0.083 | 1.000 | 8 | 6 |
| `online_30d` | online | 720.0h | 6/6 | 6 | 0 | 0.000 | 1.000 | 7 | 6 |
