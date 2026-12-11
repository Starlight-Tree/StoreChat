# StoreChat

English | [日本語](README.ja.md)

A web app where store managers and head-office analysts ask questions about store sales, inventory, and customers in Japanese chat, and get answers with their basis as well as demand forecasts (Next.js, a Go REST API, PostgreSQL, and the Claude API). It is built with ADR-driven development and TDD.

Work in progress: you can sign in, ask a question, and get a reply with a chart, a table, and the basis of the numbers. It answers questions about sales, inventory, and customers, and gives demand forecasts up to 28 days ahead. The live demo does not have the forecasts and the newer queries yet (it answers monthly sales by store).

**[Live demo](https://storechat-web-6mle2qyxsa-an.a.run.app)** (the screen and the Go API run on Cloud Run, and the data is in AlloyDB Express on Google Cloud; the first request after a quiet period can take a few seconds). The demo account is shared, and it can ask 30 questions a day in total.

**Demo account** (email / password)

```text
demo@example.com
```

```text
StarlightDemo2026
```

## Quick start

Run this inside the dev container (`.devcontainer/`, "Reopen in Container" in VS Code).

```bash
scripts/dev.sh
```

Open <http://localhost:3700> and sign in with the email and password printed in the terminal. The first run generates synthetic data and loads it into the database, which takes a few minutes. Without the `ANTHROPIC_API_KEY` environment variable, a stand-in answers a few fixed questions instead of the AI.

## Tests

| Command | What it runs |
|---|---|
| `cd backend && go test ./...` | Unit tests |
| `cd forecaster && ~/venv-forecaster/bin/python -m pytest` | Unit tests of the forecaster (Python) |
| `scripts/e2e.sh` | End-to-end tests of the API (Hurl) and the screens (Playwright), without calling the AI |
| `scripts/evals.sh` | Scores how the real Claude API reads questions (costs money) |

## Architecture

The deployed setup (steps in [ops/README.md](ops/README.md), in Japanese).

```mermaid
flowchart LR
    B[Browser] --> F["Next.js<br/>web (Cloud Run)"]
    F -->|"calls from the server"| A["Go API<br/>(Cloud Run)"]
    A --> D[("PostgreSQL<br/>AlloyDB Express")]
    A -->|"interprets questions"| L["Claude API"]
```

The browser never calls the API directly; the Next.js server does. The Claude API only turns a question into a query or forecast call, and the API gets the numbers from the database. See [docs/design.md](docs/design.md) (in Japanese).

## Documentation

The documents are in Japanese.

| Document | Contents |
|---|---|
| [docs/roadmap.md](docs/roadmap.md) | Roadmap and steps |
| [docs/plan.md](docs/plan.md) | Project plan |
| [docs/hearing.md](docs/hearing.md) | Hearing record from public sources |
| [docs/persona.md](docs/persona.md) | Personas and user scenarios |
| [docs/flow.md](docs/flow.md) | Business flows |
| [docs/requirements.md](docs/requirements.md) | Requirements (features, non-functional requirements, acceptance conditions) |
| [docs/design.md](docs/design.md) | Design (screens, ER diagram, database schema, architecture) |
| [docs/mock/](docs/mock/) | Screen mockups |
| [docs/data-design.md](docs/data-design.md) | Data design |
| [docs/adr/](docs/adr/) | Architecture decision records |
| [docs/forecast-evaluation.md](docs/forecast-evaluation.md) | Forecast evaluation (comparison with the baseline) |
| [openapi.yaml](openapi.yaml) | API spec (OpenAPI) |
| [docs/test-list.md](docs/test-list.md) | Test list |
| [ops/README.md](ops/README.md) | Deployment steps |
| [AGENTS.md](AGENTS.md) | Rules for AI coding agents |

## About this repository

A personal project published as a portfolio. An AI coding agent writes the code and tests, and a human checks that the requirements, ADRs, and tests are correct ([ADR-0001](docs/adr/0001-development-approach.md)). It contains no secrets and no production credentials.

## License

[MIT](LICENSE)
