# Problem Authoring Guide

Content and quality rules for authoring Gate problems, shared across the CLI (`gfmt`) and MCP workshop workflows.

## Statement Sections

Gate renders problem metadata and samples automatically:
- **Header:** problem title, time limit (`limits.time_ms`), memory limit (`limits.memory_mb`), and I/O streams (`input_file`/`output_file`, or standard input/output).
- **Samples:** tests with `sample: true` (using `statement_input`/`statement_output` overrides when set), placed automatically right before `notes`.

Section order in a statement: `legend`, `input`, `output`, `interaction`, `scoring`, samples, `notes`. `tutorial` is stored separately and excluded from the statement booklet.

- **`legend`** — Problem statement. Keep it concise and free of filler; do not leak the algorithm or solution in the title.
- **`input`** — Input format and **all constraints** (variable bounds, sum limits across test cases, and structural guarantees).
- **`output`** — Output format, precision/tolerance, ordering, and tie-breaking rules.
- **`interaction`** — Protocol for `interactive` and `communication` problems (who acts first, query/response format, flushing, termination).
- **`scoring`** — Subtask/group descriptions and their constraints for `points` problems.
- **`notes`** — Sample explanations and clarifications of non-obvious cases. Do **not** repeat time/memory limits, I/O filenames, or sample inputs/outputs here.
- **`tutorial`** — Editorial, key observations, proof sketch, and complexity analysis.

## LaTeX Formatting (Not Markdown)

Statement sections are LaTeX, compiled to PDF via `olymp.sty` and to HTML via `pandoc` + KaTeX:
- Do **not** write Markdown lists (`1. ...`, `- ...`), headings, or backticks — Markdown lists collapse into a single paragraph.
- Use `\begin{itemize}` / `\begin{enumerate}` with `\item` (or `shortitems` / `shortnums`).
- Use `$...$` / `$$...$$` for math, `\texttt{...}` or `\t{...}` for inline code/tokens, and `\includegraphics{...}` for uploaded statement assets.
- Do **not** use `\input{...}` or macros from external contest templates — HTML rendering fails on skipped/unsupported commands and missing images.

## Metadata

- **`tags`** — Include essential approaches and valid alternatives using canonical algorithm IDs; omit incidental operations.
- **`difficulty`** — Estimate from `100` to `3500` in steps of `100`; leave unset when unknown.
- **`origin`** — Preserve known origin fields (`name`, optional `id` and `url`); leave unset when unknown.

## Programs, Tests, and Solutions

- **Checker:** Prefer standard checkers (`wcmp` for tokens, `ncmp` for integers, `fcmp`, `rcmp4`, `yesno`, etc.) when sufficient. For custom C++ jury code, include `"testlib.h"`.
- **Validators:** Validate exact input format, whitespace/EOF, and every constraint stated in `input` (and subtask constraints for scoped validators). Add `valid`/`invalid` validator tests for tricky cases.
- **Generators and tests:** Seed `testlib.h` generators with `registerGen(argc, argv, 1)` and distinct arguments. Cover manual samples, minimum/maximum boundaries, degenerate cases, and large/stress cases targeting plausible wrong approaches.
- **Solutions:** Provide a `main` accepted solution (supplies generated answers), independent accepted solution(s), and plausible `WA` / `TLE` (and partial, for `points`) solutions to verify test strength.

## Build Verification vs. Authoring Rules

| Area | Enforced by build | Authoring rule (not enforced by build) |
| --- | --- | --- |
| **Programs** | Every checker, interactor, validator, generator, and solution compiles (unless expecting `CE`). Checker/validator unit tests match expected verdicts. | Including a validator at all; aligning validator checks with every constraint in `input`. |
| **Tests** | All tests generate/materialize cleanly, pass every applicable validator, and produce answers via `answer_solution` / `main_solution`. | Coverage of edge cases, min/max boundaries, and anti-heuristic stress tests; distinct generator seeds. |
| **Solutions** | `OK` passes every test; non-`OK` (e.g. `WA`, `TLE`) fails at least one test and only with expected verdicts; `points` match; `time_rule` margins hold (fixed limits without `time_rule` warn when an `OK` solution exceeds the 2x margin). | Having independent `OK` solutions and plausible `WA` / `TLE` solutions (a package with only `main` still builds). |
| **Statements** | HTML (`pandoc`) and PDF (`olymp.sty`) typeset cleanly; no `\input`, unsupported macros, or missing asset images. | Concise prose, non-spoiler title, constraints in `input`, not duplicating limits in `notes`, and using LaTeX lists rather than Markdown. |
