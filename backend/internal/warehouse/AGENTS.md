# warehouse: daily aggregation

Collects the detail rows of the POS, inventory, and membership systems into BigQuery, aggregates them there, and distributes the results to the app DB. Each handoff is verified by row counts and totals. Entry point: `cmd/batch`.

There are two ways to collect the detail rows, selected by the `SOURCE_STREAM` environment variable. Aggregating, distributing, and verifying are the same for both.

| Mode | Condition | How the detail rows are collected |
|---|---|---|
| Replicate source DB changes (production; ADR-0047) | `SOURCE_STREAM` is set | Resume the stream, and pause it once counts and totals match the source DB (`sync`) |
| Receive files (ADR-0046) | `SOURCE_STREAM` is not set | Receive files from the POS API into Cloud Storage (`receive`), then load the Cloud Storage files (`load-all`) |

| Folder | Contents |
|---|---|
| Here (root) | Month and task types; how tasks are built; the receive, load, aggregate, distribute, verify, and reconcile flows (run concurrently); file names and manifests in the landing area; the interfaces the subfolders implement |
| `files/` | Reads the landing area in a local folder (locally it is also the source for distribution) |
| `gcs/` | Reads and writes the landing area in Cloud Storage |
| `datastream/` | Resumes and pauses the stream that replicates source DB changes |
| `posapi/` | Calls the POS API (requesting and receiving CSVs; retries and the wait limit) |
| `postgres/` | Replaces the distributed tables month by month (master tables are overwritten by ID); replaces one month of an aggregate table; returns counts and totals; aggregates directly in the DB; reconciles |
| `bigquery/` | Loads landing-area files with load jobs; runs the aggregate SQL; reads the detail and aggregate tables (replicated detail rows are read by query); verifies counts and totals |

## Imports

- Imports no other feature.
- The root imports neither subfolders nor external technology (pgx, the BigQuery client). Subfolders do not import each other.
- `cmd/batch` builds the subfolder implementations and passes them in.
- Check: `cd backend && go test ./internal/architecture` (full rules: ADR-0032, ADR-0033)

## Rules

- Every task replaces data by month. Re-running the same month gives the same result.
- Distribute referenced tables first (master tables → daily tables → aggregate tables). Only one writer writes to the DB.
- Load CSVs into BigQuery in bulk (load jobs). Do not use row-by-row streaming inserts (paid).
- Set a billing cap (`MaxBytesBilled`) on every BigQuery query.
- Unit tests never use the real BigQuery, Cloud Storage, or POS API (swap in fake servers). The real ones are verified by the production job.

## Read before changing

- [ADR-0047](../../../docs/adr/0047-source-databases-cdc.md) Replicate the systems' DB changes into BigQuery (migration from 0046 in progress)
- [ADR-0046](../../../docs/adr/0046-source-systems.md) The data source is files received from the systems
- [ADR-0042](../../../docs/adr/0042-warehouse-batch.md) Aggregate in BigQuery and write back to the app DB (data direction and verification replaced by 0046)
- [ADR-0032](../../../docs/adr/0032-feature-modules.md) Split the backend by feature: types and rules in the feature root, implementations in per-dependency subfolders
