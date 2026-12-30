# CLAUDE.md

Rules for AI agents working on StoreChat (a store analytics chat app). Rationale: `docs/adr/0001-development-approach.md`.

## Read before implementing

- `docs/design-doc.md` (how it is built: failure behavior, error responses)
- The relevant ADRs, from the index `docs/adr/README.md`
- Acceptance criteria (受入条件) in `docs/requirements.md`
- `openapi.yaml` (API spec)
- `docs/test-list.md` (test list)

## TDD

- Work through the test list one item at a time: Red → Green → Refactor if needed. Do not write all the tests up front.
- Commit the test before the implementation, as a separate commit. Confirm Red, then implement.
- LLM answers are not covered by TDD; check them with evals.
- For changes to look or wording only (calculations, API, data, and AI instructions stay the same), still write the test first, but do not touch the ADR and the test list each time. Update both once, when the screen has settled. Until then, list the pending updates in your report.
- After changing the test list, run `python3 scripts/check-test-list.py` (every feature and question has a test; the MVP marks match the requirements). It also runs automatically before each commit.

## Running tests

Run inside the dev container.

| Command | What it does |
|---|---|
| `cd backend && ../scripts/with-test-services.sh go test ./...` | Unit tests. The wrapper starts a temporary PostgreSQL and Auth emulator, passes them to the command, and stops them when it ends (ADR-0085). Tests that use the DB fail without it |
| `cd forecaster && ~/venv-forecaster/bin/python -m pytest` | Unit tests for the forecaster (Python) |
| `scripts/e2e.sh` | E2E for the API (Hurl) and the UI (Playwright). Does not call the AI. Goes through the same wrapper by itself |
| `cd evals && ~/venv-mlflow/bin/python -m pytest` | Unit tests for the evals tooling (fake API and fake AI; never the real AI) |
| `cd evals && ~/venv-forecaster/bin/python -m pytest forecast/` | Unit tests for the forecast comparison and the reorder-point coverage check (they need LightGBM, which `venv-mlflow` lacks) |
| `scripts/evals.sh` | Scores how questions are interpreted, using the real Claude API (costs money). Results go to MLflow (ADR-0054) |
| `evals/conversations/run.sh` | An AI-played user talks to the app and an AI judge rates it (free Gemini key; not a pass/fail criterion; ADR-0039). Results go to MLflow |
| `scripts/mlflow.sh start` | Dev-only MLflow tracking server (UI: http://localhost:5100). The evals scripts start it themselves |

## Never

- Do not change a test to make it pass. If you think a test is wrong, leave it and ask a human.
- Do not edit `docs/eval-results.md` by hand. `evals/export.py` writes it from MLflow.
- Do not silently implement a decision that is not in an ADR. When there are alternatives, propose an ADR first.
- Do not build anything listed under 「やらないこと」 (out of scope) in `docs/prd.md`.
- Imports between features follow `docs/adr/0032-feature-modules.md`. `cd backend && go test ./internal/architecture` checks them.

## Languages

- Commits, issues, and PRs: English. Documents under `docs/`: Japanese.
- `CLAUDE.md` files: English, under 150 lines each.
- Reply to the user in Japanese.

## Quality gates

- After marking a step ☑, run `python3 scripts/check-quality-gate.py`. It also runs automatically before each commit (`.githooks/pre-commit`).
- If it fails, check the pass criteria on the matching quality gate (品質ゲート) row and report. If the criteria are not met, set the step back to ☐.
- A human decides the verdict (☐→☑). The AI never marks ☑ on its own.
- After a fresh clone, run `git config core.hooksPath .githooks` once.
