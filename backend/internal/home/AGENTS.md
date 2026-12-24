# home: the first screen's briefing

The metrics each user tracks on the first screen (the briefing).

| Folder | Contents |
|---|---|
| Here (root) | Metric names, the default four, and the rules for a valid list |
| `postgres/` | The `home_metrics` table (one row per user) |
| `http/` | Handlers for `GET /me/home-metrics` and `PUT /me/home-metrics` |

## Imports

- Imports no other feature.
- The root does not import subfolders. Subfolders do not import each other.
- Only `http/` imports `http/api` and `httpkit`.
- Check: `cd backend && go test ./internal/architecture` (full rules: ADR-0032, ADR-0033)

## Rules

- A user without a row tracks the default four: sales, customers, spend, risk.
- A list is valid only with 1 to 4 known names and no duplicates; otherwise the API returns 400.
- Users change only their own list. The briefing text is built by the frontend from fixed templates; no AI.

## Read before changing

- [ADR-0068](../../../docs/adr/0068-home-briefing.md) The first screen becomes a briefing of the user's tracked metrics
