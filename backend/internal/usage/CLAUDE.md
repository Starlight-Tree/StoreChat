# usage: usage limits and logs

Daily limits on request count and cost; logs of questions and conversations.

| Folder | Contents |
|---|---|
| Here (root) | Rules for the limits and the AI cost; conversation history types |
| `postgres/` | Logging and limit checks; adopted SQL (`adoption.go`) |
| `http/` | Entrance for the usage totals (`GET /usage/daily`, head office only) |

## Imports

- Imports no other feature.
- The root does not import subfolders. Subfolders do not import each other.
- Check: `cd backend && go test ./internal/architecture` (full rules: ADR-0032, ADR-0033)

## Rules

- A day is counted in Japan time (JST).
- Over the limit, refuse without calling the AI or running an aggregate. Concurrent requests must not exceed the limit either.
- Question logs are deleted after 90 days. When a user deletes a conversation, delete its questions and answers immediately, and its timestamp-and-cost rows after 30 days.

## Read before changing

- [ADR-0009](../../../docs/adr/0009-usage-limits.md) Usage limits are counted per day in Japan time; over the limit, refuse without calling the AI
- [ADR-0015](../../../docs/adr/0015-conversation-history.md) Returned answers are stored in the DB; past conversations are shown as stored
- [ADR-0026](../../../docs/adr/0026-question-log-retention.md) Question logs are deleted after 90 days
- [ADR-0028](../../../docs/adr/0028-guide-daily-limit.md) Guide answers are limited to 200 per user per day; over the limit, refuse without logging
- [ADR-0030](../../../docs/adr/0030-open-google-login.md) Anyone can log in with Google; the first login registers them as a head-office (本部) user
- [ADR-0048](../../../docs/adr/0048-delete-conversation.md) Deleting a conversation removes it from the UI immediately and from the DB completely within 30 days
- [ADR-0075](../../../docs/adr/0075-adopted-queries.md) Adopted questions are copied to `adopted_queries`, so they outlive the question logs; at most 50
- [ADR-0051](../../../docs/adr/0051-role-pages.md) Usage totals show everyone's sum only (no per-user values, emails or question text); only the head office (`hq`) may call them
