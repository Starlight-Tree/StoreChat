# StoreChat

English | [日本語](README.ja.md)

A web app where store managers and head-office analysts ask questions about store sales, inventory, and customers in Japanese chat, and get answers with their basis as well as demand forecasts (Next.js, a Go REST API, PostgreSQL, and the Claude API). It is built with ADR-driven development and TDD. Work in progress: only the documents and the API spec exist so far.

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
| [docs/mock/](docs/mock/) | Screen mockups |
| [docs/data-design.md](docs/data-design.md) | Data design |
| [docs/adr/INDEX.md](docs/adr/INDEX.md) | Architecture decision records |
| [openapi.yaml](openapi.yaml) | API spec (OpenAPI) |
| [docs/test-list.md](docs/test-list.md) | Test list |
| [AGENTS.md](AGENTS.md) | Rules for AI coding agents |

## About this repository

A personal project published as a portfolio. An AI coding agent writes the code and tests, and a human checks that the requirements, ADRs, and tests are correct ([ADR-0001](docs/adr/0001-development-approach.md)). It contains no secrets and no production credentials.

## License

[MIT](LICENSE)
