# StoreChat

[![CI](https://github.com/Starlight-Tree/StoreChat/actions/workflows/ci.yml/badge.svg)](https://github.com/Starlight-Tree/StoreChat/actions/workflows/ci.yml)

English | [日本語](README.ja.md)

A web app (UI in Japanese) where store managers and head-office analysts ask questions about store sales, inventory, and customers in chat, and get answers with their basis as well as demand forecasts (Next.js, a Go REST API, PostgreSQL, and the Claude API). It is built with ADR-driven development and TDD. All data is synthetic and fictional.

Work in progress: the live demo does not have the forecasts and the newer queries yet (it answers monthly sales by store).

**[Live demo](https://storechat-web-6mle2qyxsa-an.a.run.app)** (the screen and the Go API run on Cloud Run, and the data is in AlloyDB Express on Google Cloud; the first request after a quiet period can take a few seconds). The demo account is shared, and it can ask 30 questions a day in total.

**Demo account** (email / password)

```text
demo@example.com
```

```text
StarlightDemo2026
```

| Sales chart | Demand forecast |
|---|---|
| <a href="docs/images/sales.png"><img alt="The chat screen: the question about sales by region over the last four weeks, answered with a reply, a bar chart by region, and the basis" src="docs/images/sales.png"></a> | <a href="docs/images/forecast.png"><img alt="A 28-day forecast of milk unit sales: a line chart of actuals and the forecast, with its accuracy and basis" src="docs/images/forecast.png"></a> |

| Switching to a table | How it was calculated |
|---|---|
| <a href="docs/images/table.png"><img alt="Monthly sales by store, switched from the chart to a table" src="docs/images/table.png"></a> | <a href="docs/images/calculation.png"><img alt="The answer to the question about how the result was calculated: the metric, breakdown, period, the period the data covers, and when the data was updated" src="docs/images/calculation.png"></a> |

## Features

- **Chat:** ask about sales, inventory, and customers in plain language and get a reply with a chart. The chart can be switched to a table, and every answer shows its basis (period, metric, and breakdown).
- **Demand forecasts:** unit sales per product and store, up to 28 days ahead (LightGBM in Python). Each forecast shows how accurate it has been compared with simply reusing the value from seven days earlier ([forecast evaluation](docs/forecast-evaluation.md), in Japanese).
- **What the AI does:** the AI (Claude API) only turns a question into a query or forecast call; the API (Go) gets every number from the database. Ask how a result was calculated to see the query conditions, the period the data covers, and when it was updated.
- **Refusals and limits:** questions the data cannot answer (competitors, the weather, and so on) are declined with a reason. The number of questions and the AI cost have daily limits.

## Quick start

Docker is required. On a new machine, create `.env` and the database first:

```bash
scripts/init-env.sh
docker compose up -d db
docker compose run --rm --build migrate
docker compose run --rm --build seed
docker compose run --rm --build forecast
docker compose up -d --build
```

Open <http://localhost:3710> and sign in with `DEMO_EMAIL` and `DEMO_PASSWORD` from `.env` (API health: <http://localhost:8710/health>). `seed` generates synthetic data and loads it, which takes a few minutes. After the first time, `docker compose up -d` is enough.

By default the AI is not called: a stand-in answers a few fixed questions ([backend/e2e/fakeai/main.go](backend/e2e/fakeai/main.go)). To use the real Claude API, set `ANTHROPIC_API_KEY` and `ANTHROPIC_BASE_URL` in `.env` ([.env.example](.env.example)).

Development happens in the dev container (`.devcontainer/`, "Reopen in Container" in VS Code). Inside it, `scripts/dev.sh` serves the same screens at <http://localhost:3700>.

## Tests

Run these inside the dev container.

| Command | What it runs |
|---|---|
| `cd backend && go test ./...` | Unit tests |
| `cd forecaster && ~/venv-forecaster/bin/python -m pytest` | Unit tests of the forecaster (Python) |
| `scripts/e2e.sh` | End-to-end tests of the API (Hurl) and the screens (Playwright), without calling the AI |
| `scripts/evals.sh` | Scores how the real Claude API reads questions (costs money) |

## Architecture

### Local

```mermaid
flowchart LR
    B[Browser] --> F["Next.js<br/>web<br/>:3710"]
    F -->|"calls from the server"| A["Go API<br/>:8710"]
    A --> D[("PostgreSQL 18<br/>no published port")]
    A -->|"interprets questions"| L["Stand-in AI<br/>(or the Claude API)"]
    M["migrate / seed / forecast<br/>(one-off containers)"] -->|"tables, synthetic data, forecasts"| D
```

Docker Compose runs the database, the API, and the web app (steps in "Quick start"). The API and the web app are built from the same Dockerfiles as production.

### Production (Google Cloud: Cloud Run and AlloyDB Express)

```mermaid
flowchart LR
    B[Browser] --> F["Next.js<br/>web (Cloud Run)"]
    F -->|"calls from the server"| A["Go API<br/>(Cloud Run)"]
    A --> D[("PostgreSQL<br/>AlloyDB Express")]
    A -->|"interprets questions"| L["Claude API"]
```

The deployed setup (steps in [ops/README.md](ops/README.md), in Japanese). The browser never calls the API directly; the Next.js server does. The Claude API only turns a question into a query or forecast call, and the API gets the numbers from the database. See [docs/design.md](docs/design.md) (in Japanese).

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
