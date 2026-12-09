# StoreChat

English | [日本語](README.ja.md)

A web app where store managers and head-office analysts ask questions about store sales in Japanese chat and get answers (Next.js, a Go REST API, PostgreSQL, and the Claude API). It is built with ADR-driven development and TDD. Work in progress: only the documents exist so far.

## Architecture

The planned design (not implemented yet).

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
| [docs/data-design.md](docs/data-design.md) | Data design |
| [docs/adr/INDEX.md](docs/adr/INDEX.md) | Architecture decision records |
| [AGENTS.md](AGENTS.md) | Rules for AI coding agents |

## About this repository

A personal project published as a portfolio, built to practice ADR-driven development and TDD with an AI coding agent. It contains no secrets and no production credentials.

## License

[MIT](LICENSE)
