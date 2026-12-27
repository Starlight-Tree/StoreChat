# forecast: forecasts

Returns prebuilt forecasts and their accuracy. Forecasts are built by `forecaster/` in this repo.

| Folder | Contents |
|---|---|
| Here (root) | Query and result types; the period over which accuracy is measured |
| `postgres/` | Reads forecasts |
| `http/` | Handler for `/forecasts` |

## Imports

- Of the other features, only the `access` root may be imported.
- The root does not import subfolders. Subfolders do not import each other.
- Only `http/` imports `http/api` and `httpkit`.
- Check: `cd backend && go test ./internal/architecture` (full rules: ADR-0032, ADR-0033)

## Rules

- The API never computes forecasts. It reads them from the DB.
- Enforce the store-manager limit (`access`).
- Handlers (`http/`) return the response types generated from `openapi.yaml`, and first get the request `context` with `httpkit.RequestContext`. Return unexpected failures as a plain `error` (it becomes a 500; the cause goes only to the log).

## Read before changing

- [ADR-0012](../../../docs/adr/0012-forecasting.md) Forecasts are built in bulk with LightGBM in Python; the API reads them from the DB and returns them
- [ADR-0014](../../../docs/adr/0014-roles.md) Store managers get aggregates for their assigned store only; the API applies the filter
