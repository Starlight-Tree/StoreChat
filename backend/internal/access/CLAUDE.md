# access: visible stores and reviewers

Carries the stores the logged-in user may see, and whether they may adopt explored SQL, via `context`.

| Folder | Contents |
|---|---|
| Here (root) | The assigned-store type, plus `Limit`, `Limited`, `StoreID`; `Reviewers`, `AllowReview`, `CanReview`. No subfolders |

## Imports

- Imports no other feature. Other features may import this root (`usage` does not).
- Check: `cd backend && go test ./internal/architecture` (full rules: ADR-0032, ADR-0033)

## Rules

- Every data-reading path must check this limit before running SQL.
- Rebuilding the request `context` drops the limit. Never swap in `context.Background()`.

## Read before changing

- [ADR-0014](../../../docs/adr/0014-roles.md) Store managers get aggregates for their assigned store only; the API applies the filter
- [ADR-0075](../../../docs/adr/0075-adopted-queries.md) Reviewers are listed by email in `EXPLORATION_REVIEWERS`, not by role: anyone can become a head-office user with Google
