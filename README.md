<div align="center">

<img src="frontend/app/icon.svg" width="80" height="80" alt="">

# StoreChat

[![CI](https://github.com/Starlight-Tree/StoreChat/actions/workflows/ci.yml/badge.svg)](https://github.com/Starlight-Tree/StoreChat/actions/workflows/ci.yml)

English | [日本語](README.ja.md)

</div>

A web app (UI in Japanese) where store managers and head-office analysts ask questions about store sales, inventory, and customers in chat, and get answers with their basis as well as demand forecasts (Next.js, a Go REST API, PostgreSQL, BigQuery, and the Claude API). It is built with ADR-driven development and TDD. All data is synthetic and fictional, except the daily temperatures, which are processed from Japan Meteorological Agency observations (source: JMA website, https://www.data.jma.go.jp/stats/etrn/index.php; [ADR-0062](docs/adr/0062-weather.md), in Japanese).

**[Live demo](https://storechat-web-s33nbbb4da-an.a.run.app)** (the first request after a quiet period can take a few seconds)

Log in with a demo account below, then type a question in Japanese (for example, 「直近 4 週の地域別の売上は？」, sales by region over the last four weeks).

- The accounts are shared, so other people can see the questions you type. Do not enter personal information.
- Typed questions and guide answers are each limited to 100 a day, counted across everyone.

**Demo accounts** (email / password)

Head office (sees every store)

```text
demo@example.com
```

```text
StarlightDemo2026
```

Store manager (sees the Shinjuku store only; same password)

```text
manager@example.com
```

| Sales chart | Demand forecast |
|---|---|
| <a href="docs/images/sales.png"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/sales-dark.png"><img alt="The chat screen: the question about sales by region over the last four weeks, answered with a reply, a bar chart by region, and the basis" src="docs/images/sales.png"></picture></a> | <a href="docs/images/forecast.png"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/forecast-dark.png"><img alt="A 28-day forecast of milk unit sales: a line chart of actuals and the forecast, with its accuracy" src="docs/images/forecast.png"></picture></a> |

| Report: sales | Report: ABC analysis of products |
|---|---|
| <a href="docs/images/report-sales.png"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/report-sales-dark.png"><img alt="The sales page of the monthly report: sales, customers and spend per customer with year-over-year change, a line chart of the last 12 months against the previous year, and a table by region" src="docs/images/report-sales.png"></picture></a> | <a href="docs/images/report-products-abc.png"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/report-products-abc-dark.png"><img alt="The products page of the monthly report: the number of products in ranks A, B and C, and the ABC analysis table sorted by sales" src="docs/images/report-products-abc.png"></picture></a> |

| Guide choices | Guide result and suggested next questions |
|---|---|
| <a href="docs/images/guide-choices.png"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/guide-choices-dark.png"><img alt="Partway through the guide: the conversation keeps the picks (sales, by store, no second breakdown), and a panel above the input asks for the period" src="docs/images/guide-choices.png"></picture></a> | <a href="docs/images/guide-result.png"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/guide-result-dark.png"><img alt="The guide's result: a bar chart of this month's sales by store compared with the previous month, its basis, and three suggested next questions below" src="docs/images/guide-result.png"></picture></a> |

| Switching to a table | How it was calculated |
|---|---|
| <a href="docs/images/table.png"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/table-dark.png"><img alt="Monthly sales by store, switched from the chart to a table" src="docs/images/table.png"></picture></a> | <a href="docs/images/calculation.png"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/calculation-dark.png"><img alt="The answer to the question about how the result was calculated: the metric, breakdown, period, the period the data covers, and when the data was updated" src="docs/images/calculation.png"></picture></a> |

## Features

- **Chat:** ask about sales, inventory, and customers in plain language and get a chart with its basis (period, metric, and breakdown). You can switch to a table, sort it, and save it as CSV.
- **Guide:** pick options one at a time to get the same result as the chat. The suggested next questions under each answer work the same way, and neither calls the AI.
- **Demand forecasts:** unit sales per product and store, up to 28 days ahead, with how accurate the forecast has been (LightGBM; [forecast evaluation](docs/nfr-measurement.md#予測の評価), in Japanese).
- **Reports page:** view sales, products, inventory, and member visits by month and store as tables and charts, and save them as Excel. A daily batch computes the numbers in BigQuery ([How it works](#how-it-works)).
- **What the AI does:** the AI only picks the query that fits the question; the API gets the numbers from the database ([How it works](#how-it-works)). Ask 「どう計算した？」 (how was this calculated?) to see the query conditions.
- **Roles:** a store manager gets the numbers for their own store only. Rephrasing a question does not reveal other stores.
- **Conversation history:** open a past conversation and keep asking from there.
- **Refusals and limits:** questions the data cannot answer (competitors, the weather, and so on) are declined with a reason. The number of questions and the AI cost have daily limits.

## Development approach

**AI-assisted, spec-driven development with TDD. I decided the concept, design, and specifications, and used an AI coding agent to generate the code.**

- **Planning and design decisions:** with the [roadmap](docs/roadmap.md) as the backbone, I decided everything from the concept and personas to the tech stack, tests, and deployment setup.
- **How I used AI:** research, drafts, generating tests and code, and reviews. All of the [review findings](https://github.com/Starlight-Tree/StoreChat/issues?q=is%3Aissue+is%3Aclosed+Review+in%3Atitle) were fixed.
- **Challenge and solution:** the AI sometimes got periods such as 「先月」 (last month) wrong, so Go code now works out the dates ([more examples](docs/walkthrough.md#ai-が間違えた所), in Japanese).

## Quick start

Docker is required. On a new machine, create `.env` and the database first:

```bash
scripts/init-env.sh
docker compose up -d db
docker compose run --rm --build migrate
docker compose run --rm --build seed
docker compose run --rm --build sources
docker compose run --rm --build aggregate
docker compose run --rm --build forecast
docker compose up -d --build
```

Open <http://localhost:3710> and sign in with `DEMO_EMAIL` and `DEMO_PASSWORD` from `.env` (API health: <http://localhost:8710/health>). `seed` loads the calendar. `sources` puts records into one schema per system, in place of the register, inventory, membership and weather systems (synthetic records, plus the JMA temperatures). `aggregate` copies them into the app tables and aggregates them there, without BigQuery (this takes a few minutes). After the first time, `docker compose up -d` is enough.

By default the AI is not called: a stand-in answers a few fixed questions ([backend/e2e/fakeai/main.go](backend/e2e/fakeai/main.go)). To use the real Claude API, set `ANTHROPIC_API_KEY` and `ANTHROPIC_BASE_URL` in `.env` ([.env.example](.env.example)).

Development happens in the dev container (`.devcontainer/`, "Reopen in Container" in VS Code). Inside it, `scripts/dev.sh` serves the same screens at <http://localhost:3700>.

## How it works

```mermaid
flowchart LR
    Q["Question<br/>(sales by store last month?)"] --> L["AI (Claude API)<br/>picks a query and its conditions"]
    L -->|"sales, by store, last month"| A{"Go API<br/>checks the conditions"}
    G["Guide<br/>(no AI call)"] -->|"picked conditions"| A
    A -->|"can be answered"| D[("PostgreSQL<br/>computes the numbers")]
    A -->|"cannot, or unclear"| N["Declines or asks back"]
    D --> R["Chart, table,<br/>reply, and basis"]
```

The AI only picks one of the prepared queries and its conditions. The API produces the numbers and the reply text, and also works out which month "last month" is. For details, see [the flow of one question](docs/walkthrough.md#質問-1-つの流れ) and the [code tour](https://starlight-tree.github.io/StoreChat/code-tour/) (both in Japanese).

The data in the app database is built by a separate daily flow.

```mermaid
flowchart LR
    S[("Source DB<br/>(register,<br/>inventory,<br/>membership,<br/>weather;<br/>a stand-in)")] -->|"① replicate changes<br/>(at night only)"| W[("BigQuery<br/>② aggregate with SQL")]
    W -->|"③ deliver"| T[("PostgreSQL<br/>app database")]
    T --> P["Reports page<br/>and chat"]
```

The register, inventory, membership, and weather data lives in a source database (a stand-in for those systems). A change data capture service (Datastream) replicates its changes into BigQuery (①), a zero-ETL style of ingestion with no extract-and-load code. Every day at 0:00 JST, a Go batch (a Cloud Run job) resumes the paused replication and pauses it again once BigQuery has caught up. It then aggregates the data with SQL in BigQuery (②) and delivers the results to the app database (③). Each hand-off is checked by row counts and totals, and the batch fails if anything differs ([ADR-0047](docs/adr/0047-source-databases-cdc.md), in Japanese).

Demand forecasts come from a separate Python program ([ADR-0012](docs/adr/0012-forecasting.md), in Japanese).

```mermaid
flowchart LR
    H[("App database<br/>daily unit sales<br/>per product × store")] --> X["Inputs for each day<br/>same weekday 4–7 weeks before,<br/>7- and 28-day averages,<br/>calendar and holidays"]
    X --> M["One LightGBM model<br/>for every product × store<br/>(last two years)"]
    M -->|"next 28 days"| H
```

One model learns from all product × store series together. It uses only sales from 28 or more days before the day it predicts, so the same inputs are known for every day of the 28-day forecast. Against a simple baseline (the value from 7 days earlier), its error (RMSSE) is about 26% lower, and it wins at all 6 forecast start dates. Other methods are compared on GitHub Actions: statistical models, time series foundation models (TimesFM and Chronos-2), and adding temperature. Temperature barely changed the error, so the forecast does not use it ([evaluation results](docs/eval-results.md), [ADR-0057](docs/adr/0057-weather.md), [ADR-0060](docs/adr/0060-forecast-eval-on-actions.md), in Japanese). The data is synthetic, so these numbers compare methods; they do not show how accurate the forecast would be for real stores.

## Architecture

### Local

```mermaid
flowchart LR
    B[Browser] --> F["Next.js<br/>web<br/>:3710"]
    B -.->|"sign-in"| I["Auth emulator<br/>(stand-in for sign-in)<br/>:9710"]
    F -->|"calls from the server"| A["Go API<br/>:8710"]
    A -.->|"verifies sign-in"| I
    A --> D[("PostgreSQL 18<br/>no published port")]
    A -->|"interprets questions"| L["Stand-in AI<br/>(or the Claude API)"]
    M["migrate / seed / sources / aggregate / forecast<br/>(one-off containers)"] -->|"tables, synthetic data,<br/>aggregates, forecasts"| D
```

Docker Compose runs the database, a stand-in for sign-in, the API, and the web app (steps in "Quick start"). The API and the web app are built from the same Dockerfiles as production.

### Production (Google Cloud: Cloud Run and AlloyDB Express)

```mermaid
flowchart LR
    B[Browser] --> F["Next.js<br/>web (Cloud Run)"]
    B -.->|"sign-in"| I["Identity Platform<br/>(Google, email and password)"]
    F -->|"calls from the server"| A["Go API<br/>(Cloud Run)"]
    A -.->|"verifies sign-in"| I
    A --> D[("PostgreSQL<br/>AlloyDB Express")]
    A -->|"interprets questions"| L["Claude API"]
    X[("Source DB<br/>(register,<br/>inventory,<br/>membership,<br/>weather)")] -->|"① replicate changes<br/>(Datastream)"| Q[("BigQuery<br/>② aggregate")]
    Q -->|"③ deliver"| D
    S["Cloud Scheduler<br/>(daily at 0:00 JST)"] --> J["Go batch<br/>(Cloud Run job)"]
    J -.->|"drives ① to ③"| Q
    R["Forecaster<br/>(Python, LightGBM;<br/>run by hand)"] -->|"28-day forecasts"| D
```

The deployed setup (steps in [ops/README.md](ops/README.md), in Japanese). The browser never calls the API directly; the Next.js server does. Sign-in goes through Google's Identity Platform. The numbers on the reports page are built by the batch every day at 0:00 JST ([How it works](#how-it-works)). The source database stands in for the register, inventory, membership, and weather systems, in the same AlloyDB cluster as the app database. The forecaster runs in a local Docker container with `ops/forecast.sh` and writes to the app database. GitHub Actions runs CI on each push to `main`, builds the images at the same time, and deploys after a manual approval ([ADR-0023](docs/adr/0023-build-images-before-approval.md), in Japanese). It also runs the forecast comparison and the question evaluations ([ADR-0060](docs/adr/0060-forecast-eval-on-actions.md), [ADR-0061](docs/adr/0061-question-evals-on-actions.md), in Japanese). Cloud Monitoring checks the screen and the API every five minutes and sends an email when failures last ten minutes ([ADR-0011](docs/adr/0011-monitoring.md), in Japanese). See [docs/design-doc.md](docs/design-doc.md) (in Japanese).

## Documentation

The documents are in Japanese and collected on the **[documentation site](https://starlight-tree.github.io/StoreChat/)**. Its first page shows what was built and the overall architecture.

### Start here

| Document | Contents |
|---|---|
| [docs/roadmap.md](docs/roadmap.md) | Roadmap (the development steps from planning to verification, and the pass criteria for each stage) |
| [Code tour](https://starlight-tree.github.io/StoreChat/code-tour/) | How a chat question and a forecast become answers, read next to the actual code |
| [API reference](https://starlight-tree.github.io/StoreChat/api/) | Every API endpoint. "Try it" calls the live API from your browser |

### Planning and requirements

| Document | Contents |
|---|---|
| [docs/plan.md](docs/plan.md) | Project plan |
| [docs/users.md](docs/users.md) | Users and their work (hearing record, personas, business flows) |
| [docs/prd.md](docs/prd.md) | PRD (what to build, why, and how far) |
| [docs/requirements.md](docs/requirements.md) | Requirements (features, non-functional requirements, acceptance conditions) |

### Design

| Document | Contents |
|---|---|
| [docs/design-doc.md](docs/design-doc.md) | Design doc (how it is built: architecture, the flow of one question, options chosen and rejected) |
| [docs/design.md](docs/design.md) | Design (folder layout, screens, ER diagram, database schema) |
| [docs/data-design.md](docs/data-design.md) | Data design |
| [docs/mock/](docs/mock/) | Screen mockups |
| [openapi.yaml](openapi.yaml) | API spec (OpenAPI) |
| [docs/adr/](docs/adr/) | Architecture decision records |
| [ops/README.md](ops/README.md) | Deployment steps |
| [AGENTS.md](AGENTS.md) | Rules for AI coding agents |

### Verification and records

| Document | Contents |
|---|---|
| [docs/nfr-measurement.md](docs/nfr-measurement.md) | Measurements and evaluation (non-functional requirements, forecast accuracy) |
| [docs/test-list.md](docs/test-list.md) | Test list |
| [docs/design-qa.md](docs/design-qa.md) | Design QA record (screen inspection, findings, and checks after the fixes) |

## About this repository

A personal project published as a portfolio. It contains no secrets such as API keys.

## License

[MIT](LICENSE). The guide icon is from [Solar Icons](https://www.figma.com/community/file/1166831539721848736) by 480 Design ([CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)).
