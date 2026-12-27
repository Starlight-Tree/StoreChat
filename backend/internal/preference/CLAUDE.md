# preference: remembered settings

What each user has answered to clarifying questions, and the default comparison they picked.

| Folder | Contents |
|---|---|
| Here (root) | Kinds and values of a setting; the fixed texts shown in answers and on the page |
| `postgres/` | The `user_preferences` table (one row per user, kind and word) |
| `http/` | Handlers for `/me/preferences`, `/me/preferences/{preference_id}` and `/me/preferences/compare` |

## Imports

- Of the other features, only the root of `analytics` may be imported.
- The root does not import subfolders. Subfolders do not import each other.
- Only `http/` imports `http/api` and `httpkit`.
- Check: `cd backend && go test ./internal/architecture` (full rules: ADR-0032, ADR-0033)

## Rules

- `chat` decides when to remember and when to use a setting (`chat/remember.go`). Settings are never sent to the AI.
- Users read and delete only their own settings. Another user's number is a 404.
- Dates are never stored, only relative periods such as "this month".
- At most 50 answers per user; the oldest are dropped. The default comparison is not counted and survives "delete all".
- `seed -users-only` deletes the settings of the public test accounts.

## Read before changing

- [ADR-0077](../../../docs/adr/0077-remembered-answers.md) Answers to clarifying questions are remembered per user and used instead of asking again
