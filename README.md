# StoreChat

[![CI](https://github.com/Starlight-Tree/StoreChat/actions/workflows/ci.yml/badge.svg)](https://github.com/Starlight-Tree/StoreChat/actions/workflows/ci.yml)

English | [日本語](README.ja.md)

A web app (UI in Japanese) where store managers and head-office analysts ask questions about store sales, inventory, and customers in chat, and get answers with their basis as well as demand forecasts (Next.js, a Go REST API, PostgreSQL, and the Claude API). It is built with ADR-driven development and TDD. All data is synthetic and fictional.

**[Live demo](https://storechat-web-6mle2qyxsa-an.a.run.app)** (the screen and the Go API run on Cloud Run, and the data is in AlloyDB Express on Google Cloud; the first request after a quiet period can take a few seconds).

Log in with a demo account below, then type a question in Japanese (for example, 「直近 4 週の地域別の売上は？」, sales by region over the last four weeks), click an example question, or click 「ガイドモード」 (guide mode) and pick options step by step.

The demo accounts are shared, so other people can see the questions you type; do not enter personal information.

Each account can ask 100 typed questions and get 100 guide answers (including suggested next questions) a day, each counted across everyone who uses it.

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
| <a href="docs/images/sales.png"><img alt="The chat screen: the question about sales by region over the last four weeks, answered with a reply, a bar chart by region, and the basis" src="docs/images/sales.png"></a> | <a href="docs/images/forecast.png"><img alt="A 28-day forecast of milk unit sales: a line chart of actuals and the forecast, with its accuracy and basis" src="docs/images/forecast.png"></a> |

| Switching to a table | How it was calculated |
|---|---|
| <a href="docs/images/table.png"><img alt="Monthly sales by store, switched from the chart to a table" src="docs/images/table.png"></a> | <a href="docs/images/calculation.png"><img alt="The answer to the question about how the result was calculated: the metric, breakdown, period, the period the data covers, and when the data was updated" src="docs/images/calculation.png"></a> |

| Guide choices | Guide result and suggested next questions |
|---|---|
| <a href="docs/images/guide-choices.png"><img alt="Partway through the guide: the conversation keeps the picks (sales, by store, no second breakdown), and a panel above the input asks for the period" src="docs/images/guide-choices.png"></a> | <a href="docs/images/guide-result.png"><img alt="The guide's result: a bar chart of this month's sales by store compared with the previous month, its basis, and three suggested next questions below" src="docs/images/guide-result.png"></a> |

## Features

- **Chat:** ask about sales, inventory, and customers in plain language and get a reply with a chart. The chart can be switched to a table, which can be sorted and saved as CSV, and every answer shows its basis (period, metric, and breakdown).
- **Guide:** if you are not sure what to ask, click 「ガイドモード」 and pick what you want to know, a breakdown, a period, and so on, one at a time, to get the same result as the chat (chart, table, and basis). The AI is not called.
- **Suggested next questions:** under each answer, up to three follow-ups (compare with the previous month, see the best and worst sellers, and so on). Clicking one answers it like the guide, without calling the AI.
- **Demand forecasts:** unit sales per product and store, up to 28 days ahead (LightGBM in Python). Each forecast shows how accurate it has been compared with simply reusing the value from seven days earlier ([forecast evaluation](docs/nfr-measurement.md#予測の評価), in Japanese).
- **What the AI does:** the AI (Claude API) only turns a question into a query or forecast call; the API (Go) gets every number from the database. Ask 「どう計算した？」 (how was this calculated?) to see the query conditions, the period the data covers, and when it was updated.
- **Roles:** a store manager gets the numbers for their own store only. The API applies the filter, so rephrasing a question does not reveal other stores.
- **Conversation history:** past conversations stay in the left column. Opening one shows the answers exactly as they were given, and you can keep asking from there.
- **Refusals and limits:** questions the data cannot answer (competitors, the weather, and so on) are declined with a reason. The number of typed questions, the number of guide answers, and the AI cost have daily limits.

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
    B -.->|"sign-in"| I["Identity Platform<br/>(Google, email and password)"]
    F -->|"calls from the server"| A["Go API<br/>(Cloud Run)"]
    A -.->|"verifies sign-in"| I
    A --> D[("PostgreSQL<br/>AlloyDB Express")]
    A -->|"interprets questions"| L["Claude API"]
```

The deployed setup (steps in [ops/README.md](ops/README.md), in Japanese). The browser never calls the API directly; the Next.js server does. Sign-in goes through Google's Identity Platform. Cloud Monitoring checks the screen and the API every five minutes and sends an email when failures last ten minutes ([ADR-0011](docs/adr/0011-monitoring.md), in Japanese). See [docs/design-doc.md](docs/design-doc.md) (in Japanese).

## Documentation

The documents are in Japanese. You can also read them on the [documentation site](https://starlight-tree.github.io/StoreChat/) ([API reference](https://starlight-tree.github.io/StoreChat/api/)). You can try the API from your browser at [`/docs`](https://storechat-api-6mle2qyxsa-an.a.run.app/docs) on the live API.

### Start here

| Document | Contents |
|---|---|
| [docs/walkthrough.md](docs/walkthrough.md) | Walkthrough (what was built, how it works, and how it was checked, on one page) |
| [Code tour](https://starlight-tree.github.io/StoreChat/code-tour/) | How a chat question and a forecast become answers, read next to the actual code |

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
| [docs/roadmap.md](docs/roadmap.md) | Roadmap and steps |

## About this repository

A personal project published as a portfolio. It contains no secrets and no production credentials.

### Working with AI

**I planned the app and decided its design and specifications, and had an AI coding agent implement them.** The backbone is the [roadmap](docs/roadmap.md), where I set the development approach (spec-driven, with ADRs and TDD), the tech stack, the stages, the completion conditions for each step, and the quality gates. I also track progress and decide when each step is done.

**What I decided**

I had the AI do research and propose options, then decided the following. I reviewed the documents and mockups one by one, had them revised, and finalized them before moving on to implementation.

| Stage | What I decided | Documents |
|---|---|---|
| Planning | What kind of app it is, and whose problems it solves | [Project plan](docs/plan.md), [personas](docs/users.md) |
| Requirements | Which features to build, and what not to build | [PRD](docs/prd.md), [feature list](docs/requirements.md) |
| Screens | Screen design and interactions | [Mockups](docs/mock/) |
| Design | Overall architecture, data, API, and the sign-in method (Identity Platform, so the app holds no signing keys or passwords) | [Design](docs/design.md), [ADRs](docs/adr/) |
| Tests | What counts as correct | [Test list](docs/test-list.md) |
| Release | The Cloud Run and AlloyDB setup, deployment only after approval, and monitoring | [Deployment steps](ops/README.md) |

**What I left to the AI**

- **Sounding board:** research, options, and drafts, from planning through the deployment setup.
- **Implementation:** writing tests and code that follow the agreed specifications (rules in [AGENTS.md](AGENTS.md)).
- **Review:** inspecting the code and screens and reporting findings. Findings become [issues](https://github.com/Starlight-Tree/StoreChat/issues), and I decide which ones to fix.

**Problems and how they were solved**

- **How accurately the AI read questions:** it read 85% of the test questions correctly, short of the 90% target. I stopped having the AI turn phrases such as 「先月」 (last month) into dates, and made it always give every query condition. It now gets all 39 questions right.
- **How numbers were shown:** a year with only one month of data looked like a full year of sales. A test was added first, and the period is now cut to the days that have data ([#40](https://github.com/Starlight-Tree/StoreChat/issues/40)).

## License

[MIT](LICENSE)

The guide icon is "owl-linear" from [Solar Icons](https://www.figma.com/community/file/1166831539721848736) by 480 Design, used under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/).
