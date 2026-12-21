# auth: login

Login verification and users.

| Folder | Contents |
|---|---|
| Here (root) | Login result types and errors; how attempts are counted |
| `identity/` | Verification with Identity Platform |
| `postgres/` | The users table |
| `http/` | Handler for `/login` |

## Imports

- Of the other features, only the `access` root may be imported.
- The root does not import subfolders. Subfolders do not import each other.
- Only `http/` imports `http/api` and `httpkit`.
- Check: `cd backend && go test ./internal/architecture` (full rules: ADR-0032, ADR-0033)

## Rules

- The app never stores passwords.
- Do not let the user tell why a login failed (return no distinguishable reason).
- Never log passwords or tokens.
- Handlers (`http/`) return the response types generated from `openapi.yaml`, and first get the request `context` with `httpkit.RequestContext`. Return unexpected failures as a plain `error` (it becomes a 500; the cause goes only to the log).

## Read before changing

- [ADR-0025](../../../docs/adr/0025-login-global-limit.md) Login is limited per email address and also to 60 per minute across the whole API
- [ADR-0029](../../../docs/adr/0029-identity-platform-login.md) Login uses Identity Platform (Google, plus email/password for the demo accounts); only the API verifies who the user is
- [ADR-0030](../../../docs/adr/0030-open-google-login.md) Anyone can log in with Google; the first login registers them as a head-office (本部) user
